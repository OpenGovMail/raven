package server

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"net"
	"strings"
	"testing"
	"time"

	"raven/internal/models"
	"raven/internal/server/auth"
)

func TestSanitizeCommandForLoggingHidesCredentials(t *testing.T) {
	tests := []struct{ line, want string }{
		{`a1 LOGIN alice@example.com "s3cret"`, "a1 LOGIN [CREDENTIALS OMITTED]"},
		{"a2 login alice s3cret", "a2 login [CREDENTIALS OMITTED]"},
		{"a3 AUTHENTICATE PLAIN AGFsaWNlAHMzY3JldA==", "a3 AUTHENTICATE [CREDENTIALS OMITTED]"},
		{"a4 AUTHENTICATE AGFsaWNlAHMzY3JldA==", "a4 AUTHENTICATE [CREDENTIALS OMITTED]"},
		{"a5 SELECT INBOX", "a5 SELECT INBOX"},
	}

	for _, tt := range tests {
		if got := sanitizeCommandForLogging(strings.Fields(tt.line), tt.line); got != tt.want {
			t.Errorf("sanitizeCommandForLogging(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

// chunkedConn hands out at most max bytes per Read, like a reply that arrives in pieces.
type chunkedConn struct {
	*MockTLSConn
	max int
}

func (c *chunkedConn) Read(p []byte) (int, error) {
	return c.MockTLSConn.Read(p[:min(len(p), c.max)])
}

func TestAuthenticateReadsTheWholeReply(t *testing.T) {
	s, cleanup := SetupTestServer(t)
	defer cleanup()

	tests := []struct {
		name string
		max  int    // bytes per Read
		sent string // sent by the client before the reply, in the same write
	}{
		{"split across reads", 100, ""},
		{"already buffered with the command", 1 << 20, "A1 AUTHENTICATE PLAIN\r\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &chunkedConn{MockTLSConn: NewMockTLSConn(), max: tt.max}
			conn.AddReadData(tt.sent + strings.Repeat("A", 3000) + "\r\nA2 NOOP\r\n")
			reader := bufio.NewReader(conn)
			if tt.sent != "" {
				_, _ = reader.ReadString('\n') // the command loop's read, which buffers the reply too
			}

			auth.HandleAuthenticate(s.server, reader, conn, "A1", []string{"A1", "AUTHENTICATE", "PLAIN"}, &models.ClientState{})

			if next, _ := reader.ReadString('\n'); strings.TrimSpace(next) != "A2 NOOP" {
				t.Fatalf("next command = %.40q, want %q: part of the reply was left to be read as a command", next, "A2 NOOP")
			}
		})
	}
}

func TestAuthenticateClosesTheConnectionOnAHalfSentReply(t *testing.T) {
	s, cleanup := SetupTestServer(t)
	defer cleanup()

	conn := NewMockTLSConn()
	conn.AddReadData("AAAA") // no line end: the read fails partway through the reply

	auth.HandleAuthenticate(s.server, bufio.NewReader(conn), conn, "A1", []string{"A1", "AUTHENTICATE", "PLAIN"}, &models.ClientState{})

	if !conn.closed {
		t.Fatal("connection still open after a half-sent reply: the rest would be read as a command")
	}
}

func TestIdleWithArgumentsIsRejected(t *testing.T) {
	s, cleanup := SetupTestServer(t)
	defer cleanup()

	conn := NewMockConn()
	state := SetupAuthenticatedState(t, s, "testuser")
	state.SelectedMailboxID = 1
	state.SelectedFolder = "INBOX"

	conn.AddReadData("A1 IDLE extra\r\nA2 NOOP\r\n")

	done := make(chan struct{})
	go func() {
		handleClient(s.server, conn, state)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		// A regressed guard enters the idle loop. Send DONE so the handler
		// returns before cleanup closes the database under it.
		conn.AddReadData("DONE\r\n")
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatalf("IDLE with arguments did not return, got: %s", conn.GetWrittenData())
	}

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A1 BAD IDLE takes no arguments\r\n") {
		t.Fatalf("expected BAD response for IDLE with arguments, got: %s", response)
	}
	if strings.Contains(response, "+ idling") {
		t.Fatalf("IDLE with arguments entered idle mode, got: %s", response)
	}
	if !strings.Contains(response, "A2 OK NOOP completed\r\n") {
		t.Fatalf("expected the connection to keep processing commands, got: %s", response)
	}
}

func TestCloseWithArgumentsIsRejected(t *testing.T) {
	s, cleanup := SetupTestServer(t)
	defer cleanup()

	conn := NewMockConn()
	state := SetupAuthenticatedState(t, s, "testuser")
	database := GetDatabaseFromServer(s)
	mailboxID, err := GetMailboxID(t, database, state.UserID, "INBOX")
	if err != nil {
		t.Fatalf("get INBOX: %v", err)
	}
	state.SelectedMailboxID = mailboxID
	state.SelectedFolder = "INBOX"

	InsertTestMail(t, database, "testuser", "Message 1", "sender@example.com", "testuser@localhost", "INBOX")
	deletedID := InsertTestMail(t, database, "testuser", "Message 2", "sender@example.com", "testuser@localhost", "INBOX")
	InsertTestMail(t, database, "testuser", "Message 3", "sender@example.com", "testuser@localhost", "INBOX")

	userDB := GetUserDBByID(t, database, state.UserID)
	res, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Deleted' WHERE mailbox_id = ? AND message_id = ?`, mailboxID, deletedID)
	if err != nil {
		t.Fatalf("mark message deleted: %v", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		t.Fatalf("mark message deleted: %v", err)
	}
	if affected != 1 {
		t.Fatalf("mark message deleted: %d rows affected, want 1", affected)
	}

	conn.AddReadData("A1 CLOSE extra\r\nA2 NOOP\r\n")

	handleClient(s.server, conn, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A1 BAD CLOSE takes no arguments\r\n") {
		t.Fatalf("expected BAD response for CLOSE with arguments, got: %s", response)
	}
	if strings.Contains(response, "A1 OK CLOSE completed") {
		t.Fatalf("CLOSE with arguments completed, got: %s", response)
	}
	if state.SelectedMailboxID != mailboxID || state.SelectedFolder != "INBOX" {
		t.Fatalf("CLOSE with arguments left Selected state: mailbox=%d folder=%q", state.SelectedMailboxID, state.SelectedFolder)
	}
	if !strings.Contains(response, "A2 OK NOOP completed\r\n") {
		t.Fatalf("expected the connection to keep processing commands, got: %s", response)
	}

	var remaining int
	if err := userDB.QueryRow(`SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?`, mailboxID).Scan(&remaining); err != nil {
		t.Fatalf("count messages: %v", err)
	}
	if remaining != 3 {
		t.Fatalf("CLOSE with arguments deleted messages: %d remain, want 3", remaining)
	}
}

func TestExpungeWithArgumentsIsRejected(t *testing.T) {
	s, cleanup := SetupTestServer(t)
	defer cleanup()

	conn := NewMockConn()
	state := SetupAuthenticatedState(t, s, "testuser")
	database := GetDatabaseFromServer(s)
	mailboxID, err := GetMailboxID(t, database, state.UserID, "INBOX")
	if err != nil {
		t.Fatalf("get INBOX: %v", err)
	}
	state.SelectedMailboxID = mailboxID
	state.SelectedFolder = "INBOX"

	InsertTestMail(t, database, "testuser", "Message 1", "sender@example.com", "testuser@localhost", "INBOX")
	deletedID := InsertTestMail(t, database, "testuser", "Message 2", "sender@example.com", "testuser@localhost", "INBOX")
	InsertTestMail(t, database, "testuser", "Message 3", "sender@example.com", "testuser@localhost", "INBOX")

	userDB := GetUserDBByID(t, database, state.UserID)
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Deleted' WHERE mailbox_id = ? AND message_id = ?`, mailboxID, deletedID); err != nil {
		t.Fatalf("mark message deleted: %v", err)
	}

	conn.AddReadData("A1 EXPUNGE 1:3\r\nA2 NOOP\r\n")

	handleClient(s.server, conn, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A1 BAD EXPUNGE takes no arguments\r\n") {
		t.Fatalf("expected BAD response for EXPUNGE with arguments, got: %s", response)
	}
	if strings.Contains(response, "* 2 EXPUNGE") {
		t.Fatalf("EXPUNGE with arguments expunged a message, got: %s", response)
	}
	if !strings.Contains(response, "A2 OK NOOP completed\r\n") {
		t.Fatalf("expected the connection to keep processing commands, got: %s", response)
	}

	var remaining int
	if err := userDB.QueryRow(`SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?`, mailboxID).Scan(&remaining); err != nil {
		t.Fatalf("count messages: %v", err)
	}
	if remaining != 3 {
		t.Fatalf("EXPUNGE with arguments deleted messages: %d remain, want 3", remaining)
	}
}

func TestLogoutWithArgumentsDoesNotCloseConnection(t *testing.T) {
	s := &IMAPServer{}
	conn := NewMockConn()
	conn.AddReadData("A1 LOGOUT extra\r\nA2 LOGOUT\r\n")

	handleClient(s, conn, &models.ClientState{})

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A1 BAD LOGOUT takes no arguments\r\n") {
		t.Fatalf("expected A1 BAD response, got: %s", response)
	}
	if !strings.Contains(response, "* BYE IMAP4rev1 Server logging out\r\n") {
		t.Fatalf("expected BYE response on valid logout, got: %s", response)
	}
	if !strings.Contains(response, "A2 OK LOGOUT completed\r\n") {
		t.Fatalf("expected A2 OK response, got: %s", response)
	}
}

func TestHandleSSLConnectionUsesConfiguredCertificate(t *testing.T) {
	certPath, keyPath, _ := GenerateTestCertificates(t)
	want, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	dbManager := CreateTestDB(t)
	t.Cleanup(func() { _ = dbManager.Close() })
	s := NewIMAPServer(dbManager)
	s.SetTLSCertificates(certPath, keyPath)

	serverConn, clientConn := net.Pipe()
	defer func() { _ = clientConn.Close() }()
	go s.HandleSSLConnection(serverConn)

	client := tls.Client(clientConn, &tls.Config{InsecureSkipVerify: true}) // #nosec G402 -- the test checks the certificate itself below
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))
	greeting, err := bufio.NewReader(client).ReadString('\n')
	if err != nil {
		t.Fatalf("no greeting over TLS: %v", err)
	}
	if !strings.HasPrefix(greeting, "* OK") {
		t.Fatalf("unexpected greeting: %q", greeting)
	}
	if got := client.ConnectionState().PeerCertificates[0].Raw; !bytes.Equal(got, want.Certificate[0]) {
		t.Fatal("server did not send the configured certificate")
	}
}

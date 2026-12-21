package message_test

import (
	"fmt"
	"strings"
	"testing"

	"raven/internal/server"
)

// Another session expunging a message must not renumber this session's view
// until it is told with EXPUNGE, and its own APPEND must be announced with EXISTS.
func TestSessionViewTracksExpungesAndAppends(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	state := server.SetupAuthenticatedState(t, srv, "testuser")
	database := server.GetDatabaseFromServer(srv)
	for i := 1; i <= 3; i++ {
		server.InsertTestMail(t, database, "testuser", fmt.Sprintf("Message %d", i), "a@example.com", "testuser@localhost", "INBOX")
	}
	run := func(f func(*server.MockConn)) string {
		conn := server.NewMockConn()
		f(conn)
		return conn.GetWrittenData()
	}
	run(func(c *server.MockConn) { srv.HandleSelect(c, "S", []string{"S", "SELECT", "INBOX"}, state) })

	userDB := server.GetUserDBByID(t, database, state.UserID)
	if _, err := userDB.Exec(`DELETE FROM message_mailbox WHERE mailbox_id = ? AND uid = 2`, state.SelectedMailboxID); err != nil {
		t.Fatal(err)
	}

	got := run(func(c *server.MockConn) { srv.HandleFetch(c, "F1", []string{"F1", "FETCH", "3", "(UID)"}, state) })
	if !strings.Contains(got, "* 3 FETCH (UID 3)") || strings.Contains(got, "EXPUNGE") {
		t.Fatalf("FETCH must keep the old numbering and not report the expunge, got %q", got)
	}

	got = run(func(c *server.MockConn) { srv.HandleNoop(c, "N", []string{"N", "NOOP"}, state) })
	if !strings.Contains(got, "* 2 EXPUNGE") {
		t.Fatalf("NOOP should report the expunge, got %q", got)
	}
	if _, ok := state.ViewFlags[2]; ok {
		t.Fatal("the view should forget the flags of an expunged message")
	}

	got = run(func(c *server.MockConn) { srv.HandleFetch(c, "F2", []string{"F2", "FETCH", "2", "(UID)"}, state) })
	if !strings.Contains(got, "* 2 FETCH (UID 3)") {
		t.Fatalf("after EXPUNGE, message 2 should be UID 3, got %q", got)
	}

	msg := "Subject: new\r\n\r\nbody\r\n"
	got = run(func(c *server.MockConn) {
		c.AddReadData(msg + "\r\n")
		line := fmt.Sprintf("A APPEND INBOX {%d}", len(msg))
		srv.HandleAppend(c, "A", strings.Fields(line), line, state)
	})
	if !strings.Contains(got, "* 3 EXISTS") {
		t.Fatalf("APPEND to the selected mailbox should announce it, got %q", got)
	}

	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Seen' WHERE mailbox_id = ? AND uid = 1`, state.SelectedMailboxID); err != nil {
		t.Fatal(err)
	}
	got = run(func(c *server.MockConn) { srv.HandleNoop(c, "N2", []string{"N2", "NOOP"}, state) })
	if !strings.Contains(got, `* 1 FETCH (UID 1 FLAGS (\Seen))`) {
		t.Fatalf("NOOP should report flags changed by another session, got %q", got)
	}
	got = run(func(c *server.MockConn) { srv.HandleNoop(c, "N3", []string{"N3", "NOOP"}, state) })
	if strings.Contains(got, "FETCH") {
		t.Fatalf("flag change must be reported once, got %q", got)
	}
}

// COPY must use the numbering the client sent it with, even when another
// session expunged a message before it.
func TestCopySkipsMessageExpungedElsewhere(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	state := server.SetupAuthenticatedState(t, srv, "testuser")
	database := server.GetDatabaseFromServer(srv)
	for i := 1; i <= 3; i++ {
		server.InsertTestMail(t, database, "testuser", fmt.Sprintf("Message %d", i), "a@example.com", "testuser@localhost", "INBOX")
	}
	srv.HandleSelect(server.NewMockConn(), "S", []string{"S", "SELECT", "INBOX"}, state)
	userDB := server.GetUserDBByID(t, database, state.UserID)
	if _, err := userDB.Exec(`DELETE FROM message_mailbox WHERE mailbox_id = ? AND uid = 2`, state.SelectedMailboxID); err != nil {
		t.Fatal(err)
	}

	conn := server.NewMockConn()
	srv.HandleCopy(conn, "C", []string{"C", "COPY", "1:3", "Trash"}, state)
	if got := conn.GetWrittenData(); !strings.Contains(got, "* 2 EXPUNGE") || !strings.Contains(got, "C OK") {
		t.Fatalf("COPY should copy the other messages and report the expunge, got %q", got)
	}
	var copied int
	if err := userDB.QueryRow(`SELECT COUNT(*) FROM message_mailbox mm JOIN mailboxes m ON m.id = mm.mailbox_id WHERE m.name = 'Trash'`).Scan(&copied); err != nil {
		t.Fatal(err)
	}
	if copied != 2 {
		t.Fatalf("Trash has %d messages, want 2", copied)
	}
}

func TestCopyUsesNumberingFromBeforeExpunge(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	state := server.SetupAuthenticatedState(t, srv, "testuser")
	database := server.GetDatabaseFromServer(srv)
	for i := 1; i <= 3; i++ {
		server.InsertTestMail(t, database, "testuser", fmt.Sprintf("Message %d", i), "a@example.com", "testuser@localhost", "INBOX")
	}
	srv.HandleSelect(server.NewMockConn(), "S", []string{"S", "SELECT", "INBOX"}, state)
	userDB := server.GetUserDBByID(t, database, state.UserID)
	var want int64
	if err := userDB.QueryRow(`SELECT message_id FROM message_mailbox WHERE mailbox_id = ? AND uid = 2`, state.SelectedMailboxID).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if _, err := userDB.Exec(`DELETE FROM message_mailbox WHERE mailbox_id = ? AND uid = 1`, state.SelectedMailboxID); err != nil {
		t.Fatal(err)
	}

	conn := server.NewMockConn()
	srv.HandleCopy(conn, "C", []string{"C", "COPY", "2", "Trash"}, state)
	got := conn.GetWrittenData()
	if !strings.Contains(got, "* 1 EXPUNGE") || !strings.Contains(got, "C OK") {
		t.Fatalf("COPY should succeed and then report the expunge, got %q", got)
	}
	var copied int64
	if err := userDB.QueryRow(`SELECT mm.message_id FROM message_mailbox mm JOIN mailboxes m ON m.id = mm.mailbox_id WHERE m.name = 'Trash'`).Scan(&copied); err != nil {
		t.Fatal(err)
	}
	if copied != want {
		t.Fatalf("COPY 2 copied message %d, want %d (UID 2)", copied, want)
	}
}

// A message copied in after the highest one was expunged gets a new UID, so
// the session is told about the expunge and the new message.
func TestCopyAfterExpungeOfHighestUIDIsANewMessage(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	state := server.SetupAuthenticatedState(t, srv, "testuser")
	other := server.SetupAuthenticatedState(t, srv, "testuser")
	database := server.GetDatabaseFromServer(srv)
	for i := 1; i <= 3; i++ {
		server.InsertTestMail(t, database, "testuser", fmt.Sprintf("Message %d", i), "a@example.com", "testuser@localhost", "INBOX")
	}
	srv.HandleSelect(server.NewMockConn(), "S", []string{"S", "SELECT", "INBOX"}, state)
	userDB := server.GetUserDBByID(t, database, state.UserID)
	if _, err := userDB.Exec(`DELETE FROM message_mailbox WHERE mailbox_id = ? AND uid = 3`, state.SelectedMailboxID); err != nil {
		t.Fatal(err)
	}
	srv.HandleSelect(server.NewMockConn(), "S", []string{"S", "SELECT", "INBOX"}, other)
	srv.HandleCopy(server.NewMockConn(), "C", []string{"C", "COPY", "1", "INBOX"}, other)

	conn := server.NewMockConn()
	srv.HandleNoop(conn, "N", []string{"N", "NOOP"}, state)
	if got := conn.GetWrittenData(); !strings.Contains(got, "* 3 EXPUNGE") || !strings.Contains(got, "* 3 EXISTS") {
		t.Fatalf("NOOP should report the expunge and the copy, got %q", got)
	}
}

// A SELECT that fails leaves no mailbox selected, not the old one or the new one.
func TestFailedSelectDeselects(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	state := server.SetupAuthenticatedState(t, srv, "testuser")
	srv.HandleSelect(server.NewMockConn(), "S", []string{"S", "SELECT", "INBOX"}, state)
	if state.SelectedMailboxID == 0 {
		t.Fatal("SELECT INBOX failed")
	}
	conn := server.NewMockConn()
	srv.HandleSelect(conn, "S2", []string{"S2", "SELECT", "Nope"}, state)
	if !strings.Contains(conn.GetWrittenData(), "S2 NO") || state.SelectedMailboxID != 0 || state.UIDs != nil {
		t.Fatalf("after a failed SELECT: selected=%d view=%v, reply %q", state.SelectedMailboxID, state.UIDs, conn.GetWrittenData())
	}
}

// \Recent goes to the first read-write session that sees a message; EXAMINE
// only looks, and STATUS counts what no session has claimed.
func TestRecentBelongsToOneSession(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	reader := server.SetupAuthenticatedState(t, srv, "testuser")
	database := server.GetDatabaseFromServer(srv)
	id := server.InsertTestMail(t, database, "testuser", "Message 1", "a@example.com", "testuser@localhost", "INBOX")
	server.UpdateMessageFlags(t, database, "testuser", id, `\Recent`)
	writer := *reader
	run := func(f func(*server.MockConn)) string {
		conn := server.NewMockConn()
		f(conn)
		return conn.GetWrittenData()
	}

	if got := run(func(c *server.MockConn) { srv.HandleExamine(c, "E", []string{"E", "EXAMINE", "INBOX"}, reader) }); !strings.Contains(got, "* 1 RECENT") {
		t.Fatalf("EXAMINE should see the recent message, got %q", got)
	}
	if got := run(func(c *server.MockConn) { srv.HandleSelect(c, "S", []string{"S", "SELECT", "INBOX"}, &writer) }); !strings.Contains(got, "* 1 RECENT") {
		t.Fatalf("SELECT should claim the recent message, got %q", got)
	}
	if got := run(func(c *server.MockConn) { srv.HandleFetch(c, "F", []string{"F", "FETCH", "1", "(FLAGS)"}, &writer) }); !strings.Contains(got, `FLAGS (\Recent)`) {
		t.Fatalf("the claiming session should see \\Recent, got %q", got)
	}
	other := *reader
	other.ReadOnly = false
	if got := run(func(c *server.MockConn) { srv.HandleSelect(c, "S2", []string{"S2", "SELECT", "INBOX"}, &other) }); !strings.Contains(got, "* 0 RECENT") {
		t.Fatalf("a second SELECT must not get \\Recent again, got %q", got)
	}
	if got := run(func(c *server.MockConn) {
		srv.HandleStatus(c, "T", []string{"T", "STATUS", "INBOX", "(RECENT)"}, &other)
	}); !strings.Contains(got, "RECENT 0") {
		t.Fatalf("STATUS should count no claimed messages, got %q", got)
	}

	// Mail arriving while both are selected is \Recent to the first to see it only.
	id = server.InsertTestMail(t, database, "testuser", "Message 2", "a@example.com", "testuser@localhost", "INBOX")
	server.UpdateMessageFlags(t, database, "testuser", id, `\Recent`)
	if got := run(func(c *server.MockConn) { srv.HandleNoop(c, "N", []string{"N", "NOOP"}, &writer) }); !strings.Contains(got, "* 2 EXISTS") || !strings.Contains(got, "* 2 RECENT") {
		t.Fatalf("the first session to see new mail should get \\Recent for it, got %q", got)
	}
	if got := run(func(c *server.MockConn) { srv.HandleNoop(c, "N2", []string{"N2", "NOOP"}, &other) }); !strings.Contains(got, "* 2 EXISTS") || !strings.Contains(got, "* 0 RECENT") {
		t.Fatalf("a later session must not get \\Recent for the same mail, got %q", got)
	}
	if got := run(func(c *server.MockConn) { srv.HandleFetch(c, "F2", []string{"F2", "FETCH", "2", "(FLAGS)"}, &other) }); strings.Contains(got, `\Recent`) {
		t.Fatalf("the later session should not see \\Recent, got %q", got)
	}
}

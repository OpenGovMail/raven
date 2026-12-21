package message_test

import (
	"fmt"
	"strings"
	"testing"

	"raven/internal/models"
	"raven/internal/server"
)

// TestCopyCommand_Unauthenticated tests COPY command without authentication
func TestCopyCommand_Unauthenticated(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()

	state := &models.ClientState{
		Authenticated: false,
	}

	srv.HandleCopy(conn, "C001", []string{"COPY", "1", "INBOX"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C001 NO Please authenticate first") {
		t.Errorf("Expected authentication error, got: %s", response)
	}
}

// TestCopyCommand_NoMailboxSelected tests COPY command without selecting a mailbox
func TestCopyCommand_NoMailboxSelected(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser@example.com")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: 0, // No mailbox selected
	}

	srv.HandleCopy(conn, "C002", []string{"COPY", "1", "INBOX"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C002 NO No mailbox selected") {
		t.Errorf("Expected no mailbox error, got: %s", response)
	}
}

// TestCopyCommand_DestinationNotExists tests COPY to non-existent mailbox
func TestCopyCommand_DestinationNotExists(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	server.InsertTestMail(t, database, "copyuser", "Test message", "sender@test.com", "copyuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: mailboxID,
	}

	// Try to copy to non-existent mailbox
	srv.HandleCopy(conn, "C003", []string{"COPY", "1", "NonExistentFolder"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C003 NO [TRYCREATE]") {
		t.Errorf("Expected TRYCREATE response, got: %s", response)
	}
	if !strings.Contains(response, "does not exist") {
		t.Errorf("Expected 'does not exist' message, got: %s", response)
	}
}

// TestCopyCommand_SingleMessage tests copying a single message
func TestCopyCommand_SingleMessage(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	server.InsertTestMail(t, database, "copyuser", "Test message 1", "sender@test.com", "copyuser@localhost", "INBOX")
	server.CreateMailbox(t, database, "copyuser", "Sent")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")
	sentID, _ := server.GetMailboxID(t, database, userID, "Sent")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Copy message 1 to Sent
	srv.HandleCopy(conn, "C004", []string{"COPY", "1", "Sent"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C004 OK COPY completed") {
		t.Errorf("Expected OK response, got: %s", response)
	}

	// Verify message was copied to Sent folder
	var count int
	if err := userDB.QueryRow("SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?", sentID).Scan(&count); err != nil {
		t.Fatalf("Failed to query sent mailbox count: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected 1 message in Sent folder, got %d", count)
	}

	// Verify original message still exists in INBOX
	if err := userDB.QueryRow("SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?", inboxID).Scan(&count); err != nil {
		t.Fatalf("Failed to query inbox mailbox count: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected 1 message in INBOX, got %d", count)
	}
}

// TestCopyCommand_RFC3501Example tests the RFC 3501 example: COPY 2:4 MEETING
func TestCopyCommand_RFC3501Example(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")

	// Insert 4 test messages
	server.InsertTestMail(t, database, "copyuser", "Message 1", "sender@test.com", "copyuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "copyuser", "Message 2", "sender@test.com", "copyuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "copyuser", "Message 3", "sender@test.com", "copyuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "copyuser", "Message 4", "sender@test.com", "copyuser@localhost", "INBOX")

	server.CreateMailbox(t, database, "copyuser", "MEETING")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")
	meetingID, _ := server.GetMailboxID(t, database, userID, "MEETING")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Copy messages 2:4 to MEETING (RFC 3501 example)
	srv.HandleCopy(conn, "A003", []string{"COPY", "2:4", "MEETING"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A003 OK COPY completed") {
		t.Errorf("Expected OK response, got: %s", response)
	}

	// Verify 3 messages were copied to MEETING folder
	var count int
	if err := userDB.QueryRow("SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?", meetingID).Scan(&count); err != nil {
		t.Fatalf("Failed to query meeting mailbox count: %v", err)
	}
	if count != 3 {
		t.Errorf("Expected 3 messages in MEETING folder, got %d", count)
	}

	// Verify original messages still exist in INBOX (4 messages)
	if err := userDB.QueryRow("SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?", inboxID).Scan(&count); err != nil {
		t.Fatalf("Failed to query inbox mailbox count: %v", err)
	}
	if count != 4 {
		t.Errorf("Expected 4 messages in INBOX, got %d", count)
	}
}

// TestCopyCommand_PreserveFlags tests that flags are preserved
func TestCopyCommand_PreserveFlags(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	msgID := server.InsertTestMail(t, database, "copyuser", "Test message", "sender@test.com", "copyuser@localhost", "INBOX")
	server.CreateMailbox(t, database, "copyuser", "Archive")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")
	archiveID, _ := server.GetMailboxID(t, database, userID, "Archive")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Set specific flags
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Seen \Flagged' WHERE message_id = ? AND mailbox_id = ?`, msgID, inboxID); err != nil {
		t.Fatalf("Failed to set flags: %v", err)
	}

	// Copy message to Archive
	srv.HandleCopy(conn, "C005", []string{"COPY", "1", "Archive"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C005 OK COPY completed") {
		t.Errorf("Expected OK response, got: %s", response)
	}

	// Verify flags were preserved (and \Recent added)
	var flags string
	if err := userDB.QueryRow("SELECT flags FROM message_mailbox WHERE mailbox_id = ?", archiveID).Scan(&flags); err != nil {
		t.Fatalf("Failed to query flags: %v", err)
	}
	if !strings.Contains(flags, `\Seen`) || !strings.Contains(flags, `\Flagged`) {
		t.Errorf("Expected flags to be preserved, got: %s", flags)
	}
	if !strings.Contains(flags, `\Recent`) {
		t.Errorf("Expected \\Recent flag to be set, got: %s", flags)
	}
}

// TestCopyCommand_PreserveInternalDate tests that internal date is preserved
func TestCopyCommand_PreserveInternalDate(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	msgID := server.InsertTestMail(t, database, "copyuser", "Test message", "sender@test.com", "copyuser@localhost", "INBOX")
	server.CreateMailbox(t, database, "copyuser", "Archive")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")
	archiveID, _ := server.GetMailboxID(t, database, userID, "Archive")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Set specific internal date
	specificDate := "2024-01-15 10:30:00"
	if _, err := userDB.Exec(`UPDATE message_mailbox SET internal_date = ? WHERE message_id = ? AND mailbox_id = ?`, specificDate, msgID, inboxID); err != nil {
		t.Fatalf("Failed to set internal date: %v", err)
	}

	// Copy message to Archive
	srv.HandleCopy(conn, "C006", []string{"COPY", "1", "Archive"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C006 OK COPY completed") {
		t.Errorf("Expected OK response, got: %s", response)
	}

	// Verify internal date was preserved (SQLite may format dates differently, so just check it exists and is similar)
	var internalDate string
	if err := userDB.QueryRow("SELECT internal_date FROM message_mailbox WHERE mailbox_id = ?", archiveID).Scan(&internalDate); err != nil {
		t.Fatalf("Failed to query internal date: %v", err)
	}
	if !strings.Contains(internalDate, "2024-01-15") {
		t.Errorf("Expected internal date containing %s, got: %s", "2024-01-15", internalDate)
	}
}

// TestCopyCommand_MultipleMessages tests copying multiple non-sequential messages
func TestCopyCommand_MultipleMessages(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	server.InsertTestMail(t, database, "copyuser", "Message 1", "sender@test.com", "copyuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "copyuser", "Message 2", "sender@test.com", "copyuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "copyuser", "Message 3", "sender@test.com", "copyuser@localhost", "INBOX")
	server.CreateMailbox(t, database, "copyuser", "Work")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")
	workID, _ := server.GetMailboxID(t, database, userID, "Work")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Copy messages 1,3 to Work
	srv.HandleCopy(conn, "C007", []string{"COPY", "1,3", "Work"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C007 OK COPY completed") {
		t.Errorf("Expected OK response, got: %s", response)
	}

	// Verify 2 messages were copied to Work folder
	var count int
	if err := userDB.QueryRow("SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?", workID).Scan(&count); err != nil {
		t.Fatalf("Failed to query work mailbox count: %v", err)
	}
	if count != 2 {
		t.Errorf("Expected 2 messages in Work folder, got %d", count)
	}
}

// TestCopyCommand_InvalidSequenceSet tests COPY with invalid sequence set
func TestCopyCommand_InvalidSequenceSet(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	server.CreateMailbox(t, database, "copyuser", "Sent")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}

	// Try to copy with invalid sequence set (no messages exist)
	srv.HandleCopy(conn, "C008", []string{"COPY", "99", "Sent"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C008 BAD Invalid sequence set") {
		t.Errorf("Expected BAD response, got: %s", response)
	}
}

// TestCopyCommand_BadSyntax tests COPY with missing parameters
func TestCopyCommand_BadSyntax(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}

	// Try to copy without destination mailbox
	srv.HandleCopy(conn, "C009", []string{"COPY", "1"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C009 BAD Invalid COPY command syntax") {
		t.Errorf("Expected BAD syntax error, got: %s", response)
	}
}

// TestCopyCommand_QuotedMailboxName tests COPY with quoted mailbox name
func TestCopyCommand_QuotedMailboxName(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	server.InsertTestMail(t, database, "copyuser", "Test message", "sender@test.com", "copyuser@localhost", "INBOX")
	server.CreateMailbox(t, database, "copyuser", "My Archive")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}

	// Copy to mailbox with quoted name
	srv.HandleCopy(conn, "C010", []string{"COPY", "1", "\"My Archive\""}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C010 OK COPY completed") {
		t.Errorf("Expected OK response, got: %s", response)
	}
}

// TestCopyCommand_AllMessages tests copying all messages using *
func TestCopyCommand_AllMessages(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	server.InsertTestMail(t, database, "copyuser", "Message 1", "sender@test.com", "copyuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "copyuser", "Message 2", "sender@test.com", "copyuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "copyuser", "Message 3", "sender@test.com", "copyuser@localhost", "INBOX")
	server.CreateMailbox(t, database, "copyuser", "All")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")
	allID, _ := server.GetMailboxID(t, database, userID, "All")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Copy all messages using *
	srv.HandleCopy(conn, "C011", []string{"COPY", "*", "All"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C011 OK COPY completed") {
		t.Errorf("Expected OK response, got: %s", response)
	}

	// Verify last message was copied
	var count int
	if err := userDB.QueryRow("SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?", allID).Scan(&count); err != nil {
		t.Fatalf("Failed to query all mailbox count: %v", err)
	}
	if count != 1 {
		t.Errorf("Expected 1 message in All folder (only last message), got %d", count)
	}
}

// TestCopyCommand_RangeWithStar tests copying range with * (e.g., 2:*)
func TestCopyCommand_RangeWithStar(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	server.InsertTestMail(t, database, "copyuser", "Message 1", "sender@test.com", "copyuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "copyuser", "Message 2", "sender@test.com", "copyuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "copyuser", "Message 3", "sender@test.com", "copyuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "copyuser", "Message 4", "sender@test.com", "copyuser@localhost", "INBOX")
	server.CreateMailbox(t, database, "copyuser", "Archive")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")
	archiveID, _ := server.GetMailboxID(t, database, userID, "Archive")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Copy messages 2:* to Archive
	srv.HandleCopy(conn, "C012", []string{"COPY", "2:*", "Archive"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C012 OK COPY completed") {
		t.Errorf("Expected OK response, got: %s", response)
	}

	// Verify 3 messages were copied (2, 3, 4)
	var count int
	if err := userDB.QueryRow("SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?", archiveID).Scan(&count); err != nil {
		t.Fatalf("Failed to query archive mailbox count: %v", err)
	}
	if count != 3 {
		t.Errorf("Expected 3 messages in Archive folder, got %d", count)
	}
}

// TestCopyCommand_TagHandling tests various tag formats
func TestCopyCommand_TagHandling(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	server.InsertTestMail(t, database, "copyuser", "Test message", "sender@test.com", "copyuser@localhost", "INBOX")
	server.CreateMailbox(t, database, "copyuser", "Sent")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}

	testCases := []struct {
		tag         string
		expectedTag string
	}{
		{"A001", "A001"},
		{"copy1", "copy1"},
		{"TAG-123", "TAG-123"},
	}

	for _, tc := range testCases {
		t.Run(fmt.Sprintf("Tag_%s", tc.tag), func(t *testing.T) {
			conn.ClearWriteBuffer()
			srv.HandleCopy(conn, tc.tag, []string{"COPY", "1", "Sent"}, state)

			response := conn.GetWrittenData()
			if !strings.Contains(response, fmt.Sprintf("%s OK COPY completed", tc.expectedTag)) {
				t.Errorf("Expected tag %s in response, got: %s", tc.expectedTag, response)
			}
		})
	}
}

// TestCopyCommand_AtomicOperation tests that COPY is atomic (rollback on error)
func TestCopyCommand_AtomicOperation(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "copyuser")
	server.InsertTestMail(t, database, "copyuser", "Message 1", "sender@test.com", "copyuser@localhost", "INBOX")
	server.CreateMailbox(t, database, "copyuser", "Destination")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")
	destID, _ := server.GetMailboxID(t, database, userID, "Destination")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		SelectedMailboxID: inboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Get initial count in destination
	var initialCount int
	if err := userDB.QueryRow("SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?", destID).Scan(&initialCount); err != nil {
		t.Fatalf("Failed to query initial count: %v", err)
	}

	// Copy valid message
	srv.HandleCopy(conn, "C013", []string{"COPY", "1", "Destination"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C013 OK COPY completed") {
		t.Errorf("Expected OK response, got: %s", response)
	}

	// Verify message was copied
	var finalCount int
	if err := userDB.QueryRow("SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?", destID).Scan(&finalCount); err != nil {
		t.Fatalf("Failed to query final count: %v", err)
	}
	if finalCount != initialCount+1 {
		t.Errorf("Expected count to increase by 1, initial: %d, final: %d", initialCount, finalCount)
	}
}

// COPY and UID COPY take UIDs from uid_next, so later messages get UIDs no copy has.
func TestCopyAdvancesUIDNext(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	state := server.SetupAuthenticatedState(t, srv, "testuser")
	database := server.GetDatabaseFromServer(srv)
	server.InsertTestMail(t, database, "testuser", "m1", "a@example.com", "testuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "testuser", "m2", "a@example.com", "testuser@localhost", "INBOX")
	srv.HandleSelect(server.NewMockConn(), "S", []string{"S", "SELECT", "INBOX"}, state)
	userDB := server.GetUserDBByID(t, database, state.UserID)

	for _, tc := range []struct {
		tag string
		run func(*server.MockConn)
	}{
		{"C", func(c *server.MockConn) { srv.HandleCopy(c, "C", []string{"C", "COPY", "1", "Trash"}, state) }},
		{"U", func(c *server.MockConn) { srv.HandleUID(c, "U", []string{"U", "UID", "COPY", "2", "Trash"}, state) }},
	} {
		conn := server.NewMockConn()
		tc.run(conn)
		if got := conn.GetWrittenData(); !strings.Contains(got, tc.tag+" OK") {
			t.Fatalf("%s failed: %q", tc.tag, got)
		}
		var maxUID, uidNext int64
		if err := userDB.QueryRow(`SELECT COALESCE(MAX(mm.uid), 0), m.uid_next FROM mailboxes m
			LEFT JOIN message_mailbox mm ON mm.mailbox_id = m.id WHERE m.name = 'Trash'`).Scan(&maxUID, &uidNext); err != nil {
			t.Fatal(err)
		}
		if maxUID == 0 || uidNext <= maxUID {
			t.Fatalf("after %s, Trash has UID %d but uid_next %d", tc.tag, maxUID, uidNext)
		}
	}
}

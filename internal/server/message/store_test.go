package message_test

import (
	"database/sql"
	"strings"
	"testing"

	"raven/internal/models"
	"raven/internal/server"
)

// TestStoreCommand_Unauthenticated tests STORE without authentication
func TestStoreCommand_Unauthenticated(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	state := &models.ClientState{
		Authenticated: false,
	}

	srv.HandleStore(conn, "S001", []string{"S001", "STORE", "1", "FLAGS", "(\\Seen)"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "S001 NO Please authenticate first") {
		t.Errorf("Expected authentication required error, got: %s", response)
	}
}

// TestStoreCommand_NoMailboxSelected tests STORE without mailbox selection
func TestStoreCommand_NoMailboxSelected(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: 0, // No mailbox selected
	}

	srv.HandleStore(conn, "S002", []string{"S002", "STORE", "1", "FLAGS", "(\\Seen)"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "S002 NO No mailbox selected") {
		t.Errorf("Expected no mailbox selected error, got: %s", response)
	}
}

// TestStoreCommand_FLAGS_Replace tests STORE FLAGS (replace all flags)
func TestStoreCommand_FLAGS_Replace(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	msgID := server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Set initial flags
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Seen \Answered' WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID); err != nil {
		t.Fatalf("Failed to set initial flags: %v", err)
	}

	// Replace flags with \Deleted
	srv.HandleStore(conn, "S003", []string{"S003", "STORE", "1", "FLAGS", "(\\Deleted)"}, state)

	response := conn.GetWrittenData()
	// Should return untagged FETCH with new flags
	if !strings.Contains(response, "* 1 FETCH") {
		t.Errorf("Expected untagged FETCH response, got: %s", response)
	}
	if !strings.Contains(response, "\\Deleted") {
		t.Errorf("Expected \\Deleted flag, got: %s", response)
	}
	if strings.Contains(response, "\\Seen") || strings.Contains(response, "\\Answered") {
		t.Errorf("Old flags should be replaced, got: %s", response)
	}
	if !strings.Contains(response, "S003 OK STORE completed") {
		t.Errorf("Expected OK completion, got: %s", response)
	}

	// Verify in database
	var flags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID).Scan(&flags); err != nil {
		t.Fatalf("Failed to query flags: %v", err)
	}
	if !strings.Contains(flags, "\\Deleted") {
		t.Errorf("Expected \\Deleted in database, got: %s", flags)
	}
}

// TestStoreCommand_AddFlags tests STORE +FLAGS (add flags)
func TestStoreCommand_AddFlags(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	msgID := server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Set initial flag
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Seen' WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID); err != nil {
		t.Fatalf("Failed to set initial flag: %v", err)
	}

	// Add \Deleted flag
	srv.HandleStore(conn, "S004", []string{"S004", "STORE", "1", "+FLAGS", "(\\Deleted)"}, state)

	response := conn.GetWrittenData()
	// Should have both flags
	if !strings.Contains(response, "\\Seen") {
		t.Errorf("Expected \\Seen flag to remain, got: %s", response)
	}
	if !strings.Contains(response, "\\Deleted") {
		t.Errorf("Expected \\Deleted flag to be added, got: %s", response)
	}
}

// TestStoreCommand_RemoveFlags tests STORE -FLAGS (remove flags)
func TestStoreCommand_RemoveFlags(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	msgID := server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Set initial flags
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Seen \Deleted \Flagged' WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID); err != nil {
		t.Fatalf("Failed to set initial flags: %v", err)
	}

	// Remove \Deleted flag
	srv.HandleStore(conn, "S005", []string{"S005", "STORE", "1", "-FLAGS", "(\\Deleted)"}, state)

	response := conn.GetWrittenData()
	// Should have remaining flags but not \Deleted
	if !strings.Contains(response, "\\Seen") || !strings.Contains(response, "\\Flagged") {
		t.Errorf("Expected \\Seen and \\Flagged to remain, got: %s", response)
	}
	if strings.Contains(response, "\\Deleted") {
		t.Errorf("Expected \\Deleted to be removed, got: %s", response)
	}
}

// TestStoreCommand_FLAGS_SILENT tests STORE FLAGS.SILENT
func TestStoreCommand_FLAGS_SILENT(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	msgID := server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Store with .SILENT - should NOT return untagged FETCH
	srv.HandleStore(conn, "S006", []string{"S006", "STORE", "1", "FLAGS.SILENT", "(\\Seen)"}, state)

	response := conn.GetWrittenData()
	// Should NOT contain untagged FETCH
	if strings.Contains(response, "* 1 FETCH") {
		t.Errorf("Expected no untagged FETCH with .SILENT, got: %s", response)
	}
	// Should still have OK completion
	if !strings.Contains(response, "S006 OK STORE completed") {
		t.Errorf("Expected OK completion, got: %s", response)
	}

	// Verify flags were still updated in database
	var flags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID).Scan(&flags); err != nil {
		t.Fatalf("Failed to query flags: %v", err)
	}
	if !strings.Contains(flags, "\\Seen") {
		t.Errorf("Expected \\Seen in database even with .SILENT, got: %s", flags)
	}
}

// TestStoreCommand_AddFLAGS_SILENT tests STORE +FLAGS.SILENT
func TestStoreCommand_AddFLAGS_SILENT(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}

	srv.HandleStore(conn, "S007", []string{"S007", "STORE", "1", "+FLAGS.SILENT", "(\\Deleted)"}, state)

	response := conn.GetWrittenData()
	if strings.Contains(response, "* 1 FETCH") {
		t.Errorf("Expected no untagged FETCH with .SILENT, got: %s", response)
	}
	if !strings.Contains(response, "S007 OK STORE completed") {
		t.Errorf("Expected OK completion, got: %s", response)
	}
}

// TestStoreCommand_RemoveFLAGS_SILENT tests STORE -FLAGS.SILENT
func TestStoreCommand_RemoveFLAGS_SILENT(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	msgID := server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Seen \Deleted' WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID); err != nil {
		t.Fatalf("Failed to set flags: %v", err)
	}

	srv.HandleStore(conn, "S008", []string{"S008", "STORE", "1", "-FLAGS.SILENT", "(\\Deleted)"}, state)

	response := conn.GetWrittenData()
	if strings.Contains(response, "* 1 FETCH") {
		t.Errorf("Expected no untagged FETCH with .SILENT, got: %s", response)
	}
}

// TestStoreCommand_SequenceRange tests STORE with sequence range
func TestStoreCommand_SequenceRange(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Msg 1", "sender@test.com", "testuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "testuser", "Msg 2", "sender@test.com", "testuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "testuser", "Msg 3", "sender@test.com", "testuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "testuser", "Msg 4", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}

	// RFC 3501 Example: STORE 2:4 +FLAGS (\Deleted)
	srv.HandleStore(conn, "A003", []string{"A003", "STORE", "2:4", "+FLAGS", "(\\Deleted)"}, state)

	response := conn.GetWrittenData()
	// Should return FETCH for messages 2, 3, and 4
	if !strings.Contains(response, "* 2 FETCH") {
		t.Errorf("Expected FETCH response for message 2, got: %s", response)
	}
	if !strings.Contains(response, "* 3 FETCH") {
		t.Errorf("Expected FETCH response for message 3, got: %s", response)
	}
	if !strings.Contains(response, "* 4 FETCH") {
		t.Errorf("Expected FETCH response for message 4, got: %s", response)
	}
	// Should NOT return FETCH for message 1
	if strings.Contains(response, "* 1 FETCH") {
		t.Errorf("Should not have FETCH for message 1, got: %s", response)
	}
	if !strings.Contains(response, "A003 OK STORE completed") {
		t.Errorf("Expected OK completion, got: %s", response)
	}
}

// TestStoreCommand_RFC3501Example tests the exact example from RFC 3501
func TestStoreCommand_RFC3501Example(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	msg1ID := server.InsertTestMail(t, database, "testuser", "Msg 1", "sender@test.com", "testuser@localhost", "INBOX")
	msg2ID := server.InsertTestMail(t, database, "testuser", "Msg 2", "sender@test.com", "testuser@localhost", "INBOX")
	msg3ID := server.InsertTestMail(t, database, "testuser", "Msg 3", "sender@test.com", "testuser@localhost", "INBOX")
	msg4ID := server.InsertTestMail(t, database, "testuser", "Msg 4", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Set initial flags like in RFC example
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Seen' WHERE message_id = ? AND mailbox_id = ?`, msg2ID, mailboxID); err != nil {
		t.Fatalf("Failed to set flags for message 2: %v", err)
	}
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Flagged \Seen' WHERE message_id = ? AND mailbox_id = ?`, msg4ID, mailboxID); err != nil {
		t.Fatalf("Failed to set flags for message 4: %v", err)
	}

	// RFC 3501 Example: C: A003 STORE 2:4 +FLAGS (\Deleted)
	// Expected responses:
	// S: * 2 FETCH (FLAGS (\Deleted \Seen))
	// S: * 3 FETCH (FLAGS (\Deleted))
	// S: * 4 FETCH (FLAGS (\Deleted \Flagged \Seen))
	// S: A003 OK STORE completed
	srv.HandleStore(conn, "A003", []string{"A003", "STORE", "2:4", "+FLAGS", "(\\Deleted)"}, state)

	response := conn.GetWrittenData()

	// All should have \Deleted added
	lines := strings.Split(response, "\r\n")
	foundMsg2, foundMsg3, foundMsg4 := false, false, false

	for _, line := range lines {
		if strings.Contains(line, "* 2 FETCH") {
			foundMsg2 = true
			// Should have both \Deleted and \Seen
			if !strings.Contains(line, "\\Deleted") || !strings.Contains(line, "\\Seen") {
				t.Errorf("Message 2 should have \\Deleted and \\Seen, got: %s", line)
			}
		}
		if strings.Contains(line, "* 3 FETCH") {
			foundMsg3 = true
			// Should have only \Deleted (no prior flags)
			if !strings.Contains(line, "\\Deleted") {
				t.Errorf("Message 3 should have \\Deleted, got: %s", line)
			}
		}
		if strings.Contains(line, "* 4 FETCH") {
			foundMsg4 = true
			// Should have \Deleted, \Flagged, and \Seen
			if !strings.Contains(line, "\\Deleted") || !strings.Contains(line, "\\Flagged") || !strings.Contains(line, "\\Seen") {
				t.Errorf("Message 4 should have \\Deleted, \\Flagged, and \\Seen, got: %s", line)
			}
		}
	}

	if !foundMsg2 || !foundMsg3 || !foundMsg4 {
		t.Errorf("Expected FETCH responses for messages 2, 3, and 4")
	}

	_ = msg1ID
	_ = msg3ID
}

// TestStoreCommand_MultipleFlags tests STORE with multiple flags
func TestStoreCommand_MultipleFlags(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}

	// Add multiple flags at once
	srv.HandleStore(conn, "S009", []string{"S009", "STORE", "1", "+FLAGS", "(\\Seen", "\\Deleted", "\\Flagged)"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "\\Seen") || !strings.Contains(response, "\\Deleted") || !strings.Contains(response, "\\Flagged") {
		t.Errorf("Expected all three flags, got: %s", response)
	}
}

// TestStoreCommand_InvalidDataItem tests STORE with invalid data item
func TestStoreCommand_InvalidDataItem(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")
	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}

	srv.HandleStore(conn, "S010", []string{"S010", "STORE", "1", "INVALID", "(\\Seen)"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "S010 BAD") {
		t.Errorf("Expected BAD response for invalid data item, got: %s", response)
	}
}

// TestStoreCommand_BadSyntax tests STORE with missing arguments
func TestStoreCommand_BadSyntax(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}

	// Missing flags argument
	srv.HandleStore(conn, "S011", []string{"S011", "STORE", "1", "FLAGS"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "S011 BAD") {
		t.Errorf("Expected BAD response for missing arguments, got: %s", response)
	}
}

// TestStoreCommand_NoRecentFlag tests that \Recent flag cannot be set by client
func TestStoreCommand_NoRecentFlag(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	msgID := server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Try to set \Recent (should be ignored)
	srv.HandleStore(conn, "S012", []string{"S012", "STORE", "1", "FLAGS", "(\\Recent", "\\Seen)"}, state)

	response := conn.GetWrittenData()
	// \Recent should NOT appear in flags (server-managed only)
	// But \Seen should be there
	if !strings.Contains(response, "\\Seen") {
		t.Errorf("Expected \\Seen flag, got: %s", response)
	}

	// Verify in database - \Recent should not be there
	var flags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID).Scan(&flags); err != nil {
		t.Fatalf("Failed to query flags: %v", err)
	}
	if strings.Contains(flags, "\\Recent") {
		t.Errorf("\\Recent flag should not be settable by client, got: %s", flags)
	}
}

// TestStoreCommand_FlagsPreservesRecent tests that STORE FLAGS keeps the session's \Recent
func TestStoreCommand_FlagsPreservesRecent(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	msgID := server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")
	server.UpdateMessageFlags(t, database, "testuser", msgID, `\Recent`)

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	srv.HandleStore(conn, "S012B", []string{"S012B", "STORE", "1", "FLAGS", "(\\Seen)"}, state)

	var flags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID).Scan(&flags); err != nil {
		t.Fatalf("Failed to query flags: %v", err)
	}
	// The session claimed \Recent when it loaded the mailbox, so it keeps it.
	if resp := conn.GetWrittenData(); !strings.Contains(resp, `\Recent`) {
		t.Errorf("Expected \\Recent to be preserved by STORE FLAGS, got: %q", resp)
	}
	if !strings.Contains(flags, `\Seen`) {
		t.Errorf("Expected \\Seen to be set by STORE FLAGS, got: %q", flags)
	}
}

// TestStoreCommand_EmptyFlags tests STORE FLAGS with empty flag list
func TestStoreCommand_EmptyFlags(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	msgID := server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// Set some initial flags
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Seen \Flagged' WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID); err != nil {
		t.Fatalf("Failed to set initial flags: %v", err)
	}

	// Clear all flags
	srv.HandleStore(conn, "S013", []string{"S013", "STORE", "1", "FLAGS", "()"}, state)

	response := conn.GetWrittenData()
	// Should have empty flags
	if !strings.Contains(response, "FLAGS ()") {
		t.Errorf("Expected empty flags, got: %s", response)
	}

	// Verify in database
	var flags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID).Scan(&flags); err != nil {
		t.Fatalf("Failed to query flags: %v", err)
	}
	if flags != "" {
		t.Errorf("Expected empty flags in database, got: %s", flags)
	}
}

// TestStoreCommand_TagHandling tests various tag formats
func TestStoreCommand_TagHandling(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Test", "sender@test.com", "testuser@localhost", "INBOX")
	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
	}

	testCases := []string{"A001", "store1", "TAG-123"}

	for _, tag := range testCases {
		t.Run("Tag "+tag, func(t *testing.T) {
			conn := server.NewMockConn()
			srv.HandleStore(conn, tag, []string{tag, "STORE", "1", "FLAGS", "(\\Seen)"}, state)

			response := conn.GetWrittenData()
			expectedCompletion := tag + " OK STORE completed"

			if !strings.Contains(response, expectedCompletion) {
				t.Errorf("Expected tag %s in completion, got: %s", tag, response)
			}
		})
	}
}

// TestSpamRestoration verifies that a message moved from another folder (e.g., Sent) to Spam
// is correctly restored to its original folder when the NonJunk flag is added.
func TestSpamRestoration(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")

	// Ensure Sent and Spam mailboxes exist
	server.CreateMailbox(t, database, "testuser", "Sent")
	server.CreateMailbox(t, database, "testuser", "Spam")

	sentMailboxID, _ := server.GetMailboxID(t, database, userID, "Sent")
	spamMailboxID, _ := server.GetMailboxID(t, database, userID, "Spam")

	// 1. Insert message into "Sent"
	msgID := server.InsertTestMail(t, database, "testuser", "Spam Test", "sender@test.com", "testuser@localhost", "Sent")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: sentMailboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// 2. Mark it as Junk
	srv.HandleStore(conn, "S001", []string{"S001", "STORE", "1", "+FLAGS", "(Junk)"}, state)

	// Verify it moved to Spam
	var currentMailboxID int64
	var prevMailboxID sql.NullInt64
	err := userDB.QueryRow("SELECT mailbox_id, previous_mailbox_id FROM message_mailbox WHERE message_id = ?", msgID).Scan(&currentMailboxID, &prevMailboxID)
	if err != nil {
		t.Fatalf("Failed to query message status: %v", err)
	}

	if currentMailboxID != spamMailboxID {
		t.Errorf("Expected message to be in Spam (%d), but it is in %d", spamMailboxID, currentMailboxID)
	}
	if !prevMailboxID.Valid || prevMailboxID.Int64 != sentMailboxID {
		t.Errorf("Expected previous_mailbox_id to be Sent (%d), but got %v", sentMailboxID, prevMailboxID)
	}

	// 3. Mark it as NonJunk from Spam
	state.SelectedMailboxID = spamMailboxID
	conn.Reset()
	srv.HandleStore(conn, "S002", []string{"S002", "STORE", "1", "+FLAGS", "(NonJunk)"}, state)

	// Verify it moved back to Sent
	err = userDB.QueryRow("SELECT mailbox_id FROM message_mailbox WHERE message_id = ?", msgID).Scan(&currentMailboxID)
	if err != nil {
		t.Fatalf("Failed to query message status after restoration: %v", err)
	}

	if currentMailboxID != sentMailboxID {
		t.Errorf("Expected message to be restored to Sent (%d), but it is in %d", sentMailboxID, currentMailboxID)
	}
}

// TestSpamDefaultRestoreToInbox verifies that a message with no recorded previous folder history
// (e.g., delivered directly to Spam) defaults to INBOX when the NonJunk flag is added.
func TestSpamDefaultRestoreToInbox(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.CreateMailbox(t, database, "testuser", "Spam")

	spamMailboxID, _ := server.GetMailboxID(t, database, userID, "Spam")
	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	// 1. Insert message directly into "Spam" without previous_mailbox_id
	msgID := server.InsertTestMail(t, database, "testuser", "Inbox Test", "sender@test.com", "testuser@localhost", "Spam")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: spamMailboxID,
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)

	// 2. Mark it as NonJunk
	srv.HandleStore(conn, "S003", []string{"S003", "STORE", "1", "+FLAGS", "(NonJunk)"}, state)

	// Verify it moved to INBOX
	var currentMailboxID int64
	err := userDB.QueryRow("SELECT mailbox_id FROM message_mailbox WHERE message_id = ?", msgID).Scan(&currentMailboxID)
	if err != nil {
		t.Fatalf("Failed to query message status: %v", err)
	}

	if currentMailboxID != inboxID {
		t.Errorf("Expected message to move to INBOX (%d) by default, but it is in %d", inboxID, currentMailboxID)
	}
}

// TestSpamRestoration_SetsRecentFlagInDestination verifies that moving mail to Spam and
// restoring it from Spam marks the destination row with \Recent so NOOP reports it.
func TestSpamRestoration_SetsRecentFlagInDestination(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.CreateMailbox(t, database, "testuser", "Spam")

	inboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")
	spamMailboxID, _ := server.GetMailboxID(t, database, userID, "Spam")

	// Deliver message into INBOX and clear \Recent so it starts non-recent
	msgID := server.InsertTestMail(t, database, "testuser", "Restore Recent", "sender@test.com", "testuser@localhost", "INBOX")
	userDB := server.GetUserDBByID(t, database, userID)
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Seen' WHERE message_id = ? AND mailbox_id = ?`, msgID, inboxID); err != nil {
		t.Fatalf("Failed to set initial flags: %v", err)
	}

	// Move to Spam via STORE +FLAGS (Junk)
	storeConn := server.NewMockConn()
	storeState := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		Email:             "testuser@localhost",
		SelectedMailboxID: inboxID,
	}
	srv.HandleStore(storeConn, "S100", []string{"S100", "STORE", "1", "+FLAGS", "(Junk)"}, storeState)

	var spamFlags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ? AND mailbox_id = ?`, msgID, spamMailboxID).Scan(&spamFlags); err != nil {
		t.Fatalf("Failed to query Spam flags: %v", err)
	}
	if !strings.Contains(spamFlags, `\Recent`) {
		t.Errorf("Expected \\Recent flag in Spam after Junk move, got %q", spamFlags)
	}

	// Clear \Recent in Spam (as if Spam had been SELECTed) before restoring
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\Seen Junk' WHERE message_id = ? AND mailbox_id = ?`, msgID, spamMailboxID); err != nil {
		t.Fatalf("Failed to clear Spam \\Recent flag: %v", err)
	}

	// A second client watches INBOX (currently empty)
	inboxWatcher := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		Email:             "testuser@localhost",
		SelectedFolder:    "INBOX",
		SelectedMailboxID: inboxID,
		ViewMailboxID:     inboxID,
		UIDs:              []int64{},
	}

	// Restore from Spam via STORE +FLAGS (NonJunk)
	storeState.SelectedMailboxID = spamMailboxID
	storeConn.Reset()
	srv.HandleStore(storeConn, "S101", []string{"S101", "STORE", "1", "+FLAGS", "(NonJunk)"}, storeState)

	var restoredFlags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ? AND mailbox_id = ?`, msgID, inboxID).Scan(&restoredFlags); err != nil {
		t.Fatalf("Failed to query restored INBOX flags: %v", err)
	}
	if !strings.Contains(restoredFlags, `\Recent`) {
		t.Errorf("Expected \\Recent flag in INBOX after NonJunk restore, got %q", restoredFlags)
	}
	if !strings.Contains(restoredFlags, `\Seen`) || !strings.Contains(restoredFlags, "NonJunk") {
		t.Errorf("Expected existing flags preserved on restore, got %q", restoredFlags)
	}

	// Watching client polls INBOX with NOOP and should receive * 1 EXISTS and * 1 RECENT
	noopConn := server.NewMockConn()
	srv.HandleNoop(noopConn, "N100", []string{"N100", "NOOP"}, inboxWatcher)
	noopResp := noopConn.GetWrittenData()
	if !strings.Contains(noopResp, "* 1 EXISTS") {
		t.Errorf("Expected * 1 EXISTS after restore, got: %s", noopResp)
	}
	if !strings.Contains(noopResp, "* 1 RECENT") {
		t.Errorf("Expected * 1 RECENT after restore, got: %s", noopResp)
	}
}

// A message moved to Spam takes its UID from uid_next, like any other new
// message, so a UID is never handed out twice.
func TestJunkMoveAdvancesUIDNext(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	state := server.SetupAuthenticatedState(t, srv, "testuser")
	database := server.GetDatabaseFromServer(srv)
	server.CreateMailbox(t, database, "testuser", "Spam")
	server.InsertTestMail(t, database, "testuser", "m1", "a@example.com", "testuser@localhost", "INBOX")
	srv.HandleSelect(server.NewMockConn(), "S", []string{"S", "SELECT", "INBOX"}, state)
	srv.HandleStore(server.NewMockConn(), "T", []string{"T", "STORE", "1", "+FLAGS", "(Junk)"}, state)

	userDB := server.GetUserDBByID(t, database, state.UserID)
	var maxUID, uidNext int64
	if err := userDB.QueryRow(`SELECT COALESCE(MAX(mm.uid), 0), m.uid_next FROM mailboxes m
		LEFT JOIN message_mailbox mm ON mm.mailbox_id = m.id WHERE m.name = 'Spam'`).Scan(&maxUID, &uidNext); err != nil {
		t.Fatal(err)
	}
	if maxUID == 0 || uidNext <= maxUID {
		t.Fatalf("Spam has UID %d but uid_next %d", maxUID, uidNext)
	}
}

func TestStoreCommand_CaseInsensitiveKeywordAddRemove(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	database := server.GetDatabaseFromServer(srv)
	state := server.SetupAuthenticatedState(t, srv, "testuser")

	msgID := server.InsertTestMail(t, database, "testuser", "Keyword Test", "sender@example.com", "testuser@localhost", "INBOX")
	mailboxID, err := server.GetMailboxID(t, database, state.UserID, "INBOX")
	if err != nil {
		t.Fatalf("Failed to get INBOX id: %v", err)
	}
	userDB := server.GetUserDBByID(t, database, state.UserID)
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '$Important \Seen' WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID); err != nil {
		t.Fatalf("Failed to seed flags: %v", err)
	}

	srv.HandleSelect(server.NewMockConn(), "S0", []string{"S0", "SELECT", "INBOX"}, state)

	conn := server.NewMockConn()
	srv.HandleStore(conn, "S1", []string{"S1", "STORE", "1", "+FLAGS", "($important)"}, state)
	var flags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID).Scan(&flags); err != nil {
		t.Fatalf("Failed to read flags after +FLAGS: %v", err)
	}
	if flags != `$Important \Seen` {
		t.Errorf("Expected no duplicate keyword after +FLAGS ($important), got %q", flags)
	}

	conn.ClearWriteBuffer()
	srv.HandleStore(conn, "S2", []string{"S2", "STORE", "1", "-FLAGS", "($important)"}, state)
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ? AND mailbox_id = ?`, msgID, mailboxID).Scan(&flags); err != nil {
		t.Fatalf("Failed to read flags after -FLAGS: %v", err)
	}
	if flags != `\Seen` {
		t.Errorf("Expected $Important removed by -FLAGS ($important), got %q", flags)
	}
}

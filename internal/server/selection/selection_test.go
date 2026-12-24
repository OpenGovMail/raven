package selection_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"raven/internal/db"
	"raven/internal/models"
	"raven/internal/server"
)

// ============================================================================
// SELECT Command Tests
// ============================================================================

func TestSelectCommand_Unauthenticated(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	state := &models.ClientState{
		Authenticated: false,
	}

	srv.HandleSelect(conn, "A001", []string{"A001", "SELECT", "INBOX"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A001 NO Please authenticate first") {
		t.Errorf("Expected authentication error, got: %s", response)
	}
}

func TestSelectCommand_MissingFolderName(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleSelect(conn, "A002", []string{"A002", "SELECT"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A002 BAD SELECT requires folder name") {
		t.Errorf("Expected BAD response for missing folder, got: %s", response)
	}
}

func TestSelectCommand_NonExistentMailbox(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleSelect(conn, "A003", []string{"A003", "SELECT", "NonExistent"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A003 NO [TRYCREATE] Mailbox does not exist") {
		t.Errorf("Expected TRYCREATE error, got: %s", response)
	}
}

func TestSelectCommand_Success(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Test Subject", "sender@test.com", "testuser@localhost", "INBOX")

	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleSelect(conn, "A004", []string{"A004", "SELECT", "INBOX"}, state)

	response := conn.GetWrittenData()

	// Check for required responses per RFC 3501
	if !strings.Contains(response, "* FLAGS") {
		t.Errorf("Missing FLAGS response, got: %s", response)
	}
	if !strings.Contains(response, "EXISTS") {
		t.Errorf("Missing EXISTS response, got: %s", response)
	}
	if !strings.Contains(response, "RECENT") {
		t.Errorf("Missing RECENT response, got: %s", response)
	}
	if !strings.Contains(response, "UIDVALIDITY") {
		t.Errorf("Missing UIDVALIDITY response, got: %s", response)
	}
	if !strings.Contains(response, "UIDNEXT") {
		t.Errorf("Missing UIDNEXT response, got: %s", response)
	}
	if !strings.Contains(response, "PERMANENTFLAGS") {
		t.Errorf("Missing PERMANENTFLAGS response, got: %s", response)
	}
	if !strings.Contains(response, "A004 OK [READ-WRITE] SELECT completed") {
		t.Errorf("Expected successful SELECT completion, got: %s", response)
	}

	// Verify state is updated
	if state.SelectedMailboxID == 0 {
		t.Error("SelectedMailboxID should be set")
	}
	if state.SelectedFolder != "INBOX" {
		t.Errorf("Expected SelectedFolder to be INBOX, got: %s", state.SelectedFolder)
	}
}

func TestSelectCommand_WithQuotedName(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleSelect(conn, "A005", []string{"A005", "SELECT", "\"INBOX\""}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A005 OK [READ-WRITE] SELECT completed") {
		t.Errorf("Expected successful SELECT with quoted name, got: %s", response)
	}
	// Folder name should be stripped of quotes
	if state.SelectedFolder != "INBOX" {
		t.Errorf("Expected SelectedFolder to be INBOX, got: %s", state.SelectedFolder)
	}
}

func TestSelectCommand_EmptyMailbox(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleSelect(conn, "A006", []string{"A006", "SELECT", "INBOX"}, state)

	response := conn.GetWrittenData()
	// Empty mailbox should have 0 EXISTS and 0 RECENT
	if !strings.Contains(response, "* 0 EXISTS") {
		t.Errorf("Expected 0 EXISTS for empty mailbox, got: %s", response)
	}
	if !strings.Contains(response, "* 0 RECENT") {
		t.Errorf("Expected 0 RECENT for empty mailbox, got: %s", response)
	}
	if !strings.Contains(response, "A006 OK [READ-WRITE] SELECT completed") {
		t.Errorf("Expected successful completion, got: %s", response)
	}
}

func TestSelectCommand_MultipleMessages(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Message 1", "sender@test.com", "testuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "testuser", "Message 2", "sender@test.com", "testuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "testuser", "Message 3", "sender@test.com", "testuser@localhost", "INBOX")

	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleSelect(conn, "A007", []string{"A007", "SELECT", "INBOX"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "* 3 EXISTS") {
		t.Errorf("Expected 3 EXISTS, got: %s", response)
	}
}

func TestSelectCommand_StateTracking(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Message 1", "sender@test.com", "testuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "testuser", "Message 2", "sender@test.com", "testuser@localhost", "INBOX")

	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleSelect(conn, "A008", []string{"A008", "SELECT", "INBOX"}, state)

	// Verify state tracking fields are set
	if len(state.UIDs) != 2 {
		t.Errorf("Expected 2 messages in view, got: %v", state.UIDs)
	}
	if state.UIDValidity == 0 {
		t.Error("UIDValidity should be set")
	}
	if state.UIDNext == 0 {
		t.Error("UIDNext should be set")
	}
}

// ============================================================================
// EXAMINE Command Tests
// ============================================================================

func TestSelectCommand_ClearsRecentAfterReporting(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	messageID := server.InsertTestMail(t, database, "testuser", "Recent", "sender@test.com", "testuser@localhost", "INBOX")
	server.UpdateMessageFlags(t, database, "testuser", messageID, `\Recent`)

	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleSelect(conn, "A012", []string{"A012", "SELECT", "INBOX"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "* 1 RECENT") {
		t.Errorf("Expected 1 RECENT, got: %s", response)
	}

	userDB := server.GetUserDB(t, srv, "testuser@localhost")
	var flags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ?`, messageID).Scan(&flags); err != nil {
		t.Fatalf("Failed to query flags: %v", err)
	}
	if strings.Contains(flags, `\Recent`) {
		t.Errorf("Expected recent flag cleared after SELECT, got %q", flags)
	}
}

func TestExamineCommand_LeavesRecentIntact(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	messageID := server.InsertTestMail(t, database, "testuser", "Recent", "sender@test.com", "testuser@localhost", "INBOX")
	server.UpdateMessageFlags(t, database, "testuser", messageID, `\Recent`)

	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleExamine(conn, "A013", []string{"A013", "EXAMINE", "INBOX"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "* 1 RECENT") {
		t.Errorf("Expected 1 RECENT, got: %s", response)
	}

	userDB := server.GetUserDB(t, srv, "testuser@localhost")
	var flags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ?`, messageID).Scan(&flags); err != nil {
		t.Fatalf("Failed to query flags: %v", err)
	}
	if !strings.Contains(flags, `\Recent`) {
		t.Errorf("Expected recent flag to remain after EXAMINE, got %q", flags)
	}
}

type writeHookConn struct {
	*server.MockConn
	onWrite func(data string)
}

func (c *writeHookConn) Write(b []byte) (int, error) {
	n, err := c.MockConn.Write(b)
	if c.onWrite != nil {
		c.onWrite(string(b))
	}
	return n, err
}

func TestSelectCommand_DoesNotClearConcurrentArrivalDuringResponseWrite(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	firstMsgID := server.InsertTestMail(t, database, "testuser", "Initial", "sender@test.com", "testuser@localhost", "INBOX")
	server.UpdateMessageFlags(t, database, "testuser", firstMsgID, `\Recent`)

	var secondMsgID int64
	delivered := false
	baseConn := server.NewMockConn()
	conn := &writeHookConn{
		MockConn: baseConn,
		onWrite: func(data string) {
			if !delivered && strings.Contains(data, "RECENT") {
				delivered = true
				secondMsgID = server.InsertTestMail(t, database, "testuser", "Concurrent", "sender@test.com", "testuser@localhost", "INBOX")
				server.UpdateMessageFlags(t, database, "testuser", secondMsgID, `\Recent`)
			}
		},
	}

	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleSelect(conn, "A014", []string{"A014", "SELECT", "INBOX"}, state)

	response := baseConn.GetWrittenData()
	if !strings.Contains(response, "* 1 EXISTS") {
		t.Errorf("Expected 1 EXISTS, got: %s", response)
	}
	if !strings.Contains(response, "* 1 RECENT") {
		t.Errorf("Expected 1 RECENT, got: %s", response)
	}
	if !delivered {
		t.Fatalf("Expected write hook to deliver concurrent message")
	}

	userDB := server.GetUserDB(t, srv, "testuser@localhost")
	var firstFlags, secondFlags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ?`, firstMsgID).Scan(&firstFlags); err != nil {
		t.Fatalf("Failed to query first message flags: %v", err)
	}
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ?`, secondMsgID).Scan(&secondFlags); err != nil {
		t.Fatalf("Failed to query second message flags: %v", err)
	}
	if strings.Contains(strings.ToLower(firstFlags), `\recent`) {
		t.Errorf("Expected first message \\Recent to be cleared, got %q", firstFlags)
	}
	if secondFlags != `\Recent` {
		t.Errorf("Expected concurrent arrival to keep \\Recent, got %q", secondFlags)
	}
}

func TestSelectCommand_ClearsMixedCaseRecentFlags(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	msgLower := server.InsertTestMail(t, database, "testuser", "Lower", "sender@test.com", "testuser@localhost", "INBOX")
	msgUpper := server.InsertTestMail(t, database, "testuser", "Upper", "sender@test.com", "testuser@localhost", "INBOX")
	server.UpdateMessageFlags(t, database, "testuser", msgLower, `\Seen \recent`)
	server.UpdateMessageFlags(t, database, "testuser", msgUpper, `\RECENT \RecentCustom`)

	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleSelect(conn, "A015", []string{"A015", "SELECT", "INBOX"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "* 2 RECENT") {
		t.Errorf("Expected 2 RECENT for mixed-case flags, got: %s", response)
	}

	userDB := server.GetUserDB(t, srv, "testuser@localhost")
	var lowerFlags, upperFlags string
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ?`, msgLower).Scan(&lowerFlags); err != nil {
		t.Fatalf("Failed to query msgLower flags: %v", err)
	}
	if err := userDB.QueryRow(`SELECT flags FROM message_mailbox WHERE message_id = ?`, msgUpper).Scan(&upperFlags); err != nil {
		t.Fatalf("Failed to query msgUpper flags: %v", err)
	}
	if lowerFlags != `\Seen` {
		t.Errorf("Expected msgLower flags %q, got %q", `\Seen`, lowerFlags)
	}
	if upperFlags != `\RecentCustom` {
		t.Errorf("Expected msgUpper flags %q, got %q", `\RecentCustom`, upperFlags)
	}

	// Subsequent SELECT should report 0 RECENT.
	conn2 := server.NewMockConn()
	srv.HandleSelect(conn2, "A016", []string{"A016", "SELECT", "INBOX"}, state)
	if !strings.Contains(conn2.GetWrittenData(), "* 0 RECENT") {
		t.Errorf("Expected 0 RECENT on second SELECT, got: %s", conn2.GetWrittenData())
	}
}

func TestExamineCommand_Success(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Test Subject", "sender@test.com", "testuser@localhost", "INBOX")

	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleExamine(conn, "A009", []string{"A009", "EXAMINE", "INBOX"}, state)

	response := conn.GetWrittenData()

	// EXAMINE should return READ-ONLY
	if !strings.Contains(response, "A009 OK [READ-ONLY] EXAMINE completed") {
		t.Errorf("Expected READ-ONLY completion for EXAMINE, got: %s", response)
	}

	// EXAMINE should have empty PERMANENTFLAGS
	if !strings.Contains(response, "[PERMANENTFLAGS ()]") {
		t.Errorf("Expected empty PERMANENTFLAGS for EXAMINE, got: %s", response)
	}

	// Should still have FLAGS response
	if !strings.Contains(response, "* FLAGS") {
		t.Errorf("Missing FLAGS response, got: %s", response)
	}
}

func TestExamineCommand_Unauthenticated(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	state := &models.ClientState{
		Authenticated: false,
	}

	srv.HandleExamine(conn, "A010", []string{"A010", "EXAMINE", "INBOX"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A010 NO Please authenticate first") {
		t.Errorf("Expected authentication error, got: %s", response)
	}
}

func TestExamineCommand_MissingFolderName(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	srv.HandleExamine(conn, "A011", []string{"A011", "EXAMINE"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A011 BAD EXAMINE requires folder name") {
		t.Errorf("Expected BAD response for missing folder, got: %s", response)
	}
}

// ============================================================================
// CLOSE Command Tests
// ============================================================================

func TestCloseCommand_Unauthenticated(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	state := &models.ClientState{
		Authenticated: false,
	}

	srv.HandleClose(conn, "C001", []string{"C001", "CLOSE"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C001 NO Please authenticate first") {
		t.Errorf("Expected authentication error, got: %s", response)
	}
}

func TestCloseCommand_NoMailboxSelected(t *testing.T) {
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

	srv.HandleClose(conn, "C002", []string{"C002", "CLOSE"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C002 NO No mailbox selected") {
		t.Errorf("Expected no mailbox error, got: %s", response)
	}
}

func TestCloseCommand_Success(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Message 1", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
		SelectedFolder:    "INBOX",
		ViewMailboxID:     mailboxID,
		UIDs:              []int64{1},
		UIDValidity:       123,
		UIDNext:           456,
	}

	srv.HandleClose(conn, "C003", []string{"C003", "CLOSE"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C003 OK CLOSE completed") {
		t.Errorf("Expected successful CLOSE, got: %s", response)
	}

	// Verify state is reset to authenticated state
	if state.SelectedMailboxID != 0 {
		t.Error("SelectedMailboxID should be 0 after CLOSE")
	}
	if state.SelectedFolder != "" {
		t.Error("SelectedFolder should be empty after CLOSE")
	}
	if state.UIDs != nil || state.ViewMailboxID != 0 {
		t.Error("View should be cleared after CLOSE")
	}
	if state.UIDValidity != 0 {
		t.Error("UIDValidity should be 0 after CLOSE")
	}
	if state.UIDNext != 0 {
		t.Error("UIDNext should be 0 after CLOSE")
	}
	// Should still be authenticated
	if !state.Authenticated {
		t.Error("Should still be authenticated after CLOSE")
	}
}

func TestCloseCommand_NoExpungeResponses(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Message 1", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
		SelectedFolder:    "INBOX",
	}

	srv.HandleClose(conn, "C004", []string{"C004", "CLOSE"}, state)

	response := conn.GetWrittenData()
	// Per RFC 3501, CLOSE should not send EXPUNGE responses
	if strings.Contains(response, "EXPUNGE") {
		t.Errorf("CLOSE should not send EXPUNGE responses, got: %s", response)
	}
}

// ============================================================================
// UNSELECT Command Tests
// ============================================================================

func TestUnselectCommand_Unauthenticated(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	state := &models.ClientState{
		Authenticated: false,
	}

	srv.HandleUnselect(conn, "U001", []string{"U001", "UNSELECT"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "U001 NO Please authenticate first") {
		t.Errorf("Expected authentication error, got: %s", response)
	}
}

func TestUnselectCommand_NoMailboxSelected(t *testing.T) {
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

	srv.HandleUnselect(conn, "U002", []string{"U002", "UNSELECT"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "U002 NO No folder selected") {
		t.Errorf("Expected no folder error, got: %s", response)
	}
}

func TestUnselectCommand_Success(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Message 1", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
		SelectedFolder:    "INBOX",
		ViewMailboxID:     mailboxID,
		UIDs:              []int64{1},
		UIDValidity:       123,
		UIDNext:           456,
	}

	srv.HandleUnselect(conn, "U003", []string{"U003", "UNSELECT"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "U003 OK UNSELECT completed") {
		t.Errorf("Expected successful UNSELECT, got: %s", response)
	}

	// Verify state is reset (similar to CLOSE)
	if state.SelectedMailboxID != 0 {
		t.Error("SelectedMailboxID should be 0 after UNSELECT")
	}
	if state.SelectedFolder != "" {
		t.Error("SelectedFolder should be empty after UNSELECT")
	}
	if state.UIDs != nil || state.ViewMailboxID != 0 {
		t.Error("View should be cleared after UNSELECT")
	}
	if state.UIDValidity != 0 {
		t.Error("UIDValidity should be 0 after UNSELECT")
	}
	if state.UIDNext != 0 {
		t.Error("UIDNext should be 0 after UNSELECT")
	}
	// Should still be authenticated
	if !state.Authenticated {
		t.Error("Should still be authenticated after UNSELECT")
	}
}

func TestUnselectCommand_NoExpunge(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Message 1", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
		SelectedFolder:    "INBOX",
	}

	srv.HandleUnselect(conn, "U004", []string{"U004", "UNSELECT"}, state)

	response := conn.GetWrittenData()
	// UNSELECT should not expunge messages (unlike CLOSE)
	if strings.Contains(response, "EXPUNGE") {
		t.Errorf("UNSELECT should not send EXPUNGE responses, got: %s", response)
	}
}

func TestUnselectCommand_ExtraArguments(t *testing.T) {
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
		SelectedFolder:    "INBOX",
		ViewMailboxID:     mailboxID,
		UIDs:              []int64{1},
		UIDValidity:       123,
		UIDNext:           456,
	}

	srv.HandleUnselect(conn, "A1", []string{"A1", "UNSELECT", "extra"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "A1 BAD UNSELECT takes no arguments") {
		t.Errorf("Expected BAD response for extra arguments, got: %s", response)
	}
	if state.SelectedMailboxID != mailboxID {
		t.Errorf("Expected SelectedMailboxID to remain %d, got: %d", mailboxID, state.SelectedMailboxID)
	}
	if state.SelectedFolder != "INBOX" {
		t.Errorf("Expected SelectedFolder to remain INBOX, got: %s", state.SelectedFolder)
	}
	if len(state.UIDs) != 1 || state.UIDValidity != 123 || state.UIDNext != 456 {
		t.Error("Expected mailbox tracking state to remain unchanged after BAD UNSELECT")
	}
}

// ============================================================================
// Additional Coverage Tests
// ============================================================================

func TestCloseCommand_DeletesMarkedMessages(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")

	// Insert multiple messages
	msg1ID := server.InsertTestMail(t, database, "testuser", "Message 1", "sender@test.com", "testuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "testuser", "Message 2", "sender@test.com", "testuser@localhost", "INBOX")
	msg3ID := server.InsertTestMail(t, database, "testuser", "Message 3", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")
	userDB := server.GetUserDBByID(t, database, userID)

	// Mark messages 1 and 3 as deleted
	_, _ = userDB.Exec(`UPDATE message_mailbox SET flags = '\Deleted' WHERE message_id = ? AND mailbox_id = ?`, msg1ID, mailboxID)
	_, _ = userDB.Exec(`UPDATE message_mailbox SET flags = '\Deleted' WHERE message_id = ? AND mailbox_id = ?`, msg3ID, mailboxID)

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
		SelectedFolder:    "INBOX",
	}

	// Count messages before CLOSE
	var countBefore int
	_ = userDB.QueryRow(`SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?`, mailboxID).Scan(&countBefore)
	if countBefore != 3 {
		t.Fatalf("Expected 3 messages before CLOSE, got %d", countBefore)
	}

	srv.HandleClose(conn, "C005", []string{"C005", "CLOSE"}, state)

	response := conn.GetWrittenData()
	if !strings.Contains(response, "C005 OK CLOSE completed") {
		t.Errorf("Expected successful CLOSE, got: %s", response)
	}

	// Count messages after CLOSE - should have only 1 left (message 2)
	var countAfter int
	_ = userDB.QueryRow(`SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?`, mailboxID).Scan(&countAfter)
	if countAfter != 1 {
		t.Errorf("Expected 1 message after CLOSE (deleted messages removed), got %d", countAfter)
	}

	// Verify no messages with \Deleted flag remain
	var deletedCount int
	_ = userDB.QueryRow(`SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ? AND flags LIKE '%\\Deleted%'`, mailboxID).Scan(&deletedCount)
	if deletedCount != 0 {
		t.Errorf("Expected 0 deleted messages after CLOSE, got %d", deletedCount)
	}
}

func TestSelectCommand_SwitchingMailboxes(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Inbox Message", "sender@test.com", "testuser@localhost", "INBOX")
	server.InsertTestMail(t, database, "testuser", "Sent Message 1", "sender@test.com", "testuser@localhost", "Sent")
	server.InsertTestMail(t, database, "testuser", "Sent Message 2", "sender@test.com", "testuser@localhost", "Sent")

	state := &models.ClientState{
		Authenticated: true,
		UserID:        userID,
		Username:      "testuser",
	}

	// First, select INBOX
	srv.HandleSelect(conn, "A014", []string{"A014", "SELECT", "INBOX"}, state)
	response1 := conn.GetWrittenData()

	if !strings.Contains(response1, "* 1 EXISTS") {
		t.Errorf("Expected 1 message in INBOX, got: %s", response1)
	}
	if state.SelectedFolder != "INBOX" {
		t.Errorf("Expected SelectedFolder to be INBOX, got: %s", state.SelectedFolder)
	}

	firstMailboxID := state.SelectedMailboxID

	// Clear buffer and select Sent
	conn.ClearWriteBuffer()
	srv.HandleSelect(conn, "A015", []string{"A015", "SELECT", "Sent"}, state)
	response2 := conn.GetWrittenData()

	if !strings.Contains(response2, "* 2 EXISTS") {
		t.Errorf("Expected 2 messages in Sent, got: %s", response2)
	}
	if state.SelectedFolder != "Sent" {
		t.Errorf("Expected SelectedFolder to be Sent, got: %s", state.SelectedFolder)
	}

	// SelectedMailboxID should have changed
	if state.SelectedMailboxID == firstMailboxID {
		t.Error("SelectedMailboxID should change when switching mailboxes")
	}
}

func TestCloseCommand_DatabaseError(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	server.InsertTestMail(t, database, "testuser", "Message 1", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            999999, // Invalid user ID to trigger DB error
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
		SelectedFolder:    "INBOX",
	}

	srv.HandleClose(conn, "C006", []string{"C006", "CLOSE"}, state)

	response := conn.GetWrittenData()
	// Should complete even with DB error (per implementation)
	if !strings.Contains(response, "C006 OK CLOSE completed") {
		t.Errorf("Expected CLOSE to complete even with DB error, got: %s", response)
	}

	// State should still be reset
	if state.SelectedMailboxID != 0 {
		t.Error("SelectedMailboxID should be 0 after CLOSE")
	}
}

func TestCloseCommand_DeletedWholeFlag(t *testing.T) {
	srv := server.SetupTestServerSimple(t)
	conn := server.NewMockConn()
	database := server.GetDatabaseFromServer(srv)

	userID := server.CreateTestUser(t, database, "testuser")
	msg1ID := server.InsertTestMail(t, database, "testuser", "Custom Flag", "sender@test.com", "testuser@localhost", "INBOX")
	msg2ID := server.InsertTestMail(t, database, "testuser", "Lowercase Deleted", "sender@test.com", "testuser@localhost", "INBOX")

	mailboxID, _ := server.GetMailboxID(t, database, userID, "INBOX")
	userDB := server.GetUserDB(t, srv, "testuser@localhost")
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\DeletedCustom $Not\Deleted' WHERE mailbox_id = ? AND message_id = ?`, mailboxID, msg1ID); err != nil {
		t.Fatalf("Failed to set custom flags: %v", err)
	}
	if _, err := userDB.Exec(`UPDATE message_mailbox SET flags = '\deleted' WHERE mailbox_id = ? AND message_id = ?`, mailboxID, msg2ID); err != nil {
		t.Fatalf("Failed to set deleted flag: %v", err)
	}

	state := &models.ClientState{
		Authenticated:     true,
		UserID:            userID,
		Username:          "testuser",
		SelectedMailboxID: mailboxID,
		SelectedFolder:    "INBOX",
	}

	srv.HandleClose(conn, "C1", []string{"C1", "CLOSE"}, state)

	var remaining int
	if err := userDB.QueryRow(`SELECT COUNT(*) FROM message_mailbox WHERE mailbox_id = ?`, mailboxID).Scan(&remaining); err != nil {
		t.Fatalf("Failed to count remaining messages: %v", err)
	}
	if remaining != 1 {
		t.Errorf("Expected custom-flag message preserved and \\deleted expunged (1 remaining), got %d", remaining)
	}
}

func TestSelectCommand_FirstUnseen(t *testing.T) {
	type msgSpec struct {
		uid   int64
		flags *string
	}
	strPtr := func(s string) *string { return &s }

	tests := []struct {
		name       string
		cmd        string
		messages   []msgSpec
		wantUnseen int
	}{
		{
			name:       "empty mailbox omits UNSEEN",
			cmd:        "SELECT",
			messages:   nil,
			wantUnseen: 0,
		},
		{
			name: "all messages seen omits UNSEEN",
			cmd:  "SELECT",
			messages: []msgSpec{
				{uid: 1, flags: strPtr(`\Seen`)},
				{uid: 2, flags: strPtr(`\Answered \Seen`)},
			},
			wantUnseen: 0,
		},
		{
			name: "first message with empty flags is unseen",
			cmd:  "SELECT",
			messages: []msgSpec{
				{uid: 1, flags: strPtr("")},
				{uid: 2, flags: strPtr(`\Seen`)},
			},
			wantUnseen: 1,
		},
		{
			name: "first message with NULL flags is unseen",
			cmd:  "SELECT",
			messages: []msgSpec{
				{uid: 1, flags: nil},
				{uid: 2, flags: strPtr(`\Seen`)},
			},
			wantUnseen: 1,
		},
		{
			name: "non-contiguous UIDs return sequence number not UID",
			cmd:  "SELECT",
			messages: []msgSpec{
				{uid: 10, flags: strPtr(`\Seen`)},
				{uid: 25, flags: strPtr(`\Flagged \Seen`)},
				{uid: 42, flags: strPtr(`\Flagged`)},
				{uid: 99, flags: strPtr("")},
			},
			wantUnseen: 3,
		},
		{
			name: "case-insensitive seen flag is treated as seen",
			cmd:  "SELECT",
			messages: []msgSpec{
				{uid: 1, flags: strPtr(`\seen`)},
				{uid: 2, flags: strPtr(`\Answered \SEEN`)},
				{uid: 3, flags: strPtr(`\Draft`)},
			},
			wantUnseen: 3,
		},
		{
			name: "custom flag containing Seen substring is still unseen",
			cmd:  "SELECT",
			messages: []msgSpec{
				{uid: 1, flags: strPtr(`\Seen`)},
				{uid: 2, flags: strPtr(`\SeenCustom $Not\Seen`)},
			},
			wantUnseen: 2,
		},
		{
			name: "EXAMINE reports first unseen sequence number",
			cmd:  "EXAMINE",
			messages: []msgSpec{
				{uid: 5, flags: strPtr(`\Seen`)},
				{uid: 12, flags: strPtr(`\Recent`)},
			},
			wantUnseen: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := server.SetupTestServerSimple(t)
			database := server.GetDatabaseFromServer(srv)
			userID := server.CreateTestUser(t, database, "testuser")
			mailboxID, err := server.GetMailboxID(t, database, userID, "INBOX")
			if err != nil {
				t.Fatalf("Failed to get INBOX id: %v", err)
			}

			userDB := server.GetUserDB(t, srv, "testuser@localhost")
			if len(tt.messages) > 0 {
				msgID, err := db.CreateMessage(userDB, "Subject", "sender@test.com", "testuser@localhost", time.Now(), 100)
				if err != nil {
					t.Fatalf("Failed to create message: %v", err)
				}
				for _, m := range tt.messages {
					var flags any
					if m.flags != nil {
						flags = *m.flags
					}
					if _, err := userDB.Exec(
						`INSERT INTO message_mailbox (message_id, mailbox_id, uid, flags, internal_date) VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)`,
						msgID, mailboxID, m.uid, flags,
					); err != nil {
						t.Fatalf("Failed to insert message_mailbox uid=%d: %v", m.uid, err)
					}
				}
			}

			conn := server.NewMockConn()
			state := &models.ClientState{
				Authenticated: true,
				UserID:        userID,
				Username:      "testuser",
			}

			if tt.cmd == "EXAMINE" {
				srv.HandleExamine(conn, "A1", []string{"A1", "EXAMINE", "INBOX"}, state)
			} else {
				srv.HandleSelect(conn, "A1", []string{"A1", "SELECT", "INBOX"}, state)
			}

			response := conn.GetWrittenData()
			if tt.wantUnseen == 0 {
				if strings.Contains(response, "[UNSEEN ") {
					t.Errorf("Expected no UNSEEN response, got: %s", response)
				}
				return
			}

			wantLine := fmt.Sprintf("* OK [UNSEEN %d] Message %d is first unseen", tt.wantUnseen, tt.wantUnseen)
			if !strings.Contains(response, wantLine) {
				t.Errorf("Expected %q in response, got: %s", wantLine, response)
			}
		})
	}
}

func BenchmarkSelectFirstUnseen(b *testing.B) {
	dbManager, err := db.NewDBManager(b.TempDir())
	if err != nil {
		b.Fatalf("Failed to initialize DBManager: %v", err)
	}
	defer func() { _ = dbManager.Close() }()

	srv := server.TestServerWithDBManager(dbManager)
	const email = "bench@localhost"
	userDB, err := dbManager.GetUserDB(email)
	if err != nil {
		b.Fatalf("Failed to get user DB: %v", err)
	}
	mailboxID, err := db.GetMailboxByNamePerUser(userDB, "INBOX")
	if err != nil {
		b.Fatalf("Failed to get INBOX id: %v", err)
	}
	msgID, err := db.CreateMessage(userDB, "Bench", "sender@test.com", email, time.Now(), 100)
	if err != nil {
		b.Fatalf("Failed to create message: %v", err)
	}

	const totalMessages = 100000
	tx, err := userDB.Begin()
	if err != nil {
		b.Fatalf("Failed to begin tx: %v", err)
	}
	stmt, err := tx.Prepare(`INSERT INTO message_mailbox (message_id, mailbox_id, uid, flags, internal_date) VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)`)
	if err != nil {
		b.Fatalf("Failed to prepare insert: %v", err)
	}
	for uid := 1; uid <= totalMessages; uid++ {
		flags := `\Seen`
		if uid == 1 {
			flags = ""
		}
		if _, err := stmt.Exec(msgID, mailboxID, uid, flags); err != nil {
			b.Fatalf("Failed to insert uid=%d: %v", uid, err)
		}
	}
	_ = stmt.Close()
	if err := tx.Commit(); err != nil {
		b.Fatalf("Failed to commit: %v", err)
	}

	b.ResetTimer()
	for b.Loop() {
		conn := server.NewMockConn()
		state := &models.ClientState{
			Authenticated: true,
			Username:      "bench",
			Email:         email,
		}
		srv.HandleSelect(conn, "A1", []string{"A1", "SELECT", "INBOX"}, state)
		if !strings.Contains(conn.GetWrittenData(), "* OK [UNSEEN 1] Message 1 is first unseen") {
			b.Fatalf("Missing expected UNSEEN 1 in response: %s", conn.GetWrittenData())
		}
	}
}

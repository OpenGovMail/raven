package models

import "net"

type ClientState struct {
	Authenticated     bool
	SelectedFolder    string
	SelectedMailboxID int64 // Database ID of selected mailbox
	Conn              net.Conn
	Username          string // Local part of the email address (before @)
	Email             string // Full email address from IDP (username@domain)
	UserID            int64  // Deprecated: kept for backward-compatible tests
	DomainID          int64  // Deprecated: kept for backward-compatible tests
	// Mailbox state tracking for NOOP and other commands
	UIDValidity int64 // UID validity for selected mailbox
	UIDNext     int64 // Next UID for selected mailbox

	// The client's view of the selected mailbox: sequence number n is UIDs[n-1].
	// It only changes when the client is told, via EXISTS or EXPUNGE.
	UIDs          []int64
	ViewFlags     map[int64]string // last flags the client was told, by UID
	ViewMailboxID int64            // mailbox UIDs belongs to; 0 means not loaded
	Recent        map[int64]bool   // UIDs that are \Recent in this session
	ReadOnly      bool             // selected with EXAMINE
}

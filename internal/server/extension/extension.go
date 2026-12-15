package extension

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"raven/internal/blobstorage"
	"raven/internal/models"
	"raven/internal/server/utils"
)

// ServerDeps defines the dependencies that extension handlers need from the server
type ServerDeps interface {
	SendResponse(conn net.Conn, response string)
	GetUserDB(email string) (*sql.DB, error)
	GetS3Storage() *blobstorage.S3BlobStorage
}

// ===== NOOP =====

func HandleNoop(deps ServerDeps, conn net.Conn, tag string, parts []string, state *models.ClientState) {
	// RFC 3501: NOOP takes no arguments.
	if len(parts) > 2 {
		deps.SendResponse(conn, fmt.Sprintf("%s BAD NOOP takes no arguments", tag))
		return
	}

	// NOOP can be used before authentication
	// If authenticated and a folder is selected, check for mailbox updates
	// and send untagged responses per RFC 3501
	if state.Authenticated && state.SelectedMailboxID > 0 {
		// Get user database
		userDB, err := deps.GetUserDB(state.Email)
		if err != nil {
			deps.SendResponse(conn, fmt.Sprintf("%s OK NOOP completed", tag))
			return
		}

		_ = utils.SyncView(userDB, state, func(r string) { deps.SendResponse(conn, r) }, true)
	}

	// Always complete successfully per RFC 3501
	deps.SendResponse(conn, fmt.Sprintf("%s OK NOOP completed", tag))
}

// ===== IDLE =====

func HandleIdle(deps ServerDeps, conn net.Conn, tag string, parts []string, state *models.ClientState) {
	// RFC 2177: IDLE takes no arguments.
	if len(parts) > 2 {
		deps.SendResponse(conn, fmt.Sprintf("%s BAD IDLE takes no arguments", tag))
		return
	}

	if !state.Authenticated {
		deps.SendResponse(conn, fmt.Sprintf("%s NO Please authenticate first", tag))
		return
	}

	if state.SelectedMailboxID == 0 {
		deps.SendResponse(conn, fmt.Sprintf("%s NO No folder selected", tag))
		return
	}

	// Tell client we're entering idle mode
	deps.SendResponse(conn, "+ idling")

	buf := make([]byte, 4096)

	// Get user database
	userDB, err := deps.GetUserDB(state.Email)
	if err != nil {
		deps.SendResponse(conn, fmt.Sprintf("%s NO Database error", tag))
		return
	}

	send := func(r string) { deps.SendResponse(conn, r) }
	_ = utils.SyncView(userDB, state, send, true)
	for {
		// Poll every 500ms for changes to ensure responsive notifications
		time.Sleep(500 * time.Millisecond)
		_ = utils.SyncView(userDB, state, send, true)

		// Check if client sent DONE (non-blocking read)
		_ = conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		n, err := conn.Read(buf)
		var ne net.Error
		if err != nil && (!errors.As(err, &ne) || !ne.Timeout()) {
			return // the client is gone
		}
		if err == nil && strings.TrimSpace(strings.ToUpper(string(buf[:n]))) == "DONE" {
			deps.SendResponse(conn, fmt.Sprintf("%s OK IDLE terminated", tag))
			return
		}
	}
}

// ===== NAMESPACE =====

func HandleNamespace(deps ServerDeps, conn net.Conn, tag string, parts []string, state *models.ClientState) {
	// RFC 2342: NAMESPACE takes no arguments.
	if len(parts) > 2 {
		deps.SendResponse(conn, fmt.Sprintf("%s BAD NAMESPACE takes no arguments", tag))
		return
	}

	if !state.Authenticated {
		deps.SendResponse(conn, fmt.Sprintf("%s NO Please authenticate first", tag))
		return
	}

	// Send namespace response - simple single personal namespace
	deps.SendResponse(conn, `* NAMESPACE (("" "/")) NIL NIL`)
	deps.SendResponse(conn, fmt.Sprintf("%s OK NAMESPACE completed", tag))
}

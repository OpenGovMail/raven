package utils

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"raven/internal/models"
)

// SyncView brings the client's view of the selected mailbox up to date, sending
// EXPUNGE for messages that are gone and EXISTS for new ones. A view that is not
// loaded yet is loaded silently. EXPUNGE may not be sent while answering
// FETCH, STORE or SEARCH, so those pass reportExpunges=false and keep the gone
// messages in view until a later command.
func SyncView(userDB *sql.DB, state *models.ClientState, send func(string), reportExpunges bool) error {
	current, flags, err := mailboxUIDs(userDB, state.SelectedMailboxID)
	if err != nil {
		return err
	}
	if state.ViewMailboxID != state.SelectedMailboxID || state.UIDs == nil {
		state.UIDs, state.ViewFlags, state.ViewMailboxID = current, flags, state.SelectedMailboxID
		return nil
	}

	live := make(map[int64]bool, len(current))
	for _, uid := range current {
		live[uid] = true
	}
	if reportExpunges {
		// Each EXPUNGE renumbers the messages after it, so report against what is kept so far.
		kept := make([]int64, 0, len(state.UIDs))
		for _, uid := range state.UIDs {
			if live[uid] {
				kept = append(kept, uid)
			} else {
				send(fmt.Sprintf("* %d EXPUNGE", len(kept)+1))
				delete(state.ViewFlags, uid)
			}
		}
		state.UIDs = kept
	}

	var last int64
	if n := len(state.UIDs); n > 0 {
		last = state.UIDs[n-1]
	}
	added := 0
	for _, uid := range current {
		if uid > last {
			state.UIDs = append(state.UIDs, uid)
			added++
		}
	}
	if added > 0 {
		send(fmt.Sprintf("* %d EXISTS", len(state.UIDs)))
		recent := 0
		for _, f := range flags {
			if strings.Contains(f, `\Recent`) {
				recent++
			}
		}
		send(fmt.Sprintf("* %d RECENT", recent))
	}

	// Flags changed by other sessions.
	if state.ViewFlags == nil {
		state.ViewFlags = map[int64]string{}
	}
	for i, uid := range state.UIDs {
		f, ok := flags[uid]
		if !ok {
			continue
		}
		if old, known := state.ViewFlags[uid]; known && old != f {
			// With UID, so the reply is valid during UID commands too.
			send(fmt.Sprintf("* %d FETCH (UID %d FLAGS (%s))", i+1, uid, f))
		}
		state.ViewFlags[uid] = f
	}
	return nil
}

// NoteFlags records flags the client has just been sent, so SyncView does not repeat them.
func NoteFlags(state *models.ClientState, uid int64, flags string) {
	if state.ViewFlags != nil {
		state.ViewFlags[uid] = canonicalFlags(flags)
	}
}

// canonicalFlags orders flags so the same set always compares equal.
func canonicalFlags(flags string) string {
	f := strings.Fields(flags)
	sort.Strings(f)
	return strings.Join(f, " ")
}

// SeqOf returns the sequence number of uid in the client's view, or 0 if it is not there.
func SeqOf(state *models.ClientState, uid int64) int {
	i := sort.Search(len(state.UIDs), func(i int) bool { return state.UIDs[i] >= uid })
	if i < len(state.UIDs) && state.UIDs[i] == uid {
		return i + 1
	}
	return 0
}

// ResetView forgets the view, for when the client leaves or re-selects a mailbox.
func ResetView(state *models.ClientState) {
	state.UIDs, state.ViewFlags, state.ViewMailboxID = nil, nil, 0
}

func mailboxUIDs(userDB *sql.DB, mailboxID int64) ([]int64, map[int64]string, error) {
	rows, err := userDB.Query(`SELECT uid, flags FROM message_mailbox WHERE mailbox_id = ? ORDER BY uid`, mailboxID)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	uids := []int64{}
	flags := map[int64]string{}
	for rows.Next() {
		var uid int64
		var f sql.NullString
		if err := rows.Scan(&uid, &f); err != nil {
			return nil, nil, err
		}
		uids = append(uids, uid)
		flags[uid] = canonicalFlags(f.String)
	}
	return uids, flags, rows.Err()
}

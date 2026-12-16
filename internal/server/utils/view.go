package utils

import (
	"database/sql"
	"fmt"
	"log"
	"slices"
	"sort"
	"strconv"
	"strings"

	"raven/internal/db"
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
		state.Recent = map[int64]bool{}
		if n := len(current); n > 0 {
			claimRecent(userDB, state, 0, current[n-1])
		}
		return nil
	}
	if state.Recent == nil {
		state.Recent = map[int64]bool{}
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
				delete(state.Recent, uid)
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
		claimRecent(userDB, state, last, state.UIDs[len(state.UIDs)-1])
		send(fmt.Sprintf("* %d EXISTS", len(state.UIDs)))
		send(fmt.Sprintf("* %d RECENT", len(state.Recent)))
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
			send(fmt.Sprintf("* %d FETCH (UID %d FLAGS (%s))", i+1, uid, SessionFlags(state, uid, f)))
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

// SessionFlags is a message's stored flags as this session sees them: \Recent
// belongs to the session that was first told about the message.
func SessionFlags(state *models.ClientState, uid int64, flags string) string {
	f := strings.Fields(canonicalFlags(flags))
	if state.Recent[uid] {
		f = append(f, `\Recent`)
	}
	return strings.Join(f, " ")
}

// claimRecent gives this session \Recent for the messages with after < uid <= upto.
// A read-write session claims the flag, removing it from storage so no other
// session gets it; a read-only one only looks.
func claimRecent(userDB *sql.DB, state *models.ClientState, after, upto int64) {
	uids, err := db.ClaimRecentPerUser(userDB, state.SelectedMailboxID, after, upto, !state.ReadOnly)
	if err != nil {
		// The flags stay stored, so the next session to select the mailbox gets them.
		log.Printf("Failed to claim \\Recent in mailbox %d: %v", state.SelectedMailboxID, err)
	}
	for _, uid := range uids {
		state.Recent[uid] = true
	}
}

// canonicalFlags orders flags so the same set always compares equal. \Recent is
// per session, so it is left out.
func canonicalFlags(flags string) string {
	var f []string
	for _, flag := range strings.Fields(flags) {
		if !strings.EqualFold(flag, `\Recent`) {
			f = append(f, flag)
		}
	}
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
	state.UIDs, state.ViewFlags, state.ViewMailboxID, state.Recent = nil, nil, 0, nil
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

// UIDsInView returns the UIDs in the client's view that set names, in order;
// * is the highest UID the client has been told about.
func UIDsInView(set string, state *models.ClientState) []int {
	n := len(state.UIDs)
	if n == 0 {
		return nil
	}
	num := func(s string) int64 {
		if s == "*" {
			return state.UIDs[n-1]
		}
		v, _ := strconv.ParseInt(s, 10, 64)
		return v
	}
	var out []int
	for _, part := range strings.Split(set, ",") {
		lo, hi, isRange := strings.Cut(part, ":")
		a, b := num(lo), num(lo)
		if isRange {
			b = num(hi)
		}
		if a > b {
			a, b = b, a
		}
		if a <= 0 {
			continue
		}
		for i := sort.Search(n, func(i int) bool { return state.UIDs[i] >= a }); i < n && state.UIDs[i] <= b; i++ {
			out = append(out, int(state.UIDs[i]))
		}
	}
	slices.Sort(out) // parts may overlap or come in any order
	return slices.Compact(out)
}

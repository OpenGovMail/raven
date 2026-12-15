package db

import (
	"database/sql"
	"net/url"
)

// busyTimeoutMillis is how long a connection waits for a lock held by another connection, such as
// an online backup, before it fails with "database is locked".
const busyTimeoutMillis = "5000"

// openSQLite opens the SQLite database at path with the settings every Raven connection needs.
//
// The settings go in the connection string rather than in a PRAGMA run after opening, so the
// driver applies them to every connection in the pool, not just the first one:
//
//   - foreign_keys=ON enforces the schema's foreign keys.
//   - busy_timeout makes a write wait for another connection's lock instead of failing at once.
//   - journal_mode=WAL lets readers and a writer work at the same time, so a backup that holds a
//     read transaction does not block delivery or IMAP writes. In WAL mode recent commits live in
//     the "-wal" file next to the database until a checkpoint, so a file-level backup must copy it
//     too. The SQLite online backup API handles this on its own.
func openSQLite(path string) (*sql.DB, error) {
	params := url.Values{}
	params.Set("_foreign_keys", "on")
	params.Set("_busy_timeout", busyTimeoutMillis)
	params.Set("_journal_mode", "WAL")

	return sql.Open("sqlite3", sqliteDSN(path, params))
}

// sqliteDSN builds a "file:" URI for path. The path is percent-encoded, so a mailbox name that
// contains "?", "#" or "%" cannot be mistaken for the start of the parameters.
func sqliteDSN(path string, params url.Values) string {
	return "file:" + (&url.URL{Path: path}).EscapedPath() + "?" + params.Encode()
}

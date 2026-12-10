package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// holdReadTransaction opens path on its own connection, as a backup tool would, and holds a read
// transaction on it until the test ends.
func holdReadTransaction(t *testing.T, path, table string) {
	t.Helper()

	reader, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("failed to open reader: %v", err)
	}
	t.Cleanup(func() { _ = reader.Close() })

	tx, err := reader.Begin()
	if err != nil {
		t.Fatalf("failed to begin read transaction: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })

	// A deferred transaction takes its read lock on the first read.
	var n int
	if err := tx.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatalf("failed to read in held transaction: %v", err)
	}
}

func TestOpenSQLiteSettingsApplyToEveryConnection(t *testing.T) {
	db, err := openSQLite(filepath.Join(t.TempDir(), "settings.db"))
	if err != nil {
		t.Fatalf("openSQLite() error = %v", err)
	}
	defer func() { _ = db.Close() }()

	// Hold several pooled connections at once so the pool has to open new ones.
	ctx := context.Background()
	conns := make([]*sql.Conn, 3)
	for i := range conns {
		conns[i], err = db.Conn(ctx)
		if err != nil {
			t.Fatalf("db.Conn() error = %v", err)
		}
		defer func(c *sql.Conn) { _ = c.Close() }(conns[i])
	}

	for i, conn := range conns {
		var foreignKeys, busyTimeout int
		var journalMode string
		if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
			t.Fatalf("conn %d: PRAGMA foreign_keys error = %v", i, err)
		}
		if err := conn.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busyTimeout); err != nil {
			t.Fatalf("conn %d: PRAGMA busy_timeout error = %v", i, err)
		}
		if err := conn.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
			t.Fatalf("conn %d: PRAGMA journal_mode error = %v", i, err)
		}

		if foreignKeys != 1 {
			t.Errorf("conn %d: foreign_keys = %d, want 1", i, foreignKeys)
		}
		if busyTimeout != 5000 {
			t.Errorf("conn %d: busy_timeout = %d, want 5000", i, busyTimeout)
		}
		if !strings.EqualFold(journalMode, "wal") {
			t.Errorf("conn %d: journal_mode = %q, want wal", i, journalMode)
		}
	}
}

func TestSQLiteDSNEscapesPath(t *testing.T) {
	dir := t.TempDir()
	// "?", "#" and "%" are legal in an email local part.
	path := filepath.Join(dir, "user_a?b#c%d@example.com.db")

	db, err := openSQLite(path)
	if err != nil {
		t.Fatalf("openSQLite() error = %v", err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.Exec("CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatalf("failed to write database: %v", err)
	}

	var file string
	if err := db.QueryRow("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&file); err != nil {
		t.Fatalf("failed to read database path: %v", err)
	}
	if filepath.Base(file) != filepath.Base(path) {
		t.Errorf("database opened at %q, want %q", filepath.Base(file), filepath.Base(path))
	}
}

// TestUserDBWriteDuringReadTransaction is the situation an online backup creates: another
// connection holds a read transaction while Raven writes.
func TestUserDBWriteDuringReadTransaction(t *testing.T) {
	dir := t.TempDir()
	manager, err := NewDBManager(dir)
	if err != nil {
		t.Fatalf("NewDBManager() error = %v", err)
	}
	defer func() { _ = manager.Close() }()

	email := "reader@example.com"
	userDB, err := manager.GetUserDB(email)
	if err != nil {
		t.Fatalf("GetUserDB() error = %v", err)
	}

	holdReadTransaction(t, manager.getUserDBPath(email), "mailboxes")

	start := time.Now()
	if _, err := CreateMailboxPerUser(userDB, "Backup-Test", ""); err != nil {
		t.Fatalf("CreateMailboxPerUser() during read transaction error = %v", err)
	}

	// With WAL the write does not wait for the reader at all.
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("write waited %v for the read transaction", elapsed)
	}
}

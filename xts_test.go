package sqlite

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// ---------------------------------------------------------------------------
// Encrypted storage (AES-256-XTS VFS)
// ---------------------------------------------------------------------------

// TestRegisterXTS writes and re-reads a database through the AES-256-XTS
// encrypted VFS and checks the storage is not plaintext. The DSN sets
// _journal_mode=delete because the encrypted VFS has no write-ahead log
// and the driver would otherwise add _journal_mode=wal.
func TestRegisterXTS(t *testing.T) {
	dir := t.TempDir()
	key := make([]byte, XTSKeySize)
	for i := range key {
		key[i] = byte(i)
	}

	name, closer, err := RegisterXTS("", key)
	if err != nil {
		t.Fatalf("RegisterXTS: %v", err)
	}

	db, err := sql.Open(DriverName, "file:"+filepath.Join(dir, "enc.db")+"?vfs="+name+"&_journal_mode=delete")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.SetMaxOpenConns(1)

	if _, err := db.Exec("CREATE TABLE t (v TEXT NOT NULL)"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec("INSERT INTO t (v) VALUES ('secret-value')"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "enc.db"))
	if err != nil {
		t.Fatalf("read raw db: %v", err)
	}
	if bytes.Contains(raw, []byte("secret-value")) {
		t.Fatal("plaintext found in encrypted database file")
	}

	if err := closer.Close(); err != nil {
		t.Fatalf("close VFS: %v", err)
	}

	// Re-register with the same key and read the database back.
	name2, closer2, err := RegisterXTS("", key)
	if err != nil {
		t.Fatalf("re-register: %v", err)
	}
	defer closer2.Close()

	db2, err := sql.Open(DriverName, "file:"+filepath.Join(dir, "enc.db")+"?vfs="+name2+"&_journal_mode=delete")
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer db2.Close()
	db2.SetMaxOpenConns(1)

	var got string
	if err := db2.QueryRow("SELECT v FROM t").Scan(&got); err != nil {
		t.Fatalf("query: %v", err)
	}
	if got != "secret-value" {
		t.Fatalf("got %q, want %q", got, "secret-value")
	}
}

// TestRegisterXTSWrongKey opens a database through a second registration
// with a different key: the decrypted pages are garbage, so the first query
// fails.
func TestRegisterXTSWrongKey(t *testing.T) {
	dir := t.TempDir()
	key := make([]byte, XTSKeySize)
	for i := range key {
		key[i] = byte(i)
	}

	name, closer, err := RegisterXTS("", key)
	if err != nil {
		t.Fatalf("RegisterXTS: %v", err)
	}
	defer closer.Close()

	db, err := sql.Open(DriverName, "file:"+filepath.Join(dir, "enc.db")+"?vfs="+name+"&_journal_mode=delete")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := db.Exec("CREATE TABLE t (v TEXT NOT NULL)"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec("INSERT INTO t (v) VALUES ('secret-value')"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}

	wrong := make([]byte, XTSKeySize)
	for i := range wrong {
		wrong[i] = byte(255 - i)
	}
	name2, closer2, err := RegisterXTS("", wrong)
	if err != nil {
		t.Fatalf("RegisterXTS wrong key: %v", err)
	}
	defer closer2.Close()

	db2, err := sql.Open(DriverName, "file:"+filepath.Join(dir, "enc.db")+"?vfs="+name2+"&_journal_mode=delete")
	if err != nil {
		t.Fatalf("open wrong key: %v", err)
	}
	defer db2.Close()
	db2.SetMaxOpenConns(1)

	var got string
	if err := db2.QueryRow("SELECT v FROM t").Scan(&got); err == nil {
		t.Fatalf("query with wrong key succeeded, got %q", got)
	}
}

// TestRegisterXTSInUse checks the ErrXTSInUse contract of the handle while
// a database is still open, and that a short key is refused.
func TestRegisterXTSInUse(t *testing.T) {
	dbpath := filepath.Join(t.TempDir(), "in-use.db")
	key := make([]byte, XTSKeySize)
	name, closer, err := RegisterXTS("", key)
	if err != nil {
		t.Fatalf("RegisterXTS: %v", err)
	}

	db, err := sql.Open(DriverName, "file:"+dbpath+"?vfs="+name+"&_journal_mode=delete")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := db.Exec("CREATE TABLE t (v)"); err != nil {
		t.Fatalf("create table: %v", err)
	}

	if err := closer.Close(); !errors.Is(err, ErrXTSInUse) {
		t.Fatalf("Close with an open database: got %v, want ErrXTSInUse", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}
	if err := closer.Close(); err != nil {
		t.Fatalf("close VFS: %v", err)
	}

	if _, _, err := RegisterXTS("", make([]byte, XTSKeySize-1)); err == nil {
		t.Fatal("RegisterXTS with a short key succeeded")
	}
}

package sqlite

import (
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// ---------------------------------------------------------------------------
// Virtual file systems
// ---------------------------------------------------------------------------

// memVFS is a small writable VFS backed by a map, enough to exercise
// RegisterVFS end to end through database/sql.
type memVFS struct {
	mu    sync.Mutex
	files map[string][]byte
}

func newMemVFS() *memVFS { return &memVFS{files: map[string][]byte{}} }

func (v *memVFS) FullPathname(name string) (string, error) { return name, nil }

func (v *memVFS) Access(name string, _ AccessFlag) (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	_, ok := v.files[name]
	return ok, nil
}

func (v *memVFS) Delete(name string, _ bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.files[name]; !ok {
		return fs.ErrNotExist
	}
	delete(v.files, name)
	return nil
}

func (v *memVFS) Open(name string, flags OpenFlag) (File, OpenFlag, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	_, exists := v.files[name]
	if !exists {
		if flags&OpenCreate == 0 {
			return nil, 0, fs.ErrNotExist
		}
		v.files[name] = nil
	} else if flags&OpenExclusive != 0 {
		return nil, 0, fs.ErrExist
	}
	return &memFile{v: v, name: name}, flags, nil
}

type memFile struct {
	v    *memVFS
	name string
}

func (f *memFile) ReadAt(p []byte, off int64) (int, error) {
	f.v.mu.Lock()
	defer f.v.mu.Unlock()
	data := f.v.files[f.name]
	if off >= int64(len(data)) {
		return 0, io.EOF
	}
	n := copy(p, data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (f *memFile) WriteAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("negative offset")
	}
	f.v.mu.Lock()
	defer f.v.mu.Unlock()
	data := f.v.files[f.name]
	if end := off + int64(len(p)); end > int64(len(data)) {
		grown := make([]byte, end)
		copy(grown, data)
		data = grown
		f.v.files[f.name] = data
	}
	copy(data[off:], p)
	return len(p), nil
}

func (f *memFile) Truncate(size int64) error {
	if size < 0 {
		return errors.New("negative size")
	}
	f.v.mu.Lock()
	defer f.v.mu.Unlock()
	data := f.v.files[f.name]
	switch {
	case size < int64(len(data)):
		f.v.files[f.name] = data[:size]
	case size > int64(len(data)):
		grown := make([]byte, size)
		copy(grown, data)
		f.v.files[f.name] = grown
	}
	return nil
}

func (f *memFile) Sync(SyncFlag) error { return nil }

func (f *memFile) Size() (int64, error) {
	f.v.mu.Lock()
	defer f.v.mu.Unlock()
	return int64(len(f.v.files[f.name])), nil
}

func (f *memFile) Close() error { return nil }

// TestRegisterVFS writes and reads a database through a Go VFS registered
// with RegisterVFS, using the driver's own name.
func TestRegisterVFS(t *testing.T) {
	name, vfsFS, err := RegisterVFS(newMemVFS())
	if err != nil {
		t.Fatalf("RegisterVFS: %v", err)
	}
	defer vfsFS.Close()

	db, err := sql.Open(DriverName, "file:qist-vfs.db?vfs="+name)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if _, err := db.Exec("CREATE TABLE t (v TEXT NOT NULL)"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec("INSERT INTO t (v) VALUES ('written')"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	var got string
	if err := db.QueryRow("SELECT v FROM t").Scan(&got); err != nil {
		t.Fatalf("query: %v", err)
	}
	if got != "written" {
		t.Fatalf("got %q, want %q", got, "written")
	}
}

func TestRegisterVFSNil(t *testing.T) {
	if _, _, err := RegisterVFS(nil); err == nil {
		t.Fatal("RegisterVFS(nil) succeeded")
	}
}

// TestNewVFS reads a database from a read-only Go fs.FS and checks the
// ErrInUse contract of the returned handle.
func TestNewVFS(t *testing.T) {
	const dbname = "ro_vfs.db"
	dir := t.TempDir()
	seed, err := sql.Open(DriverName, filepath.Join(dir, dbname))
	if err != nil {
		t.Fatalf("open seed: %v", err)
	}
	if _, err := seed.Exec("CREATE TABLE t (v TEXT NOT NULL)"); err != nil {
		t.Fatalf("seed create: %v", err)
	}
	if _, err := seed.Exec("INSERT INTO t (v) VALUES ('read')"); err != nil {
		t.Fatalf("seed insert: %v", err)
	}
	if err := seed.Close(); err != nil {
		t.Fatalf("close seed: %v", err)
	}

	name, vfsFS, err := NewVFS(os.DirFS(dir))
	if err != nil {
		t.Fatalf("NewVFS: %v", err)
	}

	db, err := sql.Open(DriverName, "file:"+dbname+"?vfs="+name)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	var got string
	if err := db.QueryRow("SELECT v FROM t").Scan(&got); err != nil {
		t.Fatalf("query: %v", err)
	}
	if got != "read" {
		t.Fatalf("got %q, want %q", got, "read")
	}

	if err := vfsFS.Close(); !errors.Is(err, ErrInUse) {
		t.Fatalf("Close with an open database: got %v, want ErrInUse", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := vfsFS.Close(); err != nil {
		t.Fatalf("close VFS: %v", err)
	}
	if err := vfsFS.Close(); err != nil {
		t.Fatalf("second close VFS: %v", err)
	}
}

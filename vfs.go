package sqlite

import (
	"io/fs"

	mvfs "modernc.org/sqlite/vfs"
)

// ---------------------------------------------------------------------------
// Virtual file systems (modernc.org/sqlite v1.63.0+)
// ---------------------------------------------------------------------------

// VFS is a file system SQLite can read and write through, registered with
// RegisterVFS. SQLite opens the database, its rollback journal, its
// super-journals and its write-ahead log through Open, each under the name
// FullPathname returns for the database with a suffix added: "-journal",
// "-wal", or "-mj" and nine more characters. Temporary files are kept in
// memory by the package instead of being opened through the VFS.
//
// The methods are called on the goroutine running the statement, so the
// connections of a pool call them at the same time: an implementation and
// whatever its Files share must be safe for concurrent use. A method must
// not run SQL on a connection going through the same VFS, and a panic in a
// method leaves the connection and its database in an undefined state.
type VFS = mvfs.VFS

// File is an open file of a VFS. SQLite owns the buffers passed to ReadAt
// and WriteAt: a File must not keep them, nor change the one given to WriteAt.
// A write past the end extends the file, with the gap reading as zeros; a
// read past the end returns what there is and io.EOF.
type File = mvfs.File

// FS is a registered VFS, returned by RegisterVFS or NewVFS. Close
// unregisters it, but does nothing and returns an error wrapping ErrInUse
// while a database opened through it is still open. Close must not run
// concurrently with opening a database through it.
type FS = mvfs.FS

// OpenFlag is the set of SQLite open flags passed to VFS.Open.
type OpenFlag = mvfs.OpenFlag

// AccessFlag is the question SQLite asks through VFS.Access.
type AccessFlag = mvfs.AccessFlag

// SyncFlag says how much File.Sync has to make durable. SyncDataOnly is
// or-ed into one of the other two when metadata need not reach the medium.
type SyncFlag = mvfs.SyncFlag

// Flags of VFS.Open. One of OpenMainDB, OpenMainJournal, OpenSuperJournal
// and OpenWAL says what kind of file SQLite is opening.
const (
	OpenReadOnly      = mvfs.OpenReadOnly
	OpenReadWrite     = mvfs.OpenReadWrite
	OpenCreate        = mvfs.OpenCreate
	OpenDeleteOnClose = mvfs.OpenDeleteOnClose
	OpenExclusive     = mvfs.OpenExclusive
	OpenMainDB        = mvfs.OpenMainDB
	OpenMainJournal   = mvfs.OpenMainJournal
	OpenSuperJournal  = mvfs.OpenSuperJournal
	OpenWAL           = mvfs.OpenWAL
)

// Values of AccessFlag.
const (
	AccessExists    = mvfs.AccessExists
	AccessReadWrite = mvfs.AccessReadWrite
	AccessRead      = mvfs.AccessRead
)

// Values of SyncFlag.
const (
	SyncNormal   = mvfs.SyncNormal
	SyncFull     = mvfs.SyncFull
	SyncDataOnly = mvfs.SyncDataOnly
)

var (
	// ErrFull is what File.WriteAt returns, alone or wrapped, when the
	// storage has no room left. SQLite then reports SQLITE_FULL instead of
	// an I/O error.
	ErrFull = mvfs.ErrFull

	// ErrInUse is returned by (*FS).Close while a database opened through
	// that VFS is still open.
	ErrInUse = mvfs.ErrInUse
)

// RegisterVFS registers v with SQLite as a VFS a database can be read and
// written through. It returns the name to give as the `vfs` DSN query
// parameter and a handle whose Close unregisters the VFS:
//
//	name, vfsFS, err := sqlite.RegisterVFS(v)
//	if err != nil {
//		return err
//	}
//	defer vfsFS.Close()
//
//	db, err := sql.Open("sqlite", "file:test.db?vfs="+name)
//
// The package implements SQLite's file locking between the connections of
// this process that open one database through the returned VFS, so a
// database/sql pool of any size works with a VFS safe for concurrent use.
// Nothing keeps a second process, or a second registration of the same
// storage, away from the database; FullPathname is the only identity a
// database has here.
//
// The VFS has no shared memory, so WAL needs "PRAGMA locking_mode=EXCLUSIVE"
// set before the database is first read, and a pool of one connection. A
// WAL database that is already in WAL mode cannot be opened through such a
// VFS at all. SQLite's temporary files are kept in memory, with no bound on
// how much they use: VACUUM or a large sort through this VFS can exhaust
// memory where SQLite's own VFS would fill a disk.
//
// Registration is process-global. Close the databases before closing the
// handle, and do not close it while a database is being opened.
func RegisterVFS(v VFS) (name string, vfsFS *FS, err error) {
	return mvfs.Register(v)
}

// NewVFS registers a read-only VFS backed by the Go file system fsys, for
// databases in it to be read through the `vfs` DSN query parameter. The
// returned handle unregisters it on Close, with the same contract as the
// handle from RegisterVFS.
//
// A database with a hot journal cannot be read through this VFS; it fails
// with SQLITE_READONLY_ROLLBACK, as it does when opened with mode=ro.
func NewVFS(fsys fs.FS) (name string, vfsFS *FS, err error) {
	return mvfs.New(fsys)
}

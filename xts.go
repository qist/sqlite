package sqlite

import (
	"io"

	mxts "modernc.org/sqlite/vfs/xts"
)

// ---------------------------------------------------------------------------
// Encrypted storage (modernc.org/sqlite v1.64.0+)
// ---------------------------------------------------------------------------

// XTSKeySize is the size in bytes of the key RegisterXTS expects: 32 bytes,
// one AES-256 key.
const XTSKeySize = mxts.KeySize

// ErrXTSInUse is returned by the Closer RegisterXTS returns while a file is
// still open through the encrypted VFS.
var ErrXTSInUse = mxts.ErrInUse

// RegisterXTS registers with SQLite a VFS that keeps what it stores
// encrypted under key, on top of the VFS called base, and returns the name
// to give as the `vfs` query parameter of a DSN and what unregisters it
// again. The empty base is SQLite's default VFS; a VFS made by RegisterVFS
// is given by the name RegisterVFS returned. The base must stay registered
// for as long as the returned VFS is.
//
// The database, its rollback journal, its super-journals, its write-ahead
// log and the temporary files SQLite opens through the VFS are stored
// AES-256-XTS encrypted; nothing readable is written to the storage. The
// key never appears in a DSN; the caller is responsible for keeping it
// (XTSKeySize bytes nobody else knows, from a random source or a key
// derivation function) and for keeping the registered VFS name secret,
// because a database opened with the right name but a wrong key reads as
// a damaged one, not as a permission error.
//
// The encrypted VFS has no write-ahead log yet: set `PRAGMA
// journal_mode=DELETE` (or leave the default rollback journal in place)
// for databases opened through it, and do not open a database that is
// already in WAL mode. A file changed outside the VFS is not detected;
// SQLite reports corruption when it reads pages that do not decrypt.
//
//	name, closer, err := sqlite.RegisterXTS("", key)
//	if err != nil {
//		return err
//	}
//	defer closer.Close() // after closing the databases opened through it
//	db, err := sql.Open("sqlite", "file:test.db?vfs="+name)
//
// Close fails with ErrXTSInUse while a file is open through the VFS.
// Registration is process-global, as with RegisterVFS.
func RegisterXTS(base string, key []byte) (name string, _ io.Closer, err error) {
	return mxts.Register(base, key)
}

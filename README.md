# Pure-Go SQLite driver for GORM
Pure-go (without cgo) implementation of SQLite driver for [GORM](https://gorm.io/)<br><br>
This driver has SQLite embedded, you don't need to install one separately.

This is an independent, pure-Go SQLite driver for GORM. The underlying engine is [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) (pure Go, zero cgo), and it exposes additional capabilities such as custom SQL functions, connection hooks, a pluggable page cache, virtual tables (vtab), and the sqlite-vec vector extension.

# Usage

```go
import (
  "github.com/qist/sqlite"
  "gorm.io/gorm"
)

db, err := gorm.Open(sqlite.Open("sqlite.db"), &gorm.Config{})
```

### In-memory DB example
```go
db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
```

### Foreign-key constraint activation
Foreign-key constraint is disabled by default in SQLite. To activate it, use connection URL parameter:
```go
db, err := gorm.Open(sqlite.Open(":memory:?_pragma=foreign_keys(1)"), &gorm.Config{})
```
More info: [https://www.sqlite.org/foreignkeys.html](https://www.sqlite.org/foreignkeys.html)

# FAQ
## How is this better than standard GORM SQLite driver?
The [standard GORM driver for SQLite](https://github.com/go-gorm/sqlite) has one major drawback: it is based on a [Go-bindings of SQLite C-source](https://github.com/mattn/go-sqlite3) (this is called [cgo](https://go.dev/blog/cgo)). This fact imposes following restrictions on Go developers:
- to build and run your code, you will need a C compiler installed on a machine
- SQLite has many features that need to be enabled at compile time (e.g. [json support](https://www.sqlite.org/json1.html)). If you plan to use those, you will have to include proper build tags for every ```go``` command to work properly (```go run```, ```go test```, etc.).
- Because of C-compiler requirement, you can't build your Go code inside tiny stripped containers like (golang-alpine)
- Building on GCP is not possible because Google Cloud Platform does not allow gcc to be executed.

**Instead**, this driver is based on pure-Go implementation of SQLite (https://gitlab.com/cznic/sqlite), which is basically an original SQLite C-source AST, translated into Go! So, you may be sure you're using the original SQLite implementation under the hood.

## Is this tested good ?
Yes, The CI pipeline of this driver employs [whole test base](https://github.com/go-gorm/gorm/tree/master/tests) of GORM, which includes more than **12k** tests. Testing is run against latest major releases of Go:
- 1.26
- 1.27

In following environments:
- Linux
- Windows
- MacOS

## Is it fast?
Well, it's slower than CGo implementation, but not terribly. See the [bechmark of underlying pure-Go driver vs CGo implementation](https://github.com/glebarez/go-sqlite/tree/master/benchmark).

## Included features
-  JSON1 (https://www.sqlite.org/json1.html)
-  Math functions (https://www.sqlite.org/lang_mathfunc.html)
-  Generated (computed) columns via the `generated` tag, e.g.:
   ```go
   type Product struct {
     gorm.Model
     Price    float64
     Quantity float64
     Total    float64 `gorm:"generated:price * quantity"`
   }
   ```
-  Reliable table migrations: constraints (UNIQUE / CHECK / PRIMARY KEY) and
   generated columns are preserved when GORM rebuilds a table.
-  Extra SQLite capabilities exposed via package-level helpers (no GORM API
   changes required), backed by modernc.org/sqlite:
   - **Custom SQL functions** — `sqlite.RegisterScalarFunction` /
     `sqlite.RegisterDeterministicScalarFunction` /
     `sqlite.RegisterFunction` (scalar, aggregate, and window functions)
   - **Custom collations** — `sqlite.RegisterCollationUtf8`
   - **Per-connection hooks** (e.g. to set `PRAGMA`s uniformly) —
     `sqlite.RegisterConnectionHook`
   - **Commit / rollback / pre-update hooks** — per-connection, via
     `sqlite.HookRegisterer` through `(*sql.Conn).Raw`
   - **Custom page cache** — `sqlite.RegisterPageCache` (must be called before
     the first connection). Not available in this package: it blank-imports
     `modernc.org/sqlite/vec`, whose `init` initializes SQLite before user
     code runs, so the call always fails with `SQLITE_MISUSE` (21), as
     upstream documents since v1.60.0. The helper is kept for API
     compatibility; use `modernc.org/sqlite` directly to install a page
     cache.
   - **Virtual tables** — `sqlite.RegisterVirtualTable` (pure-Go `vtab` modules)
   - **SQLite VFS** (modernc.org/sqlite ≥ v1.63.0) — `sqlite.RegisterVFS`
     registers a Go VFS a database can be **written** through, with SQLite's
     file locking implemented between the connections of the process. Give
     the returned name as the `vfs` DSN parameter:
     ```go
     name, vfsFS, err := sqlite.RegisterVFS(myVFS)
     if err != nil { return err }
     defer vfsFS.Close() // after closing the databases opened through it
     db, err := sql.Open("sqlite", "file:test.db?vfs="+name)
     ```
     Implement `sqlite.VFS` and `sqlite.File`; the `sqlite.Open*`,
     `sqlite.Access*` and `sqlite.Sync*` constants carry SQLite's flag
     values. The VFS must be safe for concurrent use and must not run SQL
     on a connection going through itself. Files stay in memory, so WAL
     needs `locking_mode=EXCLUSIVE` in the DSN and a pool of one connection.
     `sqlite.NewVFS` registers a read-only VFS backed by a Go `fs.FS`;
     `sqlite.ErrFull` reports a full storage from `WriteAt`, and
     `(*sqlite.FS).Close` returns `sqlite.ErrInUse` while a database is
     still open through the VFS.
   - **sqlite-vec vector search** — available out of the box via the `vec0`
     virtual table and `vec_*` SQL functions (no extra setup)
   - **Online backup / restore** — `sqlite.NewBackup` / `sqlite.NewRestore`
     for hot backups between databases
   - **Per-connection runtime stats** — `sqlite.DBStatus` interface (cache
     hit/miss/write, lookaside, deferred FKs, etc.)
   - **File control** — `sqlite.FileControl` interface (`PersistWAL`,
     `DataVersion`)
   - **Runtime limits** — `sqlite.Limit` (sqlite3_limit)
   - **Column metadata** — `sqlite.QueryColumnInfo` (name, declared type,
     source database/table/column)
   - **Custom connector** — `sqlite.NewConnector` for `sql.OpenDB` without
     process-global `sql.Register`
   - **Instance-scoped driver** (modernc.org/sqlite ≥ v1.57.0) —
     `sqlite.NewDriver` + `sqlite.OpenDriver` let you register SQL functions,
     collations and virtual-table modules on a caller-constructed `*Driver`
     that is fully isolated from the process-global `sqlite` driver:
     ```go
     mine := sqlite.NewDriver()
     mine.RegisterScalarFunction("hello", 0, func(ctx *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
         return "world", nil
     })
     db, err := sqlite.OpenDriver(mine, "sqlite-mine", "test.db")
     ```
  - **Linux OFD file locks** — `sqlite.OFDLocking` /
    `sqlite.OFDLockingEnabled` (modernc.org/sqlite ≥ v1.58.0) switch SQLite
    from POSIX record locks to Open File Description locks for the database
    file. OFD locks survive an unrelated `close(2)` of the file in the same
    process, so a third-party library can no longer silently strip SQLite's
    transaction locks. Off by default; must be enabled before the first
    connection is opened. Set the `MODERNC_SQLITE_OFD_LOCK=1` environment
    variable, or call `sqlite.OFDLocking(true)` from Go (overrides the env).
  - **Strict `_pragma` DSN handling** (modernc.org/sqlite ≥ v1.60.0) —
    `sqlite.StrictPragmas(true)` / `sqlite.StrictPragmasEnabled` make every
    connection opened afterwards reject a `_pragma` DSN value that holds more
    than one SQL statement, with an error wrapping
    `sqlite.ErrMultiStatementPragma`. The check runs in the validation phase,
    before any DSN parameter is applied, so a value such as
    `_pragma=foreign_keys(1);ATTACH 'x.db' AS x` can no longer attach (and
    create) `x.db`. Recommended for DSNs that are not compile-time constants.
    Off by default; safe for concurrent use.
  - **Per-connection statement authorizer** (modernc.org/sqlite ≥ v1.61.0) —
    `sqlite.AuthorizerRegisterer` + `sqlite.AuthorizerFn`, the `sqlite.Auth*`
    action codes and `sqlite.AuthorizerOK` / `AuthorizerDeny` /
    `AuthorizerIgnore` let a policy allow or deny statement compilation.
    Install it through `(*sql.Conn).Raw`, or on every pooled connection with
    `sqlite.RegisterConnectionHook` (its argument is an
    `sqlite.ExecQuerierContext`):
    ```go
    sqlite.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, _ string) error {
        r := conn.(sqlite.AuthorizerRegisterer)
        return r.RegisterAuthorizer(func(action sqlite.AuthorizerActionCode, a1, a2, db, tv string) sqlite.AuthorizerReturnCode {
            if action == sqlite.AuthDropTable {
                return sqlite.AuthorizerDeny
            }
            return sqlite.AuthorizerOK
        })
    })
    ```
    Passing `nil` to `RegisterAuthorizer` removes the policy; a policy
    installed via `Raw` stays on that physical connection after it is returned
    to the pool, so prefer the connection hook when every connection must
    share one policy.
  - **Time format without the monotonic clock** — the opt-in
    `_time_format=string_no_monotonic` DSN value (modernc.org/sqlite ≥
    v1.61.0) writes times in the default layout without Go's ` m=+...`
    suffix, so a scanned time matches its row again when bound in
    `WHERE col = ?`. This driver sets `_time_format=sqlite` by default; pass
    the option explicitly in the DSN to override it.
  - **`fdatasync(2)` commits** (modernc.org/sqlite ≥ v1.62.0) —
    `sqlite.Fdatasync(true)` makes every commit sync with `fdatasync` instead
    of `fsync`, process-wide, returning the previous setting;
    `sqlite.FdatasyncEnabled` reports it. `fdatasync` skips the timestamp
    update `fsync` forces through the journal on file systems such as ext4,
    so a commit can take half the time with the same durability. Off by
    default; may be changed at any time and affects open connections. Honored
    on Linux, FreeBSD, illumos and NetBSD; on macOS and Windows it returns
    `sqlite.ErrFdatasyncUnavailable`.
  - **Encrypted storage (AES-256-XTS)** (modernc.org/sqlite ≥ v1.64.0) —
    `sqlite.RegisterXTS(base, key)` registers a VFS that keeps a database,
    its rollback journal and its temporary files encrypted on the storage
    (AES-256-XTS), on top of SQLite's own VFS or a registered Go VFS:
    ```go
    name, closer, err := sqlite.RegisterXTS("", key) // key: sqlite.XTSKeySize bytes
    if err != nil { return err }
    defer closer.Close() // fails with sqlite.ErrXTSInUse while a file is open
    db, err := sql.Open("sqlite", "file:test.db?vfs="+name)
    ```
    Nothing readable is written to the storage; the key never appears in a
    DSN. The encrypted VFS has no write-ahead log yet, and this driver adds
    `_journal_mode=wal` by default — pass `_journal_mode=delete` explicitly
    in the DSN when opening a database through it. A database opened with a
    wrong key reads as a damaged one, not as a permission error.
  - **Cross-registration VFS locking** (modernc.org/sqlite ≥ v1.64.0) —
    a `sqlite.VFS` may implement `sqlite.LockOpener`, returning a
    `sqlite.Locker` per database, so its databases can be locked against
    other processes and other registrations of the same storage. A VFS
    without it works as before, with its databases kept apart only inside
    one registration; `sqlite.LockNone` / `LockShared` / `LockReserved` /
    `LockPending` / `LockExclusive` and `sqlite.ErrBusy` carry SQLite's
    lock levels and busy error.

# Releases
- Latest: **v1.16.8**
  - Underlying engine bumped to modernc.org/sqlite **v1.64.0** (SQLite 3.54.1).
    Newly exposed: **encrypted storage** — `sqlite.RegisterXTS` with
    `sqlite.XTSKeySize` / `sqlite.ErrXTSInUse` (upstream `vfs/xts`,
    AES-256-XTS on top of any registered VFS), and **cross-registration
    locking** — `sqlite.LockOpener` / `sqlite.Locker`, the
    `sqlite.LockNone`…`LockExclusive` levels and `sqlite.ErrBusy`, so a Go
    VFS can lock its databases against other processes and other
    registrations of the same storage. Upstream also finalizes statements
    left open when a connection closes, scans rows without boxing numbers
    on Go 1.27, prepares `*sql.Stmt` statements with
    `SQLITE_PREPARE_PERSISTENT` (lookaside memory stays free), and
    deprecates windows/386.
- v1.16.7
  - Underlying engine bumped to modernc.org/sqlite **v1.63.0** (SQLite 3.54.1).
    Newly exposed: a **writable Go VFS** — `sqlite.RegisterVFS` /
    `sqlite.NewVFS` with the `sqlite.VFS`, `sqlite.File`, `sqlite.FS` types,
    the `sqlite.Open*` / `sqlite.Access*` / `sqlite.Sync*` flags and
    `sqlite.ErrFull` / `sqlite.ErrInUse` (upstream v1.63.0). A database can
    now be read and written through a Go VFS named by the `vfs` DSN
    parameter, with SQLite locking handled in-process. Upstream also opens
    connections with `SQLITE_OPEN_NOMUTEX` for faster row scans, reads a
    zero-length BLOB as an empty `[]byte` instead of nil, and fixes TEXT
    values with NUL reaching functions and virtual tables whole, the
    pre-update hook on unreadable rows, and `vfs.New` with a `-journal`
    file next to the database.
- v1.16.6
  - Underlying engine bumped to modernc.org/sqlite **v1.62.0** (SQLite 3.54.1,
    `modernc.org/libc` v1.80.1, now also built and tested on **illumos/amd64**).
    Newly exposed: **`fdatasync(2)` commits** —
    `sqlite.Fdatasync` / `sqlite.FdatasyncEnabled` /
    `sqlite.ErrFdatasyncUnavailable` (upstream v1.62.0) switch the commit
    syscall from `fsync` to `fdatasync`, which can halve commit latency on
    journaling file systems. Upstream also made `Limit` work through a
    `driver.Connector` wrapper that provides `Unwrap() driver.Conn`.
- v1.16.5
  - Underlying engine bumped to modernc.org/sqlite **v1.61.1**. Newly exposed:
    a per-connection statement **authorizer** (`sqlite.AuthorizerRegisterer`,
    `sqlite.AuthorizerFn`, the `sqlite.Auth*` action codes and
    `sqlite.AuthorizerOK` / `AuthorizerDeny` / `AuthorizerIgnore`, available
    since upstream v1.61.0), plus documentation for the opt-in
    `_time_format=string_no_monotonic` DSN value. Upstream v1.61.0/1.61.1 also
    bring SQLite **3.54.1**, context-aware `Tx.Commit` / `Rows` lock waits,
    prepared-statement reuse (no re-planning on each execution), and fixes for
    panics/aborts reachable through a `vfs.New` file system.
- v1.16.4
  - Fix: `modernc.org/sqlite` v1.60.0+ requires Go **1.26**, so the README
    requirement is now 1.26+ and the CI matrix tests 1.26/1.27. Go 1.25 cannot
    build the module: `actions/setup-go` pins `GOTOOLCHAIN=local`, which
    disables the automatic toolchain download. No library code changes.
- v1.16.3
  - Underlying engine bumped to modernc.org/sqlite **v1.60.1**; new **strict
    `_pragma` DSN handling** (`sqlite.StrictPragmas` /
    `sqlite.StrictPragmasEnabled` / `sqlite.ErrMultiStatementPragma`) rejects
    multi-statement `_pragma` values in the validation phase, before any DSN
    parameter is applied. `RegisterPageCache` / `MustRegisterPageCache` are
    now documented as unavailable in this package, because sqlite-vec is
    wired in and initializes SQLite at init time (`SQLITE_MISUSE`).
- v1.16.2
  - Underlying engine bumped to modernc.org/sqlite **v1.59.0** (SQLite 3.53.4,
    per-call `FunctionContext` handing each invocation its own pooled context,
    faster transpiled libc). OFD locking coverage extended: on Linux the tests
    now verify the kernel really holds an OFD lock, on other platforms that the
    switch reports `ErrOFDLockingUnavailable`.
- v1.16.1
  - Fix: `TestOFDLocking` skipped on non-Linux CI runners (OFD locks are a
    Linux-only facility; the previous test failed on macOS/Windows).
- v1.16.0: underlying engine bumped to modernc.org/sqlite **v1.58.0**; new
  Linux **OFD file locks** (`OFDLocking` / `OFDLockingEnabled`), plus SQLite
  upgraded to 3.53.4 and the v1.56.0 local super-journal patch dropped.
- v1.15.0: underlying engine modernc.org/sqlite **v1.57.0**; `Driver`
  instance-level registration (`NewDriver` / `OpenDriver`), `_defensive`
  DSN option, and more upstream platforms.
- v1.14.0: pure-Go modernc.org/sqlite engine (no cgo), full feature set.
- Pure-Go SQLite driver for GORM, requires Go **1.26+**.


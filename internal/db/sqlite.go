package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
	_ "modernc.org/sqlite/vec" // the vector functions (sqlite-vec) on each connection
)

// sqliteDB is a SQLite file in WAL mode, with two pools of connections:
//
//   - writer: one connection. Each write and each transaction uses it, so
//     the writes wait in a queue, one after the other, and SQLite never
//     answers "database is locked". A transaction starts with BEGIN
//     IMMEDIATE: it holds the write lock from its first statement.
//   - reader: some read-only connections. A read outside a transaction uses
//     one of them. In WAL mode a read never waits for a write, and it sees
//     the data of the last commit.
type sqliteDB struct {
	writer *sql.DB
	reader *sql.DB

	locksMu sync.Mutex
	locks   map[string]*sync.Mutex
}

// WriteWait is how long a write waits for its turn at most. A longer wait
// fails with an error: it means that a transaction stays open too long, or
// that code writes outside a transaction that it holds open (a deadlock).
var WriteWait = 30 * time.Second

const (
	sqliteUnique     = sqlite3.SQLITE_CONSTRAINT_UNIQUE
	sqlitePrimaryKey = sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
	sqliteForeignKey = sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY
)

func sqliteCode(err error) int {
	var e *sqlite.Error
	if errors.As(err, &e) {
		return e.Code()
	}
	return 0
}

func sqliteDSN(path string, readOnly bool) string {
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(10000)")
	q.Add("_pragma", "synchronous(NORMAL)")
	if readOnly {
		q.Add("_query_only", "1")
	} else {
		q.Add("_pragma", "journal_mode(WAL)")
		q.Add("_txlock", "immediate")
	}
	return path + "?" + q.Encode()
}

// privateFiles makes the database file, and the two files that SQLite keeps
// next to it in WAL mode, files that only the account of the server can read
// and write (mode 0600). The database holds the password hashes and the
// secret test data as plain text. SQLite makes a new file with the mode 0644,
// which each account of the machine can read; it gives its "-wal" and "-shm"
// files the mode of the database file, so the file must be private before
// SQLite opens it. A file that is there with a wider mode gets 0600 at each
// start.
//
// An account that can write the file but does not own it cannot change the
// mode. testgem then starts, and the log names the file.
func privateFiles(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("open the database file: %w", err)
	}
	f.Close()
	for _, file := range []string{path, path + "-wal", path + "-shm"} {
		st, err := os.Stat(file)
		if err != nil || st.Mode().Perm()&0o077 == 0 {
			continue
		}
		if err := os.Chmod(file, 0o600); err != nil {
			slog.Warn("other accounts of this machine can read the database file: testgem cannot change its mode", "file", file, "mode", st.Mode().Perm().String(), "err", err)
		}
	}
	return nil
}

func openSQLite(ctx context.Context, path string) (DB, error) {
	if path == "" {
		return nil, errors.New("connect: the SQLite address has no file path")
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("connect: make the folder of the database: %w", err)
		}
	}
	if err := privateFiles(path); err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	registerFunctions()
	writer, err := sql.Open("sqlite", sqliteDSN(path, false))
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)
	writer.SetConnMaxLifetime(0)
	writer.SetConnMaxIdleTime(0)
	if err := writer.PingContext(ctx); err != nil {
		writer.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, writer, Migrations(SQLite))
	if err == nil {
		_, err = provider.Up(ctx)
	}
	if err != nil {
		writer.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	reader, err := sql.Open("sqlite", sqliteDSN(path, true))
	if err != nil {
		writer.Close()
		return nil, fmt.Errorf("connect: %w", err)
	}
	n := min(max(runtime.NumCPU(), 2), 8)
	reader.SetMaxOpenConns(n)
	reader.SetMaxIdleConns(n)
	return &sqliteDB{writer: writer, reader: reader, locks: map[string]*sync.Mutex{}}, nil
}

func (d *sqliteDB) Kind() Kind    { return SQLite }
func (d *sqliteDB) Vectors() bool { return true }

func (d *sqliteDB) Close() {
	d.reader.Close()
	d.writer.Close()
}

// writeConn waits for the one write connection, WriteWait at most.
func (d *sqliteDB) writeConn(ctx context.Context) (*sql.Conn, error) {
	wait, cancel := context.WithTimeout(ctx, WriteWait)
	defer cancel()
	conn, err := d.writer.Conn(wait)
	if err != nil && ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("the database was busy with another write for %s", WriteWait)
	}
	return conn, err
}

func (d *sqliteDB) Exec(ctx context.Context, query string, args ...any) (tag commandTag, err error) {
	q, err := translate(query)
	if err != nil {
		return tag, err
	}
	conn, err := d.writeConn(ctx)
	if err != nil {
		return tag, err
	}
	defer conn.Close()
	return execOn(ctx, conn, q, args)
}

func (d *sqliteDB) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	q, err := translate(query)
	if err != nil {
		return nil, err
	}
	if writes(q) {
		conn, err := d.writeConn(ctx)
		if err != nil {
			return nil, err
		}
		defer conn.Close()
		return queryOn(ctx, conn, q, args)
	}
	return queryOn(ctx, d.reader, q, args)
}

func (d *sqliteDB) QueryRow(ctx context.Context, query string, args ...any) pgx.Row {
	rows, err := d.Query(ctx, query, args...)
	return &row{rows: rows, err: err}
}

func (d *sqliteDB) Begin(ctx context.Context) (pgx.Tx, error) {
	return d.BeginTx(ctx, pgx.TxOptions{})
}

// BeginTx starts a write transaction on the write connection. A read-only
// transaction uses a read connection: it sees one state of the data from its
// first read to its end, and it does not stop the writes.
func (d *sqliteDB) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	var conn *sql.Conn
	var err error
	if opts.AccessMode == pgx.ReadOnly {
		conn, err = d.reader.Conn(ctx)
	} else {
		conn, err = d.writeConn(ctx)
	}
	if err != nil {
		return nil, err
	}
	// The read connections are read-only already (query_only).
	sqlTx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return &tx{conn: conn, tx: sqlTx}, nil
}

// Lock: one program uses a SQLite file, so a lock in memory is enough.
func (d *sqliteDB) Lock(ctx context.Context, name string) (func(), error) {
	d.locksMu.Lock()
	m := d.locks[name]
	if m == nil {
		m = &sync.Mutex{}
		d.locks[name] = m
	}
	d.locksMu.Unlock()
	got := make(chan struct{})
	go func() { m.Lock(); close(got) }()
	select {
	case <-got:
		return m.Unlock, nil
	case <-ctx.Done():
		go func() { <-got; m.Unlock() }()
		return nil, ctx.Err()
	}
}

// TxLock: a write transaction of SQLite holds the write lock of the whole
// file already, so no other transaction runs at the same time.
func (d *sqliteDB) TxLock(context.Context, pgx.Tx, string) error { return nil }

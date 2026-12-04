// Package db opens the database and applies the migrations. testgem runs on
// PostgreSQL or on SQLite. Both give the same interface (DB), with the types
// of the PostgreSQL driver pgx, so the server code has one set of queries.
//
// The queries are written for PostgreSQL. On SQLite, translate.go rewrites
// the few PostgreSQL words that SQLite does not know (casts, intervals,
// "= any(...)", "for update", ilike). A query that needs more than that has a
// form that both databases accept, or asks DB.Kind.
package db

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed migrations/postgres/*.sql migrations/sqlite/*.sql
var migrations embed.FS

// Kind names the database program.
type Kind string

const (
	Postgres Kind = "postgres"
	SQLite   Kind = "sqlite"
)

// DB is a database of testgem: a pool of connections to PostgreSQL, or a
// SQLite file.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
	Close()

	// Kind says which database program this is.
	Kind() Kind
	// Lock waits for the lock with this name, for this program and each
	// other program on the same database. unlock gives it back.
	Lock(ctx context.Context, name string) (unlock func(), err error)
	// TxLock takes the lock with this name until the end of tx.
	TxLock(ctx context.Context, tx pgx.Tx, name string) error
	// Vectors says if the database can store and compare embeddings.
	Vectors() bool
}

// Open opens the database at the address, and brings its tables up to date.
//   - postgres://… or postgresql://…: PostgreSQL.
//   - sqlite:path, sqlite://path, file:path, or a path that ends in .db:
//     SQLite. A relative path is from the current folder.
func Open(ctx context.Context, url string) (DB, error) {
	kind, target, err := Parse(url)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if kind == SQLite {
		return openSQLite(ctx, target)
	}
	return openPostgres(ctx, target)
}

// Parse says which database the address is for, and gives the address for
// its driver (for SQLite: the file path).
func Parse(url string) (Kind, string, error) {
	kind, target, err := parse(url)
	// testgem sets the options of the SQLite driver itself (sqliteDSN). A
	// second "?" would make the options a part of the file name.
	if err == nil && kind == SQLite && strings.Contains(target, "?") {
		return "", "", errors.New(`the SQLite address must be a file path with no options: remove the part from "?"`)
	}
	return kind, target, err
}

func parse(url string) (Kind, string, error) {
	switch {
	case strings.HasPrefix(url, "postgres://"), strings.HasPrefix(url, "postgresql://"):
		return Postgres, url, nil
	case strings.HasPrefix(url, "sqlite://"):
		return SQLite, strings.TrimPrefix(url, "sqlite://"), nil
	case strings.HasPrefix(url, "sqlite:"):
		return SQLite, strings.TrimPrefix(url, "sqlite:"), nil
	case strings.HasPrefix(url, "file:"):
		return SQLite, strings.TrimPrefix(url, "file:"), nil
	case strings.HasSuffix(url, ".db"), strings.HasSuffix(url, ".sqlite"), strings.HasSuffix(url, ".sqlite3"):
		return SQLite, url, nil
	}
	return "", "", errors.New(`the database address must start with "postgres://" or "sqlite:"`)
}

// OldDefaultURL is the database that testgem used before 2026-12-03 when
// TESTGEM_DATABASE_URL was empty: the PostgreSQL of compose.yaml.
const OldDefaultURL = "postgres://testgem:testgem@127.0.0.1:5433/testgem?sslmode=disable"

// CheckNewDefault stops a start that would make a new, empty SQLite file
// while the PostgreSQL that older versions used with no address holds an
// install with members. On an empty install the first visitor makes the
// admin account, so a quiet switch would lose the data and open the app.
// sqlitePath is the file of the new default. When the file exists, or the
// old database does not answer or has no members, the start goes on.
func CheckNewDefault(ctx context.Context, sqlitePath, oldURL string) error {
	if _, err := os.Stat(sqlitePath); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, oldURL)
	if err != nil {
		return nil
	}
	defer conn.Close(context.Background())
	var members int
	if err := conn.QueryRow(ctx, `select count(*) from users`).Scan(&members); err != nil || members == 0 {
		return nil
	}
	who := fmt.Sprintf("%d members", members)
	if members == 1 {
		who = "1 member"
	}
	return fmt.Errorf("testgem uses a SQLite file when TESTGEM_DATABASE_URL is empty. Before 2026-12-03 it used the PostgreSQL in Docker, and that database "+
		"has an install with %s. To keep it, set TESTGEM_DATABASE_URL=%s. To start a new, empty install on SQLite, set TESTGEM_DATABASE_URL=sqlite:%s",
		who, oldURL, sqlitePath)
}

// Where names the database of the address for the log, with no password.
func Where(address string) string {
	kind, target, err := Parse(address)
	if err != nil {
		return ""
	}
	if kind == SQLite {
		return "SQLite file " + target
	}
	u, err := url.Parse(target)
	if err != nil {
		return "PostgreSQL"
	}
	return "PostgreSQL at " + u.Host + u.Path
}

// Migrations gives the migration files of one database program.
func Migrations(kind Kind) fs.FS {
	sub, err := fs.Sub(migrations, "migrations/"+string(kind))
	if err != nil {
		panic(err)
	}
	return sub
}

// IsUniqueViolation says if err is a refused insert or update because of a
// unique key.
func IsUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "23505"
	}
	return sqliteCode(err) == sqliteUnique || sqliteCode(err) == sqlitePrimaryKey
}

// IsForeignKeyViolation says if err is a refused change because a row still
// points to a row that the change removes, or to a row that is not there.
func IsForeignKeyViolation(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "23503"
	}
	return sqliteCode(err) == sqliteForeignKey
}

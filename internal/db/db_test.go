package db

import (
	"context"
	"io/fs"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func migrationFiles(t *testing.T) []string {
	t.Helper()
	names, err := fs.Glob(mustSub(), "*.sql")
	if err != nil || len(names) == 0 {
		t.Fatalf("no migration files in the program: %v", err)
	}
	return names
}

// The migrations run in the order of their numbers. A gap or a number that is
// there two times means that two branches added a file with the same number.
func TestMigrationFilesAreInSequence(t *testing.T) {
	nameRe := regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.sql$`)
	for i, name := range migrationFiles(t) {
		m := nameRe.FindStringSubmatch(name)
		if m == nil {
			t.Errorf("%s: the name must be like 0001_base.sql", name)
			continue
		}
		if n, _ := strconv.Atoi(m[1]); n != i+1 {
			t.Errorf("%s: this file is number %d in the list, so its number must be %04d", name, i+1, i+1)
		}
		text, _ := fs.ReadFile(mustSub(), name)
		if !strings.Contains(string(text), "-- +goose Up") || !strings.Contains(string(text), "-- +goose Down") {
			t.Errorf("%s: the file needs a \"-- +goose Up\" part and a \"-- +goose Down\" part", name)
		}
	}
}

// adminURL is the test database of the server tests. This test only uses it
// to make its own database: the server tests empty "testgem_test" at the same
// time, so the migrations cannot run there.
func adminURL() string {
	if v := os.Getenv("TESTGEM_TEST_DATABASE_URL"); v != "" {
		return v
	}
	return "postgres://testgem:testgem@127.0.0.1:5433/testgem_test?sslmode=disable"
}

func TestOpenAppliesTheMigrations(t *testing.T) {
	ctx := context.Background()
	const name = "testgem_db_unit"
	admin, err := pgx.Connect(ctx, adminURL())
	if err != nil {
		t.Skipf("no test database (%v). Run `make db`.", err)
	}
	drop := func() {
		if _, err := admin.Exec(ctx, `drop database if exists `+name+` with (force)`); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { drop(); admin.Close(ctx) })
	drop()
	if _, err := admin.Exec(ctx, `create database `+name); err != nil {
		t.Skipf("the database user cannot make a database for this test: %v", err)
	}
	u, err := url.Parse(adminURL())
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	target := u.String()

	conn, err := pgx.Connect(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	count := func(sql string) int {
		t.Helper()
		var n int
		if err := conn.QueryRow(ctx, sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	const applied = `select count(*) from goose_db_version where version_id > 0 and is_applied`
	const tables = `select count(*) from information_schema.tables where table_schema = 'public'`

	pool, err := Open(ctx, target)
	if err != nil {
		t.Fatalf("Open on an empty database: %v", err)
	}
	pool.Close()
	want := len(migrationFiles(t))
	if got := count(applied); got != want {
		t.Fatalf("after the first start: %d migrations applied, want %d", got, want)
	}
	for _, table := range []string{"users", "projects", "test_cases", "runs", "run_results", "ai_jobs", "ai_suggestions"} {
		if count(`select count(*) from information_schema.tables where table_schema = 'public' and table_name = '`+table+`'`) != 1 {
			t.Errorf("the table %s is missing after the migrations", table)
		}
	}
	before := count(tables)

	// A second start finds all up to date and changes nothing.
	pool, err = Open(ctx, target)
	if err != nil {
		t.Fatalf("Open on a database that is up to date: %v", err)
	}
	pool.Close()
	if got := count(applied); got != want || count(tables) != before {
		t.Fatalf("the second start changed the database: %d migrations, %d tables (before: %d, %d)", got, count(tables), want, before)
	}
}

func TestOpenErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := Open(ctx, "this is not a database address"); err == nil || !strings.HasPrefix(err.Error(), "connect: ") {
		t.Errorf("an address that is not valid: %v, want a \"connect\" error", err)
	}
	// Port 1 has no database. The error must say which step failed.
	if _, err := Open(ctx, "postgres://u:p@127.0.0.1:1/x?sslmode=disable&connect_timeout=2"); err == nil || !strings.HasPrefix(err.Error(), "ping database: ") {
		t.Errorf("a database that is not there: %v, want a \"ping database\" error", err)
	}
}

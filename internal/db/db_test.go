package db

import (
	"context"
	"database/sql"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func migrationFiles(t *testing.T, kind Kind) []string {
	t.Helper()
	names, err := fs.Glob(Migrations(kind), "*.sql")
	if err != nil || len(names) == 0 {
		t.Fatalf("no migration files of %s in the program: %v", kind, err)
	}
	return names
}

// sqliteBase is the number of the first migration of SQLite. It makes the
// schema of PostgreSQL after the migration with the same number.
const sqliteBase = 29

// The migrations run in the order of their numbers. A gap or a number that is
// there two times means that two branches added a file with the same number.
// SQLite starts at sqliteBase; after it, each migration is in both folders,
// with the same name.
func TestMigrationFilesAreInSequence(t *testing.T) {
	nameRe := regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.sql$`)
	for _, kind := range []Kind{Postgres, SQLite} {
		first := 1
		if kind == SQLite {
			first = sqliteBase
		}
		for i, name := range migrationFiles(t, kind) {
			m := nameRe.FindStringSubmatch(name)
			if m == nil {
				t.Errorf("%s/%s: the name must be like 0001_base.sql", kind, name)
				continue
			}
			if n, _ := strconv.Atoi(m[1]); n != first+i {
				t.Errorf("%s/%s: this file is number %d in the list, so its number must be %04d", kind, name, i+1, first+i)
			}
			text, _ := fs.ReadFile(Migrations(kind), name)
			if !strings.Contains(string(text), "-- +goose Up") || !strings.Contains(string(text), "-- +goose Down") {
				t.Errorf("%s/%s: the file needs a \"-- +goose Up\" part and a \"-- +goose Down\" part", kind, name)
			}
		}
	}
	pg := map[string]bool{}
	for _, name := range migrationFiles(t, Postgres) {
		pg[name] = true
	}
	lite := map[string]bool{}
	for _, name := range migrationFiles(t, SQLite)[1:] {
		lite[name] = true
		if !pg[name] {
			t.Errorf("sqlite/%s has no migration with the same name for PostgreSQL", name)
		}
	}
	for name := range pg {
		if n, _ := strconv.Atoi(name[:4]); n > sqliteBase && !lite[name] {
			t.Errorf("postgres/%s has no migration with the same name for SQLite", name)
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
	want := len(migrationFiles(t, Postgres))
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

// The migration 0026 (test code and steps) on a database with data of the
// version before: the waiting code drift proposals and tasks go away, a case
// with a waiting "the test is gone" is "gone", and the other drifted cases
// are compared again at the next sync.
func TestCodeStepsMigrationOnOldData(t *testing.T) {
	ctx := context.Background()
	const name = "testgem_db_unit_0026"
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
	u, _ := url.Parse(adminURL())
	u.Path = "/" + name
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, Migrations(Postgres))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 25); err != nil {
		t.Fatal(err)
	}
	// Data of version 25: four automated cases. CHK-1 drifted with a waiting
	// update, CHK-2 drifted with a waiting "the test is gone", CHK-3 in sync,
	// CHK-4 manual. A queued and a failed drift task, and a done one.
	for _, q := range []string{
		`insert into projects (key, name) values ('CHK', 'Checkout')`,
		`insert into test_cases (project_id, number, automation, sync_state, code_file) values
			(1, 1, 'automated', 'drifted', 'tests/a.spec.ts'), (1, 2, 'automated', 'drifted', 'tests/b.spec.ts'),
			(1, 3, 'automated', 'in_sync', 'tests/c.spec.ts'), (1, 4, 'manual', 'none', '')`,
		`insert into ai_suggestions (project_id, kind, title, payload) values
			(1, 'drift', 'Update CHK-1', '{"type": "update", "case_number": 1, "ver_source": "code_drift"}'),
			(1, 'drift', 'The test of CHK-2 is gone', '{"type": "deleted", "case_number": 2, "file": "tests/b.spec.ts"}'),
			(1, 'stale', 'Update CHK-3', '{"type": "update", "case_number": 3, "ver_source": "story_change"}')`,
		`insert into ai_jobs (kind, project_id, status) values ('drift_case', 1, 'queued'), ('drift_case', 1, 'failed'), ('drift_case', 1, 'done'), ('stale_case', 1, 'queued')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("the migration on old data: %v", err)
	}
	type row struct {
		Number              int
		Sync, Compare, Kind string
	}
	rows, err := pool.Query(ctx, `select number, sync_state, code_compare, code_kind from test_cases order by number`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		t.Fatal(err)
	}
	want := []row{{1, "in_sync", "", "playwright"}, {2, "drifted", "gone", "playwright"}, {3, "in_sync", "", "playwright"}, {4, "none", "", ""}}
	if !slices.Equal(got, want) {
		t.Errorf("cases after the migration:\n got %+v\nwant %+v", got, want)
	}
	var status string
	if err := pool.QueryRow(ctx, `select status from ai_suggestions where title = 'Update CHK-1'`).Scan(&status); err != nil || status != "rejected" {
		t.Errorf("the waiting code drift update must be dropped: %q %v", status, err)
	}
	var pending int
	if err := pool.QueryRow(ctx, `select count(*) from ai_suggestions where status = 'pending'`).Scan(&pending); err != nil || pending != 2 {
		t.Errorf("'the test is gone' and the story update must still wait: %d %v", pending, err)
	}
	var jobs []string
	rows, err = pool.Query(ctx, `select kind || ':' || status from ai_jobs order by id`)
	if err == nil {
		jobs, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	if err != nil || !slices.Equal(jobs, []string{"drift_case:done", "stale_case:queued"}) {
		t.Errorf("tasks after the migration: %v %v", jobs, err)
	}
}

// Migration 28 makes one precondition of each line of the old text, in the
// cases, in the copies of the runs and in the proposals of the AI. The Down
// part puts the text back.
func TestPreconditionsMigrationOnOldData(t *testing.T) {
	ctx := context.Background()
	const name = "testgem_db_unit_0028"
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
	u, _ := url.Parse(adminURL())
	u.Path = "/" + name
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, Migrations(Postgres))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 27); err != nil {
		t.Fatal(err)
	}
	// Data of version 27: a case with a list in its text, a case with no
	// preconditions, two run copies (one with no preconditions key), and a
	// waiting proposal.
	for _, q := range []string{
		`insert into projects (key, name) values ('CHK', 'Checkout')`,
		`insert into test_cases (project_id, number) values (1, 1), (1, 2)`,
		`insert into case_versions (case_id, version, title, preconditions, author_kind, source, acceptance) values
			(1, 1, 'Pay', E'- The customer is signed in.\r\n\n2. One item is in the cart.\n  * A card is saved.  ', 'user', 'edit', 'direct'),
			(2, 1, 'Browse', '', 'user', 'edit', 'direct')`,
		`insert into runs (project_id, number, name) values (1, 1, 'Round')`,
		`insert into run_items (run_id, case_id, case_version_id, position, title, priority, automation, content) values
			(1, 1, 1, 0, 'Pay', 'medium', 'manual', '{"preconditions": "A\nB", "steps": []}'),
			(1, 2, 2, 1, 'Browse', 'medium', 'manual', '{"steps": []}')`,
		`insert into ai_suggestions (project_id, kind, title, payload) values
			(1, 'stale', 'Update CHK-1', '{"type": "update", "case_number": 1, "content": {"title": "Pay", "preconditions": "Signed in.\nCart full."}}')`,
		// Tests: two compared ones (Gherkin, Playwright), a Gherkin one with the
		// compare off, and a gone Gherkin one.
		`insert into test_cases (project_id, number, automation, code_kind, code_compare, sync_state) values
			(1, 3, 'automated', 'gherkin', 'differs', 'drifted'), (1, 4, 'automated', 'playwright', 'differs', 'drifted'),
			(1, 5, 'automated', 'gherkin', 'off', 'in_sync'), (1, 6, 'automated', 'gherkin', 'gone', 'drifted')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("the migration on old data: %v", err)
	}
	var texts []string
	rows, err := pool.Query(ctx, `select version_id || ':' || position || ':' || text from case_version_preconds order by version_id, position`)
	if err == nil {
		texts, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	want := []string{"1:0:The customer is signed in.", "1:1:One item is in the cart.", "1:2:A card is saved."}
	if err != nil || !slices.Equal(texts, want) {
		t.Errorf("the preconditions of the cases:\n got %q %v\nwant %q", texts, err, want)
	}
	var runs []string
	rows, err = pool.Query(ctx, `select (content->'preconditions')::text from run_items order by id`)
	if err == nil {
		runs, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	wantRuns := []string{`[{"text": "A", "steps": [], "folder": ""}, {"text": "B", "steps": [], "folder": ""}]`, `[]`}
	if err != nil || !slices.Equal(runs, wantRuns) {
		t.Errorf("the run copies:\n got %q %v\nwant %q", runs, err, wantRuns)
	}
	// 0029: a Gherkin scenario is not read yet, until the next sync reads its
	// Background. A Playwright test has no Background and stays as it was.
	var states []string
	rows, err = pool.Query(ctx, `select number || ':' || code_kind || ':' || code_compare || ':' || sync_state from test_cases where number > 2 order by number`)
	if err == nil {
		states, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	if want := []string{"3:::in_sync", "4:playwright:differs:drifted", "5:::in_sync", "6:gherkin:gone:drifted"}; err != nil || !slices.Equal(states, want) {
		t.Errorf("the compared tests after 0029:\n got %q %v\nwant %q", states, err, want)
	}
	var proposal string
	if err := pool.QueryRow(ctx, `select (payload->'content'->'preconditions')::text from ai_suggestions`).Scan(&proposal); err != nil ||
		proposal != `[{"text": "Signed in.", "steps": []}, {"text": "Cart full.", "steps": []}]` {
		t.Errorf("the proposal: %s %v", proposal, err)
	}

	// Down puts one line for each precondition back.
	if _, err := provider.DownTo(ctx, 27); err != nil {
		t.Fatalf("the Down part: %v", err)
	}
	var back, runBack, proposalBack string
	if err := pool.QueryRow(ctx, `select preconditions from case_versions where id = 1`).Scan(&back); err != nil ||
		back != "The customer is signed in.\nOne item is in the cart.\nA card is saved." {
		t.Errorf("after Down, the case text is %q %v", back, err)
	}
	if err := pool.QueryRow(ctx, `select content->>'preconditions' from run_items where id = 1`).Scan(&runBack); err != nil || runBack != "A\nB" {
		t.Errorf("after Down, the run copy is %q %v", runBack, err)
	}
	if err := pool.QueryRow(ctx, `select payload->'content'->>'preconditions' from ai_suggestions`).Scan(&proposalBack); err != nil ||
		proposalBack != "Signed in.\nCart full." {
		t.Errorf("after Down, the proposal is %q %v", proposalBack, err)
	}
}

// An install that set no database address used the PostgreSQL in Docker
// before 2026-12-03. testgem must not start a new, empty SQLite install in
// its place: the first visitor of an empty install makes the admin.
func TestCheckNewDefault(t *testing.T) {
	ctx := context.Background()
	const name = "testgem_db_unit_old"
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
	u, _ := url.Parse(adminURL())
	u.Path = "/" + name
	old := u.String()
	conn, err := pgx.Connect(ctx, old)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	file := filepath.Join(t.TempDir(), "testgem.db")

	// No users table: not an install.
	if err := CheckNewDefault(ctx, file, old); err != nil {
		t.Fatalf("a database with no install: %v", err)
	}
	if _, err := conn.Exec(ctx, `create table users (id bigint)`); err != nil {
		t.Fatal(err)
	}
	if err := CheckNewDefault(ctx, file, old); err != nil {
		t.Fatalf("an install with no members: %v", err)
	}
	if _, err := conn.Exec(ctx, `insert into users values (1), (2)`); err != nil {
		t.Fatal(err)
	}
	err = CheckNewDefault(ctx, file, old)
	if err == nil || !strings.Contains(err.Error(), "2 members") || !strings.Contains(err.Error(), "TESTGEM_DATABASE_URL="+old) ||
		!strings.Contains(err.Error(), "TESTGEM_DATABASE_URL=sqlite:"+file) {
		t.Fatalf("an old install with members: %v", err)
	}
	// The SQLite file is there already: the owner chose it.
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckNewDefault(ctx, file, old); err != nil {
		t.Fatalf("with the SQLite file: %v", err)
	}
	// No PostgreSQL at the old address.
	if err := CheckNewDefault(ctx, filepath.Join(t.TempDir(), "x.db"), "postgres://testgem:testgem@127.0.0.1:1/testgem?sslmode=disable"); err != nil {
		t.Fatalf("no old database: %v", err)
	}
}

func TestWhere(t *testing.T) {
	for in, want := range map[string]string{
		"sqlite:data/testgem.db": "SQLite file data/testgem.db",
		"postgres://testgem:secret@db.example.com:5432/testgem?sslmode=require": "PostgreSQL at db.example.com:5432/testgem",
	} {
		if got := Where(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}

// Migration 43 moves the test of each case and its check to case_tests: one
// row for each automated case with a test, with all of its check state, so no
// case loses its approval. The warnings, the tasks and the log of checks name
// that test. The Down part puts the test back on the case.
func TestCaseTestsMigrationOnOldData(t *testing.T) {
	ctx := context.Background()
	seed := []string{
		`insert into projects (key, name) values ('CHK', 'Checkout')`,
		`insert into test_cases (project_id, number, automation, sync_state, code_file, code_line, code_title, code_kind, code_text, code_hash,
			code_compare, ok_hash, ok_text, review_pair, code_findings, code_issue_url) values
			(1, 1, 'automated', 'drifted', 'tests/a.spec.ts', 3, 'pays', 'playwright', 'code a', 'h1', 'differs', 'h0', 'old a', 'h1:g', '[{"kind":"rule","text":"x"}]', 'https://x/1'),
			(1, 2, 'automated', 'in_sync', 'tests/b.spec.ts', 5, 'ships', 'playwright', 'code b', 'h2', 'same', 'h2', 'code b', '', '[]', ''),
			(1, 3, 'manual', 'none', '', null, '', '', '', '', '', '', '', '', '[]', '')`,
		`insert into code_checks (project_id, case_id, result) values (1, 1, 'review')`,
		`insert into ai_suggestions (project_id, kind, title, payload) values
			(1, 'drift', 'Check the test of CHK-TC1', '{"type": "review", "case_number": 1, "code_hash": "h1:g"}')`,
		`insert into ai_jobs (kind, project_id, payload) values ('check_code', 1, '{"case_id": 2}')`,
	}
	type testRow struct {
		Case               int
		File, Text, OkText string
		Compare            string
		All                bool
	}
	wantTests := []testRow{{1, "tests/a.spec.ts", "code a", "old a", "differs", true}, {2, "tests/b.spec.ts", "code b", "code b", "same", true}}
	check := func(t *testing.T, q interface {
		Query(context.Context, string, ...any) (pgx.Rows, error)
		QueryRow(context.Context, string, ...any) pgx.Row
	}) {
		t.Helper()
		rows, err := q.Query(ctx, `select c.number, t.file, t.code_text, t.ok_text, t.code_compare, t.tag_all
			from case_tests t join test_cases c on c.id = t.case_id order by c.number`)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[testRow])
		if err != nil || !slices.Equal(got, wantTests) {
			t.Fatalf("the tests after the migration:\n got %+v %v\nwant %+v", got, err, wantTests)
		}
		var sugTest, jobTest, checkTest, test1, test2 int64
		if err := q.QueryRow(ctx, `select (select t.id from case_tests t join test_cases c on c.id = t.case_id where c.number = 1),
			(select t.id from case_tests t join test_cases c on c.id = t.case_id where c.number = 2),
			(select test_id from code_checks), (select cast(payload->>'test_id' as bigint) from ai_suggestions),
			(select cast(payload->>'test_id' as bigint) from ai_jobs)`).Scan(&test1, &test2, &checkTest, &sugTest, &jobTest); err != nil {
			t.Fatal(err)
		}
		if checkTest != test1 || sugTest != test1 || jobTest != test2 {
			t.Errorf("the check, the warning and the task must name the test: %d %d %d, want %d %d %d", checkTest, sugTest, jobTest, test1, test1, test2)
		}
	}
	down := func(t *testing.T, q interface {
		QueryRow(context.Context, string, ...any) pgx.Row
	}) {
		t.Helper()
		var text, ok, url string
		if err := q.QueryRow(ctx, `select code_text, ok_text, code_issue_url from test_cases where number = 1`).Scan(&text, &ok, &url); err != nil ||
			text != "code a" || ok != "old a" || url != "https://x/1" {
			t.Errorf("the Down part must put the test back on the case: %q %q %q %v", text, ok, url, err)
		}
	}

	t.Run("postgres", func(t *testing.T) {
		const name = "testgem_db_unit_0043"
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
		u, _ := url.Parse(adminURL())
		u.Path = "/" + name
		pool, err := pgxpool.New(ctx, u.String())
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		sqlDB := stdlib.OpenDBFromPool(pool)
		defer sqlDB.Close()
		provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, Migrations(Postgres))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := provider.UpTo(ctx, 42); err != nil {
			t.Fatal(err)
		}
		for _, q := range seed {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := provider.UpTo(ctx, 43); err != nil {
			t.Fatalf("the migration on old data: %v", err)
		}
		check(t, pool)
		if _, err := provider.Down(ctx); err != nil {
			t.Fatalf("the Down part: %v", err)
		}
		down(t, pool)
	})

	t.Run("sqlite", func(t *testing.T) {
		registerFunctions()
		d, err := sql.Open("sqlite", sqliteDSN(filepath.Join(t.TempDir(), "m.db"), false))
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		d.SetMaxOpenConns(1)
		provider, err := goose.NewProvider(goose.DialectSQLite3, d, Migrations(SQLite))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := provider.UpTo(ctx, 42); err != nil {
			t.Fatal(err)
		}
		for _, q := range seed {
			if _, err := d.ExecContext(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := provider.UpTo(ctx, 43); err != nil {
			t.Fatalf("the migration on old data: %v", err)
		}
		// The same reads as the server: the SQL of PostgreSQL, rewritten.
		q := &sqliteDB{writer: d, reader: d, locks: map[string]*sync.Mutex{}}
		check(t, q)
		if _, err := provider.Down(ctx); err != nil {
			t.Fatalf("the Down part: %v", err)
		}
		down(t, q)
	})
}

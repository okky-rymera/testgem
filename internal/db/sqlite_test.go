package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func openTemp(t *testing.T) DB {
	t.Helper()
	d, err := Open(context.Background(), "sqlite:"+filepath.Join(t.TempDir(), "unit.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func TestParse(t *testing.T) {
	for _, c := range []struct {
		in, target string
		kind       Kind
	}{
		{"postgres://u:p@h/db", "postgres://u:p@h/db", Postgres},
		{"postgresql://u:p@h/db", "postgresql://u:p@h/db", Postgres},
		{"sqlite:data/testgem.db", "data/testgem.db", SQLite},
		{"sqlite:///var/lib/testgem.db", "/var/lib/testgem.db", SQLite},
		{"file:/tmp/x.db", "/tmp/x.db", SQLite},
		{"/srv/testgem.sqlite", "/srv/testgem.sqlite", SQLite},
	} {
		kind, target, err := Parse(c.in)
		if err != nil || kind != c.kind || target != c.target {
			t.Errorf("Parse(%q) = %s %q %v, want %s %q", c.in, kind, target, err, c.kind, c.target)
		}
	}
	if _, _, err := Parse("mysql://x"); err == nil {
		t.Error("an address of another database must fail")
	}
	// testgem adds its own driver options: options in the address would
	// become a part of the file name.
	for _, in := range []string{"file:/srv/testgem.db?mode=rwc", "sqlite:data/testgem.db?_pragma=foreign_keys(0)"} {
		if _, _, err := Parse(in); err == nil || !strings.Contains(err.Error(), "no options") {
			t.Errorf("Parse(%q) must refuse the options: %v", in, err)
		}
	}
}

func TestSQLiteOpenAppliesTheMigrations(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "m.db")
	d, err := Open(ctx, "sqlite:"+path)
	if err != nil {
		t.Fatalf("Open on a new file: %v", err)
	}
	if d.Kind() != SQLite || !d.Vectors() {
		t.Fatalf("kind %s, vectors %v", d.Kind(), d.Vectors())
	}
	tables := func() []string {
		rows, err := d.Query(ctx, `select name from sqlite_master where type = 'table' and name not like 'sqlite\_%' escape '\' order by name`)
		if err != nil {
			t.Fatal(err)
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return names
	}
	before := tables()
	for _, table := range []string{"users", "projects", "test_cases", "runs", "run_results", "ai_jobs", "ai_suggestions", "goose_db_version"} {
		if !slices.Contains(before, table) {
			t.Errorf("the table %s is missing after the migrations", table)
		}
	}
	d.Close()
	// A second start finds all up to date and changes nothing.
	d, err = Open(ctx, "sqlite:"+path)
	if err != nil {
		t.Fatalf("Open on a file that is up to date: %v", err)
	}
	defer d.Close()
	if after := tables(); !slices.Equal(before, after) {
		t.Fatalf("the second start changed the tables:\n%v\n%v", before, after)
	}
}

// The database holds the password hashes and the secret test data. Only the
// account of the server reads its file, and the two files of the WAL mode:
// a new file, and a file that is there with a wider mode.
func TestSQLiteFilesArePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no file modes")
	}
	ctx := context.Background()
	modes := func(path string) map[string]fs.FileMode {
		out := map[string]fs.FileMode{}
		for _, end := range []string{"", "-wal", "-shm"} {
			st, err := os.Stat(path + end)
			if err != nil {
				t.Fatalf("the file %s is not there: %v", filepath.Base(path)+end, err)
			}
			out[end] = st.Mode().Perm()
		}
		return out
	}
	check := func(what, path string) {
		t.Helper()
		for end, mode := range modes(path) {
			if mode != 0o600 {
				t.Errorf("%s: the file %s has the mode %o, want 600", what, filepath.Base(path)+end, mode)
			}
		}
	}
	write := func(d DB) {
		t.Helper()
		// A write and an open read keep the WAL files on the disk.
		if _, err := d.Exec(ctx, `insert into settings (key, value) values ('mode-test', '{}') on conflict (key) do update set value = '{}'`); err != nil {
			t.Fatal(err)
		}
	}

	path := filepath.Join(t.TempDir(), "private.db")
	d, err := Open(ctx, "sqlite:"+path)
	if err != nil {
		t.Fatal(err)
	}
	write(d)
	check("a new database", path)
	// An older testgem left the three files open for each account. The
	// files stay on the disk while a connection is open, so the modes
	// change under an open database, as after a start of the old program.
	for end := range modes(path) {
		if err := os.Chmod(path+end, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d2, err := Open(ctx, "sqlite:"+path)
	if err != nil {
		t.Fatal(err)
	}
	write(d2)
	check("a database with open files", path)
	d2.Close()
	d.Close()

	// The database file alone, as after a clean stop of the old program.
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	d, err = Open(ctx, "sqlite:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	write(d)
	check("a database file with the mode 644", path)
}

// The two schemas must have the same tables and the same columns. A
// migration that changes only one of them fails here.
func TestSchemasMatch(t *testing.T) {
	ctx := context.Background()
	const name = "testgem_db_unit_schema"
	admin, err := pgx.Connect(ctx, adminURL())
	if err != nil {
		t.Skipf("no test database (%v). Run `make db`.", err)
	}
	drop := func() { _, _ = admin.Exec(ctx, `drop database if exists `+name+` with (force)`) }
	t.Cleanup(func() { drop(); admin.Close(ctx) })
	drop()
	if _, err := admin.Exec(ctx, `create database `+name); err != nil {
		t.Skipf("the database user cannot make a database for this test: %v", err)
	}
	u, _ := url.Parse(adminURL())
	u.Path = "/" + name
	pg, err := Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	lite := openTemp(t)

	columns := func(d DB, q string) []string {
		rows, err := d.Query(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		out, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		sort.Strings(out)
		return out
	}
	want := columns(pg, `select table_name || '.' || column_name from information_schema.columns
		where table_schema = current_schema() and table_name <> 'goose_db_version'`)
	got := columns(lite, `select m.name || '.' || c.name from sqlite_master m, pragma_table_info(m.name) c
		where m.type = 'table' and m.name not like 'sqlite\_%' escape '\' and m.name <> 'goose_db_version'`)
	// The vector column of PostgreSQL is there only with pgvector (see
	// postgres.go); SQLite has it always.
	got = slices.DeleteFunc(got, func(c string) bool { return c == "embeddings.vec" && !pg.Vectors() })
	if !slices.Equal(got, want) {
		for _, c := range want {
			if !slices.Contains(got, c) {
				t.Errorf("SQLite has no column %s", c)
			}
		}
		for _, c := range got {
			if !slices.Contains(want, c) {
				t.Errorf("PostgreSQL has no column %s", c)
			}
		}
	}
}

func TestTranslate(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`select count(*)::int from x`, `select cast(count(*) as integer) from x`},
		{`select (payload->>'n')::int = $2`, `select cast((payload->>'n') as integer) = $2`},
		{`select sum(cost)::float8, a::text, b::jsonb`, `select cast(sum(cost) as real), cast(a as text), b`},
		{`select '::int' from x`, `select '::int' from x`},
		{`where id = any($1)`, `where id in (select value from json_each($1))`},
		{`where email = any($2::citext[])`, `where email in (select value from json_each($2))`},
		{`where $1 = any(v.tags)`, `where $1 in (select value from json_each(v.tags))`},
		{`where t > now() - interval '7 days'`, `where t > tg_add(now(), -604800)`},
		{`set u = now() + interval '1 day 2 hours'`, `set u = tg_add(now(), 93600)`},
		{`set u = now() + make_interval(days => $5)`, `set u = tg_add(now(), ($5) * 86400)`},
		{`least(e, created_at + make_interval(days => $1))`, `min(e, tg_add(created_at, ($1) * 86400))`},
		{`select id from t where id = $1 for update`, `select id from t where id = $1`},
		{`select id from ai_jobs order by id limit 1 for update skip locked`, `select id from ai_jobs order by id limit 1`},
		{`where v.title ilike $3`, `where tg_ilike(v.title, $3)`},
		// "||" binds closer than ilike: the whole chain is one side.
		{`where a ilike '%' || $1 || '%' and b = 1`, `where tg_ilike(a, '%' || $1 || '%') and b = 1`},
		{`where a || ' ' || b ilike $1`, `where tg_ilike(a || ' ' || b, $1)`},
		{`where (a ilike $1 or b ilike $2)`, `where (tg_ilike(a, $1) or tg_ilike(b, $2))`},
		// A cast on the operand of an interval.
		{`where t > $1::timestamptz - interval '7 days'`, `where t > tg_add($1, -604800)`},
		{`set u = $1::timestamptz + make_interval(days => $2::int)`, `set u = tg_add($1, (cast($2 as integer)) * 86400)`},
		{`select (t + interval '1 day')::text`, `select cast((tg_add(t, 86400)) as text)`},
		{`select array_agg(a.key order by a.created_at)`, `select json_group_array(a.key order by a.created_at)`},
		{`select bool_or(x = 1), jsonb_build_object('a', 1)`, `select max(x = 1), json_object('a', 1)`},
		{`update users u set name = $2 where u.id = $1 returning u.id, u.name`, `update users as u set name = $2 where u.id = $1 returning users.id, users.name`},
		{`delete from runs x where x.id = $1`, `delete from runs as x where x.id = $1`},
		{`lock table users in exclusive mode`, `select 1`},
		{`select 1 from jsonb_array_elements(g.payload->'uses') as u(value) where u.value->>'n' = '1'`, `select 1 from json_each(g.payload->'uses') as u where u.value->>'n' = '1'`},
		{`floor(extract(epoch from u.photo_at) * 1000)`, `floor(((julianday(u.photo_at) - 2440587.5) * 86400.0) * 1000)`},
		{"select 1 -- for update\n", "select 1 -- for update\n"},
	} {
		got, err := translate(c.in)
		if err != nil || got != c.want {
			t.Errorf("translate(%q)\n got %q %v\nwant %q", c.in, got, err, c.want)
		}
	}
	for _, in := range []string{
		`select distinct on (a) id from t`,
		`select x from t, unnest(t.tags) x`,
		`select 1 from t left join lateral (select 1) s on true`,
		`select jsonb_array_elements(x) from t`,
		`where tags && $1`,
		`select x::interval`,
		`where a ilike $1 + 1`,
		`where 1 + a ilike $1`,
	} {
		if _, err := translate(in); err == nil {
			t.Errorf("translate(%q) must fail: SQLite has no such form", in)
		}
	}
}

func TestLikeMatchesPostgres(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()
	for _, c := range []struct {
		q    string
		args []any
		want bool
	}{
		{`select 'Hello' like 'hello'`, nil, false}, // LIKE of PostgreSQL is case-sensitive
		{`select 'Hello' like 'H%'`, nil, true},
		{`select 'a_b' like 'a\_b'`, nil, true}, // \ is the escape
		{`select 'axb' like 'a\_b'`, nil, false},
		{`select 'ÉCOLE' ilike $1`, []any{"%école%"}, true}, // ILIKE knows each letter
		{`select 'Straße' ilike $1`, []any{"STRASSE"}, false},
		{`select 'Hello' ilike $1`, []any{"h_llo"}, true},
	} {
		var got bool
		if err := d.QueryRow(ctx, c.q, c.args...).Scan(&got); err != nil || got != c.want {
			t.Errorf("%s %v = %v %v, want %v", c.q, c.args, got, err, c.want)
		}
	}
}

// Values go in and come back as pgx gives them for PostgreSQL.
func TestSQLiteValues(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()
	type step struct {
		Action string `json:"action"`
	}
	if _, err := d.Exec(ctx, `create table v (id integer primary key, t text, tags text, steps text, b blob, ok boolean, n integer, note text)`); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 11, 3, 10, 4, 5, 678_900_000, time.FixedZone("WITA", 8*3600))
	hash := []byte{0x9f, 0x00, 0xff, 0x10, 0x7b}
	if _, err := d.Exec(ctx, `insert into v (id, t, tags, steps, b, ok, n, note) values ($1, $2, $3, $4, $5, $6, $7, $8)`,
		1, when, []string{"smoke", "pay"}, []step{{"Pay."}}, hash, true, int32(7), nil); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := d.QueryRow(ctx, `select t from v`).Scan(&raw); err != nil || raw != "2026-11-03T02:04:05.678Z" {
		t.Fatalf("a time is stored as %q %v, want UTC with milliseconds", raw, err)
	}
	var (
		gotT     time.Time
		gotTags  []string
		gotSteps []step
		gotB     []byte
		gotOK    bool
		gotN     int
		gotNote  *string
		noTime   *time.Time
		hasTag   bool
		recent   bool
	)
	err := d.QueryRow(ctx, `select t, tags, steps, b, ok, n, note, null, 'pay' = any(tags), t > now() - interval '1 day' from v`).
		Scan(&gotT, &gotTags, &gotSteps, &gotB, &gotOK, &gotN, &gotNote, &noTime, &hasTag, &recent)
	if err != nil {
		t.Fatal(err)
	}
	if !gotT.Equal(when.Truncate(time.Millisecond)) || !slices.Equal(gotTags, []string{"smoke", "pay"}) || len(gotSteps) != 1 ||
		gotSteps[0].Action != "Pay." || string(gotB) != string(hash) || !gotOK || gotN != 7 || gotNote != nil || noTime != nil || !hasTag || recent {
		t.Fatalf("values: %v %v %v %x %v %v %v %v %v %v", gotT, gotTags, gotSteps, gotB, gotOK, gotN, gotNote, noTime, hasTag, recent)
	}
	// JSON that the code made with json.Marshal is JSON text for SQLite.
	js, _ := json.Marshal(map[string]int{"case_number": 4})
	if _, err := d.Exec(ctx, `update v set note = $1`, js); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.QueryRow(ctx, `select (note->>'case_number')::int from v`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("a JSON value in bytes: %d %v", n, err)
	}
	if err := d.QueryRow(ctx, `select id from v where id = 2`).Scan(&n); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("no row must give pgx.ErrNoRows: %v", err)
	}
}

func TestSQLiteForeignKeysAndUniqueKeys(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()
	if _, err := d.Exec(ctx, `insert into projects (key, name) values ('CHK', 'Checkout')`); err != nil {
		t.Fatal(err)
	}
	_, err := d.Exec(ctx, `insert into projects (key, name) values ('CHK', 'Again')`)
	if !IsUniqueViolation(err) {
		t.Fatalf("a second key CHK: %v, want a unique violation", err)
	}
	if _, err := d.Exec(ctx, `insert into projects (key, name) values ('chk', 'Small')`); err == nil {
		t.Fatal("the check of the key (REGEXP) must refuse small letters")
	}
	_, err = d.Exec(ctx, `insert into folders (project_id, kind, name) values (99, 'case', 'X')`)
	if !IsForeignKeyViolation(err) {
		t.Fatalf("a folder of a project that is not there: %v, want a foreign key violation", err)
	}
	if _, err := d.Exec(ctx, `insert into folders (project_id, kind, name) values (1, 'case', 'X')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(ctx, `delete from projects where key = 'CHK'`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.QueryRow(ctx, `select count(*) from folders`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the delete of a project must delete its folders: %d %v", n, err)
	}
}

// Many writers and readers at the same time: no write fails with "database
// is locked", and a read does not wait for an open write transaction.
func TestSQLiteParallelWritesAndReads(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()
	if _, err := d.Exec(ctx, `create table hits (id integer primary key, who integer not null)`); err != nil {
		t.Fatal(err)
	}
	const writers, each = 16, 40
	var wg sync.WaitGroup
	errs := make(chan error, writers*each*2)
	for w := range writers {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range each {
				tx, err := d.Begin(ctx)
				if err != nil {
					errs <- err
					return
				}
				// Read, then write, in one transaction: the case that fails
				// with "database is locked" when two transactions both read first.
				var n int
				if err := tx.QueryRow(ctx, `select count(*) from hits where who = $1`, w).Scan(&n); err != nil {
					errs <- err
				}
				if _, err := tx.Exec(ctx, `insert into hits (who) values ($1)`, w); err != nil {
					errs <- err
				}
				if err := tx.Commit(ctx); err != nil {
					errs <- err
				}
			}
		}()
		go func() {
			defer wg.Done()
			for range each {
				var n int
				if err := d.QueryRow(ctx, `select count(*) from hits`).Scan(&n); err != nil {
					errs <- err
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	var n int
	if err := d.QueryRow(ctx, `select count(*) from hits`).Scan(&n); err != nil || n != writers*each {
		t.Fatalf("%d rows, want %d: %v", n, writers*each, err)
	}

	// A read while a write transaction is open answers at once, with the
	// data of the last commit.
	tx, err := d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `delete from hits`); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := d.QueryRow(ctx, `select count(*) from hits`).Scan(&n); err != nil || n != writers*each {
		t.Fatalf("a read during a write: %d %v", n, err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("the read waited %s for the write", time.Since(start))
	}
}

// A write outside a transaction that the same code holds open would wait for
// ever. It fails after WriteWait with a clear error.
func TestSQLiteWriteWaitEnds(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()
	old := WriteWait
	WriteWait = 200 * time.Millisecond
	defer func() { WriteWait = old }()
	tx, err := d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = d.Exec(ctx, `insert into project_groups (name) values ('x')`)
	if err == nil || !strings.Contains(err.Error(), "busy with another write") {
		t.Fatalf("a write while a transaction holds the file: %v", err)
	}
}

func TestSQLiteSavepoint(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()
	tx, err := d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `insert into project_groups (name) values ('kept')`); err != nil {
		t.Fatal(err)
	}
	inner, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inner.Exec(ctx, `insert into project_groups (name) values ('dropped')`); err != nil {
		t.Fatal(err)
	}
	if err := inner.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	rows, _ := d.Query(ctx, `select name from project_groups`)
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || !slices.Equal(names, []string{"kept"}) {
		t.Fatalf("groups: %v %v", names, err)
	}
}

func TestSQLiteLock(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()
	unlock, err := d.Lock(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	wait, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := d.Lock(wait, "a"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a second lock with the same name must wait: %v", err)
	}
	other, err := d.Lock(ctx, "b")
	if err != nil {
		t.Fatalf("a lock with another name must not wait: %v", err)
	}
	other()
	unlock()
	again, err := d.Lock(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	again()
}

func ExampleParse() {
	kind, path, _ := Parse("sqlite:data/testgem.db")
	fmt.Println(kind, path)
	// Output: sqlite data/testgem.db
}

// TestVectors stores vectors and finds the nearest one, on SQLite and (when
// the test database has pgvector) on PostgreSQL. On SQLite the select runs
// on the reader connections, and in a write transaction on the writer.
func TestVectors(t *testing.T) {
	ctx := context.Background()
	check := func(t *testing.T, d DB, vecType string) {
		if !d.Vectors() {
			t.Skip("the database has no vectors")
		}
		if _, err := d.Exec(ctx, `create table vt (id integer primary key, vec `+vecType+`)`); err != nil {
			t.Fatal(err)
		}
		k := d.Kind()
		for id, v := range [][]float32{{1, 0, 0}, {0.8, 0.6, 0}, {0, 0, 1}} {
			if _, err := d.Exec(ctx, `insert into vt (id, vec) values ($1, `+k.VectorParam(2)+`)`, id+1, VectorText(v)); err != nil {
				t.Fatal(err)
			}
		}
		// A NULL vector is stored as NULL.
		if _, err := d.Exec(ctx, `insert into vt (id, vec) values (8, `+k.VectorParam(1)+`)`, nil); err != nil {
			t.Fatal(err)
		}
		q := `select id, ` + k.CosineDistance("vec", k.VectorParam(1)) + ` as d from vt where vec is not null order by d, id limit 2`
		want := VectorText([]float32{0.9, 0.5, 0})
		read := func(q1 interface {
			Query(context.Context, string, ...any) (pgx.Rows, error)
		}) {
			t.Helper()
			rows, err := q1.Query(ctx, q, want)
			if err != nil {
				t.Fatal(err)
			}
			type hit struct {
				ID int64
				D  float64
			}
			got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[hit])
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 2 || got[0].ID != 2 || got[1].ID != 1 || got[0].D < 0 || got[0].D > 0.01 || got[1].D < got[0].D {
				t.Fatalf("nearest vectors: %+v", got)
			}
		}
		read(d)
		tx, err := d.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `insert into vt (id, vec) values (9, `+k.VectorParam(1)+`)`, VectorText([]float32{0, 1, 0})); err != nil {
			t.Fatal(err)
		}
		read(tx)
	}
	t.Run("sqlite", func(t *testing.T) { check(t, openTemp(t), "blob") })
	t.Run("postgres", func(t *testing.T) {
		admin, err := pgx.Connect(ctx, adminURL())
		if err != nil {
			t.Skipf("no test database (%v). Run `make db`.", err)
		}
		const name = "testgem_db_unit_vectors"
		drop := func() { _, _ = admin.Exec(ctx, `drop database if exists `+name+` with (force)`) }
		t.Cleanup(func() { drop(); admin.Close(ctx) })
		drop()
		if _, err := admin.Exec(ctx, `create database `+name); err != nil {
			t.Skipf("the database user cannot make a database for this test: %v", err)
		}
		u, _ := url.Parse(adminURL())
		u.Path = "/" + name
		pg, err := Open(ctx, u.String())
		if err != nil {
			t.Fatal(err)
		}
		defer pg.Close()
		check(t, pg, "vector")
	})
}

func TestVectorText(t *testing.T) {
	if got := VectorText([]float32{1, -0.25, 0.1}); got != "[1,-0.25,0.1]" {
		t.Fatalf("VectorText: %s", got)
	}
}

package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Row keys of the test data.
const (
	rowA = "aaaaaaaa-0000-4000-8000-000000000001"
	rowB = "aaaaaaaa-0000-4000-8000-000000000002"
	rowC = "aaaaaaaa-0000-4000-8000-000000000003"
	rowD = "aaaaaaaa-0000-4000-8000-000000000004"
	rowX = "aaaaaaaa-0000-4000-8000-000000000005"
	rowY = "aaaaaaaa-0000-4000-8000-000000000006"
	rowZ = "aaaaaaaa-0000-4000-8000-000000000007"
)

// checkRowNumbers runs the migration 0040 on data of version 39, and checks
// the numbers that it gives to the rows, the data sets and the results.
func checkRowNumbers(t *testing.T, sqlDB *sql.DB, provider *goose.Provider) {
	t.Helper()
	ctx := context.Background()
	if _, err := provider.UpTo(ctx, 39); err != nil {
		t.Fatal(err)
	}
	// Case 1: version 1 has the rows A, B, C. Version 2 (the current one)
	// has B, A, D: the rows moved, C was deleted, D is new. Case 2 uses data
	// set 1 (rows X, Y). A run holds case 1 at version 1, and case 2.
	for _, q := range []string{
		`insert into projects (key, name) values ('CHK', 'Checkout')`,
		`insert into test_cases (project_id, number) values (1, 1), (1, 2)`,
		`insert into data_sets (project_id, name, params, rows) values (1, 'Cards', '[]',
			'[{"row_key": "` + rowX + `", "values": {"card": "Visa"}}, {"row_key": "` + rowY + `", "values": {"card": "Amex"}}]')`,
		`insert into case_versions (case_id, version, title, author_kind, source, acceptance) values
			(1, 1, 'Pay', 'user', 'edit', 'direct'), (1, 2, 'Pay', 'user', 'edit', 'direct')`,
		`insert into case_versions (case_id, version, title, author_kind, source, acceptance, data_set_id) values
			(2, 1, 'Pay by card', 'user', 'edit', 'direct', 1)`,
		`update test_cases set current_version_id = case when number = 1 then 2 else 3 end`,
		`insert into case_version_rows (version_id, position, row_key) values
			(1, 0, '` + rowA + `'), (1, 1, '` + rowB + `'), (1, 2, '` + rowC + `'),
			(2, 0, '` + rowB + `'), (2, 1, '` + rowA + `'), (2, 2, '` + rowD + `')`,
		`insert into runs (project_id, number, name) values (1, 1, 'Round')`,
		`insert into run_items (run_id, case_id, case_version_id, position, title, priority, automation, content) values
			(1, 1, 1, 0, 'Pay', 'medium', 'manual', '{}'), (1, 2, 3, 1, 'Pay by card', 'medium', 'manual', '{}')`,
		`insert into run_results (run_item_id, row_position, row_key) values
			(1, 0, '` + rowA + `'), (1, 1, '` + rowB + `'), (1, 2, '` + rowC + `'),
			(2, 0, '` + rowY + `'), (2, 1, '` + rowZ + `')`,
		`insert into runs (project_id, number, name) values (1, 2, 'No rows')`,
		`insert into run_items (run_id, case_id, case_version_id, position, title, priority, automation, content) values
			(2, 1, 2, 0, 'Pay', 'medium', 'manual', '{}')`,
		`insert into run_results (run_item_id) values (3)`,
		`insert into run_unlinked (run_id, title, status) values (1, 'no tag', 'passed')`,
	} {
		if _, err := sqlDB.ExecContext(ctx, q); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("the migration on old data: %v", err)
	}
	strs := func(q string) []string {
		t.Helper()
		rows, err := sqlDB.QueryContext(ctx, q)
		if err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
		defer rows.Close()
		out := []string{}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return out
	}
	short := func(key string) string { return strings.ToUpper(key[len(key)-1:]) }
	// The current rows get the number of their place; C, only in version 1,
	// gets the next number. A row has the same number in each version.
	got := []string{}
	for _, s := range strs(`select r.version_id || ':' || r.row_key || ':' || r.number from case_version_rows r order by r.version_id, r.position`) {
		parts := strings.Split(s, ":")
		got = append(got, parts[0]+":"+short(parts[1])+":"+parts[2])
	}
	if want := []string{"1:1:2", "1:2:1", "1:3:4", "2:2:1", "2:1:2", "2:4:3"}; !slices.Equal(got, want) {
		t.Errorf("the numbers of the case rows (version:row:number):\n got %q\nwant %q", got, want)
	}
	// The data set rows get the number of their place, and row_seq their count.
	var setRows string
	var seq int
	if err := sqlDB.QueryRowContext(ctx, `select rows, row_seq from data_sets`).Scan(&setRows, &seq); err != nil {
		t.Fatal(err)
	}
	var set []struct {
		RowKey string            `json:"row_key"`
		Number int               `json:"number"`
		Values map[string]string `json:"values"`
	}
	if err := json.Unmarshal([]byte(setRows), &set); err != nil || len(set) != 2 || set[0].RowKey != rowX || set[0].Number != 1 ||
		set[1].Number != 2 || set[1].Values["card"] != "Amex" || seq != 2 {
		t.Errorf("the data set rows: %s (row_seq %d) %v", setRows, seq, err)
	}
	// A result gets the number of its row: from the case (also an older
	// version), from the data set, else the place of the row; 0 with no row.
	if got, want := strs(`select row_number || '' from run_results order by id`), []string{"2", "1", "4", "2", "2", "0"}; !slices.Equal(got, want) {
		t.Errorf("the numbers of the results:\n got %q\nwant %q", got, want)
	}
	if got := strs(`select reason from run_unlinked`); !slices.Equal(got, []string{""}) {
		t.Errorf("the reason of an old test with no case: %q", got)
	}

	// Down takes the numbers away from the data set rows.
	if _, err := provider.DownTo(ctx, 39); err != nil {
		t.Fatalf("the Down part: %v", err)
	}
	if got := strs(`select rows from data_sets`); len(got) != 1 || strings.Contains(got[0], "number") || !strings.Contains(got[0], "Amex") {
		t.Errorf("after Down, the data set rows: %q", got)
	}
}

func TestRowNumbersMigrationSQLite(t *testing.T) {
	registerFunctions()
	sqlDB, err := sql.Open("sqlite", sqliteDSN(filepath.Join(t.TempDir(), "rows.db"), false))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, Migrations(SQLite))
	if err != nil {
		t.Fatal(err)
	}
	checkRowNumbers(t, sqlDB, provider)
}

func TestRowNumbersMigrationPostgres(t *testing.T) {
	ctx := context.Background()
	const name = "testgem_db_unit_0040"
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
	checkRowNumbers(t, sqlDB, provider)
}

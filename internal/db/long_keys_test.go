package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
)

// TestLongKeysMigrationSQLite runs the migration 0041 on SQLite data of
// version 40. It makes the projects table again, so it must keep each row of
// each table that points to a project (a drop with the foreign keys on would
// delete them), the old keys, and the counter of the project IDs.
func TestLongKeysMigrationSQLite(t *testing.T) {
	ctx := context.Background()
	sqlDB, provider := sqliteAt40(t)
	exec := func(q string) {
		t.Helper()
		if _, err := sqlDB.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	count := func(q string) int {
		t.Helper()
		var n int
		if err := sqlDB.QueryRowContext(ctx, q).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	// Project 3 is deleted, so the next project ID is 4, not 3.
	exec(`insert into projects (key, name, repo_state) values ('CHK', 'Checkout', 'missing'), ('WEB', 'Web', ''), ('GONE', 'Gone', '')`)
	exec(`delete from projects where id = 3`)
	exec(`insert into project_key_aliases (key, project_id) values ('OLD', 1)`)
	exec(`insert into test_cases (project_id, number) values (1, 1), (1, 2), (2, 1)`)
	if _, err := sqlDB.ExecContext(ctx, `insert into projects (key, name) values ('WCVBOOKING', 'Too long before')`); err == nil {
		t.Fatal("version 40 takes a key of 10 characters: the old rule is not in the test data")
	}

	if _, err := provider.UpTo(ctx, 41); err != nil {
		t.Fatal(err)
	}
	if n := count(`select count(*) from test_cases`); n != 3 {
		t.Errorf("after the migration, %d cases, want 3: the rebuild deleted the rows of a project", n)
	}
	if n := count(`select count(*) from projects where key = 'CHK' and repo_state = 'missing'`); n != 1 {
		t.Errorf("after the migration, the project CHK with its repo_state: %d rows, want 1", n)
	}
	if n := count(`select count(*) from project_key_aliases where key = 'OLD' and project_id = 1`); n != 1 {
		t.Errorf("after the migration, the old key OLD: %d rows, want 1", n)
	}
	if n := count(`pragma foreign_keys`); n != 1 {
		t.Errorf("after the migration, the foreign keys are off")
	}
	if n := count(`select count(*) from pragma_foreign_key_check`); n != 0 {
		t.Errorf("after the migration, %d rows point to no row", n)
	}
	// The new rule: 16 characters at most.
	exec(`insert into projects (key, name) values ('WCVBOOKINGSYSTEM', 'Bookings')`)
	if n := count(`select id from projects where key = 'WCVBOOKINGSYSTEM'`); n != 4 {
		t.Errorf("the next project got the ID %d, want 4: the ID of a deleted project is used again", n)
	}
	exec(`insert into project_key_aliases (key, project_id) values ('WCVBOOKINGOLDKEY', 4)`)
	for _, q := range []string{
		`insert into projects (key, name) values ('WCVBOOKINGSYSTEMX', 'Seventeen')`,
		`insert into projects (key, name) values ('WCV-BOOKING', 'Dash')`,
		`insert into project_key_aliases (key, project_id) values ('WCVBOOKINGOLDKEYX', 4)`,
	} {
		if _, err := sqlDB.ExecContext(ctx, q); err == nil {
			t.Errorf("%s: the database took it", q)
		}
	}
	// The other tables still point to the new projects table.
	exec(`delete from projects where id = 1`)
	if n := count(`select count(*) from test_cases`); n != 1 {
		t.Errorf("after the delete of project 1, %d cases, want 1: its cases did not go with it", n)
	}
	if n := count(`select count(*) from project_key_aliases`); n != 1 {
		t.Errorf("after the delete of project 1, %d old keys, want 1", n)
	}

	// Down goes back to 6 characters when no key is longer.
	exec(`delete from projects where id = 4`)
	if _, err := provider.DownTo(ctx, 40); err != nil {
		t.Fatal(err)
	}
	if n := count(`select count(*) from test_cases`); n != 1 {
		t.Errorf("after Down, %d cases, want 1", n)
	}
	if _, err := sqlDB.ExecContext(ctx, `insert into projects (key, name) values ('WCVBOOKING', 'Too long again')`); err == nil {
		t.Error("after Down, the database takes a key of 10 characters")
	}
	if n := count(`pragma foreign_keys`); n != 1 {
		t.Errorf("after Down, the foreign keys are off")
	}
}

// A database where each project was deleted keeps its counter too: the next
// project does not get the ID of a deleted one.
func TestLongKeysMigrationSQLiteNoProjectLeft(t *testing.T) {
	ctx := context.Background()
	sqlDB, provider := sqliteAt40(t)
	for _, q := range []string{
		`insert into projects (key, name) values ('CHK', 'Checkout'), ('WEB', 'Web')`,
		`delete from projects`,
	} {
		if _, err := sqlDB.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := provider.UpTo(ctx, 41); err != nil {
		t.Fatal(err)
	}
	var id int
	if err := sqlDB.QueryRowContext(ctx, `insert into projects (key, name) values ('WCVBOOKINGSYSTEM', 'Bookings') returning id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id != 3 {
		t.Errorf("the next project got the ID %d, want 3: the ID of a deleted project is used again", id)
	}
}

// sqliteAt40 gives a new SQLite database at the migration 40, and the
// provider to go on.
func sqliteAt40(t *testing.T) (*sql.DB, *goose.Provider) {
	t.Helper()
	registerFunctions()
	sqlDB, err := sql.Open("sqlite", sqliteDSN(filepath.Join(t.TempDir(), "keys.db"), false))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqlDB.Close() })
	provider, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, Migrations(SQLite))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(context.Background(), 40); err != nil {
		t.Fatal(err)
	}
	return sqlDB, provider
}

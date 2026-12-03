package db

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// pgDB is PostgreSQL: the pool of pgx with the methods of DB.
type pgDB struct {
	*pgxpool.Pool
	vectors bool
}

func openPostgres(ctx context.Context, url string) (DB, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	if err := migratePostgres(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	d := &pgDB{Pool: pool}
	addVectorColumn(ctx, pool)
	// The table of embeddings has a vector column only when the database has
	// the pgvector extension (see the migration 0030).
	err = pool.QueryRow(ctx, `select exists (select 1 from information_schema.columns
		where table_schema = current_schema() and table_name = 'embeddings' and column_name = 'vec' and udt_name = 'vector')`).Scan(&d.vectors)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("read the database: %w", err)
	}
	return d, nil
}

// addVectorColumn gives the table of embeddings its vector column, when the
// database has the pgvector extension or lets testgem add it. Supabase, Neon,
// RDS and the Docker image of `make db` have it. Without it, testgem runs
// with the embeddings off: an error here only goes to the log.
func addVectorColumn(ctx context.Context, pool *pgxpool.Pool) {
	// Each statement runs on its own, outside a transaction, so that a
	// refused "create extension" does not undo the rest.
	if _, err := pool.Exec(ctx, `create extension if not exists vector`); err != nil {
		var has bool
		// Another user may have added it already, in a schema of the search path.
		_ = pool.QueryRow(ctx, `select exists (select 1 from pg_type where typname = 'vector')`).Scan(&has)
		if !has {
			slog.Warn("the database has no pgvector extension: the embeddings are off", "err", err)
			return
		}
	}
	if _, err := pool.Exec(ctx, `alter table embeddings add column if not exists vec vector`); err != nil {
		slog.Warn("cannot add the vector column: the embeddings are off", "err", err)
	}
}

func migratePostgres(ctx context.Context, pool *pgxpool.Pool) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, Migrations(Postgres))
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

func (d *pgDB) Kind() Kind    { return Postgres }
func (d *pgDB) Vectors() bool { return d.vectors }

func (d *pgDB) Lock(ctx context.Context, name string) (func(), error) {
	conn, err := d.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, `select pg_advisory_lock(hashtext($1))`, name); err != nil {
		conn.Release()
		return nil, err
	}
	return func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), `select pg_advisory_unlock(hashtext($1))`, name)
		conn.Release()
	}, nil
}

func (d *pgDB) TxLock(ctx context.Context, tx pgx.Tx, name string) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext($1))`, name)
	return err
}

package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type commandTag = pgconn.CommandTag

// sqlRunner is a *sql.DB, a *sql.Conn or a *sql.Tx.
type sqlRunner interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func execOn(ctx context.Context, on sqlRunner, q string, args []any) (commandTag, error) {
	vals, err := toSQLite(args)
	if err != nil {
		return commandTag{}, err
	}
	res, err := on.ExecContext(ctx, q, vals...)
	if err != nil {
		return commandTag{}, withQuery(err, q)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return commandTag{}, err
	}
	return pgconn.NewCommandTag(fmt.Sprintf("%s %d", verb(q), n)), nil
}

// verb gives the first word of the command, as the command tag of
// PostgreSQL has it ("UPDATE 3"). pgx reads the count from the last word.
func verb(q string) string {
	f := strings.Fields(q)
	if len(f) == 0 {
		return "EXEC"
	}
	return strings.ToUpper(f[0])
}

// queryOn runs the query and reads all of its rows at once. So the
// connection is free again at once, also when the caller does not close the
// rows (QueryRow with no Scan).
func queryOn(ctx context.Context, on sqlRunner, q string, args []any) (pgx.Rows, error) {
	vals, err := toSQLite(args)
	if err != nil {
		return nil, err
	}
	sr, err := on.QueryContext(ctx, q, vals...)
	if err != nil {
		return nil, withQuery(err, q)
	}
	defer sr.Close()
	cols, err := sr.Columns()
	if err != nil {
		return nil, err
	}
	out := &rows{cols: cols, tag: pgconn.NewCommandTag("SELECT 0")}
	for sr.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := sr.Scan(ptrs...); err != nil {
			return nil, err
		}
		out.data = append(out.data, vals)
	}
	if err := sr.Err(); err != nil {
		return nil, withQuery(err, q)
	}
	out.tag = pgconn.NewCommandTag(fmt.Sprintf("%s %d", verb(q), len(out.data)))
	return out, nil
}

// withQuery adds the start of the query to a SQL error of SQLite, for the
// log. errors.As still finds the error of the driver.
func withQuery(err error, q string) error {
	if sqliteCode(err) == 0 || sqliteCode(err)&0xff == 19 { // 19: a constraint, which the code handles
		return err
	}
	q = strings.Join(strings.Fields(q), " ")
	if len(q) > 300 {
		q = q[:300] + "…"
	}
	return fmt.Errorf("%w [sql: %s]", err, q)
}

// rows gives the rows of a SQLite query as pgx.Rows.
type rows struct {
	cols   []string
	data   [][]any
	at     int // 1 + the index of the current row
	err    error
	closed bool
	tag    commandTag
}

func (r *rows) Close()                        { r.closed = true }
func (r *rows) Err() error                    { return r.err }
func (r *rows) CommandTag() pgconn.CommandTag { return r.tag }
func (r *rows) Conn() *pgx.Conn               { return nil }
func (r *rows) TypeMap() *pgtype.Map          { return nil }

func (r *rows) FieldDescriptions() []pgconn.FieldDescription {
	out := make([]pgconn.FieldDescription, len(r.cols))
	for i, c := range r.cols {
		out[i] = pgconn.FieldDescription{Name: c}
	}
	return out
}

func (r *rows) Next() bool {
	if r.closed || r.err != nil || r.at >= len(r.data) {
		r.closed = true
		return false
	}
	r.at++
	return true
}

func (r *rows) Scan(dest ...any) error {
	if r.at == 0 || r.at > len(r.data) {
		return errors.New("scan: no current row")
	}
	if len(dest) == 1 {
		if rs, ok := dest[0].(pgx.RowScanner); ok {
			return rs.ScanRow(r)
		}
	}
	vals := r.data[r.at-1]
	if len(dest) != len(vals) {
		r.err = fmt.Errorf("number of field descriptions must equal number of destinations, got %d and %d", len(vals), len(dest))
		r.closed = true
		return r.err
	}
	for i, d := range dest {
		if err := scanValue(vals[i], d); err != nil {
			r.err = fmt.Errorf("can't scan into dest[%d] (col: %s): %w", i, r.cols[i], err)
			r.closed = true
			return r.err
		}
	}
	return nil
}

func (r *rows) Values() ([]any, error) {
	if r.at == 0 || r.at > len(r.data) {
		return nil, errors.New("values: no current row")
	}
	return r.data[r.at-1], nil
}

// RawValues gives one entry for each column. pgx uses its length only (in
// RowToStructByPos).
func (r *rows) RawValues() [][]byte {
	return make([][]byte, len(r.cols))
}

// row is the result of QueryRow.
type row struct {
	rows pgx.Rows
	err  error
}

func (r *row) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	defer r.rows.Close()
	if !r.rows.Next() {
		if err := r.rows.Err(); err != nil {
			return err
		}
		return pgx.ErrNoRows
	}
	return r.rows.Scan(dest...)
}

// tx is a transaction of SQLite as a pgx.Tx. A nested Begin is a savepoint.
type tx struct {
	conn  *sql.Conn // nil for a savepoint
	tx    *sql.Tx
	sp    string // the name of the savepoint, for a nested transaction
	depth int
	done  bool
}

func (t *tx) Exec(ctx context.Context, query string, args ...any) (commandTag, error) {
	if t.done {
		return commandTag{}, pgx.ErrTxClosed
	}
	q, err := translate(query)
	if err != nil {
		return commandTag{}, err
	}
	return execOn(ctx, t.tx, q, args)
}

func (t *tx) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	if t.done {
		return nil, pgx.ErrTxClosed
	}
	q, err := translate(query)
	if err != nil {
		return nil, err
	}
	return queryOn(ctx, t.tx, q, args)
}

func (t *tx) QueryRow(ctx context.Context, query string, args ...any) pgx.Row {
	rows, err := t.Query(ctx, query, args...)
	return &row{rows: rows, err: err}
}

func (t *tx) Begin(ctx context.Context) (pgx.Tx, error) {
	if t.done {
		return nil, pgx.ErrTxClosed
	}
	sp := fmt.Sprintf("sp%d", t.depth+1)
	if _, err := t.tx.ExecContext(ctx, "savepoint "+sp); err != nil {
		return nil, err
	}
	return &tx{tx: t.tx, sp: sp, depth: t.depth + 1}, nil
}

func (t *tx) Commit(ctx context.Context) error {
	if t.done {
		return pgx.ErrTxClosed
	}
	t.done = true
	if t.sp != "" {
		_, err := t.tx.ExecContext(ctx, "release "+t.sp)
		return err
	}
	defer t.conn.Close()
	return t.tx.Commit()
}

func (t *tx) Rollback(ctx context.Context) error {
	if t.done {
		return pgx.ErrTxClosed
	}
	t.done = true
	if t.sp != "" {
		if _, err := t.tx.ExecContext(ctx, "rollback to "+t.sp); err != nil {
			return err
		}
		_, err := t.tx.ExecContext(ctx, "release "+t.sp)
		return err
	}
	defer t.conn.Close()
	return t.tx.Rollback()
}

// SendBatch runs the queries of the batch one after the other.
func (t *tx) SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults {
	for _, q := range b.QueuedQueries {
		if q.Fn != nil {
			return pgx.FailedBatchResults(b, errors.New("sqlite: a batch with result functions is not supported"))
		}
		if _, err := t.Exec(ctx, q.SQL, q.Arguments...); err != nil {
			return pgx.FailedBatchResults(b, err)
		}
	}
	return batchDone{}
}

type batchDone struct{}

func (batchDone) Exec() (pgconn.CommandTag, error) { return pgconn.CommandTag{}, nil }
func (batchDone) Query() (pgx.Rows, error) {
	return nil, errors.New("sqlite: batch results are not kept")
}
func (batchDone) QueryRow() pgx.Row {
	return &row{err: errors.New("sqlite: batch results are not kept")}
}
func (batchDone) Close() error { return nil }
func (batchDone) Tx() pgx.Tx   { return nil }

func (t *tx) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	return 0, errors.New("sqlite: CopyFrom is not supported")
}
func (t *tx) LargeObjects() pgx.LargeObjects { return pgx.LargeObjects{} }
func (t *tx) Prepare(context.Context, string, string) (*pgconn.StatementDescription, error) {
	return nil, errors.New("sqlite: Prepare is not supported")
}
func (t *tx) Conn() *pgx.Conn { return nil }

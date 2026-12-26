package sqlcx_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"

	"github.com/LiquidCats/libraries/sqlcx"
)

var errBoom = errors.New("boom")

// transactor is what a consumer would declare to mock the manager.
type transactor[Opts any, Q any] interface {
	Transactional(ctx context.Context, fn func(ctx context.Context, q Q) error, opts ...sqlcx.Option[Opts]) error
}

// Both pgx handles must be accepted, and the managers must fit an interface.
var (
	_ transactor[pgx.TxOptions, *pgxQueries] = sqlcx.NewPgxTxManager((*pgxpool.Pool)(nil), &pgxQueries{})
	_ transactor[pgx.TxOptions, *pgxQueries] = sqlcx.NewPgxTxManager((*pgx.Conn)(nil), &pgxQueries{})
	_ transactor[sql.TxOptions, *sqlQueries] = sqlcx.NewSQLTxManager(nil, &sqlQueries{})
)

// sqlQueries and pgxQueries stand in for generated sqlc Queries types.
type sqlQueries struct{ tx *sql.Tx }

func (*sqlQueries) WithTx(tx *sql.Tx) *sqlQueries { return &sqlQueries{tx: tx} }

func (q *sqlQueries) insert(ctx context.Context) error {
	_, err := q.tx.ExecContext(ctx, "INSERT INTO things (name) VALUES ('thing')")

	return err
}

type pgxQueries struct{ tx pgx.Tx }

func (*pgxQueries) WithTx(tx pgx.Tx) *pgxQueries { return &pgxQueries{tx: tx} }

type fakeTx struct {
	pgx.Tx

	commitErr error
	calls     []string
}

func (t *fakeTx) Commit(context.Context) error {
	t.calls = append(t.calls, "commit")

	return t.commitErr
}

func (t *fakeTx) Rollback(context.Context) error {
	t.calls = append(t.calls, "rollback")

	return nil
}

type fakePool struct {
	tx       *fakeTx
	beginErr error
	opts     pgx.TxOptions
}

func (p *fakePool) BeginTx(_ context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	p.opts = opts
	if p.beginErr != nil {
		return nil, p.beginErr
	}

	return p.tx, nil
}

func setupSQL(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	// :memory: is per connection.
	db.SetMaxOpenConns(1)

	if _, err = db.ExecContext(t.Context(), "CREATE TABLE things (name TEXT NOT NULL)"); err != nil {
		t.Fatalf("create table: %v", err)
	}

	return db
}

// assertRows also proves the transaction is finished: a leaked one would still
// hold the only connection.
func assertRows(t *testing.T, db *sql.DB, want int) {
	t.Helper()

	if inUse := db.Stats().InUse; inUse != 0 {
		t.Fatalf("connections in use = %d, want 0", inUse)
	}

	var got int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM things").Scan(&got); err != nil {
		t.Fatalf("count: %v", err)
	}
	if got != want {
		t.Errorf("rows = %d, want %d", got, want)
	}
}

func TestSQLTransactional(t *testing.T) {
	tests := []struct {
		name     string
		fnErr    error
		wantRows int
	}{
		{name: "commit persists the row", fnErr: nil, wantRows: 1},
		{name: "callback error rolls back", fnErr: errBoom, wantRows: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := setupSQL(t)
			mgr := sqlcx.NewSQLTxManager(db, &sqlQueries{})

			err := mgr.Transactional(t.Context(), func(ctx context.Context, q *sqlQueries) error {
				if err := q.insert(ctx); err != nil {
					return err
				}

				return tt.fnErr
			})
			if !errors.Is(err, tt.fnErr) {
				t.Fatalf("err = %v, want %v", err, tt.fnErr)
			}

			assertRows(t, db, tt.wantRows)
		})
	}
}

func TestSQLTransactionalPanicRollsBack(t *testing.T) {
	db := setupSQL(t)
	mgr := sqlcx.NewSQLTxManager(db, &sqlQueries{})

	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed")
			}
		}()

		_ = mgr.Transactional(t.Context(), func(ctx context.Context, q *sqlQueries) error {
			if err := q.insert(ctx); err != nil {
				t.Errorf("insert: %v", err)
			}
			panic("boom")
		})
	}()

	assertRows(t, db, 0)
}

func TestPgxTransactional(t *testing.T) {
	tests := []struct {
		name      string
		fnErr     error
		commitErr error
		wantErr   error
		wantFirst string
	}{
		{name: "commit", wantFirst: "commit"},
		{name: "callback error rolls back", fnErr: errBoom, wantErr: errBoom, wantFirst: "rollback"},
		{name: "commit error is returned", commitErr: errBoom, wantErr: errBoom, wantFirst: "commit"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := &fakeTx{commitErr: tt.commitErr}
			mgr := sqlcx.NewPgxTxManager(&fakePool{tx: tx}, &pgxQueries{})

			err := mgr.Transactional(t.Context(), func(_ context.Context, q *pgxQueries) error {
				if q.tx != pgx.Tx(tx) {
					t.Error("queries are not bound to the transaction")
				}

				return tt.fnErr
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(tx.calls) == 0 || tx.calls[0] != tt.wantFirst {
				t.Errorf("calls = %v, want %q first", tx.calls, tt.wantFirst)
			}
		})
	}
}

func TestPgxBeginError(t *testing.T) {
	mgr := sqlcx.NewPgxTxManager(&fakePool{beginErr: errBoom}, &pgxQueries{})

	err := mgr.Transactional(t.Context(), func(context.Context, *pgxQueries) error {
		t.Error("callback ran without a transaction")

		return nil
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want %v", err, errBoom)
	}
}

func TestPgxIsoLevel(t *testing.T) {
	pool := &fakePool{tx: &fakeTx{}}
	mgr := sqlcx.NewPgxTxManager(pool, &pgxQueries{})

	// All steps share one manager, so an override must not stick.
	steps := []struct {
		name string
		opts []sqlcx.Option[pgx.TxOptions]
		want pgx.TxIsoLevel
	}{
		{name: "default", want: pgx.Serializable},
		{
			name: "override",
			opts: []sqlcx.Option[pgx.TxOptions]{sqlcx.WithPgxIsoLevel(pgx.RepeatableRead)},
			want: pgx.RepeatableRead,
		},
		{name: "default after override", want: pgx.Serializable},
	}

	for _, step := range steps {
		err := mgr.Transactional(t.Context(), func(context.Context, *pgxQueries) error {
			return nil
		}, step.opts...)
		if err != nil {
			t.Fatalf("%s: Transactional: %v", step.name, err)
		}
		if pool.opts.IsoLevel != step.want {
			t.Errorf("%s: iso level = %q, want %q", step.name, pool.opts.IsoLevel, step.want)
		}
	}
}

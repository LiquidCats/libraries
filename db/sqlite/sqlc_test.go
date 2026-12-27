package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/LiquidCats/libraries/db/v3/sqlite"
)

var errCallback = errors.New("callback failed")

// transactor is what a consumer would declare to mock the manager.
type transactor interface {
	Transactional(ctx context.Context, fn func(ctx context.Context, q *queries) error, opts ...sqlite.TxOption) error
}

var _ transactor = (*sqlite.SqlcTxManager[*queries])(nil)

// queries stands in for a generated sqlc Queries type.
type queries struct{ tx *sql.Tx }

func (*queries) WithTx(tx *sql.Tx) *queries { return &queries{tx: tx} }

func (q *queries) insert(ctx context.Context) error {
	_, err := q.tx.ExecContext(ctx, "INSERT INTO things (id, name) VALUES (1, 'a')")

	return err
}

func setupSqlc(t *testing.T) (*sql.DB, *sqlite.SqlcTxManager[*queries]) {
	t.Helper()

	conn := connect(t)
	if err := sqlite.MigrateUp(t.Context(), conn, migrationsFS(t)); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	return conn, sqlite.NewSqlcTxManager(conn, (&queries{}).WithTx)
}

func assertThings(t *testing.T, conn *sql.DB, want int) {
	t.Helper()

	// A leaked transaction holds the only connection, and the query below would hang.
	if inUse := conn.Stats().InUse; inUse != 0 {
		t.Fatalf("connections in use = %d, want 0", inUse)
	}

	var got int
	if err := conn.QueryRowContext(t.Context(), "SELECT count(*) FROM things").Scan(&got); err != nil {
		t.Fatalf("count things: %v", err)
	}
	if got != want {
		t.Errorf("rows = %d, want %d", got, want)
	}
}

func TestSqlcTransactional(t *testing.T) {
	tests := []struct {
		name     string
		fnErr    error
		opts     []sqlite.TxOption
		wantRows int
	}{
		{name: "commit", wantRows: 1},
		{name: "callback error rolls back", fnErr: errCallback, wantRows: 0},
		// The driver accepts the option but does not reject writes.
		{name: "read only", opts: []sqlite.TxOption{sqlite.WithReadOnly()}, wantRows: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn, mgr := setupSqlc(t)

			err := mgr.Transactional(t.Context(), func(ctx context.Context, q *queries) error {
				if insertErr := q.insert(ctx); insertErr != nil {
					return insertErr
				}

				return tt.fnErr
			}, tt.opts...)
			if !errors.Is(err, tt.fnErr) {
				t.Errorf("err = %v, want %v", err, tt.fnErr)
			}

			assertThings(t, conn, tt.wantRows)
		})
	}
}

func TestSqlcTransactionalPanicRollsBack(t *testing.T) {
	conn, mgr := setupSqlc(t)

	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed")
			}
		}()

		_ = mgr.Transactional(t.Context(), func(ctx context.Context, q *queries) error {
			if err := q.insert(ctx); err != nil {
				t.Errorf("insert: %v", err)
			}
			panic("boom")
		})
	}()

	assertThings(t, conn, 0)
}

func TestSqlcTransactionalRollbackErrorKeepsCallbackError(t *testing.T) {
	_, mgr := setupSqlc(t)

	err := mgr.Transactional(t.Context(), func(_ context.Context, q *queries) error {
		// Finish the transaction early, so that the manager's rollback fails.
		if rbErr := q.tx.Rollback(); rbErr != nil {
			t.Errorf("rollback: %v", rbErr)
		}

		return errCallback
	})
	if !errors.Is(err, errCallback) || !errors.Is(err, sql.ErrTxDone) {
		t.Errorf("err = %v, want both %v and %v", err, errCallback, sql.ErrTxDone)
	}
}

func TestSqlcTransactionalBeginError(t *testing.T) {
	_, mgr := setupSqlc(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := mgr.Transactional(ctx, func(context.Context, *queries) error {
		t.Error("callback ran without a transaction")

		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want %v", err, context.Canceled)
	}
}

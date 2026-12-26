package sqlite_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LiquidCats/libraries/db/v2/sqlite"
)

func TestNoTransactionInContext(t *testing.T) {
	mgr := sqlite.NewTxManager(connect(t))

	tests := []struct {
		name string
		op   func(context.Context) error
	}{
		{name: "commit", op: mgr.Commit},
		{name: "rollback", op: mgr.Rollback},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.op(t.Context()); !errors.Is(err, sqlite.ErrNoTransaction) {
				t.Errorf("err = %v, want ErrNoTransaction", err)
			}
		})
	}
}

func TestBeginThenFinish(t *testing.T) {
	conn := connect(t)
	mgr := sqlite.NewTxManager(conn)

	tests := []struct {
		name string
		op   func(context.Context) error
		opts []sqlite.TxOption
	}{
		{name: "commit", op: mgr.Commit},
		{name: "rollback", op: mgr.Rollback},
		{name: "read only", op: mgr.Commit, opts: []sqlite.TxOption{sqlite.WithReadOnly()}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			txCtx, err := mgr.Begin(t.Context(), tt.opts...)
			if err != nil {
				t.Fatalf("Begin: %v", err)
			}
			if err = tt.op(txCtx); err != nil {
				t.Fatalf("finish: %v", err)
			}
			if inUse := conn.Stats().InUse; inUse != 0 {
				t.Errorf("connections in use = %d, want 0", inUse)
			}
		})
	}
}

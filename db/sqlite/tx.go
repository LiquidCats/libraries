package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type managerCtxKey string

const txCtxValue managerCtxKey = "tx-manager:transaction"

// ErrNoTransaction is returned when a context did not come from Begin.
var ErrNoTransaction = errors.New("no transaction in context")

type TxOption func(*sql.TxOptions)

// WithReadOnly begins the transaction in read-only mode. There is no isolation
// level option: the modernc driver ignores sql.TxOptions.Isolation entirely.
func WithReadOnly() TxOption {
	return func(txOpts *sql.TxOptions) {
		txOpts.ReadOnly = true
	}
}

type TxManager struct {
	conn *sql.DB
}

func NewTxManager(conn *sql.DB) *TxManager {
	return &TxManager{
		conn: conn,
	}
}

func (m *TxManager) Begin(ctx context.Context, opts ...TxOption) (context.Context, error) {
	// Isolation is left unset: the modernc driver reads only ReadOnly.
	cfg := sql.TxOptions{
		ReadOnly: false,
	}

	for _, opt := range opts {
		opt(&cfg)
	}

	tx, err := m.conn.BeginTx(ctx, &cfg)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}

	txCtx := context.WithValue(ctx, txCtxValue, tx)

	return txCtx, nil
}

func (m *TxManager) Commit(ctx context.Context) error {
	tx, ok := ctx.Value(txCtxValue).(*sql.Tx)
	if !ok {
		return ErrNoTransaction
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}

	return nil
}

func (m *TxManager) Rollback(ctx context.Context) error {
	tx, ok := ctx.Value(txCtxValue).(*sql.Tx)
	if !ok {
		return ErrNoTransaction
	}

	if err := tx.Rollback(); err != nil {
		return fmt.Errorf("rollback tx: %w", err)
	}

	return nil
}

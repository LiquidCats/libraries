package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type managerCtxKey string

const txCtxValue managerCtxKey = "tx-manager:transaction"

// ErrNoTransaction is returned when a context did not come from Begin.
var ErrNoTransaction = errors.New("no transaction in context")

type TxOption func(*pgx.TxOptions)

func WithIsoLevel(lvl pgx.TxIsoLevel) TxOption {
	return func(txOpts *pgx.TxOptions) {
		txOpts.IsoLevel = lvl
	}
}

type TxManager struct {
	conn *pgxpool.Pool
}

func NewTxManager(conn *pgxpool.Pool) *TxManager {
	return &TxManager{
		conn: conn,
	}
}

func (m *TxManager) Begin(ctx context.Context, opts ...TxOption) (context.Context, error) {
	cfg := pgx.TxOptions{
		IsoLevel:   pgx.Serializable,
		AccessMode: pgx.ReadWrite,
	}

	for _, opt := range opts {
		opt(&cfg)
	}

	tx, err := m.conn.BeginTx(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}

	txCtx := context.WithValue(ctx, txCtxValue, tx)

	return txCtx, nil
}

func (m *TxManager) Commit(ctx context.Context) error {
	tx, ok := ctx.Value(txCtxValue).(pgx.Tx)
	if !ok {
		return ErrNoTransaction
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}

	return nil
}

func (m *TxManager) Rollback(ctx context.Context) error {
	tx, ok := ctx.Value(txCtxValue).(pgx.Tx)
	if !ok {
		return ErrNoTransaction
	}

	if err := tx.Rollback(ctx); err != nil {
		return fmt.Errorf("rollback tx: %w", err)
	}

	return nil
}

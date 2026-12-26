package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rotisserie/eris"
)

type SqlcTxManager[Q any] struct {
	db     *pgxpool.Pool
	withTx func(pgx.Tx) Q
}

func NewSqlcTxManager[Q any](db *pgxpool.Pool, withTx func(pgx.Tx) Q) *SqlcTxManager[Q] {
	return &SqlcTxManager[Q]{db: db, withTx: withTx}
}

type txCallback[Q any] func(ctx context.Context, q Q) error

func (m *SqlcTxManager[Q]) Transactional(ctx context.Context, fn txCallback[Q], opts ...TxOption) error {
	cfg := pgx.TxOptions{}
	for _, opt := range opts {
		opt(&cfg)
	}

	tx, err := m.db.BeginTx(ctx, cfg)
	if err != nil {
		return eris.Wrap(err, "transaction begin")
	}

	// No-op once finished; without it a panic in fn leaks the connection.
	defer func() { _ = tx.Rollback(ctx) }()

	err = fn(ctx, m.withTx(tx))
	if err != nil {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return eris.Wrap(errors.Join(err, rbErr), "transaction rollback")
		}

		return eris.Wrap(err, "transaction execution")
	}

	return eris.Wrap(tx.Commit(ctx), "transaction commit")
}

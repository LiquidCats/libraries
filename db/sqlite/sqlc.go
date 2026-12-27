package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rotisserie/eris"
)

type withTxFn[Q any] func(*sql.Tx) Q

type SqlcTxManager[Q any] struct {
	db     *sql.DB
	withTx withTxFn[Q]
}

func NewSqlcTxManager[Q any](db *sql.DB, withTx withTxFn[Q]) *SqlcTxManager[Q] {
	return &SqlcTxManager[Q]{db: db, withTx: withTx}
}

func (m *SqlcTxManager[Q]) Transactional(
	ctx context.Context,
	fn func(ctx context.Context, q Q) error,
	opts ...TxOption,
) error {
	cfg := sql.TxOptions{
		Isolation: sql.LevelSerializable,
	}
	for _, opt := range opts {
		opt(&cfg)
	}

	tx, err := m.db.BeginTx(ctx, &cfg)
	if err != nil {
		return eris.Wrap(err, "transaction begin")
	}

	// No-op once finished; without it a panic in fn leaks the connection.
	defer func() { _ = tx.Rollback() }()

	err = fn(ctx, m.withTx(tx))
	if err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return eris.Wrap(errors.Join(err, rbErr), "transaction rollback")
		}

		return eris.Wrap(err, "transaction execution")
	}

	return eris.Wrap(tx.Commit(), "transaction commit")
}

// Package sqlcx runs sqlc-generated queries inside a transaction, with one
// TxManager for both pgx and database/sql.
package sqlcx

import (
	"context"
	"database/sql"

	"github.com/jackc/pgx/v5"
	"github.com/rotisserie/eris"
)

// withTx is the method sqlc generates on its Queries type.
type withTx[Tx any, Q any] interface {
	WithTx(tx Tx) Q
}

type driver[Tx any, Opts any] interface {
	begin(ctx context.Context, opts Opts) (Tx, error)
	commit(ctx context.Context, tx Tx) error
	rollback(ctx context.Context, tx Tx) error
}

// Option changes the driver's transaction options for one Transactional call.
type Option[Opts any] func(*Opts)

// TxManager runs callbacks in a transaction. Create it with NewPgxTxManager or
// NewSQLTxManager.
type TxManager[Tx any, Opts any, Q any] struct {
	driver   driver[Tx, Opts]
	q        withTx[Tx, Q]
	defaults Opts
}

type (
	PgxTxManager[Q any] = TxManager[pgx.Tx, pgx.TxOptions, Q]
	SQLTxManager[Q any] = TxManager[*sql.Tx, sql.TxOptions, Q]
)

func NewSQLTxManager[Q any](db *sql.DB, q withTx[*sql.Tx, Q]) *SQLTxManager[Q] {
	return &SQLTxManager[Q]{
		driver:   &sqlDriver{db: db},
		q:        q,
		defaults: sql.TxOptions{Isolation: sql.LevelSerializable},
	}
}

func NewPgxTxManager[Q any](db pgxBeginner, q withTx[pgx.Tx, Q]) *PgxTxManager[Q] {
	return &PgxTxManager[Q]{
		driver:   &pgxDriver{db: db},
		q:        q,
		defaults: pgx.TxOptions{IsoLevel: pgx.Serializable},
	}
}

// Transactional calls fn with queries bound to a new transaction. It commits
// when fn returns nil, and rolls back when fn returns an error or panics. The
// isolation level is serializable unless opts change it.
func (m *TxManager[Tx, Opts, Q]) Transactional(
	ctx context.Context,
	fn func(ctx context.Context, q Q) error,
	opts ...Option[Opts],
) error {
	cfg := m.defaults

	for _, opt := range opts {
		opt(&cfg)
	}

	tx, err := m.driver.begin(ctx, cfg)
	if err != nil {
		return eris.Wrap(err, "begin transaction")
	}
	// No-op after commit; deferred so that a panic in fn does not leak the connection.
	defer func() { _ = m.driver.rollback(ctx, tx) }()

	if err = fn(ctx, m.q.WithTx(tx)); err != nil {
		return eris.Wrap(err, "execute within transaction")
	}

	return eris.Wrap(m.driver.commit(ctx, tx), "commit transaction")
}

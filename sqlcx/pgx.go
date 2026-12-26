package sqlcx

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// pgxBeginner is satisfied by *pgxpool.Pool and *pgx.Conn.
type pgxBeginner interface {
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
}

// WithPgxIsoLevel overrides the default isolation level, serializable.
func WithPgxIsoLevel(lvl pgx.TxIsoLevel) Option[pgx.TxOptions] {
	return func(txOpts *pgx.TxOptions) {
		txOpts.IsoLevel = lvl
	}
}

type pgxDriver struct {
	db pgxBeginner
}

func (d *pgxDriver) begin(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	return d.db.BeginTx(ctx, opts)
}

func (d *pgxDriver) commit(ctx context.Context, tx pgx.Tx) error {
	return tx.Commit(ctx)
}

func (d *pgxDriver) rollback(ctx context.Context, tx pgx.Tx) error {
	return tx.Rollback(ctx)
}

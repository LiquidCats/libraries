package sqlcx

import (
	"context"
	"database/sql"
)

// WithSQLIsoLevel overrides the default isolation level, serializable. Which
// levels are accepted depends on the driver.
func WithSQLIsoLevel(lvl sql.IsolationLevel) Option[sql.TxOptions] {
	return func(txOpts *sql.TxOptions) {
		txOpts.Isolation = lvl
	}
}

type sqlDriver struct {
	db *sql.DB
}

func (d *sqlDriver) begin(ctx context.Context, opts sql.TxOptions) (*sql.Tx, error) {
	return d.db.BeginTx(ctx, &opts)
}

func (d *sqlDriver) commit(_ context.Context, tx *sql.Tx) error {
	return tx.Commit()
}

func (d *sqlDriver) rollback(_ context.Context, tx *sql.Tx) error {
	return tx.Rollback()
}

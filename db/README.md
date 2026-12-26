# db

Postgres and SQLite transaction managers plus `io/fs` migration runners.

```sh
go get github.com/LiquidCats/libraries/db/v2
```

Two independent driver packages, `postgres` (on `pgx`) and `sqlite` (on
`database/sql` + `modernc.org/sqlite`, pure Go, no cgo), each shipping a
`TxManager` and a `MigrateUp`. They don't share code: `pgx.Tx.Commit(ctx)` and
`sql.Tx.Commit()` have different signatures.

## Connecting

`Connect` builds the pool/handle from functional options and validates them.

- postgres: `WithHost`, `WithPort`, `WithUser`, `WithPassword`, `WithDatabase`,
  `WithDisableSSL`. Missing values return `ErrHostRequired`, `ErrPortRequired`,
  `ErrUserRequired`, `ErrPasswordRequired` or `ErrDatabaseRequired`.
- sqlite: `WithDatabase`, `WithMaxOpenConns`, `WithMaxIdleConns`,
  `WithConnMaxIdleTime`, `WithConnMaxLifetime`.

## Transactions

`TxManager` keeps a transaction in the context. `Begin` returns that context, and
you give it to `Commit` or `Rollback`. `TxManager` has no method to get the
transaction, so you cannot run queries in it. To run sqlc queries in a
transaction, use [`sqlcx`](../sqlcx/README.md) with the connection from `Connect`.

```go
pool, err := postgres.Connect(ctx,
	postgres.WithHost("localhost"),
	postgres.WithPort("5432"),
	postgres.WithDatabase("app"),
	postgres.WithUser("app"),
	postgres.WithPassword("secret"),
)

mgr := postgres.NewTxManager(pool)

txCtx, err := mgr.Begin(ctx, postgres.WithIsoLevel(pgx.Serializable))
if err != nil {
	return err
}

err = mgr.Commit(txCtx) // or mgr.Rollback(txCtx)
```

`Commit` and `Rollback` return `ErrNoTransaction` if the context did not come
from `Begin`.

## Migrations

`MigrateUp` runs from an `fs.FS` rooted at the migration files themselves —
`fs.Sub` a `migrations/` directory first, `MigrateUp` does not do that for you:

```go
//go:embed migrations/*.sql
var raw embed.FS

migrations, err := fs.Sub(raw, "migrations")
if err != nil {
	// ...
}

err = postgres.MigrateUp(ctx, pool, migrations)
```

## sqlite notes

Same shape as postgres. There is no `WithIsoLevel`: the driver ignores
`sql.TxOptions.Isolation`, so the option would silently do nothing.
`WithReadOnly` is honored — it picks a non-locking `BEGIN`, though SQLite still
won't reject a write inside it.

Pragmas and other DSN knobs ride through `WithDatabase`:

```go
conn, err := sqlite.Connect(ctx, sqlite.WithDatabase(
	"file:app.db?_txlock=immediate&_busy_timeout=5000&_pragma=journal_mode(WAL)&_fk=1",
))
```

`:memory:` databases are per connection, so concurrent access needs
`WithMaxOpenConns(1)` (the default) or one connection's changes won't be visible
to the others.

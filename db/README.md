# db

Postgres and SQLite transaction managers plus `io/fs` migration runners.

```sh
go get github.com/LiquidCats/libraries/db/v3
```

Two independent driver packages, `postgres` (on `pgx`) and `sqlite` (on
`database/sql` + `modernc.org/sqlite`, pure Go, no cgo), each shipping a
`TxManager`, a `SqlcTxManager` and a `MigrateUp`. They don't share code: `pgx.Tx.Commit(ctx)` and
`sql.Tx.Commit()` have different signatures.

## Connecting

`Connect` builds the pool/handle from functional options and validates them.

- postgres: `WithHost`, `WithPort`, `WithUser`, `WithPassword`, `WithDatabase`,
  `WithDisableSSL`. Missing values return `ErrHostRequired`, `ErrPortRequired`,
  `ErrUserRequired`, `ErrPasswordRequired` or `ErrDatabaseRequired`.
- sqlite: `WithDatabase`, `WithMaxOpenConns`, `WithMaxIdleConns`,
  `WithConnMaxIdleTime`, `WithConnMaxLifetime`.

```go
pool, err := postgres.Connect(ctx,
	postgres.WithHost("localhost"),
	postgres.WithPort("5432"),
	postgres.WithDatabase("app"),
	postgres.WithUser("app"),
	postgres.WithPassword("secret"),
)
```

## sqlc queries in a transaction

`SqlcTxManager` runs sqlc queries in a transaction. The `postgres` and `sqlite` packages each have
one, and the two have the same methods. In this procedure, `orders` is a package that sqlc
generated, and `pool` is the result of `postgres.Connect`.

1. Create a manager. Give it the connection pool and the `WithTx` method of the queries.

   ```go
   mgr := postgres.NewSqlcTxManager(pool, orders.New(pool).WithTx)
   ```

2. Call `Transactional` with a callback. In the callback, use only the `q` argument to run queries.

   ```go
   err := mgr.Transactional(ctx, func(ctx context.Context, q *orders.Queries) error {
   	return q.InsertOrder(ctx, order)
   })
   ```

The result of the callback controls the transaction:

| Callback | Transaction | `Transactional` |
|---|---|---|
| Returns `nil` | Commit | Returns `nil`, or the error from the commit |
| Returns an error | Rollback | Returns the error from the callback |
| Panics | Rollback | The panic continues to the caller |

If the rollback also fails, `Transactional` returns the two errors together. You can use `errors.Is`
and `errors.As` to find each error.

For `postgres`, sqlc must generate code for `pgx`. Set `sql_package` to `pgx/v5` in the sqlc
configuration.

### Transaction options

Add options after the callback. An option has an effect on one call only.

- `postgres.WithIsoLevel` sets the isolation level. The default level is serializable.
- `sqlite.WithReadOnly` starts a read-only transaction. See [sqlite notes](#sqlite-notes) for its
  limits.

### Serialization errors

In Postgres, a serializable or repeatable read transaction can fail because of a different
transaction that runs at the same time. This error has the SQLSTATE code `40001`. The manager does
not try the transaction again. If this error occurs, call `Transactional` again.

The callback then runs again from the start. Do not put work in the callback that must occur only
one time, for example a call to a payment service.

### Nested calls

> **CAUTION:** Do not call `Transactional` in the callback of a different `Transactional` call. The
> inner call does not become part of the outer transaction, and you can get incorrect data.

The inner call starts an independent transaction on a different connection. If the pool has no free
connection, the inner call waits, and a deadlock can occur. In `sqlite`, the default pool has only
one connection, so a nested call always waits.

### Two sqlc packages in one transaction

A manager accepts all functions that make queries from a transaction. To use two sqlc packages in
one transaction, write a struct that contains the two types:

```go
type Queries struct {
	Users  *users.Queries
	Orders *orders.Queries
}

mgr := postgres.NewSqlcTxManager(pool, func(tx pgx.Tx) *Queries {
	return &Queries{Users: users.New(tx), Orders: orders.New(tx)}
})
```

### Mocks

To replace the manager in the tests of your service, write an interface with the `Transactional`
method:

```go
type OrderTransactor interface {
	Transactional(
		ctx context.Context,
		fn func(ctx context.Context, q *orders.Queries) error,
		opts ...postgres.TxOption,
	) error
}
```

## Transactions in the context

`TxManager` keeps a transaction in the context. `Begin` returns that context, and
you give it to `Commit` or `Rollback`. `TxManager` has no method to get the
transaction, so you cannot run queries in it.

```go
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

# sqlcx

`sqlcx` runs sqlc queries in a database transaction. It has one transaction manager for `pgx` and
`database/sql`.

```sh
go get github.com/LiquidCats/libraries/sqlcx
```

## Run queries in a transaction

In this procedure, `orders` is a package that sqlc generated, and `pool` is a `*pgxpool.Pool`.

1. Create a manager. Give it the database connection and the queries.

   ```go
   mgr := sqlcx.NewPgxTxManager(pool, orders.New(pool))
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

`Transactional` wraps each error with `eris`. You can use `errors.Is` and `errors.As` to find the
initial error. If the rollback fails, `Transactional` does not report that error.

## Constructors

| Constructor | Database connection | Queries |
|---|---|---|
| `NewPgxTxManager` | `*pgxpool.Pool` or `*pgx.Conn` | `WithTx` accepts a `pgx.Tx` |
| `NewSQLTxManager` | `*sql.DB` | `WithTx` accepts a `*sql.Tx` |

sqlc generates the `WithTx` method. For `pgx`, set `sql_package` to `pgx/v5` in the sqlc
configuration.

To keep a manager in a struct, use one of these types:

- `*sqlcx.PgxTxManager[*orders.Queries]`
- `*sqlcx.SQLTxManager[*orders.Queries]`

## Isolation level

The default isolation level is serializable. To change the level for one call, add an option after
the callback:

```go
err := mgr.Transactional(ctx, insertOrder, sqlcx.WithPgxIsoLevel(pgx.RepeatableRead))
```

- For `pgx`, use `WithPgxIsoLevel`.
- For `database/sql`, use `WithSQLIsoLevel`.

The option has no effect on subsequent calls. It is not possible to change the default level of a
manager.

Each `database/sql` driver has its own set of isolation levels. A driver can return an error for an
unknown level, or ignore the level. For example, `modernc.org/sqlite` ignores the isolation level.

## Serialization errors

A serializable transaction can fail because of a different transaction that runs at the same time.
In Postgres, this error has the SQLSTATE code `40001`. `sqlcx` does not try the transaction again.
If this error occurs, call `Transactional` again.

The callback then runs again from the start. Do not put work in the callback that must occur only
one time, for example a call to a payment service.

## Nested calls

> **CAUTION:** Do not call `Transactional` in the callback of a different `Transactional` call. The
> inner call does not become part of the outer transaction, and you can get incorrect data.

The effect of a nested call is different for each type of connection:

- **Connection pool:** The inner call starts an independent transaction on a different connection.
  If the pool has no free connection, the inner call waits, and a deadlock can occur.
- **One `*pgx.Conn`:** The two calls use the same connection. The commit of the inner call also
  completes the outer transaction.

## Two sqlc packages in one transaction

A manager has one queries type. To use two sqlc packages in one transaction, write a struct that
contains the two types. Then give the struct a `WithTx` method:

```go
type Queries struct {
    Users  *users.Queries
    Orders *orders.Queries
}

func (q *Queries) WithTx(tx pgx.Tx) *Queries {
    return &Queries{Users: q.Users.WithTx(tx), Orders: q.Orders.WithTx(tx)}
}

mgr := sqlcx.NewPgxTxManager(pool, &Queries{Users: users.New(pool), Orders: orders.New(pool)})
```

## Mocks

To replace the manager in the tests of your service, write an interface with the `Transactional`
method:

```go
type OrderTransactor interface {
    Transactional(
        ctx context.Context,
        fn func(ctx context.Context, q *orders.Queries) error,
        opts ...sqlcx.Option[pgx.TxOptions],
    ) error
}
```

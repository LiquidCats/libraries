# libraries

Shared Go libraries used across LiquidCats services. Each directory is an
independent Go module with its own `go.mod` — import them individually, there is
no umbrella module.

| Module | Import path | What it does |
|---|---|---|
| [`graceful`](graceful) | `github.com/LiquidCats/libraries/graceful` | Run HTTP/gRPC servers, cron, tickers and channel workers under one context, shut them all down on signal. |
| [`workers`](workers) | `github.com/LiquidCats/libraries/workers` | Generic autoscaling worker pool. |
| [`observer`](observer) | `github.com/LiquidCats/libraries/observer/v2` | Event subject/observer fan-out with a fixed worker count. |
| [`jsonrpc`](jsonrpc) | `github.com/LiquidCats/libraries/jsonrpc/v2` | Generic JSON-RPC 2.0 client over a tuned `http.Client`. |
| [`db`](db) | `github.com/LiquidCats/libraries/db/v3` | Postgres and sqlite transaction managers and `io/fs` migration runners. |
| [`cfg`](cfg) | `github.com/LiquidCats/libraries/cfg` | Load a config struct from env vars (`envconfig`) and an optional YAML file. |
| [`clock`](clock) | `github.com/LiquidCats/libraries/clock` | Current time, elapsed time and rounding to the closest multiple of a duration. |
| [`logger`](logger) | `github.com/LiquidCats/libraries/logger` | One `Logger` interface with typed fields, backed by zerolog or `log/slog`. |
| [`evm-lib`](evm-lib) | `github.com/LiquidCats/libraries/evm-lib` | Decode EVM transaction calldata into value transfers, no ABI or node required. |
| [`utxo-lib`](utxo-lib) | `github.com/LiquidCats/libraries/utxo-lib` | Bitcoin network parameters (magic bytes, address prefixes). |

```sh
go get github.com/LiquidCats/libraries/graceful
```

## graceful

`WaitContext` runs every `Runner` in an errgroup and returns once one fails or a
signal arrives. `Signals` is itself a Runner, so shutdown is just another
participant.

```go
err := graceful.WaitContext(ctx,
    graceful.Signals,
    graceful.Server(router, graceful.WithPort("8080")),
    graceful.GRPCRunner(attacher, graceful.WithGRPCPort("9090")),
    graceful.ScheduleRunner(tasks...),
    graceful.Ticker(time.Minute, refresh),
    graceful.Worker(eventsCh, handleEvent),
)
if err != nil && !eris.Is(err, graceful.ErrShutdownBySignal) {
    log.Fatal().Err(err).Msg("shutdown")
}
```

Runners:

- `Server(http.Handler, ...ServerOpt)` — `WithPort`, `WithReadTimeout`, `WithWriteTimeout`.
- `GRPCRunner(GRPCAttacher, ...GRPCOpt)` — `WithGRPCPort`, `WithConnectionTimeout`, `WithUnaryInterceptor`, `WithRequestLogger`, `WithPanicReocvery`. The attacher registers your services on the `*grpc.Server`.
- `ScheduleRunner(...Task)` — cron entries, backed by `robfig/cron/v3`.
- `Ticker(interval, Runner, ...TickerOpt)` — `WithTickerLogger`.
- `Worker[T](<-chan T, WorkerHandler[T], ...WorkerOpt)` — `WithWorkerLogger`.

gRPC unary interceptors run in the order the options are passed, first option
outermost. `WithRequestLogger` and `WithPanicReocvery` take any logger with
`Info(msg string, args ...F)` / `Error(msg string, args ...F)` — `*slog.Logger`
fits with `F = any`:

```go
graceful.GRPCRunner(attacher,
    graceful.WithRequestLogger[any](logger),  // logs "incoming request: <method>, duration: ..."
    graceful.WithPanicReocvery[any](logger),  // logs the panic, client gets codes.Internal
)
```

A ticker or worker whose handler returns an error wraps it in `ErrTickerFailure`
/ `ErrWorkerFailure`, which fails the group and unwinds everything else.

## workers

Generic pool that grows and shrinks between `min` and `max` workers based on
queue load, with a cooldown between scaling decisions.

```go
pool, err := workers.New(handle,
    workers.WithMinWorkerCount[Job](4),
    workers.WithMaxWorkerCount[Job](32),
    workers.WithMaxLoad[Job](0.8),
)
if err != nil {
    return err
}
defer pool.Close()

go pool.Start(ctx)          // blocks until ctx is done
pool.Submit(ctx, job)       // ErrPoolClosed after Close
```

Defaults: min 3, max 5, polling 300ms, scale up above 0.7 load, down below 0.3,
5s cooldown. `New` validates the options and returns `ErrInvalidMinWorkerCount`
and friends rather than panicking. `ActiveWorkers`, `BusyWorkers` and
`QueueSize` expose the current state for metrics.

## observer

`go get github.com/LiquidCats/libraries/observer/v2`

```go
subject, err := observer.NewSubject[Block](4)
subject.Register("block.new", indexer) // indexer implements observer.Observer[Block]
go subject.Run(ctx)

err = subject.Notify(ctx, "block.new", block)
```

`Register` is safe to call while running. `Notify` blocks until a worker picks
the event up — the channel is unbuffered, so a slow observer applies
backpressure to the producer. Once `Run` has returned, `Notify` fails with
`ErrSubjectClosed`.

## jsonrpc

`go get github.com/LiquidCats/libraries/jsonrpc/v2`

```go
req := jsonrpc.NewRequest[string]("exampleMethod", []any{123})
result, err := req.Execute(ctx, "https://your.rpc",
    jsonrpc.WithHeader[string]("Authorization", "Bearer token"),
)
```

A JSON-RPC error comes back as `*jsonrpc.RPCError` (use `errors.As`). Options
for `Execute`: `WithHeader`, `WithClient`, `WithMaxResponseBytes`. See
[`jsonrpc/README.md`](jsonrpc/README.md) for timeouts, size limits and
connection-reuse details.

## cfg

Loads a config struct from env vars, then overlays an optional YAML file.

```go
conf, err := cfg.Load[Config](
    cfg.WithPrefix("APP"),
    cfg.WithFilePath("config.yaml"),
)
```

`envconfig` runs first (env vars, then `default:"..."` tags), then the YAML file
is decoded on top — keys present in the file override env values, everything
else keeps its env/default value. `required:"true"` is enforced against the
environment only; a YAML value does not satisfy it. See
[`cfg/README.md`](cfg/README.md).

## evm-lib

Decodes raw calldata into `[]Transfer` without touching a node or loading ABIs.
Each codec claims a set of 4-byte selectors; the parser walks them in order and
uses the first that matches.

```go
p := parser.New(
    codecs.NewWETHDecoder(),
    codecs.NewUniswapV2RouterDecoder(),
    codecs.NewUniswapV3PaymentsDecoder(),
    codecs.NewAaveWETHGatewayDecoder(),
    codecs.NewDisperseDecoder(),
    codecs.NewGnosisSafeDecoder(),
    codecs.NewGnosisMultiSendDecoder(),
    codecs.NewHeuristicDecoder(),   // last: guesses from calldata shape
)

out, err := p.Parse(types.RawInputData("a9059cbb..."))  // hex, no 0x prefix
```

Every `Transfer` carries a `Confidence`, since a heuristic match is weaker than a
known selector. `From` is zero when calldata alone cannot identify the source —
`Parse` has no caller/callee context.

`NewMulticallDecoder` and `NewMulticall3ValueDecoder` take a `SubParser` so
batched inner calls get decoded recursively; pass the `*Parser` itself.
`codecs.NewChain` composes decoders into one, and `codecs/abi.go` holds the
ABI word readers (`ReadAddress`, `ReadUint256`, `ReadDynamicBytes`, …) if you
are writing your own codec.

## utxo-lib

```go
params := netparams.BitcoinMainNet
params.IsBech32SegwitPrefix("bc1")
```

`BitcoinMainNet`, `BitcoinTestNet3`, `BitcoinTestNet4`, `BitcoinRegNet`.

## db

`go get github.com/LiquidCats/libraries/db/v3`

Two independent driver packages, `postgres` (on `pgx`) and `sqlite` (on
`database/sql` + `modernc.org/sqlite`), each shipping a `TxManager`, a
`SqlcTxManager` and a `MigrateUp`. They don't share code: `pgx.Tx.Commit(ctx)` and `sql.Tx.Commit()`
have different signatures.

`Connect` builds the pool/handle from functional options and validates them —
`WithHost`, `WithPort`, `WithUser`, `WithPassword`, `WithDatabase` for
postgres (plus `WithDisableSSL`); `WithDatabase`, `WithMaxOpenConns`, `WithMaxIdleConns`,
`WithConnMaxIdleTime`, `WithConnMaxLifetime` for sqlite.

```go
pool, err := postgres.Connect(ctx,
    postgres.WithHost("localhost"),
    postgres.WithDatabase("app"),
    postgres.WithUser("app"),
    postgres.WithPassword("secret"),
)
```

To run sqlc queries in a transaction, use `SqlcTxManager`. The `postgres` and
`sqlite` packages each have one. If the callback returns `nil`, the manager does
a commit. If the callback returns an error or panics, the manager does a
rollback.

```go
mgr := postgres.NewSqlcTxManager(pool, orders.New(pool).WithTx) // orders is a sqlc package

err = mgr.Transactional(ctx, func(ctx context.Context, q *orders.Queries) error {
    return q.InsertOrder(ctx, order)
}, postgres.WithIsoLevel(pgx.RepeatableRead)) // default: serializable
```

See [`db/README.md`](db/README.md#sqlc-queries-in-a-transaction) for isolation
levels, serialization errors, and nested calls.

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
from `Begin`. Migrations run from an `fs.FS` rooted at the
migration files themselves — `fs.Sub` a `migrations/` directory, `MigrateUp`
does not do that for you:

```go
//go:embed migrations/*.sql
var raw embed.FS

migrations, err := fs.Sub(raw, "migrations")
if err != nil {
    // ...
}

err = postgres.MigrateUp(ctx, pool, migrations)
```

### sqlite

Same shape, on top of `modernc.org/sqlite` (pure Go, no cgo). There is no
`WithIsoLevel`: the driver ignores `sql.TxOptions.Isolation` outright, so the
option would silently do nothing. `WithReadOnly` is honored — it picks a
non-locking `BEGIN`, though SQLite still won't reject a write inside it.

Pragmas and other DSN knobs ride through `WithDatabase` — the driver parses
`_busy_timeout`, `_txlock`, `_fk`, `_journal`, `_sync` and repeated
`_pragma=` straight off the connection string:

```go
conn, err := sqlite.Connect(ctx, sqlite.WithDatabase(
    "file:app.db?_txlock=immediate&_busy_timeout=5000&_pragma=journal_mode(WAL)&_fk=1",
))
```

`:memory:` databases are per connection, so concurrent access needs
`WithMaxOpenConns(1)` (the default) or the writer's changes won't be visible
to other pooled connections.

## Development

Modules are released independently: a tag must be prefixed with the module
directory (`graceful/v1.2.0`) for `go get` to resolve it. All of them require
Go 1.27.

The root `Makefile` runs across every module. Docker is the only requirement —
the Go toolchain and linter come from pinned images, so nothing has to be
installed on the host and nothing depends on the host's Go version.

```sh
make            # test + lint, all modules
make test
make lint
make lint-fix   # or: make fmt
make bench
make tidy       # rewrites go.mod/go.sum
make shell      # interactive container in the same sandbox

make test MODULES=graceful   # narrow to one module
```

Containers run unprivileged as the calling user, with a read-only root
filesystem, all capabilities dropped, and `--network=none`. Only `make deps`
and `make tidy` get network access; `make deps` warms the module cache
(`~/.cache/liquidcats-libraries`) so everything else can stay offline, and runs
automatically when a `go.mod` or `go.sum` changes. `make clean` drops the cache.

Linting uses the shared `.golangci.yaml` at the repo root. CI runs test and
lint for every module on push to `main` and on pull requests, in a matrix job
per module.

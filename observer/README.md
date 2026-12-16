# observer

Event subject/observer fan-out with a fixed number of workers. A `Subject[T]`
carries one payload type `T`; use a separate subject (or an interface `T`) for
events with different payloads.

```sh
go get github.com/LiquidCats/libraries/observer/v2
```

```go
subject, err := observer.NewSubject[Block](4) // 4 workers; < 1 → ErrInvalidWorkersCount

subject.Register("block.new", indexer) // indexer implements observer.Observer[Block]
go subject.Run(ctx)

err = subject.Notify(ctx, "block.new", block)
```

`Observer[T]` is `Update(ctx context.Context, data T) error`.

- `Register` is safe to call while the subject is running. Several observers may
  listen to one event; a worker runs them concurrently.
- `Notify` blocks until a worker picks the event up. The channel is unbuffered,
  so a slow observer applies backpressure to the producer. It returns `ctx.Err()`
  if `ctx` ends first, and `ErrSubjectClosed` once `Run` has returned.
- If any observer returns an error, `Run` stops and returns it.
- Events with no registered observer are dropped.
- Call `Run` once per subject.

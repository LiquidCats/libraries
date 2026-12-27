package postgres_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LiquidCats/libraries/db/v3/postgres"
)

const serializationFailure = "40001"

var errCallback = errors.New("callback failed")

// transactor is what a consumer would declare to mock the manager.
type transactor interface {
	Transactional(ctx context.Context, fn func(ctx context.Context, q *queries) error, opts ...postgres.TxOption) error
}

var _ transactor = (*postgres.SqlcTxManager[*queries])(nil)

// queries stands in for a generated sqlc Queries type.
type queries struct{ tx pgx.Tx }

func (*queries) WithTx(tx pgx.Tx) *queries { return &queries{tx: tx} }

// fakeServer speaks enough of the Postgres protocol to record the transaction
// statements that the manager sends. make test has no network for a real one.
type fakeServer struct {
	failOn string // statement prefix that gets a serialization failure

	mu         sync.Mutex
	statements []string
}

func (s *fakeServer) serve(conn net.Conn) {
	defer conn.Close()

	backend := pgproto3.NewBackend(conn, conn)
	if _, err := backend.ReceiveStartupMessage(); err != nil {
		return
	}
	backend.Send(&pgproto3.AuthenticationOk{})
	backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})

	for backend.Flush() == nil {
		msg, err := backend.Receive()
		if err != nil {
			return
		}
		query, ok := msg.(*pgproto3.Query)
		if !ok {
			return
		}

		s.mu.Lock()
		s.statements = append(s.statements, query.String)
		s.mu.Unlock()

		verb, _, _ := strings.Cut(query.String, " ")
		status := byte('I')

		if s.failOn != "" && verb == s.failOn {
			backend.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: serializationFailure})
		} else {
			if verb == "begin" {
				status = 'T'
			}
			backend.Send(&pgproto3.CommandComplete{CommandTag: []byte(strings.ToUpper(verb))})
		}
		backend.Send(&pgproto3.ReadyForQuery{TxStatus: status})
	}
}

func (s *fakeServer) got() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.statements)
}

func (s *fakeServer) start(t *testing.T) (*pgxpool.Pool, *postgres.SqlcTxManager[*queries]) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go s.serve(conn)
		}
	}()

	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split address: %v", err)
	}

	pool, err := postgres.Connect(t.Context(),
		postgres.WithHost(host),
		postgres.WithPort(port),
		postgres.WithDatabase("app"),
		postgres.WithUser("app"),
		postgres.WithPassword("secret"),
		postgres.WithDisableSSL(),
	)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	return pool, postgres.NewSqlcTxManager(pool, (&queries{}).WithTx)
}

func assertStatements(t *testing.T, server *fakeServer, pool *pgxpool.Pool, want ...string) {
	t.Helper()

	// pgx destroys a broken connection in the background, so give it time.
	deadline := time.Now().Add(2 * time.Second)
	for pool.Stat().AcquiredConns() != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if acquired := pool.Stat().AcquiredConns(); acquired != 0 {
		t.Errorf("acquired connections = %d, want 0", acquired)
	}
	if got := server.got(); !slices.Equal(got, want) {
		t.Errorf("statements = %q, want %q", got, want)
	}
}

func TestSqlcTransactional(t *testing.T) {
	tests := []struct {
		name  string
		fnErr error
		opts  []postgres.TxOption
		want  []string
	}{
		{name: "commit", want: []string{"begin isolation level serializable", "commit"}},
		{name: "callback error rolls back", fnErr: errCallback, want: []string{"begin isolation level serializable", "rollback"}},
		{
			name: "isolation level",
			opts: []postgres.TxOption{postgres.WithIsoLevel(pgx.RepeatableRead)},
			want: []string{"begin isolation level repeatable read", "commit"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := &fakeServer{}
			pool, mgr := server.start(t)

			err := mgr.Transactional(t.Context(), func(_ context.Context, q *queries) error {
				if q.tx == nil {
					t.Error("queries are not bound to the transaction")
				}

				return tt.fnErr
			}, tt.opts...)
			if !errors.Is(err, tt.fnErr) {
				t.Errorf("err = %v, want %v", err, tt.fnErr)
			}

			assertStatements(t, server, pool, tt.want...)
		})
	}
}

func TestSqlcTransactionalServerError(t *testing.T) {
	tests := []struct {
		failOn  string
		wantRun bool
		want    []string
	}{
		{failOn: "begin", wantRun: false, want: []string{"begin isolation level serializable"}},
		{failOn: "commit", wantRun: true, want: []string{"begin isolation level serializable", "commit"}},
	}

	for _, tt := range tests {
		t.Run(tt.failOn, func(t *testing.T) {
			server := &fakeServer{failOn: tt.failOn}
			pool, mgr := server.start(t)

			ran := false
			err := mgr.Transactional(t.Context(), func(context.Context, *queries) error {
				ran = true

				return nil
			})

			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != serializationFailure {
				t.Errorf("err = %v, want SQLSTATE %s", err, serializationFailure)
			}
			if ran != tt.wantRun {
				t.Errorf("callback ran = %t, want %t", ran, tt.wantRun)
			}

			assertStatements(t, server, pool, tt.want...)
		})
	}
}

func TestSqlcTransactionalPanicRollsBack(t *testing.T) {
	server := &fakeServer{}
	pool, mgr := server.start(t)

	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed")
			}
		}()

		_ = mgr.Transactional(t.Context(), func(context.Context, *queries) error {
			panic("boom")
		})
	}()

	assertStatements(t, server, pool, "begin isolation level serializable", "rollback")
}

func TestSqlcTransactionalRollbackErrorKeepsCallbackError(t *testing.T) {
	_, mgr := (&fakeServer{}).start(t)

	err := mgr.Transactional(t.Context(), func(ctx context.Context, q *queries) error {
		// Finish the transaction early, so that the manager's rollback fails.
		if rbErr := q.tx.Rollback(ctx); rbErr != nil {
			t.Errorf("rollback: %v", rbErr)
		}

		return errCallback
	})
	if !errors.Is(err, errCallback) || !errors.Is(err, pgx.ErrTxClosed) {
		t.Errorf("err = %v, want both %v and %v", err, errCallback, pgx.ErrTxClosed)
	}
}

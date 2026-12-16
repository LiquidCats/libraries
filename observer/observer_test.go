package observer_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/LiquidCats/libraries/observer/v2"
)

var errUpdate = errors.New("update error")

type fakeObserver[T any] struct {
	mu   sync.Mutex
	data []T
	err  error
}

func (f *fakeObserver[T]) Update(_ context.Context, data T) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data = append(f.data, data)

	return f.err
}

func (f *fakeObserver[T]) received() []T {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.data)
}

func newSubject[T any](t *testing.T, workersCount int) *observer.Subject[T] {
	t.Helper()

	subj, err := observer.NewSubject[T](workersCount)
	if err != nil {
		t.Fatalf("NewSubject: %v", err)
	}

	return subj
}

// start runs subj in the background; the channel yields what Run returned.
func start[T any](t *testing.T, subj *observer.Subject[T]) (context.CancelFunc, <-chan error) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	runErr := make(chan error, 1)

	go func() { runErr <- subj.Run(ctx) }()

	return cancel, runErr
}

func TestNotifySingleObserver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		subj := newSubject[string](t, 1)
		fo := &fakeObserver[string]{}
		subj.Register("test", fo)
		cancel, runErr := start(t, subj)

		if err := subj.Notify(t.Context(), "test", "hello"); err != nil {
			t.Fatalf("Notify: %v", err)
		}

		synctest.Wait()

		if got := fo.received(); !slices.Equal(got, []string{"hello"}) {
			t.Fatalf("observer got %v, want [hello]", got)
		}

		cancel()

		if err := <-runErr; !errors.Is(err, context.Canceled) {
			t.Fatalf("Run returned %v, want context.Canceled", err)
		}
	})
}

func TestNotifyMultipleObservers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		subj := newSubject[int](t, 2)
		observers := make([]*fakeObserver[int], 3)

		for i := range observers {
			observers[i] = &fakeObserver[int]{}
			subj.Register("multi", observers[i])
		}

		cancel, runErr := start(t, subj)

		if err := subj.Notify(t.Context(), "multi", 42); err != nil {
			t.Fatalf("Notify: %v", err)
		}

		synctest.Wait()

		for i, fo := range observers {
			if got := fo.received(); !slices.Equal(got, []int{42}) {
				t.Errorf("observer %d got %v, want [42]", i, got)
			}
		}

		cancel()
		<-runErr
	})
}

func TestObserverErrorStopsRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		subj := newSubject[string](t, 1)
		subj.Register("error", &fakeObserver[string]{err: errUpdate})
		cancel, runErr := start(t, subj)
		defer cancel()

		if err := subj.Notify(t.Context(), "error", "data"); err != nil {
			t.Fatalf("Notify: %v", err)
		}

		if err := <-runErr; !errors.Is(err, errUpdate) {
			t.Fatalf("Run returned %v, want %v", err, errUpdate)
		}

		// Used to panic with "send on closed channel".
		if err := subj.Notify(t.Context(), "error", "again"); !errors.Is(err, observer.ErrSubjectClosed) {
			t.Fatalf("Notify after Run returned %v, want %v", err, observer.ErrSubjectClosed)
		}
	})
}

func TestNotifyHonoursContext(t *testing.T) {
	subj := newSubject[int](t, 1)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := subj.Notify(ctx, "nobody.running", 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("Notify returned %v, want context.Canceled", err)
	}
}

func TestNewSubjectInvalidWorkersCount(t *testing.T) {
	for _, n := range []int{0, -1} {
		if _, err := observer.NewSubject[int](n); !errors.Is(err, observer.ErrInvalidWorkersCount) {
			t.Errorf("NewSubject(%d) returned %v, want %v", n, err, observer.ErrInvalidWorkersCount)
		}
	}
}

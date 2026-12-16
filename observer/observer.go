package observer

import (
	"context"
	"sync"

	"golang.org/x/sync/errgroup"
)

type EventName string

type Observer[T any] interface {
	Update(ctx context.Context, data T) error
}

type event[T any] struct {
	name EventName
	data T
}

type Subject[T any] struct {
	eventCh      chan event[T]
	done         chan struct{}
	workersCount int
	observers    map[EventName][]Observer[T]
	mu           sync.RWMutex
}

func NewSubject[T any](workersCount int) (*Subject[T], error) {
	if workersCount < 1 {
		return nil, ErrInvalidWorkersCount
	}

	return &Subject[T]{
		eventCh:      make(chan event[T]),
		done:         make(chan struct{}),
		observers:    make(map[EventName][]Observer[T]),
		workersCount: workersCount,
	}, nil
}

func (s *Subject[T]) worker(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev := <-s.eventCh:
			s.mu.RLock()
			observers := s.observers[ev.name]
			s.mu.RUnlock()

			group, groupCtx := errgroup.WithContext(ctx)

			for _, o := range observers {
				group.Go(func() error {
					return o.Update(groupCtx, ev.data)
				})
			}

			if err := group.Wait(); err != nil {
				return err
			}
		}
	}
}

// Run must be called once. When it returns, Notify fails with ErrSubjectClosed.
func (s *Subject[T]) Run(ctx context.Context) error {
	defer close(s.done)

	group, ctx := errgroup.WithContext(ctx)

	for range s.workersCount {
		group.Go(func() error {
			return s.worker(ctx)
		})
	}

	return group.Wait()
}

func (s *Subject[T]) Register(name EventName, o Observer[T]) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.observers[name] = append(s.observers[name], o)
}

// Notify blocks until a worker picks the event up, ctx ends, or Run has returned.
func (s *Subject[T]) Notify(ctx context.Context, name EventName, data T) error {
	select {
	case s.eventCh <- event[T]{name: name, data: data}:
		return nil
	case <-s.done:
		return ErrSubjectClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

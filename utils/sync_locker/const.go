package sync_locker

import (
	"context"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/semaphore"
)

// A writer takes the entire semaphore. Readers share it until a writer queues.
const writerWeight = 1 << 30

type lockState struct {
	once sync.Once
	sem  *semaphore.Weighted
	last atomic.Pointer[[]byte]
}

func (s *lockState) acquire(timeout int, weight int64) (bool, string, string) {
	s.once.Do(func() { s.sem = semaphore.NewWeighted(writerWeight) })
	if !s.sem.TryAcquire(weight) {
		ctx := context.Background()
		if timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
			defer cancel()
		}
		if err := s.sem.Acquire(ctx, weight); err != nil {
			var prev string
			if stack := s.last.Load(); stack != nil {
				prev = string(*stack)
			}
			return false, prev, string(debug.Stack())
		}
	}
	stack := debug.Stack()
	s.last.Store(&stack)
	return true, "", ""
}

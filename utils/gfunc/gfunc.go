package gfunc

import (
	"context"
	"errors"
	"time"
)

// Cancellation stops the wait. A callback already running must cooperate to stop.
func AsyncCallValue(ctx context.Context, value any, f func(any) any, timeOut ...time.Duration) (any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	timeout := time.Second
	if len(timeOut) > 0 {
		timeout = timeOut[0]
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	done := make(chan any, 1)
	go func() { done <- f(value) }()
	select {
	case result := <-done:
		return result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, errors.New("func time out")
	}
}

func AsyncCall(ctx context.Context, value any, f func(any), timeOut ...time.Duration) error {
	_, err := AsyncCallValue(ctx, value, func(v any) any { f(v); return nil }, timeOut...)
	return err
}

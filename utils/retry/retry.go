package retry

import (
	"context"
	"time"

	"github.com/cruciblehq/utils-go/crex"
)

// Calls fn until it returns nil, waiting between attempts as strategy says.
//
// Gives up when the next wait would pass timeout, returning [ErrTimeout] that
// wraps the last error fn returned. Returns the context's error when ctx ends
// first. fn is always called at least once.
func Poll(ctx context.Context, timeout time.Duration, strategy Strategy, fn func(context.Context) error) error {
	deadline := time.Now().Add(timeout)
	for attempt := 1; ; attempt++ {
		err := fn(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		interval := strategy.Delay(attempt)
		if time.Now().Add(interval).After(deadline) {
			return crex.Wrapf(ErrTimeout, err, "no success within %s", timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}

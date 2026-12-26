package helpers

import (
	"context"
	"math/rand/v2"
	"time"
)

func RetryJitter(ctx context.Context, baseDelay, maxDelay time.Duration, maxAttempts int, fn func() error) error {
	delay := baseDelay
	for attempt := 1; ; attempt++ {
		err := fn()
		if err == nil || attempt == maxAttempts {
			return err
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay/2 + rand.N(delay/2)):
		}

		delay = min(delay*2, maxDelay)
	}
}

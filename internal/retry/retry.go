package retry

import (
	"context"
	"errors"
	"math/rand"
	"time"
)

type Config struct {
	BaseDelay  time.Duration
	MaxDelay   time.Duration
	MaxRetries int
	ShouldRetry func(error) bool
}

type PermanentError struct{ Err error }

func (e PermanentError) Error() string { return e.Err.Error() }
func (e PermanentError) Unwrap() error { return e.Err }

func Do(ctx context.Context, cfg Config, fn func() error) error {
	if cfg.BaseDelay <= 0 {
		cfg.BaseDelay = 200 * time.Millisecond
	}
	if cfg.MaxDelay <= 0 {
		cfg.MaxDelay = 5 * time.Second
	}
	var lastErr error
	for attempt := 0; attempt <= cfg.MaxRetries; attempt++ {
		if attempt > 0 {
			delay := backoff(cfg.BaseDelay, cfg.MaxDelay, attempt)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		err := fn()
		if err == nil {
			return nil
		}
		lastErr = err
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		var permanent PermanentError
		if errors.As(err, &permanent) {
			return err
		}
		if cfg.ShouldRetry != nil && !cfg.ShouldRetry(err) {
			return err
		}
	}
	return lastErr
}

func backoff(base, max time.Duration, attempt int) time.Duration {
	delay := base * time.Duration(1<<uint(min(attempt, 10)))
	if delay > max {
		delay = max
	}
	jitter := time.Duration(rand.Int63n(int64(delay / 3)))
	return delay - jitter
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

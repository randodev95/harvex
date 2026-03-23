package retry

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDoEventuallySucceeds(t *testing.T) {
	ctx := context.Background()
	attempts := 0
	err := Do(ctx, Config{
		BaseDelay:  1 * time.Millisecond,
		MaxDelay:   5 * time.Millisecond,
		MaxRetries: 3,
	}, func() error {
		attempts++
		if attempts < 3 {
			return errors.New("transient")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if attempts != 3 {
		t.Fatalf("expected 3 attempts, got %d", attempts)
	}
}

func TestDoStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Do(ctx, Config{MaxRetries: 5}, func() error { return errors.New("x") })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestDoStopsOnPermanentError(t *testing.T) {
	ctx := context.Background()
	attempts := 0
	err := Do(ctx, Config{MaxRetries: 5}, func() error {
		attempts++
		return PermanentError{Err: errors.New("bad request")}
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	if attempts != 1 {
		t.Fatalf("expected one attempt on permanent error, got %d", attempts)
	}
}

func TestDoStopsWhenShouldRetryFalse(t *testing.T) {
	ctx := context.Background()
	attempts := 0
	err := Do(ctx, Config{
		MaxRetries: 5,
		ShouldRetry: func(err error) bool {
			return false
		},
	}, func() error {
		attempts++
		return errors.New("x")
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	if attempts != 1 {
		t.Fatalf("expected one attempt when shouldRetry=false, got %d", attempts)
	}
}

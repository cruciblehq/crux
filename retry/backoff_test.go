package retry

import (
	"errors"
	"testing"
	"time"
)

func testBackoff(t *testing.T) *Backoff {
	t.Helper()
	strategy, err := NewExponential(time.Second, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewBackoff(strategy, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestNewBackoffInvalid(t *testing.T) {
	if _, err := NewBackoff(nil, time.Minute); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewBackoff(nil) = %v, want %v", err, ErrInvalidStrategy)
	}
	if _, err := NewBackoff(testConstant(t, time.Second), -time.Second); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewBackoff() with negative reset = %v, want %v", err, ErrInvalidStrategy)
	}
}

func TestBackoffFirstDelayIsMin(t *testing.T) {
	b := testBackoff(t)
	if got := b.Next(0); got != time.Second {
		t.Errorf("Next() = %s, want %s", got, time.Second)
	}
}

func TestBackoffDoubles(t *testing.T) {
	b := testBackoff(t)
	b.Next(0)
	b.Next(0)
	if got := b.Next(0); got != 4*time.Second {
		t.Errorf("Next() = %s, want %s", got, 4*time.Second)
	}
}

func TestBackoffStopsAtMax(t *testing.T) {
	b := testBackoff(t)
	var got time.Duration
	for range 10 {
		got = b.Next(time.Second)
	}
	if got != time.Minute {
		t.Errorf("Next() = %s, want %s", got, time.Minute)
	}
}

func TestBackoffResetsAfterLongRun(t *testing.T) {
	b := testBackoff(t)
	b.Next(0)
	b.Next(0)
	if got := b.Next(time.Minute); got != time.Second {
		t.Errorf("Next() = %s, want %s", got, time.Second)
	}
}

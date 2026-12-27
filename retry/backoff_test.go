package retry

import (
	"errors"
	"testing"
	"time"
)

func testBackoff(t *testing.T) *Backoff {
	t.Helper()
	e, err := NewExponential(time.Second, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewBackoff(e, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestNewBackoffNoStrategy(t *testing.T) {
	if _, err := NewBackoff(nil, time.Minute); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewBackoff() = %v, want %v", err, ErrInvalidStrategy)
	}
}

func TestNewBackoffNegativeReset(t *testing.T) {
	if _, err := NewBackoff(testConstant(t, time.Second), -time.Second); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewBackoff() = %v, want %v", err, ErrInvalidStrategy)
	}
}

func TestNewBackoffInvalidStrategy(t *testing.T) {
	if _, err := NewBackoff(Constant{interval: -time.Second}, time.Minute); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewBackoff() = %v, want %v", err, ErrInvalidStrategy)
	}
}

func TestBackoffFirstAttemptIsImmediate(t *testing.T) {
	b := testBackoff(t)
	if got := b.Next(0); got != 0 {
		t.Errorf("Next() = %s, want 0", got)
	}
}

func TestBackoffSecondDelayIsMin(t *testing.T) {
	b := testBackoff(t)
	b.Next(0)
	if got := b.Next(0); got != time.Second {
		t.Errorf("Next() = %s, want %s", got, time.Second)
	}
}

func TestBackoffDoubles(t *testing.T) {
	b := testBackoff(t)
	b.Next(0)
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
	if got := b.Next(time.Minute); got != 0 {
		t.Errorf("Next() = %s, want 0", got)
	}
}

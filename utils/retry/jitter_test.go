package retry

import (
	"errors"
	"testing"
	"time"
)

func testJitter(t *testing.T, fraction float64) Jitter {
	t.Helper()
	j, err := NewJitter(testConstant(t, time.Second), fraction)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestJitterDelayStaysInRange(t *testing.T) {
	j := testJitter(t, 0.5)
	for range 100 {
		got := j.Delay(1)
		if got < 500*time.Millisecond || got > time.Second {
			t.Fatalf("Delay(1) = %s, want between %s and %s", got, 500*time.Millisecond, time.Second)
		}
	}
}

func TestJitterDelayZeroFraction(t *testing.T) {
	j := testJitter(t, 0)
	if got := j.Delay(1); got != time.Second {
		t.Errorf("Delay(1) = %s, want %s", got, time.Second)
	}
}

func TestNewJitterInvalid(t *testing.T) {
	if _, err := NewJitter(nil, 0.5); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewJitter(nil) = %v, want %v", err, ErrInvalidStrategy)
	}
	if _, err := NewJitter(testConstant(t, time.Second), 1.5); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewJitter() with fraction 1.5 = %v, want %v", err, ErrInvalidStrategy)
	}
}

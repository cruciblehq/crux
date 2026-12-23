package retry

import (
	"errors"
	"testing"
	"time"
)

func TestJitterDelayStaysInRange(t *testing.T) {
	j, err := NewJitter(testConstant(t, time.Second), 0.5)
	if err != nil {
		t.Fatal(err)
	}
	for range 100 {
		got := j.Delay(1)
		if got < 500*time.Millisecond || got > time.Second {
			t.Fatalf("Delay(1) = %s, want between %s and %s", got, 500*time.Millisecond, time.Second)
		}
	}
}

func TestJitterDelayZeroFraction(t *testing.T) {
	j, err := NewJitter(testConstant(t, time.Second), 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := j.Delay(1); got != time.Second {
		t.Errorf("Delay(1) = %s, want %s", got, time.Second)
	}
}

func TestNewJitterNoStrategy(t *testing.T) {
	if _, err := NewJitter(nil, 0.5); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewJitter() = %v, want %v", err, ErrInvalidStrategy)
	}
}

func TestNewJitterLargeFraction(t *testing.T) {
	if _, err := NewJitter(testConstant(t, time.Second), 1.5); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewJitter() with fraction 1.5 = %v, want %v", err, ErrInvalidStrategy)
	}
}

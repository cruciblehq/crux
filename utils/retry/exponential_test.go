package retry

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestExponentialDelay(t *testing.T) {
	e, err := NewExponential(time.Second, 2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Delay(1); got != time.Second {
		t.Errorf("Delay(1) = %s, want %s", got, time.Second)
	}
	if got := e.Delay(3); got != 4*time.Second {
		t.Errorf("Delay(3) = %s, want %s", got, 4*time.Second)
	}
	if got := e.Delay(10); got != time.Minute {
		t.Errorf("Delay(10) = %s, want %s", got, time.Minute)
	}
}

func TestExponentialDelayDoesNotOverflow(t *testing.T) {
	e, err := NewExponential(time.Second, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Delay(10000); got != time.Duration(math.MaxInt64) {
		t.Errorf("Delay(10000) = %s, want %s", got, time.Duration(math.MaxInt64))
	}
}

func TestNewExponentialSmallFactor(t *testing.T) {
	if _, err := NewExponential(time.Second, 0.5, 0); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewExponential() with factor 0.5 = %v, want %v", err, ErrInvalidStrategy)
	}
}

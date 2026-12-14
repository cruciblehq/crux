package retry

import (
	"errors"
	"testing"
	"time"
)

func TestLinearDelay(t *testing.T) {
	l, err := NewLinear(time.Second, 2*time.Second, 6*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Delay(1); got != time.Second {
		t.Errorf("Delay(1) = %s, want %s", got, time.Second)
	}
	if got := l.Delay(3); got != 5*time.Second {
		t.Errorf("Delay(3) = %s, want %s", got, 5*time.Second)
	}
	if got := l.Delay(10); got != 6*time.Second {
		t.Errorf("Delay(10) = %s, want %s", got, 6*time.Second)
	}
}

func TestLinearDelayWithoutMax(t *testing.T) {
	l, err := NewLinear(time.Second, time.Second, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Delay(100); got != 100*time.Second {
		t.Errorf("Delay(100) = %s, want %s", got, 100*time.Second)
	}
}

func TestNewLinearNegative(t *testing.T) {
	if _, err := NewLinear(time.Second, -time.Second, 0); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewLinear() with negative step = %v, want %v", err, ErrInvalidStrategy)
	}
}

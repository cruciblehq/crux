package retry

import (
	"errors"
	"testing"
	"time"
)

func testConstant(t *testing.T, interval time.Duration) Constant {
	t.Helper()
	c, err := NewConstant(interval)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestConstantDelay(t *testing.T) {
	c := testConstant(t, time.Second)
	if got := c.Delay(1); got != time.Second {
		t.Errorf("Delay(1) = %s, want %s", got, time.Second)
	}
	if got := c.Delay(50); got != time.Second {
		t.Errorf("Delay(50) = %s, want %s", got, time.Second)
	}
}

func TestNewConstantNegative(t *testing.T) {
	if _, err := NewConstant(-time.Second); !errors.Is(err, ErrInvalidStrategy) {
		t.Errorf("NewConstant(-1s) = %v, want %v", err, ErrInvalidStrategy)
	}
}

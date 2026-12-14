package crex

import (
	"errors"
	"strings"
	"testing"
)

func TestCatchReturnsError(t *testing.T) {
	identity := New("failed")
	if err := Catch(func() error { return identity }); !errors.Is(err, identity) {
		t.Errorf("Catch() = %v, want %v", err, identity)
	}
}

func TestCatchReturnsNil(t *testing.T) {
	if err := Catch(func() error { return nil }); err != nil {
		t.Errorf("Catch() = %v, want nil", err)
	}
}

func TestCatchPanic(t *testing.T) {
	err := Catch(func() error { panic("boom") })
	if got := BlameOf(err); got != BlameDeveloper {
		t.Errorf("BlameOf() = %q, want %q", got, BlameDeveloper)
	}
	if got, want := Reason(err), "the code panicked with boom"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
	stack, ok := DetailOf(err, "stack")
	if !ok || !strings.Contains(stack.(string), "TestCatchPanic") {
		t.Errorf("stack = %v, want the stack of the panic", stack)
	}
}

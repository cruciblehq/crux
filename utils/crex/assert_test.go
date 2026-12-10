package crex

import (
	"strings"
	"testing"
)

func turnOnAssertions(t *testing.T) {
	t.Helper()
	on := assertionsOn
	assertionsOn = true
	t.Cleanup(func() {
		assertionsOn = on
	})
}

func panicOf(f func()) (r any) {
	defer func() {
		r = recover()
	}()
	f()
	return nil
}

func TestAssertTrueDoesNotPanic(t *testing.T) {
	turnOnAssertions(t)
	if r := panicOf(func() { Assert(true, "fine") }); r != nil {
		t.Errorf("Assert(true) panicked with %v, want no panic", r)
	}
}

func TestAssertFalseWhenOffDoesNotPanic(t *testing.T) {
	if r := panicOf(func() { Assert(false, "ignored") }); r != nil {
		t.Errorf("Assert(false) panicked with %v, want no panic while assertions are off", r)
	}
}

func TestAssertFalseWhenOnPanics(t *testing.T) {
	turnOnAssertions(t)
	r := panicOf(func() { Assert(false, "test message") })
	msg, _ := r.(string)
	for _, want := range []string{"assertion failed: test message", "assert_test.go"} {
		if !strings.Contains(msg, want) {
			t.Errorf("panic = %v, want it to contain %q", r, want)
		}
	}
}

func TestAssertfFalseWhenOnPanics(t *testing.T) {
	turnOnAssertions(t)
	r := panicOf(func() { Assertf(false, "test value: %d", 42) })
	if msg, _ := r.(string); !strings.Contains(msg, "assertion failed: test value: 42") {
		t.Errorf("panic = %v, want the formatted message", r)
	}
}

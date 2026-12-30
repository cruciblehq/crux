package containerd

import (
	"errors"
	"testing"
)

func countingConcession() (*concession, *int, *int) {
	var enabled, disabled int
	s := newConcession(func() error {
		enabled++
		return nil
	}, func() error {
		disabled++
		return nil
	})
	return s, &enabled, &disabled
}

func TestConcessionEnablesForFirstAndDisablesAfterLast(t *testing.T) {
	s, enabled, disabled := countingConcession()
	a, b := &container{}, &container{}
	if err := s.acquire(a); err != nil {
		t.Fatalf("acquire() = %v", err)
	}
	if err := s.acquire(b); err != nil {
		t.Fatalf("acquire() = %v", err)
	}
	if *enabled != 1 {
		t.Errorf("enabled = %d, want 1", *enabled)
	}
	if err := s.release(a); err != nil {
		t.Fatalf("release() = %v", err)
	}
	if *disabled != 0 {
		t.Errorf("disabled = %d, want 0 while a holder is left", *disabled)
	}
	if err := s.release(b); err != nil {
		t.Fatalf("release() = %v", err)
	}
	if *disabled != 1 {
		t.Errorf("disabled = %d, want 1", *disabled)
	}
}

func TestConcessionAcquireTwice(t *testing.T) {
	s, enabled, _ := countingConcession()
	c := &container{}
	_ = s.acquire(c)
	_ = s.acquire(c)
	if err := s.release(c); err != nil {
		t.Fatalf("release() = %v", err)
	}
	if s.heldBy(c) || *enabled != 1 {
		t.Errorf("heldBy() = %v, enabled = %d, want false and 1", s.heldBy(c), *enabled)
	}
}

func TestConcessionEnableFails(t *testing.T) {
	errEnable := errors.New("enable")
	s := newConcession(func() error {
		return errEnable
	}, nil)
	c := &container{}
	if err := s.acquire(c); !errors.Is(err, errEnable) {
		t.Errorf("acquire() = %v, want %v", err, errEnable)
	}
	if s.heldBy(c) {
		t.Error("heldBy() = true, want false after enabling failed")
	}
}

func TestConcessionWithoutFunctions(t *testing.T) {
	s := newConcession(nil, nil)
	c := &container{}
	if err := s.acquire(c); err != nil {
		t.Fatalf("acquire() = %v", err)
	}
	if !s.heldBy(c) {
		t.Error("heldBy() = false, want true")
	}
	if err := s.release(c); err != nil {
		t.Errorf("release() = %v", err)
	}
}

func TestConcessionReleaseNotHeld(t *testing.T) {
	s, _, disabled := countingConcession()
	if err := s.release(&container{}); err != nil || *disabled != 0 {
		t.Errorf("release() = %v, disabled = %d, want nil and 0", err, *disabled)
	}
}

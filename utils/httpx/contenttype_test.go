package httpx

import (
	"errors"
	"testing"
)

func TestCheckContentType(t *testing.T) {
	if err := CheckContentType("application/vnd.test.v1; charset=utf-8", "application/vnd.test.v1"); err != nil {
		t.Errorf("CheckContentType() = %v, want nil", err)
	}
}

func TestCheckContentTypeMismatch(t *testing.T) {
	if err := CheckContentType("application/json", "application/vnd.test.v1"); !errors.Is(err, ErrUnexpectedContentType) {
		t.Errorf("CheckContentType() = %v, want %v", err, ErrUnexpectedContentType)
	}
}

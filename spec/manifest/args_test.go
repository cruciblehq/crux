package manifest

import (
	"errors"
	"testing"
)

func TestArgsValidate(t *testing.T) {
	if err := (Args{
		"foo":     "1",
		"bar_baz": "2",
	}).Validate(); err != nil {
		t.Errorf("valid args: %v", err)
	}
	if err := Args(nil).Validate(); err != nil {
		t.Errorf("nil args: %v", err)
	}
	if err := (Args{"Bad-Key": "x"}).Validate(); !errors.Is(err, ErrInvalidArgs) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidArgs)
	}
}

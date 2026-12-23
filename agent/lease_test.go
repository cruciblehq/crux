package agent

import (
	"errors"
	"testing"
)

func TestLeaseValidate(t *testing.T) {
	if err := (Lease{ID: "l1"}).Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestLeaseValidateNoID(t *testing.T) {
	if err := (Lease{}).Validate(); !errors.Is(err, ErrInvalidLease) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidLease)
	}
}

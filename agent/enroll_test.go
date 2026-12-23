package agent

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/trust"
)

func validEnrollResponse() EnrollResponse {
	return EnrollResponse{
		Request: []byte{0x30},
		Proof: trust.Proof{
			Type:  trust.ProofToken,
			Value: []byte{0x01},
		},
	}
}

func TestEnrollResponseValidate(t *testing.T) {
	if err := validEnrollResponse().Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestEnrollResponseValidateNoRequest(t *testing.T) {
	r := validEnrollResponse()
	r.Request = nil
	if err := r.Validate(); !errors.Is(err, ErrInvalidEnrollResponse) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidEnrollResponse)
	}
}

func TestEnrollResponseValidateBadProof(t *testing.T) {
	r := validEnrollResponse()
	r.Proof.Value = nil
	err := r.Validate()
	if !errors.Is(err, ErrInvalidEnrollResponse) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidEnrollResponse)
	}
	if !errors.Is(err, trust.ErrInvalidProof) {
		t.Errorf("Validate() = %v, want %v", err, trust.ErrInvalidProof)
	}
}

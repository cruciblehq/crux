package bundle

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateSliceID(t *testing.T) {
	if err := validateSliceID("edge"); err != nil {
		t.Errorf("validateSliceID(%q) = %v, want nil", "edge", err)
	}
}

func TestValidateSliceID_DoubleHyphen(t *testing.T) {
	if err := validateSliceID("edge--1"); !errors.Is(err, ErrInvalidSliceID) {
		t.Errorf("validateSliceID(%q) = %v, want %v", "edge--1", err, ErrInvalidSliceID)
	}
}

func TestValidateReplicaID(t *testing.T) {
	if err := validateReplicaID("r1"); err != nil {
		t.Errorf("validateReplicaID(%q) = %v, want nil", "r1", err)
	}
}

func TestValidateReplicaID_TooLong(t *testing.T) {
	id := strings.Repeat("a", MaxReplicaIDLength+1)
	if err := validateReplicaID(id); !errors.Is(err, ErrInvalidReplicaID) {
		t.Errorf("validateReplicaID(%q) = %v, want %v", id, err, ErrInvalidReplicaID)
	}
}

func TestValidateReplicaID_LeadingDigit(t *testing.T) {
	if err := validateReplicaID("1r"); !errors.Is(err, ErrInvalidReplicaID) {
		t.Errorf("validateReplicaID(%q) = %v, want %v", "1r", err, ErrInvalidReplicaID)
	}
}

func TestValidateWorkerName(t *testing.T) {
	if err := validateWorkerName("main"); err != nil {
		t.Errorf("validateWorkerName(%q) = %v, want nil", "main", err)
	}
}

func TestValidateWorkerName_Underscore(t *testing.T) {
	if err := validateWorkerName("my_worker"); !errors.Is(err, ErrInvalidWorkerName) {
		t.Errorf("validateWorkerName(%q) = %v, want %v", "my_worker", err, ErrInvalidWorkerName)
	}
}

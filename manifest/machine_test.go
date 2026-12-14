package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/utils/crex"
)

func TestMachineValidate_InvalidRevisionReason(t *testing.T) {
	m := Machine{Agent: "4a57508"}
	const want = `agent "4a57508" is not a full git revision of 40 lowercase hexadecimal digits`
	if got := crex.Reason(m.Validate()); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestMachineValidate(t *testing.T) {
	m := Machine{Agent: "4a57508c0e1f2d3b4a5c6d7e8f9a0b1c2d3e4f50"}
	if err := m.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestMachineValidateMissingRevision(t *testing.T) {
	var m Machine
	if err := m.Validate(); !errors.Is(err, ErrInvalidMachine) || crex.Reason(err) != "the machine does not name the cruxd revision it ships" {
		t.Errorf("Validate() = %v, want %v for the missing revision", err, ErrInvalidMachine)
	}
}

func TestMachineValidateShortRevision(t *testing.T) {
	m := Machine{Agent: "4a57508"}
	if err := m.Validate(); !errors.Is(err, ErrInvalidMachine) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidMachine)
	}
}

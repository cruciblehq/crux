package bundle

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/manifest"
)

func TestBindingValidatePorts(t *testing.T) {
	b := Binding{Service: "db", Ports: []string{"sql"}}
	target := Service{ID: "db", Ingress: manifest.Ingress{"sql": {Number: 5432, Protocol: manifest.ProtocolTCP}}}
	if err := b.ValidatePorts(target); err != nil {
		t.Errorf("ValidatePorts() = %v, want nil", err)
	}
}

func TestBindingValidatePortsUnknownPort(t *testing.T) {
	b := Binding{Service: "db", Ports: []string{"admin"}}
	if err := b.ValidatePorts(Service{ID: "db"}); !errors.Is(err, ErrInvalidBinding) {
		t.Errorf("ValidatePorts() = %v, want %v", err, ErrInvalidBinding)
	}
}

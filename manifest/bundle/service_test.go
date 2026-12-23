package bundle

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest"
)

func TestServiceValidate(t *testing.T) {
	s := Service{
		ID:  "db",
		Ref: "crucible/db 1.0.0 sha256:def",
		Ingress: manifest.Ingress{
			"sql": {Number: 5432, Protocol: manifest.ProtocolTCP},
		},
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestServiceValidate_InvalidID(t *testing.T) {
	s := Service{ID: "Db", Ref: "crucible/db 1.0.0 sha256:def"}
	if err := s.Validate(); !errors.Is(err, manifest.ErrInvalidServiceID) {
		t.Errorf("Validate() = %v, want %v", err, manifest.ErrInvalidServiceID)
	}
}

func TestServiceValidate_NotFrozen(t *testing.T) {
	s := Service{ID: "db", Ref: "crucible/db 1.0.0"}
	err := s.Validate()
	if !errors.Is(err, ErrInvalidService) {
		t.Fatalf("Validate() = %v, want %v", err, ErrInvalidService)
	}
	if got, want := crex.Reason(err), `reference "crucible/db 1.0.0" has no digest (at service "db")`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestServiceValidate_InvalidIngress(t *testing.T) {
	s := Service{
		ID:  "db",
		Ref: "crucible/db 1.0.0 sha256:def",
		Ingress: manifest.Ingress{
			"sql": {Protocol: manifest.ProtocolTCP},
		},
	}
	if err := s.Validate(); !errors.Is(err, manifest.ErrInvalidIngress) {
		t.Errorf("Validate() = %v, want %v", err, manifest.ErrInvalidIngress)
	}
}

func TestValidateAllServices(t *testing.T) {
	services := []Service{
		{ID: "api", Ref: "ns/api 1.0.0 sha256:abc"},
		{ID: "web", Ref: "file:dist/web.tar.zst sha256:def"},
	}
	if err := ValidateAllServices(services); err != nil {
		t.Errorf("ValidateAllServices() = %v, want nil", err)
	}
}

func TestValidateAllServicesUnboundedVersion(t *testing.T) {
	services := []Service{
		{ID: "api", Ref: "acme/api >=1.0.0 sha256:abc"},
	}
	const want = `version constraint ">=1.0.0" has no upper bound, such as <2.0.0 (at service 1 > service "api")`
	if got := crex.Reason(ValidateAllServices(services)); got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestValidateAllServicesDuplicateID(t *testing.T) {
	services := []Service{
		{ID: "api", Ref: "ns/api 1.0.0 sha256:abc"},
		{ID: "api", Ref: "ns/api 2.0.0 sha256:def"},
	}
	if err := ValidateAllServices(services); !errors.Is(err, ErrInvalidService) {
		t.Errorf("ValidateAllServices() = %v, want %v", err, ErrInvalidService)
	}
}

package manifest

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/crex"
)

func TestIngressValidate(t *testing.T) {
	i := Ingress{
		"sql": {Number: 5432, Protocol: ProtocolTCP},
	}
	if err := i.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestIngressValidateName(t *testing.T) {
	i := Ingress{
		"SQL": {Number: 5432, Protocol: ProtocolTCP},
	}
	if err := i.Validate(); !errors.Is(err, ErrInvalidIngress) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidIngress)
	}
}

func TestIngressValidateInvalidPort(t *testing.T) {
	i := Ingress{
		"sql": {Protocol: ProtocolTCP},
	}
	err := i.Validate()
	if !errors.Is(err, ErrInvalidIngress) || !errors.Is(err, ErrInvalidPort) {
		t.Errorf("Validate() = %v, want %v and %v", err, ErrInvalidIngress, ErrInvalidPort)
	}
}

func TestIngressValidateSharedPort(t *testing.T) {
	i := Ingress{
		"api":   {Number: 8080, Protocol: ProtocolTCP},
		"admin": {Number: 8080, Protocol: ProtocolTCP},
	}
	err := i.Validate()
	if !errors.Is(err, ErrInvalidIngress) {
		t.Fatalf("Validate() = %v, want %v", err, ErrInvalidIngress)
	}
	if got, want := crex.Reason(err), `ports "admin" and "api" both use tcp port 8080`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestIngressValidateSameNumberOtherProtocol(t *testing.T) {
	i := Ingress{
		"dns":    {Number: 53, Protocol: ProtocolUDP},
		"dnstcp": {Number: 53, Protocol: ProtocolTCP},
	}
	if err := i.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestIngressCombine(t *testing.T) {
	own := Ingress{
		"metrics": {Number: 9090, Protocol: ProtocolTCP},
	}
	got, err := own.Combine(map[string]Ingress{
		"ns/db 1.0.0": {"sql": {Number: 5432, Protocol: ProtocolTCP}},
	})
	if err != nil {
		t.Fatalf("Combine() = %v", err)
	}
	if len(got) != 2 || got["sql"].Number != 5432 || got["metrics"].Number != 9090 {
		t.Errorf("Combine() = %v, want sql and metrics", got)
	}
}

func TestIngressCombineNone(t *testing.T) {
	got, err := Ingress(nil).Combine(nil)
	if err != nil {
		t.Fatalf("Combine() = %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("Combine() = %v, want an empty ingress", got)
	}
}

func TestIngressCombineDeclaredByService(t *testing.T) {
	own := Ingress{
		"sql": {Number: 5432, Protocol: ProtocolTCP},
	}
	_, err := own.Combine(map[string]Ingress{
		"ns/db 1.0.0": {"sql": {Number: 5432, Protocol: ProtocolTCP}},
	})
	if !errors.Is(err, ErrInvalidIngress) {
		t.Errorf("Combine() = %v, want %v", err, ErrInvalidIngress)
	}
	if got, want := crex.Reason(err), `port "sql" is declared by the service and by interface ns/db 1.0.0`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestIngressCombineDeclaredByTwoInterfaces(t *testing.T) {
	_, err := Ingress(nil).Combine(map[string]Ingress{
		"ns/a 1.0.0": {"http": {Number: 80, Protocol: ProtocolTCP}},
		"ns/b 1.0.0": {"http": {Number: 80, Protocol: ProtocolTCP}},
	})
	if got, want := crex.Reason(err), `port "http" is declared by interfaces ns/a 1.0.0 and ns/b 1.0.0`; got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}

func TestIngressCombineSharedPort(t *testing.T) {
	own := Ingress{
		"web": {Number: 80, Protocol: ProtocolTCP},
	}
	_, err := own.Combine(map[string]Ingress{
		"ns/a 1.0.0": {"http": {Number: 80, Protocol: ProtocolTCP}},
	})
	if !errors.Is(err, ErrInvalidIngress) {
		t.Errorf("Combine() = %v, want %v", err, ErrInvalidIngress)
	}
}

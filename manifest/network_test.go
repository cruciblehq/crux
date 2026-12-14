package manifest

import (
	"errors"
	"testing"
)

func TestValidateProtocol(t *testing.T) {
	cases := []struct {
		name  string
		proto string
		want  error
	}{
		{"empty", "", nil},
		{"ip wildcard", "ip", nil},
		{"tcp", "tcp", nil},
		{"udp uppercase", "UDP", nil},
		{"icmp padded", "  icmp  ", nil},
		{"icmpv6", "icmpv6", nil},
		{"sctp", "sctp", nil},
		{"raw", "raw", nil},
		{"number low", "0", nil},
		{"number high", "255", nil},
		{"number mid", "47", nil},
		{"number too high", "256", ErrInvalidProtocol},
		{"negative", "-1", ErrInvalidProtocol},
		{"unknown word", "gopher", ErrInvalidProtocol},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := validateProtocol(c.proto); !errors.Is(got, c.want) {
				t.Fatalf("validateProtocol(%q) = %v, want %v", c.proto, got, c.want)
			}
		})
	}
}

func TestIngressRuleValidate(t *testing.T) {
	if err := (&IngressRule{Protocol: "tcp"}).Validate(); err != nil {
		t.Fatalf("valid ingress rule: %v", err)
	}
	if err := (&IngressRule{Protocol: "bogus"}).Validate(); !errors.Is(err, ErrInvalidProtocol) {
		t.Fatalf("invalid ingress rule = %v, want ErrInvalidProtocol", err)
	}
}

func TestEgressRuleValidate(t *testing.T) {
	if err := (&EgressRule{Protocol: "udp"}).Validate(); err != nil {
		t.Fatalf("valid egress rule: %v", err)
	}
	if err := (&EgressRule{Protocol: "bogus"}).Validate(); !errors.Is(err, ErrInvalidProtocol) {
		t.Fatalf("invalid egress rule = %v, want ErrInvalidProtocol", err)
	}
}

func TestNetworkValidate(t *testing.T) {
	n := Network{
		Ingress: []IngressRule{
			{Protocol: "tcp"},
		},
		Egress: []EgressRule{
			{Protocol: "udp"},
		},
	}
	if err := n.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestNetworkValidate_Empty(t *testing.T) {
	n := Network{}
	if err := n.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestNetworkValidate_BadIngress(t *testing.T) {
	n := Network{
		Ingress: []IngressRule{
			{Protocol: "nope"},
		},
	}
	if err := n.Validate(); !errors.Is(err, ErrInvalidNetwork) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidNetwork)
	}
}

func TestNetworkValidate_BadEgress(t *testing.T) {
	n := Network{
		Egress: []EgressRule{
			{Protocol: "nope"},
		},
	}
	if err := n.Validate(); !errors.Is(err, ErrInvalidNetwork) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidNetwork)
	}
}

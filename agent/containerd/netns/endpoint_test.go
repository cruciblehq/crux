package netns

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/cruciblehq/crux/manifest"
)

func validEndpoint() Endpoint {
	return Endpoint{
		Addr: netip.MustParseAddr("fd12:3456:789a:ffff::1"),
		Port: manifest.Port{
			Number:   5432,
			Protocol: manifest.ProtocolTCP,
		},
		Members: []netip.Addr{netip.MustParseAddr("fd12:3456:789a:1::3")},
		Clients: []Client{{Link: "cruxclient", Addrs: []netip.Addr{netip.MustParseAddr("fd12:3456:789a:1::2")}}},
	}
}

func TestEndpointValidate(t *testing.T) {
	if err := validEndpoint().Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestEndpointValidateIPv4Address(t *testing.T) {
	e := validEndpoint()
	e.Addr = netip.MustParseAddr("10.0.0.1")
	if err := e.Validate(); !errors.Is(err, ErrInvalidEndpoint) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidEndpoint)
	}
}

func TestEndpointValidateIPv4Member(t *testing.T) {
	e := validEndpoint()
	e.Members = []netip.Addr{netip.MustParseAddr("10.0.0.1")}
	if err := e.Validate(); !errors.Is(err, ErrInvalidEndpoint) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidEndpoint)
	}
}

func TestEndpointValidateInvalidClient(t *testing.T) {
	e := validEndpoint()
	e.Clients = []Client{{Link: "eth0"}}
	err := e.Validate()
	if !errors.Is(err, ErrInvalidEndpoint) || !errors.Is(err, ErrInvalidClient) {
		t.Errorf("Validate() = %v, want %v from %v", err, ErrInvalidEndpoint, ErrInvalidClient)
	}
}

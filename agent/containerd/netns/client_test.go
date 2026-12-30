package netns

import (
	"errors"
	"net/netip"
	"testing"
)

func TestClientValidate(t *testing.T) {
	c := Client{
		Link:  "cruxclient",
		Addrs: []netip.Addr{netip.MustParseAddr("fd12:3456:789a:1::2")},
	}
	if err := c.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestClientValidateOtherLink(t *testing.T) {
	if err := (Client{Link: "eth0"}).Validate(); !errors.Is(err, ErrInvalidClient) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidClient)
	}
}

func TestClientValidateIPv4Address(t *testing.T) {
	c := Client{
		Link:  "cruxclient",
		Addrs: []netip.Addr{netip.MustParseAddr("10.0.0.2")},
	}
	if err := c.Validate(); !errors.Is(err, ErrInvalidClient) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidClient)
	}
}

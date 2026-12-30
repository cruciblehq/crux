package netns

import (
	"errors"
	"net/netip"
	"testing"
)

func TestValidateContainerAddrs(t *testing.T) {
	if err := validateContainerAddrs([]netip.Addr{netip.MustParseAddr("fd12:3456:789a:1::2")}); err != nil {
		t.Errorf("validateContainerAddrs() = %v, want nil", err)
	}
}

func TestValidateContainerAddrsNone(t *testing.T) {
	if err := validateContainerAddrs(nil); !errors.Is(err, ErrInvalidAddress) {
		t.Errorf("validateContainerAddrs() = %v, want %v", err, ErrInvalidAddress)
	}
}

func TestValidateContainerAddrsIPv4(t *testing.T) {
	if err := validateContainerAddrs([]netip.Addr{netip.MustParseAddr("10.0.0.2")}); !errors.Is(err, ErrInvalidAddress) {
		t.Errorf("validateContainerAddrs() = %v, want %v", err, ErrInvalidAddress)
	}
}

func TestValidateContainerAddrsIPv4InIPv6(t *testing.T) {
	if err := validateContainerAddrs([]netip.Addr{netip.MustParseAddr("::ffff:10.0.0.2")}); !errors.Is(err, ErrInvalidAddress) {
		t.Errorf("validateContainerAddrs() = %v, want %v", err, ErrInvalidAddress)
	}
}

func TestValidateContainerAddrsLinkLocal(t *testing.T) {
	if err := validateContainerAddrs([]netip.Addr{netip.MustParseAddr("fe80::2")}); !errors.Is(err, ErrInvalidAddress) {
		t.Errorf("validateContainerAddrs() = %v, want %v", err, ErrInvalidAddress)
	}
}

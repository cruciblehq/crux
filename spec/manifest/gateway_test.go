package manifest

import (
	"errors"
	"testing"
)

func TestGatewayValidate(t *testing.T) {
	g := Gateway{}
	if err := g.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestGatewayValidate_ValidRoutes(t *testing.T) {
	g := Gateway{
		Routes: []Route{
			{Pattern: "/a", Service: "a"},
			{Pattern: "/b", Service: "b"},
		},
	}
	if err := g.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestGatewayValidate_InvalidRoute(t *testing.T) {
	g := Gateway{
		Routes: []Route{
			{Pattern: "bad", Service: "a"},
		},
	}
	if err := g.Validate(); !errors.Is(err, ErrInvalidRoutePattern) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidRoutePattern)
	}
}

func TestGatewayValidate_DuplicatePattern(t *testing.T) {
	g := Gateway{
		Routes: []Route{
			{Pattern: "/a", Service: "a"},
			{Pattern: "/a", Service: "b"},
		},
	}
	if err := g.Validate(); !errors.Is(err, ErrInvalidGateway) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidGateway)
	}
}

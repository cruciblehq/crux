package containerd

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/manifest/bundle"
)

func TestBlueprintNamespace(t *testing.T) {
	c := testAgent(t)
	ns, err := c.blueprintNamespace(bundle.BlueprintID{
		Name:    "acme/shop",
		Version: "1.2.3",
	})
	if err != nil {
		t.Fatalf("blueprintNamespace() = %v", err)
	}
	if ns != "crux.acme.shop.1.2.3" {
		t.Errorf("blueprintNamespace() = %q, want %q", ns, "crux.acme.shop.1.2.3")
	}
}

func TestBlueprintNamespacePrerelease(t *testing.T) {
	c := testAgent(t)
	ns, err := c.blueprintNamespace(bundle.BlueprintID{
		Name:    "acme/api",
		Version: "1.2.3-rc.1",
	})
	if err != nil {
		t.Fatalf("blueprintNamespace() = %v", err)
	}
	if ns != "crux.acme.api.1.2.3-rc.1" {
		t.Errorf("blueprintNamespace() = %q, want %q", ns, "crux.acme.api.1.2.3-rc.1")
	}
}

func TestBlueprintNamespaceRejectsInvalidBlueprint(t *testing.T) {
	c := testAgent(t)
	_, err := c.blueprintNamespace(bundle.BlueprintID{
		Name:    "../escape",
		Version: "1.0.0",
	})
	if !errors.Is(err, bundle.ErrInvalidBlueprintID) {
		t.Errorf("blueprintNamespace() = %v, want %v", err, bundle.ErrInvalidBlueprintID)
	}
}

func TestBlueprintNamespaceRejectsLongName(t *testing.T) {
	c := testAgent(t)
	c.namespace = "a-namespace-long-enough-to-push-the-joined-name-past-the-limit"
	_, err := c.blueprintNamespace(bundle.BlueprintID{
		Name:    "acme/a123456789b123456789c123456789",
		Version: "1.0.0",
	})
	if !errors.Is(err, ErrBlueprint) {
		t.Errorf("blueprintNamespace() = %v, want %v", err, ErrBlueprint)
	}
}

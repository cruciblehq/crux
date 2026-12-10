package cli

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/manifest"
	"github.com/cruciblehq/crux/utils/crex"
)

func TestUndeployFrom(t *testing.T) {
	shop := manifest.BlueprintID{Name: "acme/shop", Version: "1.0.0"}
	blog := manifest.BlueprintID{Name: "acme/blog", Version: "1.0.0"}
	a := newFakeAgent(map[manifest.BlueprintID]bool{
		shop: true,
		blog: true,
	})
	if err := undeployFrom(context.Background(), a, "acme/shop"); err != nil {
		t.Fatal(err)
	}
	want := []string{"stop acme.shop.1.0.0", "remove acme.shop.1.0.0"}
	if !slices.Equal(a.calls, want) {
		t.Errorf("calls = %v, want %v", a.calls, want)
	}
	if _, ok := a.started[blog]; !ok {
		t.Error("acme/blog was removed, want it kept")
	}
}

func TestUndeployFrom_NotDeployed(t *testing.T) {
	err := undeployFrom(context.Background(), newFakeAgent(nil), "acme/shop")
	if !errors.Is(err, agent.ErrBlueprintNotFound) {
		t.Errorf("undeployFrom() = %v, want %v", err, agent.ErrBlueprintNotFound)
	}
	if got := crex.BlameOf(err); got != crex.BlameUser {
		t.Errorf("BlameOf() = %q, want %q", got, crex.BlameUser)
	}
}

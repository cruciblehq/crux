package control

import (
	"testing"
)

func TestCompanionCgroup(t *testing.T) {
	if got := CompanionCgroup("/crux.acme.shop.1.0.0/web/api-1/main"); got != "/crux.acme.shop.1.0.0/web/api-1/main/companion" {
		t.Errorf("CompanionCgroup() = %q, want %q", got, "/crux.acme.shop.1.0.0/web/api-1/main/companion")
	}
}

package control

import "testing"

func TestServerCgroup(t *testing.T) {
	if got := ServerCgroup("/crux.acme.shop.1.0.0/web/api-1/main"); got != "/crux.acme.shop.1.0.0/web/api-1/main/server" {
		t.Errorf("ServerCgroup() = %q, want %q", got, "/crux.acme.shop.1.0.0/web/api-1/main/server")
	}
}

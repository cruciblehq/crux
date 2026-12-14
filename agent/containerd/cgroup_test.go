package containerd

import "testing"

func TestCgroupLayout(t *testing.T) {
	slice := sliceCgroup("crux.acme.shop.1.0.0", "web")
	worker := workerCgroup(slice, "api-1", "main")
	if worker != "/crux.acme.shop.1.0.0/web/api-1/main" {
		t.Errorf("workerCgroup() = %q, want %q", worker, "/crux.acme.shop.1.0.0/web/api-1/main")
	}
	if got := containerCgroup(worker, "c1"); got != "/crux.acme.shop.1.0.0/web/api-1/main/c1" {
		t.Errorf("containerCgroup() = %q, want %q", got, "/crux.acme.shop.1.0.0/web/api-1/main/c1")
	}
}

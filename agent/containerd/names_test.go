package containerd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cruciblehq/crux/manifest"
)

func TestWriteResolvConf(t *testing.T) {
	dir := t.TempDir()
	path, err := writeResolvConf(dir)
	if err != nil {
		t.Fatalf("writeResolvConf() = %v", err)
	}
	if path != filepath.Join(dir, resolvConfName) {
		t.Errorf("path = %s, want %s", path, filepath.Join(dir, resolvConfName))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "nameserver ::1\n"; got != want {
		t.Errorf("content = %q, want %q", got, want)
	}
}

func TestWriteResolvConfMissingDir(t *testing.T) {
	_, err := writeResolvConf(filepath.Join(t.TempDir(), "missing"))
	if err == nil {
		t.Error("writeResolvConf() = nil, want an error")
	}
}

func namesBlueprint() *blueprint {
	info := endpointInfo()
	info.Services[0].Ingress = manifest.Ingress{"http": {Number: 80, Protocol: manifest.ProtocolTCP}}
	return &blueprint{
		info:      info,
		endpoints: newEndpointPerBoundPort(info, testEndpointSubnet),
	}
}

func TestWorkerNames(t *testing.T) {
	b := namesBlueprint()
	names := (&Agent{}).workerNames(b, "web")
	if len(names.Addresses) != 2 {
		t.Fatalf("names = %v, want 2", names.Addresses)
	}
	api, db := b.endpoints[0], b.endpoints[1]
	if got := names.Addresses["http.api.internal."]; got != api.addr {
		t.Errorf("http.api.internal. = %v, want %v", got, api.addr)
	}
	if got := names.Addresses["sql.db.internal."]; got != db.addr {
		t.Errorf("sql.db.internal. = %v, want %v", got, db.addr)
	}
	if err := names.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestWorkerNamesUseLocalName(t *testing.T) {
	b := namesBlueprint()
	b.info.Services[1].Bindings["store"] = b.info.Services[1].Bindings["db"]
	delete(b.info.Services[1].Bindings, "db")
	names := (&Agent{}).workerNames(b, "web")
	if got := names.Addresses["sql.store.internal."]; got != b.endpoints[1].addr {
		t.Errorf("sql.store.internal. = %v, want %v", got, b.endpoints[1].addr)
	}
	if _, ok := names.Addresses["sql.db.internal."]; ok {
		t.Error("sql.db.internal. has an address, want the binding's local name only")
	}
}

func TestWorkerNamesSkipServiceOnOtherCompute(t *testing.T) {
	b := namesBlueprint()
	b.info.Services = b.info.Services[:2]
	b.endpoints = newEndpointPerBoundPort(b.info, testEndpointSubnet)
	names := (&Agent{}).workerNames(b, "web")
	if _, ok := names.Addresses["sql.db.internal."]; ok || len(names.Addresses) != 1 {
		t.Errorf("names = %v, want only http.api.internal., since db is not on the compute", names.Addresses)
	}
}

func TestWorkerNamesNoBindings(t *testing.T) {
	names := (&Agent{}).workerNames(namesBlueprint(), "db")
	if len(names.Addresses) != 0 {
		t.Errorf("names = %v, want none", names.Addresses)
	}
}

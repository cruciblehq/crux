package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"

	"github.com/cruciblehq/crux/crux/dirs"
	"github.com/cruciblehq/crux/spec/reference"
)

func useDataDir(t *testing.T) {
	t.Helper()
	t.Cleanup(xdg.Reload)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	xdg.Reload()
	if err := os.MkdirAll(dirs.Secrets(), 0o700); err != nil {
		t.Fatal(err)
	}
}

func storeCredential(t *testing.T, name, credential string) {
	t.Helper()
	if err := os.WriteFile(registryCredentialPath(name), []byte(credential), 0o600); err != nil {
		t.Fatal(err)
	}
}

func credentialFor(t *testing.T, rc registryCredentials, url string) string {
	t.Helper()
	credential, err := rc.Credential(context.Background(), reference.MustParseRegistry(url))
	if err != nil {
		t.Fatal(err)
	}
	return credential
}

func TestRegistryCredentials(t *testing.T) {
	useDataDir(t)
	storeCredential(t, "staging", "staging-secret")
	storeCredential(t, "staging-admin", "admin-secret")
	c := &registryConfig{Registries: []registryEntry{
		{Name: "staging", URL: "https://staging.example.com"},
		{Name: "staging-admin", URL: "https://Staging.example.com:443"},
		{Name: "prod", URL: "https://prod.example.com"},
	}}

	rc, err := c.credentials("prod")
	if err != nil {
		t.Fatal(err)
	}
	if got := credentialFor(t, rc, "https://staging.example.com"); got != "staging-secret" {
		t.Errorf("credential = %q, want %q", got, "staging-secret")
	}
	// prod has no stored credential, and other.example.com is not configured.
	if got := credentialFor(t, rc, "https://prod.example.com"); got != "" {
		t.Errorf("credential = %q, want none", got)
	}
	if got := credentialFor(t, rc, "https://other.example.com"); got != "" {
		t.Errorf("credential = %q, want none", got)
	}
}

func TestRegistryCredentials_SelectedWins(t *testing.T) {
	useDataDir(t)
	storeCredential(t, "staging", "staging-secret")
	storeCredential(t, "staging-admin", "admin-secret")
	c := &registryConfig{Registries: []registryEntry{
		{Name: "staging", URL: "https://staging.example.com"},
		{Name: "staging-admin", URL: "https://staging.example.com"},
	}}

	rc, err := c.credentials("staging-admin")
	if err != nil {
		t.Fatal(err)
	}
	if got := credentialFor(t, rc, "https://staging.example.com"); got != "admin-secret" {
		t.Errorf("credential = %q, want %q", got, "admin-secret")
	}
}

func TestRegistryCredentials_ReadOnRequest(t *testing.T) {
	useDataDir(t)
	c := &registryConfig{Registries: []registryEntry{
		{Name: "staging", URL: "https://staging.example.com"},
		{Name: "broken", URL: "https://broken.example.com"},
	}}
	// A directory where the credential file should be makes it unreadable.
	if err := os.Mkdir(filepath.Join(dirs.Secrets(), registrySecretPrefix+"broken"), 0o700); err != nil {
		t.Fatal(err)
	}
	storeCredential(t, "staging", "staging-secret")

	rc, err := c.credentials("staging")
	if err != nil {
		t.Fatalf("credentials() = %v, want nil", err)
	}
	if got := credentialFor(t, rc, "https://staging.example.com"); got != "staging-secret" {
		t.Errorf("credential = %q, want %q", got, "staging-secret")
	}
	if _, err := rc.Credential(context.Background(), reference.MustParseRegistry("https://broken.example.com")); err == nil {
		t.Error("Credential() for an unreadable credential = nil, want error")
	}
}

func TestRegistryCredentials_InvalidURL(t *testing.T) {
	c := &registryConfig{
		Registries: []registryEntry{
			{Name: "bad", URL: "bad.example.com"},
		},
	}
	if _, err := c.credentials("bad"); err == nil {
		t.Error("credentials() = nil, want error")
	}
}

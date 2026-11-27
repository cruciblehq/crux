package registry

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/httpx"
)

var errUnreadable = crex.New("unreadable")

type fakeCredentials struct {
	byRegistry map[reference.Registry]string
	err        error
}

func (f fakeCredentials) Credential(_ context.Context, r reference.Registry) (string, error) {
	return f.byRegistry[r], f.err
}

func authServer(t *testing.T) (reference.Registry, *string) {
	t.Helper()
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get(httpx.HeaderAuthorization)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return reference.MustParseRegistry(srv.URL), &auth
}

func TestNewClient(t *testing.T) {
	if _, err := NewClient(reference.MustParseRegistry("https://hub.example.com"), nil, nil); err != nil {
		t.Errorf("NewClient() = %v, want nil", err)
	}
}

func TestNewClient_MissingRegistry(t *testing.T) {
	if _, err := NewClient(reference.Registry{}, nil, nil); !errors.Is(err, ErrMissingRegistry) {
		t.Errorf("NewClient() = %v, want %v", err, ErrMissingRegistry)
	}
}

func TestClient_SendsCredential(t *testing.T) {
	reg, auth := authServer(t)
	c, err := NewClient(reg, fakeCredentials{byRegistry: map[reference.Registry]string{reg: "secret"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteNamespace(context.Background(), "acme"); err != nil {
		t.Fatal(err)
	}
	if *auth != "Bearer secret" {
		t.Errorf("Authorization = %q, want %q", *auth, "Bearer secret")
	}
}

func TestClient_NoCredential(t *testing.T) {
	reg, auth := authServer(t)
	other := reference.MustParseRegistry("https://other.example.com")
	for _, creds := range []Credentials{nil, fakeCredentials{byRegistry: map[reference.Registry]string{other: "secret"}}} {
		c, err := NewClient(reg, creds, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.DeleteNamespace(context.Background(), "acme"); err != nil {
			t.Fatal(err)
		}
		if *auth != "" {
			t.Errorf("Authorization = %q, want none", *auth)
		}
	}
}

func TestClient_CredentialError(t *testing.T) {
	reg, _ := authServer(t)
	c, err := NewClient(reg, fakeCredentials{err: errUnreadable}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteNamespace(context.Background(), "acme"); !errors.Is(err, errUnreadable) {
		t.Errorf("DeleteNamespace() = %v, want %v", err, errUnreadable)
	}
}

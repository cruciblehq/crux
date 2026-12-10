package reference

import (
	"errors"
	"testing"
)

func TestParseRegistry_Canonical(t *testing.T) {
	cases := map[string]string{
		"https://hub.example.com":               "https://hub.example.com",
		"https://Hub.Example.com":               "https://hub.example.com",
		"HTTPS://hub.example.com":               "https://hub.example.com",
		"https://hub.example.com:443":           "https://hub.example.com",
		"http://hub.example.com:80":             "http://hub.example.com",
		"https://hub.example.com:8443":          "https://hub.example.com:8443",
		"http://localhost:8080/registry":        "http://localhost:8080/registry",
		"https://hub.example.com/Path":          "https://hub.example.com/Path",
		"https://[::1]:443":                     "https://[::1]",
		"https://[::1]:8443/registry":           "https://[::1]:8443/registry",
		"http://10.0.0.5:80":                    "http://10.0.0.5",
		"https://hub.example.com/a%2Fb":         "https://hub.example.com/a%2Fb",
		"https://HUB.example.com:443/registry":  "https://hub.example.com/registry",
		"http://hub.example.com:443":            "http://hub.example.com:443",
		"https://hub.example.com:80":            "https://hub.example.com:80",
		"https://hub.example.com:":              "https://hub.example.com",
		"https://xn--bcher-kva.example":         "https://xn--bcher-kva.example",
		"https://hub.example.com/v1/registry":   "https://hub.example.com/v1/registry",
		"https://127.0.0.1:443/registry/nested": "https://127.0.0.1/registry/nested",
	}
	for s, expected := range cases {
		r, err := ParseRegistry(s)
		if err != nil {
			t.Errorf("ParseRegistry(%q) = %v, want nil", s, err)
			continue
		}
		if r.String() != expected {
			t.Errorf("ParseRegistry(%q).String() = %q, want %q", s, r.String(), expected)
		}
		again, err := ParseRegistry(r.String())
		if err != nil || again != r {
			t.Errorf("ParseRegistry(%q) = %+v, %v, want %+v", r.String(), again, err, r)
		}
	}
}

func TestParseRegistry_Equal(t *testing.T) {
	a := MustParseRegistry("https://Hub.example.com:443")
	b := MustParseRegistry("https://hub.example.com")
	if a != b {
		t.Errorf("%q != %q, want equal", a, b)
	}
	if a == MustParseRegistry("http://hub.example.com") {
		t.Error("https and http registries are equal, want different")
	}
}

func TestParseRegistry_Invalid(t *testing.T) {
	for _, s := range []string{
		"",
		"hub.example.com",
		"ftp://hub.example.com",
		"https://",
		"https://:8443",
		"https://user:pass@hub.example.com",
		"https://hub.example.com?x=1",
		"https://hub.example.com?",
		"https://hub.example.com#top",
		"https://hub.example.com/",
		"https://hub.example.com/registry/",
		"https://hub example.com",
	} {
		if _, err := ParseRegistry(s); !errors.Is(err, ErrInvalidRegistry) {
			t.Errorf("ParseRegistry(%q) = %v, want %v", s, err, ErrInvalidRegistry)
		}
	}
}

func TestRegistry_Zero(t *testing.T) {
	var r Registry
	if !r.IsZero() {
		t.Error("Registry{}.IsZero() = false, want true")
	}
	if r.String() != "" {
		t.Errorf("Registry{}.String() = %q, want empty", r.String())
	}
	if MustParseRegistry("https://hub.example.com").IsZero() {
		t.Error("IsZero() = true for a parsed registry, want false")
	}
}

func TestMustParseRegistry_Panic(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected panic")
		}
	}()

	MustParseRegistry("hub.example.com")
}

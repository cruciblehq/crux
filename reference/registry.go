package reference

import (
	"fmt"
	"net"
	"net/url"
	"strings"
	"unicode"

	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/httpx"
)

// Separates a URL's scheme from the rest.
const schemeSeparator = "://"

// Port each registry scheme uses when the URL names none.
var defaultPorts = map[string]string{
	httpx.SchemeHTTPS: "443",
	httpx.SchemeHTTP:  "80",
}

// Registry URL in its canonical form.
//
// Two registries are the same when they are equal with ==, so a Registry can
// key a map. The zero value means no registry. Use [ParseRegistry] to build
// one.
type Registry struct {
	scheme string // "https" or "http".
	host   string // Lowercase host, with the port only when it's not the scheme's default.
	path   string // Path below the host, empty or starting with a slash.
}

// Parses a registry URL into its canonical form.
//
// The URL must start with https:// or http:// and must have a host. It may
// have a path, but no credentials, query, fragment, or trailing slash. The
// host is lowercased and the scheme's default port is dropped. Returns an
// error wrapping [ErrInvalidRegistry] when s is not a registry URL.
func ParseRegistry(s string) (Registry, error) {
	u, err := url.Parse(s)
	switch {
	case err != nil || strings.ContainsFunc(s, unicode.IsSpace):
		return Registry{}, crex.Newf(ErrInvalidRegistry, "registry %q is not a URL", s)
	case u.Scheme != httpx.SchemeHTTPS && u.Scheme != httpx.SchemeHTTP:
		return Registry{}, crex.Newf(ErrInvalidRegistry, "registry %q must start with %s%s or %s%s", s, httpx.SchemeHTTPS, schemeSeparator, httpx.SchemeHTTP, schemeSeparator)
	case u.Hostname() == "":
		return Registry{}, crex.Newf(ErrInvalidRegistry, "registry %q has no host", s)
	case u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		return Registry{}, crex.Newf(ErrInvalidRegistry, "registry %q must not have credentials, a query, or a fragment", s)
	case strings.HasSuffix(u.Path, "/"):
		return Registry{}, crex.Newf(ErrInvalidRegistry, "registry %q must not end with a slash", s)
	}

	host := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" && port != defaultPorts[u.Scheme] {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = fmt.Sprintf("[%s]", host)
	}
	return Registry{
		scheme: u.Scheme,
		host:   host,
		path:   u.EscapedPath(),
	}, nil
}

// Like [ParseRegistry], but panics on error.
func MustParseRegistry(s string) Registry {
	r, err := ParseRegistry(s)
	if err != nil {
		panic(err)
	}
	return r
}

// Whether r is the zero value, meaning no registry.
func (r Registry) IsZero() bool {
	return r == Registry{}
}

// Returns the canonical URL, which parses back to the same registry.
//
// Returns an empty string for the zero value.
func (r Registry) String() string {
	if r.IsZero() {
		return ""
	}
	return fmt.Sprintf("%s%s%s%s", r.scheme, schemeSeparator, r.host, r.path)
}

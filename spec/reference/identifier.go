package reference

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/httpx"
)

// Separates a URL's scheme from the rest.
const schemeSeparator = "://"

// Lowercase letters only.
var typePattern = regexp.MustCompile(`^[a-z]+$`)

// Resource identifier.
//
// An identifier locates a resource without specifying a particular version.
// Use [ParseIdentifier] to construct valid identifiers.
type Identifier struct {
	typ       string // Resource type (e.g., "widget"). Lowercase alphabetic only.
	registry  string // Registry URL (e.g., "https://hub.cruciblehq.xyz"). Empty when not specified.
	namespace string // Resource namespace. Empty when not specified.
	name      string // Resource name.
}

// Parses an identifier string.
//
// The contextType is an opaque string representing the resource type. It is
// used to set the type when the identifier string does not include one, or to
// validate it when it does. The reference package does not validate whether
// the type is known, leaving that up to the caller.
//
// The expected string format is:
//
//	[<type>] [[[registry/]namespace/]name]
//
// The type is optional and must be lowercase alphabetic. When omitted, the
// context type is used. When present, it must match the context type exactly.
//
// The resource location is a single token in one of these forms:
//   - name: just the resource name
//   - namespace/name: namespace and resource name
//   - registry/namespace/name: registry URL, namespace, and resource name
//
// The registry URL starts with https:// or http://, and may have a path of its
// own. The last two segments are always the namespace and name.
//
// When segments are omitted, the corresponding fields are left empty in the
// returned identifier. Callers are expected to apply defaults where needed.
func ParseIdentifier(s, contextType string) (*Identifier, error) {
	p := &identifierParser{
		tokens: strings.Fields(s),
	}
	return p.parse(contextType)
}

// Like [ParseIdentifier], but panics on error.
func MustParseIdentifier(s, contextType string) *Identifier {
	id, err := ParseIdentifier(s, contextType)
	if err != nil {
		panic(err)
	}
	return id
}

// Creates an identifier from its fields.
//
// The type and name are required. The registry and namespace may be empty,
// since callers apply defaults. Returns the validation error of
// [Identifier.Validate] when a field is not valid.
func NewIdentifier(typ, registry, namespace, name string) (*Identifier, error) {
	id := &Identifier{
		typ:       typ,
		registry:  registry,
		namespace: namespace,
		name:      name,
	}
	if err := id.Validate(); err != nil {
		return nil, err
	}
	return id, nil
}

// Validates the identifier's fields.
//
// The type and name are required. The registry and namespace may be empty,
// since callers apply defaults, but must be valid when set.
func (id *Identifier) Validate() error {
	if err := validateType(id.typ); err != nil {
		return crex.Wrap(ErrInvalidIdentifier, err)
	}
	if id.registry != "" {
		if err := ValidateRegistry(id.registry); err != nil {
			return crex.Wrap(ErrInvalidIdentifier, err)
		}
	}
	if id.namespace != "" {
		if err := validateNamespace(id.namespace); err != nil {
			return crex.Wrap(ErrInvalidIdentifier, err)
		}
	}
	if err := validateName(id.name); err != nil {
		return crex.Wrap(ErrInvalidIdentifier, err)
	}
	return nil
}

// Checks that typ contains only lowercase letters.
func validateType(typ string) error {
	if !typePattern.MatchString(typ) {
		return crex.Newf(ErrInvalidType, "resource type %q must contain only lowercase letters", typ)
	}
	return nil
}

// Checks that registry is an HTTPS or HTTP URL with a host.
//
// The scheme is always written out, so plain HTTP is never chosen without
// asking for it. The URL may have a path, but no credentials, query, fragment
// or trailing slash.
func ValidateRegistry(registry string) error {
	u, err := url.Parse(registry)
	switch {
	case err != nil || strings.ContainsFunc(registry, unicode.IsSpace):
		return crex.Newf(ErrInvalidRegistry, "registry %q is not a URL", registry)
	case u.Scheme != httpx.SchemeHTTPS && u.Scheme != httpx.SchemeHTTP:
		return crex.Newf(ErrInvalidRegistry, "registry %q must start with %s%s or %s%s", registry, httpx.SchemeHTTPS, schemeSeparator, httpx.SchemeHTTP, schemeSeparator)
	case u.Host == "":
		return crex.Newf(ErrInvalidRegistry, "registry %q has no host", registry)
	case u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		return crex.Newf(ErrInvalidRegistry, "registry %q must not have credentials, a query, or a fragment", registry)
	case strings.HasSuffix(u.Path, "/"):
		return crex.Newf(ErrInvalidRegistry, "registry %q must not end with a slash", registry)
	}
	return nil
}

// Checks that namespace is a label.
func validateNamespace(namespace string) error {
	if !IsLabel(namespace) {
		return crex.Newf(ErrInvalidNamespace, "namespace %q must be %s", namespace, LabelRule)
	}
	return nil
}

// Checks that name is a label.
func validateName(name string) error {
	if !IsLabel(name) {
		return crex.Newf(ErrInvalidName, "resource name %q must be %s", name, LabelRule)
	}
	return nil
}

// Returns a copy of this identifier with defaults applied for any empty fields.
//
// If the registry is empty and defaultRegistry is non-empty, the registry is
// set. If the namespace is empty and defaultNamespace is non-empty, the
// namespace is set. Fields that are already populated are never overwritten.
func (id *Identifier) WithDefaults(defaultRegistry, defaultNamespace string) *Identifier {
	clone := *id
	if clone.registry == "" && defaultRegistry != "" {
		clone.registry = defaultRegistry
	}
	if clone.namespace == "" && defaultNamespace != "" {
		clone.namespace = defaultNamespace
	}
	return &clone
}

// Resource type (e.g., "widget"). Lowercase alphabetic only.
func (id *Identifier) Type() string {
	return id.typ
}

// Registry URL. Empty when not specified in the parsed string.
func (id *Identifier) Registry() string {
	return id.registry
}

// Namespace segment. Empty when not specified in the parsed string.
func (id *Identifier) Namespace() string {
	return id.namespace
}

// Resource name.
func (id *Identifier) Name() string {
	return id.name
}

// Returns the path component.
//
// If both namespace and name are set, returns namespace/name. Otherwise
// returns just the name.
func (id *Identifier) Path() string {
	if id.namespace == "" {
		return id.name
	}
	return fmt.Sprintf("%s/%s", id.namespace, id.name)
}

// Returns the identifier's location, which parses back to the same identifier
// given its type as the context type.
//
// Registry and namespace are included only when set.
func (id *Identifier) String() string {
	if id.registry != "" {
		return fmt.Sprintf("%s/%s", id.registry, id.Path())
	}
	return id.Path()
}

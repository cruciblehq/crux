package reference

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/cruciblehq/utils-go/crex"
)

// Lowercase letters only.
var typePattern = regexp.MustCompile(`^[a-z]+$`)

// Resource identifier.
//
// An identifier locates a resource without specifying a particular version.
// It names either a resource in a registry, by registry, namespace, and name,
// or a local package archive file that holds the resource. Use [ParseIdentifier]
// to construct valid identifiers.
type Identifier struct {
	typ       string   // Resource type (e.g., "widget"). Lowercase alphabetic only.
	registry  Registry // Registry (e.g., "https://hub.cruciblehq.xyz"). Zero when not specified.
	namespace string   // Resource namespace. Empty when not specified.
	name      string   // Resource name. Empty for a local file.
	file      string   // Path of the local package archive. Empty for a resource in a registry.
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
//	[<type>] <location>
//
// The type is optional and must be lowercase alphabetic. When omitted, the
// context type is used. When present, it must match the context type exactly.
//
// The location is a single token in one of these forms:
//   - name: just the resource name
//   - namespace/name: namespace and resource name
//   - registry/namespace/name: registry URL, namespace, and resource name
//   - file:path: a local package archive that holds the resource
//
// The registry URL starts with https:// or http://, and may have a path of its
// own. The last two segments are always the namespace and name. A local file
// is a file URL, absolute ("file:///srv/api.tar.zst") or relative
// ("file:dist/api.tar.zst"), with characters such as spaces percent encoded.
// A relative path is resolved with [Identifier.Resolve].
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
// The type and name are required. The registry may be zero and the namespace
// empty, since callers apply defaults. Returns the validation error of
// [Identifier.Validate] when a field is not valid.
func NewIdentifier(typ string, registry Registry, namespace, name string) (*Identifier, error) {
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

// Creates an identifier for the resource of type typ held in the local
// package archive at path.
//
// Returns the validation error of [Identifier.Validate] when a field is not
// valid.
func NewLocalIdentifier(typ, path string) (*Identifier, error) {
	id := &Identifier{typ: typ, file: path}
	if err := id.Validate(); err != nil {
		return nil, err
	}
	return id, nil
}

// Validates the identifier's fields.
//
// The type is required. A local file identifier needs its path and nothing
// else. Otherwise the name is required, and the namespace may be empty, since
// callers apply defaults, but must be valid when set. The registry is valid
// by construction.
func (id *Identifier) Validate() error {
	if err := validateType(id.typ); err != nil {
		return crex.Wrap(ErrInvalidIdentifier, err)
	}
	if id.file != "" {
		if !id.registry.IsZero() || id.namespace != "" || id.name != "" {
			return crex.Wrap(ErrInvalidIdentifier, crex.Newf(ErrInvalidFileLocation, "local file %q must not have a registry, namespace, or name", id.file))
		}
		return nil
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
// If the registry is zero, it is set to defaultRegistry. If the namespace is
// empty and defaultNamespace is non-empty, the namespace is set. Fields that
// are already populated are never overwritten. A local file identifier is
// returned unchanged.
func (id *Identifier) WithDefaults(defaultRegistry Registry, defaultNamespace string) *Identifier {
	clone := *id
	if clone.file != "" {
		return &clone
	}
	if clone.registry.IsZero() {
		clone.registry = defaultRegistry
	}
	if clone.namespace == "" && defaultNamespace != "" {
		clone.namespace = defaultNamespace
	}
	return &clone
}

// Returns a copy of this identifier with a relative local file path resolved
// against base, the directory of the manifest that names it.
//
// An absolute path, and an identifier of a resource in a registry, are
// returned unchanged.
func (id *Identifier) Resolve(base string) *Identifier {
	clone := *id
	if clone.file != "" && !path.IsAbs(clone.file) {
		clone.file = path.Join(base, clone.file)
	}
	return &clone
}

// Whether the identifier names a local package archive rather than a
// resource in a registry.
func (id *Identifier) IsLocal() bool {
	return id.file != ""
}

// Path of the local package archive. Empty for a resource in a registry.
func (id *Identifier) LocalPath() string {
	return id.file
}

// Resource type (e.g., "widget"). Lowercase alphabetic only.
func (id *Identifier) Type() string {
	return id.typ
}

// Registry. Zero when not specified in the parsed string.
func (id *Identifier) Registry() Registry {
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
// Registry and namespace are included only when set. A local file is written
// as its file URL.
func (id *Identifier) String() string {
	if id.file != "" {
		return fileLocationURL(id.file)
	}
	if !id.registry.IsZero() {
		return fmt.Sprintf("%s/%s", id.registry, id.Path())
	}
	return id.Path()
}

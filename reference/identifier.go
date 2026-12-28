package reference

import (
	"fmt"
	"path"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// Resource identifier.
//
// An identifier locates a resource without specifying a particular version.
// It names either a resource in a registry, by registry, namespace, and name,
// or a local bundle that holds the resource. The type is not part of what
// names the resource. It is what the resource is expected to be, as the place
// that names it knows, and is empty when nothing says. Use [ParseIdentifier]
// to construct valid identifiers.
type Identifier struct {
	typ       string   // Resource type expected (e.g., "widget"). Lowercase alphabetic only; empty when any type will do.
	registry  Registry // Registry (e.g., "https://hub.cruciblehq.xyz"). Zero when not specified.
	namespace string   // Resource namespace. Empty when not specified.
	name      string   // Resource name. Empty for a local file.
	file      string   // The local bundle's path. Empty for a resource in a registry.
}

// Parses an identifier string.
//
// The contextType is an opaque string representing the resource type. It is
// used to set the type when the identifier string does not include one, or to
// validate it when it does. An empty contextType expects no type, so the
// identifier gets the type the string gives, if any. The reference package
// does not validate whether the type is known, leaving that up to the caller.
//
// The expected string format is:
//
//	[<type>] <location>
//
// The type is optional and must be lowercase alphabetic. When omitted, the
// context type is used. When present, it must match the context type exactly,
// unless the context type is empty.
//
// The location is a single token in one of these forms:
//   - name: just the resource name
//   - namespace/name: namespace and resource name
//   - registry/namespace/name: registry URL, namespace, and resource name
//   - file:path: a local bundle that holds the resource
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

// Returns an identifier from its fields.
//
// The registry may be zero and the namespace empty, since callers apply
// defaults. Fails with [ErrInvalidIdentifier] when the fields are not valid
// ([Identifier.Validate]).
func NewIdentifier(typ string, registry Registry, namespace, name string) (Identifier, error) {
	id := Identifier{
		typ:       typ,
		registry:  registry,
		namespace: namespace,
		name:      name,
	}
	if err := id.Validate(); err != nil {
		return Identifier{}, err
	}
	return id, nil
}

// Returns an identifier for the resource of type typ held in the local
// bundle at path.
//
// Fails with [ErrInvalidIdentifier] when typ or path is not valid.
func NewLocalIdentifier(typ, path string) (Identifier, error) {
	id := Identifier{
		typ:  typ,
		file: path,
	}
	if err := id.Validate(); err != nil {
		return Identifier{}, err
	}
	return id, nil
}

// Validates the identifier's fields.
//
// The type may be empty, and must be valid when set. A local file identifier
// needs its path and nothing else. Otherwise the name is required, and the
// namespace may be empty, since callers apply defaults, but must be valid when
// set. The registry is valid by construction.
func (id *Identifier) Validate() error {
	if id.typ != "" {
		if err := ValidateType(id.typ); err != nil {
			return crex.Wrap(ErrInvalidIdentifier, err)
		}
	}
	if id.file != "" {
		if !id.registry.IsZero() || id.namespace != "" || id.name != "" {
			return crex.Newf(ErrInvalidIdentifier, "local file %q must not have a registry, namespace, or name", id.file)
		}
		return nil
	}
	if id.namespace != "" {
		if err := ValidateNamespace(id.namespace); err != nil {
			return crex.Wrap(ErrInvalidIdentifier, err)
		}
	}
	if err := ValidateName(id.name); err != nil {
		return crex.Wrap(ErrInvalidIdentifier, err)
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

// Whether the identifier names a local bundle rather than a resource in a registry.
func (id *Identifier) IsLocal() bool {
	return id.file != ""
}

// The local bundle's path. Empty for a resource in a registry.
func (id *Identifier) LocalPath() string {
	return id.file
}

// Resource type expected (e.g., "widget"). Empty when any type will do.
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

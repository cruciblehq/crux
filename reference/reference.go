package reference

import (
	"strings"

	"github.com/cruciblehq/crux/utils/crex"
)

// Resource reference.
//
// A reference encapsulates all information needed to locate, identify, and
// verify a Crucible resource. It combines an [Identifier] with version
// information. A reference to a local package archive has no version, since
// the version is whatever the archive holds. References are immutable once
// created. Use [Parse] to construct valid references.
type Reference struct {
	Identifier                    // Resource identifier (registry, namespace, name, or local file).
	version    *VersionConstraint // Semantic version constraint. Nil for a local file.
	digest     *Digest            // Content digest for pinning to an exact version.
}

// Parses a reference string.
//
// The context type is required, and used to set the type when the reference
// string does not include one, or to validate the type when it does. When
// the reference string includes a type, it must match the context type. The
// expected string format is [<type>] [[[registry/]namespace/]name]
// <version-constraint> [<digest>]. The type is optional and must be lowercase
// alphabetic. When omitted, the context type is used. When present, it must
// match the context type exactly. The location is a single token, described
// in [ParseIdentifier]. When parts of it are omitted, the corresponding fields
// are empty. Callers apply defaults where needed. A version constraint is
// required, except for a local file, which takes none. The constraint may span
// multiple tokens (e.g., ">=1.0.0 <2.0.0"). The digest is optional and follows
// the format algorithm:hash (e.g., "sha256:abcd1234"). When present, it freezes
// the reference to a specific content version.
func Parse(s, contextType string) (*Reference, error) {
	p := &referenceParser{
		tokens: strings.Fields(s),
	}
	return p.parse(contextType)
}

// Creates a reference from an identifier, version constraint, and optional
// digest.
//
// Useful for programmatically building references when you already have the
// parsed components, avoiding the overhead of formatting and re-parsing a
// reference string. The version parameter is a version constraint string
// (e.g., "1.2.3", ">=1.0.0 <2.0.0"), and must be empty for a local file. The
// digest parameter is optional. When provided, the reference becomes frozen,
// pointing to an exact immutable resource version.
func New(id *Identifier, version string, digest *Digest) (*Reference, error) {
	if id == nil {
		return nil, ErrMissingIdentifier
	}

	r := &Reference{
		Identifier: *id,
		digest:     digest,
	}
	if !id.IsLocal() || version != "" {
		vc, err := ParseVersionConstraint(version)
		if err != nil {
			return nil, crex.Wrap(ErrInvalidReference, err)
		}
		r.version = vc
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return r, nil
}

// Validates the identifier, the version constraint and the digest, if any.
//
// A version constraint is required, except for a local file, which must have
// none.
func (r *Reference) Validate() error {
	if err := r.Identifier.Validate(); err != nil {
		return crex.Wrap(ErrInvalidReference, err)
	}
	switch {
	case r.IsLocal() && r.version != nil:
		return crex.Newf(ErrInvalidReference, "local file %q takes no version but has version %q", r.LocalPath(), r.version)
	case !r.IsLocal() && r.version == nil:
		return crex.Newf(ErrInvalidReference, "reference to %q has no version", r.Identifier.String())
	}
	if r.digest != nil {
		if err := r.digest.Validate(); err != nil {
			return crex.Wrap(ErrInvalidReference, err)
		}
	}
	return nil
}

// Returns a copy of this reference with defaults applied for any empty fields.
//
// If the registry is zero, it is set to defaultRegistry. If the namespace is
// empty and defaultNamespace is non-empty, the namespace is set. Fields that
// are already populated are never overwritten.
func (r *Reference) WithDefaults(defaultRegistry Registry, defaultNamespace string) *Reference {
	clone := *r
	clone.Identifier = *clone.Identifier.WithDefaults(defaultRegistry, defaultNamespace)
	return &clone
}

// Returns a copy of this reference with a relative local file path resolved
// against base, as [Identifier.Resolve] does.
func (r *Reference) Resolve(base string) *Reference {
	clone := *r
	clone.Identifier = *clone.Identifier.Resolve(base)
	return &clone
}

// Semantic version constraint.
func (r *Reference) Version() *VersionConstraint {
	return r.version
}

// Cryptographic hash for content verification. Nil if not frozen.
func (r *Reference) Digest() *Digest {
	return r.digest
}

// Whether the reference includes a digest.
//
// A frozen reference refers to an exact, immutable resource version.
func (r *Reference) IsFrozen() bool {
	return r.digest != nil
}

// Returns the reference as a string that parses back to the same reference,
// given its type as the context type.
//
// Registry and namespace appear only when set, and a local file as its file
// URL. The version and digest are appended if present.
func (r *Reference) String() string {
	if r == nil {
		return ""
	}
	var sb strings.Builder

	sb.WriteString(r.Identifier.String())

	if r.version != nil {
		sb.WriteByte(' ')
		sb.WriteString(r.version.String())
	}

	if r.IsFrozen() {
		sb.WriteByte(' ')
		sb.WriteString(r.digest.String())
	}

	return sb.String()
}

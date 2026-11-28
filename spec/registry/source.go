package registry

import (
	"context"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/spec/registry/cache"
	"github.com/cruciblehq/utils-go/crex"
)

// Represents a registry used when resolving references.
//
// When a reference string omits the registry or the namespace, the source's
// is applied by [Source.Parse] before the reference is passed to any pull or
// push operation. Each request carries the source's [Credentials] give for
// the registry it goes to.
type Source struct {
	registry         reference.Registry // Registry used when a reference names none.
	namespace        string             // Namespace used when a reference names none.
	cache            string             // Directory of the local archive cache.
	credentials      Credentials        // Supplies the credential of each registry; nil for none.
	noLocalResources bool               // Whether local resources are refused.
}

// Creates a new [Source] with the given registry, namespace, cache directory,
// and credentials.
//
// The registry, namespace, and cache directory are required. credentials may
// be nil, and then no credential is sent. Returns an error wrapping
// [ErrMissingOption] if a required parameter is zero or empty.
func NewSource(registry reference.Registry, namespace, cacheDir string, credentials Credentials) (Source, error) {
	if registry.IsZero() {
		return Source{}, crex.ProgrammingError("missing registry", "a registry is required").
			Cause(crex.Wrap(ErrMissingOption, ErrMissingRegistry)).
			Err()
	}
	if namespace == "" {
		return Source{}, crex.ProgrammingError("missing namespace", "a namespace is required").
			Cause(crex.Wrap(ErrMissingOption, ErrMissingNamespace)).
			Err()
	}
	if cacheDir == "" {
		return Source{}, crex.ProgrammingError("missing cache directory", "a cache directory is required").
			Cause(crex.Wrap(ErrMissingOption, ErrMissingCache)).
			Err()
	}
	return Source{registry: registry, namespace: namespace, cache: cacheDir, credentials: credentials}, nil
}

// Registry used when a reference names none.
func (s Source) Registry() reference.Registry {
	return s.registry
}

// Returns a copy of the source that refuses local resources.
//
// A local resource is read from a file on this machine, so a source that
// serves requests it does not fully trust refuses them ([Source.Admit]).
func (s Source) WithoutLocalResources() Source {
	s.noLocalResources = true
	return s
}

// Returns an error wrapping [ErrLocalResource] when the source refuses ref
// because it is a local resource.
func (s Source) Admit(ref *reference.Reference) error {
	if s.noLocalResources && ref.IsLocal() {
		return crex.Newf(ErrLocalResource, "%q is a local resource, which this source refuses", ref)
	}
	return nil
}

// Parses a resource reference string for the given type.
//
// Applies the source's registry and namespace when those components are
// absent from the reference string.
func (s Source) Parse(resourceType, ref string) (*reference.Reference, error) {
	parsed, err := reference.Parse(ref, resourceType)
	if err != nil {
		return nil, err
	}
	return parsed.WithDefaults(s.registry, s.namespace), nil
}

// Pulls a resource and extracts it locally, as [Pull] does.
//
// The source's registry and namespace apply when ref names none, as with
// [Source.Parse]. A resource in a registry is pulled through a client that
// carries the registry's credential, if any. A local package archive is
// copied into the cache without a client, unless the source refuses local
// resources ([Source.Admit]).
func (s Source) Pull(ctx context.Context, ref *reference.Reference) (*PullResult, error) {
	if err := s.Admit(ref); err != nil {
		return nil, err
	}
	ref = ref.WithDefaults(s.registry, s.namespace)

	localCache, err := cache.Open(s.cache)
	if err != nil {
		return nil, crex.Wrap(ErrCacheOperation, err)
	}
	defer localCache.Close()

	var client *Client
	if !ref.IsLocal() {
		if client, err = NewClient(ref.Registry(), s.credentials, nil); err != nil {
			return nil, err
		}
	}
	return Pull(ctx, client, localCache, ref)
}

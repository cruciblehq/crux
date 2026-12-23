package registry

import (
	"context"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/registry/cache"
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
	cache            string             // The local bundle cache's directory.
	credentials      Credentials        // Supplies each registry's credential; nil for none.
	noLocalResources bool               // Whether local resources are refused.
}

// Returns a new [Source] with the given registry, namespace, cache directory,
// and credentials.
//
// credentials may be nil, and then no credential is sent. Fails with
// [ErrMissingRegistry], [ErrMissingNamespace], or [ErrMissingCache] when
// registry, namespace, or cacheDir is missing.
func NewSource(registry reference.Registry, namespace, cacheDir string, credentials Credentials) (Source, error) {
	s := Source{
		registry:    registry,
		namespace:   namespace,
		cache:       cacheDir,
		credentials: credentials,
	}
	if err := s.Validate(); err != nil {
		return Source{}, err
	}
	return s, nil
}

// Fails with [ErrMissingRegistry], [ErrMissingNamespace], or [ErrMissingCache]
// when the source lacks its registry, namespace, or cache directory. A missing
// one is a defect of whoever built the source.
func (s Source) Validate() error {
	if s.registry.IsZero() {
		return crex.Developerf(ErrMissingRegistry, "no registry was given")
	}
	if s.namespace == "" {
		return crex.Developerf(ErrMissingNamespace, "no default namespace was given")
	}
	if s.cache == "" {
		return crex.Developerf(ErrMissingCache, "no cache directory was given")
	}
	return nil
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

// Fails with [ErrUnsupportedLocalResource] when the source
// refuses ref because it is a local resource.
func (s Source) Admit(ref *reference.Reference) error {
	if s.noLocalResources && ref.IsLocal() {
		return crex.Newf(ErrUnsupportedLocalResource, "%q is a local resource, which this source refuses", ref)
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
// carries the registry's credential, if any. A local bundle is copied into
// the cache without a client, unless the source refuses local resources
// ([Source.Admit]).
func (s Source) Pull(ctx context.Context, ref *reference.Reference) (*PullResult, error) {
	if err := s.Admit(ref); err != nil {
		return nil, err
	}
	ref = ref.WithDefaults(s.registry, s.namespace)

	localCache, err := cache.Open(s.cache)
	if err != nil {
		return nil, err
	}
	defer localCache.Close()

	var client *Client
	if !ref.IsLocal() {
		client, err = NewClient(ref.Registry(), s.credentials, nil)
		if err != nil {
			return nil, err
		}
	}
	return Pull(ctx, client, localCache, ref)
}

// Reads the registry's information about the resource ref names.
//
// The source's registry and namespace apply when ref names none, as with
// [Source.Parse]. The request goes through a client that carries the registry's
// credential, if any. A local bundle is in no registry, so a local ref fails
// with [ErrUnsupportedLocalResource].
func (s Source) ReadResource(ctx context.Context, ref *reference.Reference) (*Resource, error) {
	if ref.IsLocal() {
		return nil, crex.Newf(ErrUnsupportedLocalResource, "%q is a local resource, which is in no registry", ref)
	}
	ref = ref.WithDefaults(s.registry, s.namespace)
	client, err := NewClient(ref.Registry(), s.credentials, nil)
	if err != nil {
		return nil, err
	}
	return client.ReadResource(ctx, ref.Namespace(), ref.Name())
}

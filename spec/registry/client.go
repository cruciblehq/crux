package registry

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/utils-go/codec"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/httpx"
)

// HTTP client for interacting with the registry.
//
// Implements the [Registry] interface over HTTP, providing a remote client
// for registry operations. Handles request serialization, response parsing,
// and error handling according to the registry API conventions.
type Client struct {
	registry    reference.Registry // Registry the requests go to.
	credentials Credentials        // Supplies the bearer token sent to the registry; nil for none.
	httpClient  *http.Client       // HTTP client used to execute requests.
}

// Creates a new registry client.
//
// Each request carries the credential credentials gives for registry, as a
// bearer token. credentials may be nil, and then no credential is sent.
// http.DefaultClient is used if httpClient is nil. Returns an error wrapping
// [ErrMissingRegistry] when registry is zero.
func NewClient(registry reference.Registry, credentials Credentials, httpClient *http.Client) (*Client, error) {
	if registry.IsZero() {
		return nil, crex.ProgrammingError("missing registry", "a registry is required").
			Cause(ErrMissingRegistry).
			Err()
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{registry: registry, credentials: credentials, httpClient: httpClient}, nil
}

// Creates a new namespace.
func (c *Client) CreateNamespace(ctx context.Context, info NamespaceInfo) (*Namespace, error) {
	body, err := codec.Encode(info, BodyFormat)
	if err != nil {
		return nil, crex.Wrap(ErrRequestEncode, err)
	}

	req, err := c.newRequest(ctx, http.MethodPost, NamespaceListPath(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderContentType, MediaTypeNamespaceInfo.With(BodyFormat))
	req.Header.Set(httpx.HeaderAccept, MediaTypeNamespace.With(BodyFormat))

	var ns Namespace
	if err := c.do(req, &ns); err != nil {
		return nil, err
	}
	return &ns, nil
}

// Retrieves namespace metadata and resource summaries.
func (c *Client) ReadNamespace(ctx context.Context, namespace string) (*Namespace, error) {
	req, err := c.newRequest(ctx, http.MethodGet, NamespacePath(namespace), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeNamespace.With(BodyFormat))

	var ns Namespace
	if err := c.do(req, &ns); err != nil {
		return nil, err
	}
	return &ns, nil
}

// Updates mutable namespace metadata.
func (c *Client) UpdateNamespace(ctx context.Context, namespace string, info NamespaceInfo) (*Namespace, error) {
	body, err := codec.Encode(info, BodyFormat)
	if err != nil {
		return nil, crex.Wrap(ErrRequestEncode, err)
	}

	req, err := c.newRequest(ctx, http.MethodPut, NamespacePath(namespace), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderContentType, MediaTypeNamespaceInfo.With(BodyFormat))
	req.Header.Set(httpx.HeaderAccept, MediaTypeNamespace.With(BodyFormat))

	var ns Namespace
	if err := c.do(req, &ns); err != nil {
		return nil, err
	}
	return &ns, nil
}

// Permanently deletes a namespace.
func (c *Client) DeleteNamespace(ctx context.Context, namespace string) error {
	req, err := c.newRequest(ctx, http.MethodDelete, NamespacePath(namespace), nil)
	if err != nil {
		return err
	}
	return c.do(req, nil)
}

// Lists all namespaces.
func (c *Client) ListNamespaces(ctx context.Context) (*NamespaceList, error) {
	req, err := c.newRequest(ctx, http.MethodGet, NamespaceListPath(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeNamespaceList.With(BodyFormat))

	var list NamespaceList
	if err := c.do(req, &list); err != nil {
		return nil, err
	}
	return &list, nil
}

// Creates a new resource in the specified namespace.
func (c *Client) CreateResource(ctx context.Context, namespace string, info ResourceInfo) (*Resource, error) {
	body, err := codec.Encode(info, BodyFormat)
	if err != nil {
		return nil, crex.Wrap(ErrRequestEncode, err)
	}

	req, err := c.newRequest(ctx, http.MethodPost, ResourceListPath(namespace), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderContentType, MediaTypeResourceInfo.With(BodyFormat))
	req.Header.Set(httpx.HeaderAccept, MediaTypeResource.With(BodyFormat))

	var resource Resource
	if err := c.do(req, &resource); err != nil {
		return nil, err
	}
	return &resource, nil
}

// Retrieves resource metadata with version summaries.
func (c *Client) ReadResource(ctx context.Context, namespace, resource string) (*Resource, error) {
	req, err := c.newRequest(ctx, http.MethodGet, ResourcePath(namespace, resource), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeResource.With(BodyFormat))

	var res Resource
	if err := c.do(req, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Updates mutable resource metadata.
func (c *Client) UpdateResource(ctx context.Context, namespace, resource string, info ResourceInfo) (*Resource, error) {
	body, err := codec.Encode(info, BodyFormat)
	if err != nil {
		return nil, crex.Wrap(ErrRequestEncode, err)
	}

	req, err := c.newRequest(ctx, http.MethodPut, ResourcePath(namespace, resource), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderContentType, MediaTypeResourceInfo.With(BodyFormat))
	req.Header.Set(httpx.HeaderAccept, MediaTypeResource.With(BodyFormat))

	var res Resource
	if err := c.do(req, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Permanently deletes a resource.
func (c *Client) DeleteResource(ctx context.Context, namespace, resource string) error {
	req, err := c.newRequest(ctx, http.MethodDelete, ResourcePath(namespace, resource), nil)
	if err != nil {
		return err
	}
	return c.do(req, nil)
}

// Lists all resources in a namespace.
func (c *Client) ListResources(ctx context.Context, namespace string) (*ResourceList, error) {
	req, err := c.newRequest(ctx, http.MethodGet, ResourceListPath(namespace), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeResourceList.With(BodyFormat))

	var list ResourceList
	if err := c.do(req, &list); err != nil {
		return nil, err
	}
	return &list, nil
}

// Creates a new version for a resource.
func (c *Client) CreateVersion(ctx context.Context, namespace, resource string, info VersionInfo) (*Version, error) {
	body, err := codec.Encode(info, BodyFormat)
	if err != nil {
		return nil, crex.Wrap(ErrRequestEncode, err)
	}

	req, err := c.newRequest(ctx, http.MethodPost, VersionListPath(namespace, resource), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderContentType, MediaTypeVersionInfo.With(BodyFormat))
	req.Header.Set(httpx.HeaderAccept, MediaTypeVersion.With(BodyFormat))

	var version Version
	if err := c.do(req, &version); err != nil {
		return nil, err
	}
	return &version, nil
}

// Retrieves version metadata with archive details.
func (c *Client) ReadVersion(ctx context.Context, namespace, resource, version string) (*Version, error) {
	req, err := c.newRequest(ctx, http.MethodGet, VersionPath(namespace, resource, version), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeVersion.With(BodyFormat))

	var ver Version
	if err := c.do(req, &ver); err != nil {
		return nil, err
	}
	return &ver, nil
}

// Updates mutable version metadata.
func (c *Client) UpdateVersion(ctx context.Context, namespace, resource, version string, info VersionInfo) (*Version, error) {
	body, err := codec.Encode(info, BodyFormat)
	if err != nil {
		return nil, crex.Wrap(ErrRequestEncode, err)
	}

	req, err := c.newRequest(ctx, http.MethodPut, VersionPath(namespace, resource, version), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderContentType, MediaTypeVersionInfo.With(BodyFormat))
	req.Header.Set(httpx.HeaderAccept, MediaTypeVersion.With(BodyFormat))

	var ver Version
	if err := c.do(req, &ver); err != nil {
		return nil, err
	}
	return &ver, nil
}

// Permanently deletes a version.
func (c *Client) DeleteVersion(ctx context.Context, namespace, resource, version string) error {
	req, err := c.newRequest(ctx, http.MethodDelete, VersionPath(namespace, resource, version), nil)
	if err != nil {
		return err
	}
	return c.do(req, nil)
}

// Lists all versions for a resource.
func (c *Client) ListVersions(ctx context.Context, namespace, resource string) (*VersionList, error) {
	req, err := c.newRequest(ctx, http.MethodGet, VersionListPath(namespace, resource), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeVersionList.With(BodyFormat))

	var list VersionList
	if err := c.do(req, &list); err != nil {
		return nil, err
	}
	return &list, nil
}

// Uploads a version archive.
func (c *Client) UploadArchive(ctx context.Context, namespace, resource, version string, archive io.Reader) (*Version, error) {
	req, err := c.newRequest(ctx, http.MethodPut, ArchivePath(namespace, resource, version), io.NopCloser(archive))
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderContentType, MediaTypeArchive.String())
	req.Header.Set(httpx.HeaderAccept, MediaTypeVersion.With(BodyFormat))

	var ver Version
	if err := c.do(req, &ver); err != nil {
		return nil, err
	}
	return &ver, nil
}

// Downloads a version archive.
func (c *Client) DownloadArchive(ctx context.Context, namespace, resource, version string) (io.ReadCloser, error) {
	req, err := c.newRequest(ctx, http.MethodGet, ArchivePath(namespace, resource, version), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeArchive.String())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, crex.SystemError("cannot reach registry", "the request to the registry failed").
			Cause(crex.Wrap(ErrHTTPExecute, err)).
			Err()
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		regErr, err := decodeRegistryError(resp)
		if err != nil {
			return nil, crex.SystemErrorf("registry request failed", "the server returned status %d (%s)", resp.StatusCode, resp.Status).
				Cause(ErrHTTPStatus).
				Err()
		}
		return nil, regErr
	}

	return resp.Body, nil
}

// Creates an HTTP request with the given method, path, and body, and attaches
// the registry's credential if available.
func (c *Client) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := httpx.NewRequest(ctx, method, c.registry.String(), path, nil, body)
	if err != nil {
		return nil, crex.Wrap(ErrHTTPRequest, err)
	}
	if c.credentials == nil {
		return req, nil
	}
	credential, err := c.credentials.Credential(ctx, c.registry)
	if err != nil {
		return nil, err
	}
	if credential != "" {
		req.Header.Set(httpx.HeaderAuthorization, fmt.Sprintf("%s %s", httpx.AuthSchemeBearer, credential))
	}
	return req, nil
}

// Executes an HTTP request and decodes the response body into result.
//
// A response outside the 2xx range carries an [Error], which is returned as
// is. If that error cannot be decoded, a system error is returned instead.
// result may be nil when no body is expected.
func (c *Client) do(req *http.Request, result any) error {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return crex.SystemError("cannot reach registry", "the request to the registry failed").
			Cause(crex.Wrap(ErrHTTPExecute, err)).
			Err()
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		regErr, err := decodeRegistryError(resp)
		if err != nil {
			return crex.SystemErrorf("registry request failed", "the server returned status %d (%s)", resp.StatusCode, resp.Status).
				Cause(ErrHTTPStatus).
				Err()
		}
		return regErr
	}

	if result != nil {
		data, err := io.ReadAll(resp.Body)
		if err == nil {
			err = codec.Decode(data, result, BodyFormat)
		}
		if err != nil {
			return crex.SystemError("cannot read registry response", "the registry returned an unreadable response").
				Cause(crex.Wrap(ErrResponseDecode, err)).
				Err()
		}
	}

	return nil
}

// Decodes the registry error carried by a failed response.
//
// Reads at most [httpx.MaxErrorPayload] bytes of the body.
func decodeRegistryError(resp *http.Response) (*Error, error) {
	data, err := io.ReadAll(io.LimitReader(resp.Body, httpx.MaxErrorPayload))
	if err != nil {
		return nil, err
	}
	var regErr Error
	if err := codec.Decode(data, &regErr, BodyFormat); err != nil {
		return nil, err
	}
	return &regErr, nil
}

package registry

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/cruciblehq/crux/spec/reference"
	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/httpx"
)

// Description of a failure to read what the registry answered.
const descReadAnswer = "cannot read the answer of the registry"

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
// http.DefaultClient is used if httpClient is nil. A zero registry is a defect
// of the caller, and fails with [ErrMissingRegistry].
func NewClient(registry reference.Registry, credentials Credentials, httpClient *http.Client) (*Client, error) {
	if registry.IsZero() {
		return nil, crex.Developerf(ErrMissingRegistry, "no registry was given")
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{
		registry:    registry,
		credentials: credentials,
		httpClient:  httpClient,
	}, nil
}

// Creates namespace.
func (c *Client) CreateNamespace(ctx context.Context, namespace string, info NamespaceInfo) (*Namespace, error) {
	body, err := encodeBody(info)
	if err != nil {
		return nil, err
	}

	req, err := c.newRequest(ctx, http.MethodPut, NamespacePath(namespace), nil, body)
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

// Reads namespace metadata.
func (c *Client) ReadNamespace(ctx context.Context, namespace string) (*Namespace, error) {
	req, err := c.newRequest(ctx, http.MethodGet, NamespacePath(namespace), nil, nil)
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

// Changes the description of a namespace.
func (c *Client) UpdateNamespace(ctx context.Context, namespace string, update NamespaceUpdate) (*Namespace, error) {
	body, err := encodeBody(update)
	if err != nil {
		return nil, err
	}

	req, err := c.newRequest(ctx, http.MethodPatch, NamespacePath(namespace), nil, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderContentType, MediaTypeNamespaceUpdate.With(BodyFormat))
	req.Header.Set(httpx.HeaderAccept, MediaTypeNamespace.With(BodyFormat))

	var ns Namespace
	if err := c.do(req, &ns); err != nil {
		return nil, err
	}
	return &ns, nil
}

// Permanently removes a namespace.
func (c *Client) RemoveNamespace(ctx context.Context, namespace string) error {
	req, err := c.newRequest(ctx, http.MethodDelete, NamespacePath(namespace), nil, nil)
	if err != nil {
		return err
	}
	return c.do(req, nil)
}

// Lists one page of namespaces.
func (c *Client) ListNamespaces(ctx context.Context, page Page) (*NamespaceList, error) {
	req, err := c.newRequest(ctx, http.MethodGet, NamespaceListPath(), page.query(), nil)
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

// Creates resource in namespace.
func (c *Client) CreateResource(ctx context.Context, namespace, resource string, info ResourceInfo) (*Resource, error) {
	body, err := encodeBody(info)
	if err != nil {
		return nil, err
	}

	req, err := c.newRequest(ctx, http.MethodPut, ResourcePath(namespace, resource), nil, body)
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

// Reads resource metadata.
func (c *Client) ReadResource(ctx context.Context, namespace, resource string) (*Resource, error) {
	req, err := c.newRequest(ctx, http.MethodGet, ResourcePath(namespace, resource), nil, nil)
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

// Changes the description of a resource.
func (c *Client) UpdateResource(ctx context.Context, namespace, resource string, update ResourceUpdate) (*Resource, error) {
	body, err := encodeBody(update)
	if err != nil {
		return nil, err
	}

	req, err := c.newRequest(ctx, http.MethodPatch, ResourcePath(namespace, resource), nil, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderContentType, MediaTypeResourceUpdate.With(BodyFormat))
	req.Header.Set(httpx.HeaderAccept, MediaTypeResource.With(BodyFormat))

	var res Resource
	if err := c.do(req, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Permanently removes a resource.
func (c *Client) RemoveResource(ctx context.Context, namespace, resource string) error {
	req, err := c.newRequest(ctx, http.MethodDelete, ResourcePath(namespace, resource), nil, nil)
	if err != nil {
		return err
	}
	return c.do(req, nil)
}

// Lists one page of the resources in a namespace.
func (c *Client) ListResources(ctx context.Context, namespace string, page Page) (*ResourceList, error) {
	req, err := c.newRequest(ctx, http.MethodGet, ResourceListPath(namespace), page.query(), nil)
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

// Reads release metadata with archive details.
func (c *Client) ReadRelease(ctx context.Context, namespace, resource, version string) (*Release, error) {
	req, err := c.newRequest(ctx, http.MethodGet, ReleasePath(namespace, resource, version), nil, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeRelease.With(BodyFormat))

	var rel Release
	if err := c.do(req, &rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

// Makes a private release public.
func (c *Client) MakeReleasePublic(ctx context.Context, namespace, resource, version string) (*Release, error) {
	req, err := c.newRequest(ctx, http.MethodPut, ReleasePublicPath(namespace, resource, version), nil, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeRelease.With(BodyFormat))

	var rel Release
	if err := c.do(req, &rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

// Permanently removes a release.
func (c *Client) RemoveRelease(ctx context.Context, namespace, resource, version string) error {
	req, err := c.newRequest(ctx, http.MethodDelete, ReleasePath(namespace, resource, version), nil, nil)
	if err != nil {
		return err
	}
	return c.do(req, nil)
}

// Lists one page of the releases of a resource.
func (c *Client) ListReleases(ctx context.Context, namespace, resource string, page Page) (*ReleaseList, error) {
	req, err := c.newRequest(ctx, http.MethodGet, ReleaseListPath(namespace, resource), page.query(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeReleaseList.With(BodyFormat))

	var list ReleaseList
	if err := c.do(req, &list); err != nil {
		return nil, err
	}
	return &list, nil
}

// Creates the release at version from info and its archive.
//
// The body is multipart, with info as the message part and the archive as the
// data part. It is streamed, so the archive is not held in memory.
func (c *Client) CreateRelease(ctx context.Context, namespace, resource, version string, info ReleaseInfo, archive io.Reader) (*Release, error) {
	body, pw := io.Pipe()
	defer body.Close() // Stops the writer if the request ends before reading the body.
	mw := httpx.NewMultipartWriter(pw, MediaTypeReleaseInfo, BodyFormat)
	go func() {
		pw.CloseWithError(mw.Write(info, MediaTypeArchive, archive))
	}()

	req, err := c.newRequest(ctx, http.MethodPut, ReleasePath(namespace, resource, version), nil, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderContentType, mw.ContentType())
	req.Header.Set(httpx.HeaderAccept, MediaTypeRelease.With(BodyFormat))

	var rel Release
	if err := c.do(req, &rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

// Downloads the archive of a release.
func (c *Client) DownloadArchive(ctx context.Context, namespace, resource, version string) (io.ReadCloser, error) {
	req, err := c.newRequest(ctx, http.MethodGet, ArchivePath(namespace, resource, version), nil, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeArchive.String())

	resp, err := c.send(req)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// Encodes v as a request body in [BodyFormat].
//
// A body that does not encode is a defect, since v is one of the types of the
// protocol.
func encodeBody(v any) (io.Reader, error) {
	data, err := codec.Encode(v, BodyFormat)
	if err != nil {
		return nil, crex.From(err).
			Description("cannot encode the request").
			Blame(crex.BlameDeveloper).
			Err()
	}
	return bytes.NewReader(data), nil
}

// Creates an HTTP request with the given method, path, query, and body, and
// attaches the registry's credential if available. query may be nil.
func (c *Client) newRequest(ctx context.Context, method, path string, query url.Values, body io.Reader) (*http.Request, error) {
	req, err := httpx.NewRequest(ctx, method, c.registry.String(), path, query, body)
	if err != nil {
		return nil, err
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

// Sends an HTTP request and returns the response when its status is in the
// 2xx range.
//
// A response outside the 2xx range carries an [Error], which the returned
// error wraps ([remoteError]). When that error cannot be decoded, the returned
// error wraps [ErrInvalidError]. The caller closes the body of the returned
// response.
func (c *Client) send(req *http.Request) (*http.Response, error) {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Description("cannot reach the registry").
			Detail("registry", c.registry.String()).
			Err()
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}

	defer resp.Body.Close()
	return nil, decodeRegistryError(resp)
}

// Sends an HTTP request and decodes the response body into result.
//
// Fails as [Client.send] does. An answer that does not decode is the fault of
// the registry. result may be nil when no body is expected.
func (c *Client) do(req *http.Request, result any) error {
	resp, err := c.send(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if result == nil {
		return nil
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descReadAnswer).
			Err()
	}
	if err := codec.Decode(data, result, BodyFormat); err != nil {
		return crex.From(err).
			Description(descReadAnswer).
			Reason("the answer does not decode").
			Blame(crex.BlameSystem).
			Err()
	}
	return nil
}

// Returns the error carried by a failed response.
//
// Reads at most [httpx.MaxErrorPayload] bytes of the body. A body that does not
// decode as an [Error] is the fault of the registry, and wraps
// [ErrInvalidError].
func decodeRegistryError(resp *http.Response) error {
	data, err := io.ReadAll(io.LimitReader(resp.Body, httpx.MaxErrorPayload))
	if err != nil {
		return crex.From(crex.Explain(err)).
			Description(descReadAnswer).
			Err()
	}
	var regErr Error
	if err := codec.Decode(data, &regErr, BodyFormat); err != nil {
		return crex.From(err).
			Is(ErrInvalidError).
			Description(descReadAnswer).
			Reason("the body of the answer with status %d does not decode", crex.Safe(resp.StatusCode)).
			Blame(crex.BlameSystem).
			Err()
	}
	return remoteError(&regErr)
}

// Wraps e, the error the registry answered with.
//
// The message of e becomes the reason, and the returned error is public, since
// the registry wrote the message for its client. An internal error of the
// registry blames the system. The returned error keeps the identifier of the
// request, which finds the failure in the logs of the registry, and keeps e in
// the chain, so callers can tell failures apart by its code.
func remoteError(e *Error) error {
	b := crex.From(e).Public()
	if e.Message != "" {
		b.Reason("%s", e.Message)
	} else {
		b.Reason("the registry refused the request with code %s", crex.Safe(e.Code))
	}
	if e.Code == ErrorCodeInternalError {
		b.Blame(crex.BlameSystem)
	}
	if e.RequestID != "" {
		b.Detail(httpx.RequestIDKey, crex.Safe(e.RequestID))
	}
	return b.Err()
}

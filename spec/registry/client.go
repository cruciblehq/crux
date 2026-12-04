package registry

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/cruciblehq/spec/reference"
	"github.com/cruciblehq/utils-go/codec"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/httpx"
)

const descRegistryRequest = "registry request failed"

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
	if err := c.do(req, namespaceSubject(namespace), "", &ns); err != nil {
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
	if err := c.do(req, namespaceSubject(namespace), "", &ns); err != nil {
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
	if err := c.do(req, namespaceSubject(namespace), "", &ns); err != nil {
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
	return c.do(req, namespaceSubject(namespace), "", nil)
}

// Lists one page of namespaces.
func (c *Client) ListNamespaces(ctx context.Context, page Page) (*NamespaceList, error) {
	req, err := c.newRequest(ctx, http.MethodGet, NamespaceListPath(), page.query(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeNamespaceList.With(BodyFormat))

	var list NamespaceList
	if err := c.do(req, "the namespace list", "", &list); err != nil {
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
	if err := c.do(req, resourceSubject(namespace, resource), namespaceSubject(namespace), &res); err != nil {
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
	if err := c.do(req, resourceSubject(namespace, resource), "", &res); err != nil {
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
	if err := c.do(req, resourceSubject(namespace, resource), "", &res); err != nil {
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
	return c.do(req, resourceSubject(namespace, resource), "", nil)
}

// Lists one page of the resources in a namespace.
func (c *Client) ListResources(ctx context.Context, namespace string, page Page) (*ResourceList, error) {
	req, err := c.newRequest(ctx, http.MethodGet, ResourceListPath(namespace), page.query(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeResourceList.With(BodyFormat))

	var list ResourceList
	if err := c.do(req, fmt.Sprintf("the resources of %s", namespaceSubject(namespace)), namespaceSubject(namespace), &list); err != nil {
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
	if err := c.do(req, releaseSubject(namespace, resource, version), "", &rel); err != nil {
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
	if err := c.do(req, releaseSubject(namespace, resource, version), "", &rel); err != nil {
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
	return c.do(req, releaseSubject(namespace, resource, version), "", nil)
}

// Lists one page of the releases of a resource.
func (c *Client) ListReleases(ctx context.Context, namespace, resource string, page Page) (*ReleaseList, error) {
	req, err := c.newRequest(ctx, http.MethodGet, ReleaseListPath(namespace, resource), page.query(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(httpx.HeaderAccept, MediaTypeReleaseList.With(BodyFormat))

	var list ReleaseList
	if err := c.do(req, fmt.Sprintf("the releases of %s", resourceSubject(namespace, resource)), resourceSubject(namespace, resource), &list); err != nil {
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
	if err := c.do(req, releaseSubject(namespace, resource, version), resourceSubject(namespace, resource), &rel); err != nil {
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

	resp, err := c.send(req, fmt.Sprintf("the archive of %s", releaseSubject(namespace, resource, version)), releaseSubject(namespace, resource, version))
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// Names a namespace in error messages.
func namespaceSubject(namespace string) string {
	return fmt.Sprintf("namespace %q", namespace)
}

// Names a resource in error messages.
func resourceSubject(namespace, resource string) string {
	return fmt.Sprintf(`resource "%s/%s"`, namespace, resource)
}

// Names a release in error messages.
func releaseSubject(namespace, resource, version string) string {
	return fmt.Sprintf(`release "%s/%s %s"`, namespace, resource, version)
}

// Encodes v as a request body in [BodyFormat].
func encodeBody(v any) (io.Reader, error) {
	data, err := codec.Encode(v, BodyFormat)
	if err != nil {
		return nil, crex.ProgrammingError("cannot encode request", "the request body could not be encoded").
			Cause(err).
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

// Sends an HTTP request about subject and returns the response when its
// status is in the 2xx range.
//
// subject names what the request acts on, such as `resource "acme/api"`.
// parent names what must exist for the request to succeed when that is not
// subject itself, as for a create; it is empty otherwise. A response outside
// the 2xx range carries an [Error], which is returned as [requestError]
// classifies it. If that error cannot be decoded, a system error is returned
// instead. The caller closes the body of the returned response.
func (c *Client) send(req *http.Request, subject, parent string) (*http.Response, error) {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, crex.SystemErrorf("cannot reach registry", "the registry at %s did not answer", c.registry).
			Recovery("Check your network connection and the address of the registry, then try again.").
			Cause(err).
			Err()
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}

	defer resp.Body.Close()
	regErr, err := decodeRegistryError(resp)
	if err != nil {
		return nil, crex.SystemErrorf(descRegistryRequest, "the registry answered with status %d and an unreadable error", resp.StatusCode).
			Cause(err).
			Err()
	}
	return nil, requestError(regErr, subject, parent)
}

// Returns e, the answer to a request about subject, as a classified error that
// keeps e in its chain.
//
// The reason comes from the code of e and names what the request was about,
// since the registry only says what went wrong. A missing entity is parent
// when it is not empty, and subject otherwise. The message of e is kept as a
// detail. A code with a 4xx status means the registry refused the request,
// which is a user error. Any other code is a failure of the registry, a system
// error.
func requestError(e *Error, subject, parent string) error {
	var b *crex.ErrorBuilder
	switch e.Code {
	case ErrorCodeBadRequest:
		b = crex.UserErrorf(descRegistryRequest, "the registry could not accept the request for %s", subject)
	case ErrorCodeUnauthorized:
		b = crex.UserErrorf(descRegistryRequest, "the registry did not accept the credential sent for %s", subject).
			Recovery("Check the credential for the registry, then try again.")
	case ErrorCodeNotFound:
		missing := subject
		if parent != "" {
			missing = parent
		}
		b = crex.UserErrorf(descRegistryRequest, "%s does not exist on the registry", missing)
	case ErrorCodeNamespaceExists, ErrorCodeResourceExists, ErrorCodeReleaseExists:
		b = crex.UserErrorf(descRegistryRequest, "%s already exists on the registry", subject)
	case ErrorCodeNamespaceNotEmpty:
		b = crex.UserErrorf(descRegistryRequest, "%s still has resources", subject)
	case ErrorCodeResourceNotEmpty:
		b = crex.UserErrorf(descRegistryRequest, "%s still has releases", subject)
	case ErrorCodeReleasePublic:
		b = crex.UserErrorf(descRegistryRequest, "%s is public and can no longer change", subject)
	case ErrorCodeReleaseSuperseded:
		b = crex.UserErrorf(descRegistryRequest, "a public release with the same major and minor version as %s has a higher version", subject)
	case ErrorCodeArchiveTooLarge:
		b = crex.UserErrorf(descRegistryRequest, "the archive of %s is larger than the registry accepts", subject)
	default:
		b = crex.SystemErrorf(descRegistryRequest, "the registry failed to handle the request for %s", subject).
			Recovery("Try again later. If the problem persists, contact the operator of the registry.")
	}
	return b.Detail("message", e.Message).Cause(e).Err()
}

// Sends an HTTP request about subject and decodes the response body into
// result.
//
// subject and parent are as [Client.send] takes them. Fails as [Client.send]
// does. result may be nil when no body is expected.
func (c *Client) do(req *http.Request, subject, parent string, result any) error {
	resp, err := c.send(req, subject, parent)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if result != nil {
		data, err := io.ReadAll(resp.Body)
		if err == nil {
			err = codec.Decode(data, result, BodyFormat)
		}
		if err != nil {
			return crex.SystemError("cannot read registry response", "the registry returned an unreadable response").
				Cause(err).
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

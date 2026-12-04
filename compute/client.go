package compute

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/url"
	"sync/atomic"

	"github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/utils-go/codec"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/httpx"
	"github.com/cruciblehq/utils-go/mediatype"
)

// Make sure the HTTP client satisfies the agent contract.
var _ agent.Agent = (*client)(nil)

const descCruxdRequest = "cruxd request failed"

// What each error code in an [agent.Error] means to crux.
//
// Codes not listed are failures of cruxd, with [reasonCruxdFailed] as reason.
var errorCodes = map[agent.ErrorCode]struct {
	sentinel error  // Sentinel the error is tagged with, or nil.
	reason   string // Why the request failed, shown to the user.
}{
	agent.ErrorCodeBadRequest:          {nil, "cruxd could not accept the request"},
	agent.ErrorCodeLeaseNotFound:       {agent.ErrLeaseNotFound, "the lease does not exist on the instance"},
	agent.ErrorCodeImageNotFound:       {agent.ErrImageNotFound, "the image does not exist on the instance"},
	agent.ErrorCodePathNotFound:        {agent.ErrPathNotFound, "the path does not exist in the image"},
	agent.ErrorCodeContainerNotFound:   {agent.ErrContainerNotFound, "the container does not exist on the instance"},
	agent.ErrorCodeContainerStarted:    {agent.ErrContainerStarted, "the container is already started"},
	agent.ErrorCodeContainerNotStarted: {agent.ErrContainerNotStarted, "the container is not started"},
	agent.ErrorCodeBlueprintNotFound:   {agent.ErrBlueprintNotFound, "the blueprint does not exist on the instance"},
	agent.ErrorCodeBlueprintExists:     {agent.ErrBlueprintExists, "the blueprint already exists on the instance"},
	agent.ErrorCodeBlueprintStarted:    {agent.ErrBlueprintStarted, "the blueprint is already started"},
	agent.ErrorCodeBlueprintNotStarted: {agent.ErrBlueprintNotStarted, "the blueprint is not started"},
	agent.ErrorCodeLocalResource:       {agent.ErrUnsupportedLocalResource, "the instance does not accept local resources"},
	agent.ErrorCodeDigestMismatch:      {agent.ErrInvalidDigest, "a package does not have the digest its reference names"},
	agent.ErrorCodeAgentNotEnrolled:    {ErrInstanceNotEnrolled, "the instance is not enrolled"},
	agent.ErrorCodeAgentEnrolled:       {nil, "the instance is already enrolled"},
	agent.ErrorCodeUnavailable:         {nil, "a service cruxd depends on is unavailable"},
}

const reasonCruxdFailed = "cruxd failed to complete the request"

// Client for cruxd, the agent on an instance, over HTTPS.
//
// Each method sends one request to cruxd and maps its response back to the
// [agent.Agent] contract.
type client struct {
	base   string       // Base URL of the cruxd endpoint.
	client *http.Client // Client used for every request.
	closed atomic.Bool  // Whether Close was called.
}

// Connects to cruxd at addr over TLS with cfg.
//
// addr is a host and port. cfg decides which agent certificate is accepted.
// revocations is the DER revocation list sent in the handshake, so the agent
// learns about revoked certificates. Returns an error when cruxd cannot be
// reached or reports a protocol version other than [agent.Version].
func Dial(ctx context.Context, addr string, cfg *tls.Config, revocations []byte) (agent.Agent, error) {
	c := newClient(addr, cfg)
	var resp agent.HandshakeResponse
	req := agent.HandshakeRequest{Version: agent.Version, Revocations: revocations}
	if err := c.call(ctx, http.MethodPost, agent.HandshakePath(), message{agent.MediaTypeHandshakeRequest, req}, http.StatusOK, message{agent.MediaTypeHandshakeResponse, &resp}); err != nil {
		return nil, err
	}
	if resp.Version != agent.Version {
		return nil, crex.Newf(ErrUnsupportedAgentVersion, "cruxd speaks protocol version %q where version %q is expected", resp.Version, agent.Version)
	}
	return c, nil
}

// Returns a client for cruxd at addr over TLS with cfg, without a handshake.
func newClient(addr string, cfg *tls.Config) *client {
	return &client{
		base: (&url.URL{Scheme: "https", Host: addr}).String(),
		client: &http.Client{Transport: &http.Transport{
			TLSClientConfig:   cfg,
			ForceAttemptHTTP2: true,
		}},
	}
}

// Checks that cruxd and the services it depends on can serve requests.
func (c *client) Health(ctx context.Context) error {
	return c.call(ctx, http.MethodGet, agent.HealthPath(), message{}, http.StatusNoContent, message{})
}

// Releases idle connections to cruxd.
//
// Does not affect images, containers, or blueprints on the instance. Later
// requests fail with [agent.ErrClosed]. Always returns nil.
func (c *client) Close() error {
	if c.closed.Swap(true) {
		return nil
	}
	c.client.CloseIdleConnections()
	return nil
}

// A message body: a value encoded in [agent.BodyFormat], with its media type.
//
// The zero message is no body.
type message struct {
	mediaType mediatype.MediaType // Media type of the body; empty for no body.
	value     any                 // Value encoded as the body, or decoded from it.
}

// Sends a request with the body in and checks that its response has status.
//
// When out is not the zero message, the response must carry a body of its
// media type, which is decoded into its value.
func (c *client) call(ctx context.Context, method, path string, in message, status int, out message) error {
	resp, err := c.send(ctx, method, path, in)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out.mediaType == "" {
		return checkResponse(resp, status, "")
	}
	return decodeResponse(resp, status, out.mediaType, out.value)
}

// Sends a request with the body in.
//
// The zero message sends no body. The caller must close the response body.
func (c *client) send(ctx context.Context, method, path string, in message) (*http.Response, error) {
	if in.mediaType == "" {
		return c.do(ctx, method, path, nil, "", nil)
	}
	body, err := codec.Encode(in.value, agent.BodyFormat)
	if err != nil {
		return nil, crex.Wrap(ErrCruxd, err)
	}
	return c.do(ctx, method, path, nil, in.mediaType.With(agent.BodyFormat), bytes.NewReader(body))
}

// Sends a request with method to path under the base URL.
//
// query may be nil. When body is not nil, it is sent with contentType. Fails
// with [agent.ErrClosed] after [client.Close]. The caller must close the
// response body.
func (c *client) do(ctx context.Context, method, path string, query url.Values, contentType string, body io.Reader) (*http.Response, error) {
	if c.closed.Load() {
		return nil, agent.ErrClosed
	}
	req, err := httpx.NewRequest(ctx, method, c.base, path, query, body)
	if err != nil {
		return nil, crex.Wrap(ErrCruxd, err)
	}
	if body != nil {
		req.Header.Set(httpx.HeaderContentType, contentType)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, crex.SystemErrorf("cannot reach cruxd", "cruxd at %s did not answer", c.base).
			Recovery("Check that the instance is running, then try again.").
			Cause(crex.Wrap(ErrCruxd, err)).
			Err()
	}
	return resp, nil
}

// Checks resp for a failure and decodes its body of media type mt into out.
func decodeResponse(resp *http.Response, status int, mt mediatype.MediaType, out any) error {
	if err := checkResponse(resp, status, mt.With(agent.BodyFormat)); err != nil {
		return err
	}
	return decodeBody(resp.Body, out)
}

// Returns the failure carried by resp, if any.
//
// An [agent.Error] body is an operation failure, whatever the status, and is
// returned by [operationError]. Any other response with a status other than
// status is a transport failure. When contentType is not empty, the response
// must carry that content type.
func checkResponse(resp *http.Response, status int, contentType string) error {
	ct := resp.Header.Get(httpx.HeaderContentType)
	if mediatype.Matches(ct, agent.MediaTypeError.With(agent.BodyFormat)) {
		var e agent.Error
		if err := decodeBody(io.LimitReader(resp.Body, httpx.MaxErrorPayload), &e); err != nil {
			return err
		}
		return operationError(&e)
	}
	if resp.StatusCode != status {
		return crex.Newf(ErrCruxd, "cruxd answered with status %d where %d is expected: %q", resp.StatusCode, status, httpx.ErrorBody(resp))
	}
	if contentType != "" && !mediatype.Matches(ct, contentType) {
		return crex.Newf(ErrCruxd, "cruxd answered with media type %q where %q is expected", ct, contentType)
	}
	return nil
}

// Returns e as a classified error that wraps [ErrCruxd] and keeps e in its
// chain, tagged with the sentinel of its code when it has one, so callers can
// match it with errors.Is.
//
// The reason comes from the code ([errorCodes]), and the message of e is kept
// as a detail. A code with a 4xx status means cruxd refused the request, which
// is a user error. Any other code is a failure of cruxd or the instance, a
// system error.
func operationError(e *agent.Error) error {
	err := crex.Wrap(ErrCruxd, e)
	code, known := errorCodes[e.Code]
	if code.sentinel != nil {
		err = crex.Tag(err, code.sentinel)
	}
	if status := e.Code.HTTPStatus(); known && status >= 400 && status < 500 {
		return crex.UserError(descCruxdRequest, code.reason).Detail("message", e.Message).Cause(err).Err()
	}
	reason := reasonCruxdFailed
	if known {
		reason = code.reason
	}
	return crex.SystemError(descCruxdRequest, reason).
		Recovery("Check the state of the instance, then try again.").
		Detail("message", e.Message).
		Cause(err).
		Err()
}

// Reads r to the end and decodes it into out.
func decodeBody(r io.Reader, out any) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return crex.Wrap(ErrCruxd, err)
	}
	if err := codec.Decode(data, out, agent.BodyFormat); err != nil {
		return crex.Wrap(ErrCruxd, err)
	}
	return nil
}

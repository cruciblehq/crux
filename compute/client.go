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

// Sentinels of spec/agent that each error code in an [agent.Error] maps to.
//
// Codes without a sentinel are only tagged with [ErrCruxd].
var errorCodeSentinels = map[agent.ErrorCode]error{
	agent.ErrorCodeImageNotFound:       agent.ErrImageNotFound,
	agent.ErrorCodePathNotFound:        agent.ErrPathNotFound,
	agent.ErrorCodeContainerNotFound:   agent.ErrContainerNotFound,
	agent.ErrorCodeContainerStarted:    agent.ErrContainerStarted,
	agent.ErrorCodeContainerNotStarted: agent.ErrContainerNotStarted,
	agent.ErrorCodeBlueprintNotFound:   agent.ErrBlueprintNotFound,
	agent.ErrorCodeBlueprintExists:     agent.ErrBlueprintExists,
	agent.ErrorCodeBlueprintStarted:    agent.ErrBlueprintStarted,
	agent.ErrorCodeBlueprintNotStarted: agent.ErrBlueprintNotStarted,
	agent.ErrorCodeLocalResource:       agent.ErrUnsupportedLocalResource,
	agent.ErrorCodeDigestMismatch:      agent.ErrInvalidDigest,
	agent.ErrorCodeAgentNotEnrolled:    ErrInstanceNotEnrolled,
}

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
	if err := c.call(ctx, http.MethodPost, agent.HandshakePath(), agent.MediaTypeHandshakeRequest, req, http.StatusOK, agent.MediaTypeHandshakeResponse, &resp); err != nil {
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
	return c.call(ctx, http.MethodGet, agent.HealthPath(), "", nil, http.StatusNoContent, "", nil)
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

// Sends a request and checks that its response has status.
//
// When inType is not empty, in is encoded as the body with that media type.
// When outType is not empty, the response must carry a body of that media
// type, which is decoded into out.
func (c *client) call(ctx context.Context, method, path string, inType mediatype.MediaType, in any, status int, outType mediatype.MediaType, out any) error {
	resp, err := c.send(ctx, method, path, inType, in)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if outType == "" {
		return checkResponse(resp, status, "")
	}
	return decodeResponse(resp, status, outType, out)
}

// Sends a request with v encoded in [agent.BodyFormat] as a body of media
// type mt.
//
// An empty mt sends no body. The caller must close the response body.
func (c *client) send(ctx context.Context, method, path string, mt mediatype.MediaType, v any) (*http.Response, error) {
	if mt == "" {
		return c.do(ctx, method, path, nil, "", nil)
	}
	body, err := codec.Encode(v, agent.BodyFormat)
	if err != nil {
		return nil, crex.Wrap(ErrCruxd, err)
	}
	return c.do(ctx, method, path, nil, mt.With(agent.BodyFormat), bytes.NewReader(body))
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
		return nil, crex.SystemErrorf("cannot reach cruxd", "%v", err).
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
// A code with a 4xx status means cruxd refused the request, which is a user
// error. Any other code is a failure of cruxd or the instance, a system error.
// The message of e is the reason in both.
func operationError(e *agent.Error) error {
	err := crex.Wrap(ErrCruxd, e)
	if sentinel, ok := errorCodeSentinels[e.Code]; ok {
		err = crex.Tag(err, sentinel)
	}
	if status := e.Code.HTTPStatus(); status >= 400 && status < 500 {
		return crex.UserError(descCruxdRequest, e.Message).Cause(err).Err()
	}
	return crex.SystemError(descCruxdRequest, e.Message).
		Recovery("Check the state of the instance, then try again.").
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

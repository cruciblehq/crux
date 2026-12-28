package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xhttp"
	"github.com/cruciblehq/crux/xmime"
)

// Make sure the HTTP client satisfies the agent contract.
var _ agent.Agent = (*Client)(nil)

// What each error code in an [agent.Error] means to crux.
//
// A code about a subject of the request, such as a blueprint, names it in its
// reason. Codes not listed are the agent's failures, with [reasonAgentFailed]
// as reason.
var errorCodes = map[agent.ErrorCode]struct {
	sentinel error                  // Sentinel the error matches, or nil.
	subject  func(s subject) string // Name of the request's subject, or nil.
	reason   string                 // Why the request failed, with %s for the name when subject is set.
}{
	agent.ErrorCodeBadRequest:               {nil, nil, "the agent could not accept the request"},
	agent.ErrorCodeLeaseNotFound:            {agent.ErrLeaseNotFound, subject.leaseName, "lease %s does not exist on the instance"},
	agent.ErrorCodeImageNotFound:            {agent.ErrImageNotFound, subject.imageName, "image %s does not exist on the instance"},
	agent.ErrorCodePathNotFound:             {agent.ErrPathNotFound, subject.pathName, "path %s does not exist in the image"},
	agent.ErrorCodeContainerNotFound:        {agent.ErrContainerNotFound, subject.containerName, "container %s does not exist on the instance"},
	agent.ErrorCodeBlueprintNotFound:        {agent.ErrBlueprintNotFound, subject.blueprintName, "blueprint %s does not exist on the instance"},
	agent.ErrorCodeBlueprintExists:          {agent.ErrBlueprintExists, subject.blueprintName, "blueprint %s already exists on the instance"},
	agent.ErrorCodeBlueprintRunning:         {agent.ErrBlueprintRunning, subject.blueprintName, "blueprint %s is already running"},
	agent.ErrorCodeBlueprintNotRunning:      {agent.ErrBlueprintNotRunning, subject.blueprintName, "blueprint %s is not running"},
	agent.ErrorCodeUnsupportedLocalResource: {agent.ErrUnsupportedLocalResource, nil, "the instance does not accept local resources"},
	agent.ErrorCodeUnsupportedFile:          {agent.ErrUnsupportedFile, nil, "a file in the container cannot be stored in an image"},
	agent.ErrorCodeInvalidDigest:            {agent.ErrInvalidDigest, nil, "a bundle does not have the digest its reference names"},
	agent.ErrorCodeAgentNotEnrolled:         {agent.ErrNotEnrolled, nil, "the instance is not enrolled"},
	agent.ErrorCodeAgentEnrolled:            {nil, nil, "the instance is already enrolled"},
	agent.ErrorCodeEndpointNotFound:         {agent.ErrEndpointNotFound, nil, reasonVersionMismatch},
	agent.ErrorCodeUnavailable:              {agent.ErrUnavailable, nil, "a service the agent depends on is unavailable"},
}

// Reason of the agent's failure that names no subject of the request.
const reasonAgentFailed = "the agent failed to complete the request"

// Reason of a request that the agent does not serve.
const reasonVersionMismatch = "the instance's agent does not work with this version of crux"

// Client for the agent on an instance, over HTTPS.
//
// Each method sends one request to the agent and maps its response back to
// the [agent.Agent] contract.
type Client struct {
	base   string                   // Base URL of the agent's endpoint.
	http   *http.Client             // Client used for every request.
	mu     sync.Mutex               // Protects leases.
	leases map[agent.LeaseID]func() // Ends the open request that holds each lease.
	closed atomic.Bool              // Whether Close was called.
}

// A message body: a value encoded in [agent.BodyFormat], with its media type.
//
// The zero message is no body.
type message struct {
	mediaType xmime.MediaType // The body's media type; empty for no body.
	value     any             // Value encoded as the body, or decoded from it.
}

// Connects to the agent at addr over TLS with cfg.
//
// addr is a host and port. cfg decides which agent certificate is accepted.
// revocations is the DER revocation list sent in the handshake, so the agent
// learns about revoked certificates. Returns an error when the agent cannot
// be reached or reports a protocol version other than [agent.Version].
func Dial(ctx context.Context, addr string, cfg *tls.Config, revocations []byte) (agent.Agent, error) {
	c := newClient(addr, cfg)
	var resp agent.HandshakeResponse
	req := agent.HandshakeRequest{
		Version:     agent.Version,
		Revocations: revocations,
	}
	if err := c.call(ctx, http.MethodPost, agent.HandshakePath(), subject{}, message{
		agent.MediaTypeHandshakeRequest,
		req,
	}, http.StatusOK, message{
		agent.MediaTypeHandshakeResponse,
		&resp,
	}); err != nil {
		return nil, err
	}
	if resp.Version != agent.Version {
		return nil, crex.Newf(ErrUnsupportedAgentVersion, "the agent speaks protocol version %q where version %q is expected", resp.Version, agent.Version)
	}
	return c, nil
}

// Returns a client for the agent at addr over TLS with cfg, without a handshake.
func newClient(addr string, cfg *tls.Config) *Client {
	return &Client{
		base: (&url.URL{
			Scheme: "https",
			Host:   addr,
		}).String(),
		http: &http.Client{Transport: &http.Transport{
			TLSClientConfig:   cfg,
			ForceAttemptHTTP2: true,
		}},
		leases: make(map[agent.LeaseID]func()),
	}
}

// Checks that the agent and the services it depends on can serve requests.
func (c *Client) Health(ctx context.Context) error {
	return c.call(ctx, http.MethodGet, agent.HealthPath(), subject{}, message{}, http.StatusNoContent, message{})
}

// Ends the client's leases and releases idle connections to the agent.
//
// The agent removes the leases once no request uses them. Blueprints on the
// instance are not affected. Later requests fail with [agent.ErrClosed].
// Always returns nil.
func (c *Client) Close() error {
	if c.closed.Swap(true) {
		return nil
	}
	c.endAllLeases()
	c.http.CloseIdleConnections()
	return nil
}

// Sends a request about s with the body in and checks that its response has
// status.
//
// When out is not the zero message, the response must carry a body of its
// media type, which is decoded into its value.
func (c *Client) call(ctx context.Context, method, path string, s subject, in message, status int, out message) error {
	resp, err := c.send(ctx, method, path, in)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out.mediaType == "" {
		return checkResponse(resp, s, status, "")
	}
	return decodeResponse(resp, s, status, out.mediaType, out.value)
}

// Sends a request with body in.
//
// Fails with an error if the body is not valid according to [codec.Validatable].
// The zero message sends no body. The caller must close the response body.
func (c *Client) send(ctx context.Context, method, path string, in message) (*http.Response, error) {
	if in.mediaType == "" {
		return c.do(ctx, method, path, nil, "", nil)
	}
	if body, ok := in.value.(codec.Validatable); ok {
		if err := body.Validate(); err != nil {
			return nil, err
		}
	}
	body, err := codec.Encode(in.value, agent.BodyFormat)
	if err != nil {
		return nil, crex.From(err).
			Is(ErrAgent).
			Description("cannot encode the request").
			Blame(crex.BlameDeveloper).
			Err()
	}
	return c.do(ctx, method, path, nil, in.mediaType.With(agent.BodyFormat), bytes.NewReader(body))
}

// Sends a request with method to path under the base URL.
//
// query may be nil. When body is not nil, it is sent with contentType. Fails
// with [agent.ErrClosed] after [Client.Close]. The caller must close the
// response body.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, contentType string, body io.Reader) (*http.Response, error) {
	if c.closed.Load() {
		return nil, agent.ErrClosed
	}
	req, err := xhttp.NewRequest(ctx, method, c.base, path, query, body)
	if err != nil {
		return nil, crex.Wrap(ErrAgent, err)
	}
	if body != nil {
		req.Header.Set(xhttp.HeaderContentType, contentType)
	}
	slog.DebugContext(ctx, "sending a request to the agent",
		"method", method,
		"path", path,
	)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, crex.From(crex.Explain(err)).
			Is(ErrAgent).
			Description("cannot reach the agent").
			Recovery("Check that the instance is running, then try again.").
			Detail("address", c.base).
			Err()
	}
	slog.DebugContext(ctx, "the agent answered",
		"method", method,
		"path", path,
		"status", resp.StatusCode,
		xhttp.RequestIDKey, resp.Header.Get(xhttp.HeaderRequestID),
	)
	return resp, nil
}

// Checks resp, the response to a request about s, for a failure and decodes
// its body of media type mt into out.
func decodeResponse(resp *http.Response, s subject, status int, mt xmime.MediaType, out any) error {
	if err := checkResponse(resp, s, status, mt.With(agent.BodyFormat)); err != nil {
		return err
	}
	return decodeBody(resp.Body, out)
}

// Returns the failure carried by resp, the response to a request about s, if any.
//
// An [agent.Error] body is an operation failure, whatever the status, and is
// returned by [operationError]. A status of 404 or 405 without one comes from
// an agent older than [agent.ErrorCodeEndpointNotFound], which does not serve
// the request. Any other response with a status other than status is a
// transport failure. When contentType is not empty, the response must carry
// that content type.
func checkResponse(resp *http.Response, s subject, status int, contentType string) error {
	ct := resp.Header.Get(xhttp.HeaderContentType)
	if xmime.Matches(ct, agent.MediaTypeError.With(agent.BodyFormat)) {
		var e agent.Error
		if err := decodeBody(io.LimitReader(resp.Body, xhttp.MaxErrorPayload), &e); err != nil {
			return err
		}
		return operationError(&e, s)
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		return crex.Fail(ErrAgent).
			Is(agent.ErrEndpointNotFound).
			Reason(reasonVersionMismatch).
			Blame(crex.BlameSystem).
			Err()
	}
	if resp.StatusCode != status {
		return crex.Fail(ErrAgent).
			Reason("the agent answered with status %d where %d is expected", crex.Safe(resp.StatusCode), crex.Safe(status)).
			Detail("body", xhttp.ErrorBody(resp)).
			Blame(crex.BlameSystem).
			Err()
	}
	if contentType != "" && !xmime.Matches(ct, contentType) {
		return crex.Fail(ErrAgent).
			Reason("the agent answered with media type %q where %q is expected", crex.Safe(ct), crex.Safe(contentType)).
			Blame(crex.BlameSystem).
			Err()
	}
	return nil
}

// Wraps e, the error the agent answered a request about s with.
//
// The returned error matches [ErrAgent] and e's sentinel ([errorCodes]), and
// keeps e in the chain. The reason is the code's meaning in crux's words,
// since the agent's message is written for crux, not for people. A code about
// a subject that s does not name does not fit the request, so it is the agent's
// failure. The message goes into the details, for logs. A failure inside the
// agent blames the system, since the instance is crux's environment, and a
// service that is unavailable may come back. The returned error keeps the
// request's identifier, which finds the failure in the agent's logs.
func operationError(e *agent.Error, s subject) error {
	code, known := errorCodes[e.Code]
	b := crex.From(e).Is(ErrAgent)
	if code.sentinel != nil {
		b.Is(code.sentinel)
	}
	switch {
	case !known:
		b.Reason(reasonAgentFailed)
	case code.subject == nil:
		b.Reason(code.reason)
	case code.subject(s) == "":
		b.Reason(reasonAgentFailed)
	default:
		b.Reason(code.reason, code.subject(s))
	}
	if e.Message != "" {
		b.Detail("message", e.Message)
	}
	switch e.Code {
	case agent.ErrorCodeInternalError, agent.ErrorCodeEndpointNotFound:
		b.Blame(crex.BlameSystem)
	case agent.ErrorCodeUnavailable:
		b.Blame(crex.BlameSystem).
			Transient()
	}
	if e.RequestID != "" {
		b.Detail(xhttp.RequestIDKey, crex.Safe(e.RequestID))
	}
	return b.Err()
}

// Reads r to the end, decodes it into out, and validates out when it is a
// [codec.Validatable].
//
// A body that does not decode, or is not valid, is the agent's fault.
func decodeBody(r io.Reader, out any) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return crex.From(crex.Explain(err)).
			Is(ErrAgent).
			Description("cannot read the agent's answer").
			Err()
	}
	if err := codec.Decode(data, out, agent.BodyFormat); err != nil {
		return crex.From(err).
			Is(ErrAgent).
			Reason("the agent's answer does not decode").
			Blame(crex.BlameSystem).
			Err()
	}
	if answer, ok := out.(codec.Validatable); ok {
		if err := answer.Validate(); err != nil {
			return crex.From(err).
				Is(ErrAgent).
				Blame(crex.BlameSystem).
				Err()
		}
	}
	return nil
}

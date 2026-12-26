package server

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/trust"
	"github.com/cruciblehq/crux/xhttp"
)

// Message of an error response to a failure whose reason is not public.
const (
	errMsgInternal = "the agent failed while handling the request"
)

// Writes an [agent.Error] with code and message as the response.
//
// The status follows the code (see [agent.ErrorCode.HTTPStatus]). The error
// carries the identifier [xhttp.WithRequestID] gave the request.
func writeError(w http.ResponseWriter, code agent.ErrorCode, message string) {
	_ = xhttp.Write(w, agent.MediaTypeError, agent.BodyFormat, code.HTTPStatus(), agent.Error{
		Code:      code,
		Message:   message,
		RequestID: w.Header().Get(xhttp.HeaderRequestID),
	})
}

// Answers the request with err, as the [agent.Error] that [answer] gives it,
// and logs it.
//
// A refusal is the client's fault, so it is logged at info level. Any other
// failure is a failure of the agent, logged at error level for whoever runs
// it. Both records carry the request's identifier.
func fail(w http.ResponseWriter, err error) {
	e := answer(err)
	id := w.Header().Get(xhttp.HeaderRequestID)
	if e.Code.Refusal() {
		slog.Info("request refused",
			"error", err,
			xhttp.RequestIDKey, id,
		)
	} else {
		crex.LogError(slog.Default(), describedFailure(err), xhttp.RequestIDKey, id)
	}
	writeError(w, e.Code, e.Message)
}

// Returns err as the server logs it.
//
// The agent describes each operation that fails, so its description is kept.
// A failure that reaches the server with no description, such as one of the
// server itself, is described as the request's.
func describedFailure(err error) error {
	if crex.Description(err) != "" {
		return err
	}
	return crex.From(err).
		Description("cannot handle the request").
		Err()
}

// Returns the [agent.Error] that tells the client about err.
//
// The code is the one [classify] gives err. A refusal is about the request, so
// its reason goes to the client. Any other failure is about the agent, and
// its reason goes to the client only when an error of the chain is marked
// public ([crex.PublicReason]), since the client can do nothing about the
// state of the agent. A plain message stands in for it otherwise, and the
// identifier of the request lets whoever runs the agent find the failure in
// its logs.
func answer(err error) agent.Error {
	code := classify(err)
	if code.Refusal() {
		return agent.Error{
			Code:    code,
			Message: crex.Reason(err),
		}
	}
	if reason, ok := crex.PublicReason(err); ok {
		return agent.Error{
			Code:    code,
			Message: reason,
		}
	}
	if code == agent.ErrorCodeUnavailable {
		return agent.Error{
			Code:    code,
			Message: "the agent cannot reach containerd",
		}
	}
	return agent.Error{
		Code:    code,
		Message: errMsgInternal,
	}
}

// Returns the error code of err.
//
// The agent tags the conditions a client can act on with the sentinels of
// package agent. A request the server cannot read, and a certificate or
// revocation list the identity refuses, are bad requests. Any other error
// is an internal error.
func classify(err error) agent.ErrorCode {
	switch {
	case errors.Is(err, ErrAlreadyEnrolled):
		return agent.ErrorCodeAgentEnrolled
	case errors.Is(err, agent.ErrLeaseNotFound):
		return agent.ErrorCodeLeaseNotFound
	case errors.Is(err, agent.ErrImageNotFound):
		return agent.ErrorCodeImageNotFound
	case errors.Is(err, agent.ErrPathNotFound):
		return agent.ErrorCodePathNotFound
	case errors.Is(err, agent.ErrContainerNotFound):
		return agent.ErrorCodeContainerNotFound
	case errors.Is(err, agent.ErrContainerRunning):
		return agent.ErrorCodeContainerRunning
	case errors.Is(err, agent.ErrContainerNotRunning):
		return agent.ErrorCodeContainerNotRunning
	case errors.Is(err, agent.ErrBlueprintNotFound):
		return agent.ErrorCodeBlueprintNotFound
	case errors.Is(err, agent.ErrBlueprintExists):
		return agent.ErrorCodeBlueprintExists
	case errors.Is(err, agent.ErrBlueprintRunning):
		return agent.ErrorCodeBlueprintRunning
	case errors.Is(err, agent.ErrBlueprintNotRunning):
		return agent.ErrorCodeBlueprintNotRunning
	case errors.Is(err, agent.ErrUnsupportedLocalResource):
		return agent.ErrorCodeUnsupportedLocalResource
	case errors.Is(err, agent.ErrUnsupportedFile):
		return agent.ErrorCodeUnsupportedFile
	case errors.Is(err, agent.ErrInvalidDigest):
		return agent.ErrorCodeInvalidDigest
	case errors.Is(err, agent.ErrEndpointNotFound):
		return agent.ErrorCodeEndpointNotFound
	case errors.Is(err, agent.ErrClosed), errors.Is(err, agent.ErrUnavailable):
		return agent.ErrorCodeUnavailable
	case errors.Is(err, agent.ErrInvalidBlueprintInfo),
		errors.Is(err, agent.ErrInvalidContainerInfo),
		errors.Is(err, agent.ErrInvalidExecRequest),
		errors.Is(err, agent.ErrInvalidExecMessage),
		errors.Is(err, agent.ErrInvalidProfile),
		errors.Is(err, bundle.ErrInvalidBlueprintID),
		errors.Is(err, xhttp.ErrUnexpectedContentType),
		errors.Is(err, xhttp.ErrInvalidBody),
		errors.Is(err, archive.ErrInvalidArchive),
		errors.Is(err, ErrInvalidCertificate),
		errors.Is(err, trust.ErrInvalidChain),
		errors.Is(err, trust.ErrRevoked),
		errors.Is(err, trust.ErrInvalidRevocations):
		return agent.ErrorCodeBadRequest
	}
	return agent.ErrorCodeInternalError
}

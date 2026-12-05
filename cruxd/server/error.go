package server

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/spec/manifest"
	"github.com/cruciblehq/spec/trust"
	"github.com/cruciblehq/utils-go/crex"
	"github.com/cruciblehq/utils-go/httpx"
)

const (
	errMsgInternal    = "the agent failed while handling the request"
	errMsgUnavailable = "the agent cannot reach containerd"
)

// Writes an [agent.Error] with code and message as the response.
//
// The status follows the code (see [agent.ErrorCode.HTTPStatus]). The error
// carries the identifier [httpx.WithRequestID] gave the request.
func writeError(w http.ResponseWriter, code agent.ErrorCode, message string) {
	_ = httpx.Write(w, agent.MediaTypeError, agent.BodyFormat, code.HTTPStatus(), agent.Error{
		Code:      code,
		Message:   message,
		RequestID: w.Header().Get(httpx.HeaderRequestID),
	})
}

// Answers the request with err, as the [agent.Error] that [answer] gives it,
// and logs it.
//
// A refusal is the fault of the client, so it is logged at info level. Any
// other failure is a failure of the agent, logged at error level for whoever
// runs it. Both records carry the identifier of the request.
func fail(w http.ResponseWriter, err error) {
	e := answer(err)
	id := w.Header().Get(httpx.HeaderRequestID)
	if refused(e.Code) {
		slog.Info("request refused",
			"error", err,
			httpx.RequestIDKey, id,
		)
	} else {
		failure := crex.From(err).
			Description("cannot handle the request").
			Err()
		crex.LogError(slog.Default(), failure, httpx.RequestIDKey, id)
	}
	writeError(w, e.Code, e.Message)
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
	if refused(code) {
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
			Message: errMsgUnavailable,
		}
	}
	return agent.Error{
		Code:    code,
		Message: errMsgInternal,
	}
}

// Whether code refuses the request, rather than report a failure of the
// agent.
func refused(code agent.ErrorCode) bool {
	return code != agent.ErrorCodeInternalError && code != agent.ErrorCodeUnavailable
}

// Returns the error code of err.
//
// The agent tags the conditions a client can act on with the sentinels of
// spec/agent. A request the server cannot read, and a certificate or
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
	case errors.Is(err, agent.ErrContainerStarted):
		return agent.ErrorCodeContainerStarted
	case errors.Is(err, agent.ErrContainerNotStarted):
		return agent.ErrorCodeContainerNotStarted
	case errors.Is(err, agent.ErrBlueprintNotFound):
		return agent.ErrorCodeBlueprintNotFound
	case errors.Is(err, agent.ErrBlueprintExists):
		return agent.ErrorCodeBlueprintExists
	case errors.Is(err, agent.ErrBlueprintStarted):
		return agent.ErrorCodeBlueprintStarted
	case errors.Is(err, agent.ErrBlueprintNotStarted):
		return agent.ErrorCodeBlueprintNotStarted
	case errors.Is(err, agent.ErrUnsupportedLocalResource):
		return agent.ErrorCodeLocalResource
	case errors.Is(err, agent.ErrInvalidDigest):
		return agent.ErrorCodeDigestMismatch
	case errors.Is(err, agent.ErrClosed):
		return agent.ErrorCodeUnavailable
	case errors.Is(err, agent.ErrInvalidBlueprintInfo),
		errors.Is(err, agent.ErrInvalidExecMessage),
		errors.Is(err, manifest.ErrInvalidBlueprintID),
		errors.Is(err, httpx.ErrUnexpectedContentType),
		errors.Is(err, httpx.ErrInvalidBody),
		errors.Is(err, ErrInvalidCertificate),
		errors.Is(err, trust.ErrInvalidChain),
		errors.Is(err, trust.ErrRevoked),
		errors.Is(err, trust.ErrInvalidRevocations):
		return agent.ErrorCodeBadRequest
	}
	return agent.ErrorCodeInternalError
}

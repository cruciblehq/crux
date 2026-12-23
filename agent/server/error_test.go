package server

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/archive"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
	"github.com/cruciblehq/crux/trust"
	"github.com/cruciblehq/crux/xhttp"
)

func TestWriteError(t *testing.T) {
	w := httptest.NewRecorder()
	writeError(w, agent.ErrorCodeImageNotFound, "no image")

	checkError(t, w, agent.ErrorCodeImageNotFound)
}

func TestFail(t *testing.T) {
	w := httptest.NewRecorder()
	fail(w, crex.Newf(agent.ErrBlueprintExists, "blueprint %q", "acme.shop.1.0.0"))

	checkError(t, w, agent.ErrorCodeBlueprintExists)
}

func TestClassifyPathNotFound(t *testing.T) {
	if got := classify(crex.Newf(agent.ErrPathNotFound, "path %q", "/app")); got != agent.ErrorCodePathNotFound {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodePathNotFound)
	}
}

func TestClassifyUnsupportedLocalResource(t *testing.T) {
	if got := classify(agent.ErrUnsupportedLocalResource); got != agent.ErrorCodeUnsupportedLocalResource {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeUnsupportedLocalResource)
	}
}

func TestClassifyUnsupportedFile(t *testing.T) {
	if got := classify(agent.ErrUnsupportedFile); got != agent.ErrorCodeUnsupportedFile {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeUnsupportedFile)
	}
}

func TestClassifyInvalidArchive(t *testing.T) {
	if got := classify(archive.ErrInvalidArchive); got != agent.ErrorCodeBadRequest {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeBadRequest)
	}
}

func TestClassifyInvalidDigest(t *testing.T) {
	if got := classify(agent.ErrInvalidDigest); got != agent.ErrorCodeInvalidDigest {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeInvalidDigest)
	}
}

func TestClassifyClosed(t *testing.T) {
	if got := classify(agent.ErrClosed); got != agent.ErrorCodeUnavailable {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeUnavailable)
	}
}

func TestClassifyUnavailable(t *testing.T) {
	if got := classify(agent.ErrUnavailable); got != agent.ErrorCodeUnavailable {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeUnavailable)
	}
}

func TestClassifyInvalidBlueprintInfo(t *testing.T) {
	if got := classify(agent.ErrInvalidBlueprintInfo); got != agent.ErrorCodeBadRequest {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeBadRequest)
	}
}

func TestClassifyInvalidContainerInfo(t *testing.T) {
	if got := classify(agent.ErrInvalidContainerInfo); got != agent.ErrorCodeBadRequest {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeBadRequest)
	}
}

func TestClassifyInvalidExecRequest(t *testing.T) {
	if got := classify(agent.ErrInvalidExecRequest); got != agent.ErrorCodeBadRequest {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeBadRequest)
	}
}

func TestClassifyInvalidExecMessage(t *testing.T) {
	if got := classify(agent.ErrInvalidExecMessage); got != agent.ErrorCodeBadRequest {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeBadRequest)
	}
}

func TestClassifyInvalidBlueprintID(t *testing.T) {
	if got := classify(bundle.ErrInvalidBlueprintID); got != agent.ErrorCodeBadRequest {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeBadRequest)
	}
}

func TestClassifyInvalidBody(t *testing.T) {
	if got := classify(xhttp.ErrInvalidBody); got != agent.ErrorCodeBadRequest {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeBadRequest)
	}
}

func TestClassifyUnknown(t *testing.T) {
	if got := classify(crex.New("boom")); got != agent.ErrorCodeInternalError {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeInternalError)
	}
}

func TestClassifyAlreadyEnrolled(t *testing.T) {
	if got := classify(ErrAlreadyEnrolled); got != agent.ErrorCodeAgentEnrolled {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeAgentEnrolled)
	}
}

func TestClassifyInvalidCertificate(t *testing.T) {
	if got := classify(ErrInvalidCertificate); got != agent.ErrorCodeBadRequest {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeBadRequest)
	}
}

func TestClassifyInvalidRevocations(t *testing.T) {
	if got := classify(trust.ErrInvalidRevocations); got != agent.ErrorCodeBadRequest {
		t.Errorf("classify = %q, want %q", got, agent.ErrorCodeBadRequest)
	}
}

func TestAnswerRefusal(t *testing.T) {
	e := answer(crex.Newf(agent.ErrBlueprintExists, "blueprint %q is on the instance", "acme.shop.1.0.0"))
	if e.Code != agent.ErrorCodeBlueprintExists {
		t.Errorf("Code = %q, want %q", e.Code, agent.ErrorCodeBlueprintExists)
	}
	if want := `blueprint "acme.shop.1.0.0" is on the instance`; e.Message != want {
		t.Errorf("Message = %q, want %q", e.Message, want)
	}
}

func TestAnswerInternal(t *testing.T) {
	e := answer(crex.Newf(crex.New("containerd failed"), "dial /run/containerd/containerd.sock"))
	if e.Code != agent.ErrorCodeInternalError {
		t.Errorf("Code = %q, want %q", e.Code, agent.ErrorCodeInternalError)
	}
	if e.Message != errMsgInternal {
		t.Errorf("Message = %q, want %q, so nothing about the agent leaks", e.Message, errMsgInternal)
	}
}

func TestAnswerInternalWithPublicReason(t *testing.T) {
	e := answer(crex.Fail(crex.New("maintenance")).
		Reason("the instance is being upgraded").
		Public().
		Err())
	if want := "the instance is being upgraded"; e.Message != want {
		t.Errorf("Message = %q, want %q", e.Message, want)
	}
}

func TestFailLogsInternalFailure(t *testing.T) {
	var logs bytes.Buffer
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))

	w := httptest.NewRecorder()
	w.Header().Set(xhttp.HeaderRequestID, "r1")
	fail(w, crex.Newf(crex.New("containerd failed"), "dial /run/containerd/containerd.sock"))

	out := logs.String()
	if !strings.Contains(out, "level=ERROR") || !strings.Contains(out, "containerd.sock") {
		t.Errorf("log = %q, want the failure at error level", out)
	}
	if !strings.Contains(out, "request_id=r1") {
		t.Errorf("log = %q, want the request", out)
	}
	if got := checkError(t, w, agent.ErrorCodeInternalError); got.RequestID != "r1" {
		t.Errorf("RequestID = %q, want %q", got.RequestID, "r1")
	}
}

func TestFailLogsRefusalAsInfo(t *testing.T) {
	var logs bytes.Buffer
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))

	fail(httptest.NewRecorder(), crex.Newf(agent.ErrBlueprintExists, "blueprint %q", "acme.shop.1.0.0"))

	if out := logs.String(); !strings.Contains(out, "level=INFO") {
		t.Errorf("log = %q, want the refusal at info level", out)
	}
}

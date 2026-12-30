package crex

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func newBufferLogger(verbose bool) (*slog.Logger, Handler, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	f := &PrettyFormatter{Verbose: verbose}
	h := NewHandler(nil)
	h.SetStream(buf)
	h.SetFormatter(f)
	return slog.New(h), h, buf
}

func logged(t *testing.T, verbose bool, err error, attrs ...any) string {
	t.Helper()
	logger, h, buf := newBufferLogger(verbose)
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(logger)
	LogError(context.Background(), err, attrs...)
	if _, ferr := h.Flush(); ferr != nil {
		t.Fatalf("Flush() error = %v", ferr)
	}
	return buf.String()
}

func TestWithLogAttrs(t *testing.T) {
	logger, h, buf := newBufferLogger(true)
	ctx := WithLogAttrs(WithLogAttrs(context.Background(), "request_id", "r1"), "blueprint", "b1")
	logger.InfoContext(ctx, "m")
	if _, err := h.Flush(); err != nil {
		t.Fatalf("Flush() error = %v", err)
	}
	got := buf.String()
	if id, _ := fieldOf(got, "request_id"); id != "r1" {
		t.Errorf("request_id = %q, want %q", id, "r1")
	}
	if b, _ := fieldOf(got, "blueprint"); b != "b1" {
		t.Errorf("blueprint = %q, want %q", b, "b1")
	}
}

func TestLogErrorWithBlame(t *testing.T) {
	err := Fail(nil).
		Description("invalid type").
		Reason("widget").
		Recovery("Use a valid type.").
		Blame(BlameUser).
		Err()
	got := logged(t, true, err)
	for _, want := range []string{"invalid type", "widget", "Use a valid type."} {
		if !strings.Contains(got, want) {
			t.Errorf("output %q misses %q", got, want)
		}
	}
	if blame, _ := fieldOf(got, attrBlame); blame != BlameUser.String() {
		t.Errorf("blame = %q, want %q", blame, BlameUser)
	}
}

func TestLogErrorWrapped(t *testing.T) {
	err := Wrapf(New("read failed"), errors.New("disk gone"), "failed to read manifest")
	got := logged(t, true, err)
	if !strings.HasPrefix(got, "[error]: read failed: failed to read manifest\n") {
		t.Errorf("output = %q, want the description and the reason on the first line", got)
	}
	if cause, _ := fieldOf(got, attrCause); cause != "disk gone" {
		t.Errorf("cause = %q, want %q", cause, "disk gone")
	}
}

func TestLogErrorForeignError(t *testing.T) {
	got := logged(t, true, errors.New("boom"))
	for _, want := range []string{unnamedFailure, "boom"} {
		if !strings.Contains(got, want) {
			t.Errorf("output %q misses %q", got, want)
		}
	}
	if _, ok := fieldOf(got, attrBlame); ok {
		t.Errorf("output = %q, want no blame, since nobody knew it", got)
	}
}

func TestLogErrorAttrs(t *testing.T) {
	got := logged(t, true, Newf(New("x"), "y"), "path", "/x")
	if path, _ := fieldOf(got, "path"); path != "/x" {
		t.Errorf("output %q misses the attribute", got)
	}
}

func TestLogErrorNil(t *testing.T) {
	if got := logged(t, false, nil); got != "" {
		t.Errorf("output = %q, want none", got)
	}
}

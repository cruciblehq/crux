package main

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/cruciblehq/cruxd/server"
	specagent "github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/spec/trust"
	"github.com/cruciblehq/utils-go/crex"
)

func TestParseOptionsDefaults(t *testing.T) {
	opts, err := parseOptions(nil)
	if err != nil {
		t.Fatalf("parseOptions() = %v, want nil", err)
	}
	if opts.Port != specagent.DefaultPort {
		t.Errorf("Port = %d, want %d", opts.Port, specagent.DefaultPort)
	}
	if opts.Enrollment != "" {
		t.Errorf("Enrollment = %q, want %q", opts.Enrollment, "")
	}
	if opts.NoLocalResources {
		t.Error("NoLocalResources = true, want false")
	}
}

func TestParseOptions(t *testing.T) {
	opts, err := parseOptions([]string{"--port", "9000", "--enrollment", "/etc/crucible/enrollment.json", "--no-local-resources"})
	if err != nil {
		t.Fatalf("parseOptions() = %v, want nil", err)
	}
	if opts.Port != 9000 {
		t.Errorf("Port = %d, want %d", opts.Port, 9000)
	}
	if opts.Enrollment != "/etc/crucible/enrollment.json" {
		t.Errorf("Enrollment = %q, want %q", opts.Enrollment, "/etc/crucible/enrollment.json")
	}
	if !opts.NoLocalResources {
		t.Error("NoLocalResources = false, want true")
	}
}

func TestParseOptionsPortOutOfRange(t *testing.T) {
	if _, err := parseOptions([]string{"--port", "0"}); !errors.Is(err, ErrInvalidPort) {
		t.Errorf("parseOptions() = %v, want %v", err, ErrInvalidPort)
	}
}

func TestParseOptionsUnknownFlag(t *testing.T) {
	if _, err := parseOptions([]string{"--unknown"}); err == nil {
		t.Error("parseOptions() = nil, want an error")
	}
}

func checkBlame(t *testing.T, err error, want crex.Blame) {
	t.Helper()
	if got := crex.BlameOf(err); got != want {
		t.Errorf("BlameOf() = %q, want %q", got, want)
	}
}

func TestIdentityErrorMissingEnrollment(t *testing.T) {
	err := identityError(crex.Newf(server.ErrMissingEnrollment, "no enrollment path is set"))
	checkBlame(t, err, crex.BlameUser)
	if !errors.Is(err, server.ErrMissingEnrollment) {
		t.Errorf("identityError() = %v, want %v", err, server.ErrMissingEnrollment)
	}
}

func TestIdentityErrorInvalidEnrollment(t *testing.T) {
	checkBlame(t, identityError(trust.ErrInvalidEnrollment), crex.BlameSystem)
}

func TestIdentityErrorInvalidIdentity(t *testing.T) {
	checkBlame(t, identityError(server.ErrInvalidIdentity), crex.BlameSystem)
}

func TestIdentityErrorOther(t *testing.T) {
	err := identityError(fs.ErrPermission)
	checkBlame(t, err, crex.BlameUnknown)
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("identityError() = %v, want %v", err, fs.ErrPermission)
	}
}

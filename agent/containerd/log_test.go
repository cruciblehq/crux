package containerd

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/crex"
)

func TestLogFailure(t *testing.T) {
	var logs bytes.Buffer
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))

	logFailure("cannot remove a lease its client ended", "Check that containerd is running.", crex.Newf(ErrContainer, "container %q is stuck", "c1"), "lease", "l1")

	out := logs.String()
	if !strings.Contains(out, `error.recovery="Check that containerd is running."`) {
		t.Errorf("log = %q, want the recovery", out)
	}
	if !strings.Contains(out, `container \"c1\" is stuck`) {
		t.Errorf("log = %q, want the reason", out)
	}
	if !strings.Contains(out, "lease=l1") {
		t.Errorf("log = %q, want the lease", out)
	}
}

package lima

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/utils/process"
)

func TestExecCommandSuccess(t *testing.T) {
	called := false
	err := execCommand(context.Background(), func(_ context.Context, stdout, stderr io.Writer, command string, args ...string) (int, error) {
		called = true
		if command != "ip" {
			t.Fatalf("command = %q, want %q", command, "ip")
		}
		if got, want := strings.Join(args, " "), "netns exec ns ip addr"; got != want {
			t.Fatalf("args = %q, want %q", got, want)
		}
		return 0, nil
	}, "ip", "netns", "exec", "ns", "ip", "addr")
	if err != nil {
		t.Fatalf("execCommand() error = %v", err)
	}
	if !called {
		t.Fatal("execCommand() did not call exec")
	}
}

func TestExecCommandExitCodeIsClassified(t *testing.T) {
	err := execCommand(context.Background(), func(_ context.Context, _, _ io.Writer, _ string, _ ...string) (int, error) {
		return 7, nil
	}, "ip", "link", "show")
	if !errors.Is(err, process.ErrExit) {
		t.Fatalf("execCommand() error = %v, want %v", err, process.ErrExit)
	}
}

func TestExecOutputTrimsWhitespace(t *testing.T) {
	out, err := execOutput(context.Background(), func(_ context.Context, stdout, _ io.Writer, _ string, _ ...string) (int, error) {
		_, _ = stdout.Write([]byte("  hello\n\n"))
		return 0, nil
	}, "echo", "hello")
	if err != nil {
		t.Fatalf("execOutput() error = %v", err)
	}
	if out != "hello" {
		t.Fatalf("execOutput() = %q, want %q", out, "hello")
	}
}

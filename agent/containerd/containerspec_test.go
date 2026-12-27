package containerd

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

func TestApplyProcessOptions(t *testing.T) {
	proc := &specs.Process{
		Env: []string{"A=base", "B=base"},
		Cwd: "/",
	}
	opts := &agent.ExecOptions{
		Env: map[string]string{
			"B": "set",
			"C": "set",
		},
		Workdir: "/app",
		User:    "1000:2000",
	}
	if err := applyProcessOptions(proc, opts); err != nil {
		t.Fatalf("applyProcessOptions() = %v", err)
	}
	want := []string{"A=base", "B=set", "C=set"}
	if !slices.Equal(proc.Env, want) {
		t.Errorf("Env = %v, want %v", proc.Env, want)
	}
	if proc.Cwd != "/app" {
		t.Errorf("Cwd = %q, want %q", proc.Cwd, "/app")
	}
	if proc.User.UID != 1000 || proc.User.GID != 2000 {
		t.Errorf("User = %d:%d, want 1000:2000", proc.User.UID, proc.User.GID)
	}
}

func TestApplyProcessOptionsEmpty(t *testing.T) {
	proc := &specs.Process{
		Env: []string{"A=base"},
		Cwd: "/",
		User: specs.User{
			UID: 5,
			GID: 6,
		},
	}
	if err := applyProcessOptions(proc, &agent.ExecOptions{}); err != nil {
		t.Fatalf("applyProcessOptions() = %v", err)
	}
	if !slices.Equal(proc.Env, []string{"A=base"}) || proc.Cwd != "/" || proc.User.UID != 5 || proc.User.GID != 6 {
		t.Errorf("process = %+v, want it unchanged", proc)
	}
}

func TestApplyProcessOptionsRejectsBadUser(t *testing.T) {
	proc := &specs.Process{}
	if err := applyProcessOptions(proc, &agent.ExecOptions{User: "root"}); !errors.Is(err, agent.ErrInvalidExecOptions) {
		t.Errorf("applyProcessOptions() = %v, want %v", err, agent.ErrInvalidExecOptions)
	}
}

func TestWithCommand(t *testing.T) {
	s := &specs.Spec{
		Process: &specs.Process{
			Terminal: true,
			Args:     []string{"serve"},
			Cwd:      "/",
		},
	}
	if err := withCommand("echo hi", agent.ExecOptions{Shell: "/bin/bash", Workdir: "/src"})(context.Background(), nil, nil, s); err != nil {
		t.Fatalf("withCommand() = %v", err)
	}
	want := []string{"/bin/bash", "-c", "echo hi"}
	if !slices.Equal(s.Process.Args, want) {
		t.Errorf("Args = %v, want %v", s.Process.Args, want)
	}
	if s.Process.Terminal {
		t.Error("Terminal = true, want false")
	}
	if s.Process.Cwd != "/src" {
		t.Errorf("Cwd = %q, want %q", s.Process.Cwd, "/src")
	}
}

func TestWithCommandDefaultShell(t *testing.T) {
	s := &specs.Spec{Process: &specs.Process{}}
	if err := withCommand("true", agent.ExecOptions{})(context.Background(), nil, nil, s); err != nil {
		t.Fatalf("withCommand() = %v", err)
	}
	if s.Process.Args[0] != defaultShell {
		t.Errorf("Args[0] = %q, want %q", s.Process.Args[0], defaultShell)
	}
}

func TestWithCommandRequired(t *testing.T) {
	s := &specs.Spec{
		Process: &specs.Process{
			Args: []string{"serve"},
		},
	}
	if err := withCommandRequired("img")(context.Background(), nil, nil, s); err != nil {
		t.Errorf("withCommandRequired() = %v, want nil", err)
	}
}

func TestWithCommandRequiredNoCommand(t *testing.T) {
	s := &specs.Spec{Process: &specs.Process{}}
	err := withCommandRequired("img")(context.Background(), nil, nil, s)
	if !errors.Is(err, ErrContainer) {
		t.Errorf("withCommandRequired() = %v, want %v", err, ErrContainer)
	}
	if got := crex.BlameOf(err); got != crex.BlameUser {
		t.Errorf("blame = %q, want %q", got, crex.BlameUser)
	}
}

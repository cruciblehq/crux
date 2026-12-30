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
		User: specs.User{
			UID: 1000,
			GID: 2000,
		},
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
}

func TestApplyProcessOptionsRefusesUserNotApplied(t *testing.T) {
	proc := &specs.Process{}
	if err := applyProcessOptions(proc, &agent.ExecOptions{User: "0"}); err != nil {
		t.Fatalf("applyProcessOptions() = %v, want nil for the user the process runs as", err)
	}
	err := applyProcessOptions(proc, &agent.ExecOptions{User: "1000"})
	if !errors.Is(err, agent.ErrInvalidExecOptions) {
		t.Errorf("applyProcessOptions() = %v, want %v", err, agent.ErrInvalidExecOptions)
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
		},
	}
	if err := withCommand("echo hi", "/bin/bash")(context.Background(), nil, nil, s); err != nil {
		t.Fatalf("withCommand() = %v", err)
	}
	want := []string{"/bin/bash", "-c", "echo hi"}
	if !slices.Equal(s.Process.Args, want) {
		t.Errorf("Args = %v, want %v", s.Process.Args, want)
	}
	if s.Process.Terminal {
		t.Error("Terminal = true, want false")
	}
}

func TestCommandOptions(t *testing.T) {
	container := agent.ExecOptions{
		Env: map[string]string{
			"A": "container",
			"B": "container",
		},
		Workdir: "/srv",
		User:    "1000",
	}
	command := agent.ExecOptions{
		Env: map[string]string{
			"B": "command",
		},
		Workdir: "/src",
	}
	got := commandOptions(container, command)
	if got.Env["A"] != "container" || got.Env["B"] != "command" {
		t.Errorf("Env = %v, want A from the container and B from the command", got.Env)
	}
	if got.Workdir != "/src" || got.User != "1000" || got.Shell != defaultShell {
		t.Errorf("options = %+v, want the command's workdir, the container's user, and the default shell", got)
	}
	if container.Env["B"] != "container" {
		t.Error("combining changed the container's environment")
	}
}

func TestCommandOptionsEmpty(t *testing.T) {
	got := commandOptions(agent.ExecOptions{}, agent.ExecOptions{})
	if got.Env != nil || got.Shell != defaultShell {
		t.Errorf("options = %+v, want no environment and the default shell", got)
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

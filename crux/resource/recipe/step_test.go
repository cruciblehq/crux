package recipe

import (
	"testing"

	"github.com/cruciblehq/crux/spec/manifest"
)

func TestExecOptionsStepOverridesState(t *testing.T) {
	state := &stageState{
		shell:   "/bin/bash",
		workdir: "/app",
		user:    "1000:1000",
		env:     map[string]string{"A": "1", "B": "2"},
	}
	step := &manifest.Step{
		Shell:   "/bin/zsh",
		Workdir: "/src",
		User:    "0:0",
		Env:     map[string]string{"B": "3"},
	}
	opts := execOptions(step, state)
	if opts.Shell != "/bin/zsh" {
		t.Errorf("Shell = %q, want %q", opts.Shell, "/bin/zsh")
	}
	if opts.Workdir != "/src" {
		t.Errorf("Workdir = %q, want %q", opts.Workdir, "/src")
	}
	if opts.User != "0:0" {
		t.Errorf("User = %q, want %q", opts.User, "0:0")
	}
	if opts.Env["A"] != "1" {
		t.Errorf("Env[A] = %q, want %q", opts.Env["A"], "1")
	}
	if opts.Env["B"] != "3" {
		t.Errorf("Env[B] = %q, want %q", opts.Env["B"], "3")
	}
	if state.env["B"] != "2" {
		t.Errorf("state env B = %q, want %q", state.env["B"], "2")
	}
}

func TestExecOptionsState(t *testing.T) {
	state := &stageState{
		shell:   "/bin/bash",
		workdir: "/app",
		user:    "1000:1000",
	}
	opts := execOptions(&manifest.Step{}, state)
	if opts.Shell != "/bin/bash" {
		t.Errorf("Shell = %q, want %q", opts.Shell, "/bin/bash")
	}
	if opts.Workdir != "/app" {
		t.Errorf("Workdir = %q, want %q", opts.Workdir, "/app")
	}
	if opts.User != "1000:1000" {
		t.Errorf("User = %q, want %q", opts.User, "1000:1000")
	}
}

func TestExecOptionsDefaultShell(t *testing.T) {
	opts := execOptions(&manifest.Step{}, &stageState{})
	if opts.Shell != defaultShell {
		t.Errorf("Shell = %q, want %q", opts.Shell, defaultShell)
	}
}

func TestExecOptionsStepEnvWithoutStateEnv(t *testing.T) {
	opts := execOptions(&manifest.Step{Env: map[string]string{"A": "1"}}, &stageState{})
	if opts.Env["A"] != "1" {
		t.Errorf("Env[A] = %q, want %q", opts.Env["A"], "1")
	}
}

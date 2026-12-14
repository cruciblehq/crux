package recipe

import (
	"testing"

	"github.com/cruciblehq/crux/spec/manifest"
)

func TestStepLabel(t *testing.T) {
	step := &manifest.Step{Run: "make"}
	step.Position.Line = 19
	if got, want := stepLabel("service", step), "[service:19]"; got != want {
		t.Errorf("stepLabel() = %q, want %q", got, want)
	}
}

func TestStepLabel_NoLine(t *testing.T) {
	if got, want := stepLabel("2", &manifest.Step{Run: "make"}), "[2]"; got != want {
		t.Errorf("stepLabel() = %q, want %q", got, want)
	}
}

func TestStepText_Run(t *testing.T) {
	if got, want := stepText(&manifest.Step{Run: "apt-get update"}), "run: apt-get update"; got != want {
		t.Errorf("stepText() = %q, want %q", got, want)
	}
}

func TestStepText_RunOfSeveralLines(t *testing.T) {
	if got, want := stepText(&manifest.Step{Run: "make\nmake test\n"}), "run: make ..."; got != want {
		t.Errorf("stepText() = %q, want %q", got, want)
	}
}

func TestStepText_Modifiers(t *testing.T) {
	step := &manifest.Step{
		Env: map[string]string{
			"PGPORT": "5432",
			"PGDATA": "/data",
		},
		Workdir: "/app",
	}
	if got, want := stepText(step), "env: PGDATA, PGPORT; workdir: /app"; got != want {
		t.Errorf("stepText() = %q, want %q", got, want)
	}
}

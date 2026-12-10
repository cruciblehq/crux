package main

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/cruxd/workload"
	specagent "github.com/cruciblehq/crux/spec/agent"
)

func TestParseCommandLineDefaults(t *testing.T) {
	cli, ctx, err := parseCommandLine(nil)
	if err != nil {
		t.Fatalf("parseCommandLine() = %v, want nil", err)
	}
	if ctx.Command() != "agent" {
		t.Errorf("Command() = %q, want %q", ctx.Command(), "agent")
	}
	if cli.Agent.Port != specagent.DefaultPort {
		t.Errorf("Port = %d, want %d", cli.Agent.Port, specagent.DefaultPort)
	}
	if cli.Agent.Enrollment != "" {
		t.Errorf("Enrollment = %q, want %q", cli.Agent.Enrollment, "")
	}
	if cli.Agent.NoLocalResources {
		t.Error("NoLocalResources = true, want false")
	}
}

func TestParseCommandLine(t *testing.T) {
	cli, ctx, err := parseCommandLine([]string{"--port", "9000", "--enrollment", "/etc/crucible/enrollment.json", "--no-local-resources"})
	if err != nil {
		t.Fatalf("parseCommandLine() = %v, want nil", err)
	}
	if ctx.Command() != "agent" {
		t.Errorf("Command() = %q, want %q", ctx.Command(), "agent")
	}
	if cli.Agent.Port != 9000 {
		t.Errorf("Port = %d, want %d", cli.Agent.Port, 9000)
	}
	if cli.Agent.Enrollment != "/etc/crucible/enrollment.json" {
		t.Errorf("Enrollment = %q, want %q", cli.Agent.Enrollment, "/etc/crucible/enrollment.json")
	}
	if !cli.Agent.NoLocalResources {
		t.Error("NoLocalResources = false, want true")
	}
}

func TestParseCommandLineCompanion(t *testing.T) {
	_, ctx, err := parseCommandLine([]string{workload.CompanionCommand})
	if err != nil {
		t.Fatalf("parseCommandLine() = %v, want nil", err)
	}
	if ctx.Command() != workload.CompanionCommand {
		t.Errorf("Command() = %q, want %q", ctx.Command(), workload.CompanionCommand)
	}
}

func TestParseCommandLinePortOutOfRange(t *testing.T) {
	if _, _, err := parseCommandLine([]string{"--port", "0"}); !errors.Is(err, ErrInvalidPort) {
		t.Errorf("parseCommandLine() = %v, want %v", err, ErrInvalidPort)
	}
}

func TestParseCommandLineUnknownFlag(t *testing.T) {
	if _, _, err := parseCommandLine([]string{"--unknown"}); err == nil {
		t.Error("parseCommandLine() = nil, want an error")
	}
}

package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/cruciblehq/crux/agent"
)

func parseOptions(args []string) (options, error) {
	var opts options
	parser, err := kong.New(&opts, parserOptions()...)
	if err != nil {
		return options{}, err
	}
	_, err = parser.Parse(args)
	return opts, err
}

func cruxwFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cruxw")
	if err := os.WriteFile(path, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseOptionsDefaults(t *testing.T) {
	cruxw := cruxwFile(t)
	opts, err := parseOptions([]string{"--cruxw", cruxw})
	if err != nil {
		t.Fatalf("parseOptions() = %v, want nil", err)
	}
	if opts.Port != agent.DefaultPort {
		t.Errorf("Port = %d, want %d", opts.Port, agent.DefaultPort)
	}
	if opts.Enrollment != "" {
		t.Errorf("Enrollment = %q, want %q", opts.Enrollment, "")
	}
	if opts.Cruxw != cruxw {
		t.Errorf("Cruxw = %q, want %q", opts.Cruxw, cruxw)
	}
	if opts.NoLocalResources {
		t.Error("NoLocalResources = true, want false")
	}
}

func TestParseOptions(t *testing.T) {
	opts, err := parseOptions([]string{"--port", "9000", "--enrollment", "/etc/crucible/enrollment.json", "--cruxw", cruxwFile(t), "--no-local-resources"})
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

func TestParseOptionsMissingCruxw(t *testing.T) {
	if _, err := parseOptions(nil); err == nil {
		t.Error("parseOptions() = nil, want an error")
	}
}

func TestParseOptionsCruxwNotFound(t *testing.T) {
	if _, err := parseOptions([]string{"--cruxw", filepath.Join(t.TempDir(), "missing")}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("parseOptions() = %v, want %v", err, os.ErrNotExist)
	}
}

func TestParseOptionsPortOutOfRange(t *testing.T) {
	if _, err := parseOptions([]string{"--port", "0", "--cruxw", cruxwFile(t)}); !errors.Is(err, errInvalidPort) {
		t.Errorf("parseOptions() = %v, want %v", err, errInvalidPort)
	}
}

func TestParseOptionsUnknownFlag(t *testing.T) {
	if _, err := parseOptions([]string{"--unknown", "--cruxw", cruxwFile(t)}); err == nil {
		t.Error("parseOptions() = nil, want an error")
	}
}

func TestParseOptionsLogFlags(t *testing.T) {
	opts, err := parseOptions([]string{"--cruxw", cruxwFile(t), "-d", "-v", "--json"})
	if err != nil {
		t.Fatalf("parseOptions() = %v, want nil", err)
	}
	if !opts.Log.Debug || !opts.Log.Verbose || !opts.Log.JSON || opts.Log.Quiet {
		t.Errorf("Log = %+v, want debug, verbose, and JSON", opts.Log)
	}
}

func TestLogFlagsArgs(t *testing.T) {
	got := logFlags{Verbose: true, JSON: true}.args()
	if want := []string{"--verbose", "--json"}; !slices.Equal(got, want) {
		t.Errorf("args() = %q, want %q", got, want)
	}
}

func TestLogFlagsArgsNone(t *testing.T) {
	if got := (logFlags{}).args(); len(got) != 0 {
		t.Errorf("args() = %q, want none", got)
	}
}

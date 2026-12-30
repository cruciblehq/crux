package main

import (
	"testing"

	"github.com/alecthomas/kong"
	"github.com/cruciblehq/crux/cmd/logflags"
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

func TestParseOptionsDefaults(t *testing.T) {
	opts, err := parseOptions(nil)
	if err != nil {
		t.Fatalf("parseOptions() = %v, want nil", err)
	}
	if opts.Log != (logflags.Flags{}) {
		t.Errorf("Log = %+v, want no flags set", opts.Log)
	}
}

func TestParseOptionsLogFlags(t *testing.T) {
	opts, err := parseOptions([]string{"-q", "--json"})
	if err != nil {
		t.Fatalf("parseOptions() = %v, want nil", err)
	}
	if !opts.Log.Quiet || !opts.Log.JSON || opts.Log.Debug || opts.Log.Verbose {
		t.Errorf("Log = %+v, want quiet and JSON", opts.Log)
	}
}

func TestParseOptionsUnknownFlag(t *testing.T) {
	if _, err := parseOptions([]string{"--unknown"}); err == nil {
		t.Error("parseOptions() = nil, want an error")
	}
}

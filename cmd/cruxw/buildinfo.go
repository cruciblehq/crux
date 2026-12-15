package main

import (
	"strconv"

	"github.com/cruciblehq/crux/cmd/buildinfo"
)

// Values set at link time with -ldflags "-X".
var (
	version   = ""      // Version number (e.g., "1.2.3").
	stage     = ""      // Development stage or git branch (e.g., "main").
	gitCommit = ""      // Git commit hash (e.g., "a1b2c3d4").
	debug     = "false" // Whether debug mode is enabled.
	quiet     = "false" // Whether quiet mode is enabled.
)

// Build identity of this binary.
var buildInfo = buildinfo.New(version, stage, gitCommit)

// Whether debug mode was enabled at link time. Values that do not parse are false.
var debugBuild, _ = strconv.ParseBool(debug)

// Whether quiet mode was enabled at link time. Values that do not parse are false.
var quietBuild, _ = strconv.ParseBool(quiet)

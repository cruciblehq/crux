package main

import "github.com/cruciblehq/crux/buildinfo"

// Values set at link time with -ldflags "-X".
var (
	version   = "" // Version number (e.g., "1.2.3").
	stage     = "" // Development stage or git branch (e.g., "main").
	gitCommit = "" // Git commit hash (e.g., "a1b2c3d4").
)

// Build identity of this binary.
var Build = buildinfo.New(version, stage, gitCommit)

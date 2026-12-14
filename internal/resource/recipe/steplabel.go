package recipe

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/cruciblehq/crux/spec/manifest"
)

// Returns the label of step in the stage named stage: the stage and the line
// of the step in the manifest, such as "[service:19]", or only the stage when
// the line is unknown.
func stepLabel(stage string, step *manifest.Step) string {
	if step.Position.Line == 0 {
		return fmt.Sprintf("[%s]", stage)
	}
	return fmt.Sprintf("[%s:%d]", stage, step.Position.Line)
}

// Returns the step as written, on one line: its operation, or its modifiers
// when it has none.
//
// Only the first line of a command that spans several is kept.
func stepText(step *manifest.Step) string {
	switch {
	case step.Run != "":
		return fmt.Sprintf("run: %s", firstLine(step.Run))
	case step.Copy != "":
		return fmt.Sprintf("copy: %s", step.Copy)
	case step.Unpack != "":
		return fmt.Sprintf("unpack: %s", step.Unpack)
	}
	var parts []string
	if step.Platform != "" {
		parts = append(parts, fmt.Sprintf("platform: %s", step.Platform))
	}
	if step.Shell != "" {
		parts = append(parts, fmt.Sprintf("shell: %s", step.Shell))
	}
	if len(step.Env) > 0 {
		parts = append(parts, fmt.Sprintf("env: %s", strings.Join(slices.Sorted(maps.Keys(step.Env)), ", ")))
	}
	if step.Workdir != "" {
		parts = append(parts, fmt.Sprintf("workdir: %s", step.Workdir))
	}
	if step.User != "" {
		parts = append(parts, fmt.Sprintf("user: %s", step.User))
	}
	return strings.Join(parts, "; ")
}

// Returns the first line of s, followed by "..." when s has more.
func firstLine(s string) string {
	line, rest, more := strings.Cut(strings.TrimSpace(s), "\n")
	if more && strings.TrimSpace(rest) != "" {
		return fmt.Sprintf("%s ...", line)
	}
	return line
}

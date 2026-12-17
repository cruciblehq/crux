package crex

import (
	"fmt"
	"strings"
)

// One part of where in a structure a failure was found, such as "stage 2".
type segment struct {
	label string // What type of entry the part names, such as "stage".
	value string // Which one: an ordinal or a name.
	named bool   // Whether value is a name, which shows quoted and is private in reports.
}

// Returns path as a breadcrumb like `stage 2 > step "build"`.
//
// With redacted set, names are replaced by a marker, since they may be the
// user's data.
func pathText(path []segment, redacted bool) string {
	var b strings.Builder
	for i, seg := range path {
		if i > 0 {
			b.WriteString(" > ")
		}
		b.WriteString(seg.label)
		b.WriteByte(' ')
		switch {
		case seg.named && redacted:
			b.WriteString(redactedMarker)
		case seg.named:
			fmt.Fprintf(&b, "%q", seg.value)
		default:
			b.WriteString(seg.value)
		}
	}
	return b.String()
}

// Returns text followed by path's breadcrumb, as in `text (at stage 2)`.
func appendBreadcrumb(text string, path []segment) string {
	if len(path) == 0 {
		return text
	}
	if text == "" {
		return fmt.Sprintf("(at %s)", pathText(path, false))
	}
	return fmt.Sprintf("%s (at %s)", text, pathText(path, false))
}

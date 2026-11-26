package reference

import "regexp"

// Longest label, the length limit of a DNS label.
const MaxLabelLength = 63

// Describes the label rule, for error messages about a value that breaks it.
const LabelRule = "1 to 63 lowercase letters and digits, starting with a letter, optionally separated by single hyphens"

// Lowercase letters and digits, starting with a letter, optionally separated
// by single hyphens.
var labelPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

// Whether s is a label, as described by [LabelRule].
//
// Namespaces, resource names, registry names, composition slugs, slice IDs,
// and worker names are labels, so they are safe in host names, file names,
// cgroup paths, and containerd namespaces.
func IsLabel(s string) bool {
	return len(s) <= MaxLabelLength && labelPattern.MatchString(s)
}

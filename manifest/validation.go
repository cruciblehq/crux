package manifest

import (
	"regexp"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// Longest ID or name of an entry in a blueprint, plan, or recipe.
//
// Instances use IDs in host names, so they fit a DNS label.
const MaxIDLength = 63

// Rule of IDs and names of entries, for error messages.
const IDRule = "1 to 63 lowercase letters and digits, starting with a letter, optionally separated by single hyphens"

// Rule of parameter names, for error messages.
const paramNameRule = "lowercase letters, digits, and underscores, starting with a letter"

// Rule of variable names, for error messages.
const varNameRule = "letters, digits, and underscores, not starting with a digit"

// Matches an ID or name of an entry in a blueprint, plan, or recipe.
//
// Instances use these in host names, file names, cgroup paths, and containerd
// namespaces, so they are lowercase letters and digits, starting with a letter,
// optionally separated by single hyphens.
var idPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

// Matches a parameter name, also used for argument keys and the schema default.
//
// Accepts lowercase letters, digits, and underscores, starting with a letter.
// Examples: "foo", "bar_baz", "x1".
var paramNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Matches a variable name as POSIX shells accept it.
//
// Accepts letters, digits, and underscores, not starting with a digit.
// Examples: "PATH", "DB_URL", "_private".
var varNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Matches a valid platform selector in os/arch format.
//
// Accepts the standard os/arch[/variant] format used by OCI and Docker.
// Examples: "linux/amd64", "linux/arm64", "linux/arm64/v8".
var platformPattern = regexp.MustCompile(`^[a-z][a-z0-9]*/[a-z][a-z0-9_/]*$`)

// Matches a valid URL path for a route pattern.
//
// Must start with a forward slash and contain only unreserved path characters:
// letters, digits, hyphens, underscores, dots, tildes, and forward slashes.
// Query strings and fragments are not permitted. Consecutive slashes match
// here and are rejected by [validateRoutePattern].
var routePattern = regexp.MustCompile(`^/[a-zA-Z0-9\-._~/]*$`)

// Checks that s is a parameter name.
//
// Fails with [ErrInvalidParamName] when it is not.
func validateParamName(s string) error {
	if !paramNamePattern.MatchString(s) {
		return crex.Newf(ErrInvalidParamName, "parameter name %q must be %s", s, paramNameRule)
	}
	return nil
}

// Checks that s is a variable name.
//
// Fails with [ErrInvalidVarName] when it is not.
func validateVarName(s string) error {
	if !varNamePattern.MatchString(s) {
		return crex.Newf(ErrInvalidVarName, "variable name %q must be %s", s, varNameRule)
	}
	return nil
}

// Checks that s is a platform selector in os/arch format.
//
// Fails with [ErrInvalidPlatform] when it is not.
func validatePlatform(s string) error {
	if !platformPattern.MatchString(s) {
		return crex.Newf(ErrInvalidPlatform, "platform %q must be written as os/arch or os/arch/variant in lowercase", s)
	}
	return nil
}

// Checks that s is a route pattern.
//
// Rejects an empty string, a pattern that does not start with "/", a pattern
// that contains "//", and a pattern with query or fragment markers. Fails with
// [ErrInvalidRoutePattern] when s is not valid.
func validateRoutePattern(s string) error {
	if !routePattern.MatchString(s) {
		return crex.Newf(ErrInvalidRoutePattern, "route pattern %q must start with a slash and contain only letters, digits, and the characters -._~/", s)
	}
	if strings.Contains(s, "//") {
		return crex.Newf(ErrInvalidRoutePattern, "route pattern %q must not contain consecutive slashes", s)
	}
	return nil
}

// Whether s is an ID or name of an entry, as [IDRule] describes.
func IsID(s string) bool {
	return len(s) <= MaxIDLength && idPattern.MatchString(s)
}

// Checks that s is a service ID.
//
// Fails with [ErrInvalidServiceID] when it is not.
func ValidateServiceID(s string) error {
	if !IsID(s) {
		return crex.Newf(ErrInvalidServiceID, "service ID %q must be %s", s, IDRule)
	}
	return nil
}

// Checks that s is an environment ID.
//
// Fails with [ErrInvalidEnvID] when it is not.
func validateEnvID(s string) error {
	if !IsID(s) {
		return crex.Newf(ErrInvalidEnvID, "environment ID %q must be %s", s, IDRule)
	}
	return nil
}

// Checks that s is a stage name.
//
// Fails with [ErrInvalidStageName] when it is not.
func validateStageName(s string) error {
	if !IsID(s) {
		return crex.Newf(ErrInvalidStageName, "stage name %q must be %s", s, IDRule)
	}
	return nil
}

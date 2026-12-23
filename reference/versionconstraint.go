package reference

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

var (

	// Matches version numbers with optional prefix and prerelease. Prerelease
	// identifiers are accepted by the pattern and checked afterward.
	versionPattern = regexp.MustCompile(`^v?(\d+)(?:\.(\d+))?(?:\.(\d+))?(?:-([a-zA-Z0-9.-]+))?$`)

	// Matches version operators.
	operatorPattern = regexp.MustCompile(`^(>=|<=|!=|>|<|=|~|\^)?(.+)$`)
)

// Represents a semantic version constraint.
//
// A version constraint defines a set of acceptable versions using comparison
// operators, ranges, and wildcards. Multiple constraint groups can be combined
// with OR logic (|| operator), while constraints within a group use AND logic
// (space-separated).
type VersionConstraint struct {
	constraints []constraintGroup // Groups joined by OR.
}

// Returns the canonical string representation.
//
// The canonical form normalizes whitespace and expands shorthand notations.
// Note that the order of OR groups is preserved from parsing, so semantically
// equivalent constraints may produce different strings.
func (vc *VersionConstraint) String() string {
	if vc == nil || len(vc.constraints) == 0 {
		return ""
	}
	parts := make([]string, len(vc.constraints))
	for i, g := range vc.constraints {
		parts[i] = g.String()
	}
	return strings.Join(parts, " || ")
}

// Whether this constraint represents a single exact version.
func (vc *VersionConstraint) IsExact() bool {
	_, ok := vc.ExactVersion()
	return ok
}

// Extracts the exact semantic version from an equality constraint.
//
// Returns false when the constraint is not a single exact version. Range
// expressions like ">=1.0.0 <2.0.0" or wildcards are not exact versions.
func (vc *VersionConstraint) ExactVersion() (*Version, bool) {
	if vc == nil || len(vc.constraints) == 0 {
		return nil, false
	}
	if len(vc.constraints) != 1 {
		return nil, false
	}
	group := vc.constraints[0]
	if len(group.constraints) != 1 {
		return nil, false
	}

	c := group.constraints[0]
	if c.operator != opEqual {
		return nil, false
	}
	if !c.minorSet || !c.patchSet {
		return nil, false
	}

	return &Version{
		Major:      c.major,
		Minor:      c.minor,
		Patch:      c.patch,
		Prerelease: c.prerelease,
	}, true
}

// Whether a specific version satisfies this constraint.
//
// Parses the version string and checks it against all constraint groups.
// Returns true if any group matches (OR logic between groups).
func (vc *VersionConstraint) Matches(version string) (bool, error) {
	v, err := ParseVersion(version)
	if err != nil {
		return false, err
	}

	return vc.MatchesVersion(v)
}

// Whether a specific Version satisfies this constraint.
//
// Checks the Version against all constraint groups. Returns true if any group
// matches (OR logic between groups).
func (vc *VersionConstraint) MatchesVersion(v *Version) (bool, error) {
	for _, group := range vc.constraints {
		if group.matches(v) {
			return true, nil
		}
	}

	return false, nil
}

// Intersects this constraint with another, returning a new constraint that
// matches only versions satisfying both.
//
// The intersection is computed by combining each constraint group from this
// constraint with each group from the other using AND logic, then joining
// all combinations with OR logic. Groups are not simplified.
//
// For example, if this = "(>=1.0.0 <2.0.0) || (>=3.0.0 <4.0.0)" and
// other = "(>=1.5.0 <3.5.0)", the result matches the same versions as
// "(>=1.5.0 <2.0.0) || (>=3.0.0 <3.5.0)".
//
// Combined groups that fail validation are dropped. Returns [ErrInvalidVersionConstraint]
// when no group remains, and [ErrMissingVersionConstraint] when either
// constraint is nil. It does not check whether a combined group can match any
// version, so the result may match nothing.
func (vc *VersionConstraint) Intersect(other *VersionConstraint) (*VersionConstraint, error) {
	if vc == nil || other == nil {
		return nil, ErrMissingVersionConstraint
	}

	var intersectedGroups []constraintGroup
	for _, g1 := range vc.constraints {
		for _, g2 := range other.constraints {
			combined := constraintGroup{
				constraints: append(append([]constraint{}, g1.constraints...), g2.constraints...),
			}

			if err := validateConstraintGroup(combined); err != nil {
				continue // Skip invalid combinations rather than failing entirely
			}

			intersectedGroups = append(intersectedGroups, combined)
		}
	}

	if len(intersectedGroups) == 0 {
		return nil, crex.Newf(ErrInvalidVersionConstraint, "version constraints %q and %q have no common versions", vc, other)
	}

	return &VersionConstraint{constraints: intersectedGroups}, nil
}

// Parses a version constraint string.
//
// Supports exact versions (1.2.3, =1.2.3), comparison operators (>, >=, <, <=,
// !=), hyphen ranges (1.2.3 - 2.0.0), wildcards (1.x, 1.2.x), tilde constraints
// (~1.2.3 for patch-level changes), caret constraints (^1.2.3 for minor-level
// changes), and logical operators (|| for OR, space for AND). A prerelease is
// allowed only in an exact version (1.2.3-alpha.1, =1.2.3-alpha.1), which then
// matches only that prerelease.
//
// Hyphen ranges are expanded during parsing into >= and <= constraints. For
// example, "1.2.3 - 2.0.0" becomes ">=1.2.3 <=2.0.0".
//
// Crucible requires all version ranges to have explicit upper bounds. Unbounded
// constraints like ">=1.0.0" or ">1.0.0" are rejected unless paired with an
// upper bound such as "<2.0.0".
func ParseVersionConstraint(s string) (*VersionConstraint, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, crex.Newf(ErrInvalidVersionConstraint, "the version constraint is empty")
	}

	vc := &VersionConstraint{}

	orParts := strings.Split(s, "||")
	for _, orPart := range orParts {
		orPart = strings.TrimSpace(orPart)
		if orPart == "" {
			return nil, crex.Newf(ErrInvalidVersionConstraint, "version constraint %q has nothing on one side of ||", s)
		}

		group, err := parseConstraintGroup(orPart)
		if err != nil {
			return nil, err
		}
		vc.constraints = append(vc.constraints, group)
	}

	if len(vc.constraints) == 0 {
		return nil, crex.Newf(ErrInvalidVersionConstraint, "version constraint %q has no constraints", s)
	}

	return vc, nil
}

// Parses space-separated AND constraints.
//
// Hyphen ranges are detected and expanded into >= and <= constraints. Multiple
// hyphen ranges and combinations with other constraints are supported. For
// example, "1.0.0 - 2.0.0 3.0.0 - 4.0.0 !=1.5.0" is valid.
func parseConstraintGroup(s string) (constraintGroup, error) {
	tokens := strings.Fields(s)
	if len(tokens) == 0 {
		return constraintGroup{}, crex.Newf(ErrInvalidVersionConstraint, "version constraint group %q has no constraints", s)
	}

	constraints, err := parseAllTokens(tokens)
	if err != nil {
		return constraintGroup{}, err
	}

	group := constraintGroup{constraints: constraints}

	if err := validateConstraintGroup(group); err != nil {
		return constraintGroup{}, err
	}

	return group, nil
}

// Whether a token is a hyphen range operator.
func isHyphenOperator(token string) bool {
	return token == "-"
}

// Parses tokens into constraints, expanding hyphen ranges.
//
// When a hyphen token is encountered, the preceding token becomes the lower
// bound (>=) and the following token becomes the upper bound (<=). Multiple
// hyphen ranges are supported.
func parseAllTokens(tokens []string) ([]constraint, error) {
	if len(tokens) == 0 {
		return nil, nil
	}

	if err := validateAllHyphenPositions(tokens); err != nil {
		return nil, err
	}

	var constraints []constraint
	i := 0

	for i < len(tokens) {
		if i+2 < len(tokens) && isHyphenOperator(tokens[i+1]) {
			bounds, err := parseHyphenRange(tokens[i], tokens[i+2])
			if err != nil {
				return nil, err
			}
			constraints = append(constraints, bounds...)
			i += 3
			continue
		}

		c, err := parseConstraint(tokens[i])
		if err != nil {
			return nil, err
		}
		constraints = append(constraints, c)
		i++
	}

	return constraints, nil
}

// Parses the hyphen range "lower - upper" into a >= constraint on lower and a
// <= constraint on upper.
func parseHyphenRange(lower, upper string) ([]constraint, error) {
	from, err := parseRangeBound(opGreaterEqual, lower)
	if err != nil {
		return nil, err
	}
	to, err := parseRangeBound(opLessEqual, upper)
	if err != nil {
		return nil, err
	}
	return []constraint{from, to}, nil
}

// Validates that hyphen tokens are in valid positions.
//
// A hyphen must have a version token before and after it. Consecutive hyphens,
// leading hyphens, and trailing hyphens are invalid.
func validateAllHyphenPositions(tokens []string) error {
	for i, token := range tokens {
		if !isHyphenOperator(token) {
			continue
		}
		if err := validateHyphen(tokens, i); err != nil {
			return err
		}
	}
	return nil
}

// Validates the hyphen at index i of tokens, which needs a bare version on
// each side.
func validateHyphen(tokens []string, i int) error {
	if i == 0 {
		return crex.Newf(ErrInvalidVersionConstraint, "version range %q starts with a hyphen", strings.Join(tokens, " "))
	}

	if i == len(tokens)-1 {
		return crex.Newf(ErrInvalidVersionConstraint, "version range %q ends with a hyphen", strings.Join(tokens, " "))
	}

	if isHyphenOperator(tokens[i-1]) || isHyphenOperator(tokens[i+1]) {
		return crex.Newf(ErrInvalidVersionConstraint, "version range %q has two hyphens in a row", strings.Join(tokens, " "))
	}

	if startsWithOperator(tokens[i-1]) {
		return crex.Newf(ErrInvalidVersionConstraint, "range bound %q of a hyphen range must not have an operator", tokens[i-1])
	}

	if startsWithOperator(tokens[i+1]) {
		return crex.Newf(ErrInvalidVersionConstraint, "range bound %q of a hyphen range must not have an operator", tokens[i+1])
	}

	return nil
}

// Whether a string starts with a version operator.
func startsWithOperator(s string) bool {
	if len(s) == 0 {
		return false
	}
	switch s[0] {
	case '>', '<', '=', '!', '~', '^':
		return true
	}
	return false
}

// Parses a version as a range bound with the given operator.
//
// Range bounds must be bare versions without operators. Wildcards are not
// allowed in range bounds.
func parseRangeBound(op, version string) (constraint, error) {
	if startsWithOperator(version) {
		return constraint{}, crex.Newf(ErrInvalidVersionConstraint, "range bound %q must not have an operator", version)
	}

	if strings.Contains(version, "x") || strings.Contains(version, "X") {
		return constraint{}, crex.Newf(ErrInvalidVersionConstraint, "range bound %q must not have a wildcard", version)
	}

	return parseSingleConstraint(op, version)
}

// Parses a single constraint expression.
//
// Handles bare versions (1.2.3), versions with operators (>=1.0.0), and
// wildcard versions (1.x, 1.2.x). Bare wildcards (*) are not allowed.
func parseConstraint(s string) (constraint, error) {
	if s == "*" {
		return constraint{}, crex.Newf(ErrInvalidVersionConstraint, "version constraint %q matches every version, which is not allowed", s)
	}

	// Handle x wildcards
	if strings.HasSuffix(s, ".x") || strings.HasSuffix(s, ".X") {
		return parseWildcard(s)
	}

	// Extract operator
	match := operatorPattern.FindStringSubmatch(s)
	if match == nil {
		return constraint{}, crex.Newf(ErrInvalidVersionConstraint, "version constraint %q has no version after its operator", s)
	}

	op := match[1]
	version := match[2]

	if op == "" {
		op = opEqual
	}

	return parseSingleConstraint(op, version)
}

// Parses a version string with the given operator.
//
// If the version contains wildcards (x or X), delegates to parseWildcard.
// Otherwise, extracts major, minor, patch, and prerelease components.
func parseSingleConstraint(op, version string) (constraint, error) {
	core, _, _ := strings.Cut(version, "-")
	if strings.Contains(core, "x") || strings.Contains(core, "X") {
		return parseWildcard(fmt.Sprintf("%s%s", op, version))
	}

	match := versionPattern.FindStringSubmatch(version)
	if match == nil {
		return constraint{}, crex.Newf(ErrInvalidVersionConstraint, "version %q in a constraint must be written as major, major.minor, or major.minor.patch", version)
	}

	c := constraint{operator: op}
	if err := c.setAllNumbers(match, version); err != nil {
		return constraint{}, err
	}
	if match[4] != "" {
		if err := c.setPrerelease(match[4], version); err != nil {
			return constraint{}, err
		}
	}
	return c, nil
}

// Sets c's major, minor, and patch numbers from match, the submatches of
// [versionPattern] in version. The minor and patch numbers may be missing.
func (c *constraint) setAllNumbers(match []string, version string) error {
	major, err := strconv.Atoi(match[1])
	if err != nil {
		return crex.Newf(ErrInvalidVersionConstraint, "major version %q in %q is not a number", match[1], version)
	}
	c.major = major

	if match[2] != "" {
		minor, err := strconv.Atoi(match[2])
		if err != nil {
			return crex.Newf(ErrInvalidVersionConstraint, "minor version %q in %q is not a number", match[2], version)
		}
		c.minor = minor
		c.minorSet = true
	}

	if match[3] != "" {
		patch, err := strconv.Atoi(match[3])
		if err != nil {
			return crex.Newf(ErrInvalidVersionConstraint, "patch version %q in %q is not a number", match[3], version)
		}
		c.patch = patch
		c.patchSet = true
	}
	return nil
}

// Sets c's prerelease, from version, to prerelease. Only an exact verison may
// have one.
func (c *constraint) setPrerelease(prerelease, version string) error {
	if c.operator != opEqual || !c.patchSet {
		return crex.Newf(ErrInvalidVersionConstraint, "version %q has a prerelease, which only an exact version such as 1.2.3-alpha.1 may have", version)
	}
	if !prereleasePattern.MatchString(prerelease) {
		return crex.Newf(ErrInvalidVersionConstraint, "prerelease %q must be %s", prerelease, prereleaseRule)
	}
	c.prerelease = prerelease
	return nil
}

// Validates that a wildcard expression has the correct format.
//
// Valid formats are "1.x" and "1.2.x", where x represents any value for that
// component and all subsequent components. Invalid formats include bare
// wildcards (x, X), multiple wildcards (1.x.x), and wildcards not at the end
// (x.1).
func validateWildcardFormat(s string) error {

	if s == "" || s == "x" || s == "X" {
		return crex.Newf(ErrInvalidVersionConstraint, "wildcard version %q has no major version, as in 1.x", s)
	}

	xCount := strings.Count(s, ".x") + strings.Count(s, ".X")
	dotCount := strings.Count(s, ".")

	if xCount > 1 || (xCount == 1 && dotCount > 2) {
		return crex.Newf(ErrInvalidVersionConstraint, "wildcard version %q must have one wildcard at the end, as in 1.x or 1.2.x", s)
	}

	return nil
}

// Parses a wildcard version.
//
// Wildcards are treated as equality constraints on the specified components.
// For example, "1.x" matches any version with major version 1, and "1.2.x"
// matches any version with major 1 and minor 2. Operators are not allowed
// with wildcards.
func parseWildcard(s string) (constraint, error) {
	s, err := stripWildcardOperator(s)
	if err != nil {
		return constraint{}, err
	}
	if err := validateWildcardFormat(s); err != nil {
		return constraint{}, err
	}
	// Validation leaves one wildcard at most, and only at the end.
	s = strings.TrimSuffix(s, ".x")
	s = strings.TrimSuffix(s, ".X")
	return parseAllWildcardParts(strings.Split(s, "."))
}

// Returns s without its = operator. A wildcard takes no other operator.
func stripWildcardOperator(s string) (string, error) {
	if len(s) == 0 {
		return s, nil
	}
	switch s[0] {
	case '>', '<', '!', '~', '^':
		return "", crex.Newf(ErrInvalidVersionConstraint, "wildcard version %q must not have an operator", s)
	case '=':
		return s[1:], nil
	}
	return s, nil
}

// Returns the equality constraint on the major and the optional minor version
// that parts, the numbers before a wildcard, give.
func parseAllWildcardParts(parts []string) (constraint, error) {
	c := constraint{operator: opEqual}
	if len(parts) >= 1 && parts[0] != "" {
		major, err := strconv.Atoi(parts[0])
		if err != nil {
			return c, crex.Newf(ErrInvalidVersionConstraint, "major version %q of a wildcard version is not a number", parts[0])
		}
		c.major = major
	}
	if len(parts) >= 2 && parts[1] != "" {
		minor, err := strconv.Atoi(parts[1])
		if err != nil {
			return c, crex.Newf(ErrInvalidVersionConstraint, "minor version %q of a wildcard version is not a number", parts[1])
		}
		c.minor = minor
		c.minorSet = true
	}
	return c, nil
}

// Whether the operator requires an explicit upper bound.
//
// The > and >= operators create unbounded ranges that would match any future
// version without limit. Crucible requires these to be paired with an upper
// bound to prevent unintended compatibility with breaking changes.
func requiresUpperBound(op string) bool {
	return op == opGreater || op == opGreaterEqual
}

// Whether the operator provides an implicit upper bound.
//
// Equality (=), less-than (<, <=), tilde (~), and caret (^)
// operators all constrain the upper version either explicitly or implicitly.
// Hyphen ranges are expanded before validation, so <= appears directly.
func hasUpperBound(op string) bool {
	switch op {
	case opEqual, opLess, opLessEqual, opTilde, opCaret:
		return true
	}
	return false
}

// Validates that a constraint group has proper upper bounds.
//
// Crucible requires all version ranges to have explicit upper bounds to prevent
// unintended compatibility with future major versions. A constraint like
// ">=1.0.0" alone is invalid because it would match version 2.0.0 and beyond,
// which may contain breaking changes.
func validateConstraintGroup(g constraintGroup) error {
	needsUpper := false
	hasUpper := false

	for _, c := range g.constraints {
		if requiresUpperBound(c.operator) {
			needsUpper = true
		}
		if hasUpperBound(c.operator) {
			hasUpper = true
		}
	}

	if needsUpper && !hasUpper {
		return crex.Newf(ErrInvalidVersionConstraint, "version constraint %q has no upper bound, such as <2.0.0", g.String())
	}

	return nil
}

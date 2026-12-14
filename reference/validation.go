package reference

import (
	"regexp"

	"github.com/cruciblehq/crux/utils/crex"
)

// Longest namespace or resource name.
const maxNameLength = 63

// Rule of namespaces and resource names, for error messages.
const nameRule = "1 to 63 lowercase letters and digits, starting with a letter, optionally separated by single hyphens"

var (
	typePattern = regexp.MustCompile(`^[a-z]+$`)                        // Resource type: lowercase letters only.
	namePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`) // Namespace or resource name.
)

// Checks that typ is a valid resource type.
//
// A resource type contains only lowercase letters. Returns an error wrapping
// [ErrInvalidType] when it does not.
func ValidateType(typ string) error {
	if !typePattern.MatchString(typ) {
		return crex.Newf(ErrInvalidType, "resource type %q must contain only lowercase letters", typ)
	}
	return nil
}

// Checks that namespace is a valid namespace.
//
// Returns an error wrapping [ErrInvalidNamespace] when it is not.
func ValidateNamespace(namespace string) error {
	if len(namespace) > maxNameLength || !namePattern.MatchString(namespace) {
		return crex.Newf(ErrInvalidNamespace, "namespace %q must be %s", namespace, nameRule)
	}
	return nil
}

// Checks that name is a valid resource name.
//
// Returns an error wrapping [ErrInvalidName] when it is not.
func ValidateName(name string) error {
	if len(name) > maxNameLength || !namePattern.MatchString(name) {
		return crex.Newf(ErrInvalidName, "resource name %q must be %s", name, nameRule)
	}
	return nil
}

package manifest

import "github.com/cruciblehq/crux/utils/crex"

// Represents the type of a Crucible resource.
type ResourceType string

// Known resource types.
const (
	TypeMachine   ResourceType = "machine"   // Machine resource type.
	TypeRuntime   ResourceType = "runtime"   // Runtime resource type.
	TypeService   ResourceType = "service"   // Service resource type.
	TypeInterface ResourceType = "interface" // Interface resource type.
	TypeTemplate  ResourceType = "template"  // Template resource type.
	TypeWidget    ResourceType = "widget"    // Widget resource type.
	TypeBlueprint ResourceType = "blueprint" // Blueprint resource type.
)

// Converts a string to a resource type, returning an error if invalid.
func ParseResourceType(s string) (ResourceType, error) {
	switch ResourceType(s) {
	case TypeMachine, TypeRuntime, TypeService, TypeInterface, TypeTemplate, TypeWidget, TypeBlueprint:
		return ResourceType(s), nil
	default:
		return "", unknownResourceTypeError(ErrInvalidResourceType, s)
	}
}

// Whether a resource of type t can be deployed on its own. A service deployed
// on its own runs in a blueprint named after it.
func (t ResourceType) Deployable() bool {
	return t == TypeBlueprint || t == TypeService
}

// Returns the error for s, which is not a known resource type, classified by
// sentinel, the sentinel of the caller's subject.
func unknownResourceTypeError(sentinel error, s string) error {
	return crex.Newf(sentinel, "resource type %q is not one of machine, runtime, service, interface, template, widget, or blueprint", s)
}

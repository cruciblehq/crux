package internal

import "github.com/cruciblehq/spec/reference"

// Application name, used as the slog group name.
const Name = "crux"

// Defaults for the registry and namespace.
const (
	DefaultRegistryURL = "http://hub.cruciblehq.xyz:8080" // URL of the built-in Crucible registry.
	DefaultNamespace   = "official"                       // Default namespace for resource references.
)

// Built-in Crucible registry, parsed from [DefaultRegistryURL].
var DefaultRegistry = reference.MustParseRegistry(DefaultRegistryURL)

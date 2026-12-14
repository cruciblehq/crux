package main

import "github.com/cruciblehq/crux/reference"

// Defaults for the registry and namespace.
const (
	defaultRegistryURL = "http://hub.cruciblehq.xyz:8080" // URL of the built-in Crucible registry.
	defaultNamespace   = "official"                       // Default namespace for resource references.
)

// Built-in Crucible registry, parsed from [defaultRegistryURL].
var defaultRegistry = reference.MustParseRegistry(defaultRegistryURL)

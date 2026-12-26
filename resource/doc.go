// Package resource handles artifact operations for Crucible resources.
//
// The package is organized in two layers. The manifest layer exposes three
// operations that work from a manifest: [Build] compiles a resource, [Pack]
// produces its bundle, and [Push] uploads it to the registry. [Build] unwraps
// the typed configuration from the manifest, dispatches to the matching type
// builder, and writes the resolved manifest alongside the artifacts. Some
// resource types, such as machine, participate only in packing and registry
// operations and have no builder. Container lifecycle operations (start, stop,
// execute, and so on) go through the agent on the instance, not through this
// package.
//
// Blueprints are built by the [blueprint] package, which takes a typed
// configuration rather than a manifest, and runtimes and services by the
// shared [recipe] engine, on an agent that the caller connects to. Widgets and
// templates have no builder, so [Build] fails for them with [ErrUnsupportedType].
//
// Callers read the manifest themselves and pass it to each operation. dial
// connects to the agent that runs runtime and service builds:
//
//	reg, err := reference.ParseRegistry("http://hub.cruciblehq.xyz:8080")
//	src, err := registry.NewSource(reg, "acme", cacheDir, nil)
//	man, err := resource.ReadManifest(".")
//
//	result, err := resource.Build(ctx, *man, src, dial, ".", "", resource.BuildDir("."))
//	packed, err := resource.Pack(ctx, result.Output, resource.BundlePath("."))
//	archive, err := os.Open(packed.Output)
//	err = resource.Push(ctx, src, *man, archive)
package resource

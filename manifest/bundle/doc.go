// Package bundle defines the output of a build.
//
// Package manifest defines what developers write, and builds read. A build
// resolves and freezes it into the types here, which hold everything a
// deployment needs and refer to nothing still to be resolved. A blueprint
// builds into a [Plan], which crux deploys and cruxd runs.
//
// A type of package manifest appears here only when its values are valid in a
// bundle and in a manifest, such as [manifest.Ingress] and [manifest.Env].
// Otherwise each package has its own type, such as the [Binding] of a plan,
// which holds the ports the dependent may reach, beside [manifest.Binding],
// which names only the service.
package bundle

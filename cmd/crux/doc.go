// Package main parses the arguments of crux and dispatches its subcommands.
//
// Kong parses the arguments into [rootCmd] and calls the Run method of the
// selected subcommand. The subcommands build resources into their package
// archives (build), deploy them through a provider (deploy), move resources
// between this computer and a registry (push and pull), save remote OCI images
// as local archives (import), manage the local resource cache (cache), manage
// the registries crux uses (registry), manage the local environment (local),
// and show version information (version).
//
// The flags on the root command apply to every subcommand. -C changes the
// working directory and is resolved to an absolute path before Run. -q and -v
// adjust verbosity, -d enables debug output, --json writes the log as JSON
// lines, --no-local-resources refuses resources read from files on this
// machine, and --version shows version information.
package main

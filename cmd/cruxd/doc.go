// Package main serves the agent protocol on an instance.
//
// cruxd loads the saved identity of the agent, or, when the agent is not
// enrolled yet, prepares enrollment from the enrollment data. It then starts
// the agent on containerd, removes the containers an earlier run left,
// restores the blueprints of the instance, and serves the agent protocol over
// HTTPS until SIGINT or SIGTERM. An agent that is not enrolled serves
// enrollment only.
//
// When systemd starts cruxd for its socket, cruxd serves on that socket, so
// connections made while cruxd starts wait instead of being refused. Otherwise
// it listens on --port.
//
// For each worker, the agent starts the cruxw program that --cruxw names, to
// serve the socket of the worker. --enrollment sets the path of the enrollment
// data, and --no-local-resources refuses resources read from files on the
// instance. -q and -v adjust verbosity, -d enables debug output, --json writes
// the log as JSON lines, and --version shows version information.
package main

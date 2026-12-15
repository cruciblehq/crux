// Package main serves the socket of one worker, for cruxd.
//
// The agent starts cruxw for each worker, as a user of its own without
// privileges, and hands it the listening socket of the worker, a control
// connection to the agent, and a socket connected to journald, as open files.
// cruxw sets no_new_privs on every thread, refuses to serve when it holds any
// privilege, and restricts itself with Landlock to reading /proc, where it
// finds the cgroups of its callers. It can then create no file anywhere.
// It logs to journald, or to standard error when it has no journal socket.
// cruxw serves the socket until the agent closes the control connection or
// stops it with SIGTERM. It is not meant to be started by hand.
//
// -q and -v adjust verbosity, -d enables debug output, --json writes the log
// as JSON lines, and --version shows version information.
package main

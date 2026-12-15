// Package main serves the socket of one worker, for cruxd.
//
// The agent starts cruxw for each worker, and hands it the listening socket
// of the worker and a control connection to the agent, as open files. cruxw
// serves the socket until the agent closes the control connection or stops it
// with SIGTERM. It is not meant to be started by hand.
//
// -q and -v adjust verbosity, -d enables debug output, --json writes the log
// as JSON lines, and --version shows version information.
package main

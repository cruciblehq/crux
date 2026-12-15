// Package server serves the worker protocol (package worker) to one worker, as
// the program cruxw.
//
// The agent assigns the server its worker over their control connection
// (package worker/control), and the server serves the worker's socket until
// the agent closes that connection. A request is answered only when the
// process that opened the connection is in a container of the worker, as the
// kernel reports its cgroup ([control.Assignment.Admits]), so a process
// that reaches the socket of another worker is refused.
package server

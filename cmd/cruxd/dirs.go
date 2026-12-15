package main

// Directories cruxd keeps on the instance. They are fixed, since cruxd runs
// as a system service.
const (
	stateDir  = "/var/lib/cruxd"     // Identity of the agent, and the files of its agent implementation.
	socketDir = "/run/cruxd/sockets" // Socket of each worker; in memory, since sockets do not outlive cruxd.
)

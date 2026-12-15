package main

// Directories cruxd keeps on the instance. They are fixed, since cruxd runs
// as a system service.
const (
	stateDir  = "/var/lib/cruxd"     // Identity of the agent, and the files of its agent implementation.
	socketDir = "/run/cruxd/sockets" // Socket of each worker; in memory, since sockets do not outlive cruxd.
)

// Files of the system cruxd uses.
const (
	etcDir        = "/etc"                        // Users and groups of the instance, which the servers' IDs must not reach.
	journalSocket = "/run/systemd/journal/socket" // Socket journald takes native entries on, where the servers log.
)

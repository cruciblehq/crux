package main

import "path/filepath"

// Roots of the directories cruxd keeps on the instance. They are fixed, since
// cruxd runs as a system service.
const (
	stateDir   = "/var/lib/cruxd" // Files that last across restarts of the instance.
	runtimeDir = "/run/cruxd"     // Files that end with the instance; in memory.
)

// Names of the directories of each part of cruxd, below the roots.
const (
	identityDirName = "identity" // The agent's identity, below [stateDir].
	agentDirName    = "agent"    // The agent implementation's files, below [stateDir] and [runtimeDir].
	socketDirName   = "sockets"  // Each worker's socket, below [runtimeDir].
)

// Returns the directory of the agent's identity.
func identityDir() string {
	return filepath.Join(stateDir, identityDirName)
}

// Returns the directory of the agent implementation's persistent files.
func agentStateDir() string {
	return filepath.Join(stateDir, agentDirName)
}

// Returns the directory of the agent implementation's files that end
// with the instance.
func agentRuntimeDir() string {
	return filepath.Join(runtimeDir, agentDirName)
}

// Returns the directory of each worker's socket.
func socketDir() string {
	return filepath.Join(runtimeDir, socketDirName)
}

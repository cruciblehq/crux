package worker

// Directory inside every worker container that holds its agent's socket.
//
// Permanent once published, since every service depends on it.
const SocketDir = "/run/crucible"

// Name of the agent's socket in [SocketDir].
const SocketName = "agent.sock"

// Path of the agent's socket inside every worker container.
const SocketPath = SocketDir + "/" + SocketName

// URL path patterns of the worker protocol.
const (
	PatternIdentity  = "/identity"  // Identity of the worker that sends the request.
	PatternReadiness = "/readiness" // Readiness of the worker that sends the request.
)

// Returns the path of the identity of the worker that sends the request.
func IdentityPath() string {
	return PatternIdentity
}

// Returns the path for a readiness request.
//
// A worker reports its [Readiness] with a PUT on the path, and the agent
// answers 204.
func ReadinessPath() string {
	return PatternReadiness
}

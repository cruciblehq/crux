package companion

// Directory inside every worker container that holds its agent's socket.
//
// Permanent once published, since every service depends on it.
const SocketDir = "/run/crucible"

// Name of the agent's socket in [SocketDir].
const SocketName = "agent.sock"

// Path of the agent's socket inside every worker container.
const SocketPath = SocketDir + "/" + SocketName

// The companion protocol's URL path patterns.
const (
	PatternIdentity  = "/identity"  // Identity of the worker that sends the request.
	PatternReadiness = "/readiness" // Readiness of the worker that sends the request.
)

// Returns the path of the sending worker's identity.
func IdentityPath() string {
	return PatternIdentity
}

// Returns the path for a readiness request.
//
// A worker reports its [WorkerReadiness] with a PUT on the path, and the agent
// answers 204.
func ReadinessPath() string {
	return PatternReadiness
}

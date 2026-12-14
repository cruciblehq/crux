package workload

// Directory inside every worker container that holds the socket of its agent.
//
// Permanent once published, since every service depends on it.
const SocketDir = "/run/crucible"

// Name of the socket of the agent in [SocketDir].
const SocketName = "agent.sock"

// Path of the socket of the agent inside every worker container.
const SocketPath = SocketDir + "/" + SocketName

// URL path patterns of the workload protocol.
const (
	PatternIdentity = "/identity" // Identity of the worker that sends the request.
)

// Returns the path of the identity of the worker that sends the request.
func IdentityPath() string {
	return PatternIdentity
}

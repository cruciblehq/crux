package agent

import "github.com/opencontainers/runtime-spec/specs-go"

// Largest encoded exec message in bytes, newline included.
const MaxExecMessageSize = 16 << 20

// Controls how a container process is executed.
//
// Each field configures one aspect of the process's environment. Fields with
// zero values fall back to defaults from the OCI spec or image configuration.
// HostNetwork is a placeholder for future network policy controls. Until
// Crucible's security policy exists, it is the only way to relax the network.
type ExecOptions struct {

	// OCI runtime spec applied as the base configuration at container start.
	OCI specs.Spec `codec:"oci,omitempty"`

	// Shell for "shell -c command" invocation; defaults to /bin/sh.
	Shell string `codec:"shell,omitempty"`

	// Environment variables merged into the spec env.
	Env map[string]string `codec:"env,omitempty"`

	// Working directory for the process.
	Workdir string `codec:"workdir,omitempty"`

	// User identity as numeric "uid" or "uid:gid".
	User string `codec:"user,omitempty"`

	// The network baseline for containers is a restricted network. This field
	// relaxes that restriction to use the host network.
	//
	// Note: this is just a placeholder for future network policy controls. For
	// now, it enables the use of the host network while Crucible's security
	// policy is not implemented.
	HostNetwork bool `codec:"host_network,omitempty"`
}

// Requests that a command be executed in a started container.
type ExecRequest struct {
	Command string      `codec:"command"` // Command passed to the shell.
	Options ExecOptions `codec:"options"` // Process options for the command.
}

// The type of an [ExecResponse] message.
//
// Messages of type [ExecOutput] carry process output. A single terminal message
// of type [ExecExit] or [ExecError] ends the response.
type ExecResponseType string

// Exec response message types.
const (
	ExecOutput ExecResponseType = "output" // Carries a chunk of process output.
	ExecExit   ExecResponseType = "exit"   // Terminal message reporting the exit code.
	ExecError  ExecResponseType = "error"  // Terminal message reporting a failure.
)

// A single message in the streamed response to an [ExecRequest], encoded as one
// JSON object on its own line (see [ExecWriter] and [ExecReader]).
//
// Output messages carry a chunk of a named [Channel]; the stream ends with
// exactly one terminal message: [ExecExit] with the process exit code, or
// [ExecError] with an [Error] when the command could not complete.
type ExecResponse struct {
	Type    ExecResponseType `codec:"type"`              // What the message carries.
	Channel Channel          `codec:"channel,omitempty"` // Source channel, for [ExecOutput].
	Data    []byte           `codec:"data,omitempty"`    // Output bytes, for [ExecOutput].
	Code    int              `codec:"code,omitempty"`    // Exit code, for [ExecExit].
	Error   *Error           `codec:"error,omitempty"`   // Failure, for [ExecError].
}

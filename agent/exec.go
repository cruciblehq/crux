package agent

// Largest encoded exec message in bytes, newline included.
const MaxExecMessageSize = 16 << 20

// Controls how a container process is executed.
//
// Each field configures one aspect of the process's environment. Fields with
// zero values fall back to the defaults of the agent or the image configuration.
// HostNetwork, Capabilities, SystemMounts, and WritableRoot relax the container's
// baseline, which grants none of them.
type ExecOptions struct {
	Shell        string            `codec:"shell,omitempty"`         // Shell for "shell -c command" invocation; defaults to /bin/sh.
	Env          map[string]string `codec:"env,omitempty"`           // Environment variables merged into the spec env.
	Workdir      string            `codec:"workdir,omitempty"`       // Working directory for the process.
	User         string            `codec:"user,omitempty"`          // User identity as numeric "uid" or "uid:gid".
	HostNetwork  bool              `codec:"host_network,omitempty"`  // Whether the container uses the instance's network.
	Capabilities []Capability      `codec:"capabilities,omitempty"`  // Capabilities the container's main process holds.
	SystemMounts []SystemMount     `codec:"system_mounts,omitempty"` // System filesystems mounted into the container.
	WritableRoot bool              `codec:"writable_root,omitempty"` // Whether the container may write to its root filesystem.
}

// Checks that the agent may grant every capability and system mount of o.
//
// Fails with [ErrInvalidExecOptions].
func (o ExecOptions) Validate() error {
	for _, c := range o.Capabilities {
		if err := c.Validate(); err != nil {
			return err
		}
	}
	for _, m := range o.SystemMounts {
		if err := m.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Requests that a command be executed in a running container.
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
// Output messages carry a chunk of a named [Stream]; the stream ends with
// exactly one terminal message: [ExecExit] with the process exit code, or
// [ExecError] with an [Error] when the command could not complete.
type ExecResponse struct {
	Type   ExecResponseType `codec:"type"`             // What the message carries.
	Stream Stream           `codec:"stream,omitempty"` // Stream the output comes from, for [ExecOutput].
	Data   []byte           `codec:"data,omitempty"`   // Output bytes, for [ExecOutput].
	Code   int              `codec:"code,omitempty"`   // Exit code, for [ExecExit].
	Error  *Error           `codec:"error,omitempty"`  // Failure, for [ExecError].
}

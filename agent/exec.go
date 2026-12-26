package agent

import (
	"path"
	"strconv"
	"strings"

	"github.com/cruciblehq/crux/crex"
)

// Largest encoded execution message in bytes, newline included.
const MaxExecMessageSize = 16 << 20

// Largest uid or gid a user may name. Runtimes such as runc need IDs that
// fit in an int32, although the OCI specification types them as uint32.
const maxUserID = 1<<31 - 1

// Controls how a container process is executed.
//
// Each field configures one aspect of the process's environment. Fields with
// zero values fall back to the defaults of the agent or the image configuration.
// What a container may do beyond its baseline comes from its [Profile], never
// from a process's options.
type ExecOptions struct {
	Shell   string            `codec:"shell,omitempty"`   // Shell for "shell -c command" invocation; defaults to /bin/sh.
	Env     map[string]string `codec:"env,omitempty"`     // Variables merged into the process environment of the specification.
	Workdir string            `codec:"workdir,omitempty"` // Working directory for the process.
	User    string            `codec:"user,omitempty"`    // User identity as numeric "uid" or "uid:gid".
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

// Execution response message types.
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

// Checks the options.
//
// Shell and Workdir must each be empty or an absolute path. Each environment
// variable needs a name without "=" or NUL, and a value without NUL. User must
// be empty or a uid or uid:gid that [ParseUser] accepts. Fails with
// [ErrInvalidExecOptions].
func (o ExecOptions) Validate() error {
	if o.Shell != "" && !path.IsAbs(o.Shell) {
		return crex.Newf(ErrInvalidExecOptions, "shell %q is not an absolute path", o.Shell)
	}
	if o.Workdir != "" && !path.IsAbs(o.Workdir) {
		return crex.Newf(ErrInvalidExecOptions, "workdir %q is not an absolute path", o.Workdir)
	}
	if err := validateEnv(o.Env); err != nil {
		return err
	}
	if o.User != "" {
		_, _, err := ParseUser(o.User)
		return err
	}
	return nil
}

// Checks the names and values of the variables in env.
//
// Fails with [ErrInvalidExecOptions] when a name is empty or holds "=" or NUL,
// or a value holds NUL.
func validateEnv(env map[string]string) error {
	for name, value := range env {
		if name == "" {
			return crex.Newf(ErrInvalidExecOptions, "the environment has a variable with no name")
		}
		if strings.ContainsAny(name, "=\x00") {
			return crex.Newf(ErrInvalidExecOptions, "environment variable %q has \"=\" or NUL in its name", name)
		}
		if strings.ContainsRune(value, 0) {
			return crex.Newf(ErrInvalidExecOptions, "environment variable %q has NUL in its value", name)
		}
	}
	return nil
}

// Parses user as a numeric "uid" or "uid:gid".
//
// gid is nil when user names no group. Each ID is a decimal number no larger
// than 2147483647. Fails with [ErrInvalidExecOptions] when user has another
// form.
func ParseUser(user string) (uid uint32, gid *uint32, err error) {
	u, g, hasGroup := strings.Cut(user, ":")
	uid, err = parseUserID(user, u)
	if err != nil {
		return 0, nil, err
	}
	if !hasGroup {
		return uid, nil, nil
	}
	group, err := parseUserID(user, g)
	if err != nil {
		return 0, nil, err
	}
	return uid, &group, nil
}

// Parses id, a uid or gid of user, as a decimal number no larger than [maxUserID].
//
// Fails with [ErrInvalidExecOptions].
func parseUserID(user, id string) (uint32, error) {
	v, err := strconv.ParseUint(id, 10, 32)
	if err != nil {
		return 0, crex.Wrapf(ErrInvalidExecOptions, err, "user %q is not a uid or uid:gid", user)
	}
	if v > maxUserID {
		return 0, crex.Newf(ErrInvalidExecOptions, "user %q has an ID above %d", user, crex.Safe(maxUserID))
	}
	return uint32(v), nil
}

// Checks the request.
//
// Command must not be empty, and Options must be valid
// ([ExecOptions.Validate]). Fails with [ErrInvalidExecRequest].
func (r ExecRequest) Validate() error {
	if r.Command == "" {
		return crex.Newf(ErrInvalidExecRequest, "the execution request has no command")
	}
	if err := r.Options.Validate(); err != nil {
		return crex.Wrap(ErrInvalidExecRequest, err)
	}
	return nil
}

// Checks the message.
//
// Type must be one the protocol defines. An [ExecOutput] message needs a
// valid Stream ([Stream.Validate]), and an [ExecError] message needs a valid
// Error ([Error.Validate]). Fails with [ErrInvalidExecMessage].
func (m ExecResponse) Validate() error {
	switch m.Type {
	case ExecOutput:
		if err := m.Stream.Validate(); err != nil {
			return crex.Wrap(ErrInvalidExecMessage, err)
		}
		return nil
	case ExecExit:
		return nil
	case ExecError:
		return m.validateError()
	}
	return crex.Newf(ErrInvalidExecMessage, "message type %q is not one the protocol defines", m.Type)
}

// Checks the Error of an [ExecError] message.
//
// Fails with [ErrInvalidExecMessage] when Error is nil or not valid.
func (m ExecResponse) validateError() error {
	if m.Error == nil {
		return crex.Newf(ErrInvalidExecMessage, "the error message has no error")
	}
	if err := m.Error.Validate(); err != nil {
		return crex.Wrap(ErrInvalidExecMessage, err)
	}
	return nil
}

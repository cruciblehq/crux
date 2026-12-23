package manifest

import (
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
)

// A build step in a recipe stage.
//
// Fields are either operations or modifiers. Operations are the actions:
// [Step.Run], [Step.Copy], [Step.Unpack]; they are mutually exclusive.
// Modifiers are [Step.Shell], [Step.Env], [Step.Workdir], [Step.User],
// [Step.Platform]; paired with an operation they apply to that single step,
// standalone they persist in the image for subsequent steps. Modifiers combine
// freely with each other. [Step.Platform] with [Step.Steps] creates a group
// whose children inherit any modifiers set at the group level. Invalid
// combinations are rejected during validation.
type Step struct {

	// Executes a command through a shell inside the stage's container.
	//
	// The command string is passed to the default shell or to the shell
	// specified by [Step.Shell]. It runs in the current working directory.
	Run string `codec:"run,omitempty"`

	// Copies a file or directory into the image.
	//
	// Specified as "src dest" where src is a host path relative to the
	// manifest file, or a path in an earlier stage written as "stage:/path",
	// and dest is the copy's path inside the image. A relative dest resolves
	// against the current working directory. A dest of "." places the copy in
	// the working directory under src's name. Directories are copied recursively.
	Copy string `codec:"copy,omitempty"`

	// Unpacks a tar archive from the host into the image.
	//
	// Specified as "src dest" where src is a host path, relative to the
	// manifest file, to a tar archive (optionally compressed with gzip), and
	// dest is a path inside the image where the archive contents are extracted.
	// A relative dest resolves against the current working directory. Unlike
	// [Step.Copy], which stores files as they are, Unpack extracts the archive's
	// contents, preserving permissions, ownership, symlinks, and device nodes.
	// It is the primitive used to seed a base filesystem into a scratch image.
	Unpack string `codec:"unpack,omitempty"`

	// Selects the shell used to execute [Step.Run] commands.
	//
	// When paired with [Step.Run], overrides the default shell for that
	// single command. When set alone or with other modifiers, changes the
	// default shell for all subsequent run operations. Defaults to /bin/sh.
	Shell string `codec:"shell,omitempty"`

	// Sets environment variables in the stage's container.
	//
	// When paired with an operation, the variables are scoped to that command
	// and not persisted. When set alone, the variables persist in the image and
	// are inherited by subsequent steps and any resource that uses this image
	// as its base.
	Env map[string]string `codec:"env,omitempty"`

	// Sets the working directory inside the stage's container.
	//
	// When paired with an operation, overrides the working directory for that
	// single step without changing the default. When set alone, changes the
	// default working directory for all subsequent steps and persists it in
	// the image configuration.
	Workdir string `codec:"workdir,omitempty"`

	// Sets the user identity for commands in the stage's container.
	//
	// When paired with an operation, overrides the user for that single
	// step without changing the default. When set alone, changes the
	// default user for all subsequent steps. The format is "uid:gid"
	// (e.g. "1000:1000"). The UIDs must exist in the container's user
	// namespace mapping.
	User string `codec:"user,omitempty"`

	// Restricts this step or group to a specific platform.
	//
	// When set with an operation or modifier, restricts it to the given
	// platform. When set with [Step.Steps], creates a platform group; other
	// modifiers on the same step apply to all children in the group. The
	// format is "os/arch" (e.g. "linux/amd64").
	Platform string `codec:"platform,omitempty"`

	// Child steps scoped to the platform specified by [Step.Platform].
	//
	// When set, [Step.Platform] must also be set. Children inherit any
	// modifiers set at the group level and follow the same rules as
	// top-level steps.
	Steps []Step `codec:"steps,omitempty"`

	// Where the step starts in the manifest, when it was decoded from YAML.
	//
	// Neither encoded nor read from the input. The line points people at the
	// step in crucible.yaml.
	Position codec.Position `codec:"-"`
}

// Validates the step.
//
// Checks field combinations for structural validity and modifier compatibility,
// then recursively validates child steps.
func (s *Step) Validate() error {
	if err := s.validateStructure(); err != nil {
		return err
	}
	if err := s.validateAllModifiers(); err != nil {
		return err
	}

	for i := range s.Steps {
		if s.Steps[i].Platform != "" {
			return crex.At(crex.Newf(ErrInvalidStep, "the step is a platform group inside another platform group"), "step", i+1)
		}
		if err := s.Steps[i].Validate(); err != nil {
			return crex.At(err, "step", i+1)
		}
	}

	return nil
}

// Validates structural rules for the step.
//
// Ensures at least one field is set, that operations are mutually exclusive,
// that child steps are paired with a platform, and that operations do not
// carry child steps.
func (s *Step) validateStructure() error {
	hasRun := s.Run != ""
	hasCopy := s.Copy != ""
	hasUnpack := s.Unpack != ""
	hasMod := s.Shell != "" || len(s.Env) > 0 || s.Workdir != "" || s.User != "" || s.Platform != ""
	hasSteps := len(s.Steps) > 0

	ops := 0
	if hasRun {
		ops++
	}
	if hasCopy {
		ops++
	}
	if hasUnpack {
		ops++
	}

	if ops == 0 && !hasMod && !hasSteps {
		return crex.Newf(ErrInvalidStep, "the step sets no fields")
	}
	if ops > 1 {
		return crex.Newf(ErrInvalidStep, "the step sets more than one of run, copy, and unpack")
	}
	if hasSteps && s.Platform == "" {
		return crex.Newf(ErrInvalidStep, "the step has child steps but no platform")
	}
	if ops > 0 && hasSteps {
		return crex.Newf(ErrInvalidStep, "the step has child steps, so it cannot also run, copy, or unpack")
	}
	return nil
}

// Validates modifier compatibility with the current operation.
//
// Rejects a shell and environment variables when paired with a copy or unpack
// operation, since neither executes a command.
func (s *Step) validateAllModifiers() error {
	if s.Copy == "" && s.Unpack == "" {
		return nil
	}

	if s.Shell != "" {
		return crex.Newf(ErrInvalidStep, "the step sets a shell, which copy and unpack do not use")
	}
	if len(s.Env) > 0 {
		return crex.Newf(ErrInvalidStep, "the step sets environment variables, which copy and unpack do not use")
	}
	return nil
}

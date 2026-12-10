package manifest

import (
	"maps"
	"slices"

	"github.com/cruciblehq/crux/utils/crex"
)

// A named set of environment variables.
//
// Environments provide concrete values for parameters declared by services.
// A param is supplied by the variable named [Param.EnvName]. The variables
// are set in the containers of the services that use the environment. The
// specific environment to use is selected at build time, impacting the
// resulting deployment plan.
type Environment struct {
	ID        string            `codec:"id"`        // Unique identifier for this environment.
	Variables map[string]string `codec:"variables"` // Variable names and their values.
}

// Validates the environment entry.
//
// The ID must be an environment ID, and every variable name an environment
// variable name: letters, digits, and underscores, not starting with a digit.
func (e *Environment) Validate() error {
	if e.ID == "" {
		return crex.Newf(ErrInvalidEnvironment, "the environment has no ID")
	}
	if err := validateEnvironmentID(e.ID); err != nil {
		return crex.Wrap(ErrInvalidEnvironment, err)
	}
	for _, name := range slices.Sorted(maps.Keys(e.Variables)) {
		if err := validateEnvName(name); err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidEnvironment, err), "environment", e.ID)
		}
	}
	return nil
}

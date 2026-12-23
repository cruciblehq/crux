package manifest

import (
	"maps"
	"slices"

	"github.com/cruciblehq/crux/crex"
)

// A named set of variables.
//
// Environments provide concrete values for parameters declared by services. A
// parameter is supplied by the variable named [Param.VarName]. The variables
// are set in the containers of the services that use the environment. The
// specific environment to use is selected at build time, impacting the
// resulting deployment plan.
type Env struct {
	ID   string            `codec:"id"`   // Unique identifier for this environment.
	Vars map[string]string `codec:"vars"` // Variable names and their values.
}

// Validates the environment entry.
//
// The ID must be an environment ID, and every variable name must consist of
// letters, digits,
// and underscores and must not start with a digit.
func (e *Env) Validate() error {
	if e.ID == "" {
		return crex.Newf(ErrInvalidEnv, "the environment has no ID")
	}
	if err := validateEnvID(e.ID); err != nil {
		return crex.Wrap(ErrInvalidEnv, err)
	}
	for _, name := range slices.Sorted(maps.Keys(e.Vars)) {
		if err := validateVarName(name); err != nil {
			return crex.AtName(crex.Wrap(ErrInvalidEnv, err), "environment", e.ID)
		}
	}
	return nil
}

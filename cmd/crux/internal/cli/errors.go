package cli

import (
	"errors"

	"github.com/cruciblehq/utils-go/crex"
)

var (
	ErrUnexpectedState = crex.New("unexpected local instance state")
	ErrImport          = crex.New("import failed")
)

// Returns err unchanged when it is already a crex error. Otherwise wraps it in
// a generic CLI error with err as its cause, which is shown below it.
func ensureCLIError(err error) error {
	if err == nil {
		return nil
	}
	var cerr *crex.Error
	if errors.As(err, &cerr) {
		return err
	}
	return crex.SystemError("command failed", "an unexpected error occurred").
		Recovery("If the problem persists, report it to the Crucible team.").
		Cause(err).
		Err()
}

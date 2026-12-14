package cli

import (
	"context"

	"github.com/cruciblehq/crux/utils/crex"
)

// Represents the 'crux init' command.
type InitCmd struct {
}

// Scaffolds a new resource in the working directory.
//
// Not implemented yet. Always returns an error, which is the user's to work
// around, since writing the manifest by hand gives the same result.
func (c *InitCmd) Run(ctx context.Context) error {
	return crex.Fail(nil).
		Description("cannot scaffold resource").
		Reason("crux init is not available yet").
		Recovery("Write a crucible.yaml manifest by hand, then run 'crux build'.").
		Blame(crex.BlameUser).
		Err()
}

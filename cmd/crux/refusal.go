package cli

import (
	"errors"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/registry"
	"github.com/cruciblehq/crux/utils/crex"
)

// Blames the user for err when it is a refusal of a server that nothing has
// blamed yet: an answer of the registry or of cruxd that the request is wrong.
//
// Commands call it for requests made only of what the user gave (arguments,
// settings, and the project), so the user can change the request. Any other
// error is returned unchanged.
func blameUserForRefusal(err error) error {
	if crex.BlameOf(err) != crex.BlameUnknown {
		return err
	}
	var regErr *registry.Error
	var agentErr *agent.Error
	if errors.As(err, &regErr) || errors.As(err, &agentErr) {
		return crex.From(err).
			Blame(crex.BlameUser).
			Err()
	}
	return err
}

package main

import (
	"errors"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/registry"
)

func TestBlameUserForRefusalRegistry(t *testing.T) {
	cause := &registry.Error{
		Code:    registry.ErrorCodeBadRequest,
		Message: "bad name",
	}
	err := blameUserForRefusal(crex.Wrap(registry.ErrInvalidResource, cause))
	if got := crex.BlameOf(err); got != crex.BlameUser {
		t.Errorf("blame = %q, want %q", got, crex.BlameUser)
	}
}

func TestBlameUserForRefusalAgent(t *testing.T) {
	cause := &agent.Error{
		Code:    agent.ErrorCodeBadRequest,
		Message: "bad image",
	}
	err := blameUserForRefusal(cause)
	if got := crex.BlameOf(err); got != crex.BlameUser {
		t.Errorf("blame = %q, want %q", got, crex.BlameUser)
	}
	var agentErr *agent.Error
	if !errors.As(err, &agentErr) {
		t.Error("the refusal is no longer in the chain")
	}
}

func TestBlameUserForRefusalKeepsBlame(t *testing.T) {
	cause := &agent.Error{
		Code:    agent.ErrorCodeBadRequest,
		Message: "bad image",
	}
	blamed := crex.From(cause).
		Blame(crex.BlameSystem).
		Err()
	if got := crex.BlameOf(blameUserForRefusal(blamed)); got != crex.BlameSystem {
		t.Errorf("blame = %q, want %q", got, crex.BlameSystem)
	}
}

func TestBlameUserForRefusalOtherError(t *testing.T) {
	cause := crex.New("disk full")
	err := blameUserForRefusal(cause)
	if err != cause {
		t.Errorf("blameUserForRefusal() = %v, want the error unchanged", err)
	}
}

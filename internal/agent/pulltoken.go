package agent

import (
	"context"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/reference"
)

// Token for pulling services, with the registry that issued it.
//
// The zero value has no token.
type pullToken struct {
	issuer reference.Registry // Registry that issued the token, the only one it is sent to.
	token  string             // Token sent to the issuer.
}

// Returns the token info gives for pulling its services.
func pullTokenOf(info agent.BlueprintInfo) (pullToken, error) {
	issuer, err := info.Issuer()
	if err != nil {
		return pullToken{}, err
	}
	return pullToken{
		issuer: issuer,
		token:  info.Token,
	}, nil
}

// Returns the token when registry is its issuer, and no credential otherwise.
func (t pullToken) Credential(_ context.Context, registry reference.Registry) (string, error) {
	if registry != t.issuer {
		return "", nil
	}
	return t.token, nil
}

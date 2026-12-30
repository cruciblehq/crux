package main

import (
	"context"
	"errors"
	"net"
	"strconv"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/compute"
	"github.com/cruciblehq/crux/trust/authority"
)

// Creates the instance name with p from the imported image img, and blocks
// until the authority has enrolled it and cruxd on it reports healthy.
//
// The instance boots with a new record's enrollment data as its user data,
// and with cruxd's port reachable. A record left by an earlier instance is
// replaced, and the new record is deleted when the instance cannot be created.
func createInstance(ctx context.Context, p compute.Provider, img, name string) error {
	auth, err := openAuthority()
	if err != nil {
		return err
	}
	if err := deleteInstanceRecord(auth, name); err != nil {
		return err
	}
	enrollment, err := auth.CreateInstance(name)
	if err != nil {
		return err
	}
	id, err := p.CreateInstance(ctx, img, compute.InstanceInfo{
		UserData: enrollment,
		Ports:    []int{agent.DefaultPort},
	})
	if err != nil {
		_ = auth.DeleteInstance(name)
		return err
	}
	addr, err := agentAddress(ctx, p, id)
	if err != nil {
		return err
	}
	return auth.AwaitInstance(ctx, name, addr)
}

// Starts the provider's instance id, whose record is name, and blocks until
// cruxd on it reports healthy.
func startInstance(ctx context.Context, p compute.Provider, id, name string) error {
	auth, err := openAuthority()
	if err != nil {
		return err
	}
	if err := p.StartInstance(ctx, id); err != nil {
		return err
	}
	addr, err := agentAddress(ctx, p, id)
	if err != nil {
		return err
	}
	return auth.AwaitInstance(ctx, name, addr)
}

// Dials the agent on the local instance, and explains a failure in the terms
// of the local environment ([localError]), with description.
func dialLocalAgent(ctx context.Context, description string) (agent.Agent, error) {
	a, err := dialEnrolledAgent(ctx, compute.Local, compute.DefaultLocalInstanceID())
	if err != nil {
		return nil, localError(err, description, "Run 'crux local start' to start the local environment first.")
	}
	return a, nil
}

// Dials the agent on the enrolled instance through the provider named name.
// The instance's record is named after the instance.
func dialEnrolledAgent(ctx context.Context, name compute.ProviderName, instance string) (agent.Agent, error) {
	p, err := providerFor(name)
	if err != nil {
		return nil, err
	}
	auth, err := openAuthority()
	if err != nil {
		return nil, err
	}
	addr, err := agentAddress(ctx, p, instance)
	if err != nil {
		return nil, err
	}
	return auth.DialAgent(ctx, instance, addr)
}

// Returns the address where cruxd on the provider's instance id listens.
func agentAddress(ctx context.Context, p compute.Provider, id string) (string, error) {
	host, err := p.InstanceAddress(ctx, id)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(host, strconv.Itoa(agent.DefaultPort)), nil
}

// Deletes the record of the instance name from auth, if there is one.
func deleteInstanceRecord(auth *authority.Authority, name string) error {
	if err := auth.DeleteInstance(name); err != nil && !errors.Is(err, authority.ErrRecordNotFound) {
		return err
	}
	return nil
}

// Opens crux's certificate authority, with its private keys in the secrets
// directory and its instance records in the instances directory.
func openAuthority() (*authority.Authority, error) {
	return authority.Open(trustDir())
}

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
// The instance boots with the enrollment data of a new record as its user data,
// and with cruxd's port reachable. A record left by an earlier instance is
// replaced, and the new record is removed when the instance cannot be created.
func createInstance(ctx context.Context, p compute.Provider, img, name string) error {
	auth, err := openAuthority()
	if err != nil {
		return err
	}
	if err := removeInstanceRecord(auth, name); err != nil {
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
		_ = auth.RemoveInstance(name)
		return err
	}
	addr, err := agentAddress(ctx, p, id)
	if err != nil {
		return err
	}
	return auth.AwaitInstance(ctx, name, addr)
}

// Starts the instance id of p, whose record is name, and blocks until cruxd
// on it reports healthy.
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

// Connects to the agent on the enrolled instance id of p, whose record is name.
func dialAgent(ctx context.Context, p compute.Provider, id, name string) (agent.Agent, error) {
	auth, err := openAuthority()
	if err != nil {
		return nil, err
	}
	addr, err := agentAddress(ctx, p, id)
	if err != nil {
		return nil, err
	}
	return auth.ConnectInstance(ctx, name, addr)
}

// Returns the address where cruxd on the instance id of p listens.
func agentAddress(ctx context.Context, p compute.Provider, id string) (string, error) {
	host, err := p.InstanceAddress(ctx, id)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(host, strconv.Itoa(agent.DefaultPort)), nil
}

// Removes the record of the instance name from auth, if there is one.
func removeInstanceRecord(auth *authority.Authority, name string) error {
	if err := auth.RemoveInstance(name); err != nil && !errors.Is(err, authority.ErrRecordNotFound) {
		return err
	}
	return nil
}

// Opens crux's certificate authority, with its private keys in the secrets
// directory and its instance records in the instances directory.
func openAuthority() (*authority.Authority, error) {
	return authority.Open(trustDir(), secretsDir(), instancesDir())
}

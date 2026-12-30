package authority

import (
	"context"
	"crypto/x509"
	"errors"
	"time"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/agent/client"
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/retry"
	"github.com/cruciblehq/crux/trust"
	"github.com/cruciblehq/crux/xnet"
)

// Instance readiness timing.
const (
	instanceReadyTimeout = 15 * time.Minute       // Longest wait for an instance to enroll and report healthy.
	instanceRetryInitial = 100 * time.Millisecond // First wait before connecting again while the instance accepts no connection.
	instanceRetryMax     = 5 * time.Second        // Longest wait before connecting again.
)

// Creates the record of the instance name and returns its enrollment data.
//
// The record keeps the instance identifier and token so the authority can
// enroll the instance once it boots. The enrollment data is the JSON of a
// [trust.Enrollment], which cruxd reads at boot. Fails with [ErrRecordExists]
// when the instance has a record.
func (a *Authority) CreateInstance(name string) ([]byte, error) {
	rec, err := createRecord(a.instancesDir, name)
	if err != nil {
		return nil, err
	}
	return codec.Encode(trust.Enrollment{
		Instance:    rec.ID,
		Root:        a.root.Raw,
		Revocations: a.crl.Raw,
		Token:       rec.Token,
	}, codec.JSON)
}

// Deletes the record of the instance name.
//
// Fails with [ErrRecordNotFound] when the instance has no record.
func (a *Authority) DeleteInstance(name string) error {
	return deleteRecord(a.instancesDir, name)
}

// Enrolls the instance name, whose agent listens at addr.
//
// The agent proves it holds the token from the instance's record, the root
// signs the agent's certificate and the agent installs it, and the token is
// then dropped from the record.
func (a *Authority) EnrollInstance(ctx context.Context, name, addr string) error {
	rec, err := readRecord(a.instancesDir, name)
	if err != nil {
		return err
	}
	cert, err := a.Client()
	if err != nil {
		return err
	}
	// TLS cannot verify an agent that has not enrolled, so the token proof does.
	c := client.NewEnrollmentClient(addr, trust.EnrollConfig(cert))
	defer c.Close()

	csr, err := requestEnrollment(ctx, c, rec.Token)
	if err != nil {
		return err
	}
	der, err := a.SignAgent(csr, rec.ID)
	if err != nil {
		return err
	}
	if err := c.Certify(ctx, der); err != nil {
		return err
	}

	rec.Token = nil
	return updateRecord(a.instancesDir, name, rec)
}

// Dials the agent of the enrolled instance name at addr over mutual TLS.
//
// Only the agent certificate the root signed for this instance is accepted, and
// the revocation list is sent in the handshake. Fails with [ErrInstanceNotEnrolled]
// when the instance has not enrolled.
func (a *Authority) DialAgent(ctx context.Context, name, addr string) (agent.Agent, error) {
	rec, err := readRecord(a.instancesDir, name)
	if err != nil {
		return nil, err
	}
	if !rec.enrolled() {
		return nil, crex.Newf(ErrInstanceNotEnrolled, "instance %q has not enrolled", name)
	}
	cert, err := a.Client()
	if err != nil {
		return nil, err
	}
	cfg := trust.ClientConfig(cert, a.root, a.crl, rec.ID)
	return client.Dial(ctx, addr, cfg, a.crl.Raw)
}

// Blocks until the instance name, whose agent listens at addr, is enrolled
// and its agent reports healthy.
//
// Enrolls the instance when it has not enrolled yet. The machine opens cruxd's
// port early in boot and connections wait there until cruxd serves, so one
// connection is enough once the instance accepts it. Until then, while the
// instance boots, connecting is tried again with a growing wait. Returns an
// error when ctx ends or [instanceReadyTimeout] passes.
func (a *Authority) AwaitInstance(ctx context.Context, name, addr string) error {
	ctx, cancel := context.WithTimeoutCause(ctx, instanceReadyTimeout, retry.ErrTimeout)
	defer cancel()
	delays, err := retry.NewExponential(instanceRetryInitial, 2, instanceRetryMax)
	if err != nil {
		return crex.From(err).
			Blame(crex.BlameDeveloper).
			Err()
	}
	for attempt := 1; ; attempt++ {
		err := a.instanceReady(ctx, name, addr)
		switch {
		case err == nil:
			return nil
		case ctx.Err() != nil:
			return awaitError(ctx, err)
		case !xnet.Unreachable(err):
			return err
		}
		if !retry.Sleep(ctx, delays.Delay(attempt)) {
			return awaitError(ctx, err)
		}
	}
}

// Returns the error of a wait for an instance that ctx ended, with err, the
// the last attempt's error.
func awaitError(ctx context.Context, err error) error {
	if !errors.Is(context.Cause(ctx), retry.ErrTimeout) {
		return ctx.Err()
	}
	return crex.From(err).
		Is(retry.ErrTimeout).
		Description("failed to reach the instance").
		Reason("the agent did not become healthy within %s", crex.Safe(instanceReadyTimeout)).
		Recovery("Recreate the instance, then try again.").
		Err()
}

// Enrolls the instance if it has not enrolled yet, then checks its health.
func (a *Authority) instanceReady(ctx context.Context, name, addr string) error {
	rec, err := readRecord(a.instancesDir, name)
	if err != nil {
		return err
	}
	if !rec.enrolled() {
		if err := a.EnrollInstance(ctx, name, addr); err != nil {
			return err
		}
	}
	return a.instanceHealthy(ctx, name, addr)
}

// Connects to the enrolled instance's agent and checks its health.
func (a *Authority) instanceHealthy(ctx context.Context, name, addr string) error {
	ag, err := a.DialAgent(ctx, name, addr)
	if err != nil {
		return err
	}
	defer ag.Close()
	return ag.Health(ctx)
}

// Asks the agent for its certificate request and checks it.
//
// The agent must prove it holds token on c's TLS session, and the
// request must carry the key the agent used in TLS.
func requestEnrollment(ctx context.Context, c *client.Client, token []byte) (*x509.CertificateRequest, error) {
	er, state, err := c.Enroll(ctx)
	if err != nil {
		return nil, err
	}
	return trust.VerifyEnrollment(state, er.Request, er.Proof, token)
}

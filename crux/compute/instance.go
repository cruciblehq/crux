package compute

import (
	"context"
	"crypto/x509"
	"errors"
	"net/http"
	"time"

	"github.com/cruciblehq/crux/crux/authority"
	"github.com/cruciblehq/crux/crux/dirs"
	"github.com/cruciblehq/crux/crux/instances"
	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/trust"
	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/retry"
)

// Instance readiness timing.
const (
	instanceReadyTimeout = 15 * time.Minute // Longest wait for an instance to enroll and report healthy.
	instancePollInterval = 2 * time.Second  // Wait between readiness attempts.
	instanceTryTimeout   = 5 * time.Second  // Longest wait for one readiness attempt.
)

// Opens crux's certificate authority, with its private keys in the secrets
// directory.
func openAuthority() (*authority.Authority, error) {
	return authority.Open(dirs.Trust(), dirs.Secrets())
}

// Creates the record for a new instance and returns its enrollment data.
//
// The record keeps the instance identifier and token so crux can enroll the
// instance once it boots. The provider places the returned JSON where the
// agent on the instance reads it.
func createInstanceRecord(name string) ([]byte, error) {
	auth, err := openAuthority()
	if err != nil {
		return nil, err
	}
	rec, err := instances.Create(dirs.Instances(), name)
	if err != nil {
		return nil, err
	}
	return codec.Encode(trust.Enrollment{
		Instance:    rec.ID,
		Root:        auth.Root().Raw,
		Revocations: auth.Revocations().Raw,
		Token:       rec.Token,
	}, codec.JSON)
}

// Connects to the agent on the enrolled instance name at addr over mutual TLS.
//
// crux accepts only the agent certificate the root signed for this instance,
// and sends its revocation list in the handshake.
func connectInstance(ctx context.Context, name, addr string) (agent.Agent, error) {
	auth, err := openAuthority()
	if err != nil {
		return nil, err
	}
	rec, err := instances.Read(dirs.Instances(), name)
	if err != nil {
		return nil, err
	}
	if !rec.Enrolled() {
		return nil, crex.Newf(ErrInstanceNotEnrolled, "instance %q has not enrolled", name)
	}
	cert, err := auth.Client()
	if err != nil {
		return nil, err
	}
	cfg := trust.ClientConfig(cert, auth.Root(), auth.Revocations(), rec.ID)
	return Dial(ctx, addr, cfg, auth.Revocations().Raw)
}

// Enrolls the instance name at addr.
//
// The agent proves it holds the token from the instance's record, crux signs
// the agent's certificate and installs it, and the token is then dropped from
// the record.
func enrollInstance(ctx context.Context, name, addr string) error {
	auth, err := openAuthority()
	if err != nil {
		return err
	}
	rec, err := instances.Read(dirs.Instances(), name)
	if err != nil {
		return err
	}
	r, err := dialEnrollment(auth, addr)
	if err != nil {
		return err
	}
	defer r.Close()

	csr, err := requestEnrollment(ctx, r, name, rec.Token)
	if err != nil {
		return err
	}
	if err := certifyInstance(ctx, r, auth, csr, rec.ID); err != nil {
		return err
	}

	rec.Token = nil
	return instances.Update(dirs.Instances(), name, rec)
}

// Returns a client for enrolling the agent on the instance at addr.
//
// TLS cannot verify an agent that has not enrolled, so crux trusts it through
// the token proof instead (see [trust.EnrollConfig]).
func dialEnrollment(auth *authority.Authority, addr string) (*client, error) {
	cert, err := auth.Client()
	if err != nil {
		return nil, err
	}
	return newClient(addr, trust.EnrollConfig(cert)), nil
}

// Asks the agent on the instance name for its certificate request and checks
// it.
//
// The agent must prove it holds token on this TLS session, and the request
// must carry the key the agent used in TLS.
func requestEnrollment(ctx context.Context, r *client, name string, token []byte) (*x509.CertificateRequest, error) {
	resp, err := r.send(ctx, http.MethodPost, agent.EnrollPath(), message{})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var er agent.EnrollResponse
	if err := decodeResponse(resp, subject{}, http.StatusOK, agent.MediaTypeEnrollResponse, &er); err != nil {
		return nil, err
	}
	if resp.TLS == nil {
		return nil, crex.Newf(ErrInstanceNotEnrolled, "enrollment response for instance %q did not arrive over TLS", name)
	}
	return trust.VerifyEnrollment(*resp.TLS, er.Request, er.Proof, token)
}

// Signs the agent certificate for csr with the root and sends it to the agent
// to install.
func certifyInstance(ctx context.Context, r *client, auth *authority.Authority, csr *x509.CertificateRequest, id trust.InstanceID) error {
	der, err := auth.SignAgent(csr, id)
	if err != nil {
		return err
	}
	req := agent.CertifyRequest{Certificate: der}
	return r.call(ctx, http.MethodPost, agent.CertifyPath(), subject{}, message{
		agent.MediaTypeCertifyRequest,
		req,
	}, http.StatusNoContent, message{})
}

// Blocks until the instance name at addr is enrolled and healthy.
//
// Retries every [instancePollInterval], because the instance may still be
// booting. Returns an error when ctx ends or [instanceReadyTimeout] passes.
func waitForInstance(ctx context.Context, name, addr string) error {
	interval, err := retry.NewConstant(instancePollInterval)
	if err != nil {
		return err
	}
	err = retry.Poll(ctx, instanceReadyTimeout, interval, func(ctx context.Context) error {
		return instanceReady(ctx, name, addr)
	})
	if errors.Is(err, retry.ErrTimeout) {
		return crex.From(err).
			Description("cannot reach the instance").
			Reason("cruxd did not become healthy within %s", crex.Safe(instanceReadyTimeout)).
			Recovery("Recreate the instance, then try again.").
			Err()
	}
	return err
}

// Enrolls the instance if it has not enrolled yet, then checks its health.
func instanceReady(ctx context.Context, name, addr string) error {
	ctx, cancel := context.WithTimeout(ctx, instanceTryTimeout)
	defer cancel()

	rec, err := instances.Read(dirs.Instances(), name)
	if err != nil {
		return err
	}
	if !rec.Enrolled() {
		if err := enrollInstance(ctx, name, addr); err != nil {
			return err
		}
	}
	return instanceHealthy(ctx, name, addr)
}

// Connects to the agent on the enrolled instance and checks its health.
func instanceHealthy(ctx context.Context, name, addr string) error {
	ctx, cancel := context.WithTimeout(ctx, instanceTryTimeout)
	defer cancel()

	a, err := connectInstance(ctx, name, addr)
	if err != nil {
		return err
	}
	defer a.Close()
	return a.Health(ctx)
}

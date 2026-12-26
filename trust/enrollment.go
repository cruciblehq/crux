package trust

import (
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"

	"github.com/cruciblehq/crux/crex"
)

// Data the client gives a new agent so it can enroll.
//
// The token is used once. After enrollment, the agent keeps the root and CRL
// and discards the token, and later trust changes arrive only as newer
// revocation lists over mutual TLS.
type Enrollment struct {
	Instance    InstanceID `codec:"instance"`    // Identifier the client assigned to the instance.
	Root        []byte     `codec:"root"`        // DER encoded root certificate.
	Revocations []byte     `codec:"revocations"` // DER encoded CRL signed by the root.
	Token       []byte     `codec:"token"`       // Enrollment token, used once.
}

// Validates the enrollment and returns the parsed root and revocation list.
//
// The instance identifier must be valid, the token must have the expected
// size, the root must hold an Ed25519 key, and the revocation list must be
// signed by the root.
func (e Enrollment) Verify() (*x509.Certificate, *x509.RevocationList, error) {
	if err := e.Instance.Validate(); err != nil {
		return nil, nil, crex.Wrap(ErrInvalidEnrollment, err)
	}
	if len(e.Token) != tokenSize {
		return nil, nil, crex.Newf(ErrInvalidEnrollment, "token has %d bytes where %d are expected", len(e.Token), tokenSize)
	}
	root, err := x509.ParseCertificate(e.Root)
	if err != nil {
		return nil, nil, crex.Wrapf(ErrInvalidEnrollment, err, "the root certificate could not be parsed")
	}
	if _, ok := root.PublicKey.(ed25519.PublicKey); !ok {
		return nil, nil, crex.Newf(ErrInvalidEnrollment, "root certificate has key type %T where an Ed25519 key is expected", root.PublicKey)
	}
	crl, err := ParseRevocationList(e.Revocations, root)
	if err != nil {
		return nil, nil, crex.Wrap(ErrInvalidEnrollment, err)
	}
	return root, crl, nil
}

// Checks an agent's enrollment response on the TLS session it arrived on.
//
// request is the agent's DER encoded certificate request, and proof is its
// token proof. The request must be signed by the Ed25519 key the agent
// presented in TLS, and the proof must match token on this session. Returns
// the parsed request for the client to sign. Fails with
// [ErrInvalidEnrollment] when the request fails a check, [ErrInvalidSession]
// when state has no channel binding, and [ErrInvalidProof] when the proof
// does not match.
func VerifyEnrollment(state tls.ConnectionState, request []byte, proof Proof, token []byte) (*x509.CertificateRequest, error) {
	if len(state.PeerCertificates) == 0 {
		return nil, crex.Newf(ErrInvalidEnrollment, "agent presented no certificate")
	}
	csr, err := x509.ParseCertificateRequest(request)
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidEnrollment, err, "the certificate request could not be parsed")
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, crex.Wrapf(ErrInvalidEnrollment, err, "the certificate request's signature is not valid")
	}
	key, ok := csr.PublicKey.(ed25519.PublicKey)
	if !ok {
		return nil, crex.Newf(ErrInvalidEnrollment, "request has key type %T where an Ed25519 key is expected", csr.PublicKey)
	}
	if !key.Equal(state.PeerCertificates[0].PublicKey) {
		return nil, crex.Newf(ErrInvalidEnrollment, "request key does not match the key presented in TLS")
	}
	ekm, err := Exporter(state)
	if err != nil {
		return nil, err
	}
	if err := proof.VerifyToken(token, ekm); err != nil {
		return nil, err
	}
	return csr, nil
}

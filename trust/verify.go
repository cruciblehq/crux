package trust

import (
	"crypto/ed25519"
	"crypto/x509"

	"github.com/cruciblehq/crux/utils/crex"
)

// Lengths of the certificate chains that TLS verifies.
const (
	clientChainLength = 3 // Client leaf, issuer, and root.
	serverChainLength = 2 // Agent leaf and root.
)

// Checks the chains crypto/tls verified for a client certificate.
//
// TLS has already checked that each chain reaches the root, is in its validity
// period, and is for client authentication. This adds the rules TLS does not
// know: the leaf is an Ed25519 key signed by an issuer, never by the root
// directly, and the issuer is not listed in crl.
func VerifyClient(chains [][]*x509.Certificate, crl *x509.RevocationList) error {
	for _, chain := range chains {
		if len(chain) != clientChainLength {
			continue
		}
		if err := checkLeaf(chain[0]); err != nil {
			return crex.Wrap(ErrInvalidChain, err)
		}
		if revoked(crl, chain[1]) {
			return crex.Newf(ErrRevoked, "issuer %q is revoked by CRL number %s", chain[1].Subject.CommonName, crl.Number)
		}
		return nil
	}
	return crex.Newf(ErrInvalidChain, "client certificate is not signed by an issuer")
}

// Checks an agent certificate beyond what crypto/tls verifies.
//
// TLS has already checked that each chain reaches the root, names the instance,
// and is for server authentication. This adds the rules TLS does not know: the
// leaf is an Ed25519 key signed by the root directly, and it is not listed in
// crl. Agent certificates last for the life of their instance, so revocation is
// the only way to withdraw one. Call it from [tls.Config.VerifyConnection]
// with the connection's verified chains.
func VerifyServer(chains [][]*x509.Certificate, crl *x509.RevocationList) error {
	for _, chain := range chains {
		if len(chain) != serverChainLength {
			continue
		}
		if err := checkLeaf(chain[0]); err != nil {
			return crex.Wrap(ErrInvalidChain, err)
		}
		if revoked(crl, chain[0]) {
			return crex.Newf(ErrRevoked, "agent certificate %q is revoked by CRL number %s", chain[0].Subject.CommonName, crl.Number)
		}
		return nil
	}
	return crex.Newf(ErrInvalidChain, "agent certificate is not signed by the root")
}

// Checks that leaf holds an Ed25519 key.
//
// Returns an error wrapping [ErrInvalidCertificate] when it does not.
func checkLeaf(leaf *x509.Certificate) error {
	if _, ok := leaf.PublicKey.(ed25519.PublicKey); !ok {
		return crex.Newf(ErrInvalidCertificate, "certificate %q has key type %T where an Ed25519 key is expected", leaf.Subject.CommonName, leaf.PublicKey)
	}
	return nil
}

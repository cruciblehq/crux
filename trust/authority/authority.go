package authority

import (
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/trust"
	"github.com/cruciblehq/crux/xos"
)

// Files in the key directory.
const (
	rootKeyName   = "ca-root.key"   // Root private key.
	issuerKeyName = "ca-issuer.key" // Issuer private key.
)

// Subdirectories of the authority's directory.
const (
	keyDirName       = "keys"      // Root and issuer keys.
	instancesDirName = "instances" // Instance records.
)

// Common names of the certificates crux issues.
const (
	rootName   = "crux root"   // Root certificate.
	issuerName = "crux issuer" // Issuer certificates.
	clientName = "crux"        // Client certificates.
)

// Files in the authority directory.
const (
	rootFile        = "root.crt"        // DER root certificate.
	issuerFile      = "issuer.crt"      // DER issuer certificate.
	revocationsFile = "revocations.crl" // DER revocation list.
)

// Reasons of failures on the authority's files, with %s for the path.
const (
	reasonReadFile  = "file %s could not be read"
	reasonCreateDir = "directory %s could not be created"
)

// Expiry of agent certificates.
//
// RFC 5280 reserves this date for certificates with no well defined expiration.
// Agent certificates last for the life of their instance and are withdrawn only
// through the revocation list.
var agentNotAfter = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)

// Certificate authority backed by a directory, which holds its certificates,
// its private keys, and the records of the instances it enrolls.
type Authority struct {
	dir          string               // Directory of the certificates and the revocation list.
	keyDir       string               // Directory holding the root and issuer keys.
	instancesDir string               // Directory of the instance records.
	root         *x509.Certificate    // Root certificate.
	issuer       *x509.Certificate    // Current issuer certificate.
	issuerKey    ed25519.PrivateKey   // Current issuer key.
	crl          *x509.RevocationList // Current revocation list.
}

// Opens the authority in dir, creating it on first use.
//
// dir and each of its subdirectories, one for the private keys and one for
// the instance records, are reachable only by the current user. The first
// call creates the root, an empty revocation list, and an issuer. Later calls
// renew the issuer when it is missing, when its key cannot be loaded, or when
// a client certificate signed now could outlive it.
func Open(dir string) (*Authority, error) {
	if err := os.MkdirAll(dir, xos.OwnerDirMode); err != nil {
		return nil, crex.From(crex.Explain(err)).
			Reason(reasonCreateDir, dir).
			Err()
	}
	a := &Authority{
		dir:          dir,
		keyDir:       filepath.Join(dir, keyDirName),
		instancesDir: filepath.Join(dir, instancesDirName),
	}

	root, err := readCertificate(filepath.Join(dir, rootFile))
	if errors.Is(err, fs.ErrNotExist) {
		if err := a.create(); err != nil {
			return nil, err
		}
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	a.root = root

	if a.crl, err = a.loadRevocationList(); err != nil {
		return nil, err
	}
	if err := a.loadIssuer(); err != nil {
		return nil, err
	}
	return a, nil
}

// Reads and parses the DER certificate at path.
//
// A missing file fails with [fs.ErrNotExist].
func readCertificate(path string) (*x509.Certificate, error) {
	der, err := os.ReadFile(path)
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidState, crex.Explain(err), reasonReadFile, path)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidState, err, "file %s holds no valid certificate", path)
	}
	return cert, nil
}

// Reads the saved revocation list and checks that the root signed it.
func (a *Authority) loadRevocationList() (*x509.RevocationList, error) {
	der, err := os.ReadFile(filepath.Join(a.dir, revocationsFile))
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidState, crex.Explain(err), reasonReadFile, filepath.Join(a.dir, revocationsFile))
	}
	return trust.ParseRevocationList(der, a.root)
}

// Reads the private key named name from the key directory.
//
// A missing file fails with [fs.ErrNotExist].
func (a *Authority) loadKey(name string) (ed25519.PrivateKey, error) {
	der, err := os.ReadFile(filepath.Join(a.keyDir, name))
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidState, crex.Explain(err), reasonReadFile, filepath.Join(a.keyDir, name))
	}
	return trust.DecodeKey(der)
}

// Writes key to the key directory under name, replacing any previous key.
func (a *Authority) storeKey(name string, key ed25519.PrivateKey) error {
	der, err := trust.EncodeKey(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.keyDir, xos.OwnerDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Reason(reasonCreateDir, a.keyDir).
			Err()
	}
	return xos.WriteFile(filepath.Join(a.keyDir, name), der, xos.OwnerFileMode)
}

// Loads the saved issuer, or renews it.
//
// The issuer is renewed when it is missing, when its key cannot be loaded, or
// when a client certificate signed now could outlive it.
func (a *Authority) loadIssuer() error {
	issuer, err := readCertificate(filepath.Join(a.dir, issuerFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if issuer != nil && time.Now().Add(trust.ClientLifetime).Before(issuer.NotAfter) {
		if key, err := a.loadKey(issuerKeyName); err == nil {
			a.issuer, a.issuerKey = issuer, key
			return nil
		}
	}
	rootKey, err := a.loadKey(rootKeyName)
	if err != nil {
		return err
	}
	return a.renewIssuer(rootKey)
}

// Creates the root, an empty revocation list, and the first issuer.
func (a *Authority) create() error {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return crex.From(err).
			Reason("the root key could not be generated").
			Err()
	}
	root, err := trust.Sign(trust.AuthorityTemplate(rootName, trust.ValidFor(trust.RootLifetime), false), nil, pub, key)
	if err != nil {
		return err
	}
	if err := a.storeKey(rootKeyName, key); err != nil {
		return err
	}
	if err := xos.WriteFile(filepath.Join(a.dir, rootFile), root.Raw, xos.OwnerFileMode); err != nil {
		return err
	}
	a.root = root

	crl, err := trust.SignRevocationList(1, trust.ValidFor(trust.IssuerLifetime), nil, root, key)
	if err != nil {
		return err
	}
	if err := xos.WriteFile(filepath.Join(a.dir, revocationsFile), crl.Raw, xos.OwnerFileMode); err != nil {
		return err
	}
	a.crl = crl

	return a.renewIssuer(key)
}

// Creates a new issuer signed by the root.
func (a *Authority) renewIssuer(rootKey ed25519.PrivateKey) error {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return crex.From(err).
			Reason("the issuer key could not be generated").
			Err()
	}
	issuer, err := trust.Sign(trust.AuthorityTemplate(issuerName, trust.ValidFor(trust.IssuerLifetime), true), a.root, pub, rootKey)
	if err != nil {
		return err
	}
	if err := a.storeKey(issuerKeyName, key); err != nil {
		return err
	}
	if err := xos.WriteFile(filepath.Join(a.dir, issuerFile), issuer.Raw, xos.OwnerFileMode); err != nil {
		return err
	}
	a.issuer, a.issuerKey = issuer, key
	return nil
}

// Returns a new client certificate followed by its issuer.
func (a *Authority) Client() (tls.Certificate, error) {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return tls.Certificate{}, crex.From(err).
			Reason("the client key could not be generated").
			Err()
	}
	leaf, err := trust.Sign(trust.LeafTemplate(clientName, trust.ValidFor(trust.ClientLifetime), x509.ExtKeyUsageClientAuth), a.issuer, pub, a.issuerKey)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{
		Certificate: [][]byte{leaf.Raw, a.issuer.Raw},
		PrivateKey:  key,
		Leaf:        leaf,
	}, nil
}

// Signs the agent certificate for csr with the root.
//
// The certificate names instance id, is for server authentication, and lasts
// for the life of the instance. Returns the DER certificate.
func (a *Authority) SignAgent(csr *x509.CertificateRequest, id trust.InstanceID) ([]byte, error) {
	rootKey, err := a.loadKey(rootKeyName)
	if err != nil {
		return nil, err
	}
	pub, ok := csr.PublicKey.(ed25519.PublicKey)
	if !ok {
		return nil, crex.Newf(trust.ErrInvalidEnrollment, "unexpected request key type %T", csr.PublicKey)
	}
	tmpl := trust.LeafTemplate(id.Name(), trust.ValidUntil(agentNotAfter), x509.ExtKeyUsageServerAuth, id.Name())
	cert, err := trust.Sign(tmpl, a.root, pub, rootKey)
	if err != nil {
		return nil, err
	}
	return cert.Raw, nil
}

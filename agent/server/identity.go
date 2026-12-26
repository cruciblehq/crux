package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/trust"
	"github.com/cruciblehq/crux/xos"
)

// Name of the agent key file in the state directory.
const keyName = "instance.key"

// Files in the state directory.
const (
	certFile        = "instance.crt"    // DER agent certificate signed by the root.
	instanceFile    = "instance.id"     // Instance identifier.
	rootFile        = "root.crt"        // DER root certificate.
	revocationsFile = "revocations.crl" // DER revocation list.
)

// Reason of a failure to read a file of the identity, with %s for its path.
const reasonReadFile = "file %s could not be read"

// Validity of the certificate the agent signs itself before enrollment.
//
// crux does not check it, because it trusts the agent through the token
// proof. It only needs to stay valid until enrollment happens.
const enrollCertLifetime = 365 * 24 * time.Hour

// The agent's identity, backed by a state directory.
//
// The agent starts unenrolled. It reads the enrollment data crux placed on the
// instance, generates its own Ed25519 key, and serves TLS with a certificate
// it signs itself. crux enrolls it by signing an agent certificate, which
// names the instance, with the root. Installing that certificate saves the
// key, certificate, instance identifier, root, and revocation list to the
// state directory and deletes the enrollment data, so the token cannot be
// used again. From then on the agent loads its identity from the state
// directory, and trust only changes through newer revocation lists that crux
// sends over mutual TLS. Safe for concurrent use. TLS reads the certificate
// and revocation list on every handshake while handlers may install a
// certificate or a newer list.
type Identity struct {
	dir        string               // State directory.
	enrollment string               // Path of the enrollment data.
	instance   trust.InstanceID     // Identifier crux assigned to the instance.
	key        ed25519.PrivateKey   // Agent key.
	root       *x509.Certificate    // Root that anchors all trust.
	mu         sync.RWMutex         // Guards the fields below.
	cert       *tls.Certificate     // Certificate presented in TLS.
	crl        *x509.RevocationList // Newest revocation list seen.
	token      []byte               // Enrollment token, nil once enrolled.
}

// Loads the identity from dir, or prepares enrollment from the data at enrollment.
//
// An enrolled agent loads its saved identity and deletes any enrollment data
// left behind. Otherwise the enrollment data is read and checked, and a new
// key is generated. An empty enrollment means there is no enrollment data.
// Returns [ErrMissingEnrollment] when the agent is not enrolled and has no
// enrollment data.
func LoadIdentity(dir, enrollment string) (*Identity, error) {
	if _, err := os.Stat(filepath.Join(dir, certFile)); err == nil {
		id, err := load(dir)
		if err != nil {
			return nil, err
		}
		if err := removeEnrollment(enrollment); err != nil {
			return nil, err
		}
		return id, nil
	}
	if enrollment == "" {
		return nil, crex.Newf(ErrMissingEnrollment, "no enrollment path is set")
	}
	return identityToEnroll(dir, enrollment)
}

// Deletes the enrollment data at path, if any.
func removeEnrollment(path string) error {
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return crex.From(crex.Explain(err)).
			Reason("file %s could not be removed", path).
			Err()
	}
	return nil
}

// Loads a saved identity from dir.
func load(dir string) (*Identity, error) {
	key, err := loadKey(dir)
	if err != nil {
		return nil, err
	}
	id, err := loadInstanceID(dir)
	if err != nil {
		return nil, err
	}
	root, err := loadCertificate(dir, rootFile)
	if err != nil {
		return nil, err
	}
	crl, err := loadRevocationList(dir, root)
	if err != nil {
		return nil, err
	}
	cert, err := loadCertificate(dir, certFile)
	if err != nil {
		return nil, err
	}

	return &Identity{
		dir:      dir,
		instance: id,
		key:      key,
		root:     root,
		cert: &tls.Certificate{
			Certificate: [][]byte{cert.Raw},
			PrivateKey:  key,
			Leaf:        cert,
		},
		crl: crl,
	}, nil
}

// Reads the agent key file in dir.
func loadKey(dir string) (ed25519.PrivateKey, error) {
	der, err := os.ReadFile(filepath.Join(dir, keyName))
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidIdentity, crex.Explain(err), reasonReadFile, filepath.Join(dir, keyName))
	}
	key, err := trust.DecodeKey(der)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidIdentity, err)
	}
	return key, nil
}

// Reads and validates the instance identifier saved in dir.
func loadInstanceID(dir string) (trust.InstanceID, error) {
	data, err := os.ReadFile(filepath.Join(dir, instanceFile))
	if err != nil {
		return "", crex.Wrapf(ErrInvalidIdentity, crex.Explain(err), reasonReadFile, filepath.Join(dir, instanceFile))
	}
	id := trust.InstanceID(data)
	if err := id.Validate(); err != nil {
		return "", crex.Wrap(ErrInvalidIdentity, err)
	}
	return id, nil
}

// Reads and parses the DER certificate in the file name in dir.
func loadCertificate(dir, name string) (*x509.Certificate, error) {
	der, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidIdentity, crex.Explain(err), reasonReadFile, filepath.Join(dir, name))
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidIdentity, err, "file %s holds no valid certificate", filepath.Join(dir, name))
	}
	return cert, nil
}

// Reads the revocation list saved in dir and checks that root signed it.
func loadRevocationList(dir string, root *x509.Certificate) (*x509.RevocationList, error) {
	der, err := os.ReadFile(filepath.Join(dir, revocationsFile))
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidIdentity, crex.Explain(err), reasonReadFile, filepath.Join(dir, revocationsFile))
	}
	crl, err := trust.ParseRevocationList(der, root)
	if err != nil {
		return nil, crex.Wrap(ErrInvalidIdentity, err)
	}
	return crl, nil
}

// Reads the enrollment data, generates a new key, and signs a certificate
// for it with that key.
func identityToEnroll(dir, enrollment string) (*Identity, error) {
	e, err := readEnrollment(enrollment)
	if err != nil {
		return nil, err
	}
	root, crl, err := e.Verify()
	if err != nil {
		return nil, err
	}
	key, cert, err := selfSigned(e.Instance)
	if err != nil {
		return nil, err
	}
	return &Identity{
		dir:        dir,
		enrollment: enrollment,
		instance:   e.Instance,
		key:        key,
		root:       root,
		cert: &tls.Certificate{
			Certificate: [][]byte{cert.Raw},
			PrivateKey:  key,
			Leaf:        cert,
		},
		crl:   crl,
		token: e.Token,
	}, nil
}

// Reads and decodes the enrollment data at path.
func readEnrollment(path string) (trust.Enrollment, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return trust.Enrollment{}, crex.Newf(ErrMissingEnrollment, "%q does not exist", path)
	}
	if err != nil {
		return trust.Enrollment{}, crex.From(crex.Explain(err)).
			Reason(reasonReadFile, path).
			Err()
	}
	var e trust.Enrollment
	if err := codec.Decode(data, &e, codec.JSON); err != nil {
		return trust.Enrollment{}, crex.Wrap(trust.ErrInvalidEnrollment, err)
	}
	return e, nil
}

// Generates a new key and a certificate for it, signed with the key itself,
// that names instance.
func selfSigned(instance trust.InstanceID) (ed25519.PrivateKey, *x509.Certificate, error) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, crex.From(err).
			Reason("the agent key could not be generated").
			Err()
	}
	tmpl := trust.LeafTemplate(instance.Name(), trust.ValidFor(enrollCertLifetime), x509.ExtKeyUsageServerAuth, instance.Name())
	cert, err := trust.Sign(tmpl, nil, pub, key)
	if err != nil {
		return nil, nil, err
	}
	return key, cert, nil
}

// Whether the agent has installed a certificate signed by the root.
func (i *Identity) Enrolled() bool {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.token == nil
}

// Returns the certificate the agent presents in TLS.
func (i *Identity) certificate() *tls.Certificate {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.cert
}

// Returns the newest revocation list the agent has seen.
func (i *Identity) revocationList() *x509.RevocationList {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.crl
}

// Returns the TLS configuration the agent serves with.
//
// The configuration reads the certificate and revocation list on every
// handshake, so it follows enrollment and newer lists without being rebuilt.
func (i *Identity) tlsConfig() *tls.Config {
	return trust.ServerConfig(i.certificate, i.root, i.revocationList)
}

// Returns the token proof for the TLS session in state.
//
// Returns [ErrAlreadyEnrolled] once the token has been used.
func (i *Identity) proof(state tls.ConnectionState) (trust.Proof, error) {
	i.mu.RLock()
	token := i.token
	i.mu.RUnlock()
	if token == nil {
		return trust.Proof{}, crex.Newf(ErrAlreadyEnrolled, "the agent on instance %q has no enrollment token", i.instance)
	}
	ekm, err := trust.Exporter(state)
	if err != nil {
		return trust.Proof{}, err
	}
	return trust.TokenProof(token, ekm), nil
}

// Returns a DER certificate request for the agent key and the instance name.
func (i *Identity) request() ([]byte, error) {
	return x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{
			CommonName: i.instance.Name(),
		},
		DNSNames: []string{i.instance.Name()},
	}, i.key)
}

// Installs the agent certificate crux signed and completes enrollment.
//
// The certificate must hold the agent key and pass the same checks crux
// applies when it connects. The identity is saved before the enrollment data
// is deleted, so a crash in between leaves the agent enrolled. Returns
// [ErrAlreadyEnrolled] when a certificate is already installed, and
// [ErrInvalidCertificate] when the certificate does not hold the agent key or
// does not pass the checks.
func (i *Identity) install(der []byte) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.token == nil {
		return crex.Newf(ErrAlreadyEnrolled, "the agent on instance %q already has a certificate", i.instance)
	}
	cert, err := i.checkCertificate(der)
	if err != nil {
		return err
	}
	if err := i.save(cert); err != nil {
		return err
	}
	if err := removeEnrollment(i.enrollment); err != nil {
		return err
	}
	i.cert = &tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  i.key,
		Leaf:        cert,
	}
	i.token = nil
	return nil
}

// Parses the DER certificate der, and checks that it holds the agent key and
// passes the checks a client applies when it connects. The caller must hold
// i.mu.
func (i *Identity) checkCertificate(der []byte) (*x509.Certificate, error) {
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidCertificate, err, "the certificate could not be parsed")
	}
	if !i.key.Public().(ed25519.PublicKey).Equal(cert.PublicKey) {
		return nil, crex.Newf(ErrInvalidCertificate, "the certificate key does not match the agent key on instance %q", i.instance)
	}
	roots := x509.NewCertPool()
	roots.AddCert(i.root)
	chains, err := cert.Verify(x509.VerifyOptions{
		Roots:     roots,
		DNSName:   i.instance.Name(),
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	if err != nil {
		return nil, crex.Wrapf(ErrInvalidCertificate, err, "the certificate is not one the instance's roots issued for %s", i.instance.Name())
	}
	if err := trust.VerifyServer(chains, i.crl); err != nil {
		return nil, err
	}
	return cert, nil
}

// Stores der as the revocation list if the root signed it and it is newer.
//
// An older or equal list is ignored. Before enrollment the list is kept only
// in memory, and enrollment saves it. Returns an error when the list is not
// valid.
func (i *Identity) updateRevocationList(der []byte) error {
	crl, err := trust.ParseRevocationList(der, i.root)
	if err != nil {
		return err
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if !trust.Newer(crl, i.crl) {
		return nil
	}
	if i.token == nil {
		if err := xos.WriteFile(filepath.Join(i.dir, revocationsFile), crl.Raw, xos.OwnerFileMode); err != nil {
			return err
		}
	}
	i.crl = crl
	return nil
}

// Saves the key, certificate, instance identifier, root, and revocation list.
//
// The certificate is written last, because its presence marks the agent as
// enrolled.
func (i *Identity) save(cert *x509.Certificate) error {
	if err := os.MkdirAll(i.dir, xos.OwnerDirMode); err != nil {
		return crex.From(crex.Explain(err)).
			Reason("directory %s could not be created", i.dir).
			Err()
	}
	key, err := trust.EncodeKey(i.key)
	if err != nil {
		return err
	}
	files := []struct {
		name string
		data []byte
	}{
		{keyName, key},
		{instanceFile, []byte(i.instance)},
		{rootFile, i.root.Raw},
		{revocationsFile, i.crl.Raw},
		{certFile, cert.Raw},
	}
	for _, f := range files {
		if err := xos.WriteFile(filepath.Join(i.dir, f.name), f.data, xos.OwnerFileMode); err != nil {
			return err
		}
	}
	return nil
}

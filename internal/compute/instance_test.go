package compute

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/cruciblehq/crux/crux/dirs"
	"github.com/cruciblehq/crux/crux/instances"
	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/trust"
	"github.com/cruciblehq/crux/utils/codec"
	"github.com/cruciblehq/crux/utils/httpx"
)

type fakeInstance struct {
	mu    sync.Mutex
	key   ed25519.PrivateKey
	cert  *tls.Certificate
	token []byte
	id    trust.InstanceID
}

func useStateDirs(t *testing.T) {
	t.Helper()
	t.Cleanup(xdg.Reload)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	xdg.Reload()
}

func startInstance(t *testing.T, enrollment, token []byte) string {
	t.Helper()
	var e trust.Enrollment
	if err := codec.Decode(enrollment, &e, codec.JSON); err != nil {
		t.Fatal(err)
	}
	root, crl, err := e.Verify()
	if err != nil {
		t.Fatal(err)
	}
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	self, err := trust.Sign(trust.LeafTemplate(e.Instance.Name(), trust.ValidFor(time.Hour), x509.ExtKeyUsageServerAuth), nil, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	m := &fakeInstance{
		key: key,
		cert: &tls.Certificate{
			Certificate: [][]byte{self.Raw},
			PrivateKey:  key,
		},
		token: token,
		id:    e.Instance,
	}

	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternEnroll), m.enroll)
	mux.HandleFunc(route(http.MethodPost, agent.PatternCertify), m.certify)
	mux.HandleFunc(route(http.MethodPost, agent.PatternHandshake), func(w http.ResponseWriter, r *http.Request) {
		writeBody(t, w, http.StatusOK, agent.MediaTypeHandshakeResponse, agent.HandshakeResponse{Version: agent.Version})
	})
	mux.HandleFunc(route(http.MethodGet, agent.PatternHealth), func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{
		Handler:   mux,
		TLSConfig: trust.ServerConfig(m.certificate, root, func() *x509.RevocationList { return crl }),
	}
	go srv.ServeTLS(ln, "", "")
	t.Cleanup(func() { srv.Close() })
	return ln.Addr().String()
}

func (m *fakeInstance) certificate() *tls.Certificate {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cert
}

func (m *fakeInstance) enroll(w http.ResponseWriter, r *http.Request) {
	ekm, err := trust.Exporter(*r.TLS)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	request, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		DNSNames: []string{m.id.Name()},
	}, m.key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	data, _ := codec.Encode(agent.EnrollResponse{
		Request: request,
		Proof:   trust.TokenProof(m.token, ekm),
	}, agent.BodyFormat)
	w.Header().Set(httpx.HeaderContentType, agent.MediaTypeEnrollResponse.With(agent.BodyFormat))
	w.Write(data)
}

func (m *fakeInstance) certify(w http.ResponseWriter, r *http.Request) {
	var req agent.CertifyRequest
	if err := httpx.DecodeRequest(r, agent.MediaTypeCertifyRequest, agent.BodyFormat, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	m.cert = &tls.Certificate{
		Certificate: [][]byte{req.Certificate},
		PrivateKey:  m.key,
	}
	m.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func TestCreateInstanceRecord(t *testing.T) {
	useStateDirs(t)

	data, err := createInstanceRecord("crux")
	if err != nil {
		t.Fatalf("createInstanceRecord() = %v, want nil", err)
	}
	var e trust.Enrollment
	if err := codec.Decode(data, &e, codec.JSON); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.Verify(); err != nil {
		t.Errorf("enrollment Verify() = %v, want nil", err)
	}
	rec, err := instances.Read(dirs.Instances(), "crux")
	if err != nil {
		t.Fatal(err)
	}
	if rec.ID != e.Instance || string(rec.Token) != string(e.Token) {
		t.Error("record does not match the enrollment data")
	}
}

func TestEnrollAndConnect(t *testing.T) {
	useStateDirs(t)
	data, err := createInstanceRecord("crux")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := instances.Read(dirs.Instances(), "crux")
	if err != nil {
		t.Fatal(err)
	}
	addr := startInstance(t, data, rec.Token)

	if err := waitForInstance(context.Background(), "crux", addr); err != nil {
		t.Fatalf("waitForInstance() = %v, want nil", err)
	}
	rec, err = instances.Read(dirs.Instances(), "crux")
	if err != nil {
		t.Fatal(err)
	}
	if !rec.Enrolled() {
		t.Error("record Enrolled() = false, want true")
	}

	rt, err := connectInstance(context.Background(), "crux", addr)
	if err != nil {
		t.Fatalf("connectInstance() = %v, want nil", err)
	}
	defer rt.Close()
	if err := rt.Health(context.Background()); err != nil {
		t.Errorf("Health() = %v, want nil", err)
	}
}

func TestEnrollWrongToken(t *testing.T) {
	useStateDirs(t)
	data, err := createInstanceRecord("crux")
	if err != nil {
		t.Fatal(err)
	}
	addr := startInstance(t, data, trust.NewToken())

	if err := enrollInstance(context.Background(), "crux", addr); !errors.Is(err, trust.ErrInvalidProof) {
		t.Errorf("enrollInstance() = %v, want %v", err, trust.ErrInvalidProof)
	}
}

func TestConnectNotEnrolled(t *testing.T) {
	useStateDirs(t)
	if _, err := createInstanceRecord("crux"); err != nil {
		t.Fatal(err)
	}

	if _, err := connectInstance(context.Background(), "crux", "127.0.0.1:1"); !errors.Is(err, ErrInstanceNotEnrolled) {
		t.Errorf("connectInstance() = %v, want %v", err, ErrInstanceNotEnrolled)
	}
}

func TestWaitForInstanceCancelled(t *testing.T) {
	useStateDirs(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := waitForInstance(ctx, "crux", "127.0.0.1:1"); !errors.Is(err, context.Canceled) {
		t.Errorf("waitForInstance() = %v, want %v", err, context.Canceled)
	}
}

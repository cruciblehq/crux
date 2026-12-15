package authority

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/codec"
	"github.com/cruciblehq/crux/trust"
	"github.com/cruciblehq/crux/xhttp"
	"github.com/cruciblehq/crux/xmime"
)

type fakeInstance struct {
	mu    sync.Mutex
	key   ed25519.PrivateKey
	cert  *tls.Certificate
	token []byte
	id    trust.InstanceID
}

func route(method, pattern string) string {
	return fmt.Sprintf("%s %s", method, pattern)
}

func writeBody(t *testing.T, w http.ResponseWriter, status int, mt xmime.MediaType, v any) {
	t.Helper()
	if err := xhttp.Write(w, mt, agent.BodyFormat, status, v); err != nil {
		t.Fatalf("write response: %v", err)
	}
}

func serveInstance(t *testing.T, enrollment, token []byte) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	serveInstanceOn(t, ln, enrollment, token)
	return ln.Addr().String()
}

func serveInstanceOn(t *testing.T, ln net.Listener, enrollment, token []byte) {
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

	srv := &http.Server{
		Handler:   mux,
		TLSConfig: trust.ServerConfig(m.certificate, root, func() *x509.RevocationList { return crl }),
	}
	go srv.ServeTLS(ln, "", "")
	t.Cleanup(func() { srv.Close() })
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
	w.Header().Set(xhttp.HeaderContentType, agent.MediaTypeEnrollResponse.With(agent.BodyFormat))
	w.Write(data)
}

func (m *fakeInstance) certify(w http.ResponseWriter, r *http.Request) {
	var req agent.CertifyRequest
	if err := xhttp.DecodeRequest(r, agent.MediaTypeCertifyRequest, agent.BodyFormat, &req); err != nil {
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

func TestCreateInstance(t *testing.T) {
	a, _, _ := openTest(t)

	data, err := a.CreateInstance("crux")
	if err != nil {
		t.Fatalf("CreateInstance() = %v, want nil", err)
	}
	var e trust.Enrollment
	if err := codec.Decode(data, &e, codec.JSON); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.Verify(); err != nil {
		t.Errorf("enrollment Verify() = %v, want nil", err)
	}
	rec, err := readRecord(a.instancesDir, "crux")
	if err != nil {
		t.Fatal(err)
	}
	if rec.ID != e.Instance || string(rec.Token) != string(e.Token) {
		t.Error("record does not match the enrollment data")
	}
}

func TestCreateInstanceExists(t *testing.T) {
	a, _, _ := openTest(t)
	if _, err := a.CreateInstance("crux"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateInstance("crux"); !errors.Is(err, ErrRecordExists) {
		t.Errorf("CreateInstance() = %v, want %v", err, ErrRecordExists)
	}
}

func TestRemoveInstance(t *testing.T) {
	a, _, _ := openTest(t)
	if _, err := a.CreateInstance("crux"); err != nil {
		t.Fatal(err)
	}

	if err := a.RemoveInstance("crux"); err != nil {
		t.Fatalf("RemoveInstance() = %v, want nil", err)
	}
	if err := a.RemoveInstance("crux"); !errors.Is(err, ErrRecordNotFound) {
		t.Errorf("RemoveInstance() again = %v, want %v", err, ErrRecordNotFound)
	}
}

func TestAwaitAndConnectInstance(t *testing.T) {
	a, _, _ := openTest(t)
	data, err := a.CreateInstance("crux")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := readRecord(a.instancesDir, "crux")
	if err != nil {
		t.Fatal(err)
	}
	addr := serveInstance(t, data, rec.Token)

	if err := a.AwaitInstance(context.Background(), "crux", addr); err != nil {
		t.Fatalf("AwaitInstance() = %v, want nil", err)
	}
	rec, err = readRecord(a.instancesDir, "crux")
	if err != nil {
		t.Fatal(err)
	}
	if !rec.enrolled() {
		t.Error("record enrolled() = false, want true")
	}

	ag, err := a.ConnectInstance(context.Background(), "crux", addr)
	if err != nil {
		t.Fatalf("ConnectInstance() = %v, want nil", err)
	}
	defer ag.Close()
	if err := ag.Health(context.Background()); err != nil {
		t.Errorf("Health() = %v, want nil", err)
	}
}

func TestEnrollInstanceWrongToken(t *testing.T) {
	a, _, _ := openTest(t)
	data, err := a.CreateInstance("crux")
	if err != nil {
		t.Fatal(err)
	}
	addr := serveInstance(t, data, trust.NewToken())

	if err := a.EnrollInstance(context.Background(), "crux", addr); !errors.Is(err, trust.ErrInvalidProof) {
		t.Errorf("EnrollInstance() = %v, want %v", err, trust.ErrInvalidProof)
	}
}

func TestConnectInstanceNotEnrolled(t *testing.T) {
	a, _, _ := openTest(t)
	if _, err := a.CreateInstance("crux"); err != nil {
		t.Fatal(err)
	}

	if _, err := a.ConnectInstance(context.Background(), "crux", "127.0.0.1:1"); !errors.Is(err, ErrInstanceNotEnrolled) {
		t.Errorf("ConnectInstance() = %v, want %v", err, ErrInstanceNotEnrolled)
	}
}

func TestAwaitInstanceCancelled(t *testing.T) {
	a, _, _ := openTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := a.AwaitInstance(ctx, "crux", "127.0.0.1:1"); !errors.Is(err, context.Canceled) {
		t.Errorf("AwaitInstance() = %v, want %v", err, context.Canceled)
	}
}

func TestAwaitInstanceBeforeListening(t *testing.T) {
	a, _, _ := openTest(t)
	data, err := a.CreateInstance("crux")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := readRecord(a.instancesDir, "crux")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	done := make(chan error, 1)
	go func() {
		done <- a.AwaitInstance(context.Background(), "crux", addr)
	}()
	// Another process may take the port in between, which fails the test rather than passing it wrongly.
	ln, err = net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	serveInstanceOn(t, ln, data, rec.Token)
	if err := <-done; err != nil {
		t.Errorf("AwaitInstance() = %v, want nil", err)
	}
}

func TestUnreachableRefused(t *testing.T) {
	a, _, _ := openTest(t)
	if _, err := a.CreateInstance("crux"); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	err = a.EnrollInstance(context.Background(), "crux", addr)
	if !unreachable(err) {
		t.Errorf("unreachable(%v) = false, want true", err)
	}
}

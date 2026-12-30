package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/trust"
)

func serveEnrollment(t *testing.T, mux *http.ServeMux) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	c := NewEnrollmentClient(srv.Listener.Addr().String(), tlsConfig(srv))
	t.Cleanup(func() { c.Close() })
	return c
}

func TestEnroll(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternEnroll), func(w http.ResponseWriter, r *http.Request) {
		writeBody(t, w, http.StatusOK, agent.MediaTypeEnrollResponse, agent.EnrollResponse{
			Request: []byte("csr"),
			Proof: trust.Proof{
				Type:  trust.ProofToken,
				Value: []byte("mac"),
			},
		})
	})
	er, state, err := serveEnrollment(t, mux).Enroll(context.Background())
	if err != nil {
		t.Fatalf("Enroll() = %v, want nil", err)
	}
	if string(er.Request) != "csr" {
		t.Errorf("Request = %q, want %q", er.Request, "csr")
	}
	if !state.HandshakeComplete {
		t.Error("HandshakeComplete = false, want the TLS session of the response")
	}
}

func TestCertify(t *testing.T) {
	var got agent.CertifyRequest
	mux := http.NewServeMux()
	mux.HandleFunc(route(http.MethodPost, agent.PatternCertify), func(w http.ResponseWriter, r *http.Request) {
		readBody(t, r, agent.MediaTypeCertifyRequest, &got)
		w.WriteHeader(http.StatusNoContent)
	})
	if err := serveEnrollment(t, mux).Certify(context.Background(), []byte("der")); err != nil {
		t.Fatalf("Certify() = %v, want nil", err)
	}
	if string(got.Certificate) != "der" {
		t.Errorf("Certificate = %q, want %q", got.Certificate, "der")
	}
}

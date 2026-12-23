package registry

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/reference"
	"github.com/cruciblehq/crux/xhttp"
)

var errUnreadable = crex.New("unreadable")

type fakeCredentials struct {
	byRegistry map[reference.Registry]string
	err        error
}

func (f fakeCredentials) Credential(_ context.Context, r reference.Registry) (string, error) {
	return f.byRegistry[r], f.err
}

func authServer(t *testing.T) (reference.Registry, *string) {
	t.Helper()
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get(xhttp.HeaderAuthorization)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return reference.MustParseRegistry(srv.URL), &auth
}

func testClient(t *testing.T, reg reference.Registry, credentials Credentials) *Client {
	t.Helper()
	c, err := NewClient(reg, credentials, nil)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNewClient(t *testing.T) {
	if _, err := NewClient(reference.MustParseRegistry("https://hub.example.com"), nil, nil); err != nil {
		t.Errorf("NewClient() = %v, want nil", err)
	}
}

func TestNewClient_MissingRegistry(t *testing.T) {
	if _, err := NewClient(reference.Registry{}, nil, nil); !errors.Is(err, ErrMissingRegistry) {
		t.Errorf("NewClient() = %v, want %v", err, ErrMissingRegistry)
	}
}

func TestClient_MissingRegistry(t *testing.T) {
	c := &Client{}
	if _, err := c.ReadNamespace(context.Background(), "acme"); !errors.Is(err, ErrMissingRegistry) {
		t.Errorf("ReadNamespace() = %v, want %v", err, ErrMissingRegistry)
	}
}

func TestClient_SendsCredential(t *testing.T) {
	reg, auth := authServer(t)
	c := testClient(t, reg, fakeCredentials{
		byRegistry: map[reference.Registry]string{
			reg: "secret",
		},
	})
	if err := c.RemoveNamespace(context.Background(), "acme"); err != nil {
		t.Fatal(err)
	}
	if *auth != "Bearer secret" {
		t.Errorf("Authorization = %q, want %q", *auth, "Bearer secret")
	}
}

func TestClient_NoCredential(t *testing.T) {
	reg, auth := authServer(t)
	other := reference.MustParseRegistry("https://other.example.com")
	for _, creds := range []Credentials{
		nil,
		fakeCredentials{byRegistry: map[reference.Registry]string{other: "secret"}},
	} {
		c := testClient(t, reg, creds)
		if err := c.RemoveNamespace(context.Background(), "acme"); err != nil {
			t.Fatal(err)
		}
		if *auth != "" {
			t.Errorf("Authorization = %q, want none", *auth)
		}
	}
}

func TestClient_CredentialError(t *testing.T) {
	reg, _ := authServer(t)
	c := testClient(t, reg, fakeCredentials{err: errUnreadable})
	if err := c.RemoveNamespace(context.Background(), "acme"); !errors.Is(err, errUnreadable) {
		t.Errorf("RemoveNamespace() = %v, want %v", err, errUnreadable)
	}
}

func TestClient_MakeReleasePublic(t *testing.T) {
	var method, path, accept string
	var bodyLen int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, accept, bodyLen = r.Method, r.URL.Path, r.Header.Get(xhttp.HeaderAccept), r.ContentLength
		rel := validRelease()
		rel.Public = true
		_ = xhttp.Write(w, MediaTypeRelease, BodyFormat, http.StatusOK, rel)
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	rel, err := c.MakeReleasePublic(context.Background(), "ns", "res", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPut {
		t.Errorf("method = %q, want %q", method, http.MethodPut)
	}
	if path != ReleasePublicPath("ns", "res", "1.0.0") {
		t.Errorf("path = %q, want %q", path, ReleasePublicPath("ns", "res", "1.0.0"))
	}
	if accept != MediaTypeRelease.With(BodyFormat) {
		t.Errorf("Accept = %q, want %q", accept, MediaTypeRelease.With(BodyFormat))
	}
	if bodyLen != 0 {
		t.Errorf("body length = %d, want 0", bodyLen)
	}
	if !rel.Public {
		t.Error("Public = false, want true")
	}
}

func TestClient_UpdateNamespace(t *testing.T) {
	var method, path, contentType, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		method, path, contentType, body = r.Method, r.URL.Path, r.Header.Get(xhttp.HeaderContentType), string(data)
		ns := validNamespace()
		ns.Description = "new"
		_ = xhttp.Write(w, MediaTypeNamespace, BodyFormat, http.StatusOK, ns)
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	ns, err := c.UpdateNamespace(context.Background(), "ns", NamespaceUpdate{Description: "new"})
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPatch {
		t.Errorf("method = %q, want %q", method, http.MethodPatch)
	}
	if path != NamespacePath("ns") {
		t.Errorf("path = %q, want %q", path, NamespacePath("ns"))
	}
	if contentType != MediaTypeNamespaceUpdate.With(BodyFormat) {
		t.Errorf("Content-Type = %q, want %q", contentType, MediaTypeNamespaceUpdate.With(BodyFormat))
	}
	if !strings.Contains(body, `"description":"new"`) || strings.Contains(body, `"name"`) {
		t.Errorf("body = %s, want only the description", body)
	}
	if ns.Description != "new" {
		t.Errorf("Description = %q, want %q", ns.Description, "new")
	}
}

func TestClient_UpdateResource(t *testing.T) {
	var method, path, contentType, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		method, path, contentType, body = r.Method, r.URL.Path, r.Header.Get(xhttp.HeaderContentType), string(data)
		res := validResource()
		res.Description = "new"
		_ = xhttp.Write(w, MediaTypeResource, BodyFormat, http.StatusOK, res)
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	res, err := c.UpdateResource(context.Background(), "ns", "res", ResourceUpdate{Description: "new"})
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPatch {
		t.Errorf("method = %q, want %q", method, http.MethodPatch)
	}
	if path != ResourcePath("ns", "res") {
		t.Errorf("path = %q, want %q", path, ResourcePath("ns", "res"))
	}
	if contentType != MediaTypeResourceUpdate.With(BodyFormat) {
		t.Errorf("Content-Type = %q, want %q", contentType, MediaTypeResourceUpdate.With(BodyFormat))
	}
	if !strings.Contains(body, `"description":"new"`) || strings.Contains(body, `"name"`) || strings.Contains(body, `"type"`) {
		t.Errorf("body = %s, want only the description", body)
	}
	if res.Description != "new" {
		t.Errorf("Description = %q, want %q", res.Description, "new")
	}
}

func TestClient_CreateNamespace(t *testing.T) {
	var method, path, contentType, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		method, path, contentType, body = r.Method, r.URL.Path, r.Header.Get(xhttp.HeaderContentType), string(data)
		ns := validNamespace()
		ns.Name = "ns"
		ns.Description = "first"
		_ = xhttp.Write(w, MediaTypeNamespace, BodyFormat, http.StatusCreated, ns)
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	ns, err := c.CreateNamespace(context.Background(), "ns", NamespaceInfo{Description: "first"})
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPut {
		t.Errorf("method = %q, want %q", method, http.MethodPut)
	}
	if path != NamespacePath("ns") {
		t.Errorf("path = %q, want %q", path, NamespacePath("ns"))
	}
	if contentType != MediaTypeNamespaceInfo.With(BodyFormat) {
		t.Errorf("Content-Type = %q, want %q", contentType, MediaTypeNamespaceInfo.With(BodyFormat))
	}
	if !strings.Contains(body, `"description":"first"`) || strings.Contains(body, `"name"`) {
		t.Errorf("body = %s, want only the description", body)
	}
	if ns.Name != "ns" {
		t.Errorf("Name = %q, want %q", ns.Name, "ns")
	}
}

func TestClient_CreateResource(t *testing.T) {
	var method, path, contentType, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		method, path, contentType, body = r.Method, r.URL.Path, r.Header.Get(xhttp.HeaderContentType), string(data)
		res := validResource()
		res.Namespace = "ns"
		res.Name = "res"
		_ = xhttp.Write(w, MediaTypeResource, BodyFormat, http.StatusCreated, res)
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	res, err := c.CreateResource(context.Background(), "ns", "res", ResourceInfo{Type: "widget"})
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPut {
		t.Errorf("method = %q, want %q", method, http.MethodPut)
	}
	if path != ResourcePath("ns", "res") {
		t.Errorf("path = %q, want %q", path, ResourcePath("ns", "res"))
	}
	if contentType != MediaTypeResourceInfo.With(BodyFormat) {
		t.Errorf("Content-Type = %q, want %q", contentType, MediaTypeResourceInfo.With(BodyFormat))
	}
	if !strings.Contains(body, `"type":"widget"`) || strings.Contains(body, `"name"`) {
		t.Errorf("body = %s, want the type and no name", body)
	}
	if res.Name != "res" {
		t.Errorf("Name = %q, want %q", res.Name, "res")
	}
}

func TestClient_CreateRelease(t *testing.T) {
	var method, path, accept, body string
	var readErr error
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, accept = r.Method, r.URL.Path, r.Header.Get(xhttp.HeaderAccept)
		var info ReleaseInfo
		data, err := xhttp.ReadMultipart(r.Header.Get(xhttp.HeaderContentType), r.Body, MediaTypeReleaseInfo, BodyFormat, &info, MediaTypeArchive)
		if err != nil {
			readErr = err
		} else {
			archive, _ := io.ReadAll(data)
			body = string(archive)
		}
		_ = xhttp.Write(w, MediaTypeRelease, BodyFormat, http.StatusCreated, validRelease())
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	rel, err := c.CreateRelease(context.Background(), "ns", "res", "1.0.0", ReleaseInfo{}, strings.NewReader("archive"))
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPut {
		t.Errorf("method = %q, want %q", method, http.MethodPut)
	}
	if path != ReleasePath("ns", "res", "1.0.0") {
		t.Errorf("path = %q, want %q", path, ReleasePath("ns", "res", "1.0.0"))
	}
	if readErr != nil {
		t.Errorf("ReadMultipart() = %v, want a release info message and an archive", readErr)
	}
	if accept != MediaTypeRelease.With(BodyFormat) {
		t.Errorf("Accept = %q, want %q", accept, MediaTypeRelease.With(BodyFormat))
	}
	if body != "archive" {
		t.Errorf("body = %q, want %q", body, "archive")
	}
	if rel.Version != "1.0.0" {
		t.Errorf("Version = %q, want %q", rel.Version, "1.0.0")
	}
}

func TestClient_CreateReleaseUnreadableArchive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		_ = xhttp.Write(w, MediaTypeRelease, BodyFormat, http.StatusCreated, validRelease())
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	_, err := c.CreateRelease(context.Background(), "ns", "res", "1.0.0", ReleaseInfo{}, iotest.ErrReader(errUnreadable))
	if err == nil {
		t.Error("CreateRelease() = nil, want an error")
	}
}

func TestClient_ListNamespaces_SendsPage(t *testing.T) {
	var path, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.Path, r.URL.RawQuery
		_ = xhttp.Write(w, MediaTypeNamespaceList, BodyFormat, http.StatusOK, NamespaceList{
			Namespaces: []Namespace{validNamespace()},
			NextCursor: "next",
		})
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	list, err := c.ListNamespaces(context.Background(), Page{
		Cursor: "abc",
		Limit:  5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if path != NamespaceListPath() {
		t.Errorf("path = %q, want %q", path, NamespaceListPath())
	}
	if query != "cursor=abc&limit=5" {
		t.Errorf("query = %q, want %q", query, "cursor=abc&limit=5")
	}
	if len(list.Namespaces) != 1 {
		t.Errorf("len(Namespaces) = %d, want 1", len(list.Namespaces))
	}
	if list.NextCursor != "next" {
		t.Errorf("NextCursor = %q, want %q", list.NextCursor, "next")
	}
}

func TestClient_ListResources_FirstPageHasNoQuery(t *testing.T) {
	var path, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.Path, r.URL.RawQuery
		w.Write([]byte(`{"resources":[]}`))
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	list, err := c.ListResources(context.Background(), "ns", Page{})
	if err != nil {
		t.Fatal(err)
	}
	if path != ResourceListPath("ns") {
		t.Errorf("path = %q, want %q", path, ResourceListPath("ns"))
	}
	if query != "" {
		t.Errorf("query = %q, want empty", query)
	}
	if list.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", list.NextCursor)
	}
}

func TestClient_ListReleases_SendsCursor(t *testing.T) {
	var path, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.Path, r.URL.RawQuery
		w.Write([]byte(`{"releases":[]}`))
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	if _, err := c.ListReleases(context.Background(), "ns", "res", Page{Cursor: "a b"}); err != nil {
		t.Fatal(err)
	}
	if path != ReleaseListPath("ns", "res") {
		t.Errorf("path = %q, want %q", path, ReleaseListPath("ns", "res"))
	}
	if query != "cursor=a+b" {
		t.Errorf("query = %q, want %q", query, "cursor=a+b")
	}
}

func TestClient_InvalidAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = xhttp.Write(w, MediaTypeNamespace, BodyFormat, http.StatusOK, Namespace{Name: "acme"})
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	_, err := c.ReadNamespace(context.Background(), "acme")
	if blame := crex.BlameOf(err); blame != crex.BlameSystem {
		t.Errorf("BlameOf(ReadNamespace()) = %q, want %q", blame, crex.BlameSystem)
	}
}

func TestClient_InvalidRequestBody(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		t.Error("the server was called, want an invalid request refused by the client")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)
	_, err := c.CreateResource(context.Background(), "ns", "res", ResourceInfo{Type: "Not A Type"})
	if !errors.Is(err, reference.ErrInvalidType) {
		t.Errorf("CreateResource() = %v, want %v", err, reference.ErrInvalidType)
	}
	if called {
		t.Error("called = true, want false")
	}
}

func errorServer(t *testing.T, e Error) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = xhttp.Write(w, MediaTypeError, BodyFormat, e.Code.HTTPStatus(), e)
	}))
	t.Cleanup(srv.Close)
	return testClient(t, reference.MustParseRegistry(srv.URL), nil)
}

func TestClient_RegistryErrorPassesThrough(t *testing.T) {
	c := errorServer(t, Error{
		Code:    ErrorCodeNotFound,
		Message: "namespace not found",
	})

	_, err := c.ReadNamespace(context.Background(), "ns")

	var regErr *Error
	if !errors.As(err, &regErr) || regErr.Code != ErrorCodeNotFound {
		t.Errorf("ReadNamespace() = %v, want a registry error with code %q", err, ErrorCodeNotFound)
	}
}

func TestClient_UndecodableError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html>bad gateway</html>"))
	}))
	t.Cleanup(srv.Close)
	c := testClient(t, reference.MustParseRegistry(srv.URL), nil)

	_, err := c.ReadNamespace(context.Background(), "ns")

	if !errors.Is(err, ErrInvalidError) {
		t.Errorf("ReadNamespace() = %v, want %v", err, ErrInvalidError)
	}
}

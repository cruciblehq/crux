package compute

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"path"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/utils/crex"
	"github.com/cruciblehq/crux/utils/httpx"
)

// Imports a package archive and returns the digest the agent keeps it under.
//
// The agent answers with the path of the archive in the Location header, and
// the digest is its last segment.
func (c *client) ImportPackage(ctx context.Context, r io.Reader) (string, error) {
	resp, err := c.do(ctx, http.MethodPost, agent.PackageListPath(), nil, agent.MediaTypePackageArchive.String(), r)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if err := checkResponse(resp, subject{}, http.StatusCreated, ""); err != nil {
		return "", err
	}
	return packageDigest(resp.Header.Get(httpx.HeaderLocation))
}

// Returns the digest of the package archive at location, a path built by
// [agent.PackagePath] or a URL with such a path.
func packageDigest(location string) (string, error) {
	u, err := url.Parse(location)
	if err != nil {
		return "", crex.Wrapf(ErrCruxd, err, "package location %q", location)
	}
	dir, digest := path.Split(u.Path)
	if path.Clean(dir) != agent.PackageListPath() || digest == "" {
		return "", crex.Newf(ErrCruxd, "package location %q is not the path of a package archive", location)
	}
	return digest, nil
}

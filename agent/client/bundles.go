package client

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"path"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/xhttp"
)

// Imports a bundle and returns the digest the agent keeps it under.
//
// The agent answers with the bundle's path in the Location header, and the
// digest is its last segment.
func (c *Client) ImportBundle(ctx context.Context, r io.Reader) (string, error) {
	resp, err := c.do(ctx, http.MethodPost, agent.BundleListPath(), nil, agent.MediaTypeBundle.String(), r)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if err := checkResponse(resp, subject{}, http.StatusCreated, ""); err != nil {
		return "", err
	}
	return bundleDigest(resp.Header.Get(xhttp.HeaderLocation))
}

// Returns the digest of the bundle at location, a path built by
// [agent.BundlePath] or a URL with such a path.
func bundleDigest(location string) (string, error) {
	u, err := url.Parse(location)
	if err != nil {
		return "", crex.Wrapf(ErrAgent, err, "bundle location %q", location)
	}
	dir, digest := path.Split(u.Path)
	if path.Clean(dir) != agent.BundleListPath() || digest == "" {
		return "", crex.Newf(ErrAgent, "bundle location %q is not a bundle's path", location)
	}
	return digest, nil
}

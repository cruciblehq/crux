package client

import (
	"context"
	"io"
	"net/http"
	"net/url"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Imports an OCI image archive into the agent's image store, held by the
// lease.
func (c *Client) ImportImage(ctx context.Context, lease agent.LeaseID, r io.Reader) (agent.ImageID, error) {
	resp, err := c.do(ctx, http.MethodPost, agent.LeaseImageListPath(lease), nil, agent.MediaTypeImageArchive.String(), r)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var img agent.Image
	if err := decodeResponse(resp, subject{lease: lease}, http.StatusCreated, agent.MediaTypeImage, &img); err != nil {
		return "", err
	}
	return img.ID, nil
}

// Writes the image as an OCI tar archive to w.
func (c *Client) ExportImage(ctx context.Context, image agent.ImageID, w io.Writer) error {
	resp, err := c.do(ctx, http.MethodGet, agent.ImageArchivePath(image), nil, "", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := checkResponse(resp, subject{image: image}, http.StatusOK, agent.MediaTypeImageArchive.String()); err != nil {
		return err
	}
	if _, err := io.Copy(w, resp.Body); err != nil {
		return crex.Wrapf(ErrCruxd, err, "the archive of image %s could not be received", image)
	}
	return nil
}

// Returns the directory at path in the image as a tar stream.
//
// The returned [io.ReadCloser] streams the response body and must be closed
// by the caller.
func (c *Client) ExportImageFiles(ctx context.Context, image agent.ImageID, path string) (io.ReadCloser, error) {
	query := url.Values{
		agent.QueryPath: {path},
	}
	resp, err := c.do(ctx, http.MethodGet, agent.ImageFilesPath(image), query, "", nil)
	if err != nil {
		return nil, err
	}
	s := subject{
		image: image,
		path:  path,
	}
	if err := checkResponse(resp, s, http.StatusOK, agent.MediaTypeFileTree.String()); err != nil {
		resp.Body.Close()
		return nil, err
	}
	return resp.Body, nil
}

// Returns the image's configuration.
func (c *Client) ReadImageConfig(ctx context.Context, image agent.ImageID) (agent.ImageConfig, error) {
	var cfg agent.ImageConfig
	if err := c.call(ctx, http.MethodGet, agent.ImageConfigPath(image), subject{image: image}, message{}, http.StatusOK, message{
		agent.MediaTypeImageConfig,
		&cfg,
	}); err != nil {
		return agent.ImageConfig{}, err
	}
	return cfg, nil
}

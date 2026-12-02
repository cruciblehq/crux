package compute

import (
	"context"
	"io"
	"net/http"
	"net/url"

	"github.com/cruciblehq/spec/agent"
	"github.com/cruciblehq/utils-go/crex"
)

// Imports an OCI image archive into the agent's image store.
func (c *client) ImportImage(ctx context.Context, r io.Reader) (agent.ImageID, error) {
	resp, err := c.do(ctx, http.MethodPost, agent.ImageListPath(), nil, agent.MediaTypeImageArchive.String(), r)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var img agent.Image
	if err := decodeResponse(resp, http.StatusCreated, agent.MediaTypeImage, &img); err != nil {
		return "", err
	}
	return img.ID, nil
}

// Writes the image as an OCI tar archive to w.
func (c *client) ExportImage(ctx context.Context, image agent.ImageID, w io.Writer) error {
	resp, err := c.do(ctx, http.MethodGet, agent.ImageArchivePath(image), nil, "", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := checkResponse(resp, http.StatusOK, agent.MediaTypeImageArchive.String()); err != nil {
		return err
	}
	if _, err := io.Copy(w, resp.Body); err != nil {
		return crex.Wrap(ErrCruxd, err)
	}
	return nil
}

// Returns the directory at path in the image as a tar stream.
//
// The returned [io.ReadCloser] streams the response body and must be closed
// by the caller.
func (c *client) ExportImageFiles(ctx context.Context, image agent.ImageID, path string) (io.ReadCloser, error) {
	query := url.Values{agent.QueryPath: {path}}
	resp, err := c.do(ctx, http.MethodGet, agent.ImageFilesPath(image), query, "", nil)
	if err != nil {
		return nil, err
	}
	if err := checkResponse(resp, http.StatusOK, agent.MediaTypeFileTree.String()); err != nil {
		resp.Body.Close()
		return nil, err
	}
	return resp.Body, nil
}

// Returns the config of the image.
func (c *client) ReadImageConfig(ctx context.Context, image agent.ImageID) (agent.ImageConfig, error) {
	var cfg agent.ImageConfig
	if err := c.call(ctx, http.MethodGet, agent.ImageConfigPath(image), "", nil, http.StatusOK, agent.MediaTypeImageConfig, &cfg); err != nil {
		return agent.ImageConfig{}, err
	}
	return cfg, nil
}

// Removes the image from the agent's image store.
func (c *client) RemoveImage(ctx context.Context, image agent.ImageID) error {
	return c.call(ctx, http.MethodDelete, agent.ImagePath(image), "", nil, http.StatusNoContent, "", nil)
}

package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"

	"github.com/cruciblehq/crux/crex"
	"github.com/google/go-containerregistry/pkg/crane"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
)

// Description of errors from importing an image.
const descImportImage = "failed to import image"

// Represents the 'crux import' command.
type ImportCmd struct {
	Image    string `arg:"" help:"OCI image reference (e.g., alpine:3.21)."`
	Output   string `short:"o" required:"" help:"Output file path for the OCI archive."`
	Platform string `short:"p" help:"Target platform (e.g., linux/amd64). Defaults to linux with this computer's architecture."`
}

// Pulls a remote OCI image and saves it as a local OCI archive.
func (c *ImportCmd) Run(ctx context.Context) error {
	p, err := c.platform()
	if err != nil {
		return err
	}

	parsed, err := name.ParseReference(c.Image)
	if err != nil {
		return crex.From(err).
			Description(descImportImage).
			Reason("%q is not a valid image reference", c.Image).
			Recovery("Use an OCI image reference such as 'alpine:3.21' or 'ghcr.io/user/image:tag'.").
			Blame(crex.BlameUser).
			Err()
	}

	slog.InfoContext(ctx, "pulling image...",
		"image", parsed.String(),
		"platform", p.String(),
	)

	img, err := remote.Image(parsed, remote.WithContext(ctx), remote.WithPlatform(*p))
	if err != nil {
		return importError(err)
	}

	if err := crane.Save(img, parsed.String(), c.Output); err != nil {
		return importError(err)
	}

	slog.InfoContext(ctx, "image imported",
		"image", parsed.String(),
		"output", c.Output,
	)
	return nil
}

// Returns the platform to import the image for: the one --platform sets, or
// linux with this computer's architecture.
func (c *ImportCmd) platform() (*v1.Platform, error) {
	platform := cmp.Or(c.Platform, fmt.Sprintf("linux/%s", runtime.GOARCH))
	p, err := v1.ParsePlatform(platform)
	if err != nil {
		return nil, crex.From(err).
			Description(descImportImage).
			Reason("%q is not a valid platform", platform).
			Recovery("Use a platform such as 'linux/amd64' or 'linux/arm64'.").
			Blame(crex.BlameUser).
			Err()
	}
	return p, nil
}

// Wraps err, a failure to import the image, with a description.
//
// The image reference is one of the user's arguments, so an image registry that
// refuses the request with a 4xx status is the user's fault.
func importError(err error) error {
	var tErr *transport.Error
	if errors.As(err, &tErr) && tErr.StatusCode >= 400 && tErr.StatusCode < 500 {
		return crex.From(err).
			Description(descImportImage).
			Reason("the image registry refused the request with status %d", crex.Safe(tErr.StatusCode)).
			Recovery("Check the image reference and your access to the image, then try again.").
			Blame(crex.BlameUser).
			Err()
	}
	return crex.From(crex.Explain(err)).
		Description(descImportImage).
		Err()
}

package containerd

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/content"
	"github.com/containerd/containerd/v2/core/images"
	imgarchive "github.com/containerd/containerd/v2/core/images/archive"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/errdefs"
	"github.com/containerd/platforms"
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Imports an OCI image archive into the agent's image store, held by the lease.
//
// The archive must be in OCI tar format, as [Agent.ExportImage] writes it. When
// the archive holds several images, only the first is kept. The image is named
// by its manifest's digest and unpacked so all layer snapshots exist. Fails
// with [agent.ErrLeaseNotFound] when there is no such lease.
func (a *Agent) ImportImage(ctx context.Context, lease agent.LeaseID, r io.Reader) (_ agent.ImageID, err error) {
	defer describe(&err, "failed to import an image")
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return "", err
	}
	release, err := a.useLease(lease)
	if err != nil {
		return "", err
	}
	defer release()
	ctx = namespaces.WithNamespace(ctx, a.namespace)
	img, err := a.importArchive(ctx, r)
	if err != nil {
		return "", err
	}
	id := agent.ImageID(img.Name())
	a.holdImage(lease, id)
	if err := img.Unpack(ctx, overlayfsSnapshotter); err != nil {
		return "", crex.Wrapf(ErrImport, err, "the layers of image %s could not be unpacked", id)
	}
	slog.DebugContext(ctx, "image imported",
		"image", id,
		"lease", lease,
	)
	return id, nil
}

// Writes the image as an OCI tar archive to w.
//
// The archive holds all layer blobs, manifests, and descriptors, and can be
// imported again with [Agent.ImportImage]. Fails with [agent.ErrImageNotFound]
// when the store has no such image.
func (a *Agent) ExportImage(ctx context.Context, image agent.ImageID, w io.Writer) (err error) {
	defer describe(&err, "failed to export image %s", image)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return err
	}
	defer a.useImage(image)()
	ctx = namespaces.WithNamespace(ctx, a.namespace)
	if _, err := a.image(ctx, image); err != nil {
		return err
	}

	// The Docker manifest needs image names that are references, which a
	// digest is not.
	err = a.conn.Export(ctx, w,
		imgarchive.WithImage(a.conn.ImageService(), string(image)),
		imgarchive.WithSkipDockerManifest(),
	)
	if err != nil {
		return crex.Wrapf(ErrContainer, err, "image %s could not be exported", image)
	}
	return nil
}

// Returns the directory at path in the image as an uncompressed tar stream.
//
// path is passed through [path.Clean] and matched against the merged view of
// all image layers. Fails with [agent.ErrImageNotFound] when the store has no
// such image, and [agent.ErrPathNotFound] when no layer holds path. The caller
// must close the returned [io.ReadCloser].
func (a *Agent) ExportImageFiles(ctx context.Context, image agent.ImageID, path string) (_ io.ReadCloser, err error) {
	defer describe(&err, "failed to export the files of image %s", image)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return nil, err
	}
	defer a.useImage(image)()
	ctx = namespaces.WithNamespace(ctx, a.namespace)
	img, err := a.image(ctx, image)
	if err != nil {
		return nil, err
	}
	cs := a.conn.ContentStore()
	mfst, err := images.Manifest(ctx, cs, img.Target(), nil)
	if err != nil {
		return nil, crex.Wrapf(ErrContainer, err, "the manifest of image %s could not be read", img.Name())
	}
	entries, err := collectLayerEntries(ctx, cs, mfst.Layers, path)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, crex.Newf(agent.ErrPathNotFound, "no layer of image %q holds path %q", image, path)
	}
	pr, pw := io.Pipe()
	go func() {
		pw.CloseWithError(crex.Catch(func() error {
			return streamAllEntries(ctx, cs, mfst.Layers, entries, pw)
		}))
	}()
	return pr, nil
}

// Returns the image's configuration.
//
// The configuration holds the execution defaults baked into the image, which
// [agent.ExecOptions] can override. Fails with
// [agent.ErrImageNotFound] when the store has no such image.
func (a *Agent) ReadImageConfig(ctx context.Context, image agent.ImageID) (_ agent.ImageConfig, err error) {
	defer describe(&err, "failed to read the configuration of image %s", image)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return agent.ImageConfig{}, err
	}
	defer a.useImage(image)()
	ctx = namespaces.WithNamespace(ctx, a.namespace)
	img, err := a.image(ctx, image)
	if err != nil {
		return agent.ImageConfig{}, err
	}
	_, cfg, err := readImageConfig(ctx, a.conn.ContentStore(), img.Target())
	if err != nil {
		return agent.ImageConfig{}, err
	}
	return cfg.Config, nil
}

// Returns the image named id in ctx's namespace.
//
// Fails with [agent.ErrImageNotFound] when the namespace
// has no such image.
func (a *Agent) image(ctx context.Context, id agent.ImageID) (containerd.Image, error) {
	img, err := a.conn.GetImage(ctx, string(id))
	if errdefs.IsNotFound(err) {
		return nil, crex.Newf(agent.ErrImageNotFound, "image %q is not in the store", id)
	}
	if err != nil {
		return nil, crex.Wrapf(ErrContainer, err, "image %s could not be read from the store", id)
	}
	return img, nil
}

// Imports the OCI image archive r into ctx's namespace and returns its first
// image, named by its manifest's digest.
//
// When the archive names its image by an index, the manifest for the instance's
// platform is used. The names the archive gives its images are deleted, so the
// digest is the only name. The image is not unpacked.
func (a *Agent) importArchive(ctx context.Context, r io.Reader) (containerd.Image, error) {
	imgs, err := a.conn.Import(ctx, r, containerd.WithDigestRef(digest.Digest.String))
	if err != nil {
		return nil, crex.Wrapf(ErrImport, err, "the archive could not be imported")
	}
	if len(imgs) == 0 {
		return nil, crex.Newf(ErrMissingImage, "image archive holds no image")
	}
	target, err := manifestDescriptor(ctx, a.conn.ContentStore(), imgs[0].Target)
	if err != nil {
		return nil, err
	}
	rec, err := registerImage(ctx, a.conn, target)
	if err != nil {
		return nil, err
	}
	if err := a.deleteOtherImageNames(ctx, imgs, rec.Name); err != nil {
		return nil, err
	}
	return containerd.NewImage(a.conn, rec), nil
}

// Deletes the names of imgs from ctx's namespace, except kept.
func (a *Agent) deleteOtherImageNames(ctx context.Context, imgs []images.Image, kept string) error {
	is := a.conn.ImageService()
	for _, img := range imgs {
		if img.Name == kept {
			continue
		}
		if err := is.Delete(ctx, img.Name); err != nil && !errdefs.IsNotFound(err) {
			return crex.Wrapf(ErrImport, err, "name %s the archive gave could not be deleted", img.Name)
		}
	}
	return nil
}

// Returns the descriptor of the image manifest desc names.
//
// desc is returned when it is a manifest. For an index, the first manifest
// for the instance's platform is resolved in turn.
func manifestDescriptor(ctx context.Context, cs content.Store, desc ocispec.Descriptor) (ocispec.Descriptor, error) {
	if !images.IsIndexType(desc.MediaType) {
		return desc, nil
	}
	data, err := content.ReadBlob(ctx, cs, desc)
	if err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrImport, err, "the archive's image index could not be read")
	}
	var idx ocispec.Index
	if err := json.Unmarshal(data, &idx); err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrImport, err, "index %s cannot be decoded", desc.Digest)
	}
	platform := platforms.Default()
	for _, m := range idx.Manifests {
		if m.Platform == nil || platform.Match(*m.Platform) {
			return manifestDescriptor(ctx, cs, m)
		}
	}
	return ocispec.Descriptor{}, crex.Newf(ErrMissingImage, "index %s has no manifest for platform %q", desc.Digest, platforms.DefaultString())
}

// Reads and decodes the OCI manifest and image configuration for target from cs.
func readImageConfig(ctx context.Context, cs content.Store, target ocispec.Descriptor) (ocispec.Manifest, ocispec.Image, error) {
	mfst, err := images.Manifest(ctx, cs, target, nil)
	if err != nil {
		return ocispec.Manifest{}, ocispec.Image{}, crex.Wrapf(ErrContainer, err, "the manifest of image %s could not be read", target.Digest)
	}
	configData, err := content.ReadBlob(ctx, cs, mfst.Config)
	if err != nil {
		return ocispec.Manifest{}, ocispec.Image{}, crex.Wrapf(ErrContainer, err, "could not read image configuration")
	}
	var cfg ocispec.Image
	if err := json.Unmarshal(configData, &cfg); err != nil {
		return ocispec.Manifest{}, ocispec.Image{}, crex.Wrapf(ErrContainer, err, "could not decode image configuration")
	}
	return mfst, cfg, nil
}

// Registers the manifest descriptor in the containerd image service under its
// digest, and returns the record.
//
// An existing record with that name is updated in place, so the call is safe
// to repeat for the same manifest.
func registerImage(ctx context.Context, conn *containerd.Client, mfstDesc ocispec.Descriptor) (images.Image, error) {
	rec := images.Image{
		Name:   mfstDesc.Digest.String(),
		Target: mfstDesc,
	}
	created, err := conn.ImageService().Create(ctx, rec)
	if err == nil {
		return created, nil
	}
	if !errdefs.IsAlreadyExists(err) {
		return images.Image{}, crex.Wrapf(ErrContainer, err, "register image")
	}
	updated, err := conn.ImageService().Update(ctx, rec)
	if err != nil {
		return images.Image{}, crex.Wrapf(ErrContainer, err, "register image")
	}
	return updated, nil
}

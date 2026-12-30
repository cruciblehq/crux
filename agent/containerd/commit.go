package containerd

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"time"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/content"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/errdefs"
	"github.com/opencontainers/go-digest"
	imgspecs "github.com/opencontainers/image-spec/specs-go"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Content store keys of the images a commit writes.
const (
	configBlobRefPrefix   = "config"                              // Content store ref key prefix for image configuration blobs.
	manifestBlobRefPrefix = "manifest"                            // Content store ref key prefix for image manifest blobs.
	gcLabelConfig         = "containerd.io/gc.ref.content.config" // Containerd GC label key that links a manifest to its configuration blob.
	gcLabelLayerFormat    = "containerd.io/gc.ref.content.l.%d"   // Format of the containerd GC label key that links a manifest to its layer at an index.
	ociSchemaVersion      = 2                                     // Schema version of OCI image manifests.
)

// Returns the configuration of the image [Agent.CommitContainer] will create.
func (a *Agent) ReadContainerImageConfig(ctx context.Context, id agent.ContainerID) (_ agent.ImageConfig, err error) {
	defer describe(&err, "failed to read the image configuration of container %s", id)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return agent.ImageConfig{}, err
	}
	ctr, release, err := a.container(id)
	if err != nil {
		return agent.ImageConfig{}, err
	}
	defer release()
	return ctr.imageConfig(ctx)
}

// Sets the configuration of the image [Agent.CommitContainer] will create.
func (a *Agent) UpdateContainerImageConfig(_ context.Context, id agent.ContainerID, cfg agent.ImageConfig) (err error) {
	defer describe(&err, "failed to update the image configuration of container %s", id)
	if err := a.checkOpen(); err != nil {
		return err
	}
	ctr, release, err := a.container(id)
	if err != nil {
		return err
	}
	defer release()
	ctr.setImageConfig(cfg)
	return nil
}

// Creates an image from the container's current state, held by the
// container's lease.
func (a *Agent) CommitContainer(ctx context.Context, id agent.ContainerID, createdBy string) (_ agent.ImageID, err error) {
	defer describe(&err, "failed to commit container %s", id)
	defer tagUnavailable(&err)
	if err := a.checkOpen(); err != nil {
		return "", err
	}
	ctr, release, err := a.container(id)
	if err != nil {
		return "", err
	}
	defer release()
	img, err := ctr.commit(ctx, createdBy)
	if err != nil {
		return "", err
	}
	a.holdImage(ctr.lease, img)
	slog.DebugContext(ctx, "container committed",
		"container", id,
		"image", img,
	)
	return img, nil
}

// Sets cfg as the configuration of the image [container.commit] creates.
//
// Does not create an image or affect the writable snapshot.
func (c *container) setImageConfig(cfg ocispec.ImageConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.config = &cfg
}

// Returns the configuration of the image [container.commit] creates.
//
// That is the configuration set with [container.setImageConfig], or the
// configuration of the image the container was created from. The caller
// owns the returned struct.
func (c *container) imageConfig(ctx context.Context) (ocispec.ImageConfig, error) {
	c.mu.Lock()
	config := c.config
	img := c.img
	c.mu.Unlock()
	if config != nil {
		return *config, nil
	}
	ctx = namespaces.WithNamespace(ctx, c.namespace)
	_, cfg, err := readImageConfig(ctx, c.conn.ContentStore(), img.Target())
	if err != nil {
		return ocispec.ImageConfig{}, err
	}
	return cfg.Config, nil
}

// Creates a new image from the container's current state.
//
// If the snapshot has no changes to its files and no configuration is set,
// returns the image the container was created from. If only a configuration
// is set, writes an image that changes only the configuration, with an empty
// layer history entry. Otherwise commits the snapshot diff with the configuration.
// The new image is named by its manifest's digest. The container is not affected.
// Adds a history entry with createdBy and the current time.
func (c *container) commit(ctx context.Context, createdBy string) (agent.ImageID, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	ctx = namespaces.WithNamespace(ctx, c.namespace)

	changed, err := c.hasChanges(ctx)
	if err != nil {
		return "", err
	}
	if !changed {
		if c.config == nil {
			return agent.ImageID(c.img.Name()), nil
		}
		return c.commitConfig(ctx, createdBy)
	}
	return c.commitDiff(ctx, createdBy)
}

// Writes an image that changes only the configuration set with [container.setImageConfig].
//
// A lease holds the new blobs until the image names them, since the garbage
// collector deletes content that nothing refers to.
func (c *container) commitConfig(ctx context.Context, createdBy string) (agent.ImageID, error) {
	leaseCtx, doneLease, err := c.conn.WithLease(ctx)
	if err != nil {
		return "", crex.Wrapf(ErrContainer, err, "create lease")
	}
	defer doneLease(ctx)
	return configureImage(leaseCtx, c.conn, c.img, *c.config, createdBy)
}

// Returns a new image identical to img but with cfg as its image configuration.
//
// cfg replaces the OCI image's Config section. All remaining image fields are
// inherited from img. A history entry is appended with createdBy, the current
// time, and EmptyLayer set since no filesystem layer is added. The new image
// is named by its manifest's digest. The original img is not modified.
func configureImage(ctx context.Context, conn *containerd.Client, img containerd.Image, cfg ocispec.ImageConfig, createdBy string) (agent.ImageID, error) {
	mfst, imgCfg, err := readImageConfig(ctx, conn.ContentStore(), img.Target())
	if err != nil {
		return "", err
	}
	imgCfg.Config = cfg
	now := time.Now()
	imgCfg.History = append(imgCfg.History, ocispec.History{
		Created:    &now,
		CreatedBy:  createdBy,
		EmptyLayer: true,
	})
	return writeNewImage(ctx, conn, mfst, imgCfg, nil)
}

// Commits the diff of the container's snapshot as a new image layer appended
// to its image.
//
// Creates a lease to protect the new blobs from GC until the manifest's GC
// labels are written. The configuration set with [container.setImageConfig],
// if any, replaces the image configuration. The history entry holds createdBy.
// Fails with [agent.ErrUnsupportedFile] when a file the container changed has
// an access control list ([container.refuseAllACLs]). Returns the new image.
func (c *container) commitDiff(ctx context.Context, createdBy string) (agent.ImageID, error) {
	if err := c.refuseAllACLs(ctx); err != nil {
		return "", err
	}
	leaseCtx, doneLease, err := c.conn.WithLease(ctx)
	if err != nil {
		return "", crex.Wrapf(ErrContainer, err, "create lease")
	}
	defer doneLease(ctx)

	layer, diffID, err := c.writeDiff(leaseCtx)
	if err != nil {
		return "", err
	}
	return appendLayerToImage(leaseCtx, c.conn, c.img, layer, diffID, c.config, createdBy)
}

// Creates a new image by appending a layer to img's manifest.
//
// The new configuration includes diffID in its DiffIDs and a history entry
// stamped with the current time and createdBy. When cfgOverride is not nil it
// replaces the image configuration from img. Returns the new image.
func appendLayerToImage(ctx context.Context, conn *containerd.Client, img containerd.Image, layerDesc ocispec.Descriptor, diffID digest.Digest, cfgOverride *ocispec.ImageConfig, createdBy string) (agent.ImageID, error) {
	mfst, cfg, err := readImageConfig(ctx, conn.ContentStore(), img.Target())
	if err != nil {
		return "", err
	}
	if cfgOverride != nil {
		cfg.Config = *cfgOverride
	}
	now := time.Now()
	cfg.RootFS.DiffIDs = append(cfg.RootFS.DiffIDs, diffID)
	cfg.History = append(cfg.History, ocispec.History{
		Created:   &now,
		CreatedBy: createdBy,
	})
	return writeNewImage(ctx, conn, mfst, cfg, &layerDesc)
}

// Writes a new image to the content store and returns it, named by its
// manifest's digest.
//
// Uses parentMfst and cfg to build the manifest. When extraLayer is not nil
// it is appended to the manifest's layer list.
func writeNewImage(ctx context.Context, conn *containerd.Client, parentMfst ocispec.Manifest, cfg ocispec.Image, extraLayer *ocispec.Descriptor) (agent.ImageID, error) {
	mfstDesc, err := writeImageManifest(ctx, conn, parentMfst, cfg, extraLayer)
	if err != nil {
		return "", err
	}
	rec, err := registerImage(ctx, conn, mfstDesc)
	if err != nil {
		return "", err
	}
	return agent.ImageID(rec.Name), nil
}

// Writes configuration and manifest blobs to the content store.
//
// GC reference labels are set on the manifest so the garbage collector can
// trace reachability to configuration and layer blobs. Returns the manifest
// descriptor.
func writeImageManifest(ctx context.Context, conn *containerd.Client, parentMfst ocispec.Manifest, cfg ocispec.Image, extraLayer *ocispec.Descriptor) (ocispec.Descriptor, error) {
	cs := conn.ContentStore()

	configDesc, err := writeConfigBlob(ctx, cs, cfg)
	if err != nil {
		return ocispec.Descriptor{}, err
	}

	layers := append([]ocispec.Descriptor{}, parentMfst.Layers...)
	if extraLayer != nil {
		layers = append(layers, *extraLayer)
	}
	newMfst := ocispec.Manifest{
		Versioned: imgspecs.Versioned{
			SchemaVersion: ociSchemaVersion,
		},
		MediaType: ocispec.MediaTypeImageManifest,
		Config:    configDesc,
		Layers:    layers,
	}
	return writeManifestBlob(ctx, cs, newMfst, gcLabels(configDesc, layers))
}

// Returns the labels that let the garbage collector trace a manifest to its
// configuration and layer blobs. Without them the garbage collector may remove
// layer blobs before they are unpacked.
func gcLabels(config ocispec.Descriptor, layers []ocispec.Descriptor) map[string]string {
	labels := map[string]string{
		gcLabelConfig: config.Digest.String(),
	}
	for i, layer := range layers {
		labels[fmt.Sprintf(gcLabelLayerFormat, i)] = layer.Digest.String()
	}
	return labels
}

// Writes the given image configuration to the content store as a blob.
//
// The descriptor is computed from the raw JSON bytes before writing, so the
// digest and size are always consistent with the stored content. The content
// store ref key is the encoded digest with a [configBlobRefPrefix]. WriteBlob
// is idempotent, so calling this with an identical configuration is safe.
// Returns the descriptor for the written blob.
func writeConfigBlob(ctx context.Context, cs content.Store, cfg ocispec.Image) (ocispec.Descriptor, error) {
	data, err := json.Marshal(cfg)
	if err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "encode image configuration")
	}
	desc := ocispec.Descriptor{
		MediaType: ocispec.MediaTypeImageConfig,
		Digest:    digest.FromBytes(data),
		Size:      int64(len(data)),
	}
	if err := content.WriteBlob(ctx, cs,
		fmt.Sprintf("%s-%s", configBlobRefPrefix, desc.Digest.Encoded()),
		bytes.NewReader(data), desc,
	); err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "write image configuration")
	}
	return desc, nil
}

// Writes the given manifest to the content store as a blob with labels.
//
// labels are applied both at write time and via a follow-up Update call, which
// ensures the labels are present even when the blob already existed in the
// store. The returned descriptor carries the media type, digest, and byte size
// needed to reference the manifest from an index or image service entry.
func writeManifestBlob(ctx context.Context, cs content.Store, mfst ocispec.Manifest, labels map[string]string) (ocispec.Descriptor, error) {
	data, err := json.Marshal(mfst)
	if err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "encode manifest")
	}
	desc := ocispec.Descriptor{
		MediaType: ocispec.MediaTypeImageManifest,
		Digest:    digest.FromBytes(data),
		Size:      int64(len(data)),
	}
	if err := content.WriteBlob(ctx, cs,
		fmt.Sprintf("%s-%s", manifestBlobRefPrefix, desc.Digest.Encoded()),
		bytes.NewReader(data), desc,
		content.WithLabels(labels),
	); err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "write manifest")
	}
	if _, err := cs.Update(ctx, content.Info{
		Digest: desc.Digest,
		Labels: labels,
	}, "labels"); err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "update manifest gc labels")
	}
	return desc, nil
}

// Writes the layer write produces into the content store, and returns a
// descriptor of it with mediaType.
//
// The digest and size are computed while the layer is written, so the caller
// need not know them in advance. An existing blob with the same digest is
// treated as success.
func writeLayerBlob(ctx context.Context, cs content.Store, mediaType string, write func(io.Writer) error) (ocispec.Descriptor, error) {
	ref := fmt.Sprintf("layer-%s", rand.Text())
	w, err := content.OpenWriter(ctx, cs, content.WithRef(ref))
	if err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "could not open content writer")
	}
	defer w.Close()

	if err := write(w); err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "could not write layer blob")
	}
	st, err := w.Status()
	if err != nil {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "could not read the layer blob's size")
	}
	if err := w.Commit(ctx, st.Offset, ""); err != nil && !errdefs.IsAlreadyExists(err) {
		return ocispec.Descriptor{}, crex.Wrapf(ErrContainer, err, "could not commit layer blob")
	}

	return ocispec.Descriptor{
		MediaType: mediaType,
		Digest:    w.Digest(),
		Size:      st.Offset,
	}, nil
}

package containerd

import (
	"context"
	"fmt"
	"strings"

	containerd "github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/images"
	"github.com/containerd/containerd/v2/core/snapshots"
	"github.com/containerd/containerd/v2/pkg/identifiers"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/errdefs"

	"github.com/cruciblehq/crux/crex"
	"github.com/cruciblehq/crux/manifest/bundle"
)

// Returns the containerd namespace of blueprint id.
//
// The name is the agent's namespace and the blueprint joined by a dot, so it
// never equals the agent's namespace. Returns an error when the blueprint
// identifier is not valid or the name is not a valid containerd namespace.
func (a *Agent) blueprintNamespace(id bundle.BlueprintID) (string, error) {
	if err := id.Validate(); err != nil {
		return "", err
	}
	ns := fmt.Sprintf("%s.%s", a.namespace, id)
	if err := identifiers.Validate(ns); err != nil {
		return "", crex.Wrapf(ErrBlueprint, err, "containerd namespace %q of blueprint %q is not valid", ns, id)
	}
	return ns, nil
}

// Prunes the blueprint namespaces left from an earlier run.
//
// Namespaces in kept lose their containers, leases, and writable snapshots and
// keep their images. Every other blueprint namespace is deleted.
func (a *Agent) pruneBlueprintNamespaces(ctx context.Context, kept map[string]bool) error {
	all, err := a.conn.NamespaceService().List(ctx)
	if err != nil {
		return crex.Wrapf(ErrBlueprint, err, "containerd's namespaces could not be listed")
	}
	prefix := fmt.Sprintf("%s.", a.namespace)
	for _, ns := range all {
		if !strings.HasPrefix(ns, prefix) {
			continue
		}
		if kept[ns] {
			err = a.deleteAllContainers(namespaces.WithNamespace(ctx, ns))
		} else {
			err = a.deleteBlueprintNamespace(ctx, ns)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Deletes everything in blueprint namespace ns, then ns itself and its cgroup.
//
// Cleanup goes on when ctx ends.
func (a *Agent) deleteBlueprintNamespace(ctx context.Context, ns string) error {
	ctx = namespaces.WithNamespace(context.WithoutCancel(ctx), ns)
	if err := a.deleteAllContainers(ctx); err != nil {
		return err
	}
	if err := a.deleteAllImages(ctx); err != nil {
		return err
	}

	// Content still waiting for garbage collection keeps the namespace, and
	// the next Restore deletes it.
	err := a.conn.NamespaceService().Delete(ctx, ns)
	if err != nil && !errdefs.IsNotFound(err) && !errdefs.IsFailedPrecondition(err) {
		return crex.Wrapf(ErrBlueprint, err, "namespace %s could not be deleted", ns)
	}
	return deleteNamespaceCgroup(ns)
}

// Deletes every image in ctx's namespace, waiting for the garbage collector to
// release its content.
func (a *Agent) deleteAllImages(ctx context.Context) error {
	is := a.conn.ImageService()
	imgs, err := is.List(ctx)
	if err != nil {
		return crex.Wrapf(ErrContainer, err, "the namespace's images could not be listed")
	}
	for _, img := range imgs {
		if err := is.Delete(ctx, img.Name, images.SynchronousDelete()); err != nil && !errdefs.IsNotFound(err) {
			return crex.Wrapf(ErrContainer, err, "image %s could not be deleted", img.Name)
		}
	}
	return nil
}

// Deletes every container, writable snapshot, and lease in ctx's namespace,
// killing running tasks.
func (a *Agent) deleteAllContainers(ctx context.Context) error {
	if err := a.deleteAllContainerRecords(ctx); err != nil {
		return err
	}
	if err := a.deleteAllLeases(ctx); err != nil {
		return err
	}
	return a.deleteAllWritableSnapshots(ctx)
}

// Kills the task of every container in ctx's namespace and deletes the
// container record.
func (a *Agent) deleteAllContainerRecords(ctx context.Context) error {
	ctrs, err := a.conn.Containers(ctx)
	if err != nil {
		return crex.Wrapf(ErrContainer, err, "the namespace's containers could not be listed")
	}
	for _, ctr := range ctrs {
		if task, err := ctr.Task(ctx, nil); err == nil {
			if _, err := task.Delete(ctx, containerd.WithProcessKill); err != nil {
				return crex.Wrapf(ErrContainer, err, "the task of container %s could not be killed", ctr.ID())
			}
		}
		if err := ctr.Delete(ctx); err != nil {
			return crex.Wrapf(ErrContainer, err, "container %s could not be deleted", ctr.ID())
		}
	}
	return nil
}

// Deletes every lease in ctx's namespace.
func (a *Agent) deleteAllLeases(ctx context.Context) error {
	ls := a.conn.LeasesService()
	all, err := ls.List(ctx)
	if err != nil {
		return crex.Wrapf(ErrContainer, err, "the namespace's leases could not be listed")
	}
	for _, l := range all {
		if err := ls.Delete(ctx, l); err != nil {
			return crex.Wrapf(ErrContainer, err, "lease %s could not be deleted", l.ID)
		}
	}
	return nil
}

// Deletes every active (writable) snapshot in ctx's namespace.
func (a *Agent) deleteAllWritableSnapshots(ctx context.Context) error {
	sn := a.conn.SnapshotService(overlayfsSnapshotter)
	var active []string
	err := sn.Walk(ctx, func(_ context.Context, info snapshots.Info) error {
		if info.Kind == snapshots.KindActive {
			active = append(active, info.Name)
		}
		return nil
	})
	if err != nil {
		return crex.Wrapf(ErrContainer, err, "the namespace's snapshots could not be listed")
	}
	for _, name := range active {
		if err := sn.Remove(ctx, name); err != nil {
			return crex.Wrapf(ErrContainer, err, "snapshot %s could not be deleted", name)
		}
	}
	return nil
}

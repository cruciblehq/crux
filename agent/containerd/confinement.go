package containerd

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/opencontainers/runtime-spec/specs-go"

	"github.com/cruciblehq/crux/agent"
	"github.com/cruciblehq/crux/crex"
)

// Directories on the instance that hold the state of containerd. A worker that
// reaches one controls the instance.
var containerdDirs = []string{"/run/containerd", "/var/lib/containerd"}

// Capabilities that let a process leave its container: mounting and namespace
// changes, loading kernel modules, raw device access, tracing other processes,
// and opening files by handle on the instance.
var escapeCapabilities = []string{"CAP_SYS_ADMIN", "CAP_SYS_MODULE", "CAP_SYS_RAWIO", "CAP_SYS_PTRACE", "CAP_DAC_READ_SEARCH"}

// Checks that the container spec of every worker in info keeps the worker in
// its container.
//
// A spec fails when a bind mount reaches a directory that holds the state of
// the instance, or when it grants a capability that lets a process leave its
// container. Fails with an error wrapping [agent.ErrInvalidBlueprintInfo].
func (a *Agent) checkConfinement(info agent.BlueprintInfo) error {
	for _, sliceID := range slices.Sorted(maps.Keys(info.Slices)) {
		for _, rp := range info.Slices[sliceID].Replicas {
			for _, w := range rp.Workers {
				if err := a.checkWorkerSpec(w.Spec.OCI); err != nil {
					return atWorker(err, rp, w)
				}
			}
		}
	}
	return nil
}

// Checks the mounts and the capabilities of the container spec of a worker.
func (a *Agent) checkWorkerSpec(spec specs.Spec) error {
	if err := checkMounts(spec.Mounts, a.protectedDirs()); err != nil {
		return err
	}
	if spec.Process == nil {
		return nil
	}
	return checkCapabilities(spec.Process.Capabilities)
}

// Returns the directories a worker must not reach: the state directories of
// containerd, the state directory of a, and the directory of the sockets of
// workers.
func (a *Agent) protectedDirs() []string {
	dirs := append(slices.Clone(containerdDirs), a.stateDir)
	if a.sockets != nil {
		dirs = append(dirs, a.sockets.Dir())
	}
	return dirs
}

// Checks that no bind mount in mounts reaches one of dirs.
func checkMounts(mounts []specs.Mount, dirs []string) error {
	for _, m := range mounts {
		if !isBindMount(m) {
			continue
		}
		for _, dir := range dirs {
			if dir != "" && overlaps(m.Source, dir) {
				return crex.Newf(agent.ErrInvalidBlueprintInfo, "the mount of %s reaches %s, which holds the state of the instance", m.Source, dir)
			}
		}
	}
	return nil
}

// Checks that caps, which may be nil, grants no capability that lets a
// process leave its container.
func checkCapabilities(caps *specs.LinuxCapabilities) error {
	if caps == nil {
		return nil
	}
	for _, set := range [][]string{caps.Bounding, caps.Effective, caps.Permitted, caps.Inheritable, caps.Ambient} {
		for _, cp := range set {
			if slices.Contains(escapeCapabilities, strings.ToUpper(cp)) {
				return crex.Newf(agent.ErrInvalidBlueprintInfo, "capability %s lets a worker leave its container", cp)
			}
		}
	}
	return nil
}

// Whether m mounts a directory of the instance into the container.
func isBindMount(m specs.Mount) bool {
	return m.Type == "bind" || slices.Contains(m.Options, "bind") || slices.Contains(m.Options, "rbind")
}

// Whether directory a contains b, b contains a, or both are the same.
func overlaps(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || a == "/" || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

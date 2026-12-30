package containerd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/containerd/containerd/v2/core/snapshots"
)

func TestCheckIDsReadsEtc(t *testing.T) {
	if got, want := CheckIDs(), checkIDs(etcDir); (got == nil) != (want == nil) {
		t.Errorf("CheckIDs() = %v, want %v, as for %s", got, want, etcDir)
	}
}

func TestIDBlockCompanionIDOutsideMapping(t *testing.T) {
	b := idBlock(firstID)
	m := b.mappings()[0]
	if m.ContainerID != 0 || m.HostID != firstID || m.Size != blockSize-1 {
		t.Errorf("mapping = %+v, want 0 to %d for %d IDs", m, firstID, blockSize-1)
	}
	if got := b.companionID(); got != m.HostID+m.Size {
		t.Errorf("companionID() = %d, want %d, the first ID after the mapping", got, m.HostID+m.Size)
	}
}

func TestIDBlockSnapshotLabels(t *testing.T) {
	labels := idBlock(firstID).snapshotLabels()
	for _, key := range []string{snapshots.LabelSnapshotUIDMapping, snapshots.LabelSnapshotGIDMapping} {
		if got, want := labels[key], "0:65536:65535"; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func writeEtc(t *testing.T, files map[string]string) string {
	t.Helper()
	etc := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(etc, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return etc
}

func TestCheckIDs(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"passwd": "root:x:0:0:root:/root:/bin/bash\nnobody:x:65534:65534::/:/usr/sbin/nologin\n",
		"group":  "root:x:0:\nnogroup:x:65534:\n",
		"subuid": "",
	})
	if err := checkIDs(etc); err != nil {
		t.Errorf("checkIDs() = %v, want nil", err)
	}
}

func TestCheckIDsMissingFiles(t *testing.T) {
	if err := checkIDs(t.TempDir()); err != nil {
		t.Errorf("checkIDs() = %v, want nil", err)
	}
}

func TestCheckIDsUser(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"passwd": "app:x:70000:1000::/:/bin/sh\n",
	})
	if err := checkIDs(etc); !errors.Is(err, ErrIDExists) {
		t.Errorf("checkIDs() = %v, want %v", err, ErrIDExists)
	}
}

func TestCheckIDsPrimaryGroup(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"passwd": "app:x:1000:70000::/:/bin/sh\n",
	})
	if err := checkIDs(etc); !errors.Is(err, ErrIDExists) {
		t.Errorf("checkIDs() = %v, want %v", err, ErrIDExists)
	}
}

func TestCheckIDsGroup(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"group": "app:x:65536:\n",
	})
	if err := checkIDs(etc); !errors.Is(err, ErrIDExists) {
		t.Errorf("checkIDs() = %v, want %v", err, ErrIDExists)
	}
}

func TestCheckIDsSubordinateRange(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"subuid": "ubuntu:100000:65536\n",
	})
	if err := checkIDs(etc); !errors.Is(err, ErrIDExists) {
		t.Errorf("checkIDs() = %v, want %v", err, ErrIDExists)
	}
}

func TestCheckIDsSubordinateRangeReachingFirstID(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"subgid": "app:60000:5537\n",
	})
	if err := checkIDs(etc); !errors.Is(err, ErrIDExists) {
		t.Errorf("checkIDs() = %v, want %v, since the range ends at 65536", err, ErrIDExists)
	}
}

func TestCheckIDsSubordinateRangeBelowFirstID(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"subgid": "app:60000:5536\n",
	})
	if err := checkIDs(etc); err != nil {
		t.Errorf("checkIDs() = %v, want nil", err)
	}
}

func TestCheckIDsSkipsMalformedEntries(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"passwd": "broken\napp:x:many:1000::/:/bin/sh\n",
		"subuid": "app:100000\n",
	})
	if err := checkIDs(etc); err != nil {
		t.Errorf("checkIDs() = %v, want nil", err)
	}
}

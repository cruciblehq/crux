package supervisor

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestIDPoolTake(t *testing.T) {
	p := newIDPool()
	a, b := p.take(), p.take()
	if a != firstID || b != firstID+1 {
		t.Fatalf("take() = %d, %d, want %d, %d", a, b, firstID, firstID+1)
	}
}

func TestIDPoolReusesReleased(t *testing.T) {
	p := newIDPool()
	a := p.take()
	p.take()
	p.release(a)
	if got := p.take(); got != a {
		t.Errorf("take() after release = %d, want %d", got, a)
	}
	if got := p.take(); got != firstID+2 {
		t.Errorf("take() = %d, want %d", got, firstID+2)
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
	if err := CheckIDs(etc); err != nil {
		t.Errorf("CheckIDs() = %v, want nil", err)
	}
}

func TestCheckIDsMissingFiles(t *testing.T) {
	if err := CheckIDs(t.TempDir()); err != nil {
		t.Errorf("CheckIDs() = %v, want nil", err)
	}
}

func TestCheckIDsUser(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"passwd": "app:x:70000:1000::/:/bin/sh\n",
	})
	if err := CheckIDs(etc); !errors.Is(err, ErrIDExists) {
		t.Errorf("CheckIDs() = %v, want %v", err, ErrIDExists)
	}
}

func TestCheckIDsPrimaryGroup(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"passwd": "app:x:1000:70000::/:/bin/sh\n",
	})
	if err := CheckIDs(etc); !errors.Is(err, ErrIDExists) {
		t.Errorf("CheckIDs() = %v, want %v", err, ErrIDExists)
	}
}

func TestCheckIDsGroup(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"group": "app:x:65536:\n",
	})
	if err := CheckIDs(etc); !errors.Is(err, ErrIDExists) {
		t.Errorf("CheckIDs() = %v, want %v", err, ErrIDExists)
	}
}

func TestCheckIDsSubordinateRange(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"subuid": "ubuntu:100000:65536\n",
	})
	if err := CheckIDs(etc); !errors.Is(err, ErrIDExists) {
		t.Errorf("CheckIDs() = %v, want %v", err, ErrIDExists)
	}
}

func TestCheckIDsSubordinateRangeReachingFirstID(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"subgid": "app:60000:5537\n",
	})
	if err := CheckIDs(etc); !errors.Is(err, ErrIDExists) {
		t.Errorf("CheckIDs() = %v, want %v, since the range ends at 65536", err, ErrIDExists)
	}
}

func TestCheckIDsSubordinateRangeBelowFirstID(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"subgid": "app:60000:5536\n",
	})
	if err := CheckIDs(etc); err != nil {
		t.Errorf("CheckIDs() = %v, want nil", err)
	}
}

func TestCheckIDsSkipsMalformedEntries(t *testing.T) {
	etc := writeEtc(t, map[string]string{
		"passwd": "broken\napp:x:many:1000::/:/bin/sh\n",
		"subuid": "app:100000\n",
	})
	if err := CheckIDs(etc); err != nil {
		t.Errorf("CheckIDs() = %v, want nil", err)
	}
}

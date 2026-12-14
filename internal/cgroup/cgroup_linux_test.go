//go:build linux

package cgroup

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStart(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("creating a cgroup takes root")
	}
	if _, err := os.Stat(filepath.Join(Root, "cgroup.controllers")); err != nil {
		t.Skip("no cgroup v2 hierarchy is mounted")
	}
	cg := fmt.Sprintf("/cgroup-test-%s", rand.Text())
	if err := Create(cg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := Remove(cg); err != nil {
			t.Error(err)
		}
	})
	var out bytes.Buffer
	cmd := exec.Command("cat", "/proc/self/cgroup")
	cmd.Stdout = &out
	if err := Start(cmd, cg); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(out.String()), fmt.Sprintf("0::%s", cg); got != want {
		t.Errorf("cgroup = %q, want %q", got, want)
	}
}

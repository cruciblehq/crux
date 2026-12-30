//go:build linux

package containerd

import (
	"archive/tar"
	"context"
	"io"
	"slices"
	"testing"

	"github.com/cruciblehq/crux/agent"
)

func TestCommitContainer(t *testing.T) {
	a := testOpenAgent(t)
	_, base, id := testLeaseContainer(t, a)
	ctx := context.Background()
	if code, err := a.ExecContainer(ctx, id, nil, nil, "write /made x", agent.ExecOptions{}); err != nil || code != 0 {
		t.Fatalf("ExecContainer() = %d, %v, want 0, nil", code, err)
	}
	img, err := a.CommitContainer(ctx, id, "write /made")
	if err != nil {
		t.Fatalf("CommitContainer() = %v", err)
	}
	if img == base {
		t.Fatalf("CommitContainer() = %s, want a new image", img)
	}
	if got := readImageFile(t, a, img, "/made"); got != "x" {
		t.Errorf("/made = %q, want %q", got, "x")
	}
	cfg, err := a.ReadImageConfig(ctx, img)
	if err != nil {
		t.Fatalf("ReadImageConfig() = %v", err)
	}
	if !slices.Equal(cfg.Entrypoint, []string{testProgramPath}) {
		t.Errorf("entrypoint = %v, want the base image's", cfg.Entrypoint)
	}
}

func TestCommitContainerUnchanged(t *testing.T) {
	a := testOpenAgent(t)
	_, base, id := testLeaseContainer(t, a)
	img, err := a.CommitContainer(context.Background(), id, "nothing")
	if err != nil {
		t.Fatalf("CommitContainer() = %v", err)
	}
	if img != base {
		t.Errorf("CommitContainer() = %s, want the base image %s", img, base)
	}
}

func TestCommitContainerConfigOnly(t *testing.T) {
	a := testOpenAgent(t)
	_, base, id := testLeaseContainer(t, a)
	ctx := context.Background()
	if err := a.UpdateContainerImageConfig(ctx, id, agent.ImageConfig{Cmd: []string{"other"}}); err != nil {
		t.Fatalf("UpdateContainerImageConfig() = %v", err)
	}
	img, err := a.CommitContainer(ctx, id, "configure")
	if err != nil {
		t.Fatalf("CommitContainer() = %v", err)
	}
	if img == base {
		t.Fatalf("CommitContainer() = %s, want a new image", img)
	}
	cfg, err := a.ReadImageConfig(ctx, img)
	if err != nil {
		t.Fatalf("ReadImageConfig() = %v", err)
	}
	if !slices.Equal(cfg.Cmd, []string{"other"}) {
		t.Errorf("command = %v, want [other]", cfg.Cmd)
	}
}

func readImageFile(t *testing.T, a *Agent, img agent.ImageID, path string) string {
	t.Helper()
	rc, err := a.ExportImageFiles(context.Background(), img, path)
	if err != nil {
		t.Fatalf("ExportImageFiles() = %v", err)
	}
	defer rc.Close()
	tr := tar.NewReader(rc)
	for {
		hdr, err := tr.Next()
		if err != nil {
			t.Fatalf("no regular file in the files of %s: %v", path, err)
		}
		if hdr.Typeflag == tar.TypeReg {
			data, err := io.ReadAll(tr)
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
	}
}

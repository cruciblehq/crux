//go:build linux

package containerd

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/cruciblehq/crux/agent"
)

func TestExportImage(t *testing.T) {
	a := testOpenAgent(t)
	_, img, _ := testLeaseContainer(t, a)
	ctx := context.Background()
	var archive bytes.Buffer
	if err := a.ExportImage(ctx, img, &archive); err != nil {
		t.Fatalf("ExportImage() = %v", err)
	}
	lease, err := a.CreateLease(ctx)
	if err != nil {
		t.Fatalf("CreateLease() = %v", err)
	}
	imported, err := a.ImportImage(ctx, lease, &archive)
	if err != nil {
		t.Fatalf("ImportImage() = %v", err)
	}
	if imported != img {
		t.Errorf("ImportImage() = %s, want %s", imported, img)
	}
}

func TestExportImageFilesPathNotFound(t *testing.T) {
	a := testOpenAgent(t)
	_, img, _ := testLeaseContainer(t, a)
	if _, err := a.ExportImageFiles(context.Background(), img, "/missing"); !errors.Is(err, agent.ErrPathNotFound) {
		t.Errorf("ExportImageFiles() = %v, want %v", err, agent.ErrPathNotFound)
	}
}

func TestReadImageConfig(t *testing.T) {
	a := testOpenAgent(t)
	_, img, _ := testLeaseContainer(t, a)
	cfg, err := a.ReadImageConfig(context.Background(), img)
	if err != nil {
		t.Fatalf("ReadImageConfig() = %v", err)
	}
	if len(cfg.Cmd) != 1 || cfg.Cmd[0] != testWorkerArg {
		t.Errorf("command = %v, want [%s]", cfg.Cmd, testWorkerArg)
	}
}

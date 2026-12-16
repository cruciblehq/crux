//go:build darwin || linux

package lima

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestConfigTemplate_ImagePath(t *testing.T) {
	data := limaConfig{
		Arch:      "aarch64",
		CPUs:      2,
		Memory:    "2GiB",
		Disk:      "10GiB",
		ImagePath: "/tmp/vm/machine.qcow2",
	}

	var buf bytes.Buffer
	if err := limaConfigTemplate.Execute(&buf, data); err != nil {
		t.Fatalf("template execution: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "/tmp/vm/machine.qcow2") {
		t.Errorf("expected image path in output:\n%s", output)
	}
}

func TestConfigTemplate_x86(t *testing.T) {
	data := limaConfig{
		Arch:      "x86_64",
		CPUs:      4,
		Memory:    "4GiB",
		Disk:      "20GiB",
		ImagePath: "/tmp/vm/machine.qcow2",
	}

	var buf bytes.Buffer
	if err := limaConfigTemplate.Execute(&buf, data); err != nil {
		t.Fatalf("template execution: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "arch: x86_64") {
		t.Errorf("expected arch x86_64 in output:\n%s", output)
	}
}

func TestBuildLimaConfig_Defaults(t *testing.T) {
	cfg := buildLimaConfig("/tmp/test.qcow2", []byte(`{"instance":"abc"}`), []int{2789})

	if cfg.Arch != limaArch() {
		t.Errorf("Arch: got %q, want %q", cfg.Arch, limaArch())
	}
	if cfg.CPUs != defaultLimaCPUs {
		t.Errorf("CPUs: got %d, want %d", cfg.CPUs, defaultLimaCPUs)
	}
	if want := fmt.Sprintf("%dGiB", defaultLimaMemoryGiB); cfg.Memory != want {
		t.Errorf("Memory: got %q, want %q", cfg.Memory, want)
	}
	if want := fmt.Sprintf("%dGiB", defaultLimaDiskGiB); cfg.Disk != want {
		t.Errorf("Disk: got %q, want %q", cfg.Disk, want)
	}
	if cfg.ImagePath != "/tmp/test.qcow2" {
		t.Errorf("ImagePath: got %q, want %q", cfg.ImagePath, "/tmp/test.qcow2")
	}
	if cfg.UserDataPath != UserDataPath {
		t.Errorf("UserDataPath: got %q, want %q", cfg.UserDataPath, UserDataPath)
	}
	if want := `"{\"instance\":\"abc\"}"`; cfg.UserData != want {
		t.Errorf("UserData: got %q, want %q", cfg.UserData, want)
	}
}

func TestConfigTemplate_UserDataAndPorts(t *testing.T) {
	var buf bytes.Buffer
	if err := limaConfigTemplate.Execute(&buf, buildLimaConfig("/tmp/test.qcow2", []byte("line one\nline two"), []int{2789})); err != nil {
		t.Fatalf("template execution: %v", err)
	}
	output := buf.String()
	required := []string{
		"mode: data",
		fmt.Sprintf("path: %s", UserDataPath),
		"permissions: 600",
		`content: "line one\nline two"`,
		"guestPort: 2789",
		"hostPort: 2789",
	}
	for _, s := range required {
		if !strings.Contains(output, s) {
			t.Errorf("config missing %q\nfull output:\n%s", s, output)
		}
	}
}

func TestConfigTemplate_NoUserDataNoPorts(t *testing.T) {
	var buf bytes.Buffer
	if err := limaConfigTemplate.Execute(&buf, buildLimaConfig("/tmp/test.qcow2", nil, nil)); err != nil {
		t.Fatalf("template execution: %v", err)
	}
	if output := buf.String(); strings.Contains(output, "mode: data") || strings.Contains(output, "portForwards:") {
		t.Errorf("config has user data or port forwards without user data or ports:\n%s", output)
	}
}

func TestConfigTemplate_EmptiesSubordinateIDs(t *testing.T) {
	var buf bytes.Buffer
	if err := limaConfigTemplate.Execute(&buf, buildLimaConfig("/tmp/test.qcow2", nil, nil)); err != nil {
		t.Fatalf("template execution: %v", err)
	}
	output := buf.String()
	for _, s := range []string{"mode: system", ": >/etc/subuid", ": >/etc/subgid"} {
		if !strings.Contains(output, s) {
			t.Errorf("config missing %q\nfull output:\n%s", s, output)
		}
	}
}

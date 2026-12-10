//go:build darwin || linux

package lima

import (
	"bytes"
	"fmt"
	"path"
	"strings"
	"testing"

	"github.com/cruciblehq/crux/spec/agent"
	"github.com/cruciblehq/crux/spec/manifest"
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
	cfg := buildLimaConfig("/tmp/test.qcow2", []byte(`{"instance":"abc"}`))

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
	if cfg.MachineDir != "/tmp" {
		t.Errorf("MachineDir: got %q, want %q", cfg.MachineDir, "/tmp")
	}
	if cfg.GuestMachineDir != guestMachineDir {
		t.Errorf("GuestMachineDir: got %q, want %q", cfg.GuestMachineDir, guestMachineDir)
	}
	if want := path.Join(guestMachineDir, manifest.MachineAgentFile(manifest.MachineArch(limaArch()))); cfg.CruxdBinary != want {
		t.Errorf("CruxdBinary: got %q, want %q", cfg.CruxdBinary, want)
	}
	if cfg.CruxdPort != agent.DefaultPort {
		t.Errorf("CruxdPort: got %d, want %d", cfg.CruxdPort, agent.DefaultPort)
	}
	if cfg.EnrollmentPath != guestEnrollmentPath {
		t.Errorf("EnrollmentPath: got %q, want %q", cfg.EnrollmentPath, guestEnrollmentPath)
	}
	if cfg.Enrollment != `{"instance":"abc"}` {
		t.Errorf("Enrollment: got %q, want %q", cfg.Enrollment, `{"instance":"abc"}`)
	}
}

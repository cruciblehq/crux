//go:build linux

package lima

import (
	"bytes"
	"strings"
	"testing"
)

func TestConfigTemplate_IsValid(t *testing.T) {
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
	required := []string{
		"vmType: qemu",
		"arch: aarch64",
		"cpus: 2",
		"memory: 2GiB",
		"disk: 10GiB",
		"containerd:",
		"system: false",
		"user: false",
		"mounts: []",
	}
	for _, s := range required {
		if !strings.Contains(output, s) {
			t.Errorf("config missing %q\nfull output:\n%s", s, output)
		}
	}
}

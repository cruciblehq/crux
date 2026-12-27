package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func restrictedChild() string {
	if err := setNoNewPrivs(); err != nil {
		return err.Error()
	}
	if err := restrictAccess(); err != nil {
		return err.Error()
	}
	if _, err := os.ReadFile("/proc/self/cgroup"); err != nil {
		return fmt.Sprintf("ReadFile(/proc/self/cgroup) = %v, want nil", err)
	}
	if _, err := os.ReadFile("/etc/hostname"); !errors.Is(err, os.ErrPermission) {
		return fmt.Sprintf("ReadFile(/etc/hostname) = %v, want %v", err, os.ErrPermission)
	}
	path := filepath.Join(os.TempDir(), rand.Text())
	if err := os.WriteFile(path, nil, 0o600); !errors.Is(err, os.ErrPermission) {
		_ = os.Remove(path)
		return fmt.Sprintf("WriteFile(%s) = %v, want %v", path, err, os.ErrPermission)
	}
	return ""
}

func TestRestrictAccess(t *testing.T) {
	if _, err := landlockABI(); err != nil {
		t.Skip("the kernel has no Landlock")
	}
	runChild(t, "restrict")
}

func TestRulesetForFirstVersion(t *testing.T) {
	attr := rulesetFor(1)
	if attr.Handled_access_fs != landlockV1Rights || attr.Handled_access_net != 0 || attr.Scoped != 0 {
		t.Errorf("rulesetFor(1) = %+v, want only the rights on files of version 1", attr)
	}
}

func TestRulesetForLaterVersion(t *testing.T) {
	attr := rulesetFor(6)
	if attr.Handled_access_fs&landlockV1Rights != landlockV1Rights || attr.Handled_access_net == 0 || attr.Scoped == 0 {
		t.Errorf("rulesetFor(6) = %+v, want rights on files and ports, and scopes", attr)
	}
}

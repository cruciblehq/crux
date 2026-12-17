package containerd

import (
	"errors"
	"testing"
)

func testConfig() Config {
	return Config{
		ContainerdSocket: DefaultContainerdSocket,
		Namespace:        DefaultNamespace,
		StateDir:         "/var/lib/cruxd/agent",
		RuntimeDir:       "/run/cruxd/agent",
	}
}

func TestConfigValidate(t *testing.T) {
	if err := testConfig().Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestConfigValidateRelativePath(t *testing.T) {
	c := testConfig()
	c.StateDir = "var/lib/cruxd"
	if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidConfig)
	}
}

func TestConfigValidateUncleanPath(t *testing.T) {
	c := testConfig()
	c.RuntimeDir = "/run/cruxd/../agent"
	if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidConfig)
	}
}

func TestConfigValidateMissingSocket(t *testing.T) {
	c := testConfig()
	c.ContainerdSocket = ""
	if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidConfig)
	}
}

func TestConfigValidateMissingNamespace(t *testing.T) {
	c := testConfig()
	c.Namespace = ""
	if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("Validate() = %v, want %v", err, ErrInvalidConfig)
	}
}

package containerd

import (
	"strings"
	"testing"
)

func TestRandomLinkName(t *testing.T) {
	name := randomLinkName()
	if len(name) != maxLinkNameLen || !strings.HasPrefix(name, linkNamePrefix) {
		t.Errorf("randomLinkName() = %q, want %d characters starting with %q", name, maxLinkNameLen, linkNamePrefix)
	}
	if other := randomLinkName(); other == name {
		t.Errorf("randomLinkName() = %q twice, want different names", name)
	}
}

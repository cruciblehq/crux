package reference

import (
	"strings"
	"testing"
)

func TestIsLabel(t *testing.T) {
	valid := []string{"a", "shop", "my-shop-2", strings.Repeat("a", MaxLabelLength)}
	for _, s := range valid {
		if !IsLabel(s) {
			t.Errorf("IsLabel(%q) = false, want true", s)
		}
	}
	invalid := []string{"", "1api", "Shop", "my--shop", "-shop", "shop-", "my_shop", strings.Repeat("a", MaxLabelLength+1)}
	for _, s := range invalid {
		if IsLabel(s) {
			t.Errorf("IsLabel(%q) = true, want false", s)
		}
	}
}

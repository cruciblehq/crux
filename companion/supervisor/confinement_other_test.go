//go:build !linux

package supervisor

import "testing"

func TestCompanionAttrNone(t *testing.T) {
	if attr := companionAttr(70000); attr != nil {
		t.Errorf("companionAttr() = %+v, want nil", attr)
	}
}

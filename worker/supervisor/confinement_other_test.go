//go:build !linux

package supervisor

import "testing"

func TestServerAttrNone(t *testing.T) {
	if attr := serverAttr(70000); attr != nil {
		t.Errorf("serverAttr() = %+v, want nil", attr)
	}
}

package containerd

import "testing"

func TestCloseSocketWithoutSocket(t *testing.T) {
	if err := testAgent(t).closeSocket(&station{}); err != nil {
		t.Errorf("closeSocket() = %v, want nil", err)
	}
}

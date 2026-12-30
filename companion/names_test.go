package companion

import "testing"

func TestPortName(t *testing.T) {
	if got, want := PortName("db", "sql"), "sql.db.internal."; got != want {
		t.Errorf("PortName() = %q, want %q", got, want)
	}
}

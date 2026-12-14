package crex

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"syscall"
	"testing"
)

func TestExplainNil(t *testing.T) {
	if err := Explain(nil); err != nil {
		t.Errorf("Explain(nil) = %v, want nil", err)
	}
}

func TestExplainFullDisk(t *testing.T) {
	cause := &fs.PathError{
		Op:   "write",
		Path: "/x",
		Err:  syscall.ENOSPC,
	}
	err := Explain(cause)
	if got, want := Reason(err), "the disk is full"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
	if got, want := Recovery(err), recoveryFreeSpace; got != want {
		t.Errorf("Recovery() = %q, want %q", got, want)
	}
	if got := BlameOf(err); got != BlameUnknown {
		t.Errorf("BlameOf() = %q, want %q, since the disk may be full for any reason", got, BlameUnknown)
	}
	if !errors.Is(err, syscall.ENOSPC) {
		t.Error("errors.Is(ENOSPC) = false, want the cause kept")
	}
}

func TestExplainDeviceFailure(t *testing.T) {
	if got := BlameOf(Explain(syscall.EIO)); got != BlameSystem {
		t.Errorf("BlameOf() = %q, want %q", got, BlameSystem)
	}
}

func TestExplainRefusedConnectionIsTransient(t *testing.T) {
	err := Explain(&net.OpError{
		Op:  "dial",
		Err: os.NewSyscallError("connect", syscall.ECONNREFUSED),
	})
	if !IsTransient(err) {
		t.Error("IsTransient() = false, want true")
	}
	if got, want := Reason(err), "the connection was refused"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestExplainMissingFile(t *testing.T) {
	err := Explain(&fs.PathError{
		Op:   "open",
		Path: "/x",
		Err:  fs.ErrNotExist,
	})
	if got, want := Reason(err), "the file does not exist"; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestExplainUnknownHost(t *testing.T) {
	err := Explain(&net.DNSError{
		Name:       "example.invalid",
		IsNotFound: true,
	})
	if got, want := Reason(err), `the host name "example.invalid" does not exist`; got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
	if IsTransient(err) {
		t.Error("IsTransient() = true for a host that does not exist, want false")
	}
}

func TestExplainDeadline(t *testing.T) {
	if !IsTransient(Explain(context.DeadlineExceeded)) {
		t.Error("IsTransient() = false, want true")
	}
}

func TestExplainUnknownError(t *testing.T) {
	cause := errors.New("boom")
	if err := Explain(cause); err != cause {
		t.Errorf("Explain() = %v, want the error unchanged", err)
	}
}

func TestExplainOriginIsCaller(t *testing.T) {
	err := Explain(syscall.ENOSPC)
	if got, want := originOf(asError(t, err).pcs).Function, testPackage+".TestExplainOriginIsCaller"; got != want {
		t.Errorf("origin = %q, want %q", got, want)
	}
}

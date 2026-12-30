package xnet

import (
	"errors"
	"net"
	"syscall"
	"testing"
)

func TestUnreachable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	_, err = net.Dial("tcp", addr)
	if !Unreachable(err) {
		t.Errorf("Unreachable(%v) = false, want true", err)
	}
}

func TestUnreachable_OtherError(t *testing.T) {
	if Unreachable(errors.New("other")) || Unreachable(syscall.EPERM) {
		t.Error("Unreachable() = true for an error that is not about reaching an address, want false")
	}
}

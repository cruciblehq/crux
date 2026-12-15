package main

import (
	"errors"
	"net"
	"os"
	"strconv"
	"testing"
)

func TestListenPort(t *testing.T) {
	t.Setenv("LISTEN_PID", "")
	t.Setenv("LISTEN_FDS", "")
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()

	ln, err := listen(port)
	if err != nil {
		t.Fatalf("listen() = %v, want nil", err)
	}
	defer ln.Close()
	if got := ln.Addr().(*net.TCPAddr).Port; got != port {
		t.Errorf("port = %d, want %d", got, port)
	}
}

func TestInheritListenerOtherProcess(t *testing.T) {
	t.Setenv("LISTEN_PID", strconv.Itoa(os.Getpid()+1))
	t.Setenv("LISTEN_FDS", "1")

	ln, err := inheritListener()
	if err != nil || ln != nil {
		t.Fatalf("inheritListener() = %v, %v, want nil, nil", ln, err)
	}
	if v, ok := os.LookupEnv("LISTEN_FDS"); ok {
		t.Errorf("LISTEN_FDS = %q, want it removed", v)
	}
}

func TestInheritListenerSocketCount(t *testing.T) {
	t.Setenv("LISTEN_PID", strconv.Itoa(os.Getpid()))
	t.Setenv("LISTEN_FDS", "2")

	if _, err := inheritListener(); !errors.Is(err, errInvalidSocket) {
		t.Errorf("inheritListener() = %v, want %v", err, errInvalidSocket)
	}
}

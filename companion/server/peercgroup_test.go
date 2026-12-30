package server

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/cruciblehq/crux/cgroup"
)

func TestWithPeerCgroupNotUnix(t *testing.T) {
	c, other := net.Pipe()
	defer c.Close()
	defer other.Close()
	p, ok := withPeerCgroup(context.Background(), c).Value(peerCgroupKey{}).(peerCgroup)
	if !ok {
		t.Fatal("the context holds no peer cgroup")
	}
	if !errors.Is(p.err, cgroup.ErrPeerNotFound) {
		t.Errorf("err = %v, want %v", p.err, cgroup.ErrPeerNotFound)
	}
}

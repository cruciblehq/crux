//go:build linux

package containerd

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cruciblehq/crux/agent"
)

func TestExecContainer(t *testing.T) {
	a := testOpenAgent(t)
	_, _, id := testLeaseContainer(t, a)
	var out bytes.Buffer
	code, err := a.ExecContainer(context.Background(), id, &out, nil, "echo hello", agent.ExecOptions{})
	if err != nil || code != 0 {
		t.Fatalf("ExecContainer() = %d, %v, want 0, nil", code, err)
	}
	if out.String() != "hello\n" {
		t.Errorf("output = %q, want %q", out.String(), "hello\n")
	}
}

func TestExecContainerExitCode(t *testing.T) {
	a := testOpenAgent(t)
	_, _, id := testLeaseContainer(t, a)
	code, err := a.ExecContainer(context.Background(), id, nil, nil, "exit 3", agent.ExecOptions{})
	if err != nil || code != 3 {
		t.Errorf("ExecContainer() = %d, %v, want 3, nil", code, err)
	}
}

func TestExecContainerKeepsFiles(t *testing.T) {
	a := testOpenAgent(t)
	_, _, id := testLeaseContainer(t, a)
	ctx := context.Background()
	if code, err := a.ExecContainer(ctx, id, nil, nil, "write /made x", agent.ExecOptions{}); err != nil || code != 0 {
		t.Fatalf("ExecContainer(write) = %d, %v, want 0, nil", code, err)
	}
	var out bytes.Buffer
	if code, err := a.ExecContainer(ctx, id, &out, nil, "cat /made", agent.ExecOptions{}); err != nil || code != 0 {
		t.Fatalf("ExecContainer(cat) = %d, %v, want 0, nil", code, err)
	}
	if out.String() != "x" {
		t.Errorf("output = %q, want the file the earlier command wrote", out.String())
	}
}

func TestExecContainerContextEnds(t *testing.T) {
	a := testOpenAgent(t)
	_, _, id := testLeaseContainer(t, a)
	// The command waits to be stopped, so only the deadline ends it.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := a.ExecContainer(ctx, id, nil, nil, "wait", agent.ExecOptions{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("ExecContainer() = %v, want %v", err, context.DeadlineExceeded)
	}
}

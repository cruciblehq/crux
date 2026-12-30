package supervisor

import (
	"context"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/cruciblehq/crux/companion"
	"github.com/cruciblehq/crux/companion/control"
)

func startSleeper(t *testing.T) (*process, *control.Conn) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("control connections exist only on Linux")
	}
	ours, theirs, err := control.Pair()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sleep", "600")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &process{
		cmd:       cmd,
		conn:      ours,
		startedAt: time.Now(),
		exited:    make(chan struct{}),
	}
	go func() {
		p.err = cmd.Wait()
		close(p.exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-p.exited
		_ = theirs.Close()
	})
	return p, theirs
}

func TestReceiveReportsKillsOnClose(t *testing.T) {
	p, theirs := startSleeper(t)
	go p.receiveReports(context.Background(), ignoreReport)

	if err := theirs.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.exited:
	case <-time.After(10 * time.Second):
		t.Fatal("the process was not killed after its end of the control connection closed")
	}
}

func TestReceiveReportsOwnEndClosed(t *testing.T) {
	p, _ := startSleeper(t)
	done := make(chan struct{})
	go func() {
		p.receiveReports(context.Background(), ignoreReport)
		close(done)
	}()

	if err := p.conn.Close(); err != nil {
		t.Fatal(err)
	}
	<-done
	select {
	case <-p.exited:
		t.Error("the process was killed after the agent closed its own end")
	default:
	}
}

func TestReceiveReportsPassesReport(t *testing.T) {
	p, theirs := startSleeper(t)
	reports := make(chan control.Report, 1)
	go p.receiveReports(context.Background(), func(r control.Report) { reports <- r })

	want := control.Report{
		Cgroup: "/crux/worker/container",
		Readiness: companion.WorkerReadiness{
			State: companion.WorkerReadinessReady,
		},
	}
	if err := theirs.SendReport(want); err != nil {
		t.Fatal(err)
	}
	if got := <-reports; got != want {
		t.Errorf("report = %+v, want %+v", got, want)
	}
	select {
	case <-p.exited:
		t.Error("the process was killed after a report")
	default:
	}
}

func TestStopAsksThenWaits(t *testing.T) {
	p, _ := startSleeper(t)
	if err := p.stop(); err != nil {
		t.Fatalf("stop() = %v, want nil", err)
	}
	select {
	case <-p.exited:
	default:
		t.Error("stop() returned before the process exited")
	}
}

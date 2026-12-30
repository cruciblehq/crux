package containerd

import (
	"log/slog"

	"github.com/cruciblehq/crux/companion/control"
)

// Opens the worker's socket, unless it already has one.
//
// The worker's companion runs as the last ID of a block of IDs the worker holds
// until the socket closes. Reports the worker sends through the socket update
// whether it is ready, and the firewall follows. The socket outlives the
// request that opens it, so the records about its reports name the worker,
// never the request.
func (a *Agent) openSocket(pl placement) error {
	w := pl.w
	if w.socket != nil {
		return nil
	}
	ids, err := a.ids.acquire()
	if err != nil {
		return err
	}
	ctx := pl.withLogAttrs(pl.b.backgroundContext())
	onReport := func(report control.Report) {
		if readiness, changed := w.applyReport(report); changed {
			slog.InfoContext(ctx, "worker's readiness changed", "readiness", readiness)
			a.updateFirewallAfterChange(ctx)
		}
	}
	s, err := a.sockets.Open(pl.b.id, pl.rp.desc, w.desc, w.cgroup, ids.companionID(), onReport)
	if err != nil {
		a.ids.release(ids)
		return err
	}
	w.socket = s
	w.ids = ids
	return nil
}

// Closes the worker's socket, if it has one, and returns the worker's block of
// IDs to the pool once the socket is closed.
//
// The caller deletes w's containers first, or is closing the agent, whose
// pool goes with it. A socket that fails to close may leave its companion
// running, so its block is not used again until the agent starts again.
func (a *Agent) closeSocket(w *station) error {
	if w.socket == nil {
		return nil
	}
	err := w.socket.Close()
	w.socket = nil
	if err == nil {
		a.ids.release(w.ids)
	}
	return err
}

// Closes the blueprint's worker sockets, since the agent is closing.
//
// Sockets that fail to close are logged at debug level, since the agent
// deletes what they leave the next time it starts.
func (a *Agent) closeAllSockets(b *blueprint) {
	for _, pl := range b.allWorkers() {
		if err := a.closeSocket(pl.w); err != nil {
			logHandledFailure(pl.withLogAttrs(b.backgroundContext()), "failed to close a worker's socket", err)
		}
	}
}

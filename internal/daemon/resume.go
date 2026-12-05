package daemon

import (
	"context"
	"os"
	"sync"
	"sync/atomic"

	"github.com/ZsombiiHUN/gamepanel/internal/daemon/runtime"
)

// Servers come back after a reboot. Game containers have no Docker restart
// policy (the daemon owns their lifecycle, so crash limits and suspension
// hold), so after the node or Docker restarts they would all stay offline.
// Instead the daemon keeps a marker, state/<uuid>.running, for every server
// that should be running: written when a start succeeds, removed when someone
// stops or kills it, when it exits cleanly on its own (e.g. "stop" typed in
// its console), and when it crashes and is left stopped. At startup the daemon
// starts every marked server that is not running.

func (d *Daemon) runningPath(uuid string) string {
	return d.statePath(uuid)[:len(d.statePath(uuid))-len(".json")] + ".running"
}

// markRunning records whether the server should be running after a restart.
func (d *Daemon) markRunning(uuid string, on bool) {
	if !uuidRe.MatchString(uuid) {
		return
	}
	p := d.runningPath(uuid)
	if !on {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			d.log.Warn("could not clear the running marker", "server", uuid, "err", err)
		}
		return
	}
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		d.log.Warn("could not save that the server runs; it will not start again after a reboot", "server", uuid, "err", err)
	}
}

func (d *Daemon) shouldRun(uuid string) bool {
	_, err := os.Stat(d.runningPath(uuid))
	return err == nil
}

// resumeParallel is how many servers resume starts at once. Starting one
// takes Docker about half a second; one at a time, a node with a hundred
// servers took close to a minute to bring them back.
const resumeParallel = 4

// resume starts every server that was running when the daemon last stopped
// and is offline now, resumeParallel at a time. Run calls it alongside the
// first panel connection rather than before it, so the panel sees the node
// (and each queued server as starting) straight away, and a node whose panel
// is unreachable still brings its servers back. It returns how many it
// started.
func (d *Daemon) resume(ctx context.Context) int {
	return d.resumeQueued(ctx, d.queueResume())
}

// queueResume marks the servers resume will start, and returns them. Run
// calls it before the first panel connection, so that connection already
// reports them as starting.
func (d *Daemon) queueResume() []string {
	if d.cfg.NoResume {
		return nil
	}
	d.mu.Lock()
	var ids []string
	for id, m := range d.servers {
		if m.install == "" && !m.spec.Suspended && d.shouldRun(id) {
			m.resuming = true
			ids = append(ids, id)
		}
	}
	d.mu.Unlock()
	return ids
}

// resumeQueued starts the servers queueResume returned.
func (d *Daemon) resumeQueued(ctx context.Context, ids []string) int {
	var started atomic.Int32
	var wg sync.WaitGroup
	slots := make(chan struct{}, resumeParallel)
	for _, id := range ids {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			d.resumed(ctx, id, false)
			continue
		}
		wg.Go(func() {
			defer func() { <-slots }()
			ok := d.resumeOne(ctx, id)
			d.resumed(ctx, id, ok)
			if ok {
				started.Add(1)
			}
		})
	}
	wg.Wait()
	return int(started.Load())
}

// resumeOne starts one queued server under its claim, unless someone acted
// on it while it waited: a stop or kill clears the marker, and a start or
// anything else that holds the server leaves it to them.
func (d *Daemon) resumeOne(ctx context.Context, id string) bool {
	if ctx.Err() != nil {
		return false
	}
	end, err := d.begin(id, opStart)
	if err != nil {
		return false
	}
	defer end()
	if !d.shouldRun(id) {
		return false
	}
	st, err := d.rt.State(ctx, id)
	if err != nil || st != runtime.StateOffline {
		return false // still running (only the daemon restarted), or no container
	}
	d.log.Info("starting a server that was running before the restart", "server", id)
	if err := d.startClaimed(ctx, id); err != nil {
		d.log.Warn("could not start the server again", "server", id, "err", err)
		d.markRunning(id, false)
		return false
	}
	d.sendConsole(id, "\x1b[33m[gamepanel] started again: it was running when the node went down\x1b[0m")
	return true
}

// resumed takes a server off the resume queue. One that did not start was
// reported as starting while it waited, so its real state is sent now.
func (d *Daemon) resumed(ctx context.Context, id string, started bool) {
	d.mu.Lock()
	if m := d.servers[id]; m != nil {
		m.resuming = false
	}
	d.mu.Unlock()
	if started || ctx.Err() != nil {
		return
	}
	if st, ok := d.reportedState(ctx, id); ok {
		d.emitState(ctx, id, st)
	}
}

func (d *Daemon) isResuming(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	m := d.servers[id]
	return m != nil && m.resuming
}

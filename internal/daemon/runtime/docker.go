package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"os"
	posixpath "path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/ZsombiiHUN/gamepanel/internal/proto"
)

const (
	labelServer    = "gamepanel.server"
	labelInstaller = "gamepanel.installer"
	namePrefix     = "gp-"
	mountPoint     = "/home/container"
)

// Docker implements Runtime on the Docker Engine API.
type Docker struct {
	cli *client.Client

	fwMu   sync.Mutex // guards iso and serialises firewall rebuilds
	iso    Isolation  // set by Isolate; see isolation.go
	ipt    iptablesRunner
	iptBin string // the iptables variant Docker uses (findIPTables)

	// TmpMB is the size of each server's /tmp (DefaultTmpMB when 0).
	TmpMB int64
}

// DefaultTmpMB is the size of a server's /tmp unless GAMEPANEL_TMP_MB says
// otherwise: the same as Wings, so eggs that unpack a little there work.
const DefaultTmpMB = 100

func (d *Docker) tmpMB() int64 {
	if d.TmpMB <= 0 {
		return DefaultTmpMB
	}
	return d.TmpMB
}

// tmpfs is the in-memory mounts of a server's container. Its root filesystem
// is read-only: anything written there would land in Docker's storage,
// outside the server's disk limit and every other server's way. /tmp is the
// one writable place besides the server's folder, and lives in memory that
// the server's own memory limit pays for, so its size is bounded twice.
//
// An image may declare VOLUMEs. Docker would mount each as a writable
// anonymous volume in its own storage, unbounded, whatever the root is; so
// each gets a /tmp-sized tmpfs instead (cleared at every start, as /tmp is).
// The server's folder itself stays the bind mount.
func (d *Docker) tmpfs(volumes []string) map[string]string {
	opts := "rw,exec,nosuid,nodev,size=" + strconv.FormatInt(d.tmpMB(), 10) + "m"
	m := map[string]string{"/tmp": opts}
	for _, v := range volumes {
		v = posixpath.Clean("/" + v) // a path inside the container
		if v != "/" && v != mountPoint {
			m[v] = opts
		}
	}
	return m
}

// imageVolumes lists the VOLUME paths an image declares.
func (d *Docker) imageVolumes(ctx context.Context, image string) ([]string, error) {
	res, err := d.cli.ImageInspect(ctx, image)
	if err != nil {
		return nil, fmt.Errorf("inspect %s: %w", image, err)
	}
	if res.Config == nil {
		return nil, nil
	}
	vols := make([]string, 0, len(res.Config.Volumes))
	for v := range res.Config.Volumes {
		vols = append(vols, v)
	}
	sort.Strings(vols)
	return vols, nil
}

func NewDocker() (*Docker, error) {
	cli, err := client.New(client.FromEnv)
	if err != nil {
		return nil, err
	}
	return &Docker{cli: cli}, nil
}

func name(uuid string) string { return namePrefix + uuid }

// network is the Docker network server containers join ("" before Isolate).
func (d *Docker) network() string {
	d.fwMu.Lock()
	defer d.fwMu.Unlock()
	return d.iso.Network
}

// logConfig bounds a container's log. Docker's default json-file log never
// shrinks and lives outside the server's disk limit, so a chatty server
// could fill the node. The local driver rotates and compresses, and still
// serves the console's backlog (Attach reads it).
func logConfig() container.LogConfig {
	return container.LogConfig{Type: "local", Config: map[string]string{"max-size": "10m", "max-file": "3"}}
}

// Gateway is the address containers reach the host on: the gateway of the
// servers' network.
func (d *Docker) Gateway(ctx context.Context) (string, error) {
	res, err := d.cli.NetworkInspect(ctx, d.network(), client.NetworkInspectOptions{})
	if err != nil {
		return "", err
	}
	for _, c := range res.Network.IPAM.Config {
		if c.Gateway.Is4() {
			return c.Gateway.String(), nil
		}
	}
	return "", errors.New("the bridge network has no IPv4 gateway")
}

func (d *Docker) Ping(ctx context.Context) error {
	_, err := d.cli.Ping(ctx, client.PingOptions{})
	return err
}

// pull fetches the newest copy of an image. When the registry cannot be reached or refuses,
// a copy the node already has is used instead: an image built on the node, an offline node,
// or a registry outage should not stop servers from starting.
func (d *Docker) pull(ctx context.Context, image string) error {
	err := d.tryPull(ctx, image)
	if err == nil || ctx.Err() != nil {
		return err
	}
	if _, ierr := d.cli.ImageInspect(ctx, image); ierr == nil {
		slog.Warn("could not pull image; using the copy on this node", "image", image, "err", err)
		return nil
	}
	return err
}

func (d *Docker) tryPull(ctx context.Context, image string) error {
	pull, err := d.cli.ImagePull(ctx, image, client.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("pull %s: %w", image, err)
	}
	if err := pull.Wait(ctx); err != nil {
		return fmt.Errorf("pull %s: %w", image, err)
	}
	return nil
}

func (d *Docker) Create(ctx context.Context, s Spec) error {
	// Pull before touching the existing container: if the registry is down,
	// the server keeps the container it has instead of being left with none.
	netName := d.network()
	if netName == "" {
		return errNoIsolation
	}
	if err := d.pull(ctx, s.Image); err != nil {
		return err
	}
	volumes, err := d.imageVolumes(ctx, s.Image)
	if err != nil {
		return err
	}
	// Replace any previous container for this server (e.g. changed settings).
	if err := d.Remove(ctx, s.UUID); err != nil {
		return err
	}

	env := make([]string, 0, len(s.Env)+1)
	for k, v := range s.Env {
		env = append(env, k+"="+v)
	}
	if _, ok := s.Env["HOME"]; !ok {
		// The game's user usually has no entry in the image's passwd, which
		// would leave HOME at "/", where it cannot write.
		env = append(env, "HOME="+mountPoint)
	}
	sort.Strings(env)

	exposed := network.PortSet{}
	var published []string
	bindings := network.PortMap{}
	for _, p := range s.Ports {
		transport := p.Proto
		if transport == "" {
			transport = "tcp"
		}
		port, err := network.ParsePort(strconv.Itoa(p.Container) + "/" + transport)
		if err != nil {
			return err
		}
		exposed[port] = struct{}{}
		published = append(published, strconv.Itoa(p.Host)+"/"+transport)
		bindings[port] = append(bindings[port], network.PortBinding{
			HostIP: netip.IPv4Unspecified(), HostPort: strconv.Itoa(p.Host),
		})
	}

	// Run as whoever owns the data directory. All capabilities are dropped, so
	// even root in the container could not write to a directory owned by
	// someone else; matching the owner avoids that without granting any cap.
	user, err := dirOwner(s.DataDir)
	if err != nil {
		return err
	}

	pids := s.Pids
	if pids <= 0 {
		pids = 1024
	}
	useInit := true
	hc := &container.HostConfig{
		Binds:          []string{s.DataDir + ":" + mountPoint},
		ReadonlyRootfs: true,
		Tmpfs:          d.tmpfs(volumes),
		PortBindings:   bindings,
		NetworkMode:    container.NetworkMode(netName),
		LogConfig:      logConfig(),
		// Defence in depth: game servers are untrusted code.
		CapDrop:     []string{"ALL"},
		SecurityOpt: []string{"no-new-privileges"},
		Init:        &useInit,
		Resources: container.Resources{
			Memory:    s.MemoryMB << 20,
			NanoCPUs:  s.CPUPct * 10_000_000, // 100% = 1e9 nano-CPUs
			PidsLimit: &pids,
		},
	}
	if s.MemoryMB > 0 {
		// MemorySwap is memory+swap combined: equal to memory means no swap.
		switch {
		case s.SwapMB < 0:
			hc.MemorySwap = -1
		default:
			hc.MemorySwap = (s.MemoryMB + s.SwapMB) << 20
		}
	}
	if s.CPUSet != "" {
		hc.CpusetCpus = s.CPUSet
	}
	if s.IOWeight > 0 {
		hc.BlkioWeight = uint16(min(s.IOWeight, 1000)) // the panel allows 10-1000
	}

	_, err = d.cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: name(s.UUID),
		Config: &container.Config{
			Image: s.Image,
			User:  user,
			// Override the image ENTRYPOINT: community images (e.g. Pterodactyl's
			// yolks) ship one that re-parses a STARTUP variable and would ignore
			// the command below. Our startup is already shell-safe.
			Entrypoint:   []string{"/bin/sh", "-c"},
			Cmd:          []string{s.Startup},
			Env:          env,
			WorkingDir:   mountPoint,
			Tty:          true,
			OpenStdin:    true,
			AttachStdin:  true,
			AttachStdout: true,
			AttachStderr: true,
			ExposedPorts: exposed,
			Labels: map[string]string{
				labelServer: s.UUID, labelBandwidth: strconv.FormatInt(s.BandwidthMbit, 10),
				labelLayout: currentLayout, labelPorts: portsLabel(published),
				labelTmp: strconv.FormatInt(d.tmpMB(), 10),
			},
		},
		HostConfig: hc,
	})
	if err != nil {
		return err
	}
	// The firewall lets servers reach the ports servers publish, so it
	// changes with them. Failing here fails the create: a server must not run
	// on a node whose firewall is not what the daemon thinks it is.
	return d.syncFirewall(ctx)
}

func dirOwner(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return "", fmt.Errorf("cannot determine owner of %s", path)
	}
	return fmt.Sprintf("%d:%d", st.Uid, st.Gid), nil
}

func (d *Docker) Start(ctx context.Context, uuid string) error {
	_, err := d.cli.ContainerStart(ctx, name(uuid), client.ContainerStartOptions{})
	return err
}

func (d *Docker) Stop(ctx context.Context, uuid string, timeoutSec int) error {
	_, err := d.cli.ContainerStop(ctx, name(uuid), client.ContainerStopOptions{Timeout: &timeoutSec})
	return err
}

func (d *Docker) Kill(ctx context.Context, uuid string) error {
	_, err := d.cli.ContainerKill(ctx, name(uuid), client.ContainerKillOptions{Signal: "SIGKILL"})
	return err
}

// Remove deletes the server's container. A container that does not exist
// counts as removed.
func (d *Docker) Remove(ctx context.Context, uuid string) error {
	// RemoveVolumes takes anonymous volumes with it: containers built before
	// image VOLUMEs became tmpfs (layout 3) left one per rebuild otherwise.
	_, err := d.cli.ContainerRemove(ctx, name(uuid), client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	if cerrdefs.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := d.syncFirewall(ctx); err != nil {
		// Its ports stay open to other servers until the next rebuild (a
		// create, or the minute check): logged, not fatal.
		slog.Warn("could not update the servers' firewall after removing a container",
			"server", strings.ReplaceAll(strings.ReplaceAll(uuid, "\n", ""), "\r", ""), "err", err)
	}
	return nil
}

type hijacked struct {
	r io.Reader
	w io.Writer
	c func()
}

func (h hijacked) Read(p []byte) (int, error)  { return h.r.Read(p) }
func (h hijacked) Write(p []byte) (int, error) { return h.w.Write(p) }
func (h hijacked) Close() error                { h.c(); return nil }

// Attach returns the console of the server's current run, starting with
// at most AttachTail lines of what it already printed, and its stdin.
//
// Attaching with Logs would replay everything since the container was
// created, every earlier run included, which flooded the console after a
// daemon restart. The output therefore comes from the log stream instead,
// which can start at this run and be cut to a tail.
func (d *Docker) Attach(ctx context.Context, uuid string) (io.ReadCloser, io.WriteCloser, error) {
	in, err := d.cli.ContainerInspect(ctx, name(uuid), client.ContainerInspectOptions{})
	if err != nil {
		return nil, nil, err
	}
	logs, lerr := d.cli.ContainerLogs(ctx, name(uuid), client.ContainerLogsOptions{
		ShowStdout: true, ShowStderr: true, Follow: true,
		Since: in.Container.State.StartedAt, Tail: strconv.Itoa(AttachTail),
	})
	res, err := d.cli.ContainerAttach(ctx, name(uuid), client.ContainerAttachOptions{
		// Without a readable log (a log driver such as "none"), live output
		// comes from the attach stream instead.
		Stream: true, Stdin: true, Stdout: lerr != nil, Stderr: lerr != nil,
	})
	if err != nil {
		if lerr == nil {
			logs.Close()
		}
		return nil, nil, err
	}
	var r io.Reader = res.Reader // Tty=true, so the stream is raw (not multiplexed)
	closeAll := res.Close
	if lerr == nil {
		r = logs
		closeAll = func() { logs.Close(); res.Close() }
	}
	return hijacked{r: r, w: res.Conn, c: closeAll}, hijacked{r: res.Reader, w: res.Conn, c: closeAll}, nil
}

func (d *Docker) State(ctx context.Context, uuid string) (string, error) {
	res, err := d.cli.ContainerInspect(ctx, name(uuid), client.ContainerInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return "", fmt.Errorf("%w: %w", ErrNoContainer, err)
	}
	if err != nil {
		return "", err
	}
	return mapStatus(string(res.Container.State.Status)), nil
}

// WingsRunning reports whether Pterodactyl's Wings has a running container
// for the server. Wings names a server's container by its bare UUID.
func (d *Docker) WingsRunning(ctx context.Context, uuid string) (bool, error) {
	res, err := d.cli.ContainerInspect(ctx, uuid, client.ContainerInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return res.Container.State.Running, nil
}

// StopWings stops Wings' container for the server the way Wings stops it:
// the egg's stop command on its console, or SIGINT for "^C" (or ""). A
// server still running after timeout seconds is killed.
func (d *Docker) StopWings(ctx context.Context, uuid, stop string, timeout int) error {
	wctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()
	wait := d.cli.ContainerWait(wctx, uuid, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	if stop != "" && stop != "^C" {
		res, err := d.cli.ContainerAttach(ctx, uuid, client.ContainerAttachOptions{Stream: true, Stdin: true})
		if err != nil {
			return err
		}
		_, err = res.Conn.Write([]byte(stop + "\n"))
		res.Close()
		if err != nil {
			return err
		}
	} else if _, err := d.cli.ContainerKill(ctx, uuid, client.ContainerKillOptions{Signal: "SIGINT"}); err != nil {
		return err
	}
	select {
	case <-wait.Result:
		return nil
	case err := <-wait.Error:
		if wctx.Err() == nil {
			return err
		}
	}
	_, err := d.cli.ContainerKill(ctx, uuid, client.ContainerKillOptions{Signal: "SIGKILL"})
	if cerrdefs.IsConflict(err) { // it stopped meanwhile
		return nil
	}
	return err
}

func mapStatus(s string) string {
	switch s {
	case "running":
		return StateRunning
	case "restarting":
		return StateStarting
	default: // created, exited, dead, paused, removing
		return StateOffline
	}
}

// WatchStats keeps one streaming stats connection open. A one-shot sample
// makes Docker wait a second for a second sample, which made a pass over N
// servers take N seconds.
func (d *Docker) WatchStats(ctx context.Context, uuid string, fn func(proto.Stats)) error {
	res, err := d.cli.ContainerStats(ctx, name(uuid), client.ContainerStatsOptions{Stream: true})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	dec := json.NewDecoder(res.Body)
	for {
		var s container.StatsResponse
		if err := dec.Decode(&s); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		// Docker keeps the stream open after the container stops and sends
		// empty samples (no read time); that is the end of this run.
		if s.Read.IsZero() {
			return nil
		}
		fn(statsFrom(uuid, s))
	}
}

func statsFrom(uuid string, s container.StatsResponse) proto.Stats {
	out := proto.Stats{UUID: uuid, MemBytes: s.MemoryStats.Usage}
	cpuDelta := float64(s.CPUStats.CPUUsage.TotalUsage) - float64(s.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(s.CPUStats.SystemUsage) - float64(s.PreCPUStats.SystemUsage)
	if sysDelta > 0 && cpuDelta > 0 {
		out.CPUPct = cpuDelta / sysDelta * float64(s.CPUStats.OnlineCPUs) * 100
	}
	return out
}

// Events maps Docker container events onto server state changes. The caller
// must re-subscribe (with backoff) if the channel closes, e.g. when the
// Docker daemon restarts.
func (d *Docker) Events(ctx context.Context) (<-chan Event, error) {
	res := d.cli.Events(ctx, client.EventsListOptions{Filters: client.Filters{
		"type":  {"container": true},
		"label": {labelServer: true},
	}})
	out := make(chan Event, 64)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case err := <-res.Err:
				_ = err // the closed channel tells the caller to subscribe again
				return
			case m, ok := <-res.Messages:
				if !ok {
					return
				}
				uuid := strings.TrimPrefix(m.Actor.Attributes["name"], namePrefix)
				if uuid == "" {
					continue
				}
				ev := Event{UUID: uuid}
				switch string(m.Action) {
				case "start":
					ev.State = StateRunning
				case "die":
					ev.State = StateOffline
					ev.Exit = d.exitOf(ctx, uuid, m.Actor.Attributes["exitCode"])
				case "stop", "kill", "oom":
					ev.State = StateOffline
				default:
					continue
				}
				select {
				case out <- ev:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out, nil
}

// exitOf reads how a container's process ended: the code from the event,
// and from an inspect whether the OOM killer was involved.
func (d *Docker) exitOf(ctx context.Context, uuid, code string) *Exit {
	x := &Exit{}
	x.Code, _ = strconv.Atoi(code)
	ictx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if res, err := d.cli.ContainerInspect(ictx, name(uuid), client.ContainerInspectOptions{}); err == nil && res.Container.State != nil {
		x.OOM = res.Container.State.OOMKilled
		if code == "" {
			x.Code = res.Container.State.ExitCode
		}
	}
	return x
}

func (d *Docker) List(ctx context.Context) ([]string, error) {
	res, err := d.cli.ContainerList(ctx, client.ContainerListOptions{
		All: true, Filters: client.Filters{"label": {labelServer: true}},
	})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, c := range res.Items {
		if id := c.Labels[labelServer]; id != "" {
			out = append(out, id)
		}
	}
	return out, nil
}

// installTimeout bounds an install script; game downloads can be large but a
// hung script must not hold the server forever.
const installTimeout = 30 * time.Minute

var numericIDRe = regexp.MustCompile(`^\d+(:\d+)?$`)

// Install runs the egg's install script in a throwaway container.
//
// Unlike the game container it runs as root, because install scripts usually
// install packages, but it keeps only the capabilities that needs, can never
// gain more, has a pid and time limit, and is not labelled as a server (so it
// never shows up in state events). Afterwards the wrapper hands the data dir
// back to the user the game container runs as.
func (d *Docker) Install(ctx context.Context, r InstallRun, out io.Writer) error {
	owner, err := dirOwner(r.DataDir)
	if err != nil {
		return err
	}
	if !numericIDRe.MatchString(owner) || !proto.ValidEntrypoint(r.Entrypoint) {
		return errors.New("invalid installer settings")
	}
	netName := d.network()
	if netName == "" {
		return errNoIsolation
	}
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()

	if err := d.pull(ctx, r.Image); err != nil {
		return err
	}

	env := make([]string, 0, len(r.Env))
	for k, v := range r.Env {
		env = append(env, k+"="+v)
	}
	sort.Strings(env)

	pids := int64(4096)
	mem := max(r.MemoryMB, 1024) << 20
	script := r.Entrypoint + " /mnt/install/install.sh; rc=$?; chown -R " + owner + " /mnt/server; exit $rc"
	// A previous crashed run may have left its installer behind.
	_, _ = d.cli.ContainerRemove(ctx, name(r.UUID)+"-install", client.ContainerRemoveOptions{Force: true})
	created, err := d.cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: name(r.UUID) + "-install",
		Config: &container.Config{
			Image:      r.Image,
			Cmd:        []string{"/bin/sh", "-c", script},
			Env:        env,
			WorkingDir: "/mnt/server",
			Tty:        true,
			Labels:     map[string]string{labelInstaller: r.UUID},
		},
		HostConfig: &container.HostConfig{
			Binds:       []string{r.DataDir + ":/mnt/server", r.ScriptDir + ":/mnt/install:ro"},
			CapDrop:     []string{"ALL"},
			CapAdd:      []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "SETUID", "SETGID", "SETFCAP", "MKNOD"},
			SecurityOpt: []string{"no-new-privileges"},
			Resources:   container.Resources{Memory: mem, MemorySwap: mem, PidsLimit: &pids},
			// Install scripts download things, but get the same isolation as
			// the game: no other servers, no node services, no metadata.
			NetworkMode: container.NetworkMode(netName),
			LogConfig:   logConfig(),
		},
	})
	if err != nil {
		return err
	}
	id := created.ID
	defer func() {
		rm, c := context.WithTimeout(context.Background(), 30*time.Second)
		defer c()
		_, _ = d.cli.ContainerRemove(rm, id, client.ContainerRemoveOptions{Force: true})
	}()

	// Attach before starting so no early output is lost.
	att, err := d.cli.ContainerAttach(ctx, id, client.ContainerAttachOptions{Stream: true, Stdout: true, Stderr: true})
	if err != nil {
		return err
	}
	defer att.Close()
	if _, err := d.cli.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		return err
	}
	copied := make(chan struct{})
	go func() { _, _ = io.Copy(out, att.Reader); close(copied) }()

	wait := d.cli.ContainerWait(ctx, id, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	select {
	case err := <-wait.Error:
		return err
	case res := <-wait.Result:
		select { // let the last output drain
		case <-copied:
		case <-time.After(2 * time.Second):
		}
		if res.StatusCode != 0 {
			return fmt.Errorf("installer exited with code %d", res.StatusCode)
		}
		return nil
	case <-ctx.Done():
		return fmt.Errorf("install: %w", ctx.Err())
	}
}

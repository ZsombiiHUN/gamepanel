package demo

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ZsombiiHUN/gamepanel/internal/daemon/runtime"
	"github.com/ZsombiiHUN/gamepanel/internal/proto"
)

// games is a runtime.Runtime whose servers are simulated: they print a
// believable log, answer a few commands and report made-up usage. Nothing is
// executed and no container is started.
type games struct {
	mu      sync.Mutex
	servers map[string]*game
	subs    []chan runtime.Event
	// dir is the daemon's folder of server folders.
	dir string
	// pace scales the simulated delays (tests use a small one).
	pace time.Duration
}

type game struct {
	spec  runtime.Spec
	title title
	state string
	// Of the current run.
	out    *io.PipeReader
	in     *io.PipeWriter
	cancel context.CancelFunc
	done   chan struct{}
	began  time.Time
}

func newGames(dir string) *games {
	return &games{servers: map[string]*game{}, dir: dir, pace: time.Second}
}

func (g *games) get(uuid string) (*game, error) {
	s, ok := g.servers[uuid]
	if !ok {
		return nil, fmt.Errorf("server %s: %w", uuid, runtime.ErrNoContainer)
	}
	return s, nil
}

// emit tells every subscriber about ev. Caller holds mu.
func (g *games) emit(ev runtime.Event) {
	for _, c := range g.subs {
		select {
		case c <- ev:
		default:
		}
	}
}

// Install writes the files a server of this kind has. The server's id comes in
// a message, so the root keeps every write inside dir.
func (g *games) Install(_ context.Context, r runtime.InstallRun, out io.Writer) error {
	t := titleOf(r.Image, r.Env)
	port := r.Env["SERVER_PORT"]
	root, err := os.OpenRoot(g.dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for name, content := range t.files(port) {
		p := filepath.Join(r.UUID, filepath.FromSlash(name))
		if err := root.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := root.WriteFile(p, []byte(content), 0o644); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(out, "Installed %s (simulated)\r\n", t.name)
	return err
}

func (g *games) Create(_ context.Context, s runtime.Spec) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if old, ok := g.servers[s.UUID]; ok && old.state != runtime.StateOffline {
		return errors.New("server is running")
	}
	g.servers[s.UUID] = &game{spec: s, title: titleOf(s.Image, s.Env), state: runtime.StateOffline}
	return nil
}

func (g *games) Start(_ context.Context, uuid string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, err := g.get(uuid)
	if err != nil {
		return err
	}
	if s.state != runtime.StateOffline {
		return errors.New("server is not offline")
	}
	outR, outW := io.Pipe()
	inR, inW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	s.out, s.in, s.cancel, s.done, s.began = outR, inW, cancel, make(chan struct{}), time.Now()
	s.state = runtime.StateRunning
	g.emit(runtime.Event{UUID: uuid, State: runtime.StateStarting})
	g.emit(runtime.Event{UUID: uuid, State: runtime.StateRunning})
	go g.play(ctx, uuid, s, s.done, inR, outW)
	return nil
}

// play is one run of a server, from boot to exit.
func (g *games) play(ctx context.Context, uuid string, s *game, done chan struct{}, in *io.PipeReader, out *io.PipeWriter) {
	// A write blocks until the daemon reads it; ending the run frees it.
	stop := context.AfterFunc(ctx, func() { _ = out.Close(); _ = in.Close() })
	defer stop()
	code := s.run(ctx, g.pace, in, out)
	_ = out.Close()
	_ = in.Close()
	g.mu.Lock()
	s.state = runtime.StateOffline
	s.cancel()
	g.emit(runtime.Event{UUID: uuid, State: runtime.StateOffline, Exit: &runtime.Exit{Code: code}})
	g.mu.Unlock()
	close(done)
}

func (s *game) run(ctx context.Context, pace time.Duration, in io.Reader, out io.Writer) int {
	say := func(line string) {
		_, _ = fmt.Fprintf(out, "%s\r\n", s.title.stamp(line)) // fails only once the run has ended
	}
	// Before the log says the server is ready: people look at once.
	if s.title.minecraft {
		ln, err := listenStatus(ctx, s.spec.Env["SERVER_PORT"], s.title)
		if err != nil {
			say("Could not answer status requests: " + err.Error())
		} else {
			defer ln.Close()
		}
	}
	for _, l := range s.title.boot(s.spec.Env["SERVER_PORT"]) {
		say(l)
		if !sleep(ctx, pace/5) {
			return 137
		}
	}
	lines := make(chan string)
	go func() {
		defer close(lines)
		for sc := bufio.NewScanner(in); sc.Scan(); {
			select {
			case lines <- strings.TrimSpace(sc.Text()):
			case <-ctx.Done():
				return
			}
		}
	}()
	chat := time.NewTicker(12 * pace)
	defer chat.Stop()
	for i := 0; ; {
		select {
		case <-ctx.Done():
			return 137
		case <-chat.C:
			if n := len(s.title.chatter); n > 0 {
				say(s.title.chatter[i%n])
				i++
			}
		case l, ok := <-lines:
			if !ok || l == s.spec.Stop || l == "stop" {
				for _, b := range s.title.bye {
					say(b)
				}
				return 0
			}
			for _, a := range s.title.answer(l) {
				say(a)
			}
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func (g *games) Stop(ctx context.Context, uuid string, timeoutSec int) error {
	g.mu.Lock()
	s, err := g.get(uuid)
	if err != nil || s.state == runtime.StateOffline {
		g.mu.Unlock()
		return err
	}
	in, done := s.in, s.done
	g.mu.Unlock()
	go func() { _, _ = io.WriteString(in, "stop\n") }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Duration(timeoutSec) * time.Second):
		return g.Kill(ctx, uuid)
	}
}

func (g *games) Kill(ctx context.Context, uuid string) error {
	g.mu.Lock()
	s, err := g.get(uuid)
	if err != nil || s.state == runtime.StateOffline {
		g.mu.Unlock()
		return err
	}
	done := s.done
	s.cancel()
	g.mu.Unlock()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (g *games) Remove(ctx context.Context, uuid string) error {
	err := g.Kill(ctx, uuid)
	if errors.Is(err, runtime.ErrNoContainer) {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.servers, uuid)
	return err
}

func (g *games) Attach(_ context.Context, uuid string) (io.ReadCloser, io.WriteCloser, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, err := g.get(uuid)
	if err != nil {
		return nil, nil, err
	}
	if s.state == runtime.StateOffline {
		return nil, nil, errors.New("server is offline")
	}
	return s.out, s.in, nil
}

func (g *games) State(_ context.Context, uuid string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, err := g.get(uuid)
	if err != nil {
		return "", err
	}
	return s.state, nil
}

func (g *games) WatchStats(ctx context.Context, uuid string, fn func(proto.Stats)) error {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		g.mu.Lock()
		s, err := g.get(uuid)
		if err != nil || s.state != runtime.StateRunning {
			g.mu.Unlock()
			return err
		}
		load, limit, began := s.title.load, s.spec.MemoryMB, s.began
		g.mu.Unlock()
		cpu, mem := usage(uuid, load, limit, time.Now())
		if up := time.Since(began); up < 15*time.Second { // booting: busy, memory filling up
			cpu += 60 * (1 - up.Seconds()/15)
			mem = int64(float64(mem) * (0.4 + 0.6*up.Seconds()/15))
		}
		fn(proto.Stats{UUID: uuid, CPUPct: cpu, MemBytes: uint64(mem)}) //nolint:gosec // G115: usage never returns a negative size
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// usage makes up a server's CPU (percent) and memory (bytes) at a moment:
// busier in the evening, with some noise, and the same every time it is asked.
func usage(uuid string, load float64, memoryMB int64, at time.Time) (cpu float64, mem int64) {
	seed := 0.0
	for _, c := range uuid {
		seed = math.Mod(seed*31+float64(c), 997)
	}
	sec := float64(at.Unix())
	day := 0.5 + 0.5*math.Cos(2*math.Pi*(sec/86400-20.0/24)) // peaks at 20:00 UTC
	noise := math.Sin(sec/7+seed) + math.Sin(sec/53+2*seed) + math.Sin(sec/611+3*seed)
	level := min(max(load*(0.35+0.65*day)+0.04*noise, 0.01), 1)
	cpu = 120 * level
	mem = int64(float64(memoryMB<<20) * (0.35 + 0.45*level + 0.01*math.Sin(sec/300+seed)))
	return cpu, mem
}

func (g *games) Events(context.Context) (<-chan runtime.Event, error) {
	ch := make(chan runtime.Event, 64)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.subs = append(g.subs, ch)
	return ch, nil
}

func (g *games) LimitBandwidth(context.Context, string) (runtime.IngressMode, error) {
	return runtime.IngressUnlimited, nil
}

func (g *games) List(context.Context) ([]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	ids := make([]string, 0, len(g.servers))
	for id := range g.servers {
		ids = append(ids, id)
	}
	return ids, nil
}

// close ends every run.
func (g *games) close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, s := range g.servers {
		if s.cancel != nil {
			s.cancel()
		}
	}
}

// listenStatus answers the Minecraft server list ping on the server's port,
// on loopback only: the daemon asks there for the Minecraft page.
func listenStatus(ctx context.Context, port string, t title) (net.Listener, error) {
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return nil, err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.FormatUint(n, 10)))
	if err != nil {
		return nil, err
	}
	type player struct {
		Name string `json:"name"`
		ID   string `json:"id"`
	}
	sample := []player{}
	for i, p := range t.players {
		sample = append(sample, player{p, fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)})
	}
	status, err := json.Marshal(map[string]any{
		"version":     map[string]any{"name": t.version, "protocol": 774},
		"players":     map[string]any{"max": 60, "online": len(sample), "sample": sample},
		"description": t.motd,
	})
	if err != nil {
		return nil, errors.Join(err, ln.Close())
	}
	body := append(binary.AppendUvarint([]byte{0}, uint64(len(status))), status...)
	reply := append(binary.AppendUvarint(nil, uint64(len(body))), body...)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(3 * time.Second))
				r := bufio.NewReader(c)
				for range 2 { // the handshake, then the status request
					n, err := binary.ReadUvarint(r)
					if err != nil || n > 512 {
						return
					}
					if _, err := r.Discard(int(n)); err != nil {
						return
					}
				}
				_, _ = c.Write(reply)
			}()
		}
	}()
	return ln, nil
}

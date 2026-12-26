// Package demo runs a public demo of GamePanel: the real panel and daemon in
// one process, with simulated game servers (game.go), made-up data (seed.go)
// and a guard that keeps visitors from changing anything that matters
// (guard.go). It needs no Docker and keeps nothing between runs.
package demo

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/ZsombiiHUN/gamepanel/internal/daemon"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/api"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/hub"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
	"github.com/ZsombiiHUN/gamepanel/internal/web"
)

// Options configure a demo.
type Options struct {
	Log *slog.Logger
	// TrustedProxies are the reverse proxies whose X-Forwarded-For is believed.
	TrustedProxies []*net.IPNet
	// Site is where the banner's link goes.
	Site *url.URL
	// Tidy is how often what visitors did is undone (default 5 minutes).
	Tidy time.Duration

	// For tests: faster games, and ports of their own (default 25565 on).
	pace      time.Duration
	firstPort int
}

// Demo is a running demo. It is the http.Handler to serve to visitors.
type Demo struct {
	http.Handler
	log      *slog.Logger
	store    *store.Store
	games    *games
	client   *client
	servers  []seeded
	lastSeed int64 // the newest activity entry that belongs to the made-up data
	closers  []func() error
}

// New starts a demo that runs until ctx ends or Close.
func New(ctx context.Context, o Options) (_ *Demo, err error) {
	d := &Demo{log: o.Log}
	if o.firstPort == 0 {
		o.firstPort = 25565
	}
	if o.Tidy <= 0 {
		o.Tidy = 5 * time.Minute
	}
	ctx, cancel := context.WithCancel(ctx)
	d.closers = append(d.closers, func() error { cancel(); return nil })
	defer func() {
		if err != nil {
			err = errors.Join(err, d.Close())
		}
	}()

	dir, err := os.MkdirTemp("", "gamepanel-demo-")
	if err != nil {
		return nil, err
	}
	d.closers = append(d.closers, func() error { return os.RemoveAll(dir) })
	data := filepath.Join(dir, "daemon")
	d.games = newGames(filepath.Join(data, "servers"))
	if o.pace > 0 {
		d.games.pace = o.pace
	}
	if d.store, err = store.Open(filepath.Join(dir, "panel.db")); err != nil {
		return nil, err
	}
	d.closers = append(d.closers, d.store.Close)
	// Everyone shares one session, which must not run out.
	d.store.SessionMax, d.store.SessionIdle = 10*365*24*time.Hour, 10*365*24*time.Hour
	d.store.Log = o.Log
	key := make([]byte, 32)
	rand.Read(key)
	if err := d.store.SetSecretKey(key); err != nil {
		return nil, err
	}

	h := hub.New(o.Log)
	panel := api.New(api.Deps{
		Store: d.store, Hub: h, Log: o.Log, Web: withBanner(web.Handler(), o.Site), SchedulerCtx: ctx, PanelName: "GamePanel demo",
	})
	// The daemon reaches the panel on loopback, without the guard.
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	srv := &http.Server{Handler: panel, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			o.Log.Error("the demo's internal listener stopped", "err", err)
		}
	}()
	d.closers = append(d.closers, srv.Close)

	user, err := d.store.CreateUser(ctx, adminEmail, randomPassword(), true)
	if err != nil {
		return nil, err
	}
	session, err := d.store.NewSession(ctx, user.ID, store.SessionMeta{IP: "127.0.0.1", UserAgent: "GamePanel demo visitor", Method: "password"})
	if err != nil {
		return nil, err
	}
	d.client = &client{base: "http://" + ln.Addr().String(), session: session}

	node, token, err := d.store.CreateNode(ctx, "eu-west-1", o.firstPort, o.firstPort+99)
	if err != nil {
		return nil, err
	}
	dm, err := daemon.New(daemon.Config{
		PanelURL: "ws://" + ln.Addr().String() + "/daemon/connect", Token: token, DataDir: data, StatsInterval: 2 * time.Second,
	}, d.games, o.Log)
	if err != nil {
		return nil, err
	}
	stopped := make(chan struct{})
	go func() { defer close(stopped); dm.Run(ctx) }()
	d.closers = append(d.closers, func() error {
		cancel()
		d.games.close()
		select {
		case <-stopped:
		case <-time.After(5 * time.Second):
		}
		return nil
	})
	if err := waitFor(ctx, 10*time.Second, func() bool { return h.Online(node.ID) }); err != nil {
		return nil, fmt.Errorf("the daemon did not connect: %w", err)
	}
	if err := d.seed(ctx, node.ID); err != nil {
		return nil, fmt.Errorf("seed the demo: %w", err)
	}
	d.Handler = &guard{panel: panel, session: session, proxies: o.TrustedProxies, limits: newLimits()}
	go d.tidyEvery(ctx, o.Tidy)
	return d, nil
}

// Close stops the demo and removes its files.
func (d *Demo) Close() error {
	var err error
	for i := len(d.closers) - 1; i >= 0; i-- {
		err = errors.Join(err, d.closers[i]())
	}
	d.closers = nil
	return err
}

func (d *Demo) tidyEvery(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := d.tidy(ctx); err != nil && ctx.Err() == nil {
				d.log.Warn("could not tidy the demo; trying again later", "err", err)
			}
		}
	}
}

// tidy puts servers back as they were (running or not) and forgets what
// visitors did. Those are the only things a visitor can change.
func (d *Demo) tidy(ctx context.Context) error {
	var errs error
	for _, s := range d.servers {
		state, err := d.games.State(ctx, s.uuid)
		if err != nil {
			errs = errors.Join(errs, err)
			continue
		}
		if running := state != "offline"; running != s.running {
			action := "start"
			if running {
				action = "stop"
			}
			errs = errors.Join(errs, d.client.send(ctx, http.MethodPost, "/api/servers/"+s.uuid+"/power", map[string]string{"action": action}, nil))
		}
	}
	_, err := d.store.DB.ExecContext(ctx, `DELETE FROM audit_log WHERE id>?`, d.lastSeed)
	return errors.Join(errs, err)
}

func waitFor(ctx context.Context, limit time.Duration, ok func() bool) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	for !ok() {
		if !sleep(ctx, 20*time.Millisecond) {
			return ctx.Err()
		}
	}
	return nil
}

func randomPassword() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}

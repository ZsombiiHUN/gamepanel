// Command demo serves a public, read-only demo of GamePanel with simulated
// game servers (see internal/demo). It is not part of a release.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ZsombiiHUN/gamepanel/internal/demo"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/api"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func run() (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	proxies, err := api.ParseTrustedProxies(env("GAMEPANEL_TRUSTED_PROXIES", ""))
	if err != nil {
		return fmt.Errorf("invalid GAMEPANEL_TRUSTED_PROXIES: %w", err)
	}
	site, err := url.Parse(env("GAMEPANEL_DEMO_SITE", "https://github.com/ZsombiiHUN/gamepanel#quick-start"))
	if err != nil || site.Scheme != "https" {
		return errors.New("GAMEPANEL_DEMO_SITE must be an https address")
	}
	d, err := demo.New(ctx, demo.Options{Log: log, TrustedProxies: proxies, Site: site})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Close()) }()

	addr := env("GAMEPANEL_ADDR", "127.0.0.1:8080")
	srv := &http.Server{Addr: addr, Handler: d, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10}
	shutdown := make(chan error, 1)
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(c); err != nil {
			err = srv.Close() // an open console outlasts a graceful stop
			shutdown <- err
			return
		}
		shutdown <- nil
	}()
	fmt.Println("demo listening on http://" + addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return <-shutdown
}

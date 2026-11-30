package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/api"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/hub"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/store/storetest"
)

// freshEnv is a panel with no account yet, as the installer leaves it.
func freshEnv(t *testing.T, f func(*api.Deps)) *env {
	t.Helper()
	st, err := storetest.Open(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := api.Deps{Store: st, Hub: hub.New(log), Log: log}
	if f != nil {
		f(&d)
	}
	ts := httptest.NewServer(api.New(d))
	t.Cleanup(ts.Close)
	return &env{t, st, ts}
}

func setupCode(t *testing.T, st *store.Store) string {
	t.Helper()
	code, err := st.SetupCode(context.Background())
	if err != nil || code == "" {
		t.Fatalf("setup code: %q %v", code, err)
	}
	return code
}

type setupState struct {
	Needed   bool `json:"needed"`
	Settings []struct {
		Key    string `json:"key"`
		Value  string `json:"value"`
		Locked bool   `json:"locked"`
	} `json:"settings"`
	Templates []struct {
		ID, Name string
	} `json:"templates"`
}

func getSetup(t *testing.T, c *cl) setupState {
	t.Helper()
	code, body := c.do("GET", "/api/setup", nil, nil)
	if code != 200 {
		t.Fatalf("GET /setup: %d %s", code, body)
	}
	var s setupState
	if err := json.Unmarshal(body, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSetupNeedsTheCode(t *testing.T) {
	t.Parallel()
	e := freshEnv(t, nil)
	c := e.client()
	code := setupCode(t, e.st)

	var opts struct {
		Setup     bool   `json:"setup"`
		PanelName string `json:"panel_name"`
	}
	_, body := c.do("GET", "/api/auth/options", nil, nil)
	json.Unmarshal(body, &opts)
	if !opts.Setup || opts.PanelName != api.DefaultPanelName {
		t.Fatalf("options on a fresh panel: %s", body)
	}
	if s := getSetup(t, c); !s.Needed || len(s.Templates) == 0 {
		t.Fatalf("setup state: %+v", s)
	}

	if st, body := c.do("POST", "/api/setup/check", map[string]string{"code": "AAAA-AAAA-AAAA"}, nil); st != 403 {
		t.Fatalf("wrong code: %d %s", st, body)
	}
	// Case, spaces and dashes do not matter.
	loose := strings.ToLower(strings.ReplaceAll(code, "-", " "))
	if st, body := c.do("POST", "/api/setup/check", map[string]string{"code": loose}, nil); st != 204 {
		t.Fatalf("right code: %d %s", st, body)
	}
	body2 := map[string]any{"code": "WRONG-CODE", "email": "owner@example.com", "password": "a-long-enough-passphrase"}
	if st, _ := c.do("POST", "/api/setup", body2, nil); st != 403 {
		t.Fatalf("finish with a wrong code: %d", st)
	}
	if n, _ := e.st.CountUsers(context.Background()); n != 0 {
		t.Fatal("a wrong code made an account")
	}
}

func TestSetupCodeIsRateLimited(t *testing.T) {
	t.Parallel()
	e := freshEnv(t, nil)
	c := e.client()
	code := setupCode(t, e.st)
	last := 0
	for range 12 {
		last, _ = c.do("POST", "/api/setup/check", map[string]string{"code": "nope"}, nil)
	}
	if last != 429 {
		t.Fatalf("after many wrong codes: %d, want 429", last)
	}
	// Even the right code waits now.
	if st, _ := c.do("POST", "/api/setup/check", map[string]string{"code": code}, nil); st != 429 {
		t.Fatalf("right code while limited: %d", st)
	}
}

func TestSetupMakesEverything(t *testing.T) {
	t.Parallel()
	e := freshEnv(t, nil)
	c := e.client()
	st := getSetup(t, c)
	var paper string
	for _, tpl := range st.Templates {
		if tpl.Name == "Paper" {
			paper = tpl.ID
		}
	}
	if paper == "" {
		t.Fatalf("no Paper template in %+v", st.Templates)
	}
	status, body := c.do("POST", "/api/setup", map[string]any{
		"code": setupCode(t, e.st), "email": " Owner@Example.com ", "password": "a-long-enough-passphrase",
		"panel_name": "Blocky Hosting", "public_url": "https://play.example.com/", "signup": "open", "require_mfa": "admins",
		"templates": []string{paper},
		"node":      map[string]any{"name": "local", "port_start": 25565, "port_end": 25600, "memory_mb": 8192},
	}, nil)
	if status != 201 {
		t.Fatalf("finish: %d %s", status, body)
	}
	var out struct {
		User struct {
			Email       string `json:"email"`
			IsAdmin     bool   `json:"is_admin"`
			MFARequired bool   `json:"mfa_required"`
		} `json:"user"`
		Node      struct{ Name string } `json:"node"`
		NodeToken string                `json:"node_token"`
		Templates []string              `json:"templates"`
	}
	json.Unmarshal(body, &out)
	if out.User.Email != "owner@example.com" || !out.User.IsAdmin || out.Node.Name != "local" || out.NodeToken == "" || len(out.Templates) != 1 {
		t.Fatalf("finish answer: %s", body)
	}
	// The policy chosen in setup applies at once.
	if !out.User.MFARequired {
		t.Fatal("require_mfa=admins must hold the new admin to enrolment")
	}
	// Signed in.
	if st, body := c.do("GET", "/api/auth/me", nil, nil); st != 200 {
		t.Fatalf("me after setup: %d %s", st, body)
	}
	// Settings are stored and live.
	stored, _ := e.st.Settings(context.Background())
	if stored[store.SettingPublicURL] != "https://play.example.com" || stored[store.SettingSignup] != "open" || stored[store.SettingPanelName] != "Blocky Hosting" {
		t.Fatalf("stored settings: %v", stored)
	}
	var opts struct {
		Setup     bool   `json:"setup"`
		Signup    string `json:"signup"`
		PanelName string `json:"panel_name"`
	}
	_, ob := e.client().do("GET", "/api/auth/options", nil, nil)
	json.Unmarshal(ob, &opts)
	if opts.Setup || opts.Signup != "open" || opts.PanelName != "Blocky Hosting" {
		t.Fatalf("options after setup: %s", ob)
	}
	// The node works with its token.
	if _, err := e.st.NodeByToken(context.Background(), out.NodeToken); err != nil {
		t.Fatalf("node token: %v", err)
	}

	// Setup is closed: no code, no second admin.
	if code, _ := e.st.SetupCode(context.Background()); code != "" {
		t.Fatal("the setup code must be gone")
	}
	if s := getSetup(t, e.client()); s.Needed || len(s.Settings) != 0 {
		t.Fatalf("setup state after setup: %+v", s)
	}
	if st, _ := e.client().do("POST", "/api/setup", map[string]any{"code": "K7QM-XPAD-9RTC", "email": "x@example.com", "password": "a-long-enough-passphrase"}, nil); st != 409 && st != 403 {
		t.Fatalf("second setup: %d", st)
	}
}

func TestSetupKeepsLockedSettings(t *testing.T) {
	t.Parallel()
	e := freshEnv(t, func(d *api.Deps) {
		d.PublicURL = "https://panel.example.com"
		d.Locked = []string{store.SettingPublicURL}
	})
	c := e.client()
	for _, s := range getSetup(t, c).Settings {
		if s.Key == store.SettingPublicURL && (!s.Locked || s.Value != "https://panel.example.com") {
			t.Fatalf("public_url setting: %+v", s)
		}
	}
	status, body := c.do("POST", "/api/setup", map[string]any{
		"code": setupCode(t, e.st), "email": "owner@example.com", "password": "a-long-enough-passphrase",
		"public_url": "https://evil.example.net",
	}, nil)
	if status != 201 {
		t.Fatalf("finish: %d %s", status, body)
	}
	if stored, _ := e.st.Settings(context.Background()); stored[store.SettingPublicURL] != "" {
		t.Fatalf("a locked setting was stored: %v", stored)
	}
}

func TestSetupRejectsBadInput(t *testing.T) {
	t.Parallel()
	e := freshEnv(t, nil)
	c := e.client()
	code := setupCode(t, e.st)
	for name, extra := range map[string]map[string]any{
		"address":  {"public_url": "panel.example.com"},
		"query":    {"public_url": "https://panel.example.com/?x=1"},
		"signup":   {"signup": "everyone"},
		"mfa":      {"require_mfa": "sometimes"},
		"template": {"templates": []string{"minecraft/nope"}},
		"ports":    {"node": map[string]any{"name": "n", "port_start": 30000, "port_end": 29000}},
		"password": {"password": "password1234"},
	} {
		b := map[string]any{"code": code, "email": "owner@example.com", "password": "a-long-enough-passphrase"}
		for k, v := range extra {
			b[k] = v
		}
		if st, body := c.do("POST", "/api/setup", b, nil); st != 422 {
			t.Errorf("%s: %d %s, want 422", name, st, body)
		}
	}
	if n, _ := e.st.CountUsers(context.Background()); n != 0 {
		t.Fatal("bad input made an account")
	}
}

// Two people finishing setup at once: exactly one gets the panel.
func TestSetupOnlyOnce(t *testing.T) {
	t.Parallel()
	e := freshEnv(t, nil)
	code := setupCode(t, e.st)
	var wg sync.WaitGroup
	got := make([]int, 8)
	for i := range got {
		wg.Go(func() {
			got[i], _ = e.client().do("POST", "/api/setup", map[string]any{
				"code": code, "email": "owner" + string(rune('a'+i)) + "@example.com", "password": "a-long-enough-passphrase",
			}, nil)
		})
	}
	wg.Wait()
	ok := 0
	for _, s := range got {
		if s == 201 {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("statuses %v: want exactly one 201", got)
	}
	if n, _ := e.st.CountUsers(context.Background()); n != 1 {
		t.Fatalf("%d accounts", n)
	}
}

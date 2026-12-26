package demo

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/ZsombiiHUN/gamepanel/internal/daemon/runtime"
)

// demos counts the demos started, which run side by side on their own ports.
var demos atomic.Int32

// start runs a demo with fast games behind a test server.
func start(t *testing.T, proxies ...*net.IPNet) (*Demo, *httptest.Server) {
	t.Helper()
	site, err := url.Parse("https://example.com/install?a=1&b=2")
	if err != nil {
		t.Fatal(err)
	}
	d, err := New(context.Background(), Options{Log: slog.New(slog.DiscardHandler), Site: site, TrustedProxies: proxies, pace: 5 * time.Millisecond, firstPort: 21000 + 100*int(demos.Add(1))})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(d)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	return d, srv
}

func do(t *testing.T, method, target, body string, header ...string) (int, string, http.Header) {
	t.Helper()
	req, err := http.NewRequest(method, target, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b), resp.Header
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	if err := waitFor(context.Background(), 20*time.Second, ok); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func TestDemo(t *testing.T) {
	t.Parallel()
	d, srv := start(t)
	first := srv.URL + "/api/servers/" + d.servers[0].uuid

	t.Run("a visitor sees a filled panel without signing in", func(t *testing.T) {
		for path, want := range map[string]string{
			"/api/servers": "Modded Create", "/api/nodes": "eu-west-1", "/api/eggs": "Valheim",
			"/api/servers/" + d.servers[0].uuid + "/backups":                                 "Weekly backup",
			"/api/servers/" + d.servers[0].uuid + "/schedules":                               "Nightly backup",
			"/api/servers/" + d.servers[0].uuid + "/files/content?path=/server.properties":   "simulated by GamePanel",
			"/api/servers/" + d.servers[0].uuid + "/users":                                   friendEmail,
			"/api/servers/" + d.servers[0].uuid + "/minecraft/status":                        "MapleFox",
			"/api/servers/" + d.servers[0].uuid + "/files/download?path=/logs/latest.log":    "Survival",
			"/api/servers/" + d.servers[0].uuid + "/files/content?path=/logs/latest.log&x=1": "Preparing level",
		} {
			if want == "Survival" {
				want = "SURVIVAL"
			}
			if code, body, _ := do(t, "GET", srv.URL+path, ""); code != 200 || !strings.Contains(body, want) {
				t.Errorf("GET %s: %d, no %q in %.300s", path, code, want, body)
			}
		}
	})

	t.Run("Minecraft servers run on the egg's default image", func(t *testing.T) {
		if spec := d.games.servers[d.servers[0].uuid].spec; !strings.HasSuffix(spec.Image, "gamepanel-java:25") {
			t.Errorf("image %s", spec.Image)
		}
	})

	t.Run("the charts have a month of history", func(t *testing.T) {
		for rng, least := range map[string]int{"1h": 50, "24h": 130, "7d": 150, "30d": 170} {
			var got struct{ Points []struct{} }
			_, body, _ := do(t, "GET", first+"/metrics?range="+rng, "")
			if err := json.Unmarshal([]byte(body), &got); err != nil || len(got.Points) < least {
				t.Errorf("%s: %d points (%v), want at least %d", rng, len(got.Points), err, least)
			}
		}
	})

	t.Run("every page carries the banner and stays out of search engines", func(t *testing.T) {
		for _, path := range []string{"/", "/servers/" + d.servers[0].uuid} {
			code, body, h := do(t, "GET", srv.URL+path, "", "Range", "bytes=0-10")
			if code != 200 || !strings.Contains(body, "Live demo") || !strings.Contains(body, `href="https://example.com/install?a=1&amp;b=2"`) || !strings.Contains(body, "</html>") {
				t.Errorf("%s: %d %.200s", path, code, body)
			}
			if h.Get("X-Robots-Tag") != "noindex" || h.Get("Content-Security-Policy") == "" {
				t.Errorf("%s: headers %v", path, h)
			}
		}
	})

	t.Run("changes are refused", func(t *testing.T) {
		for _, c := range [][3]string{
			{"DELETE", first, ""},
			{"PATCH", first, `{"name":"x"}`},
			{"PUT", first + "/files/content", `{"path":"/x","content":"x"}`},
			{"PUT", first + "/files/upload?path=/x", "x"},
			{"POST", first + "/backups", `{}`},
			{"POST", first + "/mods", `{}`},
			{"POST", first + "/reinstall", `{}`},
			{"POST", first + "/power/", `{"action":"stop"}`},
			{"POST", srv.URL + "/api/servers", `{}`},
			{"POST", srv.URL + "/api/auth/logout", ``},
			{"POST", srv.URL + "/api/auth/login", `{}`},
			{"POST", srv.URL + "/api/auth/keys", `{"name":"x"}`},
			{"POST", srv.URL + "/api/nodes", `{"name":"x"}`},
			{"POST", srv.URL + "/api/eggs/import", `{}`},
			{"POST", srv.URL + "/api/client/servers/x/power", `{}`},
			{"OPTIONS", srv.URL + "/api/servers", ""},
		} {
			if code, body, _ := do(t, c[0], c[1], c[2]); code != 403 || !strings.Contains(body, "read-only demo") {
				t.Errorf("%s %s: %d %s", c[0], c[1], code, body)
			}
		}
	})

	t.Run("the daemon's and operator's endpoints are not reachable", func(t *testing.T) {
		for _, path := range []string{"/daemon/connect", "/daemon/relay/x", "/metrics", "/api/../daemon/connect", "//daemon/connect", "/%2e/daemon/connect"} {
			if code, body, _ := do(t, "GET", srv.URL+path, ""); code != 404 {
				t.Errorf("GET %s: %d %.100s", path, code, body)
			}
		}
	})

	t.Run("only listed commands are sent", func(t *testing.T) {
		for _, c := range []string{`{"command":"say something rude"}`, `{"command":"stop"}`, `{"command":""}`, `{"command":"list\nstop"}`, `{"command":"list","command":"rude"}`, `nonsense`} {
			if code, body, _ := do(t, "POST", first+"/command", c); code != 403 || !strings.Contains(body, "only these commands") {
				t.Errorf("%s: %d %s", c, code, body)
			}
		}
		// What reaches the panel is the command that was checked.
		if code, body, _ := do(t, "POST", first+"/command", `{"command":"tps","Command":"list"}`); code != 204 {
			t.Errorf("%d %s", code, body)
		}
		if code, _, _ := do(t, "POST", first+"/command", `{"command":"`+strings.Repeat("x", 8<<10)+`"}`); code != 413 {
			t.Errorf("a huge body: %d", code)
		}
	})
}

// The visitor's address, browser and credentials never reach data other
// visitors can read, and the shared session never reaches a visitor.
func TestVisitorsStayAnonymous(t *testing.T) {
	t.Parallel()
	_, loopback, _ := net.ParseCIDR("127.0.0.0/8")
	d, srv := start(t, loopback)
	first := srv.URL + "/api/servers/" + d.servers[0].uuid
	hdr := []string{"X-Forwarded-For", "203.0.113.77", "User-Agent", "SecretBrowser/1", "Cookie", "gp_session=nope", "Authorization", "Bearer nope"}
	if code, body, h := do(t, "POST", first+"/command", `{"command":"list"}`, hdr...); code != 204 || h.Get("Set-Cookie") != "" {
		t.Fatalf("%d %s %v", code, body, h)
	}
	seen := ""
	for _, path := range []string{"/api/audit", "/api/auth/sessions", "/api/auth/me", "/api/servers/" + d.servers[0].uuid + "/activity"} {
		code, body, _ := do(t, "GET", srv.URL+path, "", hdr...)
		if code != 200 {
			t.Errorf("GET %s: %d %s", path, code, body)
		}
		seen += body
	}
	if !strings.Contains(seen, "server.command") {
		t.Error("the command is not in the activity log, so this test proves nothing")
	}
	for _, secret := range []string{"203.0.113.77", "SecretBrowser", d.client.session} {
		if strings.Contains(seen, secret) {
			t.Errorf("visitors can see %q", secret)
		}
	}
}

func TestTidyUndoesWhatVisitorsDid(t *testing.T) {
	t.Parallel()
	d, srv := start(t)
	ctx := context.Background()
	power := func(i int, action string) {
		t.Helper()
		if code, body, _ := do(t, "POST", srv.URL+"/api/servers/"+d.servers[i].uuid+"/power", `{"action":"`+action+`"}`); code != 202 {
			t.Fatalf("%s: %d %s", action, code, body)
		}
	}
	state := func(i int) string { s, _ := d.games.State(ctx, d.servers[i].uuid); return s }
	last := len(d.servers) - 1
	power(0, "stop")
	power(1, "kill")
	power(last, "start")
	eventually(t, "the visitor's changes", func() bool { return state(0) == "offline" && state(1) == "offline" && state(last) == "running" })
	eventually(t, "tidy", func() bool { return d.tidy(ctx) == nil && d.settled(ctx) })
	// The last tidy's own power actions are logged; one more clears them.
	if err := d.tidy(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.store.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_log WHERE id>?`, d.lastSeed).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d entries left (%v)", n, err)
	}
}

func TestConsole(t *testing.T) {
	t.Parallel()
	d, srv := start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	path := "/api/servers/" + d.servers[0].uuid
	ws, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+path+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Body != nil {
		defer resp.Body.Close()
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)
	if code, body, _ := do(t, "POST", srv.URL+path+"/command", `{"command":"plugins"}`); code != 204 {
		t.Fatalf("%d %s", code, body)
	}
	for {
		_, b, err := ws.Read(ctx)
		if err != nil {
			t.Fatal("no answer on the console: ", err)
		}
		if strings.Contains(string(b), "Chunky, LuckPerms, spark") {
			break
		}
	}
	// Another site's page cannot open it.
	if _, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+path+"/ws", &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://evil.example"}}}); err == nil {
		t.Error("a cross-site console was accepted")
	}
}

func TestLimits(t *testing.T) {
	t.Parallel()
	_, proxy, _ := net.ParseCIDR("10.0.0.0/8")
	g := &guard{
		panel: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), proxies: []*net.IPNet{proxy},
		limits: limits{reads: newWindow(1000), writes: newWindow(2), outbound: newWindow(2), allOutbound: newWindow(3), sockets: &connCounter{per: map[string]int{}, perMax: 1, max: 2}, streams: make(chan struct{}, 1)},
	}
	const server = "/api/servers/00000000-0000-4000-8000-000000000000"
	send := func(method, path, body, from, forwarded string) int {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = from + ":1234"
		r.Header.Set("X-Forwarded-For", forwarded)
		rec := httptest.NewRecorder()
		g.ServeHTTP(rec, r)
		return rec.Code
	}
	expect := func(what string, got, want int) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %d, want %d", what, got, want)
		}
	}
	start := `{"action":"start"}`
	// Someone who is not a proxy cannot pick their address.
	expect("1st", send("POST", server+"/power", start, "192.0.2.1", "1.1.1.1"), 200)
	expect("2nd", send("POST", server+"/power", start, "192.0.2.1", "2.2.2.2"), 200)
	expect("3rd", send("POST", server+"/power", start, "192.0.2.1", "3.3.3.3"), 429)
	// Behind the proxy each visitor counts alone, by the entry the proxy added.
	expect("visitor a", send("POST", server+"/power", start, "10.0.0.1", "9.9.9.9, 198.51.100.1"), 200)
	expect("visitor a again", send("POST", server+"/power", start, "10.0.0.1", "8.8.8.8, 198.51.100.1"), 200)
	expect("visitor a once more", send("POST", server+"/power", start, "10.0.0.1", "7.7.7.7, 198.51.100.1"), 429)
	expect("visitor b", send("POST", server+"/power", start, "10.0.0.1", "198.51.100.2"), 200)
	// Requests to Modrinth and Mojang have a limit for everyone together too.
	expect("search 1", send("GET", server+"/mods/search", "", "192.0.2.1", ""), 200)
	expect("search 2", send("GET", server+"/minecraft/players/x", "", "192.0.2.1", ""), 200)
	expect("search 3", send("GET", server+"/minecraft/versions", "", "192.0.2.1", ""), 429)
	expect("other visitor", send("GET", server+"/mods/search", "", "192.0.2.2", ""), 200)
	expect("everyone", send("GET", server+"/mods/search", "", "192.0.2.3", ""), 429)

	c := g.limits.sockets
	if !c.open("a") || c.open("a") || !c.open("b") || c.open("c") {
		t.Error("open consoles are not limited per visitor and in total")
	}
	c.close("a")
	if !c.open("c") {
		t.Error("a closed console still counts")
	}
	g.limits.streams <- struct{}{}
	expect("a download while all slots are taken", send("GET", server+"/files/download", "", "192.0.2.9", ""), 429)
}

func TestVisitorIPv6CountsByNetwork(t *testing.T) {
	t.Parallel()
	g := &guard{}
	at := func(addr string) string {
		r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		r.RemoteAddr = addr
		return g.visitor(r)
	}
	if at("[2001:db8:1:2::1]:1") != at("[2001:db8:1:2:ffff::9]:1") || at("[2001:db8:1:2::1]:1") == at("[2001:db8:1:3::1]:1") {
		t.Error("IPv6 visitors are not counted per /64")
	}
}

func TestInstallStaysInItsFolder(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	dir := filepath.Join(base, "servers")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	g := newGames(dir)
	if err := g.Install(t.Context(), runtime.InstallRun{UUID: "../outside"}, io.Discard); err == nil {
		t.Error("an id that leaves the servers folder was accepted")
	}
	if _, err := os.Stat(filepath.Join(base, "outside")); !os.IsNotExist(err) {
		t.Errorf("something was written outside the servers folder: %v", err)
	}
	if err := g.Install(t.Context(), runtime.InstallRun{UUID: "a"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a", "server.properties")); err != nil {
		t.Error(err)
	}
}

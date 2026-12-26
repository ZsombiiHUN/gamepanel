package demo

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// guard stands between the internet and the demo panel. Visitors all act as
// one signed-in admin, whose session never leaves this process, and get to:
//
//   - read (GET and HEAD), except the daemon's and operator's endpoints;
//   - start, stop, restart and kill servers;
//   - send the console commands in the commands list.
//
// Everything else is refused, whatever the panel itself would allow: a new
// API endpoint is closed here until it is added.
type guard struct {
	panel   http.Handler
	session string
	proxies []*net.IPNet
	limits  limits
}

type limits struct {
	reads, writes, outbound *window       // per visitor
	allOutbound             *window       // all visitors together
	sockets                 *connCounter  // open consoles
	streams                 chan struct{} // file and backup downloads at once
}

func newLimits() limits {
	return limits{
		reads: newWindow(600), writes: newWindow(20), outbound: newWindow(20), allOutbound: newWindow(120),
		sockets: &connCounter{per: map[string]int{}, perMax: 8, max: 400},
		streams: make(chan struct{}, 16),
	}
}

const readOnly = "This is a read-only demo, so nothing is changed. Install GamePanel to try this for real."

var (
	uuidPart    = `/api/servers/[0-9a-f-]{36}`
	powerPath   = regexp.MustCompile(`^` + uuidPart + `/power$`)
	commandPath = regexp.MustCompile(`^` + uuidPart + `/command$`)
	socketPath  = regexp.MustCompile(`^` + uuidPart + `/ws$`)
	streamPath  = regexp.MustCompile(`^` + uuidPart + `/(files/download|backups/[^/]+/download)$`)
	// Requests the panel answers by asking Modrinth or Mojang.
	outboundPath = regexp.MustCompile(`^` + uuidPart + `/(mods/.*|minecraft/(versions|players/.*))$`)
)

func (g *guard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex")
	ip := g.visitor(r)
	path := r.URL.Path
	// The panel's router cleans paths itself; judge only ones already clean.
	if strings.Contains(path, "//") || strings.Contains(path, "/.") || strings.HasPrefix(path, "/daemon/") || path == "/metrics" {
		problem(w, http.StatusNotFound, "not found")
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if !g.limits.reads.allow(ip) {
			tooMany(w)
			return
		}
	case http.MethodPost:
		if !g.allowPost(w, r, ip) {
			return
		}
	default:
		problem(w, http.StatusForbidden, readOnly)
		return
	}
	switch {
	case outboundPath.MatchString(path):
		if !g.limits.outbound.allow(ip) || !g.limits.allOutbound.allow("") {
			tooMany(w)
			return
		}
	case socketPath.MatchString(path):
		if !g.limits.sockets.open(ip) {
			tooMany(w)
			return
		}
		defer g.limits.sockets.close(ip)
	case streamPath.MatchString(path):
		select {
		case g.limits.streams <- struct{}{}:
			defer func() { <-g.limits.streams }()
		default:
			tooMany(w)
			return
		}
	}
	g.panel.ServeHTTP(w, g.asDemo(r))
}

// allowPost lets power actions and listed commands through.
func (g *guard) allowPost(w http.ResponseWriter, r *http.Request, ip string) bool {
	power, command := powerPath.MatchString(r.URL.Path), commandPath.MatchString(r.URL.Path)
	if !power && !command {
		problem(w, http.StatusForbidden, readOnly)
		return false
	}
	if !g.limits.writes.allow(ip) {
		tooMany(w)
		return false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
	if err != nil {
		problem(w, http.StatusRequestEntityTooLarge, "That request is too large.")
		return false
	}
	if command {
		var in struct {
			Command string `json:"command"`
		}
		if err := json.Unmarshal(body, &in); err != nil || !slices.Contains(commands, in.Command) {
			problem(w, http.StatusForbidden, "The demo answers only these commands: "+strings.Join(commands, ", ")+".")
			return false
		}
		// Send on what was checked, not what was received: decoders may
		// disagree about odd JSON such as repeated keys.
		if body, err = json.Marshal(in); err != nil {
			problem(w, http.StatusBadRequest, "That request could not be read.")
			return false
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	return true
}

// asDemo makes r a request from the demo account. The visitor's own
// credentials and address are dropped, so neither can reach the panel's
// session list or activity log, which every visitor can read.
func (g *guard) asDemo(r *http.Request) *http.Request {
	out := r.Clone(r.Context())
	for _, h := range []string{
		"Authorization", "Cookie", "Forwarded", "X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host", "X-Real-Ip",
		// Pages are edited on the way out (see withBanner), so always whole.
		"Range", "If-Range", "Accept-Encoding",
	} {
		out.Header.Del(h)
	}
	out.Header.Set("Cookie", "gp_session="+g.session)
	out.Header.Set("User-Agent", "GamePanel demo visitor")
	out.RemoteAddr = "127.0.0.1:1"
	return out
}

// visitor is the address limits are counted by. X-Forwarded-For is believed
// only from a trusted proxy, and only the entry that proxy added.
func (g *guard) visitor(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if peer != nil && slices.ContainsFunc(g.proxies, func(n *net.IPNet) bool { return n.Contains(peer) }) {
		all := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if ip := net.ParseIP(strings.TrimSpace(all[len(all)-1])); ip != nil {
			peer = ip
		}
	}
	if peer == nil {
		return host
	}
	if peer.To4() == nil { // one IPv6 customer has a whole /64
		return peer.Mask(net.CIDRMask(64, 128)).String()
	}
	return peer.String()
}

func problem(w http.ResponseWriter, status int, detail string) {
	b, _ := json.Marshal(map[string]any{"status": status, "title": http.StatusText(status), "detail": detail}) //nolint:errchkjson // strings and a number always encode
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func tooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	problem(w, http.StatusTooManyRequests, "The demo is getting too many requests. Try again in a minute.")
}

// window counts hits per key in the current minute.
type window struct {
	mu   sync.Mutex
	max  int
	at   int64
	hits map[string]int
}

func newWindow(limit int) *window { return &window{max: limit, hits: map[string]int{}} }

func (l *window) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if m := time.Now().Unix() / 60; m != l.at {
		l.at, l.hits = m, map[string]int{}
	}
	if l.hits[key] >= l.max {
		return false
	}
	l.hits[key]++
	return true
}

type connCounter struct {
	mu          sync.Mutex
	per         map[string]int
	total       int
	perMax, max int
}

func (c *connCounter) open(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.total >= c.max || c.per[key] >= c.perMax {
		return false
	}
	c.total++
	c.per[key]++
	return true
}

func (c *connCounter) close(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.total--
	c.per[key]--
	if c.per[key] <= 0 {
		delete(c.per, key)
	}
}

// withBanner adds a bar to every page of the web app that says this is a
// demo and links to site.
func withBanner(app http.Handler, site *url.URL) http.Handler {
	bar := `<div role="note" style="padding:6px 12px;text-align:center;` +
		`font:500 13px/1.5 system-ui,sans-serif;background:#1d4ed8;color:#fff">` +
		`Live demo: simulated servers, shared and read-only. Try starting one or typing <b>list</b> in a console. ` +
		`<a href="` + htmlEscape(site.String()) + `" style="color:#fff;text-decoration:underline">Install GamePanel</a></div>`
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := &pageWriter{ResponseWriter: w}
		app.ServeHTTP(p, r)
		if !p.page {
			return
		}
		b := bytes.Replace(p.buf.Bytes(), []byte("<body>"), []byte("<body>"+bar), 1)
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		w.WriteHeader(p.status)
		if r.Method != http.MethodHead {
			_, _ = w.Write(b)
		}
	})
}

var htmlEscape = strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;").Replace

// pageWriter holds back HTML so it can be edited, and passes the rest on.
type pageWriter struct {
	http.ResponseWriter
	buf    bytes.Buffer
	status int
	page   bool
}

func (p *pageWriter) WriteHeader(status int) {
	if p.status != 0 {
		return
	}
	p.status = status
	if p.page = strings.HasPrefix(p.Header().Get("Content-Type"), "text/html"); !p.page {
		p.ResponseWriter.WriteHeader(status)
	}
}

func (p *pageWriter) Write(b []byte) (int, error) {
	if p.status == 0 {
		p.WriteHeader(http.StatusOK)
	}
	if p.page {
		return p.buf.Write(b)
	}
	return p.ResponseWriter.Write(b)
}

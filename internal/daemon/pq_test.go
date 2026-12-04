package daemon

import (
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"

	"github.com/ZsombiiHUN/gamepanel/internal/daemon/runtime"
)

// The node's connection to the panel uses hybrid post-quantum key exchange
// (X25519 + ML-KEM-768), so recorded traffic cannot be decrypted later by a
// quantum computer. Go's defaults give this; the test fails if a curve list,
// a TLS config or a GODEBUG setting ever takes it away.
//
// Not parallel: it points http.DefaultClient, which the daemon dials with, at
// a transport that trusts the test certificate. Parallel tests wait until it
// has finished and restored it.
func TestPanelConnectionIsPostQuantum(t *testing.T) {
	curves := make(chan tls.CurveID, 1)
	panel := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case curves <- r.TLS.CurveID:
		default:
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		<-r.Context().Done()
	}))
	t.Cleanup(panel.Close)

	// Trust the test certificate and change nothing else: the curve
	// preferences stay those of http.DefaultTransport.
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: panel.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs}
	old := http.DefaultClient.Transport
	http.DefaultClient.Transport = tr
	t.Cleanup(func() { http.DefaultClient.Transport = old })

	d, err := New(Config{PanelURL: "wss" + strings.TrimPrefix(panel.URL, "https"), Token: "t", DataDir: t.TempDir()},
		runtime.NewFake(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go d.Run(ctx)
	select {
	case c := <-curves:
		if c != tls.X25519MLKEM768 {
			t.Fatalf("panel connection negotiated %v, want X25519MLKEM768", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the daemon never connected")
	}
}

// SFTP offers hybrid post-quantum key exchange (ML-KEM-768 + X25519): a client
// that accepts nothing else still gets in.
func TestSFTPKeyExchangeIsPostQuantum(t *testing.T) {
	t.Parallel()
	r := newSFTPRig(t, 0, nil)
	cfg := r.sshConfig(ownerUser, ownerKey)
	cfg.KeyExchanges = []string{ssh.KeyExchangeMLKEM768X25519}
	if _, err := r.sshDial(cfg); err != nil {
		t.Fatalf("an ML-KEM-only client was refused: %v", err)
	}

	// The check above means something only if a client can be refused.
	cfg.KeyExchanges = []string{ssh.InsecureKeyExchangeDH1SHA1}
	if _, err := r.sshDial(cfg); err == nil {
		t.Fatal("a client with no key exchange in common got in")
	}
}

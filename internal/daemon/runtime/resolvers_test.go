package runtime

import (
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFirewallRulesDNS(t *testing.T) {
	gcp, home := netip.MustParseAddr("169.254.169.254"), netip.MustParseAddr("192.168.1.1")
	rules := firewallRules(Isolation{BlockPrivate: true}, nil, []netip.Addr{gcp, home})
	for _, want := range []string{
		"-A GAMEPANEL-FORWARD -d 169.254.169.254/32 -p udp --dport 53 -j RETURN",
		"-A GAMEPANEL-FORWARD -d 169.254.169.254/32 -p tcp --dport 53 -j RETURN",
		"-A GAMEPANEL-FORWARD -d 192.168.1.1/32 -p udp --dport 53 -j RETURN",
		"-A GAMEPANEL-INPUT -d 192.168.1.1/32 -p udp --dport 53 -j ACCEPT",
	} {
		if !strings.Contains(rules, want+"\n") {
			t.Errorf("missing %q in\n%s", want, rules)
		}
	}
	// DNS passes before any drop; nothing else to those addresses does.
	lastDNS := strings.LastIndex(rules, "--dport 53 -j RETURN")
	for _, drop := range []string{"-d 169.254.0.0/16 -j DROP", "-d 192.168.0.0/16 -j DROP", "--ctstate DNAT -j DROP"} {
		if i := strings.Index(rules, drop); i < lastDNS {
			t.Errorf("%q comes before the DNS exceptions:\n%s", drop, rules)
		}
	}
	if i := strings.Index(rules, "-A GAMEPANEL-INPUT -j DROP"); i < strings.LastIndex(rules, "--dport 53 -j ACCEPT") {
		t.Errorf("the input drop comes before the DNS exception:\n%s", rules)
	}
	if strings.Contains(rules, "169.254.169.254/32 -j RETURN") || strings.Count(rules, "169.254.169.254") != 4 {
		t.Errorf("the metadata address is open beyond DNS:\n%s", rules)
	}
	if strings.Contains(firewallRules(Isolation{}, nil, nil), "--dport 53") {
		t.Error("DNS rules without resolvers")
	}
}

func TestHostResolvers(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := [3]string{resolvConf, resolvedConf, dockerDaemonJSON}
	t.Cleanup(func() { resolvConf, resolvedConf, dockerDaemonJSON = old[0], old[1], old[2] })
	dockerDaemonJSON = filepath.Join(dir, "missing.json")
	resolvedConf = write("resolved", "nameserver 10.0.0.2\nnameserver 2001:db8::1\n")
	got := func() []string {
		var s []string
		for _, a := range HostResolvers() {
			s = append(s, a.String())
		}
		return s
	}
	for _, tc := range []struct {
		name, conf string
		want       []string
	}{
		{"plain", "# comment\nsearch example.internal\nnameserver 169.254.169.254\nnameserver 1.1.1.1\noptions ndots:1\n", []string{"169.254.169.254", "1.1.1.1"}},
		{"systemd-resolved stub", "nameserver 127.0.0.53\noptions edns0\n", []string{"10.0.0.2"}},
		{"stub next to a real one", "nameserver 127.0.0.53\nnameserver 192.168.1.1\n", []string{"192.168.1.1"}},
		{"IPv6 only", "nameserver fe80::1%eth0\n", nil},
	} {
		resolvConf = write("resolv", tc.conf)
		if g := got(); !slices.Equal(g, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, g, tc.want)
		}
	}
	// daemon.json's dns wins, as it does for Docker.
	dockerDaemonJSON = write("daemon.json", `{"dns": ["10.1.2.3", "127.0.0.1", "bogus"], "log-driver": "local"}`)
	if g := got(); !slices.Equal(g, []string{"10.1.2.3"}) {
		t.Errorf("daemon.json: got %v", g)
	}
	resolvConf = filepath.Join(dir, "none")
	dockerDaemonJSON = filepath.Join(dir, "none.json")
	if g := got(); g != nil {
		t.Errorf("no files: got %v", g)
	}
}

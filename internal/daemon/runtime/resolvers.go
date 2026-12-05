package runtime

import (
	"bufio"
	"encoding/json"
	"net/netip"
	"os"
	"strings"
)

// Files HostResolvers reads; tests point them elsewhere.
var (
	resolvConf       = "/etc/resolv.conf"
	resolvedConf     = "/run/systemd/resolve/resolv.conf"
	dockerDaemonJSON = "/etc/docker/daemon.json"
)

// HostResolvers lists the IPv4 DNS servers Docker's embedded resolver
// forwards game servers' lookups to. It forwards them from the container's
// network namespace, so they pass the servers' firewall; when the node's
// resolver has a private or link-local address (169.254.169.254 on Google
// Cloud, the VPC resolver on AWS, a home router) the drop rules would
// otherwise swallow every lookup.
//
// Like Docker: the "dns" servers of daemon.json when set, else the
// nameservers of /etc/resolv.conf, and when that lists only loopback
// addresses (systemd-resolved's stub), the upstreams systemd-resolved uses.
// Loopback servers are left out: Docker queries them from the host itself.
func HostResolvers() []netip.Addr {
	if b, err := os.ReadFile(dockerDaemonJSON); err == nil {
		var cfg struct {
			DNS []string `json:"dns"`
		}
		if json.Unmarshal(b, &cfg) == nil && len(cfg.DNS) > 0 {
			var out []netip.Addr
			for _, s := range cfg.DNS {
				if a, err := netip.ParseAddr(s); err == nil && a.Is4() && !a.IsLoopback() {
					out = append(out, a)
				}
			}
			return out
		}
	}
	addrs, loopback := nameservers(resolvConf)
	if len(addrs) == 0 && loopback {
		addrs, _ = nameservers(resolvedConf)
	}
	return addrs
}

// nameservers reads the IPv4 nameservers of a resolv.conf file, without
// loopback ones; loopback reports whether there were any of those.
func nameservers(path string) (addrs []netip.Addr, loopback bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		a, err := netip.ParseAddr(fields[1])
		switch {
		case err != nil || !a.Is4():
		case a.IsLoopback():
			loopback = true
		default:
			addrs = append(addrs, a)
		}
	}
	return addrs, loopback
}

package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/ZsombiiHUN/gamepanel/eggs"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

const (
	adminEmail  = "demo@example.com"
	friendEmail = "alex@example.com"
)

type seeded struct {
	uuid    string
	running bool
}

type plan struct {
	name, kind string
	memoryMB   int64
	diskMB     int64
	running    bool
}

var plans = []plan{
	{"Survival SMP", "paper", 6144, 20480, true},
	{"Creative Plots", "paper", 4096, 20480, true},
	{"Modded Create", "fabric", 8192, 40960, true},
	{"Valheim Friends", "valheim", 4096, 10240, true},
	{"Terraria Hardmode", "terraria", 2048, 5120, true},
	{"Event Server", "paper", 4096, 10240, false},
}

// client calls the panel's API as the demo admin, without the guard.
type client struct{ base, session string }

func (c *client) send(ctx context.Context, method, path string, body, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", "gp_session="+c.session)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	reply, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, reply)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(reply, out)
}

func (d *Demo) post(ctx context.Context, path string, body, out any) error {
	return d.client.send(ctx, http.MethodPost, path, body, out)
}

// seed fills the panel through its own API, so the demo shows what a real
// panel would hold.
func (d *Demo) seed(ctx context.Context, nodeID int64) error {
	// Room for the servers, whatever machine the demo runs on.
	if _, err := d.store.DB.ExecContext(ctx, `UPDATE nodes SET memory_mb=?, disk_mb=? WHERE id=?`, 64<<10, 512<<10, nodeID); err != nil {
		return err
	}
	if _, err := d.store.CreateUser(ctx, friendEmail, randomPassword(), false); err != nil {
		return err
	}
	eggIDs, err := d.seedEggs(ctx)
	if err != nil {
		return err
	}
	for _, p := range plans {
		var srv struct {
			UUID string `json:"uuid"`
		}
		body := map[string]any{
			"name": p.name, "node_id": nodeID, "egg_id": eggIDs[p.kind], "memory_mb": p.memoryMB, "disk_mb": p.diskMB, "cpu_pct": 200,
			"port_limit": 2, "start_on_completion": p.running,
		}
		if titles[p.kind].minecraft {
			body["env"] = map[string]string{"EULA": "true"}
		}
		if err := d.post(ctx, "/api/servers", body, &srv); err != nil {
			return err
		}
		d.servers = append(d.servers, seeded{srv.UUID, p.running})
	}
	if err := waitFor(ctx, 30*time.Second, func() bool { return d.settled(ctx) }); err != nil {
		return fmt.Errorf("the servers did not start: %w", err)
	}
	if err := d.seedExtras(ctx, "/api/servers/"+d.servers[0].uuid); err != nil {
		return err
	}
	if err := d.seedHistory(ctx, time.Now()); err != nil {
		return err
	}
	return d.store.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(id),0) FROM audit_log`).Scan(&d.lastSeed)
}

// settled reports whether every server is installed and running, or not, as planned.
func (d *Demo) settled(ctx context.Context) bool {
	for _, s := range d.servers {
		var got struct {
			State string `json:"state"`
		}
		want := "offline"
		if s.running {
			want = "running"
		}
		if err := d.client.send(ctx, http.MethodGet, "/api/servers/"+s.uuid, nil, &got); err != nil || got.State != want {
			return false
		}
	}
	return true
}

// seedEggs imports GamePanel's own Paper and Fabric eggs and small ones for
// the other games, each marked with the title it plays.
func (d *Demo) seedEggs(ctx context.Context) (map[string]int64, error) {
	bundled, err := eggs.List()
	if err != nil {
		return nil, err
	}
	raw := map[string]map[string]any{}
	kinds := map[string]string{"minecraft/paper": "paper", "minecraft/fabric": "fabric"}
	for _, b := range bundled {
		kind, ok := kinds[b.ID]
		if !ok {
			continue
		}
		var egg map[string]any
		if err := json.Unmarshal(b.Raw, &egg); err != nil {
			return nil, err
		}
		// Kept as written: the first image is the default, and a Go map
		// would sort them.
		var images struct {
			List json.RawMessage `json:"docker_images"`
		}
		if err := json.Unmarshal(b.Raw, &images); err != nil {
			return nil, err
		}
		egg["docker_images"] = images.List
		raw[kind] = egg
	}
	for kind, e := range map[string]struct{ image, startup, done string }{
		"valheim":  {"ghcr.io/parkervcp/games:valheim", "./valheim_server.x86_64 -nographics -batchmode -port {{SERVER_PORT}}", "Game server connected"},
		"terraria": {"ghcr.io/parkervcp/yolks:debian", "./TerrariaServer.bin.x86_64 -config serverconfig.txt -port {{SERVER_PORT}}", "Server started"},
	} {
		raw[kind] = map[string]any{
			"name": titles[kind].name, "docker_images": map[string]string{"default": e.image}, "startup": e.startup,
			"config":  map[string]string{"stop": "stop", "startup": `{"done":"` + e.done + `"}`},
			"scripts": map[string]any{"installation": map[string]string{"script": "#!/bin/bash\nexit 0\n", "container": "debian:stable-slim", "entrypoint": "bash"}},
		}
	}
	ids := map[string]int64{}
	for _, kind := range []string{"paper", "fabric", "valheim", "terraria"} {
		egg := raw[kind]
		if egg == nil {
			return nil, fmt.Errorf("no egg for %s", kind)
		}
		vars, _ := egg["variables"].([]any)
		egg["variables"] = append(vars, map[string]any{
			"name": "Demo game", "env_variable": kindVar, "default_value": kind, "user_viewable": false, "user_editable": false, "rules": "required|string|max:20",
		})
		var got struct{ ID int64 }
		if err := d.post(ctx, "/api/eggs/import", egg, &got); err != nil {
			return nil, err
		}
		ids[kind] = got.ID
	}
	return ids, nil
}

// seedExtras gives the first server backups, schedules and a second user.
func (d *Demo) seedExtras(ctx context.Context, server string) error {
	type task map[string]any
	// Switched off: left on, they would pile up backups.
	for _, s := range []map[string]any{
		{"name": "Nightly backup", "cron": "0 4 * * *", "enabled": false, "tasks": []task{{"action": "command", "payload": "save-all"}, {"action": "backup", "offset_seconds": 10}}},
		{"name": "Restart before the evening", "cron": "0 16 * * *", "enabled": false, "only_when_online": true, "tasks": []task{{"action": "power", "payload": "restart"}}},
	} {
		if err := d.post(ctx, server+"/schedules", s, nil); err != nil {
			return err
		}
	}
	grant := map[string]any{"email": friendEmail, "permissions": []string{"console.read", "console.send", "power", "files.read"}}
	if err := d.post(ctx, server+"/users", grant, nil); err != nil {
		return err
	}
	for _, name := range []string{"Before the 1.21.11 update", "Weekly backup"} {
		if err := d.post(ctx, server+"/backups", map[string]string{"name": name}, nil); err != nil {
			return err
		}
		if err := waitFor(ctx, 20*time.Second, func() bool { return d.backupsDone(ctx, server) }); err != nil {
			return fmt.Errorf("backup %q did not finish: %w", name, err)
		}
	}
	return nil
}

func (d *Demo) backupsDone(ctx context.Context, server string) bool {
	var list []store.Backup
	if err := d.client.send(ctx, http.MethodGet, server+"/backups", nil, &list); err != nil {
		return false
	}
	for _, b := range list {
		if b.Status == store.BackupRunning {
			return false
		}
	}
	return len(list) > 0
}

// historySteps are how far apart made-up readings are, by age: as far as the
// points of the finest chart that reaches back that far (metricRanges in
// internal/panel/api). Every minute of a month would take a while to write.
var historySteps = []struct{ upTo, step time.Duration }{
	{time.Hour, time.Minute},
	{6 * time.Hour, 2 * time.Minute},
	{24 * time.Hour, 10 * time.Minute},
	{7 * 24 * time.Hour, time.Hour},
	{30 * 24 * time.Hour, 4 * time.Hour},
}

// seedHistory makes up 30 days of usage for the running servers.
func (d *Demo) seedHistory(ctx context.Context, now time.Time) error {
	var rows []store.MetricBucket
	for i, s := range d.servers {
		if !s.running {
			continue
		}
		p := plans[i]
		// The current minute is left to the daemon's own readings.
		at := now.Truncate(time.Minute).Add(-time.Minute)
		for _, h := range historySteps {
			for ; now.Sub(at) < h.upTo; at = at.Add(-h.step) {
				cpu, mem := usage(s.uuid, titles[p.kind].load, p.memoryMB, at)
				rows = append(rows, store.MetricBucket{Server: s.uuid, At: at.Unix(), CPUSum: cpu, CPUMax: cpu * 1.2, MemSum: mem, MemMax: mem, Disk: 1 << 20, Samples: 1})
			}
		}
	}
	if err := d.store.SaveMetrics(ctx, rows); err != nil {
		return err
	}
	return d.store.RollupMetrics(ctx, now) // as the panel keeps older readings
}

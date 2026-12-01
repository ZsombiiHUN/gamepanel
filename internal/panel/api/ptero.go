package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
	"github.com/ZsombiiHUN/gamepanel/internal/proto"
)

// A subset of Pterodactyl's client API (/api/client), in Pterodactyl's JSON
// shapes, so Discord bots, status pages and apps written for Pterodactyl
// work by changing the panel address and the key. Authentication is a
// GamePanel API key as the bearer token; every route goes through the same
// permission checks as the rest of the API.

type pteroObj struct {
	Object     string `json:"object"`
	Attributes any    `json:"attributes"`
}

func pteroJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	writeBody(w, v)
}

// pteroServer finds a server by Pterodactyl's identifier (the first 8
// characters of the uuid) or the full uuid, among those the caller can see.
func (a *App) pteroServer(ctx context.Context, id, perm string) (store.User, store.Server, error) {
	user, err := requireUser(ctx)
	if err != nil {
		return user, store.Server{}, err
	}
	uuid := id
	if len(id) == 8 {
		ss, err := a.Store.ListServers(ctx, user)
		if err != nil {
			return user, store.Server{}, huma.Error500InternalServerError("db error", err)
		}
		uuid = ""
		matches := 0
		for _, srv := range ss {
			if strings.HasPrefix(srv.UUID, strings.ToLower(id)) {
				uuid = srv.UUID
				matches++
			}
		}
		// Two servers sharing a prefix: refuse rather than guess (use the full uuid).
		if matches != 1 {
			return user, store.Server{}, huma.Error404NotFound("The requested resource could not be found on the server.")
		}
	}
	return a.authorizeP(ctx, uuid, perm)
}

func (a *App) pteroServerAttrs(ctx context.Context, user store.User, srv store.Server) (map[string]any, error) {
	ports, err := a.Store.ListPorts(ctx, srv.UUID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	allocs := []any{}
	for _, port := range ports {
		allocs = append(allocs, pteroObj{"allocation", map[string]any{"ip": "0.0.0.0", "ip_alias": nil, "port": port.Port, "notes": nullable(port.Notes), "is_default": port.Primary}})
	}
	nodeName := ""
	if node, err := a.Store.GetNode(ctx, srv.NodeID); err == nil {
		nodeName = node.Name
	}
	return map[string]any{
		"server_owner": srv.OwnerID == user.ID, "identifier": srv.UUID[:8], "uuid": srv.UUID, "internal_id": nil,
		"name": srv.Name, "node": nodeName, "description": srv.Description,
		"limits":         map[string]any{"memory": srv.MemoryMB, "swap": srv.SwapMB, "disk": srv.DiskMB, "io": srv.IOWeight, "cpu": srv.CPUPct, "threads": nullable(srv.CPUSet)},
		"feature_limits": map[string]any{"databases": srv.DatabaseLimit, "allocations": srv.PortLimit + 1, "backups": srv.BackupLimit},
		"is_suspended":   srv.Suspended, "is_installing": a.Hub.State(srv.UUID) == "installing",
		"relationships": map[string]any{"allocations": map[string]any{"object": "list", "data": allocs}},
	}, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// pteroState maps our states to Pterodactyl's (offline, starting, running, stopping).
func pteroState(st string) string {
	switch st {
	case "running", "starting", "stopping":
		return st
	}
	return "offline"
}

// pteroRoutes returns a function that registers a handler on mux whose
// errors are answered in Pterodactyl's format.
func pteroRoutes(mux *http.ServeMux) func(pattern string, fn func(w http.ResponseWriter, r *http.Request) error) {
	return func(pattern string, fn func(w http.ResponseWriter, r *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if err := fn(w, r); err != nil {
				pteroError(w, err)
			}
		})
	}
}

func (a *App) registerPtero(mux *http.ServeMux) {
	h := pteroRoutes(mux)

	h("GET /api/client/account", a.clientAccount)

	h("GET /api/client", a.clientListServers)

	h("GET /api/client/servers/{id}", a.clientGetServer)

	h("GET /api/client/servers/{id}/resources", a.clientResources)

	a.registerPteroControl(mux)
	a.registerPteroFiles(mux)
}

// clientAccount serves GET /api/client/account.
func (a *App) clientAccount(w http.ResponseWriter, r *http.Request) error {
	user, err := requireUser(r.Context())
	if err != nil {
		return err
	}
	pteroJSON(w, 200, pteroObj{"user", map[string]any{
		"id": user.ID, "admin": user.IsAdmin, "username": strings.Split(user.Email, "@")[0], "email": user.Email,
		"first_name": "", "last_name": "", "language": "en",
	}})
	return nil
}

// clientListServers serves GET /api/client.
func (a *App) clientListServers(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	user, err := requireUser(ctx)
	if err != nil {
		return err
	}
	ss, err := a.Store.ListServers(ctx, user)
	if err != nil {
		return huma.Error500InternalServerError("db error", err)
	}
	data := []any{}
	for _, srv := range ss {
		attrs, err := a.pteroServerAttrs(ctx, user, srv)
		if err != nil {
			return err
		}
		data = append(data, pteroObj{"server", attrs})
	}
	pteroJSON(w, 200, map[string]any{
		"object": "list", "data": data,
		"meta": map[string]any{"pagination": map[string]any{"total": len(data), "count": len(data), "per_page": max(len(data), 50), "current_page": 1, "total_pages": 1, "links": map[string]any{}}},
	})
	return nil
}

// clientGetServer serves GET /api/client/servers/{id}.
func (a *App) clientGetServer(w http.ResponseWriter, r *http.Request) error {
	user, srv, err := a.pteroServer(r.Context(), r.PathValue("id"), "")
	if err != nil {
		return err
	}
	attrs, err := a.pteroServerAttrs(r.Context(), user, srv)
	if err != nil {
		return err
	}
	pteroJSON(w, 200, pteroObj{"server", attrs})
	return nil
}

// clientResources serves GET /api/client/servers/{id}/resources.
func (a *App) clientResources(w http.ResponseWriter, r *http.Request) error {
	_, srv, err := a.pteroServer(r.Context(), r.PathValue("id"), PermConsoleRead)
	if err != nil {
		return err
	}
	st, _ := a.Hub.Stats(srv.UUID)
	pteroJSON(w, 200, pteroObj{"stats", map[string]any{
		"current_state": pteroState(a.Hub.State(srv.UUID)), "is_suspended": srv.Suspended,
		"resources": map[string]any{"memory_bytes": st.MemBytes, "cpu_absolute": st.CPUPct, "disk_bytes": st.DiskBytes, "network_rx_bytes": 0, "network_tx_bytes": 0, "uptime": 0},
	}})
	return nil
}

// registerPteroControl registers Pterodactyl-style power and console commands.
func (a *App) registerPteroControl(mux *http.ServeMux) {
	h := pteroRoutes(mux)
	h("POST /api/client/servers/{id}/power", a.clientPower)

	h("POST /api/client/servers/{id}/command", a.clientCommand)
}

// clientPower serves POST /api/client/servers/{id}/power.
func (a *App) clientPower(w http.ResponseWriter, r *http.Request) error {
	user, srv, err := a.pteroServer(r.Context(), r.PathValue("id"), PermPower)
	if err != nil {
		return err
	}
	var in struct {
		Signal string `json:"signal"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil {
		return huma.Error422UnprocessableEntity("The request body must be JSON.")
	}
	switch in.Signal {
	case "start", "stop", "restart", "kill":
	default:
		return huma.Error422UnprocessableEntity("The signal must be start, stop, restart or kill.")
	}
	if err := a.sendPower(r.Context(), user, srv, in.Signal); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// clientCommand serves POST /api/client/servers/{id}/command.
func (a *App) clientCommand(w http.ResponseWriter, r *http.Request) error {
	user, srv, err := a.pteroServer(r.Context(), r.PathValue("id"), PermConsoleSend)
	if err != nil {
		return err
	}
	var in struct {
		Command string `json:"command"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&in); err != nil {
		return huma.Error422UnprocessableEntity("The request body must be JSON.")
	}
	if in.Command == "" || len(in.Command) > 2048 || strings.ContainsAny(in.Command, "\r\n") {
		return huma.Error422UnprocessableEntity("The command must be one line.")
	}
	if _, err := a.Hub.Request(r.Context(), srv.NodeID, proto.ReqServerInput, proto.Input{UUID: srv.UUID, Line: in.Command}); err != nil {
		if proto.CodeOf(err) == proto.CodeConflict {
			// Pterodactyl says 502 when the server is not running.
			return huma.NewError(http.StatusBadGateway, "The server is not running.")
		}
		return nodeErr(err)
	}
	a.audit(r.Context(), user, "server.command", srv.UUID, truncate(in.Command, 200))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// registerPteroFiles registers Pterodactyl-style file and backup routes.
func (a *App) registerPteroFiles(mux *http.ServeMux) {
	h := pteroRoutes(mux)
	h("GET /api/client/servers/{id}/files/list", a.clientListFiles)

	h("GET /api/client/servers/{id}/files/contents", a.clientFileContents)

	h("POST /api/client/servers/{id}/files/write", a.clientWriteFile)

	h("GET /api/client/servers/{id}/backups", a.clientListBackups)
}

// clientListFiles serves GET /api/client/servers/{id}/files/list.
func (a *App) clientListFiles(w http.ResponseWriter, r *http.Request) error {
	_, srv, err := a.pteroServer(r.Context(), r.PathValue("id"), PermFilesRead)
	if err != nil {
		return err
	}
	dir := r.URL.Query().Get("directory")
	if dir == "" {
		dir = "/"
	}
	raw, err := a.Hub.Request(r.Context(), srv.NodeID, proto.ReqFilesList, proto.FileReq{UUID: srv.UUID, Path: dir})
	if err != nil {
		return nodeErr(err)
	}
	var list []proto.FileInfo
	if err := decodeReply(raw, &list); err != nil {
		return err
	}
	data := []any{}
	for _, f := range list {
		mod := time.Unix(f.ModUnix, 0).UTC().Format(time.RFC3339)
		data = append(data, pteroObj{"file_object", map[string]any{
			"name": f.Name, "mode": modeString(f.Mode, f.Dir), "mode_bits": modeBits(f.Mode),
			"size": f.Size, "is_file": !f.Dir, "is_symlink": f.Symlink, "mimetype": map[bool]string{true: "inode/directory", false: "application/octet-stream"}[f.Dir],
			"created_at": mod, "modified_at": mod,
		}})
	}
	pteroJSON(w, 200, map[string]any{"object": "list", "data": data})
	return nil
}

// clientFileContents serves GET /api/client/servers/{id}/files/contents.
func (a *App) clientFileContents(w http.ResponseWriter, r *http.Request) error {
	_, srv, err := a.pteroServer(r.Context(), r.PathValue("id"), PermFilesRead)
	if err != nil {
		return err
	}
	b, err := a.readSmall(r.Context(), srv.NodeID, srv.UUID, r.URL.Query().Get("file"))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// text/plain with nosniff (set for every response in api.go): never rendered as HTML.
	_, _ = w.Write(b) //nolint:gosec // G705: see above; a failed write means the client went away
	return nil
}

// clientWriteFile serves POST /api/client/servers/{id}/files/write.
func (a *App) clientWriteFile(w http.ResponseWriter, r *http.Request) error {
	user, srv, err := a.pteroServer(r.Context(), r.PathValue("id"), PermFilesWrite)
	if err != nil {
		return err
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 10<<20+1))
	if err != nil || len(body) > 10<<20 {
		return huma.Error422UnprocessableEntity("Files written this way can be at most 10 MB; use the upload endpoint for larger ones.")
	}
	p := r.URL.Query().Get("file")
	if p == "" {
		return huma.Error422UnprocessableEntity("Name the file.")
	}
	if err := a.writeSmall(r.Context(), srv.NodeID, srv.UUID, p, body); err != nil {
		return err
	}
	a.audit(r.Context(), user, "file.write", srv.UUID, p)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// clientListBackups serves GET /api/client/servers/{id}/backups.
func (a *App) clientListBackups(w http.ResponseWriter, r *http.Request) error {
	_, srv, err := a.pteroServer(r.Context(), r.PathValue("id"), PermBackupsRead)
	if err != nil {
		return err
	}
	bs, err := a.Store.ListBackups(r.Context(), srv.UUID)
	if err != nil {
		return huma.Error500InternalServerError("db error", err)
	}
	data := []any{}
	for _, backup := range bs {
		var done any
		if backup.CompletedAt > 0 {
			done = time.Unix(backup.CompletedAt, 0).UTC().Format(time.RFC3339)
		}
		data = append(data, pteroObj{"backup", map[string]any{
			"uuid": backup.UUID, "is_successful": backup.Status == store.BackupOK, "is_locked": backup.Locked, "name": backup.Name,
			"ignored_files": store.IgnoreList(backup.Ignore), "checksum": "sha256:" + backup.SHA256, "bytes": backup.Size,
			"created_at": time.Unix(backup.CreatedAt, 0).UTC().Format(time.RFC3339), "completed_at": done,
		}})
	}
	pteroJSON(w, 200, map[string]any{"object": "list", "data": data})
	return nil
}

// modeString is "-rw-r--r--" style, as Pterodactyl shows it.
func modeString(mode uint32, dir bool) string {
	b := []byte("-rwxrwxrwx")
	if dir {
		b[0] = 'd'
	}
	for i := range 9 {
		if mode&(1<<(8-i)) == 0 {
			b[i+1] = '-'
		}
	}
	return string(b)
}

func modeBits(mode uint32) string {
	const digits = "01234567"
	m := mode & 0o777
	return string([]byte{digits[m>>6&7], digits[m>>3&7], digits[m&7]})
}

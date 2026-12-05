package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/hub"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
	"github.com/ZsombiiHUN/gamepanel/internal/proto"
)

type serverView struct {
	store.Server
	State      string `json:"state" doc:"offline|starting|running|stopping|installing|install_failed|crashed|unknown"`
	NodeOnline bool   `json:"node_online"`
	EggName    string `json:"egg_name"`
	// Features are the egg's feature flags ("eula", "java_version", ...),
	// which turn on game-specific help in the UI.
	Features []string     `json:"features" nullable:"false"`
	NodeName string       `json:"node_name"`
	Stats    *proto.Stats `json:"stats,omitempty"`
	// Permissions are what the caller may do here; Owner is true for the
	// owner and admins, who can also manage who else has access.
	Permissions []string `json:"permissions" nullable:"false"`
	Owner       bool     `json:"owner"`
	// OwnerEmail is filled for admins viewing one server.
	OwnerEmail string `json:"owner_email,omitempty"`
}

// viewFor builds the server as the caller may see it. Only admins get the raw
// environment, which can hold values the egg hides from users (such as
// license keys); everyone else reads variables through GET .../startup,
// which applies the egg's visibility settings.
func (a *App) viewFor(ctx context.Context, user store.User, srv store.Server) serverView {
	perms, owner, _ := a.access(ctx, user, srv)
	return a.viewWith(srv, perms, owner, user.IsAdmin)
}

func (a *App) viewWith(srv store.Server, perms []string, owner, admin bool) serverView {
	view := a.view(srv)
	view.Permissions, view.Owner = perms, owner
	if !admin {
		view.Env = map[string]string{}
		view.ExternalID = "" // the shop's business
	}
	return view
}

// label fills the egg and node names, which the UI searches and shows.
func (a *App) label(ctx context.Context, vs ...*serverView) {
	eggs, nodes, err := a.Store.Labels(ctx)
	if err != nil {
		return
	}
	feats, err := a.Store.EggFeatures(ctx)
	if err != nil {
		a.Log.WarnContext(ctx, "could not load egg features", "err", err)
	}
	for _, view := range vs {
		view.EggName, view.NodeName = eggs[view.EggID], nodes[view.NodeID]
		if f, ok := feats[view.EggID]; ok {
			view.Features = f
		}
	}
}

func (a *App) view(srv store.Server) serverView {
	view := serverView{Server: srv, State: a.Hub.State(srv.UUID), NodeOnline: a.Hub.Online(srv.NodeID), Features: []string{}}
	if st, ok := a.Hub.Stats(srv.UUID); ok {
		view.Stats = &st
	}
	return view
}

type uuidIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
}
type deleteServerIn struct {
	UUID  string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Force bool   `query:"force" doc:"delete even though the server's node is offline"`
}
type (
	serverOut       struct{ Body serverView }
	serverCreateOut struct {
		Status int
		Body   serverView
	}
)

type listServersIn struct {
	ExternalID string `query:"external_id" maxLength:"191" doc:"only the server with this external id (admin)"`
}
type (
	serverListOut  struct{ Body []serverView }
	serverCreateIn struct {
		Body struct {
			Name        string  `json:"name" minLength:"1" maxLength:"64"`
			OwnerID     int64   `json:"owner_id,omitempty" doc:"Defaults to you."`
			NodeID      int64   `json:"node_id,omitempty" doc:"0 = the panel picks an online node with room, from node_ids if given"`
			NodeIDs     []int64 `json:"node_ids,omitempty" maxItems:"100" doc:"nodes the panel may pick from when node_id is 0 (default: all)"`
			LocationIDs []int64 `json:"location_ids,omitempty" maxItems:"100" doc:"when node_id is 0, pick only nodes in these locations (and in node_ids, if given)"`
			// ExternalID is the shop's id for this server. A create whose
			// external_id is already used returns that server (200) instead of
			// making another, so a shop can safely retry.
			ExternalID        string `json:"external_id,omitempty" maxLength:"191" doc:"your own id for the server, unique; a retried create with the same one returns the existing server with 200"`
			StartOnCompletion bool   `json:"start_on_completion,omitempty" doc:"start the server once it is installed"`
			EggID             int64  `json:"egg_id"`
			MemoryMB          int64  `json:"memory_mb" minimum:"64" maximum:"1048576"`
			CPUPct            int64  `json:"cpu_pct,omitempty" minimum:"0" maximum:"6400" doc:"100 = one core, 0 = unlimited"`
			// More limits, all optional. See PUT /servers/{uuid}/limits.
			SwapMB        int64             `json:"swap_mb,omitempty" minimum:"-1" maximum:"1048576" doc:"0 = none, -1 = unlimited"`
			CPUSet        string            `json:"cpuset,omitempty" maxLength:"64"`
			PidsLimit     int64             `json:"pids_limit,omitempty" minimum:"16" maximum:"65536" doc:"default 1024"`
			IOWeight      int64             `json:"io_weight,omitempty" minimum:"0" maximum:"1000" doc:"0 = default, else 10-1000"`
			DiskMB        int64             `json:"disk_mb,omitempty" minimum:"0" doc:"0 = unlimited"`
			BackupLimit   int64             `json:"backup_limit,omitempty" minimum:"1" maximum:"100" doc:"default 20"`
			PortLimit     int64             `json:"port_limit,omitempty" minimum:"0" maximum:"100" doc:"ports the owner may add beyond the primary one"`
			DatabaseLimit int64             `json:"database_limit,omitempty" minimum:"0" maximum:"100" doc:"databases the owner may create"`
			BandwidthMbit int64             `json:"bandwidth_mbit,omitempty" minimum:"0" maximum:"100000" doc:"network limit each way in Mbit/s, 0 = unlimited"`
			Port          int               `json:"port,omitempty" doc:"Leave 0 to auto-allocate."`
			Env           map[string]string `json:"env,omitempty"`
		}
	}
)

type powerIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Body struct {
		Action string `json:"action" enum:"start,stop,restart,kill"`
	}
}
type limitsIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Body store.Limits
}
type commandIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Body struct {
		Command string `json:"command" minLength:"1" maxLength:"2048"`
	}
}
type filePathIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Path string `query:"path" default:"/" maxLength:"4096"`
}
type (
	fileListOut    struct{ Body []proto.FileInfo }
	fileContentOut struct {
		Body struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
	}
)

type fileWriteIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Body struct {
		Path    string `json:"path" minLength:"1" maxLength:"4096"`
		Content string `json:"content" maxLength:"10485760"`
	}
}

func (a *App) registerServers(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "listServers",
		Method:      "GET",
		Path:        "/servers",
		Summary:     "List servers you can access",
	}, a.listServers)

	a.registerServerCreate(api)
}

// listServers serves GET /servers.
func (a *App) listServers(ctx context.Context, in *listServersIn) (*serverListOut, error) {
	user, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	if in.ExternalID != "" {
		if !user.IsAdmin {
			return nil, huma.Error403Forbidden("admin only")
		}
		out := &serverListOut{Body: []serverView{}}
		srv, err := a.Store.ServerByExternalID(ctx, in.ExternalID)
		if errors.Is(err, store.ErrNotFound) {
			return out, nil
		} else if err != nil {
			return nil, huma.Error500InternalServerError("db error", err)
		}
		view := a.viewWith(srv, allPermissions(), true, true)
		a.label(ctx, &view)
		out.Body = append(out.Body, view)
		return out, nil
	}
	ss, err := a.Store.ListServers(ctx, user)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	// One query for every server shared with the caller, not one per server.
	shared, err := a.Store.SubuserServers(ctx, user.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	out := &serverListOut{Body: []serverView{}}
	for _, srv := range ss {
		switch {
		case user.IsAdmin:
			out.Body = append(out.Body, a.viewWith(srv, allPermissions(), true, true))
		case srv.Suspended: // only admins may use it
			out.Body = append(out.Body, a.viewWith(srv, []string{}, srv.OwnerID == user.ID, false))
		case srv.OwnerID == user.ID:
			out.Body = append(out.Body, a.viewWith(srv, allPermissions(), true, false))
		default:
			out.Body = append(out.Body, a.viewWith(srv, shared[srv.UUID], false, false))
		}
	}
	ptrs := make([]*serverView, len(out.Body))
	for i := range out.Body {
		ptrs[i] = &out.Body[i]
	}
	a.label(ctx, ptrs...)
	return out, nil
}

// registerServerCreate registers creating a server.
func (a *App) registerServerCreate(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "createServer",
		Method:        "POST",
		Path:          "/servers",
		Summary:       "Create a server",
		DefaultStatus: 201,
	}, a.handleCreateServer)

	huma.Register(api, huma.Operation{
		OperationID: "getServer",
		Method:      "GET",
		Path:        "/servers/{uuid}",
		Summary:     "Get a server",
	}, a.getServer)

	a.registerServerAdmin(api)
	a.registerServerControl(api)
	a.registerServerFiles(api)
}

// handleCreateServer serves POST /servers.
func (a *App) handleCreateServer(ctx context.Context, in *serverCreateIn) (*serverCreateOut, error) {
	user, err := requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	body := in.Body
	body.ExternalID = strings.TrimSpace(body.ExternalID)
	// A retry of a create that went through: hand back the first one.
	if out, err := a.existingCreate(ctx, user, body.ExternalID); out != nil || err != nil {
		return out, err
	}
	name, err := serverName(body.Name)
	if err != nil {
		return nil, err
	}
	if body.OwnerID == 0 {
		body.OwnerID = user.ID
	}
	if _, err := a.Store.GetUser(ctx, body.OwnerID); errors.Is(err, store.ErrNotFound) {
		return nil, huma.Error422UnprocessableEntity("there is no account with that owner id")
	} else if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	egg, err := a.Store.GetEgg(ctx, body.EggID)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity("unknown egg")
	}
	if err := checkCreateEnv(egg, body.Env); err != nil {
		return nil, err
	}
	candidates := body.NodeIDs
	if len(body.LocationIDs) > 0 && body.NodeID == 0 {
		in, err := a.nodesIn(ctx, body.LocationIDs)
		if err != nil {
			return nil, err
		}
		if len(candidates) > 0 {
			in = slices.DeleteFunc(in, func(id int64) bool { return !slices.Contains(candidates, id) })
		}
		if len(in) == 0 {
			return nil, huma.Error422UnprocessableEntity("no node is in those locations")
		}
		candidates = in
	}
	srv, err := a.createServer(ctx, user, newServer{
		Server: store.Server{
			UUID: newUUID(), Name: name, OwnerID: body.OwnerID, NodeID: body.NodeID, EggID: body.EggID,
			Port: body.Port, Env: body.Env, ExternalID: body.ExternalID,
			Limits: store.Limits{
				MemoryMB: body.MemoryMB, SwapMB: body.SwapMB, CPUPct: body.CPUPct, CPUSet: body.CPUSet,
				PidsLimit: body.PidsLimit, IOWeight: body.IOWeight, DiskMB: body.DiskMB, BackupLimit: body.BackupLimit, PortLimit: body.PortLimit, DatabaseLimit: body.DatabaseLimit, BandwidthMbit: body.BandwidthMbit,
			},
		},
		Candidates: candidates,
		Start:      body.StartOnCompletion,
	})
	if errors.Is(err, store.ErrExternalIDTaken) {
		// The same create, sent twice at once: the other one won.
		if out, err := a.existingCreate(ctx, user, body.ExternalID); out != nil || err != nil {
			return out, err
		}
		return nil, userErr(http.StatusConflict, err)
	}
	if err != nil {
		return nil, err
	}
	view := a.viewFor(ctx, user, srv)
	a.label(ctx, &view)
	return &serverCreateOut{Status: http.StatusCreated, Body: view}, nil
}

// getServer serves GET /servers/{uuid}.
func (a *App) getServer(ctx context.Context, in *uuidIn) (*serverOut, error) {
	user, srv, err := a.authorize(ctx, in.UUID)
	if err != nil {
		return nil, err
	}
	view := a.viewFor(ctx, user, srv)
	a.label(ctx, &view)
	if user.IsAdmin {
		if o, err := a.Store.GetUser(ctx, srv.OwnerID); err == nil {
			view.OwnerEmail = o.Email
		}
	}
	return &serverOut{Body: view}, nil
}

// registerServerAdmin registers deleting, resizing and reinstalling servers.
func (a *App) registerServerAdmin(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "deleteServer",
		Method:        "DELETE",
		Path:          "/servers/{uuid}",
		Summary:       "Delete a server and its data",
		DefaultStatus: 204,
		Description: "The node deletes the container and files first. With `force`, a server whose node is offline is deleted from the panel at once, " +
			"and the node removes the rest when it next connects.",
	}, a.handleDeleteServer)

	huma.Register(api, huma.Operation{
		OperationID:   "setLimits",
		Method:        "PUT",
		Path:          "/servers/{uuid}/limits",
		Summary:       "Change a server's resource limits (admin; a running server applies them at its next start)",
		DefaultStatus: 204,
	}, a.handleSetLimits)

	huma.Register(api, huma.Operation{
		OperationID:   "reinstall",
		Method:        "POST",
		Path:          "/servers/{uuid}/reinstall",
		Summary:       "Re-run the egg install script (server must be offline)",
		DefaultStatus: 202,
	}, a.reinstall)
}

// handleDeleteServer serves DELETE /servers/{uuid}.
func (a *App) handleDeleteServer(ctx context.Context, in *deleteServerIn) (*struct{}, error) {
	user, err := requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	srv, err := a.Store.GetServer(ctx, in.UUID)
	if err != nil {
		return nil, huma.Error404NotFound("server not found")
	}
	return nil, a.deleteServer(ctx, user, srv, in.Force)
}

// handleSetLimits serves PUT /servers/{uuid}/limits.
func (a *App) handleSetLimits(ctx context.Context, in *limitsIn) (*struct{}, error) {
	user, err := requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	srv, err := a.Store.GetServer(ctx, in.UUID)
	if err != nil {
		return nil, huma.Error404NotFound("server not found")
	}
	return nil, a.setLimits(ctx, user, srv, in.Body)
}

// reinstall serves POST /servers/{uuid}/reinstall.
func (a *App) reinstall(ctx context.Context, in *uuidIn) (*struct{}, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermReinstall)
	if err != nil {
		return nil, err
	}
	if _, err := a.Hub.Request(ctx, srv.NodeID, proto.ReqServerReinstall, proto.UUIDOnly{UUID: srv.UUID}); err != nil {
		return nil, nodeErr(err)
	}
	a.audit(ctx, user, "server.reinstall", srv.UUID, srv.Name)
	return nil, nil
}

// registerServerControl registers power actions and console commands.
func (a *App) registerServerControl(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "power",
		Method:        "POST",
		Path:          "/servers/{uuid}/power",
		Summary:       "Start, stop, restart or kill",
		DefaultStatus: 202,
	}, a.power)

	huma.Register(api, huma.Operation{
		OperationID:   "sendCommand",
		Method:        "POST",
		Path:          "/servers/{uuid}/command",
		Summary:       "Send a console command",
		DefaultStatus: 204,
	}, a.sendCommand)
}

// power serves POST /servers/{uuid}/power.
func (a *App) power(ctx context.Context, in *powerIn) (*struct{}, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermPower)
	if err != nil {
		return nil, err
	}
	return nil, a.sendPower(ctx, user, srv, in.Body.Action)
}

// sendCommand serves POST /servers/{uuid}/command.
func (a *App) sendCommand(ctx context.Context, in *commandIn) (*struct{}, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermConsoleSend)
	if err != nil {
		return nil, err
	}
	if strings.ContainsAny(in.Body.Command, "\r\n") {
		return nil, huma.Error422UnprocessableEntity("command must be a single line")
	}
	if _, err = a.Hub.Request(ctx, srv.NodeID, proto.ReqServerInput, proto.Input{UUID: srv.UUID, Line: in.Body.Command}); err != nil {
		return nil, nodeErr(err)
	}
	a.audit(ctx, user, "server.command", srv.UUID, truncate(in.Body.Command, 200))
	return nil, nil
}

// registerServerFiles registers the basic file routes (list, read, write, delete).
func (a *App) registerServerFiles(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "listFiles",
		Method:      "GET",
		Path:        "/servers/{uuid}/files",
		Summary:     "List a directory",
	}, a.listFiles)

	huma.Register(api, huma.Operation{
		OperationID: "readFile",
		Method:      "GET",
		Path:        "/servers/{uuid}/files/content",
		Summary:     "Read a text file",
	}, a.readFile)

	huma.Register(api, huma.Operation{
		OperationID:   "writeFile",
		Method:        "PUT",
		Path:          "/servers/{uuid}/files/content",
		Summary:       "Write a text file",
		DefaultStatus: 204,
		MaxBodyBytes:  12 << 20,
	}, a.writeFile)

	huma.Register(api, huma.Operation{
		OperationID:   "deleteFile",
		Method:        "DELETE",
		Path:          "/servers/{uuid}/files",
		Summary:       "Delete a file or directory",
		DefaultStatus: 204,
	}, a.deleteFile)
}

// listFiles serves GET /servers/{uuid}/files.
func (a *App) listFiles(ctx context.Context, in *filePathIn) (*fileListOut, error) {
	_, srv, err := a.authorizeP(ctx, in.UUID, PermFilesRead)
	if err != nil {
		return nil, err
	}
	raw, err := a.Hub.Request(ctx, srv.NodeID, proto.ReqFilesList, proto.FileReq{UUID: srv.UUID, Path: in.Path})
	if err != nil {
		return nil, nodeErr(err)
	}
	out := &fileListOut{}
	if err := decodeReply(raw, &out.Body); err != nil {
		return nil, err
	}
	if out.Body == nil {
		out.Body = []proto.FileInfo{}
	}
	return out, nil
}

// readFile serves GET /servers/{uuid}/files/content.
func (a *App) readFile(ctx context.Context, in *filePathIn) (*fileContentOut, error) {
	_, srv, err := a.authorizeP(ctx, in.UUID, PermFilesRead)
	if err != nil {
		return nil, err
	}
	b, err := a.readSmall(ctx, srv.NodeID, srv.UUID, in.Path)
	if err != nil {
		return nil, err
	}
	out := &fileContentOut{}
	out.Body.Path, out.Body.Content = in.Path, string(b)
	return out, nil
}

// writeFile serves PUT /servers/{uuid}/files/content.
func (a *App) writeFile(ctx context.Context, in *fileWriteIn) (*struct{}, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermFilesWrite)
	if err != nil {
		return nil, err
	}
	if len(in.Body.Content) > maxEditBytes {
		return nil, huma.Error422UnprocessableEntity("Files saved in the editor can be at most 10 MB; upload larger ones.")
	}
	if err := a.writeSmall(ctx, srv.NodeID, srv.UUID, in.Body.Path, []byte(in.Body.Content)); err != nil {
		return nil, err
	}
	a.audit(ctx, user, "file.write", srv.UUID, fmt.Sprintf("%s (%d bytes)", in.Body.Path, len(in.Body.Content)))
	return nil, nil
}

// deleteFile serves DELETE /servers/{uuid}/files.
func (a *App) deleteFile(ctx context.Context, in *filePathIn) (*struct{}, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermFilesWrite)
	if err != nil {
		return nil, err
	}
	if _, err = a.Hub.Request(ctx, srv.NodeID, proto.ReqFilesDelete, proto.FileReq{UUID: srv.UUID, Path: in.Path}); err != nil {
		return nil, nodeErr(err)
	}
	a.audit(ctx, user, "file.delete", srv.UUID, in.Path)
	return nil, nil
}

// truncate shortens s to at most n bytes for log details.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

type renameIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Body struct {
		Name        string `json:"name" minLength:"1" maxLength:"64"`
		Description string `json:"description,omitempty" maxLength:"500"`
	}
}
type ownerIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Body struct {
		Email string `json:"email" format:"email" maxLength:"254"`
	}
}

func (a *App) registerServerDetails(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "renameServer",
		Method:      "PUT",
		Path:        "/servers/{uuid}/details",
		Summary:     "Rename a server and set its description",
	}, a.renameServer)

	huma.Register(api, huma.Operation{
		OperationID: "setServerOwner",
		Method:      "PUT",
		Path:        "/servers/{uuid}/owner",
		Summary:     "Hand a server to another account (admin)",
		Description: "The previous owner loses access unless an admin adds them back as a subuser.",
	}, a.setServerOwner)
}

// renameServer serves PUT /servers/{uuid}/details.
func (a *App) renameServer(ctx context.Context, in *renameIn) (*serverOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermRename)
	if err != nil {
		return nil, err
	}
	name, err := serverName(in.Body.Name)
	if err != nil {
		return nil, err
	}
	if err := a.Store.RenameServer(ctx, srv.UUID, name, strings.TrimSpace(in.Body.Description)); err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	if name != srv.Name {
		a.audit(ctx, user, "server.rename", srv.UUID, srv.Name+" -> "+name)
	}
	if srv, err = a.Store.GetServer(ctx, srv.UUID); err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	view := a.viewFor(ctx, user, srv)
	a.label(ctx, &view)
	return &serverOut{Body: view}, nil
}

// setServerOwner serves PUT /servers/{uuid}/owner.
func (a *App) setServerOwner(ctx context.Context, in *ownerIn) (*serverOut, error) {
	user, err := requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	srv, err := a.Store.GetServer(ctx, in.UUID)
	if err != nil {
		return nil, huma.Error404NotFound("server not found")
	}
	owner, err := a.Store.SetOwner(ctx, srv.UUID, in.Body.Email)
	if err != nil {
		return nil, userErr(http.StatusUnprocessableEntity, err)
	}
	a.audit(ctx, user, "server.owner", srv.UUID, owner.Email)
	if srv, err = a.Store.GetServer(ctx, srv.UUID); err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	view := a.viewFor(ctx, user, srv)
	a.label(ctx, &view)
	return &serverOut{Body: view}, nil
}

// Power actions wait this long for the node's answer. Most refusals (busy,
// suspended, out of disk) come back at once and are returned to the caller;
// a graceful stop can take far longer, so after this the reply goes out and
// the outcome arrives as state events, or as a console line if it fails.
var powerGrace = 2 * time.Second

// powerTimeout bounds the node's work on one power action. A restart may stop
// the server gracefully, then rebuild its container and pull an image.
const powerTimeout = 15 * time.Minute

// sendPower checks that a power action can be sent now, sends it, and returns
// the node's answer if it comes within powerGrace. What can be known up front
// is refused here, so an API caller learns of it.
func (a *App) sendPower(ctx context.Context, user store.User, srv store.Server, action string) error {
	if !a.Hub.Online(srv.NodeID) {
		return huma.Error503ServiceUnavailable("the node is offline")
	}
	starts := action == "start" || action == "restart"
	switch st := a.Hub.State(srv.UUID); {
	case st == "installing":
		return huma.Error409Conflict("the server is still installing; try again once it is done")
	case st == "install_failed" && starts:
		return huma.Error409Conflict("the install failed; reinstall the server before starting it")
	}
	if srv.Suspended && starts {
		return huma.Error409Conflict("this server is suspended; unsuspend it first")
	}
	a.audit(ctx, user, "server.power", srv.UUID, action)
	res := make(chan error, 1)
	go func() {
		// The action finishes even if the caller stops waiting (see powerGrace).
		opCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), powerTimeout)
		defer cancel()
		_, err := a.Hub.Request(opCtx, srv.NodeID, proto.ReqServerPower, proto.Power{UUID: srv.UUID, Action: action})
		res <- err
	}()
	t := time.NewTimer(powerGrace)
	defer t.Stop()
	select {
	case err := <-res:
		return nodeErr(err)
	case <-t.C:
	case <-ctx.Done():
	}
	go func() {
		if err := <-res; err != nil {
			a.Log.Warn("power failed", "server", srv.UUID, "action", action, "err", err)
			a.Hub.Notice(srv.UUID, powerFailure(action, err))
		}
	}()
	return nil
}

// powerFailure is the console line telling the user why a power action
// failed. Coded node errors are written for users and shown as they are;
// anything else could leak internals and gets a generic reason, as in nodeErr.
func powerFailure(action string, err error) string {
	reason := "the node could not complete the request"
	switch {
	case errors.Is(err, hub.ErrNodeOffline):
		reason = "the node is offline"
	case errors.Is(err, hub.ErrTimeout):
		reason = "the node did not reply in time"
	case proto.CodeOf(err) != "":
		reason = err.Error()
	}
	return fmt.Sprintf("\x1b[31m[gamepanel] %s failed: %s\x1b[0m", action, reason)
}

// serverName trims a server name and refuses one that is empty, spans lines,
// holds control or text-direction characters, or has nothing visible in it.
// Control and direction characters can make one server's name read like
// another's in lists and in the activity log; a name of only zero-width or
// blank characters shows as an empty card nobody can tell apart.
func serverName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || strings.ContainsAny(name, "\r\n\t") {
		return "", huma.Error422UnprocessableEntity("give the server a name on one line")
	}
	seen := false
	for _, r := range name {
		if unicode.IsControl(r) || isBidiControl(r) {
			return "", huma.Error422UnprocessableEntity("the name has a control or text-direction character; use plain text")
		}
		seen = seen || isVisible(r)
	}
	if !seen {
		return "", huma.Error422UnprocessableEntity("the name has no visible characters; use letters, numbers or symbols")
	}
	return name, nil
}

// isVisible reports whether r draws something on its own: a letter, number,
// punctuation mark or symbol. Spaces, zero-width and other format characters,
// and combining marks with nothing to sit on do not, nor do the letters that
// fonts draw blank (Hangul fillers, the blank Braille pattern).
func isVisible(r rune) bool {
	switch r {
	case '\u115f', '\u1160', '\u3164', '\uffa0', '\u2800':
		return false
	}
	return unicode.In(r, unicode.L, unicode.N, unicode.P, unicode.S)
}

// isBidiControl reports the invisible characters that change text direction.
func isBidiControl(r rune) bool {
	return r == '\u061c' || r == '\u200e' || r == '\u200f' || (r >= '\u202a' && r <= '\u202e') || (r >= '\u2066' && r <= '\u2069')
}

// checkCreateEnv checks the variables given for a new server the way the
// Startup tab checks a change: each must be one of the egg's variables, and
// every variable's value, the one given or else the egg's default, must pass
// the egg's rules. Without this an empty required variable would only show up
// as a failed install.
func checkCreateEnv(egg store.Egg, given map[string]string) error {
	byEnv := map[string]bool{}
	for _, eggVar := range egg.Variables {
		byEnv[eggVar.Env] = true
	}
	keys := make([]string, 0, len(given))
	for k := range given {
		keys = append(keys, k)
	}
	sort.Strings(keys) // errors come out in a stable order
	for _, k := range keys {
		if !byEnv[k] {
			return huma.Error422UnprocessableEntity("this egg has no variable " + truncate(k, 64))
		}
	}
	for _, eggVar := range egg.Variables {
		val, ok := given[eggVar.Env]
		if !ok {
			val = eggVar.Default
		}
		if err := store.ValidateVar(eggVar, val); err != nil {
			return userErr(http.StatusUnprocessableEntity, err)
		}
	}
	return nil
}

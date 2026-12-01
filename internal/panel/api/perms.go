package api

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

// Per-server permissions. Owners and admins hold all of them; subusers hold
// the subset they were granted.
const (
	PermConsoleRead     = "console.read"
	PermConsoleSend     = "console.send"
	PermPower           = "power"
	PermFilesRead       = "files.read"
	PermFilesWrite      = "files.write"
	PermBackupsRead     = "backups.read"
	PermBackupsCreate   = "backups.create"
	PermBackupsRestore  = "backups.restore"
	PermBackupsDelete   = "backups.delete"
	PermBackupsDownload = "backups.download"
	PermSchedulesManage = "schedules.manage"
	PermReinstall       = "settings.reinstall"
	PermRename          = "settings.rename"
	PermActivityRead    = "activity.read"
	PermStartupRead     = "startup.read"
	PermStartupUpdate   = "startup.update"
	PermStartupImage    = "startup.docker-image"
	PermNetworkRead     = "network.read"
	PermNetworkManage   = "network.manage"
	PermDatabasesRead   = "databases.read"
	PermDatabasesManage = "databases.manage"
)

// access resolves what the caller may do on a server. Owners and admins hold
// every permission; subusers only what they were granted. ok is false when
// the caller has no relationship with the server at all. On a suspended
// server only admins may do anything: everyone else keeps seeing it, with no
// permissions, which also closes open consoles and SFTP sessions at their
// next check.
func (a *App) access(ctx context.Context, user store.User, srv store.Server) (perms []string, full, ok bool) {
	if user.IsAdmin {
		return allPermissions(), true, true
	}
	if srv.OwnerID == user.ID {
		perms, full, ok = allPermissions(), true, true
	} else {
		perms, ok = a.Store.SubuserPermissions(ctx, srv.UUID, user.ID)
	}
	if srv.Suspended {
		perms = []string{}
	}
	return perms, full, ok
}

func allPermissions() []string {
	all := make([]string, len(store.AllPermissions))
	for i, p := range store.AllPermissions {
		all[i] = p.ID
	}
	return all
}

func has(perms []string, p string) bool {
	for _, x := range perms {
		if x == p {
			return true
		}
	}
	return false
}

// authorizeP loads the server and checks the caller holds perm ("" = any
// access). Strangers get the same 404 as a missing server so UUIDs cannot be
// probed; members lacking the permission get 403.
func (a *App) authorizeP(ctx context.Context, uuid, perm string) (store.User, store.Server, error) {
	user, err := requireUser(ctx)
	if err != nil {
		return user, store.Server{}, err
	}
	srv, err := a.Store.GetServer(ctx, uuid)
	if err != nil {
		return user, srv, huma.Error404NotFound("server not found")
	}
	perms, _, ok := a.access(ctx, user, srv)
	if !ok {
		return user, srv, huma.Error404NotFound("server not found")
	}
	if perm != "" && srv.Suspended && !user.IsAdmin {
		return user, srv, huma.Error403Forbidden("this server is suspended; contact your host")
	}
	if perm != "" && !has(perms, perm) {
		return user, srv, huma.Error403Forbidden("you do not have permission to do that (" + perm + ")")
	}
	return user, srv, nil
}

// authorizeOwner is for actions that are never delegated: managing who has
// access. Only the owner and admins pass.
func (a *App) authorizeOwner(ctx context.Context, uuid string) (store.User, store.Server, error) {
	user, srv, err := a.authorizeP(ctx, uuid, "")
	if err != nil {
		return user, srv, err
	}
	if !user.IsAdmin && srv.OwnerID != user.ID {
		return user, srv, huma.Error403Forbidden("only the owner can do that")
	}
	return user, srv, nil
}

// authorize grants any access to the server (read-only views such as status).
func (a *App) authorize(ctx context.Context, uuid string) (store.User, store.Server, error) {
	return a.authorizeP(ctx, uuid, "")
}

// taskPerm is the permission a scheduled task needs: a schedule must never be
// a way to do what its author could not do directly.
func taskPerm(action string) string {
	switch action {
	case store.ActionCommand:
		return PermConsoleSend
	case store.ActionPower:
		return PermPower
	default:
		return PermBackupsCreate
	}
}

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
	"github.com/ZsombiiHUN/gamepanel/internal/proto"
)

type backupIn struct {
	UUID   string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Backup string `path:"backup" pattern:"^[0-9a-f-]{36}$"`
}
type backupCreateIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Body struct {
		Name   string `json:"name,omitempty" maxLength:"64"`
		Ignore string `json:"ignore,omitempty" maxLength:"2000" doc:"patterns to leave out, one per line (e.g. logs, *.tmp, cache/)"`
	}
}
type (
	backupOut     struct{ Body store.Backup }
	backupListOut struct{ Body []store.Backup }
	backupLockIn  struct {
		UUID   string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
		Backup string `path:"backup" pattern:"^[0-9a-f-]{36}$"`
		Body   struct {
			Locked bool `json:"locked"`
		}
	}
)

type backupRestoreIn struct {
	UUID   string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Backup string `path:"backup" pattern:"^[0-9a-f-]{36}$"`
	Body   struct {
		Truncate bool `json:"truncate,omitempty" doc:"delete all current files first"`
	}
}

// How long the panel waits for a node to finish an archive. Both run in the
// background, detached from any HTTP request.
const (
	backupTimeout  = 2 * time.Hour
	restoreTimeout = 2 * time.Hour
)

// startBackup records a backup and runs it on the node in the background.
// The returned channel yields the outcome (nil on success) and is closed.
func (a *App) startBackup(srv store.Server, name, ignore string, rotate bool) (store.Backup, <-chan error, error) {
	ctx := context.Background()
	if name == "" {
		name = "Backup " + time.Now().UTC().Format("2006-01-02 15:04")
	}
	backup := store.Backup{UUID: newUUID(), ServerUUID: srv.UUID, Name: name, Ignore: ignore, Disk: "local"}
	if a.S3 != nil {
		backup.Disk = diskS3
	}
	evicted, err := a.Store.BeginBackup(ctx, backup, rotate)
	if err != nil {
		return backup, nil, err
	}
	done := make(chan error, 1)
	go func() {
		defer close(done)
		opCtx, cancel := context.WithTimeout(ctx, backupTimeout)
		defer cancel()
		for _, old := range evicted { // rotated out: free the space too
			if err := a.removeBackupFile(opCtx, srv, old); err != nil {
				a.Log.Warn("could not delete a rotated-out backup", "server", srv.UUID, "backup", old.UUID, "err", err)
			}
		}
		raw, err := a.Hub.Request(opCtx, srv.NodeID, proto.ReqBackupCreate, proto.BackupReq{UUID: srv.UUID, BackupID: backup.UUID, Ignore: store.IgnoreList(ignore), Remote: backup.Disk == diskS3})
		var res proto.BackupResult
		if err == nil {
			err = json.Unmarshal(raw, &res)
		}
		if err != nil {
			a.Log.Warn("backup failed", "server", srv.UUID, "err", err)
			if ferr := a.Store.FinishBackup(ctx, backup.UUID, 0, "", failureText(err)); ferr != nil {
				a.Log.Error("could not record a failed backup", "backup", backup.UUID, "err", ferr)
			}
			// The node may still have written (part of) the archive, e.g. when
			// the wait timed out: remove it so no file outlives its record.
			rm, cancel := context.WithTimeout(ctx, time.Minute)
			if _, derr := a.Hub.Request(rm, srv.NodeID, proto.ReqBackupDelete, proto.BackupReq{UUID: srv.UUID, BackupID: backup.UUID}); derr != nil {
				a.Log.Warn("could not remove a failed backup's archive", "server", srv.UUID, "backup", backup.UUID, "err", derr)
			}
			cancel()
			done <- err
			return
		}
		if err := a.Store.FinishBackup(ctx, backup.UUID, res.Size, res.SHA256, ""); err != nil {
			a.Log.Error("could not record a finished backup", "backup", backup.UUID, "err", err)
		}
		done <- nil
	}()
	return backup, done, nil
}

// startRestore runs a restore on the node in the background and records its
// outcome on the backup. A large world takes far longer than an HTTP request
// (or a reverse proxy) will wait, so the API answers at once and the UI polls.
func (a *App) startRestore(srv store.Server, backup store.Backup, truncate bool) error {
	ctx := context.Background()
	if err := a.Store.BeginRestore(ctx, srv.UUID, backup.UUID); err != nil {
		return err
	}
	go func() {
		opCtx, cancel := context.WithTimeout(ctx, restoreTimeout)
		defer cancel()
		failure := ""
		req := proto.BackupReq{UUID: srv.UUID, BackupID: backup.UUID, Truncate: truncate}
		if backup.Disk == diskS3 {
			if a.S3 == nil {
				if ferr := a.Store.FinishRestore(ctx, backup.UUID, "this backup is in S3 storage, which the panel is no longer set up for"); ferr != nil {
					a.Log.Error("could not record a restore's outcome", "backup", backup.UUID, "err", ferr)
				}
				return
			}
			req.URL = a.S3.Presign(http.MethodGet, a.S3.Key(srv.UUID, backup.UUID), restoreTimeout, nil)
		}
		if _, err := a.Hub.Request(opCtx, srv.NodeID, proto.ReqBackupRestore, req); err != nil {
			failure = failureText(err)
			a.Log.Warn("restore failed", "server", srv.UUID, "backup", backup.UUID, "err", err)
		}
		if err := a.Store.FinishRestore(ctx, backup.UUID, failure); err != nil {
			a.Log.Error("could not record a restore's outcome", "backup", backup.UUID, "err", err)
		}
	}()
	return nil
}

func (a *App) registerBackups(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "listBackups",
		Method:      "GET",
		Path:        "/servers/{uuid}/backups",
		Summary:     "List backups",
	}, a.listBackups)

	huma.Register(api, huma.Operation{
		OperationID:   "createBackup",
		Method:        "POST",
		Path:          "/servers/{uuid}/backups",
		Summary:       "Start a backup (runs in the background)",
		DefaultStatus: 202,
	}, a.createBackup)

	huma.Register(api, huma.Operation{
		OperationID:   "lockBackup",
		Method:        "PUT",
		Path:          "/servers/{uuid}/backups/{backup}/lock",
		Summary:       "Lock or unlock a backup (locked backups cannot be deleted or rotated out)",
		DefaultStatus: 204,
	}, a.lockBackup)

	huma.Register(api, huma.Operation{
		OperationID:   "deleteBackup",
		Method:        "DELETE",
		Path:          "/servers/{uuid}/backups/{backup}",
		Summary:       "Delete a backup",
		DefaultStatus: 204,
	}, a.deleteBackup)

	huma.Register(api, huma.Operation{
		OperationID:   "restoreBackup",
		Method:        "POST",
		Path:          "/servers/{uuid}/backups/{backup}/restore",
		Summary:       "Restore a backup over the server's files (server must be stopped)",
		Description:   "Runs in the background. Poll the backup list: restore_status goes from running to ok or failed (with restore_error).",
		DefaultStatus: 202,
	}, a.restoreBackup)
}

// listBackups serves GET /servers/{uuid}/backups.
func (a *App) listBackups(ctx context.Context, in *uuidIn) (*backupListOut, error) {
	_, srv, err := a.authorizeP(ctx, in.UUID, PermBackupsRead)
	if err != nil {
		return nil, err
	}
	bs, err := a.Store.ListBackups(ctx, srv.UUID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	return &backupListOut{Body: bs}, nil
}

// createBackup serves POST /servers/{uuid}/backups.
func (a *App) createBackup(ctx context.Context, in *backupCreateIn) (*backupOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermBackupsCreate)
	if err != nil {
		return nil, err
	}
	if !a.Hub.Online(srv.NodeID) {
		return nil, huma.Error503ServiceUnavailable("the node is offline")
	}
	backup, _, err := a.startBackup(srv, in.Body.Name, in.Body.Ignore, false)
	if err != nil {
		return nil, userErr(http.StatusConflict, err)
	}
	a.audit(ctx, user, "backup.create", srv.UUID, backup.Name)
	backup.Status = store.BackupRunning
	return &backupOut{Body: backup}, nil
}

// lockBackup serves PUT /servers/{uuid}/backups/{backup}/lock.
func (a *App) lockBackup(ctx context.Context, in *backupLockIn) (*struct{}, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermBackupsDelete)
	if err != nil {
		return nil, err
	}
	if err := a.Store.SetBackupLocked(ctx, srv.UUID, in.Backup, in.Body.Locked); err != nil {
		return nil, huma.Error404NotFound("backup not found")
	}
	action := "backup.unlock"
	if in.Body.Locked {
		action = "backup.lock"
	}
	a.audit(ctx, user, action, srv.UUID, in.Backup)
	return nil, nil
}

// deleteBackup serves DELETE /servers/{uuid}/backups/{backup}.
func (a *App) deleteBackup(ctx context.Context, in *backupIn) (*struct{}, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermBackupsDelete)
	if err != nil {
		return nil, err
	}
	backup, err := a.Store.GetBackup(ctx, srv.UUID, in.Backup)
	if err != nil {
		return nil, huma.Error404NotFound("backup not found")
	}
	if backup.Locked {
		return nil, huma.Error409Conflict("backup is locked")
	}
	if backup.Status == store.BackupRunning {
		return nil, huma.Error409Conflict("backup is still running")
	}
	// File first: if it cannot be removed keep the row so nothing is orphaned.
	if err := a.removeBackupFile(ctx, srv, backup); err != nil {
		return nil, err
	}
	if err := a.Store.DeleteBackup(ctx, srv.UUID, backup.UUID); err != nil {
		return nil, huma.Error500InternalServerError("the node deleted the file but the panel could not", err)
	}
	a.audit(ctx, user, "backup.delete", srv.UUID, backup.Name)
	return nil, nil
}

// restoreBackup serves POST /servers/{uuid}/backups/{backup}/restore.
func (a *App) restoreBackup(ctx context.Context, in *backupRestoreIn) (*struct{}, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermBackupsRestore)
	if err != nil {
		return nil, err
	}
	backup, err := a.Store.GetBackup(ctx, srv.UUID, in.Backup)
	if err != nil {
		return nil, huma.Error404NotFound("backup not found")
	}
	if backup.Status != store.BackupOK {
		return nil, huma.Error409Conflict("only a completed backup can be restored")
	}
	if !a.Hub.Online(srv.NodeID) {
		return nil, huma.Error503ServiceUnavailable("the node is offline")
	}
	// Fail fast on the common mistake; the node checks again (and decides).
	if st := a.Hub.State(srv.UUID); st != "offline" && st != "unknown" && st != "install_failed" {
		return nil, huma.Error409Conflict("stop the server before restoring a backup")
	}
	if err := a.startRestore(srv, backup, in.Body.Truncate); err != nil {
		if errors.Is(err, store.ErrRestoreRunning) {
			return nil, userErr(http.StatusConflict, err)
		}
		return nil, huma.Error500InternalServerError("db error", err)
	}
	a.audit(ctx, user, "backup.restore", srv.UUID, fmt.Sprintf("%s truncate=%v", backup.Name, in.Body.Truncate))
	return nil, nil
}

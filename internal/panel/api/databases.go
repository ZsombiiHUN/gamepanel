package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/dbhost"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

// dbTimeout bounds one conversation with a database host.
const dbTimeout = 30 * time.Second

type (
	hostListOut  struct{ Body []store.DatabaseHost }
	hostOut      struct{ Body store.DatabaseHost }
	hostCreateIn struct {
		Body struct {
			Name         string `json:"name" minLength:"1" maxLength:"64"`
			Host         string `json:"host" minLength:"1" maxLength:"255" doc:"address the panel and the game servers reach it on"`
			Port         int    `json:"port,omitempty" minimum:"1" maximum:"65535" default:"3306"`
			Username     string `json:"username" minLength:"1" maxLength:"64" doc:"an account that may create databases and users"`
			Password     string `json:"password" maxLength:"256"`
			MaxDatabases int64  `json:"max_databases,omitempty" minimum:"0" doc:"0 = no limit"`
			NodeID       int64  `json:"node_id,omitempty" doc:"prefer this host for servers on that node"`
		}
	}
)

type hostIDIn struct {
	ID int64 `path:"id"`
}

type databasesView struct {
	Databases []store.ServerDatabase `json:"databases" nullable:"false"`
	Limit     int64                  `json:"limit"`
	CanManage bool                   `json:"can_manage"`
	// Available: at least one database host exists.
	Available bool `json:"available"`
}
type (
	databasesOut     struct{ Body databasesView }
	databaseCreateIn struct {
		UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
		Body struct {
			Name   string `json:"name" pattern:"^[A-Za-z0-9_]{1,48}$" doc:"letters, digits and _; the server's prefix is added"`
			Remote string `json:"remote,omitempty" maxLength:"60" default:"%" doc:"where connections may come from: % = anywhere, or an address"`
		}
	}
)

type databaseIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	ID   int64  `path:"id"`
}
type databaseSecret struct {
	store.ServerDatabase
	Password string `json:"password"`
}
type databaseSecretOut struct{ Body databaseSecret }

func hostOf(host store.HostSecret) dbhost.Host {
	return dbhost.Host{Host: host.Host, Port: host.Port, Username: host.Username, Password: host.Password}
}

// dbErr shows a database host failure to the person, logged in full.
func dbErr(msg string, err error) error {
	ref := logRef(msg, err)
	return huma.NewError(http.StatusBadGateway, dbhost.Friendly(err)+". Reference: "+ref+".")
}

func (a *App) registerDatabases(api huma.API) {
	// ---- admin: database hosts ----
	huma.Register(api, huma.Operation{
		OperationID: "listDatabaseHosts",
		Method:      "GET",
		Path:        "/database-hosts",
		Summary:     "List database hosts (admin)",
	}, a.listDatabaseHosts)

	huma.Register(api, huma.Operation{
		OperationID:   "createDatabaseHost",
		Method:        "POST",
		Path:          "/database-hosts",
		Summary:       "Add a database host (admin; the connection is tested first)",
		DefaultStatus: 201,
	}, a.createDatabaseHost)

	huma.Register(api, huma.Operation{
		OperationID:   "deleteDatabaseHost",
		Method:        "DELETE",
		Path:          "/database-hosts/{id}",
		Summary:       "Remove a database host with no databases (admin)",
		DefaultStatus: 204,
	}, a.deleteDatabaseHost)

	// ---- per server ----
	huma.Register(api, huma.Operation{
		OperationID: "listDatabases",
		Method:      "GET",
		Path:        "/servers/{uuid}/databases",
		Summary:     "List a server's databases",
	}, a.listDatabases)

	huma.Register(api, huma.Operation{
		OperationID:   "createDatabase",
		Method:        "POST",
		Path:          "/servers/{uuid}/databases",
		Summary:       "Create a database and its user",
		Description:   "The reply holds the password; it can be shown again later.",
		DefaultStatus: 201,
	}, a.createDatabase)

	huma.Register(api, huma.Operation{
		OperationID: "databasePassword",
		Method:      "GET",
		Path:        "/servers/{uuid}/databases/{id}/password",
		Summary:     "Show a database's password",
	}, a.databasePassword)

	huma.Register(api, huma.Operation{
		OperationID: "rotateDatabasePassword",
		Method:      "POST",
		Path:        "/servers/{uuid}/databases/{id}/rotate",
		Summary:     "Give a database a new password",
	}, a.rotateDatabasePassword)

	huma.Register(api, huma.Operation{
		OperationID:   "deleteDatabase",
		Method:        "DELETE",
		Path:          "/servers/{uuid}/databases/{id}",
		Summary:       "Delete a database and its user",
		DefaultStatus: 204,
	}, a.deleteDatabase)
}

// listDatabaseHosts serves GET /database-hosts.
func (a *App) listDatabaseHosts(ctx context.Context, _ *struct{}) (*hostListOut, error) {
	if _, err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	hs, err := a.Store.ListDatabaseHosts(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	return &hostListOut{Body: hs}, nil
}

// createDatabaseHost serves POST /database-hosts.
func (a *App) createDatabaseHost(ctx context.Context, in *hostCreateIn) (*hostOut, error) {
	user, err := requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	body := in.Body
	if body.Port == 0 {
		body.Port = 3306
	}
	opCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	if _, err := dbhost.Check(opCtx, dbhost.Host{Host: body.Host, Port: body.Port, Username: body.Username, Password: body.Password}); err != nil {
		return nil, huma.Error422UnprocessableEntity("could not connect: " + dbhost.Friendly(err))
	}
	host, err := a.Store.CreateDatabaseHost(ctx, store.DatabaseHost{
		Name: strings.TrimSpace(body.Name), Host: body.Host, Port: body.Port,
		Username: body.Username, MaxDatabases: body.MaxDatabases, NodeID: body.NodeID,
	}, body.Password)
	if err != nil {
		return nil, userErr(http.StatusConflict, err)
	}
	a.audit(ctx, user, "database_host.create", strconv.FormatInt(host.ID, 10), host.Name+" "+host.Host)
	return &hostOut{Body: host}, nil
}

// deleteDatabaseHost serves DELETE /database-hosts/{id}.
func (a *App) deleteDatabaseHost(ctx context.Context, in *hostIDIn) (*struct{}, error) {
	user, err := requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.Store.DeleteDatabaseHost(ctx, in.ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, huma.Error404NotFound("database host not found")
		}
		return nil, userErr(http.StatusConflict, err)
	}
	a.audit(ctx, user, "database_host.delete", strconv.FormatInt(in.ID, 10), "")
	return nil, nil
}

// listDatabases serves GET /servers/{uuid}/databases.
func (a *App) listDatabases(ctx context.Context, in *uuidIn) (*databasesOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermDatabasesRead)
	if err != nil {
		return nil, err
	}
	return a.databasesFor(ctx, user, srv)
}

// createDatabase serves POST /servers/{uuid}/databases.
func (a *App) createDatabase(ctx context.Context, in *databaseCreateIn) (*databaseSecretOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermDatabasesManage)
	if err != nil {
		return nil, err
	}
	remote := strings.TrimSpace(in.Body.Remote)
	if remote == "" {
		remote = "%"
	}
	if !dbhost.RemoteRe.MatchString(remote) {
		return nil, huma.Error422UnprocessableEntity("connections from: use %, an address, or a pattern such as 10.0.0.%")
	}
	hostID, err := a.Store.PickDatabaseHost(ctx, srv.NodeID)
	if err != nil {
		return nil, userErr(http.StatusConflict, err)
	}
	prefix := "s" + strings.ReplaceAll(srv.UUID, "-", "")[:8] + "_"
	database := store.ServerDatabase{HostID: hostID, Name: prefix + in.Body.Name, Username: "u" + prefix[1:] + dbhost.Token(8), Remote: remote}
	password := dbhost.Password(24)
	database, err = a.Store.ReserveDatabase(ctx, srv.UUID, database, password, user.IsAdmin)
	if err != nil {
		return nil, userErr(http.StatusConflict, err)
	}
	host, err := a.Store.HostWithSecret(ctx, hostID)
	if err == nil {
		opCtx, cancel := context.WithTimeout(ctx, dbTimeout)
		err = dbhost.Create(opCtx, hostOf(host), database.Name, database.Username, password, remote)
		cancel()
	}
	if err != nil {
		if derr := a.Store.DeleteServerDatabase(ctx, database.ID); derr != nil {
			a.Log.ErrorContext(ctx, "could not release a database reservation", "database", database.ID, "err", derr)
		}
		return nil, dbErr("creating a database failed", err)
	}
	a.audit(ctx, user, "database.create", srv.UUID, database.Name)
	if database, err = a.Store.GetServerDatabase(ctx, srv.UUID, database.ID); err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	return &databaseSecretOut{Body: databaseSecret{ServerDatabase: database, Password: password}}, nil
}

// databasePassword serves GET /servers/{uuid}/databases/{id}/password.
func (a *App) databasePassword(ctx context.Context, in *databaseIn) (*databaseSecretOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermDatabasesManage)
	if err != nil {
		return nil, err
	}
	database, err := a.Store.GetServerDatabase(ctx, srv.UUID, in.ID)
	if err != nil {
		return nil, huma.Error404NotFound("database not found")
	}
	pw, err := a.Store.DatabasePassword(ctx, database.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("could not read the password", err)
	}
	a.audit(ctx, user, "database.password.view", srv.UUID, database.Name)
	return &databaseSecretOut{Body: databaseSecret{ServerDatabase: database, Password: pw}}, nil
}

// rotateDatabasePassword serves POST /servers/{uuid}/databases/{id}/rotate.
func (a *App) rotateDatabasePassword(ctx context.Context, in *databaseIn) (*databaseSecretOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermDatabasesManage)
	if err != nil {
		return nil, err
	}
	database, err := a.Store.GetServerDatabase(ctx, srv.UUID, in.ID)
	if err != nil {
		return nil, huma.Error404NotFound("database not found")
	}
	host, err := a.Store.HostWithSecret(ctx, database.HostID)
	if err != nil {
		return nil, huma.Error500InternalServerError("could not load the database host", err)
	}
	pw := dbhost.Password(24)
	opCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	if err := dbhost.SetPassword(opCtx, hostOf(host), database.Username, database.Remote, pw); err != nil {
		return nil, dbErr("rotating a database password failed", err)
	}
	if err := a.Store.SetDatabasePassword(ctx, database.ID, pw); err != nil {
		return nil, huma.Error500InternalServerError("the password changed but could not be saved; rotate it again", err)
	}
	a.audit(ctx, user, "database.password.rotate", srv.UUID, database.Name)
	return &databaseSecretOut{Body: databaseSecret{ServerDatabase: database, Password: pw}}, nil
}

// deleteDatabase serves DELETE /servers/{uuid}/databases/{id}.
func (a *App) deleteDatabase(ctx context.Context, in *databaseIn) (*struct{}, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermDatabasesManage)
	if err != nil {
		return nil, err
	}
	database, err := a.Store.GetServerDatabase(ctx, srv.UUID, in.ID)
	if err != nil {
		return nil, huma.Error404NotFound("database not found")
	}
	if err := a.dropDatabase(ctx, database); err != nil {
		return nil, err
	}
	a.audit(ctx, user, "database.delete", srv.UUID, database.Name)
	return nil, nil
}

// dropDatabase removes a database from its host, then its record.
func (a *App) dropDatabase(ctx context.Context, database store.ServerDatabase) error {
	host, err := a.Store.HostWithSecret(ctx, database.HostID)
	if err != nil {
		return huma.Error500InternalServerError("could not load the database host", err)
	}
	opCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	if err := dbhost.Drop(opCtx, hostOf(host), database.Name, database.Username, database.Remote); err != nil {
		return dbErr("deleting a database failed", err)
	}
	if err := a.Store.DeleteServerDatabase(ctx, database.ID); err != nil {
		return huma.Error500InternalServerError("db error", err)
	}
	return nil
}

// dropServerDatabases removes a deleted server's databases from their hosts.
func (a *App) dropServerDatabases(ctx context.Context, server string) {
	ds, err := a.Store.ListServerDatabases(ctx, server)
	if err != nil {
		a.Log.Warn("could not list a deleted server's databases", "server", server, "err", err)
		return
	}
	for _, database := range ds {
		if err := a.dropDatabase(ctx, database); err != nil {
			a.Log.Warn("could not drop a deleted server's database", "server", server, "database", database.Name, "err", err)
		}
	}
}

func (a *App) databasesFor(ctx context.Context, user store.User, srv store.Server) (*databasesOut, error) {
	ds, err := a.Store.ListServerDatabases(ctx, srv.UUID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	hosts, err := a.Store.ListDatabaseHosts(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	perms, _, _ := a.access(ctx, user, srv)
	return &databasesOut{Body: databasesView{Databases: ds, Limit: srv.DatabaseLimit, CanManage: has(perms, PermDatabasesManage), Available: len(hosts) > 0}}, nil
}

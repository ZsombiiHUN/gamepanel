package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

type networkView struct {
	Ports []store.ServerPort `json:"ports" nullable:"false"`
	// Limit is how many ports may be added beyond the primary one.
	Limit     int64 `json:"limit"`
	CanManage bool  `json:"can_manage"`
	// CanPick: the caller may choose a specific port (admins); others get
	// the next free one.
	CanPick   bool `json:"can_pick"`
	RangeFrom int  `json:"range_from"`
	RangeTo   int  `json:"range_to"`
	Pending   bool `json:"pending" doc:"the server must restart to use the change"`
}
type networkOut struct{ Body networkView }

type portAddIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Body struct {
		Port  int    `json:"port,omitempty" minimum:"0" maximum:"65535" doc:"admins only; 0 = the next free port"`
		Notes string `json:"notes,omitempty" maxLength:"255"`
	}
}
type portIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Port int    `path:"port" minimum:"1" maximum:"65535"`
}
type portUpdateIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Port int    `path:"port" minimum:"1" maximum:"65535"`
	Body struct {
		Notes   *string `json:"notes,omitempty" maxLength:"255"`
		Primary bool    `json:"primary,omitempty" doc:"make this the primary port"`
	}
}

func (a *App) networkFor(ctx context.Context, user store.User, srv store.Server, pending bool) (*networkOut, error) {
	ports, err := a.Store.ListPorts(ctx, srv.UUID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	perms, _, _ := a.access(ctx, user, srv)
	v := networkView{
		Ports: ports, Limit: srv.PortLimit, CanManage: has(perms, PermNetworkManage), CanPick: user.IsAdmin,
		Pending: pending || a.pendingStartup(srv.UUID),
	}
	if node, err := a.Store.GetNode(ctx, srv.NodeID); err == nil {
		v.RangeFrom, v.RangeTo = node.PortStart, node.PortEnd
	}
	return &networkOut{Body: v}, nil
}

func (a *App) registerNetwork(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "getNetwork",
		Method:      "GET",
		Path:        "/servers/{uuid}/network",
		Summary:     "List a server's ports",
	}, a.getNetwork)

	huma.Register(api, huma.Operation{
		OperationID:   "addPort",
		Method:        "POST",
		Path:          "/servers/{uuid}/network",
		Summary:       "Give the server another port",
		DefaultStatus: 201,
	}, a.addPort)

	huma.Register(api, huma.Operation{
		OperationID: "updatePort",
		Method:      "PUT",
		Path:        "/servers/{uuid}/network/{port}",
		Summary:     "Label a port, or make it the primary one",
	}, a.updatePort)

	huma.Register(api, huma.Operation{
		OperationID: "removePort",
		Method:      "DELETE",
		Path:        "/servers/{uuid}/network/{port}",
		Summary:     "Take a port away from the server",
	}, a.removePort)
}

// getNetwork serves GET /servers/{uuid}/network.
func (a *App) getNetwork(ctx context.Context, in *uuidIn) (*networkOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermNetworkRead)
	if err != nil {
		return nil, err
	}
	return a.networkFor(ctx, user, srv, false)
}

// addPort serves POST /servers/{uuid}/network.
func (a *App) addPort(ctx context.Context, in *portAddIn) (*networkOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermNetworkManage)
	if err != nil {
		return nil, err
	}
	if in.Body.Port != 0 && !user.IsAdmin {
		return nil, huma.Error403Forbidden("only administrators can choose a port; leave it empty to get the next free one")
	}
	port, err := a.Store.AddPort(ctx, srv.UUID, in.Body.Port, in.Body.Notes, user.IsAdmin)
	if err != nil {
		return nil, portErr(err)
	}
	pending, err := a.applyServer(ctx, srv.UUID)
	if err != nil {
		if rerr := a.Store.RemovePort(ctx, srv.UUID, port.Port); rerr != nil {
			a.Log.Error("could not undo a port the node did not take", "server", srv.UUID, "port", port.Port, "err", rerr)
		}
		return nil, err
	}
	a.audit(ctx, user, "server.port.add", srv.UUID, strconv.Itoa(port.Port))
	return a.networkFor(ctx, user, srv, pending)
}

// updatePort serves PUT /servers/{uuid}/network/{port}.
func (a *App) updatePort(ctx context.Context, in *portUpdateIn) (*networkOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermNetworkManage)
	if err != nil {
		return nil, err
	}
	if err := a.Store.UpdatePort(ctx, srv.UUID, in.Port, in.Body.Notes, in.Body.Primary); err != nil {
		return nil, portErr(err)
	}
	pending := false
	if in.Body.Primary && in.Port != srv.Port {
		if pending, err = a.applyServer(ctx, srv.UUID); err != nil {
			if rerr := a.Store.UpdatePort(ctx, srv.UUID, srv.Port, nil, true); rerr != nil {
				a.Log.Error("could not undo a primary port change", "server", srv.UUID, "err", rerr)
			}
			return nil, err
		}
		a.audit(ctx, user, "server.port.primary", srv.UUID, strconv.Itoa(in.Port))
	}
	if srv, err = a.Store.GetServer(ctx, srv.UUID); err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	return a.networkFor(ctx, user, srv, pending)
}

// removePort serves DELETE /servers/{uuid}/network/{port}.
func (a *App) removePort(ctx context.Context, in *portIn) (*networkOut, error) {
	user, srv, err := a.authorizeP(ctx, in.UUID, PermNetworkManage)
	if err != nil {
		return nil, err
	}
	ports, err := a.Store.ListPorts(ctx, srv.UUID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	var notes string
	for _, port := range ports {
		if port.Port == in.Port {
			notes = port.Notes
		}
	}
	if err := a.Store.RemovePort(ctx, srv.UUID, in.Port); err != nil {
		return nil, portErr(err)
	}
	pending, err := a.applyServer(ctx, srv.UUID)
	if err != nil {
		if _, rerr := a.Store.AddPort(ctx, srv.UUID, in.Port, notes, true); rerr != nil {
			a.Log.Error("could not give back a port after the node refused", "server", srv.UUID, "port", in.Port, "err", rerr)
		}
		return nil, err
	}
	a.audit(ctx, user, "server.port.remove", srv.UUID, strconv.Itoa(in.Port))
	return a.networkFor(ctx, user, srv, pending)
}

// applyServer sends the server's saved settings to its node.
func (a *App) applyServer(ctx context.Context, uuid string) (bool, error) {
	srv, err := a.Store.GetServer(ctx, uuid)
	if err != nil {
		return false, huma.Error404NotFound("server not found")
	}
	return a.applySpec(ctx, srv)
}

func portErr(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return huma.Error404NotFound("this server has no such port")
	case errors.Is(err, store.ErrPortLimit), errors.Is(err, store.ErrPrimaryPort):
		return userErr(http.StatusConflict, err)
	}
	return userErr(http.StatusUnprocessableEntity, err)
}

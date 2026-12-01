package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

// What a shop selling servers uses beyond creating them: safe retries
// (external ids), automatic node choice, and suspension. See
// docs/server-creation.md.

// existingCreate answers a create whose external id is already used with
// that server, as a 200. It returns nil, nil when there is none.
func (a *App) existingCreate(ctx context.Context, user store.User, externalID string) (*serverCreateOut, error) {
	if externalID == "" {
		return nil, nil
	}
	srv, err := a.Store.ServerByExternalID(ctx, externalID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	view := a.viewFor(ctx, user, srv)
	a.label(ctx, &view)
	return &serverCreateOut{Status: http.StatusOK, Body: view}, nil
}

// placeServer stores a new server on its node, or, when it names none, on
// the best online node that has room: candidates (all nodes if empty) are
// tried from the one with the most free memory down; nodes that do not track
// memory come last, the least used first. With ranges, the primary port is
// the lowest free one in them, and a node without one is skipped.
func (a *App) placeServer(ctx context.Context, v store.Server, candidates []int64, ranges []store.PortRange) (store.Server, error) {
	if err := v.Normalize(); err != nil {
		return v, userErr(http.StatusUnprocessableEntity, err)
	}
	if v.NodeID != 0 {
		if len(ranges) > 0 {
			p, err := a.Store.FreePortIn(ctx, v.NodeID, ranges)
			if err != nil {
				return v, userErr(http.StatusUnprocessableEntity, err)
			}
			v.Port = p
		}
		srv, err := a.Store.CreateServer(ctx, v)
		return srv, createErr(err)
	}
	nodes, err := a.Store.ListNodes(ctx)
	if err != nil {
		return v, huma.Error500InternalServerError("db error", err)
	}
	var pool []store.Node
	for _, node := range nodes {
		if (len(candidates) == 0 || slices.Contains(candidates, node.ID)) && a.Hub.Online(node.ID) {
			pool = append(pool, node)
		}
	}
	if len(pool) == 0 {
		return v, noNode(http.StatusServiceUnavailable, "none of the nodes the server may go on is online")
	}
	free := func(node store.Node) int64 {
		return node.MemoryMB*(100+node.OverallocatePct)/100 - node.AllocatedMemory
	}
	slices.SortStableFunc(pool, func(x, node store.Node) int {
		if (x.MemoryMB == 0) != (node.MemoryMB == 0) {
			if x.MemoryMB == 0 {
				return 1
			}
			return -1
		}
		if x.MemoryMB == 0 {
			return cmp.Compare(x.AllocatedMemory, node.AllocatedMemory)
		}
		return cmp.Compare(free(node), free(x))
	})
	for _, node := range pool {
		v.NodeID = node.ID
		if len(ranges) > 0 {
			p, err := a.Store.FreePortIn(ctx, node.ID, ranges)
			if errors.Is(err, store.ErrNoPortInRange) {
				continue
			} else if err != nil {
				return v, huma.Error500InternalServerError("db error", err)
			}
			v.Port = p
		}
		srv, err := a.Store.CreateServer(ctx, v)
		if err == nil {
			return srv, nil
		}
		var ce store.CapacityError
		var ue *store.UserError
		if errors.Is(err, store.ErrExternalIDTaken) || (!errors.As(err, &ce) && !errors.As(err, &ue)) {
			return srv, createErr(err)
		}
		// This node is full (memory, disk or ports): try the next.
	}
	return v, noNode(http.StatusUnprocessableEntity, "no node has room for this server")
}

// createErr maps a failed CreateServer to an HTTP error.
func createErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrExternalIDTaken):
		return err // the caller looks the other server up
	}
	// A full node, a taken port, bad limits: all 422, as creates always were.
	return userErr(http.StatusUnprocessableEntity, err)
}

type externalIDIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Body struct {
		ExternalID string `json:"external_id" maxLength:"191" doc:"\"\" clears it"`
	}
}

func (a *App) registerShop(api huma.API) {
	suspend := func(to bool) func(context.Context, *uuidIn) (*serverOut, error) {
		return func(ctx context.Context, in *uuidIn) (*serverOut, error) {
			user, err := requireAdmin(ctx)
			if err != nil {
				return nil, err
			}
			srv, err := a.Store.GetServer(ctx, in.UUID)
			if err != nil {
				return nil, huma.Error404NotFound("server not found")
			}
			if srv, err = a.setSuspended(ctx, user, srv, to); err != nil {
				return nil, err
			}
			view := a.viewFor(ctx, user, srv)
			a.label(ctx, &view)
			return &serverOut{Body: view}, nil
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "suspendServer", Method: "POST", Path: "/servers/{uuid}/suspend", Summary: "Suspend a server (admin)",
		Description: "Stops the server and keeps it stopped: it cannot be started, and its owner and subusers can see it but do nothing with it (console, files, SFTP, backups, schedules) until it is unsuspended. Nothing is deleted. Suspending a suspended server changes nothing.",
	},
		suspend(true))
	huma.Register(api, huma.Operation{
		OperationID: "unsuspendServer", Method: "POST", Path: "/servers/{uuid}/unsuspend", Summary: "Lift a suspension (admin)",
		Description: "The server can be used and started again; it is not started by this.",
	},
		suspend(false))

	huma.Register(api, huma.Operation{
		OperationID: "setServerExternalID",
		Method:      "PUT",
		Path:        "/servers/{uuid}/external-id",
		Summary:     "Set or clear a server's external id (admin)",
	}, a.setServerExternalID)
}

// setServerExternalID serves PUT /servers/{uuid}/external-id.
func (a *App) setServerExternalID(ctx context.Context, in *externalIDIn) (*serverOut, error) {
	user, err := requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(in.Body.ExternalID)
	switch err := a.Store.SetServerExternalID(ctx, in.UUID, id); {
	case errors.Is(err, store.ErrNotFound):
		return nil, huma.Error404NotFound("server not found")
	case errors.Is(err, store.ErrExternalIDTaken):
		return nil, userErr(http.StatusConflict, err)
	case err != nil:
		return nil, huma.Error500InternalServerError("db error", err)
	}
	a.audit(ctx, user, "server.external_id", in.UUID, id)
	srv, err := a.Store.GetServer(ctx, in.UUID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	view := a.viewFor(ctx, user, srv)
	a.label(ctx, &view)
	return &serverOut{Body: view}, nil
}

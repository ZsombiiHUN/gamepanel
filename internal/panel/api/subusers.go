package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

type (
	subuserListOut struct{ Body []store.Subuser }
	subuserOut     struct{ Body store.Subuser }
	permListOut    struct{ Body []store.Permission }
	subuserAddIn   struct {
		UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
		Body struct {
			Email       string   `json:"email" format:"email"`
			Permissions []string `json:"permissions" minItems:"1"`
		}
	}
)

type subuserIn struct {
	UUID   string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	UserID int64  `path:"user_id"`
}
type subuserSetIn struct {
	UUID   string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	UserID int64  `path:"user_id"`
	Body   struct {
		Permissions []string `json:"permissions" minItems:"1"`
	}
}

func (a *App) registerSubusers(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "listPermissions",
		Method:      "GET",
		Path:        "/permissions",
		Summary:     "Permissions that can be granted to a subuser",
	}, a.listPermissions)

	huma.Register(api, huma.Operation{
		OperationID: "listSubusers",
		Method:      "GET",
		Path:        "/servers/{uuid}/users",
		Summary:     "Who else has access (owner only)",
	}, a.listSubusers)

	huma.Register(api, huma.Operation{
		OperationID:   "addSubuser",
		Method:        "POST",
		Path:          "/servers/{uuid}/users",
		Summary:       "Give an existing account access (owner only)",
		DefaultStatus: 201,
	}, a.addSubuser)

	huma.Register(api, huma.Operation{
		OperationID:   "setSubuserPermissions",
		Method:        "PUT",
		Path:          "/servers/{uuid}/users/{user_id}",
		Summary:       "Change a subuser's permissions (owner only)",
		DefaultStatus: 204,
	}, a.setSubuserPermissions)

	huma.Register(api, huma.Operation{
		OperationID:   "removeSubuser",
		Method:        "DELETE",
		Path:          "/servers/{uuid}/users/{user_id}",
		Summary:       "Remove a subuser's access (owner only)",
		DefaultStatus: 204,
	}, a.removeSubuser)
}

// listPermissions serves GET /permissions.
func (a *App) listPermissions(ctx context.Context, _ *struct{}) (*permListOut, error) {
	if _, err := requireUser(ctx); err != nil {
		return nil, err
	}
	return &permListOut{Body: store.AllPermissions}, nil
}

// listSubusers serves GET /servers/{uuid}/users.
func (a *App) listSubusers(ctx context.Context, in *uuidIn) (*subuserListOut, error) {
	_, srv, err := a.authorizeOwner(ctx, in.UUID)
	if err != nil {
		return nil, err
	}
	l, err := a.Store.ListSubusers(ctx, srv.UUID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	return &subuserListOut{Body: l}, nil
}

// addSubuser serves POST /servers/{uuid}/users.
func (a *App) addSubuser(ctx context.Context, in *subuserAddIn) (*subuserOut, error) {
	user, srv, err := a.authorizeOwner(ctx, in.UUID)
	if err != nil {
		return nil, err
	}
	v, err := a.Store.AddSubuser(ctx, srv.UUID, in.Body.Email, in.Body.Permissions)
	if err != nil {
		return nil, userErr(http.StatusUnprocessableEntity, err)
	}
	a.audit(ctx, user, "subuser.add", srv.UUID, v.Email+": "+strings.Join(v.Permissions, ","))
	return &subuserOut{Body: v}, nil
}

// setSubuserPermissions serves PUT /servers/{uuid}/users/{user_id}.
func (a *App) setSubuserPermissions(ctx context.Context, in *subuserSetIn) (*struct{}, error) {
	user, srv, err := a.authorizeOwner(ctx, in.UUID)
	if err != nil {
		return nil, err
	}
	if err := a.Store.SetSubuserPermissions(ctx, srv.UUID, in.UserID, in.Body.Permissions); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, huma.Error404NotFound("that user has no access to this server")
		}
		return nil, userErr(http.StatusUnprocessableEntity, err)
	}
	a.audit(ctx, user, "subuser.update", srv.UUID, strconv.FormatInt(in.UserID, 10)+": "+strings.Join(in.Body.Permissions, ","))
	return nil, nil
}

// removeSubuser serves DELETE /servers/{uuid}/users/{user_id}.
func (a *App) removeSubuser(ctx context.Context, in *subuserIn) (*struct{}, error) {
	user, srv, err := a.authorizeOwner(ctx, in.UUID)
	if err != nil {
		return nil, err
	}
	if err := a.Store.RemoveSubuser(ctx, srv.UUID, in.UserID); err != nil {
		return nil, huma.Error404NotFound("that user has no access to this server")
	}
	a.audit(ctx, user, "subuser.remove", srv.UUID, strconv.FormatInt(in.UserID, 10))
	return nil, nil
}

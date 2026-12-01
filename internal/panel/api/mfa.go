package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

const totpIssuer = "GamePanel"

type viaKeyCtx struct{}

// viaKey reports whether the request was made with an API key.
func viaKey(ctx context.Context) bool {
	v, _ := ctx.Value(viaKeyCtx{}).(bool)
	return v
}

// requireSession is requireUser for sensitive account actions: a leaked API
// key must not be able to mint more keys, change the password or touch 2FA.
func requireSession(ctx context.Context) (store.User, error) {
	u, err := requireUser(ctx)
	if err != nil {
		return u, err
	}
	if viaKey(ctx) {
		return u, huma.Error403Forbidden("this action needs a browser session, not an API key")
	}
	return u, nil
}

// confirm checks the account password (and counts failures like login does).
func (a *App) confirm(ctx context.Context, u store.User, password string) error {
	if a.fails.over(u.Email) {
		return huma.Error429TooManyRequests("too many failed attempts, try again later")
	}
	if !a.Store.CheckPassword(ctx, u.ID, password) {
		a.fails.add(u.Email)
		a.audit(ctx, u, "reauth.fail", u.Email, "")
		return huma.Error403Forbidden("password is incorrect")
	}
	return nil
}

// confirmCode checks a TOTP or recovery code for an already-enrolled user.
func (a *App) confirmCode(ctx context.Context, u store.User, code string) error {
	if a.fails.over(u.Email) {
		return huma.Error429TooManyRequests("too many failed attempts, try again later")
	}
	if _, err := a.Store.VerifySecondFactor(ctx, u.ID, code); err != nil {
		if errors.Is(err, store.ErrSecondFactorLocked) {
			return huma.Error429TooManyRequests(err.Error())
		}
		a.fails.add(u.Email)
		a.audit(ctx, u, "reauth.fail", u.Email, "bad code")
		return huma.Error403Forbidden("invalid code")
	}
	return nil
}

type totpSetupIn struct {
	Body struct {
		Password string `json:"password" minLength:"1" maxLength:"256"`
	}
}
type totpSetupOut struct {
	Body struct {
		Secret string `json:"secret" doc:"base32 secret to type into an authenticator app"`
		URI    string `json:"uri" doc:"otpauth:// URI, render as a QR code"`
	}
}
type totpEnableIn struct {
	Body struct {
		Code string `json:"code" minLength:"6" maxLength:"6"`
	}
}
type recoveryOut struct {
	Body struct {
		Codes []string `json:"codes" doc:"single-use recovery codes, shown once"`
	}
}
type recoveryStatusOut struct{ Body store.RecoveryStatus }

type totpOffIn struct {
	Body struct {
		Password string `json:"password" minLength:"1" maxLength:"256"`
		Code     string `json:"code" minLength:"6" maxLength:"64" doc:"authenticator or recovery code"`
	}
}
type regenIn struct {
	Body struct {
		Password string `json:"password" minLength:"1" maxLength:"256"`
		Code     string `json:"code" minLength:"6" maxLength:"64"`
	}
}

type keyCreateIn struct {
	Body struct {
		Name       string `json:"name" minLength:"1" maxLength:"64"`
		ExpiresInD int    `json:"expires_in_days,omitempty" minimum:"0" maximum:"3650" doc:"0 = never expires"`
		// A key outlives the session that made it (sign-out and password
		// changes do not revoke it), so making one asks who you are again.
		Password string `json:"password" minLength:"1" maxLength:"256" doc:"your current password"`
		Code     string `json:"code,omitempty" maxLength:"64" doc:"authenticator or recovery code; required when two-factor is on"`
	}
}
type keyCreateOut struct {
	Body struct {
		Key   store.APIKey `json:"key"`
		Token string       `json:"token" doc:"the secret; shown only once"`
	}
}
type (
	keyListOut struct{ Body []store.APIKey }
	keyIDIn    struct {
		ID int64 `path:"id"`
	}
)

func (a *App) registerMFA(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "totpSetup",
		Method:      "POST",
		Path:        "/auth/totp/setup",
		Summary:     "Start two-factor setup (returns a secret and QR URI)",
	}, a.totpSetup)

	huma.Register(api, huma.Operation{
		OperationID: "totpEnable",
		Method:      "POST",
		Path:        "/auth/totp/enable",
		Summary:     "Confirm setup with a code and turn two-factor on",
	}, a.totpEnable)

	huma.Register(api, huma.Operation{
		OperationID:   "totpDisable",
		Method:        "POST",
		Path:          "/auth/totp/disable",
		Summary:       "Turn two-factor off (password and a code required)",
		DefaultStatus: 204,
	}, a.totpDisable)

	huma.Register(api, huma.Operation{
		OperationID: "recoveryCodeStatus",
		Method:      "GET",
		Path:        "/auth/totp/recovery-codes",
		Summary:     "How many recovery codes you have left, and whether they should be replaced",
	}, a.recoveryCodeStatus)

	huma.Register(api, huma.Operation{
		OperationID: "regenerateRecoveryCodes",
		Method:      "POST",
		Path:        "/auth/totp/recovery-codes",
		Summary:     "Replace recovery codes (password and a code required)",
	}, a.regenerateRecoveryCodes)

	a.registerAPIKeys(api)
}

// totpSetup serves POST /auth/totp/setup.
func (a *App) totpSetup(ctx context.Context, in *totpSetupIn) (*totpSetupOut, error) {
	u, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.confirm(ctx, u, in.Body.Password); err != nil {
		return nil, err
	}
	secret, err := a.Store.BeginTOTP(ctx, u.ID)
	if err != nil {
		return nil, userErr(http.StatusConflict, err)
	}
	out := &totpSetupOut{}
	out.Body.Secret, out.Body.URI = secret, store.TOTPURI(totpIssuer, u.Email, secret)
	return out, nil
}

// totpEnable serves POST /auth/totp/enable.
func (a *App) totpEnable(ctx context.Context, in *totpEnableIn) (*recoveryOut, error) {
	u, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	if a.fails.over(u.Email) {
		return nil, huma.Error429TooManyRequests("too many failed attempts, try again later")
	}
	codes, err := a.Store.EnableTOTP(ctx, u.ID, in.Body.Code)
	if err != nil {
		a.fails.add(u.Email)
		return nil, userErr(http.StatusUnprocessableEntity, err)
	}
	a.secondFactorProved(ctx)
	a.audit(ctx, u, "totp.enable", u.Email, "")
	out := &recoveryOut{}
	out.Body.Codes = codes
	return out, nil
}

// totpDisable serves POST /auth/totp/disable.
func (a *App) totpDisable(ctx context.Context, in *totpOffIn) (*struct{}, error) {
	u, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	if !u.TOTPEnabled {
		return nil, huma.Error409Conflict("two-factor authentication is not enabled")
	}
	if err := a.keepsSecondFactor(u, false, u.HasPasskey); err != nil {
		return nil, err
	}
	if err := a.confirm(ctx, u, in.Body.Password); err != nil {
		return nil, err
	}
	if err := a.confirmCode(ctx, u, in.Body.Code); err != nil {
		return nil, err
	}
	if err := a.Store.DisableTOTP(ctx, u.ID); err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	if err := a.Store.DeleteOtherSessions(ctx, u.ID, sessionToken(ctx)); err != nil {
		a.audit(ctx, u, "totp.disable", u.Email, "revoking other sessions failed")
		return nil, huma.Error500InternalServerError("two-factor sign-in is off, but signing out your other sessions failed; sign them out from the sessions list", err)
	}
	a.audit(ctx, u, "totp.disable", u.Email, "other sessions revoked")
	return nil, nil
}

// recoveryCodeStatus serves GET /auth/totp/recovery-codes.
func (a *App) recoveryCodeStatus(ctx context.Context, _ *struct{}) (*recoveryStatusOut, error) {
	u, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	st, err := a.Store.RecoveryCodeStatus(ctx, u.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	return &recoveryStatusOut{Body: st}, nil
}

// regenerateRecoveryCodes serves POST /auth/totp/recovery-codes.
func (a *App) regenerateRecoveryCodes(ctx context.Context, in *regenIn) (*recoveryOut, error) {
	u, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	if !u.TOTPEnabled {
		return nil, huma.Error409Conflict("two-factor authentication is not enabled")
	}
	if err := a.confirm(ctx, u, in.Body.Password); err != nil {
		return nil, err
	}
	if err := a.confirmCode(ctx, u, in.Body.Code); err != nil {
		return nil, err
	}
	codes, err := a.Store.NewRecoveryCodes(ctx, u.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	a.audit(ctx, u, "totp.recovery_regenerated", u.Email, "")
	out := &recoveryOut{}
	out.Body.Codes = codes
	return out, nil
}

// registerAPIKeys registers personal API keys.
func (a *App) registerAPIKeys(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "createAPIKey",
		Method:        "POST",
		Path:          "/auth/keys",
		Summary:       "Create an API key (the token is shown once)",
		DefaultStatus: 201,
	}, a.createAPIKey)

	huma.Register(api, huma.Operation{
		OperationID: "listAPIKeys",
		Method:      "GET",
		Path:        "/auth/keys",
		Summary:     "List your API keys",
	}, a.listAPIKeys)

	huma.Register(api, huma.Operation{
		OperationID:   "deleteAPIKey",
		Method:        "DELETE",
		Path:          "/auth/keys/{id}",
		Summary:       "Revoke an API key",
		DefaultStatus: 204,
	}, a.deleteAPIKey)
}

// createAPIKey serves POST /auth/keys.
func (a *App) createAPIKey(ctx context.Context, in *keyCreateIn) (*keyCreateOut, error) {
	u, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.confirm(ctx, u, in.Body.Password); err != nil {
		return nil, err
	}
	if u.TOTPEnabled {
		if in.Body.Code == "" {
			return nil, huma.Error403Forbidden("totp_required")
		}
		if err := a.confirmCode(ctx, u, in.Body.Code); err != nil {
			return nil, err
		}
	}
	ttl := time.Duration(in.Body.ExpiresInD) * 24 * time.Hour
	k, tok, err := a.Store.CreateAPIKey(ctx, u.ID, in.Body.Name, ttl)
	if err != nil {
		return nil, userErr(http.StatusUnprocessableEntity, err)
	}
	a.audit(ctx, u, "apikey.create", strconv.FormatInt(k.ID, 10), k.Name)
	out := &keyCreateOut{}
	out.Body.Key, out.Body.Token = k, tok
	return out, nil
}

// listAPIKeys serves GET /auth/keys.
func (a *App) listAPIKeys(ctx context.Context, _ *struct{}) (*keyListOut, error) {
	u, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	ks, err := a.Store.ListAPIKeys(ctx, u.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	return &keyListOut{Body: ks}, nil
}

// deleteAPIKey serves DELETE /auth/keys/{id}.
func (a *App) deleteAPIKey(ctx context.Context, in *keyIDIn) (*struct{}, error) {
	u, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.Store.DeleteAPIKey(ctx, u.ID, in.ID); err != nil {
		return nil, huma.Error404NotFound("key not found")
	}
	a.audit(ctx, u, "apikey.delete", strconv.FormatInt(in.ID, 10), "")
	return nil, nil
}

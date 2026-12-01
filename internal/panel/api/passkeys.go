package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

// Passkeys (WebAuthn). They sign in without a password and need no second
// factor: a passkey is something you have, unlocked by something you know or
// are (user verification is required).

const passkeyCeremonyTTL = 5 * time.Minute

// passkeysOn: WebAuthn binds credentials to the panel's domain, so it needs
// the public address.
func (a *App) passkeysOn() bool { return a.webauthn() != nil }

func (a *App) webauthn() *webauthn.WebAuthn {
	a.waOnce.Do(func() {
		if a.publicURL() == "" {
			return
		}
		u, err := url.Parse(a.publicURL())
		if err != nil || u.Hostname() == "" {
			return
		}
		w, err := webauthn.New(&webauthn.Config{RPID: u.Hostname(), RPDisplayName: "GamePanel", RPOrigins: []string{u.Scheme + "://" + u.Host}})
		if err != nil {
			a.Log.Warn("passkeys are off: could not set up WebAuthn", "err", err)
			return
		}
		a.wa = w
	})
	return a.wa
}

// waUser adapts an account to the WebAuthn library.
type waUser struct {
	u      store.User
	handle []byte
	creds  []webauthn.Credential
}

func (w *waUser) WebAuthnID() []byte                         { return w.handle }
func (w *waUser) WebAuthnName() string                       { return w.u.Email }
func (w *waUser) WebAuthnDisplayName() string                { return w.u.Email }
func (w *waUser) WebAuthnCredentials() []webauthn.Credential { return w.creds }

func (a *App) loadWAUser(ctx context.Context, user store.User) (*waUser, error) {
	h, err := a.Store.WebAuthnHandle(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	data, err := a.Store.PasskeyData(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	w := &waUser{u: user, handle: h}
	for _, d := range data {
		var c webauthn.Credential
		if json.Unmarshal(d, &c) == nil {
			w.creds = append(w.creds, c)
		}
	}
	return w, nil
}

type waCeremony struct {
	session webauthn.SessionData
	userID  int64 // registration: who is registering
	expires time.Time
}

func (a *App) keepCeremony(key string, c waCeremony) {
	c.expires = time.Now().Add(passkeyCeremonyTTL)
	a.waCeremonies.Store(key, c)
	time.AfterFunc(passkeyCeremonyTTL, func() { a.waCeremonies.Delete(key) })
}

func (a *App) takeCeremony(key string) (waCeremony, bool) {
	v, ok := a.waCeremonies.LoadAndDelete(key)
	c, _ := v.(waCeremony)
	return c, ok && time.Now().Before(c.expires)
}

type passkeyBeginIn struct {
	Body struct {
		Password string `json:"password,omitempty" maxLength:"256" doc:"required when the account has a password"`
	}
}
type passkeyOptionsOut struct {
	Body struct {
		// Options go to navigator.credentials.create() or .get() as they are
		// (after decoding the base64url fields).
		Options json.RawMessage `json:"options"`
		// Ticket ties the answer to this sign-in attempt.
		Ticket string `json:"ticket,omitempty"`
	}
}
type passkeyFinishIn struct {
	Body struct {
		Name       string          `json:"name,omitempty" maxLength:"64"`
		Ticket     string          `json:"ticket,omitempty" maxLength:"100"`
		Credential json.RawMessage `json:"credential" doc:"the PublicKeyCredential, JSON-encoded"`
	}
}
type (
	passkeyOut  struct{ Body store.Passkey }
	passkeysOut struct{ Body []store.Passkey }
	passkeyIDIn struct {
		ID string `path:"id" maxLength:"512"`
	}
)

type passkeyRenameIn struct {
	ID   string `path:"id" maxLength:"512"`
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"64"`
	}
}

// errPasskeysOff answers passkey routes on a panel without a public address.
func errPasskeysOff() error {
	return huma.Error404NotFound("passkeys need the panel's public address (GAMEPANEL_PUBLIC_URL)")
}

func (a *App) registerPasskeys(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "passkeyRegisterBegin",
		Method:      "POST",
		Path:        "/auth/passkeys/register/begin",
		Summary:     "Start adding a passkey",
	}, a.passkeyRegisterBegin)

	huma.Register(api, huma.Operation{
		OperationID:   "passkeyRegisterFinish",
		Method:        "POST",
		Path:          "/auth/passkeys/register/finish",
		Summary:       "Save a new passkey",
		DefaultStatus: 201,
	}, a.passkeyRegisterFinish)

	a.registerPasskeyLogin(api)
	a.registerPasskeyManagement(api)
}

// passkeyRegisterBegin serves POST /auth/passkeys/register/begin.
func (a *App) passkeyRegisterBegin(ctx context.Context, in *passkeyBeginIn) (*passkeyOptionsOut, error) {
	user, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	wa := a.webauthn()
	if wa == nil {
		return nil, errPasskeysOff()
	}
	// A new way into the account: prove it is you, as for API keys.
	hasPw, err := a.Store.HasPassword(ctx, user.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	if hasPw {
		if err := a.confirm(ctx, user, in.Body.Password); err != nil {
			return nil, err
		}
	}
	w, err := a.loadWAUser(ctx, user)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	exclude := make([]protocol.CredentialDescriptor, len(w.creds))
	for i := range w.creds {
		exclude[i] = w.creds[i].Descriptor()
	}
	opts, session, err := wa.BeginRegistration(w,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{ResidentKey: protocol.ResidentKeyRequirementRequired, UserVerification: protocol.VerificationRequired}),
		webauthn.WithExclusions(exclude))
	if err != nil {
		return nil, huma.Error500InternalServerError("could not start", err)
	}
	a.keepCeremony("reg:"+itoa64(user.ID), waCeremony{session: *session, userID: user.ID})
	out := &passkeyOptionsOut{}
	if out.Body.Options, err = json.Marshal(opts); err != nil {
		return nil, huma.Error500InternalServerError("could not start", err)
	}
	return out, nil
}

// passkeyRegisterFinish serves POST /auth/passkeys/register/finish.
func (a *App) passkeyRegisterFinish(ctx context.Context, in *passkeyFinishIn) (*passkeyOut, error) {
	user, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	wa := a.webauthn()
	if wa == nil {
		return nil, errPasskeysOff()
	}
	c, ok := a.takeCeremony("reg:" + itoa64(user.ID))
	if !ok || c.userID != user.ID {
		return nil, huma.Error409Conflict("that took too long; start again")
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(in.Body.Credential)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity("the browser's answer could not be read")
	}
	w, err := a.loadWAUser(ctx, user)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	cred, err := wa.CreateCredential(w, c.session, parsed)
	if err != nil {
		a.Log.Info("passkey registration refused", "user", user.ID, "err", err)
		return nil, huma.Error422UnprocessableEntity("the passkey could not be verified")
	}
	data, err := json.Marshal(cred)
	if err != nil {
		return nil, huma.Error500InternalServerError("could not save the passkey", err)
	}
	p, err := a.Store.AddPasskey(ctx, user.ID, cred.ID, in.Body.Name, data)
	if err != nil {
		return nil, userErr(http.StatusConflict, err)
	}
	a.secondFactorProved(ctx) // registration requires user verification
	a.audit(ctx, user, "passkey.add", user.Email, p.Name)
	return &passkeyOut{Body: p}, nil
}

// registerPasskeyLogin registers signing in with a passkey.
func (a *App) registerPasskeyLogin(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "passkeyLoginBegin",
		Method:      "POST",
		Path:        "/auth/passkeys/login/begin",
		Summary:     "Start signing in with a passkey",
	}, a.passkeyLoginBegin)

	huma.Register(api, huma.Operation{
		OperationID: "passkeyLoginFinish",
		Method:      "POST",
		Path:        "/auth/passkeys/login/finish",
		Summary:     "Sign in with a passkey",
	}, a.passkeyLoginFinish)
}

// passkeyLoginBegin serves POST /auth/passkeys/login/begin.
func (a *App) passkeyLoginBegin(ctx context.Context, _ *struct{}) (*passkeyOptionsOut, error) {
	wa := a.webauthn()
	if wa == nil {
		return nil, errPasskeysOff()
	}
	if !a.limiter.allow("passkey:" + ipFrom(ctx)) {
		return nil, huma.Error429TooManyRequests("too many sign-in attempts, try again in a minute")
	}
	opts, session, err := wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, huma.Error500InternalServerError("could not start", err)
	}
	ticket := randomToken()
	a.keepCeremony("login:"+ticket, waCeremony{session: *session})
	out := &passkeyOptionsOut{}
	if out.Body.Options, err = json.Marshal(opts); err != nil {
		return nil, huma.Error500InternalServerError("could not start", err)
	}
	out.Body.Ticket = ticket
	return out, nil
}

// passkeyLoginFinish serves POST /auth/passkeys/login/finish.
func (a *App) passkeyLoginFinish(ctx context.Context, in *passkeyFinishIn) (*loginOut, error) {
	wa := a.webauthn()
	if wa == nil {
		return nil, errPasskeysOff()
	}
	c, ok := a.takeCeremony("login:" + in.Body.Ticket)
	if in.Body.Ticket == "" || !ok {
		return nil, huma.Error401Unauthorized("that took too long; try again")
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(in.Body.Credential)
	if err != nil {
		return nil, huma.Error401Unauthorized("the passkey could not be verified")
	}
	var who *waUser
	lookup := func(_, handle []byte) (webauthn.User, error) {
		user, err := a.Store.UserByWebAuthnHandle(ctx, handle)
		if err != nil {
			return nil, err
		}
		who, err = a.loadWAUser(ctx, user)
		return who, err
	}
	_, cred, err := wa.ValidatePasskeyLogin(lookup, c.session, parsed)
	if err != nil || who == nil {
		a.audit(ctx, store.User{}, "login.fail", "", "passkey not accepted")
		return nil, huma.Error401Unauthorized("the passkey could not be verified")
	}
	if cred.Authenticator.CloneWarning {
		// The signature counter went backwards: the key may have been copied.
		a.audit(ctx, who.u, "login.blocked", who.u.Email, "passkey sign counter went backwards (possible clone)")
		return nil, huma.Error401Unauthorized("this passkey looks copied, so it was refused; use another way to sign in")
	}
	data, err := json.Marshal(cred)
	if err != nil {
		return nil, huma.Error500InternalServerError("could not save the passkey", err)
	}
	if err := a.Store.UsePasskey(ctx, who.u.ID, cred.ID, data); err != nil {
		return nil, huma.Error401Unauthorized("the passkey could not be verified")
	}
	tok, err := a.newSession(ctx, who.u.ID, store.MethodPasskey)
	if err != nil {
		return nil, huma.Error500InternalServerError("could not create session", err)
	}
	a.fails.reset(who.u.Email)
	a.audit(ctx, who.u, "login.ok", who.u.Email, "passkey")
	return &loginOut{Body: a.loginUser(who.u, store.MethodPasskey), SetCookie: sessionCookies(ctx, tok, a.Store.SessionMax)}, nil
}

// registerPasskeyManagement registers listing, renaming and deleting passkeys.
func (a *App) registerPasskeyManagement(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "listPasskeys",
		Method:      "GET",
		Path:        "/auth/passkeys",
		Summary:     "Your passkeys",
	}, a.listPasskeys)

	huma.Register(api, huma.Operation{
		OperationID:   "renamePasskey",
		Method:        "PUT",
		Path:          "/auth/passkeys/{id}",
		Summary:       "Rename a passkey",
		DefaultStatus: 204,
	}, a.renamePasskey)

	huma.Register(api, huma.Operation{
		OperationID:   "deletePasskey",
		Method:        "DELETE",
		Path:          "/auth/passkeys/{id}",
		Summary:       "Remove a passkey",
		DefaultStatus: 204,
	}, a.deletePasskey)
}

// listPasskeys serves GET /auth/passkeys.
func (a *App) listPasskeys(ctx context.Context, _ *struct{}) (*passkeysOut, error) {
	user, err := requireUser(ctx)
	if err != nil {
		return nil, err
	}
	l, err := a.Store.ListPasskeys(ctx, user.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	return &passkeysOut{Body: l}, nil
}

// renamePasskey serves PUT /auth/passkeys/{id}.
func (a *App) renamePasskey(ctx context.Context, in *passkeyRenameIn) (*struct{}, error) {
	user, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.Store.RenamePasskey(ctx, user.ID, in.ID, in.Body.Name); err != nil {
		return nil, huma.Error404NotFound("passkey not found")
	}
	return nil, nil
}

// deletePasskey serves DELETE /auth/passkeys/{id}.
func (a *App) deletePasskey(ctx context.Context, in *passkeyIDIn) (*struct{}, error) {
	user, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	if a.mfaRequired(user) && !user.TOTPEnabled {
		l, err := a.Store.ListPasskeys(ctx, user.ID)
		if err != nil {
			return nil, huma.Error500InternalServerError("db error", err)
		}
		if err := a.keepsSecondFactor(user, false, len(l) > 1); err != nil {
			return nil, err
		}
	}
	if err := a.Store.DeletePasskey(ctx, user.ID, in.ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, huma.Error404NotFound("passkey not found")
		}
		return nil, userErr(http.StatusConflict, err)
	}
	a.audit(ctx, user, "passkey.delete", user.Email, in.ID[:min(len(in.ID), 16)])
	return nil, nil
}

func itoa64(n int64) string {
	return strconv.FormatInt(n, 10)
}

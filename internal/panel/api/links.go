package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/mail"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

// Password resets and invitations. Links carry their token in the URL
// fragment (#token=...), which browsers never send to a server or put in a
// Referer, so it cannot end up in access logs.

const (
	SignupInvite = "invite" // accounts only through an invitation (default)
	SignupOpen   = "open"   // anyone may create an account
)

type optionsOut struct {
	Body struct {
		// PasswordReset: "forgot password" works (email is set up).
		PasswordReset bool          `json:"password_reset"`
		Signup        string        `json:"signup" enum:"invite,open"`
		SSO           []ssoProvider `json:"sso" nullable:"false"`
		Passkeys      bool          `json:"passkeys"`
		// PanelName is what this panel calls itself.
		PanelName string `json:"panel_name"`
		// Setup: the panel has no account yet, so the web app opens first-run setup.
		Setup bool `json:"setup"`
	}
}

type forgotIn struct {
	Body struct {
		Email string `json:"email" format:"email" maxLength:"254"`
	}
}
type resetIn struct {
	Body struct {
		Token    string `json:"token" minLength:"20" maxLength:"100"`
		Password string `json:"password" minLength:"1" maxLength:"256"`
	}
}
type tokenIn struct {
	Body struct {
		Token string `json:"token" minLength:"20" maxLength:"100"`
	}
}
type (
	inviteOut  struct{ Body store.Invite }
	registerIn struct {
		Body struct {
			Token    string `json:"token,omitempty" maxLength:"100" doc:"invitation token; required unless sign-up is open"`
			Email    string `json:"email,omitempty" maxLength:"254" doc:"ignored with a token: the invited address is used"`
			Password string `json:"password" minLength:"1" maxLength:"256"`
		}
	}
)

type inviteCreateIn struct {
	Body struct {
		Email string `json:"email" format:"email" maxLength:"254"`
		Admin bool   `json:"admin,omitempty"`
	}
}
type serverInviteIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	Body struct {
		Email       string   `json:"email" format:"email" maxLength:"254"`
		Permissions []string `json:"permissions" minItems:"1"`
	}
}
type invitationResult struct {
	// Added: the email already had an account, so it was given access
	// straight away and no invitation was needed.
	Added  bool          `json:"added"`
	Invite *store.Invite `json:"invite,omitempty"`
	// Link to pass on yourself (shown once). Emailed: the panel also sent it.
	Link    string `json:"link,omitempty"`
	Emailed bool   `json:"emailed"`
}
type (
	invitationOut struct{ Body invitationResult }
	invitesOut    struct{ Body []store.Invite }
	inviteIDIn    struct {
		ID int64 `path:"id"`
	}
)

type serverInviteIDIn struct {
	UUID string `path:"uuid" pattern:"^[0-9a-f-]{36}$"`
	ID   int64  `path:"id"`
}

// link builds a link into the panel. Without a configured public URL it is
// relative, and the browser that shows it completes it.
func (a *App) link(path, token string) string {
	return strings.TrimRight(a.publicURL(), "/") + path + "#token=" + token
}

// mailOn reports whether the panel can email links: SMTP and a public URL
// (links in mail must never be built from a request's Host header).
func (a *App) mailOn() bool { return a.Mail != nil && a.publicURL() != "" }

// sendMail sends in the background, so how long a request takes never shows
// whether an email went out.
func (a *App) sendMail(m mail.Message) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := a.Mail.Send(ctx, m); err != nil {
			a.Log.Warn("could not send email", "subject", m.Subject, "err", err)
		}
	}()
}

func (a *App) registerLinks(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "authOptions",
		Method:      "GET",
		Path:        "/auth/options",
		Summary:     "Ways to sign in on this panel (public)",
	}, a.authOptions)

	huma.Register(api, huma.Operation{
		OperationID:   "forgotPassword",
		Method:        "POST",
		Path:          "/auth/forgot",
		Summary:       "Email a password reset link",
		Description:   "Always answers the same, whether or not the email has an account.",
		DefaultStatus: 202,
	}, a.forgotPassword)

	huma.Register(api, huma.Operation{
		OperationID:   "resetPassword",
		Method:        "POST",
		Path:          "/auth/reset",
		Summary:       "Set a new password with a reset link (signs out everywhere)",
		DefaultStatus: 204,
	}, a.resetPassword)

	huma.Register(api, huma.Operation{
		OperationID: "lookupInvite",
		Method:      "POST",
		Path:        "/auth/invite",
		Summary:     "What an invitation is for (public)",
	}, a.lookupInvite)

	huma.Register(api, huma.Operation{
		OperationID:   "register",
		Method:        "POST",
		Path:          "/auth/register",
		Summary:       "Create an account (signs you in)",
		DefaultStatus: 201,
	}, a.handleRegister)

	// ---- admin: account invitations ----

	a.registerInvites(api)
}

// handleRegister serves POST /auth/register.
func (a *App) handleRegister(ctx context.Context, in *registerIn) (*loginOut, error) {
	if !a.mailLimit.allow("ip:" + ipFrom(ctx)) {
		return nil, huma.Error429TooManyRequests("too many attempts, try again later")
	}
	body := in.Body
	if body.Token == "" && a.signup() != SignupOpen {
		return nil, huma.Error403Forbidden("this panel is invitation only")
	}
	if body.Token == "" && !strings.Contains(body.Email, "@") {
		return nil, huma.Error422UnprocessableEntity("enter your email address")
	}
	user, err := a.Store.Register(ctx, body.Token, body.Email, body.Password)
	if err != nil {
		return nil, userErr(http.StatusUnprocessableEntity, err)
	}
	a.audit(ctx, user, "account.register", user.Email, map[bool]string{true: "invited", false: "open sign-up"}[body.Token != ""])
	tok, err := a.newSession(ctx, user.ID, store.MethodRegister)
	if err != nil {
		return nil, huma.Error500InternalServerError("could not create session", err)
	}
	return &loginOut{Body: a.loginUser(user, store.MethodRegister), SetCookie: sessionCookies(ctx, tok, a.Store.SessionMax)}, nil
}

// authOptions serves GET /auth/options.
func (a *App) authOptions(ctx context.Context, _ *struct{}) (*optionsOut, error) {
	out := &optionsOut{}
	need, err := a.setupNeeded(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	out.Body.Setup = need
	out.Body.PanelName = a.panelName()
	out.Body.PasswordReset = a.mailOn()
	out.Body.Signup = a.signup()
	out.Body.SSO = a.ssoList()
	out.Body.Passkeys = a.passkeysOn()
	return out, nil
}

// forgotPassword serves POST /auth/forgot.
func (a *App) forgotPassword(ctx context.Context, in *forgotIn) (*struct{}, error) {
	if !a.mailOn() {
		return nil, huma.Error404NotFound("password reset by email is not set up on this panel; ask an administrator")
	}
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if !a.mailLimit.allow("ip:"+ipFrom(ctx)) || !a.mailLimit.allow("email:"+email) {
		return nil, huma.Error429TooManyRequests("too many reset requests, try again later")
	}
	user, err := a.Store.UserByEmail(ctx, email)
	if err != nil {
		a.audit(ctx, store.User{Email: email}, "password.reset.request", email, "no such account")
		// Same answer as for a real account: no account enumeration.
		return nil, nil //nolint:nilerr // see above
	}
	tok, err := a.Store.NewResetToken(ctx, user.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("could not make a link", err)
	}
	a.audit(ctx, user, "password.reset.request", email, "")
	a.sendMail(mail.Message{To: user.Email, Subject: "Reset your GamePanel password", Text: fmt.Sprintf(
		"Someone (hopefully you) asked to reset the password of %s.\n\nChoose a new password here within the next hour:\n%s\n\nIf it was not you, ignore this email: your password stays as it is.\n",
		user.Email, a.link("/reset", tok))})
	return nil, nil
}

// resetPassword serves POST /auth/reset.
func (a *App) resetPassword(ctx context.Context, in *resetIn) (*struct{}, error) {
	if !a.mailLimit.allow("ip:" + ipFrom(ctx)) {
		return nil, huma.Error429TooManyRequests("too many attempts, try again later")
	}
	user, err := a.Store.ResetPassword(ctx, in.Body.Token, in.Body.Password)
	if err != nil {
		return nil, userErr(http.StatusUnprocessableEntity, err)
	}
	a.fails.reset(user.Email)
	a.audit(ctx, user, "password.reset", user.Email, "all sessions signed out")
	return nil, nil
}

// lookupInvite serves POST /auth/invite.
func (a *App) lookupInvite(ctx context.Context, in *tokenIn) (*inviteOut, error) {
	if !a.mailLimit.allow("ip:" + ipFrom(ctx)) {
		return nil, huma.Error429TooManyRequests("too many attempts, try again later")
	}
	inv, err := a.Store.GetInvite(ctx, in.Body.Token)
	if err != nil {
		return nil, userErr(http.StatusNotFound, err)
	}
	return &inviteOut{Body: inv}, nil
}

// registerInvites registers account invitations and invitations onto a server.
func (a *App) registerInvites(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "createInvite",
		Method:        "POST",
		Path:          "/invites",
		Summary:       "Invite someone to make an account (admin)",
		DefaultStatus: 201,
	}, a.createInvite)
	huma.Register(api, huma.Operation{
		OperationID: "listInvites",
		Method:      "GET",
		Path:        "/invites",
		Summary:     "Pending account invitations (admin)",
	}, a.listInvites)
	huma.Register(api, huma.Operation{
		OperationID:   "deleteInvite",
		Method:        "DELETE",
		Path:          "/invites/{id}",
		Summary:       "Withdraw an account invitation (admin)",
		DefaultStatus: 204,
	}, a.deleteInvite)

	// ---- owners: invite onto a server ----
	huma.Register(api, huma.Operation{
		OperationID: "inviteToServer",
		Method:      "POST",
		Path:        "/servers/{uuid}/invites",
		Summary:     "Give someone access by email, inviting them if they have no account",
		Description: "If the email has an account it is added as a subuser at once (added: true). Otherwise an invitation is made: on sign-up the account gets these permissions.",
	}, a.inviteToServer)
	huma.Register(api, huma.Operation{
		OperationID: "listServerInvites",
		Method:      "GET",
		Path:        "/servers/{uuid}/invites",
		Summary:     "Pending invitations to a server",
	}, a.listServerInvites)
	huma.Register(api, huma.Operation{
		OperationID:   "deleteServerInvite",
		Method:        "DELETE",
		Path:          "/servers/{uuid}/invites/{id}",
		Summary:       "Withdraw an invitation to a server",
		DefaultStatus: 204,
	}, a.deleteServerInvite)
}

// createInvite serves POST /invites.
func (a *App) createInvite(ctx context.Context, in *inviteCreateIn) (*invitationOut, error) {
	user, err := requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	tok, inv, err := a.Store.NewInvite(ctx, in.Body.Email, user.ID, "", nil, in.Body.Admin)
	if err != nil {
		return nil, userErr(http.StatusConflict, err)
	}
	a.audit(ctx, user, "invite.create", inv.Email, map[bool]string{true: "admin", false: ""}[inv.IsAdmin])
	return a.deliverInvite(user, inv, tok, "")
}

// listInvites serves GET /invites.
func (a *App) listInvites(ctx context.Context, _ *struct{}) (*invitesOut, error) {
	if _, err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	l, err := a.Store.ListInvites(ctx, "")
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	return &invitesOut{Body: l}, nil
}

// deleteInvite serves DELETE /invites/{id}.
func (a *App) deleteInvite(ctx context.Context, in *inviteIDIn) (*struct{}, error) {
	user, err := requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.Store.DeleteInvite(ctx, "", in.ID); err != nil {
		return nil, huma.Error404NotFound("invitation not found")
	}
	a.audit(ctx, user, "invite.delete", strconv.FormatInt(in.ID, 10), "")
	return nil, nil
}

// inviteToServer serves POST /servers/{uuid}/invites.
func (a *App) inviteToServer(ctx context.Context, in *serverInviteIn) (*invitationOut, error) {
	user, srv, err := a.authorizeOwner(ctx, in.UUID)
	if err != nil {
		return nil, err
	}
	if _, err := a.Store.UserByEmail(ctx, in.Body.Email); err == nil {
		sub, err := a.Store.AddSubuser(ctx, srv.UUID, in.Body.Email, in.Body.Permissions)
		if err != nil {
			return nil, userErr(http.StatusUnprocessableEntity, err)
		}
		a.audit(ctx, user, "subuser.add", srv.UUID, sub.Email+" "+strings.Join(sub.Permissions, ","))
		return &invitationOut{Body: invitationResult{Added: true}}, nil
	}
	tok, inv, err := a.Store.NewInvite(ctx, in.Body.Email, user.ID, srv.UUID, in.Body.Permissions, false)
	if err != nil {
		if errors.Is(err, store.ErrAccountExists) {
			return nil, userErr(http.StatusConflict, err)
		}
		return nil, userErr(http.StatusUnprocessableEntity, err)
	}
	inv.ServerName = srv.Name
	a.audit(ctx, user, "invite.create", srv.UUID, inv.Email+" "+strings.Join(inv.Permissions, ","))
	return a.deliverInvite(user, inv, tok, srv.Name)
}

// listServerInvites serves GET /servers/{uuid}/invites.
func (a *App) listServerInvites(ctx context.Context, in *uuidIn) (*invitesOut, error) {
	_, srv, err := a.authorizeOwner(ctx, in.UUID)
	if err != nil {
		return nil, err
	}
	l, err := a.Store.ListInvites(ctx, srv.UUID)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	return &invitesOut{Body: l}, nil
}

// deleteServerInvite serves DELETE /servers/{uuid}/invites/{id}.
func (a *App) deleteServerInvite(ctx context.Context, in *serverInviteIDIn) (*struct{}, error) {
	user, srv, err := a.authorizeOwner(ctx, in.UUID)
	if err != nil {
		return nil, err
	}
	if err := a.Store.DeleteInvite(ctx, srv.UUID, in.ID); err != nil {
		return nil, huma.Error404NotFound("invitation not found")
	}
	a.audit(ctx, user, "invite.delete", srv.UUID, strconv.FormatInt(in.ID, 10))
	return nil, nil
}

// deliverInvite emails the link when it can and returns it either way.
func (a *App) deliverInvite(by store.User, inv store.Invite, tok, serverName string) (*invitationOut, error) {
	out := &invitationOut{Body: invitationResult{Invite: &inv, Link: a.link("/register", tok)}}
	if a.mailOn() {
		what := "an account on GamePanel"
		if serverName != "" {
			what = "access to the game server " + serverName
		}
		a.sendMail(mail.Message{To: inv.Email, Subject: "You are invited to GamePanel", Text: fmt.Sprintf(
			"%s invited you to %s.\n\nCreate your account here within 7 days:\n%s\n\nIf you did not expect this, ignore this email.\n", by.Email, what, out.Body.Link)})
		out.Body.Emailed = true
	}
	return out, nil
}

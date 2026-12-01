package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/eggs"
	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

// First-run setup: while the panel has no account, the web app sends every
// visitor to /setup. The person who installed the panel unlocks it with the
// one-time code from the panel's log (or `panel setup-code`), so a stranger
// who finds a fresh panel first cannot claim it.

// liveSettings are the settings that can change while the panel runs (first-
// run setup stores them). Read them with the accessors, never from Deps.
type liveSettings struct {
	PanelName, PublicURL, Signup, RequireMFA string
}

// DefaultPanelName is the name a panel shows until it is given one.
const DefaultPanelName = "GamePanel"

func (a *App) settings() liveSettings {
	if p := a.live.Load(); p != nil {
		return *p
	}
	return liveSettings{}
}

func (a *App) publicURL() string { return a.settings().PublicURL }
func (a *App) mfaPolicy() string { return a.settings().RequireMFA }
func (a *App) panelName() string {
	if n := a.settings().PanelName; n != "" {
		return n
	}
	return DefaultPanelName
}

func (a *App) signup() string {
	if a.settings().Signup == SignupOpen {
		return SignupOpen
	}
	return SignupInvite
}

// locked reports whether an environment variable fixes a setting.
func (a *App) locked(key string) bool { return slices.Contains(a.Locked, key) }

// ValidPublicURL reports whether u can be the panel's public address: http
// or https with a host, and no query or fragment. A path is allowed for a
// panel served below one.
func ValidPublicURL(u string) bool {
	p, err := url.Parse(u)
	return err == nil && (p.Scheme == "https" || p.Scheme == "http") && p.Host != "" && p.User == nil && p.RawQuery == "" && p.Fragment == "" && !p.ForceQuery
}

type setupSetting struct {
	Key    string `json:"key" enum:"panel_name,public_url,signup,require_mfa"`
	Value  string `json:"value"`
	Locked bool   `json:"locked" doc:"set by an environment variable, which wins over setup"`
}

type setupTemplate struct {
	ID          string `json:"id"`
	Game        string `json:"game"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type setupStateOut struct {
	Body struct {
		Needed    bool            `json:"needed" doc:"the panel has no account yet"`
		Settings  []setupSetting  `json:"settings" nullable:"false"`
		Templates []setupTemplate `json:"templates" nullable:"false"`
	}
}

type setupCodeIn struct {
	Body struct {
		Code string `json:"code" minLength:"1" maxLength:"64"`
	}
}

type setupIn struct {
	Body struct {
		Code     string `json:"code" minLength:"1" maxLength:"64"`
		Email    string `json:"email" format:"email" maxLength:"254"`
		Password string `json:"password" minLength:"12" maxLength:"256"`
		// Settings: only the ones not locked are used.
		PanelName  string   `json:"panel_name,omitempty" maxLength:"64"`
		PublicURL  string   `json:"public_url,omitempty" maxLength:"512"`
		Signup     string   `json:"signup,omitempty" doc:"invite or open"`
		RequireMFA string   `json:"require_mfa,omitempty" doc:"off, admins or all"`
		Templates  []string `json:"templates,omitempty" maxItems:"50" doc:"bundled game templates to install, by id"`
		Node       *struct {
			Name            string `json:"name" minLength:"1" maxLength:"64"`
			PortStart       int    `json:"port_start" minimum:"1024" maximum:"65535"`
			PortEnd         int    `json:"port_end" minimum:"1024" maximum:"65535"`
			MemoryMB        int64  `json:"memory_mb,omitempty" minimum:"0"`
			DiskMB          int64  `json:"disk_mb,omitempty" minimum:"0"`
			OverallocatePct int64  `json:"overallocate_pct,omitempty" minimum:"0" maximum:"1000"`
		} `json:"node,omitempty" doc:"the first node to register; leave out to add one later"`
	}
}

type setupOut struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      struct {
		User      store.User  `json:"user"`
		Node      *store.Node `json:"node,omitempty"`
		NodeToken string      `json:"node_token,omitempty" doc:"Shown once. Set as GAMEPANEL_NODE_TOKEN on the daemon."`
		Templates []string    `json:"templates" nullable:"false" doc:"names of the installed templates"`
	}
}

// setupNeeded reports whether the panel still has no account.
func (a *App) setupNeeded(ctx context.Context) (bool, error) {
	n, err := a.Store.CountUsers(ctx)
	return n == 0, err
}

// checkSetupCode answers like a sign-in would: rate limited per address,
// one message for every wrong code.
func (a *App) checkSetupCode(ctx context.Context, code string) error {
	ip := "setup:" + ipFrom(ctx)
	if a.limiter.over(ip) {
		return huma.Error429TooManyRequests("too many attempts, try again in a minute")
	}
	ok, err := a.Store.CheckSetupCode(ctx, code)
	if err != nil {
		return huma.Error500InternalServerError("db error", err)
	}
	if !ok {
		a.limiter.add(ip)
		if need, _ := a.setupNeeded(ctx); !need {
			return huma.Error409Conflict(store.ErrSetupDone.Error())
		}
		a.audit(ctx, store.User{}, "setup.code.fail", "", "")
		return huma.Error403Forbidden("that setup code is not right; it is in the panel's log, or run `panel setup-code`")
	}
	return nil
}

func (a *App) registerSetup(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "setupState", Method: "GET", Path: "/setup", Summary: "Whether first-run setup is open, and its defaults (public)"}, a.setupState)

	huma.Register(api, huma.Operation{
		OperationID:   "checkSetupCode",
		Method:        "POST",
		Path:          "/setup/check",
		Summary:       "Check a first-run setup code (public)",
		DefaultStatus: 204,
	}, a.handleCheckSetupCode)

	huma.Register(api, huma.Operation{
		OperationID: "completeSetup", Method: "POST", Path: "/setup", DefaultStatus: 201,
		Summary: "Finish first-run setup: make the first administrator and sign in (public, needs the setup code)",
	}, a.completeSetup)
}

// handleCheckSetupCode serves POST /setup/check.
func (a *App) handleCheckSetupCode(ctx context.Context, in *setupCodeIn) (*struct{}, error) {
	return nil, a.checkSetupCode(ctx, in.Body.Code)
}

// setupState answers GET /setup.
func (a *App) setupState(ctx context.Context, _ *struct{}) (*setupStateOut, error) {
	out := &setupStateOut{}
	need, err := a.setupNeeded(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("db error", err)
	}
	out.Body.Settings, out.Body.Templates = []setupSetting{}, []setupTemplate{}
	out.Body.Needed = need
	if !need {
		return out, nil
	}
	s := a.settings()
	for _, kv := range [][2]string{
		{store.SettingPanelName, s.PanelName},
		{store.SettingPublicURL, s.PublicURL},
		// "" = not chosen yet: the setup page starts from its own suggestion.
		{store.SettingSignup, s.Signup},
		{store.SettingRequireMFA, s.RequireMFA},
	} {
		out.Body.Settings = append(out.Body.Settings, setupSetting{Key: kv[0], Value: kv[1], Locked: a.locked(kv[0])})
	}
	bundled, err := eggs.List()
	if err != nil {
		return nil, huma.Error500InternalServerError("could not read the bundled templates", err)
	}
	for _, b := range bundled {
		egg, err := importPTDL(b.Raw)
		if err != nil {
			a.Log.Warn("bundled template does not import", "id", b.ID, "err", err)
			continue
		}
		out.Body.Templates = append(out.Body.Templates, setupTemplate{ID: b.ID, Game: b.Game, Name: egg.Name, Description: egg.Description})
	}
	return out, nil
}

// completeSetup answers POST /setup.
func (a *App) completeSetup(ctx context.Context, in *setupIn) (*setupOut, error) {
	if err := a.checkSetupCode(ctx, in.Body.Code); err != nil {
		return nil, err
	}
	body := in.Body
	f := store.FirstRun{Email: strings.ToLower(strings.TrimSpace(body.Email)), Password: body.Password, Settings: map[string]string{}}
	if !strings.Contains(f.Email, "@") {
		return nil, huma.Error422UnprocessableEntity("enter your email address")
	}
	next := a.settings()
	set := func(key, v string, dst *string) {
		if a.locked(key) || v == "" {
			return
		}
		f.Settings[key], *dst = v, v
	}
	name := strings.TrimSpace(body.PanelName)
	if utf8.RuneCountInString(name) > 64 {
		return nil, huma.Error422UnprocessableEntity("the panel name is at most 64 characters")
	}
	set(store.SettingPanelName, name, &next.PanelName)
	pub := strings.TrimRight(strings.TrimSpace(body.PublicURL), "/")
	if pub != "" && !a.locked(store.SettingPublicURL) && !ValidPublicURL(pub) {
		return nil, huma.Error422UnprocessableEntity("the panel address must start with https:// (or http://) and have no ? or #, such as https://panel.example.com")
	}
	set(store.SettingPublicURL, pub, &next.PublicURL)
	if body.Signup != "" && body.Signup != SignupInvite && body.Signup != SignupOpen {
		return nil, huma.Error422UnprocessableEntity("signup must be invite or open")
	}
	if !ValidMFAPolicy(body.RequireMFA) {
		return nil, huma.Error422UnprocessableEntity("require_mfa must be off, admins or all")
	}
	set(store.SettingSignup, body.Signup, &next.Signup)
	set(store.SettingRequireMFA, body.RequireMFA, &next.RequireMFA)

	if len(body.Templates) > 0 {
		bundled, err := eggs.List()
		if err != nil {
			return nil, huma.Error500InternalServerError("could not read the bundled templates", err)
		}
		for _, id := range body.Templates {
			i := slices.IndexFunc(bundled, func(x eggs.Bundled) bool { return x.ID == id })
			if i < 0 {
				return nil, huma.Error422UnprocessableEntity("no bundled template " + truncate(id, 60))
			}
			egg, err := importPTDL(bundled[i].Raw)
			if err != nil {
				return nil, userErr(http.StatusUnprocessableEntity, err)
			}
			f.Eggs = append(f.Eggs, egg)
		}
	}
	if n := body.Node; n != nil {
		f.Node = &store.FirstNode{
			Name: strings.TrimSpace(n.Name), PortStart: n.PortStart, PortEnd: n.PortEnd,
			MemoryMB: n.MemoryMB, DiskMB: n.DiskMB, OverPct: n.OverallocatePct,
		}
	}

	res, err := a.Store.CompleteSetup(ctx, f)
	if errors.Is(err, store.ErrSetupDone) {
		return nil, huma.Error409Conflict(err.Error())
	}
	if err != nil {
		return nil, userErr(http.StatusUnprocessableEntity, err)
	}
	a.live.Store(&next)
	user := res.Admin
	a.audit(ctx, user, "setup.complete", user.Email, "")
	for _, egg := range res.Eggs {
		a.audit(ctx, user, "egg.import", egg.Name, "first-run setup")
	}
	if res.Node != nil {
		a.audit(ctx, user, "node.create", res.Node.Name, "first-run setup")
	}
	tok, err := a.newSession(ctx, user.ID, store.MethodPassword)
	if err != nil {
		return nil, huma.Error500InternalServerError("could not create session", err)
	}
	out := &setupOut{SetCookie: sessionCookies(ctx, tok, a.Store.SessionMax)}
	out.Body.User = a.loginUser(user, store.MethodPassword)
	out.Body.Node, out.Body.NodeToken = res.Node, res.NodeToken
	out.Body.Templates = []string{}
	for _, egg := range res.Eggs {
		out.Body.Templates = append(out.Body.Templates, egg.Name)
	}
	return out, nil
}

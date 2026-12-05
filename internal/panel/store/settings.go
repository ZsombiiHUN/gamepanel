package store

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"strings"
)

// Setting keys a person can choose in the browser. Each has a GAMEPANEL_*
// environment variable that wins over it when set.
const (
	SettingPanelName  = "panel_name"  // GAMEPANEL_NAME
	SettingPublicURL  = "public_url"  // GAMEPANEL_PUBLIC_URL
	SettingSignup     = "signup"      // GAMEPANEL_SIGNUP
	SettingRequireMFA = "require_mfa" // GAMEPANEL_REQUIRE_MFA
)

// SettingKeys lists the settings in the order the setup page shows them.
var SettingKeys = []string{SettingPanelName, SettingPublicURL, SettingSignup, SettingRequireMFA}

// setupCodeKey holds the code that unlocks first-run setup. It is not a
// setting: Settings never returns it.
const setupCodeKey = "setup_code"

// ErrSetupDone means the panel already has an account, so first-run setup
// is closed.
var ErrSetupDone = userErr("this panel is already set up; sign in instead")

// Settings returns the stored panel settings (keys from SettingKeys).
func (s *Store) Settings(ctx context.Context) (map[string]string, error) {
	rows, err := s.RO.QueryContext(ctx, `SELECT key,value FROM settings WHERE key<>?`, setupCodeKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SetupCode returns the code that unlocks first-run setup, making one the
// first time. It returns "" once the panel has an account.
func (s *Store) SetupCode(ctx context.Context) (string, error) {
	n, err := s.CountUsers(ctx)
	if err != nil || n > 0 {
		return "", err
	}
	var code string
	err = s.RO.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, setupCodeKey).Scan(&code)
	if err == nil {
		return code, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	// Two panels starting at once on one database keep the first code.
	if _, err := s.exec(ctx, `INSERT OR IGNORE INTO settings(key,value) VALUES(?,?)`, setupCodeKey, newSetupCode()); err != nil {
		return "", err
	}
	err = s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, setupCodeKey).Scan(&code)
	return code, err
}

// CheckSetupCode reports whether code unlocks first-run setup. Case, spaces
// and dashes do not matter.
func (s *Store) CheckSetupCode(ctx context.Context, code string) (bool, error) {
	want, err := s.SetupCode(ctx)
	if err != nil || want == "" {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(normalizeSetupCode(code)), []byte(normalizeSetupCode(want))) == 1, nil
}

// setupAlphabet leaves out letters and digits that are easy to mix up
// (0/O, 1/I/L, 5/S, 8/B, 2/Z, U/V).
const setupAlphabet = "ACDEFGHJKMNPQRTWXY34679"

// newSetupCode returns a code such as "K7QM-XPAD-9RTC": 12 characters, about
// 54 bits, typed once by the person who installed the panel.
func newSetupCode() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	var sb strings.Builder
	for i, c := range b {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		// 256 % 23 leaves a slight bias towards the first letters; it costs
		// a fraction of a bit and the attempts are rate limited.
		sb.WriteByte(setupAlphabet[int(c)%len(setupAlphabet)])
	}
	return sb.String()
}

func normalizeSetupCode(c string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\t' {
			return -1
		}
		if r >= 'a' && r <= 'z' {
			return r - 'a' + 'A'
		}
		return r
	}, c)
}

// FirstRun is everything first-run setup makes.
type FirstRun struct {
	Email, Password string
	// Settings to store (keys from SettingKeys); "" values are skipped.
	Settings map[string]string
	Eggs     []Egg
	// Node, when set, is the first node to register.
	Node *FirstNode
}

// FirstNode is the node first-run setup registers.
type FirstNode struct {
	Name                      string
	PortStart, PortEnd        int
	MemoryMB, DiskMB, OverPct int64
}

// SetupResult is what CompleteSetup made.
type SetupResult struct {
	Admin     User
	Node      *Node
	NodeToken string
	Eggs      []Egg
}

// CompleteSetup makes the first administrator, stores the settings, adds the
// eggs and the node, and closes setup, all at once: either everything is
// made or nothing is. It fails with ErrSetupDone when an account exists,
// so two people finishing setup at the same moment cannot both get one.
func (s *Store) CompleteSetup(ctx context.Context, f FirstRun) (SetupResult, error) {
	if err := ValidatePassword(f.Password, f.Email); err != nil {
		return SetupResult{}, err
	}
	if n := f.Node; n != nil {
		if n.MemoryMB < 0 || n.DiskMB < 0 || n.OverPct < 0 || n.OverPct > 1000 {
			return SetupResult{}, userErr("capacity must not be negative; over-allocation 0 to 1000 percent")
		}
		if n.PortEnd < n.PortStart {
			return SetupResult{}, userErr("the last port must not be below the first")
		}
	}
	hash, err := hashPassword(ctx, f.Password)
	if err != nil {
		return SetupResult{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return SetupResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var res SetupResult
	r, err := tx.ExecContext(ctx, `INSERT INTO users(email,password_hash,is_admin,created_at)
		SELECT ?,?,1,? WHERE NOT EXISTS (SELECT 1 FROM users)`, f.Email, hash, now())
	if err != nil {
		return res, err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return res, ErrSetupDone
	}
	id, _ := r.LastInsertId()
	res.Admin = User{ID: id, Email: f.Email, IsAdmin: true}

	for _, k := range SettingKeys {
		v, ok := f.Settings[k]
		if !ok || v == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			return res, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key=?`, setupCodeKey); err != nil {
		return res, err
	}

	for _, e := range f.Eggs {
		e = eggDefaults(e)
		cols, err := eggRow(e)
		if err != nil {
			return res, err
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO eggs(`+eggInsertCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, append(cols, now())...)
		if err != nil {
			return res, err
		}
		e.ID, _ = r.LastInsertId()
		res.Eggs = append(res.Eggs, e)
	}

	if n := f.Node; n != nil {
		tok, h := NewToken()
		r, err := tx.ExecContext(ctx, `INSERT INTO nodes(name,token_hash,port_start,port_end,memory_mb,disk_mb,overallocate_pct,created_at) VALUES(?,?,?,?,?,?,?,?)`,
			n.Name, h, n.PortStart, n.PortEnd, n.MemoryMB, n.DiskMB, n.OverPct, now())
		if err != nil {
			return res, uniqueErr(err, "a node with that name already exists")
		}
		nid, _ := r.LastInsertId()
		res.Node = &Node{ID: nid, Name: n.Name, PortStart: n.PortStart, PortEnd: n.PortEnd, MemoryMB: n.MemoryMB, DiskMB: n.DiskMB, OverallocatePct: n.OverPct}
		res.NodeToken = tok
	}
	return res, tx.Commit()
}

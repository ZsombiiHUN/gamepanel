package store

import (
	"context"
	"errors"
)

type User struct {
	ID      int64  `json:"id"`
	Email   string `json:"email"`
	IsAdmin bool   `json:"is_admin"`
	// TOTPEnabled reports whether a second factor is required at sign-in.
	TOTPEnabled bool `json:"totp_enabled"`
	// MFARequired: the panel requires two factors of this account and the
	// current session did not use them, so only account security settings
	// can be used until a second factor is set up (see api.RequireMFA).
	MFARequired bool `json:"mfa_required"`
	// MFASignInAgain: as MFARequired, but the account already has a second
	// factor that this session did not use, so the only way on is to sign out
	// and sign in again with it.
	MFASignInAgain bool `json:"mfa_sign_in_again"`
	// SessionMFA: the session this request came with signed in with two
	// factors. HasPasskey: the account has at least one passkey.
	SessionMFA bool `json:"-"`
	HasPasskey bool `json:"-"`
	hash       string
}

// upgradeHash replaces a hash that is not Argon2id (an imported bcrypt one)
// once pw has been checked against it. A failure only means the next sign-in
// tries again, so it is logged and not returned.
func (s *Store) upgradeHash(ctx context.Context, userID int64, pw, enc string) {
	if !isBcrypt(enc) {
		return
	}
	hash, err := hashPassword(ctx, pw)
	if err != nil {
		if s.Log != nil {
			s.Log.Info("password hash not upgraded this time; the next sign-in tries again", "user", userID, "err", err)
		}
		return
	}
	// The WHERE on the old hash keeps a password change made in between.
	if _, err := s.exec(ctx, `UPDATE users SET password_hash=? WHERE id=? AND password_hash=?`, hash, userID, enc); err != nil && s.Log != nil {
		s.Log.Warn("upgrade password hash", "user", userID, "err", err)
	}
}

func (s *Store) CreateUser(ctx context.Context, email, password string, admin bool) (User, error) {
	if err := ValidatePassword(password, email); err != nil {
		return User{}, err
	}
	hash, err := hashPassword(ctx, password)
	if err != nil {
		return User{}, err
	}
	res, err := s.exec(ctx, `INSERT INTO users(email,password_hash,is_admin,created_at) VALUES(?,?,?,?)`,
		email, hash, admin, now())
	if err != nil {
		return User{}, err
	}
	id, _ := res.LastInsertId()
	return User{ID: id, Email: email, IsAdmin: admin}, nil
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	return count(ctx, s.RO, `SELECT COUNT(*) FROM users`)
}

func (s *Store) Login(ctx context.Context, email, password string) (User, error) {
	var u User
	err := s.RO.QueryRowContext(ctx, `SELECT id,email,is_admin,totp_enabled,EXISTS(SELECT 1 FROM passkeys p WHERE p.user_id=users.id),password_hash FROM users WHERE email=?`, email).
		Scan(&u.ID, &u.Email, &u.IsAdmin, &u.TOTPEnabled, &u.HasPasskey, &u.hash)
	if err != nil {
		// The same time as a real check, so the answer does not tell which emails have accounts.
		if _, err := checkPassword(ctx, password, dummyHash()); err != nil {
			return User{}, err
		}
		return User{}, userErr("invalid email or password")
	}
	if ok, err := checkPassword(ctx, password, u.hash); err != nil {
		return User{}, err
	} else if !ok {
		return User{}, userErr("invalid email or password")
	}
	s.upgradeHash(ctx, u.ID, password, u.hash)
	return u, nil
}

// ChangePassword verifies the current password, sets the new one, and revokes
// every session except keepToken (the caller's own).
func (s *Store) ChangePassword(ctx context.Context, userID int64, current, next, keepToken string) error {
	var enc, email string
	if err := s.RO.QueryRowContext(ctx, `SELECT password_hash,email FROM users WHERE id=?`, userID).Scan(&enc, &email); err != nil {
		if _, err := checkPassword(ctx, current, dummyHash()); err != nil {
			return err
		}
		return ErrBadPassword
	}
	// Check the current password first, so the policy message for the new one
	// is only shown to someone who has proved who they are.
	if ok, err := checkPassword(ctx, current, enc); err != nil {
		return err
	} else if !ok {
		return ErrBadPassword
	}
	p, err := s.PreparePassword(ctx, next, email)
	if err != nil {
		return err
	}
	return s.SetPassword(ctx, userID, p, keepToken)
}

// PreparedPassword is a new password that passed the policy, already hashed.
type PreparedPassword struct{ hash string }

// PreparePassword checks pw against the policy for the account's email and
// hashes it. Hashing can fail with ErrBusy, so a caller that spends
// something to change a password (a one-time code) prepares it first.
func (s *Store) PreparePassword(ctx context.Context, pw, email string) (PreparedPassword, error) {
	if err := ValidatePassword(pw, email); err != nil {
		return PreparedPassword{}, err
	}
	hash, err := hashPassword(ctx, pw)
	return PreparedPassword{hash}, err
}

// SetPassword stores a prepared password and revokes every session except
// keepToken (the caller's own).
func (s *Store) SetPassword(ctx context.Context, userID int64, p PreparedPassword, keepToken string) error {
	if p.hash == "" {
		return errors.New("password not prepared")
	}
	if _, err := s.exec(ctx, `UPDATE users SET password_hash=? WHERE id=?`, p.hash, userID); err != nil {
		return err
	}
	return s.DeleteOtherSessions(ctx, userID, keepToken)
}

// GetUser loads an account by id.
func (s *Store) GetUser(ctx context.Context, id int64) (User, error) {
	var u User
	err := s.RO.QueryRowContext(ctx, `SELECT id,email,is_admin,totp_enabled FROM users WHERE id=?`, id).Scan(&u.ID, &u.Email, &u.IsAdmin, &u.TOTPEnabled)
	return u, nf(err)
}

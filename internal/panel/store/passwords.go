package store

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

// argon2id with RFC 9106 parameters: t=3, m=64MiB, p=4.
const (
	argT, argM, argP, argKey = 3, 64 * 1024, 4, 32
)

// argonParams returns the cost the password hashes use. Test binaries use the
// smallest cost argon2 allows: the suites create and sign in hundreds of users,
// and at full cost (slower still under -race) the hashing took a quarter of
// their CPU time. testing.Testing is false in every binary but a test's, so the
// panel always hashes at full cost.
// maxHashLen bounds a stored hash's length, so a corrupt row cannot make
// argon2 derive a huge key.
const maxHashLen = 1024

func argonParams() (passes, memory uint32, threads uint8) {
	if testing.Testing() {
		return 1, 8, 1
	}
	return argT, argM, argP
}

// Password length limits, in characters (not bytes, so non-Latin scripts
// get the same minimum). The cap stops a huge password being used to burn CPU.
const (
	MinPasswordLen = 12
	MaxPasswordLen = 256
)

// ValidatePassword enforces the password policy (ASVS v5.0.0-6.2.1, 6.2.4,
// 6.2.5, 6.2.9, 6.2.11 and 6.2.12): a length range, no composition rules, and
// no password that is known to be common or leaked, or that is built from the
// account's own email address or the site's name. See docs/asvs.md.
func ValidatePassword(pw, email string) error {
	if n := utf8.RuneCountInString(pw); n < MinPasswordLen || n > MaxPasswordLen {
		return userErrf("password must be %d to %d characters", MinPasswordLen, MaxPasswordLen)
	}
	if isCommonPassword(pw) {
		return userErr("this password is too common (it appears in lists of leaked passwords); choose another")
	}
	// A password that is mostly the account name or the site's name is the
	// first thing a targeted guesser tries: refuse it when what is left after
	// removing that word would be too short to pass on its own.
	lower := strings.ToLower(pw)
	local, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(email)), "@")
	if mostly(lower, local) {
		return userErr("the password is too close to your email address")
	}
	if mostly(lower, "gamepanel") {
		return userErr("the password is too close to the name of this site")
	}
	return nil
}

func mostly(pw, word string) bool {
	if utf8.RuneCountInString(word) < 4 || !strings.Contains(pw, word) {
		return false
	}
	return utf8.RuneCountInString(strings.ReplaceAll(pw, word, "")) < MinPasswordLen
}

func hashPassword(pw string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	t, m, p := argonParams()
	key := argon2.IDKey([]byte(pw), salt, t, m, p, argKey)
	return fmt.Sprintf("argon2id$%x$%x", salt, key)
}

func checkPassword(pw, enc string) bool {
	if isBcrypt(enc) {
		return checkBcrypt(pw, enc)
	}
	parts := strings.SplitN(enc, "$", 3)
	if len(parts) != 3 || parts[0] != "argon2id" {
		return false
	}
	salt, err1 := hex.DecodeString(parts[1])
	key, err2 := hex.DecodeString(parts[2])
	if err1 != nil || err2 != nil || len(key) == 0 || len(key) > maxHashLen {
		return false
	}
	t, m, p := argonParams()
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(key))) //nolint:gosec // G115: len(key) <= maxHashLen, checked above
	return subtle.ConstantTimeCompare(got, key) == 1
}

// Accounts imported from Pterodactyl keep the bcrypt hash Laravel stored
// ("$2y$10$..."), so their owners sign in with the password they already
// have. bcrypt is only ever checked, never written: the first sign-in that
// passes replaces the hash with an Argon2id one (upgradeHash).

// maxBcryptCost bounds the cost of a stored bcrypt hash, so a corrupt or
// planted row cannot make one sign-in take minutes (cost 31 is 2^31 rounds).
// Laravel's default is 10 and its docs never go past 12.
const maxBcryptCost = 14

// bcryptMaxPassword is how many bytes of a password bcrypt reads. PHP's
// password_verify ignores the rest, so a longer password set in Pterodactyl
// is checked the same way here; the Argon2id hash that replaces it covers
// the whole password.
const bcryptMaxPassword = 72

func isBcrypt(enc string) bool {
	return strings.HasPrefix(enc, "$2a$") || strings.HasPrefix(enc, "$2b$") || strings.HasPrefix(enc, "$2y$")
}

func checkBcrypt(pw, enc string) bool {
	if len(enc) > maxHashLen {
		return false
	}
	cost, err := bcrypt.Cost([]byte(enc))
	if err != nil || cost > maxBcryptCost {
		return false
	}
	b := []byte(pw)
	if len(b) > bcryptMaxPassword {
		b = b[:bcryptMaxPassword]
	}
	return bcrypt.CompareHashAndPassword([]byte(enc), b) == nil
}

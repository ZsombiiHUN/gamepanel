package store

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"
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

// Each Argon2id hash holds argM (64 MiB) of memory and keeps argP threads
// busy while it runs. Nothing used to limit how many ran at once: twenty
// sign-ups at the same moment took the panel past 2 GB, on a machine that is
// often also running the game servers. hashSlots lets a few hashes run at a
// time and queues the rest; more would not finish sooner anyway, since each
// one already keeps argP cores busy.
var hashSlots = make(chan struct{}, hashConcurrency(runtime.GOMAXPROCS(0)))

// hashConcurrency is how many hashes may run at once on a machine with procs
// usable cores: one per argP cores, between 1 and 4 (64 to 256 MiB).
func hashConcurrency(procs int) int {
	return min(max(procs/argP, 1), 4)
}

// hashWait is the longest a password waits for a slot. Past it the request
// fails with ErrBusy instead of piling up behind a flood of sign-ins.
var hashWait = 15 * time.Second

// ErrBusy is returned when every hash slot stayed taken for hashWait.
var ErrBusy = userErr("the panel is busy checking other passwords; try again in a moment")

// argon2id runs one hash in a slot, freeing the memory it used once the last
// hash of a burst is done.
func argon2id(ctx context.Context, pw, salt []byte, keyLen uint32) ([]byte, error) {
	t := time.NewTimer(hashWait)
	defer t.Stop()
	select {
	case hashSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-t.C:
		return nil, ErrBusy
	}
	defer release()
	passes, memory, threads := argonParams()
	key := argon2.IDKey(pw, salt, passes, memory, threads, keyLen)
	// The 64 MiB block is garbage now. Collecting it straight away lets the
	// next hash reuse the memory; left to the runtime's own pace, a burst of
	// sign-ins grew the panel by twice as much again before a collection
	// ran. Measured with 50 sign-ups at once: peak 158 MiB instead of 412,
	// and the burst finished sooner. A collection costs a millisecond or two
	// next to a hash's hundred.
	runtime.GC()
	return key, nil
}

// The Go runtime keeps memory it has freed for a while in case it is needed
// again, so after a burst of sign-ins the panel stayed at its peak for
// minutes. Once no hash has run for hashIdle, release hands the 64 MiB
// blocks back to the system.
const hashIdle = 2 * time.Second

var hashIdleTimer struct {
	sync.Mutex
	t *time.Timer
}

func release() {
	<-hashSlots
	if testing.Testing() {
		return
	}
	hashIdleTimer.Lock()
	defer hashIdleTimer.Unlock()
	if hashIdleTimer.t == nil {
		hashIdleTimer.t = time.AfterFunc(hashIdle, freeIfIdle)
		return
	}
	hashIdleTimer.t.Reset(hashIdle)
}

func freeIfIdle() {
	if len(hashSlots) == 0 {
		debug.FreeOSMemory()
	}
}

func hashPassword(ctx context.Context, pw string) (string, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := argon2id(ctx, []byte(pw), salt, argKey)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("argon2id$%x$%x", salt, key), nil
}

// noPassword is stored for an account made without a password (single sign-on,
// or a shop that sends a set-password link). No password matches it. It used
// to be the hash of a random secret, which cost a full hash for nothing.
const noPassword = "!"

// checkPassword reports whether pw matches enc. A hash it cannot read
// (noPassword, or a corrupt row) is still checked against dummyHash, so the
// answer takes as long as a real one and does not tell that the account
// exists without a password.
func checkPassword(ctx context.Context, pw, enc string) (bool, error) {
	if isBcrypt(enc) {
		return checkBcrypt(pw, enc), nil
	}
	salt, key, ok := parseHash(enc)
	if !ok {
		_, err := checkPassword(ctx, pw, dummyHash())
		return false, err
	}
	got, err := argon2id(ctx, []byte(pw), salt, uint32(len(key))) //nolint:gosec // G115: len(key) <= maxHashLen, checked in parseHash
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, key) == 1, nil
}

func parseHash(enc string) (salt, key []byte, ok bool) {
	parts := strings.SplitN(enc, "$", 3)
	if len(parts) != 3 || parts[0] != "argon2id" {
		return nil, nil, false
	}
	salt, err1 := hex.DecodeString(parts[1])
	key, err2 := hex.DecodeString(parts[2])
	if err1 != nil || err2 != nil || len(key) == 0 || len(key) > maxHashLen {
		return nil, nil, false
	}
	return salt, key, true
}

// dummyHash is checked when there is no real hash to check (an unknown email,
// an account without a password), so every answer takes the same time and
// does not tell which accounts exist. It is made the first time it is needed,
// not when the program starts: command-line tools that never check a password
// no longer spend a hash on it.
var dummyHash = sync.OnceValue(func() string {
	salt := make([]byte, 16)
	rand.Read(salt)
	passes, memory, threads := argonParams()
	return fmt.Sprintf("argon2id$%x$%x", salt, argon2.IDKey([]byte("dummy-password-for-timing"), salt, passes, memory, threads, argKey))
})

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

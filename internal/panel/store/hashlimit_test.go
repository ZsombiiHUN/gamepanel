package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestHashConcurrency(t *testing.T) {
	t.Parallel()
	for procs, want := range map[int]int{1: 1, 2: 1, 4: 1, 8: 2, 12: 3, 16: 4, 64: 4} {
		if got := hashConcurrency(procs); got != want {
			t.Errorf("%d cores: %d hashes at once, want %d", procs, got, want)
		}
	}
}

// Not parallel: it takes every hash slot, which would stall the other tests.
func TestHashWaitsForASlot(t *testing.T) {
	for range cap(hashSlots) {
		hashSlots <- struct{}{}
	}
	freed := false
	free := func() {
		if !freed {
			freed = true
			for range cap(hashSlots) {
				<-hashSlots
			}
		}
	}
	defer free()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := hashPassword(ctx, "a-long-enough-password"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("all slots taken, request gone: %v, want the context's error", err)
	}

	old := hashWait
	hashWait = 50 * time.Millisecond
	if _, err := checkPassword(context.Background(), "pw", dummyHash()); !errors.Is(err, ErrBusy) {
		hashWait = old
		t.Fatalf("all slots taken for longer than hashWait: %v, want ErrBusy", err)
	}
	hashWait = old // the full wait: whenever the slots are freed, the hash gets one

	done := make(chan error, 1)
	go func() {
		_, err := hashPassword(context.Background(), "a-long-enough-password")
		done <- err
	}()
	free()
	if err := <-done; err != nil {
		t.Fatalf("slot freed, hash still failed: %v", err)
	}
}

func TestAccountWithoutPasswordCannotSignIn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := open(t)
	acct, err := s.CreateAccount(ctx, NewAccount{Email: "nopw@b.co"})
	if err != nil {
		t.Fatal(err)
	}
	if got := storedHash(t, s, acct.ID); got != noPassword {
		t.Fatalf("stored %q, want the no-password marker", got)
	}
	for _, pw := range []string{"", noPassword, "a-long-enough-password"} {
		if _, err := s.Login(ctx, "nopw@b.co", pw); err == nil {
			t.Fatalf("signed in with %q", pw)
		}
	}
}

// A prepared password is checked against the policy and hashed before
// anything is spent on the change; SetPassword then only stores it.
func TestPreparedPasswordChange(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := open(t)
	u, err := s.CreateUser(ctx, "prep@b.co", "first-long-password-1", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PreparePassword(ctx, "short", u.Email); err == nil {
		t.Fatal("a password failing the policy was prepared")
	}
	if err := s.SetPassword(ctx, u.ID, PreparedPassword{}, ""); err == nil {
		t.Fatal("an unprepared password was stored")
	}
	p, err := s.PreparePassword(ctx, "second-long-password-2", u.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPassword(ctx, u.ID, p, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, u.Email, "second-long-password-2"); err != nil {
		t.Fatalf("new password refused: %v", err)
	}
}

package api

import (
	"errors"
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ZsombiiHUN/gamepanel/internal/panel/store"
)

// A password that could not be checked because too many were queued is a
// 503 the client may retry, not the caller's status and not a wrong password.
func TestHashBusyIs503(t *testing.T) {
	t.Parallel()
	for _, err := range []error{hashBusy(store.ErrBusy), userErr(http.StatusUnprocessableEntity, store.ErrBusy)} {
		var se huma.StatusError
		if !errors.As(err, &se) || se.GetStatus() != http.StatusServiceUnavailable {
			t.Fatalf("busy answered %v, want 503", err)
		}
		var hs huma.HeadersError
		if !errors.As(err, &hs) || hs.GetHeaders().Get("Retry-After") == "" {
			t.Fatal("busy answer has no Retry-After")
		}
	}
	if hashBusy(store.ErrBadPassword) != nil || hashBusy(nil) != nil {
		t.Fatal("other errors are not busy")
	}
}

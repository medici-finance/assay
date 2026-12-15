package deskkit

import (
	"testing"
	"time"
)

// The life bound reaches the in-process memo as well as the cache: an entry whose expiry is
// too near or unknown is minted again, and the bound ends when the caller restores it.
// regression: #8395
func TestMemoHonorsMinLife(t *testing.T) {
	calls, _ := countingMinter(t)
	lookup := func() {
		t.Helper()
		if _, _, err := RoleTokenForOwner("reviewer", "acct-life"); err != nil {
			t.Fatalf("lookup: %v", err)
		}
	}
	lookup() // the stub writes no .expires, so its expiry is the reuse-window estimate
	restore := RequireRoleTokenLife(2 * time.Hour)
	lookup()
	restore()
	lookup()
	if got := calls(); got != 2 {
		t.Fatalf("minter ran %d times, want 2: once cold and once under the bound", got)
	}
}

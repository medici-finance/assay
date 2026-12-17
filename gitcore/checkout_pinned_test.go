package gitcore

import (
	"os"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore/gittest"
)

// A pinned checkout names one remote-tracking ref, its pin, however many the source has;
// CheckoutLocalCommit keeps copying them all for its own callers.
// regression: #9101
func TestCheckoutPinnedRefsOnly(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	f := gittest.NewFixture(t)
	sha := f.CommitFile(t, "pin.txt", "pin\n", "fixture")
	for _, args := range [][]string{
		{"update-ref", "refs/remotes/origin/main", sha},
		{"update-ref", "refs/remotes/origin/feature", sha},
		{"update-ref", "refs/remotes/upstream/main", sha},
	} {
		if _, err := f.Git(args...); err != nil {
			t.Fatal(err)
		}
	}
	remoteRefs := func(dest string) []string {
		t.Helper()
		out, err := (&gittest.Fixture{Dir: dest}).Git("for-each-ref", "--format=%(refname)", "refs/remotes/")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Fields(out)
	}

	pinned := t.TempDir()
	if err := CheckoutPinnedCommit(f.Dir, pinned, sha, "refs/remotes/origin/main"); err != nil {
		t.Fatal(err)
	}
	if got := remoteRefs(pinned); len(got) != 1 || got[0] != "refs/remotes/origin/main" {
		t.Fatalf("pinned checkout remote refs = %v, want only refs/remotes/origin/main", got)
	}
	r, err := Open(pinned)
	if err != nil {
		t.Fatal(err)
	}
	if head, err := r.Resolve("HEAD"); err != nil || head.String() != sha {
		t.Fatalf("pinned checkout HEAD = %v (err=%v), want %s", head, err, sha)
	}

	full := t.TempDir()
	if err := CheckoutLocalCommit(f.Dir, full, sha, "refs/remotes/origin/main"); err != nil {
		t.Fatal(err)
	}
	if got := remoteRefs(full); len(got) != 3 {
		t.Fatalf("CheckoutLocalCommit remote refs = %v, want all three of the source's", got)
	}
}

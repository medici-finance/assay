package gitcore

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore/gittest"
)

// A fetch reports every value the remote advertised, moved or not, and nothing when one
// of them could not be applied.
//
// regression: #5353
func TestFetchReceived(t *testing.T) {
	root := t.TempDir()
	server, work := filepath.Join(root, "server"), filepath.Join(root, "work")
	gitIn(t, root, "init", "-q", "-b", "main", server)
	gitIn(t, server, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "one")
	gitIn(t, server, "branch", "topic")
	gitIn(t, root, "init", "-q", "-b", "main", work)
	repo, err := Open(work)
	if err != nil {
		t.Fatal(err)
	}
	var got []ReceivedRef
	calls := 0
	fetch := func(spec string) error {
		got = nil
		return repo.Fetch(FetchOpts{URL: server, RefSpecs: []string{spec}, Received: func(refs []ReceivedRef) { got = refs; calls++ }})
	}
	head := strings.TrimSpace(mustGitOut(t, server, "rev-parse", "HEAD"))
	for range 2 {
		if err := fetch("+refs/heads/*:refs/remotes/origin/*"); err != nil || len(got) != 2 || got[0] != (ReceivedRef{"refs/remotes/origin/main", head}) {
			t.Fatalf("%v %v", got, err)
		}
	}
	gitIn(t, work, "update-ref", "refs/heads/topic", strings.TrimSpace(mustGitOut(t, work, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit-tree", head+"^{tree}", "-m", "made here")))
	if err := fetch("refs/heads/topic:refs/heads/topic"); err == nil || got != nil || calls != 2 {
		t.Fatalf("a refused fetch reported %v (%v)", got, err)
	}
}

// What counts is how the whole fetch ends. A fetch that only warns of a lock it waited for in
// vain has stored every value and reports it. One that could not write a ref another process
// holds, or that fails afterwards while it clears its staging refs, reports nothing.
//
// regression: #5353
func TestFetchReceivedFollowsTheResult(t *testing.T) {
	const moved = "refs/remotes/origin/main"
	for _, tc := range []struct {
		name, file, content string
		advance, reported   bool
	}{
		{"leftover packed-refs lock", "packed-refs.lock", "", true, true},
		{"ref held by another process", moved + ".lock", "", true, false},
		{"staging refs cannot be cleared", "packed-refs", strings.Repeat("1", 40) + " refs/heads/cut", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shortLockWaits(t)
			origin := gittest.NewFixture(t)
			work := cloneFixture(t, origin.Dir)
			if err := openFixture(t, work).Fetch(FetchOpts{URL: origin.Dir, RefSpecs: []string{trackingSpec}}); err != nil {
				t.Fatal(err)
			}
			if tc.advance { // otherwise nothing is left to write, and only the clearing can fail
				gitIn(t, origin.Dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "next")
			}
			head := strings.TrimSpace(mustGitOut(t, origin.Dir, "rev-parse", "HEAD"))
			path := filepath.Join(work.Dir, ".git", filepath.FromSlash(tc.file))
			before, _ := os.ReadFile(path) // packed-refs may hold refs already
			writeTestFile(t, path, string(before)+tc.content)
			calls, warned := 0, 0
			var got []ReceivedRef
			err := openFixture(t, work).Fetch(FetchOpts{
				URL: origin.Dir, RefSpecs: []string{trackingSpec},
				Warn:     func(string) { warned++ },
				Received: func(refs []ReceivedRef) { got = refs; calls++ },
			})
			if (err == nil) != tc.reported || (warned == 1) != tc.reported {
				t.Fatalf("Fetch = %v with %d warnings", err, warned)
			}
			if !tc.advance && !strings.Contains(err.Error(), "drop staged refs") {
				t.Fatalf("Fetch = %v, want it to fail while clearing the staging refs", err)
			}
			if !tc.reported {
				if calls != 0 {
					t.Errorf("a failed fetch reported %v", got)
				}
				return
			}
			if calls != 1 || !slices.Contains(got, ReceivedRef{moved, head}) {
				t.Errorf("reported %v in %d calls, want %s at %s", got, calls, moved, head)
			}
		})
	}
}

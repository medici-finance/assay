package gitcore

import (
	"path/filepath"
	"strings"
	"testing"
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

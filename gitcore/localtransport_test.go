package gitcore

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	gitproto "github.com/go-git/go-git/v5/plumbing/transport/git"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"

	"github.com/medici-finance/assay/gitcore/gittest"
)

// A fetch, a listing and a tree fetch from a local origin — as a bare path, as a checkout
// path and as a file:// URL — start no process at all, under an environment that carries
// git configuration a child would honour. Removing the init() that installs localTransport
// puts go-git's exec-based file client back and this goes red on the first stand-in start.
func TestFileFetchStartsNoChild(t *testing.T) {
	origin := gittest.NewFixture(t)
	sha := origin.CommitFile(t, "a.txt", "a\n", "a")
	bare := filepath.Join(t.TempDir(), "origin.git")
	if out, err := exec.Command("git", "clone", "-q", "--bare", origin.Dir, bare).CombinedOutput(); err != nil {
		t.Fatalf("clone --bare: %v: %s", err, out)
	}
	work := gittest.NewFixture(t)

	logPath := gittest.StandInLocalTransport(t, true)
	gittest.HostileGitEnv(t)

	for _, url := range []string{bare, origin.Dir, "file://" + bare} {
		repo, err := Open(work.Dir)
		if err != nil {
			t.Fatal(err)
		}
		ferr := repo.Fetch(FetchOpts{URL: url, RefSpecs: []string{"+refs/heads/*:refs/remotes/o/*"}, Force: true})
		gittest.AssertNoChild(t, logPath, "Fetch "+url)
		if ferr != nil {
			t.Fatalf("Fetch(%s): %v", url, ferr)
		}

		refs, lerr := List(ListOpts{URL: url})
		gittest.AssertNoChild(t, logPath, "List "+url)
		if lerr != nil || len(refs) == 0 {
			t.Fatalf("List(%s) = %d refs, %v", url, len(refs), lerr)
		}

		_, terr := FetchTree(TreeOpts{URL: url, RefSpecs: fetchTreeSpecs, Commit: sha}, t.TempDir())
		gittest.AssertNoChild(t, logPath, "FetchTree "+url)
		if terr != nil {
			t.Fatalf("FetchTree(%s): %v", url, terr)
		}
	}
	repo, _ := Open(work.Dir)
	if got, err := repo.Resolve("refs/remotes/o/main"); err != nil || got.String() != sha {
		t.Fatalf("fetched refs/remotes/o/main = %v, %v; want %s", got, err, sha)
	}
}

// The protocol table every gitcore transport verb resolves a scheme through holds, for each
// scheme, a client that starts no process: the in-process local transport for file, and
// go-git's pure-Go clients for the network schemes. A scheme (re)installed with go-git's
// exec-based file client — or any client not on this list — fails here, naming the scheme.
func TestFileProtocolIsInProcess(t *testing.T) {
	inProcess := map[transport.Transport]bool{
		localTransport{}:       true,
		http.DefaultClient:     true,
		ssh.DefaultClient:      true,
		gitproto.DefaultClient: true,
	}
	for scheme, tr := range client.Protocols {
		if !inProcess[tr] {
			t.Errorf("scheme %q is served by %T, which is not a known in-process client", scheme, tr)
		}
	}
	if _, ok := client.Protocols["file"].(localTransport); !ok {
		t.Errorf("scheme \"file\" is served by %T, want the in-process localTransport", client.Protocols["file"])
	}
}

func TestLocalGitDirShapes(t *testing.T) {
	origin := gittest.NewFixture(t)
	bare := filepath.Join(t.TempDir(), "o.git")
	if out, err := exec.Command("git", "clone", "-q", "--bare", origin.Dir, bare).CombinedOutput(); err != nil {
		t.Fatalf("clone --bare: %v: %s", err, out)
	}
	cases := map[string]string{
		origin.Dir:                       filepath.Join(origin.Dir, ".git"),
		bare:                             bare,
		strings.TrimSuffix(bare, ".git"): bare,
	}
	for in, want := range cases {
		got, err := localGitDir(in)
		if err != nil || filepath.Clean(got) != filepath.Clean(want) {
			t.Errorf("localGitDir(%s) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := localGitDir(filepath.Join(t.TempDir(), "absent")); err != transport.ErrRepositoryNotFound {
		t.Errorf("localGitDir(absent) err = %v, want ErrRepositoryNotFound", err)
	}
}

// CheckedOutBranches sees the branch of EVERY worktree — the main checkout and each linked
// one — from any of them, and nothing for a detached HEAD.
func TestCheckedOutBranchesAllWorktrees(t *testing.T) {
	main := gittest.NewFixture(t)
	for _, args := range [][]string{{"branch", "side"}, {"branch", "other"}} {
		if _, err := main.Git(args...); err != nil {
			t.Fatal(err)
		}
	}
	linked := filepath.Join(t.TempDir(), "linked")
	if _, err := main.Git("worktree", "add", "-q", linked, "side"); err != nil {
		t.Fatal(err)
	}
	detached := filepath.Join(t.TempDir(), "detached")
	if _, err := main.Git("worktree", "add", "-q", "--detach", detached, "other"); err != nil {
		t.Fatal(err)
	}
	mainHead, _ := main.Git("symbolic-ref", "HEAD")
	want := []string{strings.TrimSpace(mainHead), "refs/heads/side"}
	if want[0] > want[1] {
		want[0], want[1] = want[1], want[0]
	}
	for _, from := range []string{main.Dir, linked, detached} {
		got, err := CheckedOutBranches(from)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("CheckedOutBranches(from %s) = %v, %v; want %v", filepath.Base(from), got, err, want)
		}
	}
}

// A fetch from a local origin that borrows its objects must leave a complete branch, also
// when the client's own tip is a commit the origin only borrows and the history behind that
// tip is not there to subtract: absent in a shallow client, lost from the borrowed store, or
// held one borrowed store further down. git itself is the judge of "complete".
//
// regression: class borrowed-have-closure
func TestFetchBorrowedHaves(t *testing.T) {
	commits := func(t *testing.T, dir string, names ...string) {
		t.Helper()
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(dir, n), []byte(n+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			gitIn(t, dir, "add", n)
			gitIn(t, dir, "commit", "-q", "-m", n)
		}
	}
	borrow := func(t *testing.T, from string) string {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "borrower")
		gitIn(t, "", "clone", "-q", "--shared", from, dir)
		return dir
	}
	source := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		gitIn(t, dir, "init", "-q", "-b", "main")
		commits(t, dir, "one", "two", "three", "four")
		return dir
	}
	// Each case returns an origin with a branch feat, and a client whose tip is borrowed there.
	cases := map[string]func(t *testing.T) (origin, client string){
		"shallow client": func(t *testing.T) (string, string) {
			origin, client := borrow(t, source(t)), filepath.Join(t.TempDir(), "client")
			gitIn(t, origin, "checkout", "-q", "-b", "feat", "main~2")
			commits(t, origin, "feat")
			gitIn(t, "", "clone", "-q", "--depth", "1", "--single-branch", "-b", "main", "file://"+filepath.ToSlash(origin), client)
			return origin, client
		},
		"lost ancestor": func(t *testing.T) (string, string) {
			src := source(t)
			origin, client := borrow(t, src), filepath.Join(t.TempDir(), "client")
			gitIn(t, "", "clone", "-q", "--no-local", "-b", "main", origin, client)
			gitIn(t, origin, "checkout", "-q", "--orphan", "feat")
			commits(t, origin, "feat")
			lost := strings.TrimSpace(mustGitOut(t, src, "rev-parse", "main~2"))
			if err := os.Remove(filepath.Join(src, ".git", "objects", lost[:2], lost[2:])); err != nil {
				t.Fatal(err)
			}
			return origin, client
		},
		"nested store": func(t *testing.T) (string, string) {
			middle := borrow(t, source(t))
			commits(t, middle, "five")
			origin, client := borrow(t, middle), filepath.Join(t.TempDir(), "client")
			gitIn(t, "", "clone", "-q", "--no-local", "-b", "main", origin, client)
			gitIn(t, origin, "checkout", "-q", "--orphan", "feat")
			gitIn(t, origin, "rm", "-rfq", ".")
			commits(t, origin, "feat")
			return origin, client
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			origin, client := setup(t)
			tip := strings.TrimSpace(mustGitOut(t, client, "rev-parse", "HEAD"))
			if err := gitErrIn(origin, "cat-file", "-e", tip); err != nil {
				t.Fatalf("COULD-NOT-CHECK: the origin cannot read the client's tip: %v", err)
			}
			if _, err := os.Stat(filepath.Join(origin, ".git", "objects", tip[:2], tip[2:])); err == nil {
				t.Fatal("COULD-NOT-CHECK: the origin stores the client's tip itself")
			}
			repo, err := Open(client)
			if err != nil {
				t.Fatal(err)
			}
			if err := repo.Fetch(FetchOpts{URL: origin, RefSpecs: []string{"+refs/heads/feat:refs/remotes/o/feat"}}); err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if out, err := gitOut(client, "rev-list", "--objects", "refs/remotes/o/feat"); err != nil {
				t.Errorf("the fetched branch is incomplete: %v: %s", err, out)
			}
			if out, err := gitOut(client, "fsck", "--full"); err != nil {
				t.Errorf("git fsck after the fetch: %v: %s", err, out)
			}
		})
	}
}

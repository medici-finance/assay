package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const (
	boardTip      = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	boardTipMoved = "cccccccccccccccccccccccccccccccccccccccc"
)

func gitAt(t *testing.T, root, stdin string, args ...string) string {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	c.Stdin = strings.NewReader(stdin)
	out, err := c.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// staleRound is a batch of n runs whose homes stand at n different commits, behind a branch that
// changed files board files since.
func staleRound(t *testing.T, n, files int) (r *round, board []string) {
	t.Helper()
	var briefs []string
	for i := range n {
		briefs = append(briefs, fmt.Sprintf("%02d", 14+i))
	}
	r = newRound(t, briefs...)
	for i, e := range r.entries {
		gitAt(t, e.Root, "", "init", "-q")
		gitAt(t, e.Root, "", "add", "-A")
		gitAt(t, e.Root, "", "commit", "-q", "-m", fmt.Sprint("home ", i))
	}
	for i := range files {
		name := fmt.Sprintf("docs/streams/other/brief-%03d-x.md", i)
		board = append(board, name)
		r.f.setFile(name, fmt.Sprint("brief ", i))
	}
	r.f.cmpFiles = freshFiles(board...)
	r.f.commitSHAs = map[string]string{"main": boardTip}
	decisionGateBranchBoardFn = decisionGateBranchBoard
	return r, board
}

func (r *round) boardReads(board []string) (n int) {
	for _, in := range r.f.reads {
		if slices.Contains(board, in.File) {
			n++
		}
	}
	return n
}

func (r *round) calls() int { return len(r.f.reads) + len(r.f.cmpCalls) + r.f.getCommitCalls }

// TestBatchReadsTheBoardOnce is the request ceiling of a batch: ten runs read the 40 changed board
// files once between them, preparation and write window together, and cost little more than one.
func TestBatchReadsTheBoardOnce(t *testing.T) {
	one, board := staleRound(t, 1, 40)
	one.land(deskkit.ExitOK)
	one.landed(one.targets...)
	single := one.calls()
	if got := one.boardReads(board); got != 40 {
		t.Errorf("one run read board files %d times, want 40: once each", got)
	}

	ten, board := staleRound(t, 10, 40)
	ten.land(deskkit.ExitOK)
	ten.landed(ten.targets...)
	if got := ten.boardReads(board); got != 40 {
		t.Errorf("ten runs read board files %d times, want 40: once each", got)
	}
	t.Logf("reads: one run %d, ten runs %d", single, ten.calls())
	if extra := ten.calls() - single; extra > 9*7 {
		t.Errorf("nine more runs cost %d more reads (%d against %d), want at most 7 each", extra, ten.calls(), single)
	}
}

// TestBatchSeesTheBranchMove: which commit the branch stands at is asked again in the write
// window, and the board there is read, not remembered.
func TestBatchSeesTheBranchMove(t *testing.T) {
	r, board := staleRound(t, 2, 8)
	r.lint = func(_ string, with []string) []string {
		if len(with) == 1 { // the last judgement of the preparation
			r.f.commitSHAs["main"] = boardTipMoved
			r.f.setFile(board[3], "somebody moved the gate")
		}
		return nil
	}
	r.land(deskkit.ExitRefused)
	r.nothing()
	r.says("the target branch's board changed between preparation and the write window")
	if !slices.ContainsFunc(r.f.reads, func(in deskkit.ReadFileInput) bool { return in.File == board[3] && in.Ref == boardTipMoved }) {
		t.Error("the moved branch's board was not read at its new commit")
	}
}

// TestBoardReadFromTheHomesObjects: a blob the forge lists at the tip is taken from the home when
// the home holds those bytes, whatever the home would replace them by. One that it lacks, one
// whose bytes are damaged and one that is no plain file are asked of the forge, which words any
// refusal.
func TestBoardReadFromTheHomesObjects(t *testing.T) {
	fake, _ := setupFake(t)
	fg := deskkit.OutboundChecked(fake, "verifier")
	fr := deskkit.ForgeRepo{Owner: "example-org", Name: "tracker"}
	root, _ := freshHome(t)
	fake.commitSHAs = map[string]string{"main": boardTip}
	var names []string
	var entries []deskkit.TreeEntry
	for i := range 12 {
		name, body := fmt.Sprintf("docs/streams/other/brief-%02d-x.md", i), fmt.Sprint("brief ", i, "\n")
		names = append(names, name)
		fake.setFile(name, body)
		oid := gitAt(t, root, body, "hash-object", "-w", "--stdin")
		if i == 1 {
			gitAt(t, root, "", "replace", oid, gitAt(t, root, "not what the forge holds\n", "hash-object", "-w", "--stdin"))
		}
		if i == 2 {
			oid = strings.Repeat("d", 40) // not fetched here
		}
		if i == 3 { // another blob's bytes under this one's id
			other := gitAt(t, root, "planted\n", "hash-object", "-w", "--stdin")
			raw, err := os.ReadFile(filepath.Join(root, ".git", "objects", other[:2], other[2:]))
			if err != nil {
				t.Fatal(err)
			}
			at := filepath.Join(root, ".git", "objects", oid[:2], oid[2:])
			_ = os.Remove(at)
			if err := os.WriteFile(at, raw, 0o444); err != nil {
				t.Fatal(err)
			}
		}
		entries = append(entries, blob(name, oid))
	}
	fake.cmpFiles = freshFiles(names...)
	listed := serveTrees(t, boardTrees{"*": {"docs/streams": entries}}, nil)
	edits, err := decisionGateBranchBoard(fg, fr, root, "main", "docs/streams/x/README.md")
	if err != nil || len(edits) != 12 {
		t.Fatalf("%d edits, %v", len(edits), err)
	}
	for i, e := range edits {
		if want := fmt.Sprint("brief ", i, "\n"); e.Path != names[i] || string(e.Content) != want {
			t.Errorf("edit %d is %s %q, want %q", i, e.Path, e.Content, want)
		}
	}
	var asked []string
	for _, in := range fake.reads {
		asked = append(asked, in.File)
	}
	slices.Sort(asked)
	if !slices.Equal(asked, names[2:4]) || len(*listed) != 2 {
		t.Errorf("asked the forge for %v and listed %v, want the missing and the damaged file and two directories", asked, *listed)
	}

	entries[5].Mode = "120000"
	fake.fileKinds = map[string]string{names[5]: deskkit.FileKindSymlink}
	if _, err := decisionGateBranchBoard(fg, fr, root, "main", "docs/streams/x/README.md"); err == nil || !strings.Contains(err.Error(), names[5]+" at main") || !strings.Contains(err.Error(), "not a plain file") {
		t.Errorf("a link on the board: %v", err)
	}
}

// TestBoardReadFailureIsNotKept: a read that failed is made again, never answered from memory.
func TestBoardReadFailureIsNotKept(t *testing.T) {
	r := newBoardReads()
	key := boardKey{"example-org/tracker", boardTip, "x"}
	asked := 0
	ask := func() (*deskkit.FileContent, error) {
		if asked++; asked == 1 {
			return nil, errors.New("rate limited")
		}
		return &deskkit.FileContent{Exists: true}, nil
	}
	if _, err := kept(r, r.files, key, ask); err == nil {
		t.Fatal("the first read's error was lost")
	}
	for range 2 {
		if got, err := kept(r, r.files, key, ask); err != nil || !got.Exists {
			t.Fatalf("%v %v", got, err)
		}
	}
	if asked != 2 {
		t.Errorf("asked %d times, want 2", asked)
	}
	// A branch name, or a short id, may mean another commit next time.
	for range 2 {
		_, _ = kept(r, r.files, boardKey{"example-org/tracker", "main", "x"}, ask)
	}
	if asked != 4 {
		t.Errorf("an answer at a branch name was kept (asked %d times, want 4)", asked)
	}
}

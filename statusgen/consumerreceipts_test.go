package main

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/consumerreceipt"
	"github.com/medici-finance/assay/statusgen/evaluation"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

// regression: graph-execution/45 — `statusgen receipt` exits 0 only when the receipt
// reached its reader: an outcome whose write failed is could-not-check (exit 2).
func TestPrintReceiptOutcomeWriteFailure(t *testing.T) {
	o := consumerreceipt.Outcome{Receipt: &consumerreceipt.Receipt{}}
	for _, jsonOut := range []bool{false, true} {
		if got := printReceiptOutcome(failingWriter{}, o, jsonOut); got != 2 {
			t.Errorf("json=%v: a receipt whose write failed exited %d, want 2", jsonOut, got)
		}
	}
}

// regression: graph-execution/45 — --consumer-receipts --forge arms the deriver for
// every evaluator reader; --drive-snapshot, offline by contract, refuses the flag.
func TestArmConsumerReceipts(t *testing.T) {
	for _, c := range []struct {
		name                           string
		receipts, forge, driveSnapshot bool
		armed, refused                 bool
	}{
		{"flag off", false, true, false, false, false},
		{"offline", true, false, false, false, false},
		{"with forge", true, true, false, true, false},
		{"drive snapshot", true, true, true, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			prev := receiptDeriverForRun
			receiptDeriverForRun = nil
			t.Cleanup(func() { receiptDeriverForRun = prev })
			err := armConsumerReceipts(c.receipts, c.forge, c.driveSnapshot)
			if (err != nil) != c.refused {
				t.Fatalf("err = %v, want refused=%v", err, c.refused)
			}
			if (receiptDeriverForRun != nil) != c.armed {
				t.Errorf("deriver armed = %v, want %v", receiptDeriverForRun != nil, c.armed)
			}
		})
	}
}

// regression: graph-execution/45 — main arms --consumer-receipts before any single-root
// sub-command exits: --flow once exited ahead of the arming and derived nothing.
func TestConsumerReceiptsArmedBeforeExits(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var body *ast.BlockStmt
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == "main" && fn.Recv == nil {
			body = fn.Body
		}
	}
	if body == nil {
		t.Fatal("main.go has no func main")
	}
	var rootAt, armAt token.Pos
	type exit struct {
		name string
		pos  token.Pos
	}
	var exits []exit
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if id, ok := x.Lhs[0].(*ast.Ident); ok && id.Name == "root" && rootAt == 0 {
				rootAt = x.Pos()
			}
		case *ast.CallExpr:
			fn, ok := x.Fun.(*ast.Ident)
			if !ok {
				return true
			}
			switch {
			case fn.Name == "armConsumerReceipts" && armAt == 0:
				armAt = x.Pos()
			case fn.Name == "exitProcess" && len(x.Args) == 1:
				if inner, ok := x.Args[0].(*ast.CallExpr); ok {
					if id, ok := inner.Fun.(*ast.Ident); ok && strings.HasPrefix(id.Name, "run") {
						exits = append(exits, exit{id.Name, x.Pos()})
					}
				}
			}
		}
		return true
	})
	if rootAt == 0 || armAt == 0 {
		t.Fatalf("main.go: root assignment at %v, armConsumerReceipts call at %v; want both", rootAt, armAt)
	}
	checked := 0
	for _, e := range exits {
		if e.pos < rootAt {
			continue
		}
		checked++
		if e.pos < armAt {
			t.Errorf("%s exits at %s, before --consumer-receipts is armed at %s", e.name, fset.Position(e.pos), fset.Position(armAt))
		}
	}
	if checked == 0 {
		t.Fatal("no single-root sub-command exit found after the root assignment")
	}
}

// rxProducerRel is the producer brief's repository path in the rxRepo tree.
const rxProducerRel = "docs/streams/hx/brief-01-b01.md"

// rxRepo is a committed git tree on main whose producer hx/01 hands off to
// hx/02. The config home is empty, so no reviewer is bound and the delivery
// resolver stops before any forge read: a derive that gets past the producer
// read ends at delivery-unreadable.
func rxRepo(t *testing.T) string {
	t.Helper()
	requireTool(t, "git")
	isolateGit(t)
	root := hxTree(t, "brief-v2",
		hxRow{"01", "implemented", "", hxHandoffs("hx/02")},
		hxRow{"02", "todo", `"hx/01"`, ""})
	runGit(t, root, "init", "-q", "-b", "main")
	runGit(t, root, "add", "-A")
	runGitEnv(t, root, nil, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "fixture")
	t.Cleanup(scanReloadConfig)
	t.Setenv("HOME", t.TempDir())
	t.Setenv(scanEnvTrustedBotSlugs, "")
	scanReloadConfig()
	return root
}

// rxRootCases are the --root spellings that name the same tree: the
// default `.` from its top, a relative subpath from its parent, and the
// absolute path that always worked.
func rxRootCases(root string) []struct{ name, cwd, arg string } {
	return []struct{ name, cwd, arg string }{
		{"dot", root, "."},
		{"relative subpath", filepath.Dir(root), filepath.Base(root)},
		{"absolute", filepath.Dir(root), root},
	}
}

// regression: #8647 — a relative --root (the default `.` included) read the
// producer brief as outside the repository: producer-unreadable.
func TestReceiptRelativeRoot(t *testing.T) {
	root := rxRepo(t)
	for _, c := range rxRootCases(root) {
		t.Run(c.name, func(t *testing.T) {
			t.Chdir(c.cwd)
			useDeriver(t, nil)
			s := rxStream(t, c.arg)
			in, out := liveReceiptInput(s, "01", "hx/02")
			if out != nil {
				t.Fatalf("--root %s: could-not-check %s — %s", c.arg, out.CouldNotCheck, out.Why)
			}
			if in.ProducerPath != rxProducerRel {
				t.Errorf("--root %s: producer path %q, want %q", c.arg, in.ProducerPath, rxProducerRel)
			}
			var stdout, stderr bytes.Buffer
			code := runReceipt([]string{"--root", c.arg, "--producer", "hx/01", "--consumer", "hx/02"}, &stdout, &stderr)
			if code != 2 || !strings.HasPrefix(stdout.String(), "could-not-check delivery-unreadable") {
				t.Errorf("statusgen receipt --root %s: exit %d, %q (stderr %q); want exit 2 at delivery-unreadable",
					c.arg, code, stdout.String(), stderr.String())
			}
		})
	}
}

// regression: #8647 — --eligibility --consumer-receipts --forge reads the
// same live deriver, and its handoff edge read producer-unreadable too.
func TestReceiptObserveRelRoot(t *testing.T) {
	root := rxRepo(t)
	for _, c := range rxRootCases(root) {
		t.Run(c.name, func(t *testing.T) {
			t.Chdir(c.cwd)
			useDeriver(t, nil)
			if err := armConsumerReceipts(true, true, false); err != nil {
				t.Fatal(err)
			}
			streams, _, err := loadHydratedStreams(c.arg)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := observeReceipts(streams)[evaluation.ReceiptKey("hx/01", "hx/02")]
			if !ok {
				t.Fatalf("--root %s: no observation for hx/01 -> hx/02", c.arg)
			}
			if got.State != evaluation.StateCouldNotCheck || got.Reason != "delivery-unreadable" {
				t.Errorf("--root %s: observation %+v; want could-not-check delivery-unreadable", c.arg, got)
			}
		})
	}
}

// regression: #8647 — relUnder takes a path relative to the working
// directory against an absolute top, and still refuses one outside it.
func TestRelUnderRelativePath(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "repo", "docs", "b.md")
	outside := filepath.Join(root, "other.md")
	for _, p := range []string{inside, outside} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	top, err := filepath.EvalSymlinks(filepath.Join(root, "repo"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	if rel, err := relUnder(top, filepath.Join("repo", "docs", "b.md")); err != nil || rel != "docs/b.md" {
		t.Errorf("relUnder(top, relative inside) = %q, %v; want docs/b.md", rel, err)
	}
	if rel, err := relUnder("repo", filepath.Join("repo", "docs", "b.md")); err != nil || rel != "docs/b.md" {
		t.Errorf("relUnder(relative top, relative inside) = %q, %v; want docs/b.md", rel, err)
	}
	if rel, err := relUnder(top, "other.md"); err == nil {
		t.Errorf("relUnder(top, relative outside) = %q, nil; want an outside refusal", rel)
	}
}

// rxCommitsSeen records the pathspec the delivery resolver asks history for.
type rxCommitsSeen struct {
	*fakeFlipSource
	rel string
}

func (r *rxCommitsSeen) CommitsTouching(root, relPath string, limit int) ([]string, error) {
	r.rel = relPath
	return nil, nil
}

// regression: #8647 — decideModelFlip given an absolute root and a path
// relative to the working directory read history at the raw path.
func TestModelFlipMixedRelRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "repo")
	t.Chdir(parent)
	s := &Stream{Name: "hx", Repo: "example-org/example-app", Root: root, Dir: filepath.Join(root, "docs", "streams", "hx")}
	src := &rxCommitsSeen{fakeFlipSource: afSource()}
	decideModelFlip(root, s, filepath.Join("repo", "docs", "streams", "hx", "brief-01-b01.md"), "hx/01", "",
		briefFilesOf(&BriefFile{}), src, ghReviewer(afReviewer))
	if src.rel != rxProducerRel {
		t.Errorf("history read at %q, want %q", src.rel, rxProducerRel)
	}
}

// rxStream loads the tree at root and returns stream hx.
func rxStream(t *testing.T, root string) *Stream {
	t.Helper()
	for _, s := range hxLoad(t, root) {
		if s.Name == "hx" {
			return s
		}
	}
	t.Fatalf("no stream hx under %s", root)
	return nil
}

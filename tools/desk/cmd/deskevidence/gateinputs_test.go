package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// gateRun is one landing with the real pin and a statusgen that judges on one thing, an approval.
type gateRun struct {
	t        *testing.T
	root     string
	approval string          // the file with it
	limits   []time.Duration // of each child
	locked   []bool          // whether the audit lock was held when it started
	between  func()          // happens after preparation, just before the audit lock is taken
	land     func() (code, writes int)
	said     func() string
}

// asked is what the children were asked: "judge" or "compare".
func (g *gateRun) asked() []string {
	raw, _ := os.ReadFile(g.approval + ".asked")
	return strings.Fields(string(raw))
}

// gatePaths are the landings that a decision gate judges.
var gatePaths = map[string]func(t *testing.T) *gateRun{
	"evidence file": func(t *testing.T) *gateRun {
		f, errBuf := setupFake(t)
		root := committed(t, pwRoot(t, f))
		return &gateRun{root: root, said: errBuf.String, land: func() (int, int) { return pwLanding(t, f, "--root", root) }}
	},
	"run record": func(t *testing.T) *gateRun {
		f, errBuf := setupFake(t)
		args, _, _ := runCase{}.landing(t, f)
		root := args[slices.Index(args, "--root")+1]
		committed(t, root)
		return &gateRun{root: root, said: errBuf.String, land: func() (int, int) { return pwRun(f, args) }}
	},
	"batch": func(t *testing.T) *gateRun {
		r := newRound(t, "14", "15")
		for _, e := range r.entries {
			committed(t, e.Root)
		}
		// Homes of the same second keep their order, so the last one judges.
		return &gateRun{root: r.entries[1].Root, said: func() string { return r.out.String() + r.err.String() }, land: func() (int, int) {
			var entries []string
			for _, e := range r.entries {
				entries = append(entries, `{"run_record":"`+e.RunRecord+`","root":"`+e.Root+`"}`)
			}
			manifest := filepath.Join(t.TempDir(), "round.json")
			r.write(manifest, "["+strings.Join(entries, ",")+"]")
			code := run([]string{"batch", "example-org/tracker", "--manifest", manifest})
			return code, len(r.f.writes)
		}}
	},
}

func eachGatePath(t *testing.T, test func(t *testing.T, g *gateRun)) {
	for name, set := range gatePaths {
		t.Run(name, func(t *testing.T) {
			g := set(t)
			g.t, g.approval = t, filepath.Join(t.TempDir(), "approval")
			g.approve("ada approves")
			fakeStatusgenOnPath(t, `kind= inputs=
while [ $# -gt 0 ]; do
  case "$1" in --decision-gate) kind=judge ;; gate-inputs) kind=compare ;; --inputs) inputs=$2 ;; esac
  shift
done
echo $kind >> '`+g.approval+`.asked'
[ -f '`+g.approval+`' ] || { echo "the forge does not answer"; exit 2; }
if [ $kind = judge ]; then cp '`+g.approval+`' "$inputs"; exit 0; fi
cmp -s '`+g.approval+`' "$inputs" || { echo "CHANGED — the approval"; exit 1; }
echo "unchanged: all of it"`)
			decisionGateDiffFn, decisionGateSameFn = decisionGateDiffAt, decisionGateSame
			lockGranted = func(lock string, _ time.Duration) {
				if between := g.between; lock == "audit" && between != nil {
					g.between = nil
					between()
				}
			}
			withLimit = func(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
				g.limits, g.locked = append(g.limits, d), append(g.locked, !probeAuditLock(t))
				return context.WithCancel(ctx)
			}
			t.Cleanup(func() { lockGranted, withLimit = nil, context.WithTimeout })
			test(t, g)
		})
	}
}

func (g *gateRun) approve(text string) {
	g.t.Helper()
	if err := os.WriteFile(g.approval, []byte(text), 0o600); err != nil {
		g.t.Fatal(err)
	}
}

// The whole check runs while nobody waits for the audit lock, and may take longer than the write window has.
//
// regression: #10475
func TestSlowGateLands(t *testing.T) {
	const slow = 3 * 77 * time.Second // three times the slowest that was seen
	eachGatePath(t, func(t *testing.T, g *gateRun) {
		record := withLimit
		withLimit = func(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
			ctx, cancel := record(ctx, d)
			if !g.locked[len(g.locked)-1] && d < slow {
				cancel() // the simulated clock: this judgement takes so long
			}
			return ctx, cancel
		}
		if code, writes := g.land(); code != deskkit.ExitOK || writes != 1 {
			t.Fatalf("exit %d with %d writes: %s", code, writes, g.said())
		}
		asked := g.asked()
		if len(asked) < 2 || slices.Index(asked, "compare") != len(asked)-1 {
			t.Fatalf("statusgen was asked to %v, want one comparison, last", asked)
		}
		for i, kind := range asked {
			if g.locked[i] != (kind == "compare") {
				t.Errorf("%s ran with the audit lock held: %v", kind, g.locked[i])
			}
			if kind == "compare" && g.limits[i] != decisionGateWindowLimit() {
				t.Errorf("the write window waits %s for its child, want %s", g.limits[i], decisionGateWindowLimit())
			}
		}
	})
}

// regression: #10475
func TestGateInputChangedRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		change func(g *gateRun)
		code   int
		says   string
	}{
		"the approval is withdrawn":  {func(g *gateRun) { g.approve("") }, deskkit.ExitRefused, "CHANGED — the approval"},
		"the approval is unreadable": {func(g *gateRun) { _ = os.Remove(g.approval) }, deskkit.ExitUnverifiable, "does not answer"},
		"the home moved": {func(g *gateRun) {
			flGit(g.t, g.root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "more")
		}, deskkit.ExitRefused, "not the one that was judged"},
		"a board file": {func(*gateRun) {
			decisionGateBranchBoardFn = func(deskkit.Forge, deskkit.ForgeRepo, string, string, string) ([]boardEdit, error) {
				return []boardEdit{{Path: "docs/streams/x/README.md", Content: []byte("moved")}}, nil
			}
		}, deskkit.ExitRefused, "the target branch's board"},
		"the branch is unreadable": {func(*gateRun) {
			decisionGateBranchBoardFn = func(deskkit.Forge, deskkit.ForgeRepo, string, string, string) ([]boardEdit, error) {
				return nil, deskkit.Unverifiable("no tip", nil)
			}
		}, deskkit.ExitUnverifiable, "no tip"},
	} {
		t.Run(name, func(t *testing.T) {
			eachGatePath(t, func(t *testing.T, g *gateRun) {
				g.between = func() { c.change(g) }
				if code, writes := g.land(); code != c.code || writes != 0 {
					t.Fatalf("exit %d with %d writes, want %d and none: %s", code, writes, c.code, g.said())
				}
				if !strings.Contains(g.said(), c.says) {
					t.Errorf("%q is not in what it says: %s", c.says, g.said())
				}
			})
		})
	}
}

// regression: #10475
func TestEndlessGateIsStopped(t *testing.T) {
	eachGatePath(t, func(t *testing.T, g *gateRun) {
		fakeStatusgenOnPath(t, "exec sleep 600")
		old := decisionGateLimit
		decisionGateLimit, withLimit = 100*time.Millisecond, context.WithTimeout
		t.Cleanup(func() { decisionGateLimit = old })
		code, writes := g.land()
		if code != deskkit.ExitUnverifiable || writes != 0 || !strings.Contains(g.said(), "was killed — could-not-check") {
			t.Fatalf("exit %d with %d writes: %s", code, writes, g.said())
		}
	})
}

// Only a comparison that says so is "nothing changed".
//
// regression: #10475
func TestNoPinIsCouldNotCheck(t *testing.T) {
	root := committed(t, t.TempDir())
	pin, err := gatePin(root, "a", nil, false, []byte("A"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	whole := &judgement{pin: pin, receipt: []byte("x")}
	same := func(j *judgement, content string, with ...boardEdit) error {
		return decisionGateSame(root, "a", nil, false, []byte(content), nil, childOptions{judged: j, with: with})
	}
	fakeStatusgenOnPath(t, `echo "unchanged: all of it"`)
	if err := same(whole, "A"); err != nil {
		t.Fatal(err)
	}
	for _, j := range []*judgement{nil, {}, {pin: pin}, {receipt: []byte("x")}} {
		wantUnverifiable(t, same(j, "A"))
	}
	for _, err := range []error{same(whole, "B"), same(whole, "A", boardEdit{Path: "b"})} {
		if deskkit.ExitCodeOf(err) != deskkit.ExitRefused {
			t.Errorf("another write: %v", err)
		}
	}
	for _, script := range []string{"exit 0", "exit 1", "exit 2", "echo 'CHANGED — x'", `echo "unchanged: x"; exit 1`, "echo 'unknown command gate-inputs'; exit 2"} {
		fakeStatusgenOnPath(t, script)
		wantUnverifiable(t, same(whole, "A"))
	}
	fakeStatusgenOnPath(t, "exit 0") // one that knows no --inputs, or lost it
	_, err = decisionGateDiffAt(root, "a", nil, false, []byte("A"), nil, childOptions{judged: &judgement{}})
	wantUnverifiable(t, err)
}

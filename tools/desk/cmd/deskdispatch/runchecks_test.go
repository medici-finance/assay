package main

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func TestRunChecks(t *testing.T) {
	const brief = "docs/streams/example-stream/brief-14-x.md"
	work := strings.Repeat("a", 40)
	for name, c := range map[string]struct {
		plain    bool
		version  int
		admitted error
		exit     string
		want     int
		ran      bool
		says     string
	}{
		"pass":                  {exit: "0", ran: true},
		"fail":                  {exit: "1", ran: true, want: deskkit.ExitRefused},
		"no answer":             {exit: "3", ran: true, want: deskkit.ExitUnverifiable},
		"not admitted":          {admitted: deskkit.Refused("no"), want: deskkit.ExitRefused},
		"tables":                {plain: true, want: deskkit.ExitUnverifiable},
		"in another repository": {version: 2, exit: "0", ran: true},
		"tables next door":      {version: 2, plain: true, want: deskkit.ExitUnverifiable, says: "not converted yet"},
	} {
		t.Run(name, func(t *testing.T) {
			root, home, briefs := t.TempDir(), t.TempDir(), ""
			if c.version == 2 {
				briefs = t.TempDir() // root is the checkout of the work
			}
			here, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			plantFixtureRoster(t, home)
			t.Setenv("HOME", home)
			if !c.plain {
				if err := os.MkdirAll(filepath.Join(cmp.Or(briefs, root), "docs/streams/example-stream/records"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("ASSAY_TIER", "strong")
			t.Setenv(deskkit.RootsEnv, "example-org/agents="+home) // the operator's checkout is not the admitted one
			t.Setenv("ASSAY_MODEL", "large")
			t.Setenv("ASSAY_DISPATCHER", "somebody")
			var ran *exec.Cmd
			oldCheck, oldPath, oldExec := checkVerifierFn, lookPath, execCommand
			t.Cleanup(func() { checkVerifierFn, lookPath, execCommand = oldCheck, oldPath, oldExec })
			checkVerifierFn = func(string, string) (deskkit.VerifierReceipt, error) {
				return deskkit.VerifierReceipt{BriefRoot: briefs, SourceHome: root, Binding: deskkit.VerifierBinding{Version: max(c.version, 1), Repo: "example-org/tracker", SourceRepo: "example-org/agents", Source: work, Brief: brief, Model: "small", Tier: "any"}}, c.admitted
			}
			lookPath = func(n string) (string, error) { return n, nil }
			execCommand = func(n string, args ...string) *exec.Cmd {
				ran = exec.Command("sh", "-c", "exit "+c.exit)
				ran.Args = append(ran.Args, append([]string{n}, args...)...)
				return ran
			}
			err = executeRunChecks(dispatchOpts{root: root, brief: brief, checks: checkRun{rows: "1,2", answers: "answers.json"}})
			if got := deskkit.ExitCodeOf(err); got != c.want || c.says != "" && !strings.Contains(err.Error(), c.says) {
				t.Fatalf("exit %d, want %d: %v", got, c.want, err)
			}
			if (ran != nil) != c.ran {
				t.Fatalf("ran: %v", ran)
			}
			if ran == nil {
				return
			}
			argv := strings.Join(ran.Args, " ")
			if !strings.Contains(argv, "statusgen verifyrun example-stream/14 ") || !strings.Contains(argv, "--rows 1,2") || !strings.Contains(argv, "--answers "+here+"/answers.json") {
				t.Error(argv)
			}
			where, beside, roots := root, strings.Contains(argv, "--beside agents@"+work), ""
			for _, kv := range ran.Env {
				if v, ok := strings.CutPrefix(kv, deskkit.RootsEnv+"="); ok {
					roots = v
				}
			}
			if c.version == 2 {
				where = briefs
			}
			if ran.Dir != where || !strings.Contains(argv, "--root "+where+" ") || beside != (c.version == 2) || (roots == "example-org/agents="+root) != (c.version == 2) {
				t.Errorf("in %s with %s: %s", ran.Dir, roots, argv)
			}
			tiers := slices.DeleteFunc(slices.Clone(ran.Env), func(kv string) bool {
				return !strings.HasPrefix(kv, "ASSAY_TIER=") && !strings.HasPrefix(kv, "ASSAY_MODEL=") && !strings.HasPrefix(kv, "ASSAY_DISPATCHER=")
			})
			if !slices.Equal(tiers, []string{"ASSAY_TIER=any", "ASSAY_MODEL=small", "ASSAY_DISPATCHER=assay-desk-app[bot]"}) {
				t.Error(tiers)
			}
		})
	}
}

// The instructions follow the stream that the brief is in, wherever the work landed. The other
// repository has the same stream in the other form, so whoever looks there is found out.
func TestVerifierAssignmentFollowsTheBrief(t *testing.T) {
	const stream = "docs/streams/example-stream"
	for _, converted := range []bool{false, true} {
		for _, nextDoor := range []bool{false, true} {
			home, tracking := t.TempDir(), t.TempDir()
			o := dispatchOpts{item: "example-stream/14", root: home, brief: stream + "/brief-14-x.md"}
			plan, land := dispatchPlan{outcomeTarget: deskkit.ForgeResolution{Kind: deskkit.ForgeGitHub, Repo: deskkit.ForgeRepo{Owner: "example-org", Name: "work"}}, outcomePath: "/srv/outcomes"}, "example-org/work"
			keeps := home
			if nextDoor {
				o.brief, plan.outcomeTarget.Repo.Name, land = filepath.Join(tracking, stream, "brief-14-x.md"), "tracker", "example-org/tracker"
			}
			if nextDoor == converted {
				keeps = tracking
			}
			if err := os.MkdirAll(filepath.Join(keeps, stream, "records"), 0o755); err != nil {
				t.Fatal(err)
			}
			var b strings.Builder
			writeVerifierAssignment(&b, o, plan, "example-org/work", home)
			got := b.String()
			command := map[bool]string{true: "\ndeskevidence " + land + " main --run-record ", false: "\ndeskevidence " + land + " main --outcome-record "}
			if !strings.Contains(got, command[converted]) || strings.Contains(got, command[!converted]) || !strings.Contains(got, " --acceptance-forge\n```") ||
				strings.Contains(got, "--run-checks") != converted || strings.Contains(got, "Verify table against merged main") == converted {
				t.Errorf("converted %v, next door %v:\n%s", converted, nextDoor, got)
			}
		}
	}
}

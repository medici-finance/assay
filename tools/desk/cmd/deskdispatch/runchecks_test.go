package main

import (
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
	for name, c := range map[string]struct {
		plain    bool
		version  int
		admitted error
		exit     string
		want     int
		ran      bool
	}{
		"pass":                  {exit: "0", ran: true},
		"fail":                  {exit: "1", ran: true, want: deskkit.ExitRefused},
		"no answer":             {exit: "3", ran: true, want: deskkit.ExitUnverifiable},
		"not admitted":          {admitted: deskkit.Refused("no"), want: deskkit.ExitRefused},
		"tables":                {plain: true, want: deskkit.ExitRefused},
		"in another repository": {version: 2, want: deskkit.ExitUnverifiable},
	} {
		t.Run(name, func(t *testing.T) {
			root, home := t.TempDir(), t.TempDir()
			plantFixtureRoster(t, home)
			t.Setenv("HOME", home)
			if !c.plain {
				if err := os.MkdirAll(filepath.Join(root, "docs/streams/example-stream/records"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("ASSAY_TIER", "strong")
			t.Setenv("ASSAY_MODEL", "large")
			var ran *exec.Cmd
			oldCheck, oldPath, oldExec := checkVerifierFn, lookPath, execCommand
			t.Cleanup(func() { checkVerifierFn, lookPath, execCommand = oldCheck, oldPath, oldExec })
			checkVerifierFn = func(string, string) (deskkit.VerifierReceipt, error) {
				return deskkit.VerifierReceipt{Binding: deskkit.VerifierBinding{Version: max(c.version, 1), Repo: "example-org/tracker", Brief: brief, Model: "small", Tier: "any"}}, c.admitted
			}
			lookPath = func(n string) (string, error) { return n, nil }
			execCommand = func(n string, args ...string) *exec.Cmd {
				ran = exec.Command("sh", "-c", "exit "+c.exit)
				ran.Args = append(ran.Args, append([]string{n}, args...)...)
				return ran
			}
			if got := deskkit.ExitCodeOf(executeRunChecks(dispatchOpts{root: root, brief: brief, checks: checkRun{rows: "1,2"}})); got != c.want {
				t.Fatalf("exit %d, want %d", got, c.want)
			}
			if (ran != nil) != c.ran {
				t.Fatalf("ran: %v", ran)
			}
			if ran == nil {
				return
			}
			argv := strings.Join(ran.Args, " ")
			if !strings.Contains(argv, "statusgen verifyrun example-stream/14 ") || !strings.Contains(argv, "--rows 1,2") {
				t.Error(argv)
			}
			tiers := slices.DeleteFunc(slices.Clone(ran.Env), func(kv string) bool {
				return !strings.HasPrefix(kv, "ASSAY_TIER=") && !strings.HasPrefix(kv, "ASSAY_MODEL=")
			})
			if !slices.Equal(tiers, []string{"ASSAY_TIER=any", "ASSAY_MODEL=small"}) {
				t.Error(tiers)
			}
		})
	}
}

// Only the prompt for a stream that keeps records names the command that writes one.
func TestVerifierAssignmentOfAConvertedStream(t *testing.T) {
	for _, converted := range []bool{false, true} {
		root := t.TempDir()
		if converted {
			if err := os.MkdirAll(filepath.Join(root, "docs/streams/example-stream/records"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		var b strings.Builder
		writeVerifierAssignment(&b, dispatchOpts{item: "example-stream/14", root: root, brief: "docs/streams/example-stream/brief-14-x.md"}, dispatchPlan{}, "example-org/tracker", "/srv/verify")
		if got := b.String(); strings.Contains(got, "--run-checks") != converted || strings.Contains(got, "--run-record") != converted ||
			strings.Contains(got, "Verify table against merged main") == converted {
			t.Errorf("converted %v:\n%s", converted, got)
		}
	}
}

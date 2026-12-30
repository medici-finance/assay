package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A command answers the same however its --root is written, and wherever it is started.
func TestEverySpellingOfTheRootAnswersTheSame(t *testing.T) {
	r := newRepo(t)
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("branch", "claim/alpha-02")
	r.git("checkout", "-q", "-b", "work")
	r.write("src/01.txt", "done\n")
	r.write("docs/streams/alpha/brief-01-one.md", strings.Replace(brief("01", "depends: []\n"), "value: med", "value: high", 1))
	r.write("docs/streams/alpha/brief-03-three.md", brief("03", "depends: [alpha/01, alpha/77]\n"))
	r.write("docs/streams/alpha/brief-04-four.md", brief("04", "depends: []\n"))
	delivery := r.commit(worker, "feat: part one\n\nBrief: alpha/01")
	old := clock.AddDate(-1, 0, 0) // the watchdog takes this time when git gives none
	if err := os.Chtimes(filepath.Join(r.dir, "STATUS.md"), old, old); err != nil {
		t.Fatal(err)
	}

	up, name := filepath.Split(r.dir)
	starts := []struct{ in, root string }{{r.dir, "."}, {filepath.Join(r.dir, "docs"), ".."}, {filepath.Join(r.dir, "docs/streams"), "../.."}, {up, name}, {up, "./" + name + "/docs/.."}}
	took := regexp.MustCompile(`\b[0-9.]+(?:ms|s)\b`)
	run := func(in, root, line string) string {
		t.Chdir(in)
		var o, e bytes.Buffer
		c := &Call{Ask: r.ask, Version: "v9", Ctx: context.Background(), In: strings.NewReader(""), Out: &o, Err: &e, Now: clock.Add(time.Hour),
			Env: []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GIT_CONFIG_NOSYSTEM=1"}}
		code := c.Do(append(strings.Fields(line), "--root", root))
		// Some answers name the root as it was typed.
		said := strings.NewReplacer(`"root": "`+root+`"`, `"root": "ROOT"`, `"root":"`+root+`"`, `"root":"ROOT"`,
			filepath.Join(root, "STATUS.md"), "STATUS.md", "\n"+root+": ", "\nROOT: ").Replace("\n" + o.String() + "\n" + e.String())
		return took.ReplaceAllString(fmt.Sprintf("exit %d%s", code, said), "TIME")
	}
	compare := func(line, holds string) {
		t.Helper()
		want := run(t.TempDir(), r.dir, line)
		if !strings.Contains(want, holds) {
			t.Errorf("%s: the answer lacks %q:\n%s", line, holds, want)
		}
		for _, s := range starts {
			if got := run(s.in, s.root, line); got != want {
				t.Errorf("%s --root %s:\n%s\nwith the absolute path:\n%s", line, s.root, got, want)
			}
		}
	}
	for _, x := range [][2]string{
		{"lint", "LINT: FAIL 1 problem"},
		{"--lint", "LINT: FAIL 1 problem"},
		{"lint --all", "LINT: FAIL 1 problem"},
		{"lint --json", `"ROOT"`},
		{"lint --base main --landing --json", "landing"},
		{"conform", ""},
		{"--check", "out of date"},
		{"board --dry-run", ""},
		{"--next-up", `"claimsKnown":true`},
		{"queue", `"claimsKnown":true`},
		{"queue --decisions", `"claimsKnown":true`},
		{"waiting", ""},
		{"decisions", "alpha"},
		{"eligibility", "alpha"},
		{"launch --launch-target alpha/02", ""},
		{"watchdog", "FROZEN"},
		{"brief alpha/01", "alpha"},
		{"verifyclosure --brief alpha/01", ""},
		{"--decision-gate", ""},
		{"--decision-gate --decision-gate-base main", ""},
		{"corroborate", ""},
		{"consumers", "3 brief(s)"},
		{"consumers --brief alpha/01 --delivery " + delivery, ""},
		{"reconcile", "would write 1 row"},
		{"flip --dry-run", ""},
		{"regen --readmes --dry-run", ""},
		{"mergecheck", ""},
		{"mergecheck --fetch", ""},
		{"preview-stamps", ""},
		{"decision-issues", ""},
		{"verify-issues", ""},
		{"signoff-digest", ""},
		{"export", "alpha"},
		{"verifyrun alpha/01 --check", ""},
		{"verifyrun alpha/01 --dry-run", ""},
	} {
		compare(x[0], x[1])
	}
	if left := r.git("status", "--porcelain"); left != "" {
		t.Errorf("a command that only reads wrote something:\n%s", left)
	}
	// A home that was made for a verifier is known by a file that git has to find.
	r.write(".git/assay-verifier-attestation.json", "{}")
	compare("verifyrun alpha/01 --dry-run", "not admitted")
}

// Who asks on this computer has the checkout next door anyway. The board and the log of a job have other readers.
func TestAQueueAskedForHereKnowsTheRepositoryNextDoor(t *testing.T) {
	for _, forge := range []string{"github", "gitlab"} {
		t.Run(forge, func(t *testing.T) { nextDoorOf(t, "https://"+forge+".com/acme/app.git") })
	}
}

func nextDoorOf(t *testing.T, origin string) {
	r := newRepo(t)
	r.git("config", "remote.origin.url", origin)
	next := repo{t, filepath.Join(filepath.Dir(r.dir), "lib"), r.now, r.me}
	next.write("docs/streams/beta/README.md", "---\nstream: beta\ntitle: Beta\nserves: app\nstatus: active\npriority: P1\nrepo: acme/lib\n---\n# Beta\n\n## Briefs\n\n"+
		"| # | Brief | Wave | Status | Verified | Reviewed |\n|---|---|---|---|---|---|\n| 01 | [One](brief-01-one.md) | 1 | done | - | - |\n")
	r.write("docs/streams/graph-repos.yaml", "schema: graph-repos-v1\ncell: acme\nrepos:\n  app: {cell: acme, repo: acme/app}\n  lib: {cell: acme, repo: acme/lib}\n")
	r.write("docs/streams/alpha/brief-03-three.md", brief("03", "depends: []\ngates: [{on: \"lib:beta/01\", type: build-dep, reason: it needs that}]\n"))
	r.commit(worker, "wait for next door")
	const known, kept = "alpha/03  eligible", "lib:beta/01(could-not-check)"
	for _, c := range []struct{ env, flag, want string }{
		{"", "", known}, {"ASSAY_ALLOWED_REPOS=acme/app:public,acme/lib:private", "", known},
		{"GITHUB_ACTIONS=true", "", kept}, {"GITLAB_CI=true", "", kept}, {"", "--ci-workflow-token", kept},
	} {
		if _, out, errs := r.runIn([]string{c.env}, strings.Fields("eligibility "+c.flag)...); !strings.Contains(out, c.want) {
			t.Errorf("%s%s: want %s\n%s%s", c.env, c.flag, c.want, out, errs)
		}
	}
	if code, out, errs := r.run(); code != Yes {
		t.Fatalf("%d %s%s", code, out, errs)
	}
	if s := r.read("STATUS.md"); !strings.Contains(s, "Next-up: 1 of 1 that") {
		t.Errorf("the board tells of next door:\n%s", s)
	}
}

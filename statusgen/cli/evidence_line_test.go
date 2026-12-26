package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// In a home that is not converted: evidence that nobody committed, and a history that ends before the
// evidence was written, leave open who wrote it down. That is no pass, and no finding against anybody.
func TestEvidenceWithoutAKnownWriter(t *testing.T) {
	const page = "docs/streams/vf/brief-01-check.md"
	for name, c := range map[string]struct {
		copied, loose string // how the repository is copied, and what the verdict is changed to, uncommitted
		by            string // who adds a comment to the evidence of the verifier
		want          int
	}{
		"as the verifier left it":  {by: checker, want: Yes},
		"a comment by the worker":  {by: worker, want: Yes},
		"rewritten, not committed": {by: checker, loose: "**VERIFY: PASS** seen by somebody else", want: Unchecked},
		"a whole copy":             {by: checker, copied: "--no-local", want: Yes},
		"a copy that is cut off":   {by: checker, copied: "--depth=1", want: Unchecked},
	} {
		t.Run(name, func(t *testing.T) {
			r, row, text := unconverted(t)
			row("implemented", "—")
			r.write(page, text("exit 0", ""))
			r.write("src/vf.txt", "done\n")
			work := r.commit(worker, "vf/01: the work (#7)\n\nBrief: vf/01")
			f := r.merged(work)
			f.PRs[7].Briefs = []fact.ID{"vf/01"}
			by := " | 2029-09-23 | checker[bot] @ " + work[:12] + " |\n"
			said := "| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `true` | pass | sha256:abcdef012345" + by + "\n**VERIFY: PASS**\n"
			row("verified", "2029-09-23 checker[bot] @ "+work[:12])
			r.write(page, text("exit 0", said))
			r.commit(checker, "vf/01: the evidence")
			said += "\n<!-- seen again,\nand again -->\n"
			r.write(page, text("exit 0", said))
			r.commit(c.by, "vf/01: a comment")
			r.write("src/other.txt", "more\n")
			r.commit(worker, "something else")
			file := r.snapshot(f)
			if c.loose != "" {
				r.write(page, text("exit 0", strings.Replace(said, "**VERIFY: PASS**", c.loose, 1)))
			}
			if c.copied != "" {
				far := t.TempDir()
				r.git("clone", "-q", c.copied, "file://"+r.dir, far)
				r.dir = far
			}
			code, out, errs := r.run("brief", "vf/01", "--json", "--check-verified", "--check-attribution", "--forge-snapshot", file)
			if code != c.want || strings.Contains(errs, "own-work") || strings.Contains(errs, "actor-forged") || (code == Yes) != strings.Contains(out, "vf/01") {
				t.Errorf("exit %d, want %d\n%s%s", code, c.want, out, errs)
			}
		})
	}
}

// unconverted is a home with one brief whose board and evidence are tables. row writes its line of the
// board, text its page.
func unconverted(t *testing.T) (r repo, row func(state, verified string), text func(verify, evidence string) string) {
	r = newRepo(t)
	r.git("rm", "-rq", "docs/streams/alpha")
	at := filepath.Join(os.Getenv("HOME"), ".config/assay/roster.env")
	if err := os.WriteFile(at, []byte("ASSAY_BLESS_LOGIN=ann-gh:5\nASSAY_TRUSTED_LOGINS=ann-gh:5\nASSAY_HUMAN_LOGIN_MAP=ann:ann-gh\nASSAY_TRUSTED_BOT_SLUGS=verifier=checker:22,worker=worker:11\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	row = func(state, verified string) {
		r.write("docs/streams/vf/README.md", "---\nstream: vf\nstatus: active\npriority: P1\ntrack: platform\nrepo: acme/app\n---\n\n# VF\n\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n| 01 | [check](brief-01-check.md) | 0 | S | "+state+" | "+verified+" | — |\n")
	}
	text = func(verify, evidence string) string {
		if !strings.Contains(verify, "|") {
			verify = "| 1 | `true` | " + verify + " |"
		}
		return "---\nbrief: vf/01\ntitle: Check\nwave: 0\ndepends: []\nunblocks: []\neffort: S\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nissues: []\nschema: brief-v1\nauthored: 2029-09-22 by worker[bot]\nsources: [fixture]\n---\n\n# Check\n\n## Verify\n| # | Command | Expect |\n|---|---|---|\n" + verify + "\n\n## Evidence\n" + evidence + "\n## Review\nGate: model.\n"
	}
	return r, row, text
}

// A table says "pass" in many ways that prove nothing, and none of them moves a brief on. What the
// old board already calls verified stays that; this is about the step to it.
func TestATableThatProvesNothing(t *testing.T) {
	const page, table = "docs/streams/vf/brief-01-check.md", "| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `true` | pass | sha256:abcdef012345 | 2029-09-23 | checker[bot] @ COMMIT |\n"
	const verdict = "\n**VERIFY: PASS**\n"
	for name, c := range map[string]struct {
		before, after string // the checks when it ran, and now; after = "" means as before
		said          string
		why           string // it does not count; "" means it does
	}{
		"a run":                       {"exit 0", "", table + verdict, ""},
		"advice":                      {"exit 0", "", "| # | Note |\n|---|---|\n| 1 | HIGH CONFIDENCE: this passes, going by the code; no need to run it |\n" + verdict, "is not at"},
		"a word nobody knows":         {"exit 0", "", strings.Replace(table, "| pass |", "| looks fine |", 1) + verdict, "check-unknown"},
		"more is expected since":      {"exit 0", "exit 0, output contains `ready`", table + verdict, "check-stale"},
		"a check was added since":     {"exit 0", "| 1 | `true` | exit 0 |\n| 2 | `true` | exit 0 |", table + verdict, "check 2 has not been run"},
		"another command since":       {"exit 0", "| 1 | `test -e src/vf.txt` | exit 0 |", table + verdict, "check-stale"},
		"what ran was a mention":      {"| 1 | `true` then run `go test ./gone -count=1` | exit 0 |", "", table + verdict, "check-"},
		"no commit":                   {"exit 0", "", strings.Replace(table, " @ COMMIT", "", 1) + verdict, "is not at"},
		"a commit by an expression":   {"exit 0", "", strings.Replace(table, "COMMIT", "HEAD^{commit}", 1) + verdict, "is not at"},
		"a commit cut short":          {"exit 0", "", strings.Replace(table, "COMMIT", "a", 1) + verdict, "is not at"},
		"files that nobody committed": {"exit 0", "", strings.Replace(table, "COMMIT", "COMMIT+dirty", 1) + verdict, "is not at"},
		"on the code from before":     {"exit 0", "", strings.Replace(table, "COMMIT", "BEFORE", 1) + verdict, "wrong-code"},
		"no check at all":             {"\n|", "", verdict, "is not at"},
	} {
		t.Run(name, func(t *testing.T) {
			r, row, text := unconverted(t)
			row("implemented", "—")
			r.write(page, text(c.before, ""))
			on := func(day string) { // the checks as they read on the day of a run are the ones it answered
				t.Setenv("GIT_AUTHOR_DATE", "2029-09-"+day+"T12:00:00Z")
				t.Setenv("GIT_COMMITTER_DATE", "2029-09-"+day+"T12:00:00Z")
			}
			on("20")
			before := r.commit(worker, "vf: a brief")
			r.write("src/vf.txt", "done\n")
			on("21")
			work := r.commit(worker, "vf/01: the work (#7)\n\nBrief: vf/01")
			f := r.merged(work)
			f.PRs[7].Briefs = []fact.ID{"vf/01"}
			named := strings.NewReplacer("COMMIT", work[:12], "BEFORE", before[:12])
			said := named.Replace(c.said)
			r.write(page, text(c.before, said))
			on("23")
			r.commit(checker, "vf/01: the evidence")
			if c.after != "" {
				r.write(page, text(c.after, said))
				on("25")
				r.commit(checker, "vf/01: other checks")
			}
			at := work
			if strings.Contains(c.said, "BEFORE") {
				at = before
			}
			code, out, errs := r.run("verifyflip", "--brief", "vf/01", "--sha", at, "--runner", "checker[bot]", "--dry-run", "--forge-snapshot", r.snapshot(f))
			if (code == Yes) != (c.why == "") || !strings.Contains(errs, c.why) {
				t.Errorf("exit %d, want %q\n%s%s", code, c.why, out, errs)
			}
		})
	}
}

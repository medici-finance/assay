package main

// The audits of a landing ask the forge through deskread. When it cannot be read, the landing is
// could-not-check, whatever statusgen's lines say about it.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// passedOnForge is a root of example-org/tracker whose HEAD has the recorded pass of vf/01, with the
// row in the state given. One commit before HEAD, on main, pull request 7 delivered beta/01, and
// HEAD moves that to done: a line about it stands before and after every write here.
func passedOnForge(t *testing.T, f *fakeForge, state string, done bool) (root, source string) {
	t.Helper()
	root, source, head, files := landedFixture(t, false)
	receipt := deskkit.VerifierReceipt{Issue: 41, Binding: deskkit.VerifierBinding{
		Brief: "docs/streams/vf/brief-01-check.md", Repo: fixtureRepo, Source: source, Run: strings.Repeat("a", 64), Model: "fixture-model", Tier: "strong",
	}}
	plan, evidence, _ := strings.Cut(files[receipt.Binding.Brief], "\n## Evidence\n")
	_, review, _ := strings.Cut(evidence, "\n## Review\n")
	receipt.Binding.PlanSHA256 = planDigest(strings.TrimSpace(plan + "\n## Review\n" + review))
	verifierEvidenceAdmissionFn = func(string, string, string, deskkit.Forge) (deskkit.VerifierReceipt, error) { return receipt, nil }
	flGit(t, root, "checkout", "-q", "-f", "-b", "work", head)
	flGit(t, root, "remote", "add", "origin", "https://github.com/example-org/tracker.git")
	board, brief := filepath.Join(root, "docs/streams/vf/README.md"), filepath.Join(root, receipt.Binding.Brief)
	if state == "implemented" {
		editFixture(t, board, "| verified | 2026-09-22 assay-verifier-app[bot] @ "+source[:12]+" |", "| implemented | — |")
	}
	editFixture(t, brief, "**VERIFY: PASS**", receipt.EvidenceBinding()+"\n\n**VERIFY: PASS**")
	flGit(t, root, "commit", "-qam", "the pass")
	other := plantedRoot(t, nil)
	for _, name := range []string{"README.md", "brief-01-one.md"} {
		raw, err := os.ReadFile(filepath.Join(other, "docs/streams/beta", name))
		if err != nil {
			t.Fatal(err)
		}
		writeFixtureFile(t, filepath.Join(root, "docs/streams/beta", name), string(raw))
	}
	beta := filepath.Join(root, "docs/streams/beta/README.md")
	editFixture(t, beta, "| todo | |", "| implemented | #7 |")
	flGit(t, root, "add", "docs")
	flGit(t, root, "commit", "-qm", "work (#7)\n\nBrief: beta/01")
	flGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	if done {
		editFixture(t, beta, "| implemented |", "| done |")
		flGit(t, root, "commit", "-qam", "beta is done")
	}
	f.commitSHAs = map[string]string{"main": flGit(t, root, "rev-parse", "HEAD")}
	f.commitAuthorLogin = "assay-verifier-app[bot]"
	for _, file := range []string{board, brief, beta} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, file)
		f.setFile(filepath.ToSlash(rel), string(raw))
	}
	forgeSaysWho(t, root)
	return root, source
}

// TestUnreadForge runs each way to land against this checkout's own statusgen: with a forge that
// answers it lands, and with one that stops answering, at whichever read, it is could-not-check and
// nothing is written. The credential is named where it is refused.
// regression: #8395
func TestUnreadForge(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for deskread is a shell script")
	}
	paths := map[string]func(t *testing.T, f *fakeForge) (root string, args []string){
		"landing": func(t *testing.T, f *fakeForge) (string, []string) {
			const target = "docs/streams/vf/a.md"
			root, _ := passedOnForge(t, f, "verified", true)
			writeFixtureFile(t, filepath.Join(root, target), "# A\n")
			f.setFile(target, "old A")
			return root, []string{fixtureRepo, "main", "--root", root, "--evidence-file", target}
		},
		"flip": func(t *testing.T, f *fakeForge) (string, []string) {
			root, source := passedOnForge(t, f, "implemented", true)
			return root, []string{"flip", "--root", root, "--brief", "vf/01", "--sha", source}
		},
		"outcome": func(t *testing.T, f *fakeForge) (string, []string) {
			root, source := passedOnForge(t, f, "verified", false)
			outcomeEvidenceBindingFn = func(string, deskkit.Forge, deskkit.ForgeRepo, string, deskkit.VerifierReceipt, string) error {
				return nil
			}
			raw := fmt.Sprintf(`{"ts":"2026-09-22T03:00:00Z","brief":"vf/01","outcome":"verified","rows_passed":1,"rows_total":1,"sha":%q}`, source)
			return root, []string{fixtureRepo, "main", "--root", root, "--outcome-record", writeRepoFile(t, "record.json", raw+"\n")}
		},
		"outcome-flip": func(t *testing.T, f *fakeForge) (string, []string) {
			root, source := passedOnForge(t, f, "implemented", false)
			raw := fmt.Sprintf(`{"brief":"vf/01","ts":"2026-09-22T03:00:00Z","outcome":"verified","sha":%q,"source_sha":%q}`, flGit(t, root, "rev-parse", "HEAD"), source)
			return root, []string{fixtureRepo, "main", "--root", root, "--outcome-record", writeRepoFile(t, "record.json", raw+"\n"), "--flip-verified"}
		},
	}
	const refused, denied, down = "forge API POST /graphql returned HTTP 401", "forge API POST /graphql returned HTTP 403", "forge API POST /graphql returned HTTP 502"
	for path, plan := range paths {
		t.Run(path, func(t *testing.T) {
			landedStatusgenOnPath(t)
			bin, err := exec.LookPath("statusgen")
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Dir(bin)
			calls, answers := filepath.Join(dir, "calls"), filepath.Join(dir, "answers", "deskread")
			if err := os.Mkdir(filepath.Dir(answers), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(dir, "deskread"), answers); err != nil {
				t.Fatal(err)
			}
			// land runs the landing against a forge that fails a read of kinds, a shell pattern, with
			// reason from the call numbered from on. It returns how often the forge was asked.
			land := func(kinds, reason string, from int) int {
				t.Helper()
				if err := os.WriteFile(calls, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				fakeDeskread(t, dir, "echo x >> '"+calls+"'\nn=$(wc -l < '"+calls+"')\ncase \"$1\" in "+kinds+") if [ \"$n\" -ge "+strconv.Itoa(from)+" ]; then\n"+
					saying(t, reason)+"fi ;; esac\nexec '"+answers+"' \"$@\"")
				f, errbuf := setupFake(t)
				for _, line := range strings.Split(fixtureRoster, "\n") {
					if key, value, ok := strings.Cut(line, "="); ok && strings.HasPrefix(key, "ASSAY_") {
						t.Setenv(key, value)
					}
				}
				lintDiffFn, landedClosureFn, outcomeGuardFn = lintDiffAt, landedClosureTree, guardVerifiedOutcomes
				verifiedClosureCheckFn, outcomeEvidenceBindingFn = verifiedClosureCheckAt, productionOutcomeEvidenceBinding
				decisionGateDiffFn, decisionGateSameFn = decisionGateDiffAt, decisionGateSame
				root, args := plan(t, f)
				if err := os.Rename(filepath.Join(dir, "commits.txt"), filepath.Join(filepath.Dir(answers), "commits.txt")); err != nil {
					t.Fatal(err)
				}
				before := flGit(t, root, "rev-parse", "HEAD") + flGit(t, root, "status", "--porcelain")
				code := run(append(args, "--acceptance-forge"))
				same := flGit(t, root, "rev-parse", "HEAD")+flGit(t, root, "status", "--porcelain") == before
				if reason == "" {
					if code != deskkit.ExitOK || path == "flip" && same || path != "flip" && f.putCalls != 1 {
						t.Fatalf("a forge that answers: exit %d, %d write(s):\n%s", code, f.putCalls, errbuf)
					}
				} else if code != deskkit.ExitUnverifiable || f.putCalls != 0 || !same {
					t.Fatalf("%s fails from call %d on: exit %d, %d write(s), checkout untouched: %v\n%s", kinds, from, code, f.putCalls, same, errbuf)
				} else if !strings.Contains(errbuf.String(), reason) || strings.Contains(errbuf.String(), "introduce") {
					t.Fatalf("%s fails from call %d on, and what is said is not that %s:\n%s", kinds, from, reason, errbuf)
				}
				raw, err := os.ReadFile(calls)
				if err != nil {
					t.Fatal(err)
				}
				return strings.Count(string(raw), "x")
			}
			n := land("*", "", 1<<20)
			for from := 1; from < n; from += n/5 + 1 {
				land("*", refused, from)
			}
			land("*", refused, n)
			land("change*", denied, 1)
			land("issue*", down, 1)
		})
	}
}

// TestForgeReads: what the forge is asked after an audit, and which answers let the audit stand.
// regression: #8395
func TestForgeReads(t *testing.T) {
	const home, other = "example-org/tracker", "example-org/agents"
	says := func(repos, partial string) string {
		return `echo '{"schema":1,"repos":[` + repos + `],"partial":[` + partial + `]}'; `
	}
	both := says(`{"repo":"`+home+`"},{"repo":"`+other+`"}`, "")
	permitted := fixtureAuditOptions(true, "fixture-minted", deskkit.ForgeGitHub)
	permitted.repo = home
	for name, tc := range map[string]struct {
		options childOptions
		origin  string
		script  string
		want    string // "" when the audit stands
	}{
		"both repositories answer":        {options: permitted, origin: other, script: both + "exit 0"},
		"case of a name":                  {options: permitted, script: says(`{"repo":"Example-Org/Tracker"}`, "") + "exit 0"},
		"nobody asks":                     {script: "exit 6"},
		"with the session's own read":     {options: childOptions{asksForge: true}, script: says("", `{"repo":"`+home+`","reason":"the read stopped"}`) + "exit 6", want: "of " + home + " could not be read right after this audit: the read stopped"},
		"the repository of the checkout":  {options: permitted, origin: other, script: says(`{"repo":"`+home+`"}`, `{"repo":"`+other+`","reason":"the read stopped"}`) + "exit 0", want: "of " + other + " could not be read"},
		"a repository left out":           {options: permitted, origin: other, script: says(`{"repo":"`+home+`"}`, "") + "exit 0", want: "said nothing about it"},
		"an answer and a failure":         {options: permitted, script: both + "exit 6", want: "exit status 6"},
		"no reason":                       {options: permitted, script: says("", `{"repo":"`+home+`"}`) + "exit 6", want: "gave no reason"},
		"another schema":                  {options: permitted, script: `echo '{"schema":2,"repos":[{"repo":"` + home + `"}]}'; exit 0`, want: "no usable answer"},
		"no answer":                       {options: permitted, script: "exit 5", want: "no usable answer (deskread: exit status 5)"},
		"a reason that acts on terminals": {options: permitted, script: says("", `{"repo":"`+home+`","reason":"\\u001b[2Jx"}`) + "exit 6", want: `\x1b[2Jx`},
	} {
		t.Run(name, func(t *testing.T) {
			fakeStatusgenOnPath(t, "echo a line\nexit 1")
			bin, err := exec.LookPath("statusgen")
			if err != nil {
				t.Fatal(err)
			}
			asked := filepath.Join(t.TempDir(), "asked")
			fakeDeskread(t, filepath.Dir(bin), `echo "$GH_TOKEN $GH_HOST $*" >> '`+asked+"'\n"+tc.script)
			root := committed(t, rootWithFile(t, "a.md", "a\n"))
			if tc.origin != "" {
				flGit(t, root, "remote", "add", "origin", "https://github.com/"+tc.origin+".git")
			}
			out, err := statusgenAudit(context.Background(), auditLint, root, tc.options).CombinedOutput()
			raw, _ := os.ReadFile(asked)
			if name == "nobody asks" && len(raw) != 0 {
				t.Fatalf("an audit that reads no forge asked it: %s", raw)
			}
			for line := range strings.Lines(string(raw)) {
				if !strings.HasPrefix(line, "stored-login-refused github.com ") {
					t.Fatalf("deskread ran with another token or host: %s", line)
				}
			}
			if tc.want == "" {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || string(out) != "a line\n" {
					t.Fatalf("output %q, error %v, want the audit's own", out, err)
				}
				return
			}
			if !deskkit.IsUnverifiable(err) || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "fixture-minted") {
				t.Fatalf("error = %v, want could-not-check with %q", err, tc.want)
			}
		})
	}
}

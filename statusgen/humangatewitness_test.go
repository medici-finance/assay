package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// regression: #7901
func TestHumanSignoffSeparatelyWitnessedRows(t *testing.T) {
	const repo = "example-org/example-repo"
	const rel = "docs/streams/vf/brief-01-flip.md"
	initial := "### 2026-08-12 independent results\n\n| # | Result | Date | Runner |\n|---|--------|------|--------|\n| 9 | HELD | 2026-08-12 | verifier |\n| 11 | HELD | 2026-08-12 | verifier |\n\n**VERIFY: FAIL**"
	for _, test := range []struct {
		name string
		good bool
	}{
		{"separate runs", true}, {"stale command", false}, {"stale expectation", false},
		{"newer failure", false}, {"no later witness", false}, {"missing admission", false},
		{"older source", false}, {"wrong source", false}, {"reused run", false}, {"worker authored", false}, {"corrupted Rule 51", false},
		{"plain nonzero", false}, {"unkeyed hold", false},
		// The held table is one run: its rows agree on one date and one runner.
		{"held dates disagree", false}, {"held runners disagree", false}, {"future held date", false},
		// A Verify opener that a rendered page reads as hiding the rest refuses.
		{"unterminated opener", false},
		// A checkout whose ordinary reads need the native replacement profile refuses.
		{"replacement ref", false},
		// An exit too large to read leaves the owed exit unknown: a recorded
		// `pass exit=0` is not credited for it (regression: C5).
		{"overflowing exit", false},
		// regression: #8389 — row 9 names its exit only in prose, so its owed
		// exit is undecided and its `pass exit=0` witness is never credited.
		{"prose exit", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			opts := vfDefaults()
			opts.gate, opts.outcome, opts.evidence = "human", "none", ""
			opts.verify = "| # | Command | Expect |\n|---|---------|--------|\n| 9 | `true` | exit 0 |\n| 10 | `false` | exit 1 |\n| 11 | `statusgen --root . --lint` | exit 0 |\n"
			if test.name == "prose exit" {
				opts.verify = strings.Replace(opts.verify, "| 9 | `true` | exit 0 |", "| 9 | `true` | the gate returns exit 5 to its caller |", 1)
				if spec := parseExpect("the gate returns exit 5 to its caller"); !spec.exitUndecided() {
					t.Fatalf("fixture Expect is not prose-only: %+v", spec)
				}
			}
			if test.name == "unterminated opener" {
				// Evidence openers already refuse in the span reader; the Verify
				// section is reached only by the closure audit.
				opts.verify += "\n<!-- reviewer note\n"
			}
			if test.name == "overflowing exit" {
				opts.verify = strings.Replace(opts.verify, "| 9 | `true` | exit 0 |", "| 9 | `true` | exit 99999999999999999999; output contains `x` |", 1)
			}

			root, readme := vfFixture(t, opts)
			vfGit(t, root, vfMailVerifier, "remote", "add", "origin", "https://github.com/"+repo+".git")
			source := func() string {
				o, err := gitHeadOutput(root)
				if err != nil {
					t.Fatal(err)
				}
				return strings.TrimSpace(string(o))
			}
			att := func(issue int, source string) string {
				return fmt.Sprintf("Verification-Attestation: %s#%d run=%064x source=%s brief=%s model=fixture-model tier=strong", repo, issue, issue, source, rel)
			}
			wit := func(id, cmd, state, sha string, exit int) witness {
				return witness{ID: id, Command: cmd, State: state, Exit: exit, OutHash: "aabbccddeeff", Tree: sha[:12], Runner: vfRunner, RunnerSource: runnerSourceForge, Date: "2026-08-13", HostOnBehalfOf: true}
			}
			seed := source()
			vfGit(t, root, vfMailVerifier, "commit", "--allow-empty", "-m", "new product")
			product := source()
			historical := strings.ReplaceAll(initial, "| verifier |", "| "+vfRunner+" @ "+product[:12]+" |")
			switch test.name {
			case "unkeyed hold":
				historical += "\n\n**HELD** — an unrelated check is blocked."
			case "held dates disagree":
				historical = strings.Replace(historical, "| 11 | HELD | 2026-08-12 |", "| 11 | HELD | 2026-08-11 |", 1)
			case "held runners disagree":
				// Each row's own runner still names an ancestor of its repair.
				historical = strings.Replace(historical, "| 11 | HELD | 2026-08-12 | "+vfRunner+" @ "+product[:12], "| 11 | HELD | 2026-08-12 | "+vfRunner+" @ "+seed[:12], 1)
			case "future held date":
				historical = strings.ReplaceAll(historical, "| 2026-08-12 |", "| 2099-08-12 |")
			}
			vfAppend(t, root, historical)
			vfCommit(t, root, vfMailVerifier)
			first := source()
			if test.name == "older source" {
				first = seed
			}
			row9 := wit("9", "true", statePass, first, 0)
			lint := wit("11", "statusgen --root . --lint", stateFail, first, 1)
			lane := rule51Stamp{State: statePass, ForgeRC: 0, ForgeOut: "0123456789ab", Pin: "v1.0.94", CredClass: rule51CredClass, CredSum: "0f0f0f0f0f0f"}
			lint.Rule51 = lane.tokens(lint)
			if test.name == "corrupted Rule 51" {
				lint.Rule51 = strings.Replace(lint.Rule51, "forge-rc=0", "forge-rc=1", 1)
			}
			table := witnessHeader + "\n"
			if test.name != "no later witness" {
				table += row9.row() + "\n"
			}
			table += wit("10", "false", stateFail, first, 2).row() + "\n" + lint.row() + "\n" + att(20, first)
			vfAppend(t, root, "\n\n"+table+"\n\n### August 13, 2026: full run\n\n**VERIFY: FAIL** — row 10.")
			author := vfMailVerifier
			if test.name == "worker authored" {
				author = vfMailWorker
			}
			vfCommit(t, root, author)
			second := source()
			last := wit("10", "false", statePass, second, 1)
			if test.name == "plain nonzero" {
				last.Exit = 2
			}
			table = witnessHeader + "\n" + last.row() + "\n"
			if test.name == "newer failure" {
				table += wit("9", "true", stateFail, second, 1).row() + "\n"
			}
			if test.name != "missing admission" {
				source := second
				if test.name == "wrong source" {
					source = first
				}
				admission := att(21, source)
				if test.name == "reused run" {
					admission = strings.Replace(admission, fmt.Sprintf("run=%064x", 21), fmt.Sprintf("run=%064x", 20), 1)
				}
				table += admission + "\n"
			}
			vfAppend(t, root, "\n\n"+table+"\n### August 14, 2026: partial re-run\n\n**VERIFY: PASS**")
			if test.name == "stale command" || test.name == "stale expectation" {
				raw, err := os.ReadFile(vfBrief(root))
				if err != nil {
					t.Fatal(err)
				}
				change := "| 9 | `true` | emits OK and exit 0 |"
				if test.name == "stale command" {
					change = "| 9 | `true 1` | exit 0 |"
				}
				vfWriteAt(t, root, rel, []byte(strings.Replace(string(raw), "| 9 | `true` | exit 0 |", change, 1)))
			}
			vfCommit(t, root, vfMailVerifier)
			if test.name == "replacement ref" {
				// Two unreachable blobs: the replacement leaves this history as it
				// was, but it selects the native read profile.
				var ids []string
				for _, body := range []string{"a\n", "b\n"} {
					path := filepath.Join(t.TempDir(), "blob")
					if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
						t.Fatal(err)
					}
					out, err := vfGitCommand(root, "hash-object", "-w", path).Output()
					if err != nil {
						t.Fatal(err)
					}
					ids = append(ids, strings.TrimSpace(string(out)))
				}
				vfGit(t, root, vfMailVerifier, "replace", ids[0], ids[1])
			}
			streams, _, err := loadStreams(root)
			if err != nil {
				t.Fatal(err)
			}
			issues := verifyIssues(root, streams, nil)
			if (len(issues) == 1) != test.good {
				t.Errorf("issuer emitted %d cards; want eligible=%v", len(issues), test.good)
			}
			// The awaiting board's sign-off act names the card exactly where
			// the issuer raises one.
			act := ""
			for _, s := range streams {
				for i := range s.Briefs {
					if s.Name == "vf" && s.Briefs[i].Num == "01" {
						b, _, ev, _ := awaitInputs(s, &s.Briefs[i])
						act = signOffAct(b, ev.Text)
					}
				}
			}
			if want := map[bool]string{true: nextActCloseCard, false: nextActSignOffNoCard}[test.good]; act != want {
				t.Errorf("signOffAct = %q; want %q", act, want)
			}
			// Exercise the ordinary close planner without writing or calling the
			// separate online final-human-ruling check.
			_, _, _, err = closeVerifyFlipPlan(root, "vf/01", time.Now())
			if (err == nil) != test.good {
				t.Errorf("close: %v; want eligible=%v", err, test.good)
			}
			if test.good && len(issues) == 1 {
				for _, s := range []string{"Row 9 — " + repo + "#20", "Row 10 — " + repo + "#21", "Row 11 — " + repo + "#20"} {
					if !strings.Contains(issues[0].Body, s) {
						t.Errorf("card missing %q", s)
					}
				}
			}
			raw, err := os.ReadFile(readme)
			if err != nil || !strings.Contains(string(raw), "| implemented |") {
				t.Fatal("preview changed README", err)
			}
		})
	}
}

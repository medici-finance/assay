package main

import (
	"fmt"
	"os"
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
	} {
		t.Run(test.name, func(t *testing.T) {
			opts := vfDefaults()
			opts.gate, opts.outcome, opts.evidence = "human", "none", ""
			opts.verify = "| # | Command | Expect |\n|---|---------|--------|\n| 9 | `true` | exit 0 |\n| 10 | `false` | exit 1 |\n| 11 | `statusgen --root . --lint` | exit 0 |\n"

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
			historical := strings.ReplaceAll(initial, "| verifier |", "| "+vfRunner+" @ "+source()[:12]+" |")
			if test.name == "unkeyed hold" {
				historical += "\n\n**HELD** — an unrelated check is blocked."
			}
			vfAppend(t, root, historical)
			vfCommit(t, root, vfMailVerifier)
			first := source()
			if test.name == "older source" {
				first = seed
			}
			row9 := wit("9", "true", statePass, first, 0)
			lint := wit("11", "statusgen --root . --lint", stateFail, first, 1)
			lane := rule51Stamp{State: statePass, ForgeRC: 0, ForgeOut: "0123456789ab", Pin: "v1.0.94", CredClass: rule51CredClass, CredSum: "abcdef012345"}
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
			streams, _, err := loadStreams(root)
			if err != nil {
				t.Fatal(err)
			}
			issues := verifyIssues(root, streams, nil)
			if (len(issues) == 1) != test.good {
				t.Errorf("issuer emitted %d cards; want eligible=%v", len(issues), test.good)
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

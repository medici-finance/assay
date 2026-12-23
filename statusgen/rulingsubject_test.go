package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/workref"
)

// Ruling-subject binding through the real decision-gate hold (milestone-support/09,
// design point 4). Each case drives `statusgen --decision-gate` on a throwaway
// repository against the faked forge of decisionruling_test.go.

const (
	subjRegistry = "schema: graph-repos-v1\ncell: example\nself: ex\nrepos:\n" +
		"  ex:        {cell: example, repo: example-org/example-repo}\n" +
		"  elsewhere: {cell: example, repo: example-org/other-repo}\n"
	subjBrief  = "example:ex:sdlc:18"
	subjPerm   = "00000000-0000-4000-8000-000000000018"
	subjMarker = "<!-- decision-gate: " + subjBrief + " -->"
)

func subjFM(version, extra string) string {
	fm := "---\nbrief: " + subjBrief + "\nid: " + subjPerm + "\ntitle: Brief 18\nwave: 1\neffort: M\ngate: human\n"
	if version != "" {
		fm += "version: " + version + "\n"
	}
	return fm + extra + "---\n\n# Brief 18\n"
}

func subjCard(version int) string {
	return `<!-- assay-card: {"schema":"gate-card/v1","purpose":"decision","brief":"` + subjBrief + `","local":"sdlc/18","repository":"` + rlRepo + `","version":` + strconv.Itoa(version) + `} -->`
}

// subjRun moves brief sdlc/18 to implemented with a recorded ruling, against a
// forge whose comment text, creation time and issue body are given.
func subjRun(t *testing.T, version, comment, created, issue string) (int, string) {
	t.Helper()
	dhSeams(t, &rlForge{
		commentStatus: 200,
		commentBody:   rlCommentJSONWith(rlHuman, "User", rlRepo, rlIssue, comment, created, created),
		issueStatus:   200,
		issueBody:     rlIssueJSON(issue),
	})
	root := dhFixture(t, map[string]string{
		"docs/streams/graph-repos.yaml": subjRegistry,
		dhReadmePath:                    dhReadme(dhRow("18", "todo")),
		dhBriefPath:                     subjFM(version, "decision-issue: 41\n"),
	})
	dhWrite(t, root, map[string]string{
		dhReadmePath: dhReadme(dhRow("18", "implemented")),
		dhBriefPath:  subjFM(version, dhRuledLines()),
	})
	return dhGate(t, root)
}

// milestone-support/09: a ruling binds the exact work subject the
// human named; an alias, revision or card it did not name never carries it.
// regression: #7088
func TestDecisionGateRulingSubject(t *testing.T) {
	const pre = rlPosted                // before the cutover
	const post = "2026-12-02T10:00:00Z" // after the cutover
	line := func(ref, card string) string {
		return "Option 1 for " + dhBoardID + ".\n\nRuling-Subject: " + ref + " card=" + card + "\n"
	}
	issue := "A human decision is needed.\n\n" + subjMarker + "\n"
	withCard := issue + "\n" + subjCard(1) + "\n"
	cases := []struct {
		name, version, comment, created, issue string
		pass                                   bool
		want                                   string
	}{
		{"typed line, no card", "1", line("example:ex:sdlc:b-18@1", "none"), pre, issue, true, ""},
		{"typed line after cutover", "1", line("sdlc:b-18@1", "none"), post, issue, true, ""},
		{"typed line, matching card", "1", line("example:ex:sdlc:b-18@1", workref.CardDigest(subjCard(1))), pre, withCard, true, ""},
		{"wrong revision", "2", line("example:ex:sdlc:b-18@1", "none"), pre, issue, false, "work-subject"},
		{"absent explicit version", "", line("example:ex:sdlc:b-18@1", "none"), pre, issue, false, "brief-version"},
		{"other root, same stream and number", "1", line("example:elsewhere:sdlc:b-18@1", "none"), pre, issue, false, "work-subject"},
		{"other brief", "1", line("example:ex:sdlc:b-19@1", "none"), pre, issue, false, "work-subject"},
		{"duplicate subject lines", "1", line("example:ex:sdlc:b-18@1", "none") + "Ruling-Subject: example:ex:sdlc:b-18@1 card=none\n", pre, issue, false, "subject-line"},
		{"malformed subject line", "1", "Option 1 for " + dhBoardID + ".\nRuling-Subject: example:ex:sdlc:b-18@1\n", pre, issue, false, "subject-line"},
		{"card added after card=none", "1", line("example:ex:sdlc:b-18@1", "none"), pre, withCard, false, "work-subject-could-not-check"},
		{"card removed, marker remains", "1", line("example:ex:sdlc:b-18@1", workref.CardDigest(subjCard(1))), pre, issue, false, "work-subject-could-not-check"},
		{"card changed to version 2", "2", line("example:ex:sdlc:b-18@2", workref.CardDigest(subjCard(1))), pre, issue + "\n" + subjCard(2) + "\n", false, "work-subject-could-not-check"},
		{"marker of another cell", "1", line("example:ex:sdlc:b-18@1", "none"), pre, "A human decision is needed.\n\n<!-- decision-gate: other:ex:sdlc:18 -->\n", false, "work-subject"},
		{"no line, before cutover", "", "Option 1 for " + dhBoardID + ".", pre, issue, true, ""},
		{"no line, after cutover", "", "Option 1 for " + dhBoardID + ".", post, issue, false, "cutover"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out := subjRun(t, tc.version, tc.comment, tc.created, tc.issue)
			if tc.pass {
				if code != 0 {
					t.Fatalf("exit %d, want 0:\n%s", code, out)
				}
				wantContains(t, "--decision-gate report", out, dhBoardID+" RULED")
				return
			}
			if code == 0 {
				t.Fatalf("exit 0, want a refusal:\n%s", out)
			}
			wantContains(t, "--decision-gate report", out, dhBoardID+" REFUSED", tc.want)
		})
	}
}

// The reply each composed decision issue prints passes the decision-gate hold, after the
// cutover, with only the option filled in. The bodies are the desk composer's own output
// (tools/desk TestDecisionReplyPassesGate holds the composer to them).
//
// regression: #7560
func TestDecisionReplyStatusgenGate(t *testing.T) {
	const dir = "../tools/desk/internal/deskkit/testdata/decisionreply"
	for name, version := range map[string]string{"plain": "2", "elided": "3", "carded": "1", "synth": "4"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(dir, name, "body.golden"))
			if err != nil {
				t.Fatal(err)
			}
			body := strings.TrimSuffix(string(raw), "\n")
			_, rest, ok := strings.Cut(body, "\n```text\n")
			reply, _, closed := strings.Cut(rest, "\n```\n")
			if !ok || !closed {
				t.Fatalf("no pasteable reply block in:\n%s", body)
			}
			reply = strings.Replace(reply, "<option>", "1", 1)
			code, out := subjRun(t, version, reply, "2026-12-02T10:00:00Z", body)
			if code != 0 {
				t.Fatalf("exit %d for the pasted reply:\n%s\n%s", code, reply, out)
			}
			wantContains(t, "--decision-gate report", out, dhBoardID+" RULED")
		})
	}
}

// Which reply this gate binds on each shared card fixture: with card=none, with the card's
// digest, or neither. The desk composer offers a reply only where its own gate binds the same
// one (tools/desk TestDecisionCardBothGates).
//
// regression: #9628
func TestDecisionCardStatusgenGate(t *testing.T) {
	raw, err := os.ReadFile("../tools/desk/internal/deskkit/testdata/decisioncard/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Name, Card, Statusgen string }
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) == 0 {
		t.Fatal(len(cases), err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			binds := func(card string) bool {
				code, _ := subjRun(t, "2", "sdlc/18: 1\nRuling-Subject: example:ex:sdlc:b-18@2 card="+card,
					"2026-12-02T10:00:00Z", subjMarker+"\n\n"+tc.Card+"\n")
				return code == 0
			}
			digest := "none"
			if i := strings.Index(tc.Card, "<!-- assay-card: "); i >= 0 {
				line, _, _ := strings.Cut(tc.Card[i:], "\n")
				digest = workref.CardDigest(strings.TrimSuffix(line, "`"))
			}
			got := ""
			if binds("none") {
				got = "none"
			} else if binds(digest) {
				got = "card"
			}
			if got != tc.Statusgen {
				t.Errorf("this gate binds %q, recorded %q", got, tc.Statusgen)
			}
		})
	}
}

// The console's decision comments pass the hold when an accepted author posts them.
//
// regression: #9628
func TestConsoleReplyStatusgenGate(t *testing.T) {
	issue, err := os.ReadFile("../tools/desk/internal/deskkit/testdata/decisionreply/plain/body.golden")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"console", "signed"} {
		comment, err := os.ReadFile("../deskd/internal/answer/testdata/rulingsubject/" + name + ".golden")
		if err != nil {
			t.Fatal(err)
		}
		if code, out := subjRun(t, "2", string(comment), "2026-12-02T10:00:00Z", string(issue)); code != 0 {
			t.Errorf("%s: exit %d:\n%s", name, code, out)
		}
	}
}

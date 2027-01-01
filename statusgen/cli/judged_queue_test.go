package cli

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

// The placeholder of an issue is work only when somebody judged it to be, and to be this very issue.
// One with a label that sends it elsewhere is none, nor one whose judgment cannot be read.
func TestWhichJudgedIssuesAreWork(t *testing.T) {
	r := loopRepo(t)
	const page, side = "docs/streams/issue-loop/issue-77.md", "docs/streams/issue-loop/issue-77.handoff.json"
	const judged = "handoff: issue-77.handoff.json\nhandoff-opened: \"2026-10-25T12:00:00Z\"\n"
	repair := func(successor string) string {
		return `{"schema":"intake-handoff-v1","item":"acme/app#77","opened":"2026-10-25T12:00:00Z","revision":1,"deciding_role":"intake-desk","disposition":"repair","delivered":false,"route":"repair","successor":"` + successor + `","author_tier":"","external_role":"","required_action":"","wake_condition":"","evidence":"acme/app#77","verification":null}` + "\n"
	}
	own := repair("acme/app#77")
	open := r.snapshot(&tree.Forge{At: clock, Branches: tree.Read("main"), Issues: map[int]*tree.Issue{77: plainIssue(77, "a bug", "bug")}})
	for name, c := range map[string]struct {
		labels, lines, side string
		work                bool
	}{
		"nobody judged it":           {"bug", "", own, false},
		"judged to be repaired":      {"bug", judged, own, true},
		"the short name of itself":   {"bug", judged, repair("#77"), true},
		"itself in capitals":         {"bug", judged, repair("ACME/APP#77"), true},
		"a brief does it":            {"bug", judged, repair("repair/01"), false},
		"another issue does it":      {"bug", judged, repair("acme/app#78"), false},
		"an issue of its number":     {"bug", judged, repair("other/repo#77"), false},
		"the judgment does not read": {"bug", judged, "{broken", false},
		"the judgment is empty":      {"bug", judged, "", false},
		"to a desk":                  {`"to:worker"`, judged, own, false},
		"to nobody":                  {`"to:"`, judged, own, false},
		"it waits for a decision":    {"needs-decision", judged, own, false},
		"a question":                 {"question", judged, own, false},
		"for whoever wants to help":  {`"help wanted"`, judged, own, false},
		"it only asks for a review":  {"review-request", judged, own, false},
	} {
		r.write(page, "---\nschema: placeholder-v1\nbrief: issue-loop/issue-77\nissue: 77\nrepo: acme/app\nwave: 0\nstatus: todo\nlabels: ["+c.labels+"]\n"+c.lines+"---\nSee the issue.\n")
		r.write(side, c.side)
		code, out, errs := r.run("queue", "--json", "--forge-snapshot", open)
		if got := strings.Contains(out, `"brief":"issue-loop/issue-77"`); got != c.work {
			t.Errorf("%s: in the queue %v, exit %d\n%s%s", name, got, code, out, errs)
		}
	}
}

// Without the commit that a change is compared with, nobody knows what the change does.
func TestAChangeAgainstNothing(t *testing.T) {
	r := newRepo(t)
	at := r.snapshot(&tree.Forge{At: clock})
	for command, says := range map[string]string{"--lint": "nowhere", "--corroborate": "[gate-no-base]"} {
		if code, out, errs := r.run(command, "--base", "nowhere", "--forge-snapshot", at); code == Yes || !strings.Contains(out+errs, says) {
			t.Errorf("%s: exit %d\n%s%s", command, code, out, errs)
		}
	}
}

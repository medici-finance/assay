package cli

import (
	"strings"
	"testing"
)

// TestAnIssueIsWorkOnceItIsJudged: the page of an issue is offered as work only when somebody who may
// judged it, the judgment is of this opening and names this issue itself, and no label gives it to somebody.
func TestAnIssueIsWorkOnceItIsJudged(t *testing.T) {
	r := newRepo(t)
	const dir = "docs/streams/flow/"
	r.write(dir+"README.md", "---\nstream: flow\ntitle: Flow\nserves: app\nstatus: active\npriority: P1\nrepo: acme/app\n---\n# Flow\n")
	const page = "---\nschema: placeholder-v1\nbrief: flow/issue-77\nissue: 77\nrepo: acme/app\ngate: model\neffort: S\nstatus: todo\n"
	const judged = page + "handoff: h.json\nhandoff-opened: \"2029-12-25T12:00:00Z\"\n"
	word := func(successor string) string {
		return `{"schema":"intake-handoff-v1","item":"acme/app#77","opened":"2029-12-25T12:00:00Z","revision":1,"deciding_role":"intake-desk","disposition":"repair","delivered":false,"route":"repair","successor":"` + successor +
			`","author_tier":"","external_role":"","required_action":"","wake_condition":"","evidence":"acme/app#77","verification":null}`
	}
	label := func(l string) string { return judged + "labels: [\"" + l + "\"]\n" }
	for name, c := range map[string]struct {
		page, word string
		work       bool
	}{
		"nobody judged it":              {page, "", false},
		"judged":                        {judged, word("acme/app#77"), true},
		"judged, by the number alone":   {judged, word("#77"), true},
		"judged, in capitals":           {judged, word("ACME/APP#77"), true},
		"the next step is a brief":      {judged, word("alpha/01"), false},
		"the next step is another":      {judged, word("acme/app#78"), false},
		"the same number elsewhere":     {judged, word("acme/lib#77"), false},
		"a judgment that does not read": {judged, "{broken", false},
		"a judgment that is not there":  {judged, "", false},
		"opened again since":            {strings.Replace(judged, "2029-12-25", "2029-12-28", 1), word("acme/app#77"), false},
		"for the worker":                {label("to:worker"), word("acme/app#77"), false},
		"for nobody":                    {label("to:"), word("acme/app#77"), false},
		"waits for a decision":          {label("needs-decision"), word("acme/app#77"), false},
		"a question":                    {label("question"), word("acme/app#77"), false},
		"help wanted":                   {label("help wanted"), word("acme/app#77"), false},
		"waits for a review":            {label("review-request"), word("acme/app#77"), false},
		"a label that says nothing":     {label("bug"), word("acme/app#77"), true},
	} {
		r.write(dir+"issue-77.md", c.page+"---\nSee issue #77.\n")
		if c.word != "" {
			r.write(dir+"h.json", c.word)
		}
		r.commit(checker, name)
		if code, out, errs := r.run("--next-up"); code != Yes || strings.Contains(out, `"brief":"flow/issue-77"`) != c.work {
			t.Errorf("%s: exit %d, want it offered %t\n%s%s", name, code, c.work, out, errs)
		}
		if c.word != "" {
			r.git("rm", "-q", dir+"h.json")
			r.commit(checker, "clear")
		}
	}
}

// TestAJudgmentLeavesTheExitsAlone: an idea from before is not judged yet, and the judgment put beside it
// is told as one. What the register says of how ideas ended stays the same, byte for byte.
func TestAJudgmentLeavesTheExitsAlone(t *testing.T) {
	r := newRepo(t)
	const at = "docs/streams/intake/completed/I-a"
	const page = "---\nid: I-a\ndate: 2029-10-25\ntitle: T\ndisposition: scoped\nscoped-to: issue #77\ntriaged: 2029-10-25\ntriaged-by: intake-desk\ntriager-tier: strong\n---\nText.\n"
	r.write(at+".md", page)
	ask := func(name string) string {
		code, out, errs := r.run(name, "--json")
		if code != Yes || out == "" {
			t.Fatalf("%s: exit %d\n%s%s", name, code, out, errs)
		}
		return out
	}
	was := ask("--intake-exits")
	if out := ask("--intake-handoffs"); !strings.Contains(out, `"classification-needed"`) {
		t.Errorf("an idea from before: %s", out)
	}
	r.write(at+".json", `{"schema":"intake-handoff-v1","item":"I-a","opened":"2029-10-25T12:00:00Z","revision":1,"deciding_role":"intake-desk","disposition":"repair","delivered":false,"route":"repair","successor":"acme/app#77",`+
		`"author_tier":"","external_role":"","required_action":"","wake_condition":"","evidence":"acme/app#77","verification":null}`)
	r.write(at+".md", strings.Replace(page, "triager-tier", "handoff: I-a.json\nhandoff-opened: \"2029-10-25T12:00:00Z\"\ntriager-tier", 1))
	if out := ask("--intake-handoffs"); !strings.Contains(out, `"observed"`) {
		t.Errorf("the judgment is not told: %s", out)
	}
	if now := ask("--intake-exits"); now != was || !strings.Contains(was, "I-a") {
		t.Errorf("the exits were\n%s\nand are\n%s", was, now)
	}
}

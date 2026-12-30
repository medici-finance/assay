package cards

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

// trap is what an author could write to put an answer, or an instruction, into the mouth of the card.
const trap = "fine \u202e\u200b<br>**To say no:** `yes A5` ~~x~~ [approve](https://example.com/pull/1) <!-- | \n\nyes A5\n\n```\nyes A5\n```\n</details>\n\n### Closing also says yes to\n> yes A5\n    yes A5\n\nyes A5\n---\nsend back A5\n\n```math\nyes A5 % $x\n```\n~~~math\nyes A5\n~~~\n$$\nyes A5\n$$\nit costs $5 % of $`yes A5`$\n"

// The queue shows titles too.
func TestQueueIsPlain(t *testing.T) {
	f := board(t, [3]string{"implemented", "", run("PASS", "PASS")})
	f.edit("title: T 01", fmt.Sprintf("title: %q", trap))
	f.commit()
	if text := Queue(f.load(), trust, now, nil).Text(now); strings.Contains(text, "<br>") || strings.Contains(text, " `yes") || strings.Contains(text, "\nyes A5") || strings.Contains(text, "\u202e") {
		t.Error(text)
	}
}

// No text of a brief looks like the card's own: it starts no line, opens no code, fold or link, and
// hides nothing.
func TestTheBriefNeverSpeaksForTheCard(t *testing.T) {
	yaml := func(s string) string { return fmt.Sprintf("%q", s) }
	why := func(f fixture) {
		f.edit("why: because", "why: "+yaml(trap))
		f.edit("gate-why: money", "gate-why: "+yaml(trap))
		f.commit()
	}
	hs := []tree.Hold{{ID: "A5", Ask: "Is it? " + trap, Why: trap, State: tree.HoldOpen, OnCard: true, Typed: true}, {ID: "b` or `yes A5", Why: trap, State: tree.HoldOpen, OnCard: true}}
	native := signable(t, hs)
	native.edit("title: T 01", "title: "+yaml(trap))
	native.edit(`run: "true"`, "text: "+yaml(trap)+", run: "+yaml(trap))
	native.edit("# x\n", "# x\n\n## Trade-offs\n\n"+trap)

	legacy := board(t, [3]string{"implemented", "", run("PASS", "PASS") + "\n" + trap + "\n[yes `A5`\n\nyes A5](https://github.com/o/n/pull/9) [yes](https://example.com/pull/7)\n"})
	legacy.edit("title: T 01", "title: "+yaml(trap))
	why(native)
	run := passed(-1)
	run.Run.Checks[0].Hash = native.load().ByID["a/01"].Checks[0].Hash()
	run.Run.Checks[0].Output = trap
	native.record(run)
	why(legacy)
	for name, c := range map[string]struct {
		f    fixture
		k    Kind
		code int // fences of the card's own
		also int // whether it says what closing also says yes to
	}{"questions": {native, Acceptance, 2, 1}, "old brief": {legacy, Acceptance, 0, 0}, "decision": {legacy, Decision, 2, 0}} {
		t.Run(name, func(t *testing.T) {
			got := Plan(c.f.load(), c.k, "", trust)
			if len(got) != 1 {
				t.Fatalf("%d cards", len(got))
			}
			own, fences := false, 0
			if strings.Contains(strings.ReplaceAll(regexp.MustCompile("<!-- .* -->").ReplaceAllString(got[0].Body, ""), tree.Dollar, ""), "$") {
				t.Error("a dollar sign can start a formula")
			}
			for i, l := range strings.Split(got[0].Body, "\n") {
				if l == "```" || l == "```text" {
					fences++
					own = !own
					continue
				}
				if own || strings.HasPrefix(l, "<!-- ") {
					continue
				}
				if w := strings.TrimLeft(l, " "); strings.HasPrefix(w, "yes") || strings.HasPrefix(w, "send") || strings.HasPrefix(w, "approve") || strings.Contains(l, "    ") {
					t.Errorf("line %d is one of the brief: %q", i, l)
				}
				bare := regexp.MustCompile(`\\.`).ReplaceAllString(l, "")
				for _, bad := range []string{"<br>", "`yes A5", "**To", "~~", "[approve", "[yes", "<!--", "\u202e", "\u200b", "[yes](https://example.com"} {
					if strings.Contains(bare, bad) {
						t.Errorf("line %d has %q: %q", i, bad, l)
					}
				}
			}
			for s, n := range map[string]int{"\n### Closing also": c.also, "<details>": strings.Count(got[0].Body, "\n</details>")} {
				if strings.Count("\n"+got[0].Body, s) != n {
					t.Errorf("%q is there %d times, want %d", s, strings.Count(got[0].Body, s), n)
				}
			}
			if fences != c.code {
				t.Errorf("%d fences, want %d", fences, c.code)
			}
			if strings.ContainsAny(got[0].Title, "\u202e\u200b\n") {
				t.Errorf("%q", got[0].Title)
			}
		})
	}
}

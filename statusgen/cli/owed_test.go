package cli

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

// Work that landed before its brief had its design record, its ruling or both is not offered again.
// The page has it in one section with what is missing and whose turn it is, names it once in the
// queue, and nowhere under work to be checked. No table of a stream changes.
func TestLandedWorkWithoutItsRecordIsOwed(t *testing.T) {
	r := newRepo(t)
	guard := func(b string) string {
		return strings.NewReplacer("gate: model", "gate: human\ngate-why: it cannot be undone", "irreversible: no", "irreversible: yes").Replace(b)
	}
	none := "depends: []\n"
	r.streams(map[string]string{"rec": "P1"}, map[string][]string{"rec": {none, none, none, none, "depends: [rec/01, rec/02, rec/03]\n"}})
	at := func(n string) string { return "docs/streams/rec/brief-" + n + "-x.md" }
	r.write(at("01"), guard(r.read(at("01"))))
	r.write(at("02"), strings.Replace(r.read(at("02")), "gate: model", "gate: human\ngate-why: a person decides\ndecision-issue: 41", 1))
	r.write(at("02"), strings.Replace(r.read(at("02")), "authored: 2029-12-01", "authored: 2026-09-05", 1)) // before the design rule
	r.write(at("03"), strings.Replace(guard(r.read(at("03"))), "gate: human", "gate: human\ndecision-issue: 42", 1))
	r.run("regen", "--readmes")
	r.commit(checker, "add briefs (#5)")
	r.write("src/x.txt", "work\n")
	for i, n := range []string{"01", "02", "03"} {
		r.write("src/"+n+".txt", "work\n")
		r.commit(worker, "do it (#"+string(rune('7'+i))+")\n\nBrief: rec/"+n)
	}
	const readme = "docs/streams/rec/README.md"
	was := r.read(readme)
	if code, out, errs := r.run(); code != Yes {
		t.Fatalf("exit %d\n%s%s", code, out, errs)
	}
	page := r.read("STATUS.md")
	_, rest, _ := strings.Cut(page, "## Next up\n")
	next, rest, _ := strings.Cut(rest, "## Delivered, record owed (3)\n")
	owed, rest, found := strings.Cut(rest, "\n## ")
	if !found || strings.Count(next, "rec/01 → PR #7, rec/02 → PR #8, rec/03 → PR #9.") != 1 || strings.Count(next, "rec/0") != 3 || !strings.Contains(next, "| rec | 04 — ") || strings.Contains(next, "| rec | 01") {
		t.Errorf("the queue:\n%s", next)
	}
	for _, row := range []string{
		"| rec/01 | todo | PR #7 | design record; decision issue | file the decision issue; the driver then rules | desk |",
		"| rec/02 | todo | PR #8 | ruling | ",
		"| rec/03 | todo | PR #9 | design record; ruling | ",
	} {
		if strings.Count(owed, row) != 1 {
			t.Errorf("no row %q in\n%s", row, owed)
		}
	}
	if strings.Contains(rest, "rec/0") || !strings.Contains(rest, "Awaiting verification / review (0: ") {
		t.Errorf("it is named again below:\n%s", rest)
	}
	if code, out, errs := r.run("--next-up"); code != Yes || !strings.Contains(out, `"brief":"rec/04"`) || strings.Count(out, `"brief":"rec/`) != 1 {
		t.Errorf("offered as work: exit %d\n%s%s", code, out, errs)
	}
	told := func(when string) { // the job's list says which change delivered each brief it holds
		_, out, errs := r.run("reconcile", "--json")
		var got struct {
			Held []struct {
				ID, Merge string
				PR        int
			}
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Held) != 3 {
			t.Fatalf("%s: %v\n%s%s", when, err, out, errs)
		}
		for i, h := range got.Held {
			if want := r.git("rev-parse", "HEAD~"+strconv.Itoa(2-i)); h.ID != "rec/0"+strconv.Itoa(i+1) || h.PR != 7+i || h.Merge != strings.TrimSpace(want) {
				t.Errorf("%s: %+v, want the merge %s", when, h, want)
			}
		}
	}
	told("found now")
	if code, out, errs := r.run("reconcile", "--apply"); code != Yes || !strings.Contains(out, "held 3 brief(s)") {
		t.Errorf("the job: exit %d\n%s%s", code, out, errs)
	}
	told("on record")
	r.run("regen", "--readmes")
	if now := r.read(readme); now != was {
		t.Errorf("the table changed\n%s\nto\n%s", was, now)
	}
}

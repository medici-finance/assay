package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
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

// A merge that changed only pages does not deliver a brief about code. The board does not offer the
// brief again, and says why and who has to act; it is not sent to an operator, who can do nothing.
// regression: #10029
func TestOnlyPagesLandedIsNamed(t *testing.T) {
	r := newRepo(t)
	r.streams(map[string]string{"rec": "P1"}, map[string][]string{"rec": {"depends: []\nfiles: [src/01.txt, docs/a.md]\n", "depends: []\n"}})
	r.run("regen", "--readmes")
	r.commit(checker, "add briefs (#5)")
	r.write("docs/a.md", "# A page\n")
	r.commit(worker, "the page (#7)\n\nBrief: rec/01")
	if code, out, errs := r.run(); code != Yes {
		t.Fatalf("exit %d\n%s%s", code, out, errs)
	}
	page := r.read("STATUS.md")
	const why = "rec/01 (implementer: a merge names it, not proven; #7 changes only documentation, and the brief names other files, so it does not deliver the brief; land the rest of the work, or correct the files of the brief if there is none)."
	if strings.Count(page, why) != 1 || strings.Contains(page, "| rec | 01") || !strings.Contains(page, "| rec | 02 — ") {
		t.Errorf("want once %q in\n%s", why, page)
	}
	if code, out, errs := r.run("--next-up"); code != Yes || strings.Contains(out, `"brief":"rec/01"`) || !strings.Contains(out, `"brief":"rec/02"`) {
		t.Errorf("offered as work: exit %d\n%s%s", code, out, errs)
	}
}

// The board quotes what a brief says about its delivery. A line break in those words adds no line to
// the page.
// regression: #10029
func TestQuotedWordsStayOnTheirLine(t *testing.T) {
	r := newRepo(t)
	r.streams(map[string]string{"rec": "P1"}, map[string][]string{"rec": {
		`depends: []` + "\n" + `delivery: [{in: "far\n\n**Forged**\r\r| rec | 09 |\r\nfar#7", covers: partial}]` + "\n", "depends: []\n"}})
	r.run("regen", "--readmes")
	r.commit(checker, "add briefs (#5)")
	r.write("src/01.txt", "work\n")
	r.commit(worker, "do it (#7)\n\nBrief: rec/01")
	if code, out, errs := r.run(); code != Yes {
		t.Fatalf("exit %d\n%s%s", code, out, errs)
	}
	page := r.read("STATUS.md")
	const quoted = "a delivery entry calls far  **Forged**  | rec | 09 | far#7 a part of the work"
	if strings.Count(page, quoted) != 1 {
		t.Errorf("want once %q in\n%s", quoted, page)
	}
}

// What is held is worked out from the work itself at each reading. The list that the board job once
// wrote into a commit holds and names nothing, neither on main nor in a branch that was merged later;
// work that landed is held by a reading that writes no page; and git is asked as often for three
// such briefs as for one.
// regression: #10029
func TestHeldIsWorkedOutAnew(t *testing.T) {
	const list = "chore(board): reconcile 2029-12-30\n\nreconcile --apply: held 1 row(s)\n  rec/04  todo -> implemented   [PR #9 (merged 0123456789ab)]"
	r := newRepo(t)
	none := "depends: []\n"
	r.streams(map[string]string{"rec": "P1"}, map[string][]string{"rec": {none, none, none, none, "depends: [rec/01, rec/02, rec/03]\n"}})
	for _, n := range []string{"01", "02", "03"} {
		at := "docs/streams/rec/brief-" + n + "-x.md"
		r.write(at, strings.NewReplacer("gate: model", "gate: human\ngate-why: it cannot be undone", "irreversible: no", "irreversible: yes").Replace(r.read(at)))
	}
	r.run("regen", "--readmes")
	r.commit(checker, "add briefs (#5)")
	r.write("note.txt", "1\n")
	r.commit(checker, list)
	r.git("checkout", "-q", "-b", "topic")
	r.write("topic.txt", "2\n")
	r.commit(checker, strings.Replace(list, "12-30", "12-31", 1))
	r.git("checkout", "-q", "main")
	r.write("note.txt", "3\n")
	r.commit(checker, "beside it")
	r.git("-c", "user.name=w", "-c", "user.email=w@example.org", "merge", "-q", "--no-ff", "-m", "merge the topic (#6)", "topic")
	reads := func(held string) int {
		t.Helper()
		trace := filepath.Join(t.TempDir(), "trace")
		t.Setenv("GIT_TRACE", trace) // the tree is read with the environment of the process, the rest with that of the run
		code, out, errs := r.runIn([]string{"GIT_TRACE=" + trace}, "--next-up")
		if code != Yes || !strings.Contains(out, `"brief":"rec/04"`) {
			t.Errorf("rec/04 was never delivered, and is not offered: exit %d\n%s%s", code, out, errs)
		}
		for _, n := range strings.Fields(held) {
			if strings.Contains(out, `"brief":"rec/`+n+`"`) {
				t.Errorf("rec/%s landed, and is offered\n%s", n, out)
			}
		}
		raw, err := os.ReadFile(trace)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(raw), "trace: built-in: git ")
	}
	land := func(n, pr string) {
		r.write("src/"+n+".txt", "work\n")
		r.commit(worker, "do it (#"+pr+")\n\nBrief: rec/"+n)
	}
	land("01", "7")
	one := reads("01")
	land("02", "8")
	land("03", "9")
	if three := reads("01 02 03"); one == 0 || three != one {
		t.Errorf("git was started %d times with one brief held and %d times with three", one, three)
	}
	if code, out, errs := r.run(); code != Yes {
		t.Fatalf("exit %d\n%s%s", code, out, errs)
	}
	page := r.read("STATUS.md")
	_, owed, _ := strings.Cut(page, "## Delivered, record owed (3)\n")
	owed, _, _ = strings.Cut(owed, "\n## ")
	if strings.Count(owed, "| rec/0") != 3 || strings.Contains(owed, "rec/04") {
		t.Errorf("the list is not the three that landed:\n%s", page)
	}
}

package poll

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/importer"
)

// imported is a delivered brief of three rows: 1 and 2 have a check, 3 needs a person.
func imported(t *testing.T) *world {
	w := delivered(t)
	brief := md("1|`x`|exit 0", "2|`y`|exit 0", "3|`z`|looks right")
	digests, err := importer.RowDigests(brief)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := json.Marshal([]importer.Row{{ID: "3", Digest: digests["3"], Reasons: []importer.Reason{{Kind: "expect", Detail: "x"}}}})
	w.commit(repoA, epoch+25, map[string]string{mdFile: brief, uFile: string(list), oneFile: converted("1"),
		strings.Replace(oneFile, "1.yaml", "2.yaml", 1): converted("2")})
	w.look()
	w.end(credit.Pass)
	return w
}

func (w *world) brief(state credit.State, says string) *Report {
	w.Helper()
	r := w.look()[0]
	if b := r.Briefs["s/01"]; b.State != state || !strings.Contains(b.Reason, says) {
		w.Errorf("the brief is %s, %q; want %s, %q", b.State, b.Reason, state, says)
	}
	return r
}

func TestBriefIsVerifiedOnlyWithEveryRow(t *testing.T) {
	w := imported(t)
	if n := len(w.runs()); n != 4 {
		t.Fatalf("%d runs", n)
	}
	w.brief(credit.NotVerified, "2 of 3 rows proven; 1 needs a person: 3")

	proven := w.tip(repoA)
	second := strings.Replace(oneFile, "1.yaml", "2.yaml", 1)
	third := strings.Replace(oneFile, "1.yaml", "3.yaml", 1)
	two := md("1|`x`|exit 0", "2|`y`|exit 0")
	for _, c := range []struct {
		name  string
		files map[string]string // "" deletes
		state credit.State
		says  string
	}{
		{"the list is deleted", map[string]string{uFile: ""}, credit.NotVerified, "2 of 3 rows proven; row 3 has neither"},
		{"the list is emptied", map[string]string{uFile: "[]"}, credit.NotVerified, "row 3 has neither"},
		{"the list is a blank file", map[string]string{uFile: "\n"}, credit.NotVerified, "unconverted.json: "},
		{"the row and the list are gone", map[string]string{uFile: "", mdFile: two}, credit.Verified, "2 of 2 rows proven; every check passed at " + proven + " or later" + notRepeated},
		{"a row is added later", map[string]string{uFile: "", mdFile: md("1|`x`|exit 0", "2|`y`|exit 0", "4|`new`|exit 0")}, credit.NotVerified, "row 4 has neither"},
		{"an empty row is added", map[string]string{uFile: "", mdFile: md("1|`x`|exit 0", "2|`y`|exit 0", "4||")}, credit.NotVerified, "row 4 has neither"},
		{"a row is renumbered", map[string]string{uFile: "", mdFile: md("1|`x`|exit 0", "5|`y`|exit 0")}, credit.NotVerified, "row 2 has a check, but the brief has no such row"},
		{"two rows swap numbers", map[string]string{uFile: "", mdFile: md("2|`x`|exit 0", "1|`y`|exit 0")}, credit.NotVerified, "0 of 2 rows proven; row 2 changed since the check was written; row 1 changed"},
		{"a row is rewritten", map[string]string{uFile: "", mdFile: md("1|`x`|exit 0", "2|`y`|exit 1")}, credit.NotVerified, "row 2 changed since the check was written"},
		{"a listed row is rewritten", map[string]string{mdFile: md("1|`x`|exit 0", "2|`y`|exit 0", "3|`z`|other")}, credit.NotVerified, "row 3 changed since it was listed"},
		{"a listed row has no digest", map[string]string{uFile: `[{"row":"3"}]`}, credit.NotVerified, "row 3 is listed as having no check, without the digest"},
		{"a check has no digest", map[string]string{uFile: "", mdFile: two, second: strings.Replace(checkYAML(repoA, "s/01#2"), "row-digest", "intent", 1)}, credit.NotVerified, "row 2 has a check that does not say"},
		{"a digest for another row", map[string]string{uFile: "", mdFile: two, second: strings.Replace(converted("1"), "id: s/01#1", "id: s/01#2", 1)}, credit.NotVerified, "row 2 changed since the check was written"},
		{"converted from another brief", map[string]string{uFile: "", mdFile: two, second: converted("2", "brief-01-title", "brief-01-other")}, credit.NotVerified, "converted-from does not name row 2"},
		{"a check was amended", map[string]string{uFile: "", mdFile: two, second: converted("2", "['y']", "[z]", "triggers:", "amended: 'command: no docker'\ntriggers:")}, credit.NotVerified, "1 of 2 rows proven; row 2 has a check that differs from the brief: change row 2 of the brief"},
		{"the amended line was deleted", map[string]string{uFile: "", mdFile: two, second: converted("2", "['y']", "[z]")}, credit.NotVerified, "1 of 2 rows proven; row 2 has a check that differs from the brief (run) and does not say so"},
		{"a check is deleted", map[string]string{second: ""}, credit.NotVerified, "1 of 3 rows proven; 1 needs a person: 3; row 2 has neither"},
		{"two rows share a number", map[string]string{uFile: "", mdFile: md("1|`x`|exit 0", "2|`y`|exit 0", "2|`q`|exit 0")}, credit.NotVerified, "its Verify table: "},
		{"no table", map[string]string{uFile: "", mdFile: "# T\n\n## Verify\n\nlater\n"}, credit.NotVerified, "its Verify table: "},
		{"the brief is gone", map[string]string{mdFile: ""}, credit.NotVerified, "the brief has 0 files"},
		{"two briefs", map[string]string{strings.Replace(mdFile, "title", "other", 1): two}, credit.NotVerified, "the brief has 2 files"},
		{"no delivery file", map[string]string{dFile: ""}, credit.NotVerified, "the delivering change is not known"},
		{"a check that cannot be read", map[string]string{uFile: "", mdFile: two, third: "::"}, credit.NotVerified, "3.yaml: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := *w
			w.T = t
			before := w.tip(repoA)
			defer w.git(repoA, epoch+30, "reset", "-q", "--hard", before)
			runs := len(w.runs())
			files := map[string]string{}
			for f, text := range c.files {
				if text == "" {
					w.git(repoA, epoch+30, "rm", "-q", f)
				} else {
					files[f] = text
				}
			}
			w.commit(repoA, epoch+30, files)
			w.brief(c.state, c.says)
			// A changed spec runs again even when it can prove no row yet: its result is shown.
			if n := len(w.runs()); n != runs && (c.files[second] == "" || n != runs+2) {
				t.Errorf("%d more runs", n-runs)
			}
		})
	}
}

// Before its row is changed back, a check that was refused is not run at all.
func TestCheckForAChangedRowIsNotRun(t *testing.T) {
	w := delivered(t)
	w.commit(repoA, epoch+30, map[string]string{oneFile: converted("1"), mdFile: md("1|`x`|exit 7")})
	if r := w.look()[0]; len(w.runs()) != 0 || !strings.Contains(r.Refused["s/01#1"], "row 1 changed since the check was written") {
		t.Errorf("%d runs, refused %v", len(w.runs()), r.Refused)
	}
	w.commit(repoA, epoch+40, map[string]string{oneFile: strings.Replace(converted("1"), "row-digest", "intent", 1)})
	if r := w.look()[0]; len(w.runs()) != 0 || !strings.Contains(r.Refused["s/01#1"], "no row-digest") {
		t.Errorf("%d runs, refused %v", len(w.runs()), r.Refused)
	}
	w.commit(repoA, epoch+45, map[string]string{oneFile: converted("1"), mdFile: md("4|`x`|exit 0")})
	if r := w.look()[0]; len(w.runs()) != 0 || r.Refused["s/01#1"] != "the brief has no row 1" {
		t.Errorf("%d runs, refused %v", len(w.runs()), r.Refused)
	}
	w.commit(repoA, epoch+50, map[string]string{mdFile: "# T\n"})
	r := w.brief(credit.NotVerified, "0 of 0 rows proven; not proven: 1 not-verified; brief-01-title.md: its Verify table: ")
	if len(w.runs()) != 0 || !strings.Contains(r.Refused["s/01#1"], "cannot be read") {
		t.Errorf("%d runs, refused %v", len(w.runs()), r.Refused)
	}
}

func TestBrokenFilesAreRefusedByName(t *testing.T) {
	w := delivered(t)
	w.look()
	w.end(credit.Pass)
	second := "docs/streams/s/checks/01/2.yaml"
	for name, text := range map[string]string{
		"not yaml":        "::",
		"unknown field":   checkYAML(repoA, "s/01#2") + "surprise: 1\n",
		"id used twice":   checkYAML(repoA, "s/01#1"),
		"another brief":   checkYAML(repoA, "s/02#1"),
		"another subject": checkYAML(repoB, "s/01#2"),
	} {
		n := len(w.runs())
		w.commit(repoA, epoch+30, map[string]string{second: text})
		r := w.brief(credit.NotVerified, "2.yaml: ")
		if r.Refused[second] == "" || len(w.runs()) != n {
			t.Errorf("%s: refused %v, %d runs more", name, r.Refused, len(w.runs())-n)
		}
	}
	for name, text := range map[string]string{
		"no such image":     checkYAML(repoA, "s/01#2", "image: runner", "image: other"),
		"not a valid check": checkYAML(repoA, "s/01#2", "60s", "0s"),
	} {
		n := len(w.runs())
		w.commit(repoA, epoch+30, map[string]string{second: text})
		if r := w.look()[0]; len(r.Refused) != 2 || len(w.runs()) != n {
			t.Errorf("%s: refused %v, %d runs more", name, r.Refused, len(w.runs())-n)
		}
	}
	for name, text := range map[string]string{
		"a short head": deliveryYAML(w.base, "abc"), "another version": strings.Replace(deliveryYAML(w.base, w.head), "v1", "v2", 1),
		"base equal to head": deliveryYAML(w.head, w.head), "no base": strings.Replace(deliveryYAML(w.base, w.head), "base: "+w.base+"\n", "", 1),
	} {
		w.commit(repoA, epoch+30, map[string]string{second: checkYAML(repoA, "s/01#2"), dFile: text})
		if r := w.look()[0]; len(r.Refused) == 0 || r.Wanted != 0 || r.Briefs["s/01"].State != credit.NotVerified {
			t.Errorf("delivery file with %s: %+v", name, r)
		}
	}
}

package train

import (
	"strings"
	"testing"
	"time"
)

var noon = time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) time.Time { return noon.Add(-d) }

// waiting is a state in which a repair is due: every case below changes one thing in it.
func waiting() Facts {
	return Facts{
		Now: noon, Version: "v1.2.4",
		Line: []Merge{
			{SHA: "board", When: ago(time.Hour), Files: []string{"STATUS.md", "docs/streams/x/README.md"}},
			{SHA: "fix", When: ago(3 * time.Hour), Files: []string{"tools/desk/cmd/x/main.go", "changelog/x.md"}, Fixes: true},
			{SHA: "add", When: ago(30 * time.Hour), Files: []string{"plugins/assay/skills/x/SKILL.md"}},
			{SHA: "pair", When: ago(40 * time.Hour), Files: []string{"containers/base/Dockerfile", "changelog/pair-v1.2.3.md"}},
			{SHA: "roll", When: ago(41 * time.Hour), Files: []string{"CHANGELOG.md", "plugins/assay/.claude-plugin/plugin.json"}},
		},
		Runs:   []Run{{Number: "7", SHA: "released", Status: "completed", Conclusion: "success", Created: ago(43 * time.Hour)}},
		Checks: map[string]string{"fix": "passed"},
	}
}

func TestDecide(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*Facts)
		start  bool
		person bool
		why    string
	}{
		{"a repair after a quiet time", func(*Facts) {}, true, false, "A repair is waiting, and nothing"},
		{"a run is live", func(f *Facts) { f.Runs = append([]Run{{Number: "8", Status: "waiting", Created: noon}}, f.Runs...) }, false, false, "run 8 is still going"},
		{"an older run is live", func(f *Facts) { f.Runs = append(f.Runs, Run{Number: "6", Status: "queued"}) }, false, false, "run 6 is still going"},
		{"only a board change, a pairing and the roll", func(f *Facts) { f.Line = append(f.Line[:1], f.Line[3:]...) }, false, false, "Nothing that ships"},
		{"nothing at all", func(f *Facts) { f.Line = nil }, false, false, "Nothing that ships"},
		{"merged a moment ago", func(f *Facts) { f.Line[1].When = ago(time.Hour) }, false, false, "once nothing that ships"},
		{"a later change resets the quiet time", func(f *Facts) {
			f.Line = append([]Merge{{SHA: "more", When: ago(time.Minute), Files: []string{"statusgen/x.go"}}}, f.Line...)
			f.Checks["more"] = "passed"
		}, false, false, "once nothing that ships"},
		{"no repair", func(f *Facts) { f.Line[1].Fixes = false }, false, false, "none is a repair. They go out 5 days"},
		{"no repair after 7 days", func(f *Facts) { f.Line[1].Fixes = false; f.Line[2].When = ago(Collect) }, true, false, "7 days"},
		{"checks failed", func(f *Facts) { f.Checks["fix"] = "failed" }, false, false, "have failed"},
		{"checks failed for a day", func(f *Facts) { f.Checks["fix"] = "failed"; f.Line[1].When = ago(Stuck) }, false, true, "have failed"},
		{"checks running", func(f *Facts) { f.Checks["fix"] = "running" }, false, false, "not finished"},
		{"checks never ran", func(f *Facts) { f.Checks = nil }, false, false, "not finished"},
		{"checks of an older commit do not count", func(f *Facts) { f.Checks = map[string]string{"add": "passed"} }, false, false, "not finished"},
		{"a later failure counts", func(f *Facts) { f.Checks["board"] = "failed" }, false, false, "have failed"},
		{"a second one on a day", func(f *Facts) { f.Runs[0].Created = ago(23 * time.Hour) }, false, false, "at most one a day"},
		{"needed at once", func(f *Facts) { f.Line[1].Now = true; f.Line[1].When = noon; f.Runs[0].Created = ago(time.Hour) }, true, false, "needed at once"},
		{"needed at once, but red", func(f *Facts) { f.Line[1].Now = true; f.Checks["fix"] = "failed" }, false, false, "have failed"},
		{"needed at once, on a change that does not ship", func(f *Facts) { f.Line[0].Now = true; f.Runs[0].Created = ago(time.Hour) }, false, false, "at most one a day"},
		{"a release of these changes failed", func(f *Facts) {
			f.Runs = append([]Run{{Number: "8", SHA: "board", Status: "completed", Conclusion: "failure", Created: ago(30 * time.Hour)}}, f.Runs...)
		}, false, true, "run 8 on the same changes"},
		{"it failed, and needed at once does not repeat it", func(f *Facts) {
			f.Line[1].Now = true
			f.Runs = append([]Run{{Number: "8", SHA: "fix", Status: "completed", Conclusion: "cancelled", Created: ago(30 * time.Hour)}}, f.Runs...)
		}, false, true, "run 8 on the same changes"},
		{"a release of older changes failed", func(f *Facts) {
			f.Runs = append([]Run{{Number: "8", SHA: "add", Status: "completed", Conclusion: "failure", Created: ago(30 * time.Hour)}}, f.Runs...)
		}, true, false, "A repair"},
		{"the version is out already", func(f *Facts) { f.Tagged = true }, false, true, "v1.2.4, which is released already"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := waiting()
			c.change(&f)
			d := Decide(f)
			if d.Start != c.start || d.Person != c.person || !strings.Contains(d.Why, c.why) {
				t.Errorf("got %+v; want start %v, person %v, %q", d, c.start, c.person, c.why)
			}
		})
	}
}

func TestShips(t *testing.T) {
	for file, want := range map[string]bool{
		"tools/desk/cmd/x/main.go": true, "statusgen/main.go": true, "plugins/assay/skills/x/SKILL.md": true, "images/verify-runner/witness.sh": true, "Dockerfile": true,
		"tools/desk/cmd/x/main_test.go": false, "statusgen/testdata/x": false, "docs/adopting-assay.md": false, "changelog/x.md": false, "README.md": false, "STATUS.md": false,
		".github/workflows/ci.yml": false, "ci/staged-workflows/x.yml": false, ".assay-repin.yaml": false,
	} {
		if got := (Merge{Files: []string{file}}).Ships(); got != want {
			t.Errorf("%s ships: %v, want %v", file, got, want)
		}
	}
	if !Fixes("### Added\n- a\n\n### Fixed\n- b\n") || Fixes("### Changed\n- Fixed a thing\n") {
		t.Error("the Fixed part is not told apart")
	}
}

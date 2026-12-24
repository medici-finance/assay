package brief

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"testing/fstest"
)

const board = `---
stream: alpha
status: active
---
| # | Brief | Wave | Status | Verified | Reviewed |
|---|---|---|---|---|---|
| 01 | One | 1 | done | 2026-09-01 x | 2026-09-02 human:kim |
| 02 | Two | 1 | implemented | — | — |
| 03 | Three | 2 | todo | — | — |
| 04 | Four | 2 | todo | — | — |
| 05 | Five | 2 | todo | — | — |
| 06 | Six | 2 | todo | — | — |
| 07 | Seven | 2 | withdrawn | — | — |
| 08 | Eight | 2 | todo | — | — |
`

type fix struct{ gate, risk, depends, extra, rows, evidence string }

func text(num string, f fix) string {
	if f.gate == "" {
		f.gate = "model"
	}
	if f.risk == "" {
		f.risk = "no"
	}
	if f.rows == "" {
		f.rows = "| 1 | check:ci | `true` | exit 0 |"
	}
	return "---\nschema: brief-v2\nbrief: alpha/" + num + "\ntitle: T" + num + "\nwave: 1\ndepends: [" + f.depends + "]\nunblocks: []\neffort: S\ngate: " + f.gate +
		"\nrisk: {regulatory: \"no\", customer: \"no\", irreversible: \"" + f.risk + "\", sensitive-data: \"no\"}\nissues: []\nauthored: 2026-08-01\nsources: []\n" + f.extra +
		"---\n# T\n\n## Verify\n\n| # | Class | Command | Expect |\n|---|---|---|---|\n" + f.rows + "\n\n## Evidence\n" + f.evidence + "\n"
}

func parsed(t *testing.T, fixes map[string]fix) map[string]Brief {
	t.Helper()
	m := map[string]Brief{}
	for _, b := range parseAll(t, fixes) {
		m[strings.TrimPrefix(b.ID, "alpha/")] = b
	}
	return m
}

func files(fixes map[string]fix) fstest.MapFS {
	fs := fstest.MapFS{"docs/streams/alpha/README.md": {Data: []byte(board)}, "docs/streams/intake/README.md": {Data: []byte("a register, not a stream")}}
	for _, n := range strings.Fields("01 02 03 04 05 06 07 08") {
		fs["docs/streams/alpha/brief-"+n+"-x.md"] = &fstest.MapFile{Data: []byte(text(n, fixes[n]))}
	}
	return fs
}

func parseAll(t *testing.T, fixes map[string]fix) []Brief {
	t.Helper()
	all, err := Parse(files(fixes))
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestEligible(t *testing.T) {
	fixes := map[string]fix{
		"02": {gate: "human", evidence: "**VERIFY: PASS** by x"},
		"03": {depends: "alpha/01, alpha/02"},
		"04": {depends: "alpha/03"},
		"05": {extra: "gates:\n  - {on: \"#12\", type: ruling, reason: r}\n"},
		"06": {extra: "gates:\n  - {on: alpha/02, type: ruling, reason: r}\n"},
		"08": {depends: "alpha/99"},
	}
	want := map[string]string{"01": Held, "02": Held, "03": Startable, "04": Held, "05": CouldNotCheck, "06": Held, "07": Held, "08": CouldNotCheck}
	check := func() {
		t.Helper()
		all := parseAll(t, fixes)
		for _, b := range all {
			if v := Eligible(b, all); v.State != want[b.ID[6:]] {
				t.Errorf("%s: %+v, want %s", b.ID, v, want[b.ID[6:]])
			}
		}
	}
	check()
	for _, evidence := range []string{"**VERIFY: PASS**\nlater VERIFY: FAIL", "> **VERIFY: PASS**", "```\n**VERIFY: PASS**\n```", "~~**VERIFY: PASS**~~"} {
		fixes["02"] = fix{gate: "human", evidence: evidence}
		want["03"] = Held
		check()
	}
	fixes["02"] = fix{evidence: "**VERIFY: PASS**"} // gate model needs the verified stamp itself
	check()
}

func TestUnreadableIsNeverEligible(t *testing.T) {
	for name, f := range map[string]fix{
		"no yes/no": {risk: "maybe"}, "gate": {gate: "robot"}, "issue": {extra: "decision-issue: soon\n"}, "measures": {extra: "measures: queue\n"},
	} {
		all := parseAll(t, map[string]fix{"03": f})
		if v := Eligible(all[2], all); v.State != CouldNotCheck {
			t.Errorf("%s: %+v", name, v)
		}
	}
	fs := files(nil)
	fs["docs/streams/alpha/brief-03-x.md"].Data = []byte("---\nschema: brief-v2\n")
	fs["docs/streams/alpha/brief-09-x.md"] = &fstest.MapFile{Data: []byte(text("09", fix{}))}
	all, err := Parse(fs)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range all {
		if n := b.ID[6:]; (n == "03" || n == "09") && (Eligible(b, all).State != CouldNotCheck || b.Hold == "") {
			t.Errorf("%s: %+v hold %q", n, Eligible(b, all), b.Hold)
		}
	}
}

func TestHoldsKeepEveryRow(t *testing.T) {
	rows := strings.Join([]string{"| 1 | check:ci | `true` | exit 0 |", "| 2 | gate:human | look | fine |", "| 2 | check +x | `git log <sha>` | |", "| 3 | odd | `true` | |", "| 4 | check | `a \\| b` | output contains what was asked for |"}, "\n")
	b := parsed(t, map[string]fix{"03": {gate: "human", rows: rows, extra: "decision-issue: 4\n"}, "04": {risk: "yes"}})
	if got := strings.Join(b["03"].HoldKinds, ","); got != "decision not ruled,row class gate:human,duplicate row id,row has a placeholder,row class unknown,row expect unreadable" {
		t.Error(got)
	}
	c := b["03"].Checks
	if len(c) != 5 || c[2].ID != "2 (row 3)" || c[2].Class != "check" || c[4].Command != "a | b" {
		t.Errorf("%+v", c)
	}
	if b["04"].Gate != "human" || b["04"].Hold != "" {
		t.Errorf("a risk answered yes needs the owner's approval, not a hold: %+v", b["04"])
	}
	for _, cell := range []struct {
		cell, cmd string
		runs      bool
	}{
		{"`go test ./...`", "go test ./...", true}, {"plain words", "plain words", true}, {"`README.md` says `x y`", "README.md", false},
		{"see `a.md`: `cmd: make test`", "make test", true}, {"`# note`", "# note", false}, {"`: skip`", ": skip", false},
	} {
		if cmd, not := liftCommand(cell.cell); cmd != cell.cmd || (not == "") != cell.runs {
			t.Errorf("%q: %q %q", cell.cell, cmd, not)
		}
	}
	for cmd, want := range map[string]string{"cat <file>": "<file>", "cat <<EOF>x": "", "a < in > out": "", "go test ./...": "", "echo '<x>'": "", "run ...": "..."} {
		if got := placeholder(cmd); got != want {
			t.Errorf("placeholder(%q) = %q", cmd, got)
		}
	}
}

func TestJudge(t *testing.T) {
	for _, c := range []struct {
		expect string
		exit   int
		out    string
		want   string
	}{
		{"", 0, "", "pass"}, {"exit 2", 2, "", "pass"}, {"exit 0", 1, "", "fail"}, {"prints `exit=1`", 0, "", "pass"},
		{"output is `ok`", 0, "a\n ok \n", "pass"}, {"output is `ok`", 0, "okay", "fail"},
		{"≥ 3", 0, "x\ntotal 4\n", "pass"}, {"at least 3", 0, "2", "fail"}, {">= 3", 0, "none", "unsettled"},
		{"output contains `a` and `b`", 0, "ab", "pass"}, {"output contains `a` and `b`", 0, "a", "fail"},
		{"output does not contain `a`", 0, "a", "fail"}, {"output contains the total shown", 0, "", "unsettled"},
		{"output contains `a` or `b`", 0, "a", "unsettled"},
		{"output contains `--- PASS: TestA`", 0, "--- PASS: TestAB (0.1s)", "fail"}, {"output contains `--- PASS: TestA`", 0, "--- PASS: TestA (0.1s)", "pass"},
	} {
		pass, settled, note := Judge(c.expect, c.exit, []byte(c.out))
		got := map[bool]string{true: "pass", false: "fail"}[pass]
		if !settled {
			got = "unsettled"
		}
		if got != c.want || pass && !settled {
			t.Errorf("%+v: %s %s", c, got, note)
		}
	}
}

func TestLifecycle(t *testing.T) {
	all := Facts{Human: true, Design: true, Ruled: true, Landed: true, Passed: true, Approved: true, SignedOff: true, Retired: true, Revived: true, Abandoned: true, Reverted: true, Unverified: true, Unapproved: true, LeftFrom: "verified"}
	states := append([]string{"blocked", "withdrawn"}, ordered...)
	legal := 0
	for _, a := range states {
		for _, b := range states {
			if ok, why := MayMove(a, b, all); ok {
				legal++
			} else if why == "" {
				t.Errorf("%s > %s refused without a reason", a, b)
			}
			if ok, _ := MayMove(a, b, Facts{Human: true}); ok && b != "blocked" && a != "blocked" {
				t.Errorf("%s > %s allowed with nothing on record", a, b)
			}
		}
	}
	if legal != 31 {
		t.Errorf("%d legal steps", legal)
	}
	if ok, _ := MayMove("implemented", "done", Facts{Passed: true, Approved: true, SignedOff: true}); ok {
		t.Error("gate model skipped verified")
	}
	if ok, _ := MayMove("blocked", "verified", Facts{Ruled: true, LeftFrom: "todo"}); ok {
		t.Error("came back from blocked further than it was")
	}
	for _, s := range strings.Fields("queued building publishing reviewing ready landing done held failed cancelled") {
		if !known(BoardState(s)) {
			t.Errorf("fleet state %s has no board state", s)
		}
	}
}

func TestReplay(t *testing.T) {
	log := `{"brief":"alpha/01","from":"","to":"todo"}
{"brief":"alpha/01","from":"todo","to":"done"}
{"brief":"alpha/01","from":"done","to":"todo"}
{"brief":"alpha/01","from":"implemented","to":"verified"}
{"brief":"alpha/02","from":"implemented","to":"verified"}
{"brief":"alpha/02","from":"verified","to":"shipped"}
{"brief":"alpha/03","from":"withdrawn","to":"todo"}
`
	rep, err := ReplayTransitions(strings.NewReader(log))
	if err != nil || rep.Seeds != 1 || rep.Allowed != 2 || rep.Differs != 4 {
		t.Fatalf("%+v %v", rep, err)
	}
	for _, m := range rep.Moves {
		if !m.Allowed && m.Reason == "" {
			t.Errorf("no reason: %+v", m)
		}
	}
	// The tree has no Verified entry for a brief it shows as verified.
	rep, err = CheckTransitions(strings.NewReader(`{"brief":"a/1","from":"implemented","to":"verified"}`), []Brief{{ID: "a/1", Status: "verified", Gate: "model"}})
	if err != nil || rep.Differs != 1 {
		t.Fatalf("%+v %v", rep, err)
	}
	if _, err := ReplayTransitions(strings.NewReader("{")); err == nil {
		t.Error("a broken line passed")
	}
}

func TestCheckPaths(t *testing.T) {
	own := "docs/streams/alpha/brief-03-x.md"
	for _, p := range []string{own, "docs/streams/b/brief-01.md", ".github/workflows/ci.yml", "/.github/x", "./.github/x", "a/../.github/x", ".GitHub/x", ".claude/guardrails/x", "tools/skillslint/main.go",
		"docs/verify.d/x.sh", "a/testdata/b/c", "STATUS.md", "docs/protected-paths.md", "docs/streams/.history.jsonl", "docs/streams/verify-outcomes.jsonl", "docs/streams/verify-outcomes/x.json", "docs/streams/a/README.md", ""} {
		if CheckPaths([]string{"main.go", p}, own) == "" {
			t.Errorf("%q is not protected", p)
		}
	}
	if got := CheckPaths([]string{"main.go", "docs/README.md", "x/briefs.md", "github/x", "testdata.go"}, own); got != "" {
		t.Error(got)
	}
}

// The import from a real commit: delivered work, partial deliveries and the shape the controller reads.
func TestImport(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q", "-b", "main")
	for p, f := range files(map[string]fix{"02": {gate: "human", evidence: "**VERIFY: PASS**"}, "03": {depends: "alpha/02"}, "04": {depends: "alpha/03"},
		"05": {extra: "delivery:\n  - {in: \"assay#8\", covers: partial, note: n}\n"}, "08": {rows: "| 1 | gate:model | read | ok |"}}) {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("add", ".")
	run("commit", "-qm", "start")
	run("commit", "-q", "--allow-empty", "-m", "one (#7)\n\nBrief: alpha/01\n")
	first := run("rev-parse", "HEAD")
	run("commit", "-q", "--allow-empty", "-m", "part (#8)\n\nBrief: cell:assay:alpha:05\n")
	run("checkout", "-qb", "work")
	run("commit", "-q", "--allow-empty", "-m", "work\n\nBrief: alpha/06.\n```\nBrief: alpha/03\n```")
	run("checkout", "-q", "main")
	run("merge", "-q", "--no-ff", "-m", "Merge pull request #9 from o/work", "work")
	head := run("rev-parse", "HEAD")

	var out, errw bytes.Buffer
	if code := imported(&out, &errw, dir); code != 0 {
		t.Fatal(code, errw.String())
	}
	var jobs []Job
	if err := json.Unmarshal(out.Bytes(), &jobs); err != nil {
		t.Fatal(err)
	}
	got := map[string]Job{}
	for _, j := range jobs {
		got[j.Key[6:]] = j
	}
	if len(jobs) != 7 { // the withdrawn one has none
		t.Errorf("%d jobs", len(jobs))
	}
	if got["01"].Done != first || got["02"].Done != head {
		t.Errorf("done: %q %q", got["01"].Done, got["02"].Done)
	}
	for _, n := range []string{"03", "04", "05"} { // 04 only waits for 03, 05 is delivered in part
		if got[n].Hold != "" || got[n].Done != "" {
			t.Errorf("%s: hold %q done %q", n, got[n].Hold, got[n].Done)
		}
	}
	if got["04"].Depends[0] != "alpha/03" || !strings.Contains(got["06"].Hold, "PR #9") || !strings.Contains(got["08"].Hold, "gate:model") {
		t.Errorf("%+v", got)
	}
}

func imported(out, errw *bytes.Buffer, dir string) int {
	return run([]string{"import", "--dir", dir, "--json"}, out, errw)
}

func TestOwnCheckAndUnread(t *testing.T) {
	checks := []api.Check{{ID: "1", Command: "cd tools && bash ./x/run.sh --fast | tail -1", Expect: "exit 0"}, {ID: "2", Command: `python3 "ci/look.py"; make lint`, Expect: "PASS"}, {ID: "3", Command: "go test ./a -run T", Expect: "`2` or more"}, {ID: "4", Command: "true"}, {ID: "5", Class: "gate:human", Command: "read it", Expect: "fine"}}
	for p, want := range map[string]bool{"tools/x/run.sh": true, "ci/look.py": true, "other/look.py": false, "a/a_test.go": false, "tools/x/run.sh.md": false, "README.md": false} {
		if got := OwnCheck([]string{p}, checks) != ""; got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
	if got := Unread(checks); !strings.HasPrefix(got, "Look at check 2, 3:") {
		t.Error(got)
	}
	if got := Unread(checks[:1]); got != "" {
		t.Error(got)
	}
}

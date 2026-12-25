package convert_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
)

// A fail that somebody else took out of the table comes back; what a run replaced stays replaced.
func TestATakenAwayFailComesBack(t *testing.T) {
	const verdict, file = "\n**VERIFY: PASS** — both.\n", "docs/streams/demo/brief-01-a.md"
	table := func(day, result, output string) string {
		return "\n### Run " + day + "\n\n| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `" + demoCommand + "` | " + result + " | sha256:" + output + " | " + day + " | ver[bot] @ 0123456789ab |\n"
	}
	fail, pass := table("2030-01-04", "fail exit=1", "ffff00000001"), table("2030-01-05", "pass exit=0", "ffff00000002")
	const verifier, worker = "ver", "wrk"
	type edit struct{ who, old, new string }
	add := edit{verifier, verdict, verdict + fail}
	reworded := strings.Replace(fail, demoCommand, demoCommand+" -v", 1)
	for name, c := range map[string]struct {
		edits []edit
		want  fact.Result
		named int
	}{
		"it stands":                       {[]edit{add}, fact.Fail, 0},
		"somebody else removes it":        {[]edit{add, {worker, fail, ""}}, fact.Fail, 1},
		"somebody else changes it":        {[]edit{add, {worker, "fail exit=1", "pass exit=0"}}, fact.Fail, 1},
		"somebody else hides it":          {[]edit{add, {worker, fail, "\n<!--" + fail + "-->\n"}}, fact.Fail, 1},
		"it answered other words":         {[]edit{{verifier, verdict, verdict + reworded}, {worker, reworded, ""}}, fact.Fail, 1},
		"its writer removes it":           {[]edit{add, {verifier, fail, ""}}, fact.Pass, 0},
		"a later run replaces it":         {[]edit{add, {verifier, fail, pass}}, fact.Pass, 0},
		"a later run, moved by another":   {[]edit{add, {worker, fail, pass}}, fact.Pass, 0},
		"removed, and a later run passes": {[]edit{add, {worker, fail, ""}, {verifier, verdict, verdict + pass}}, fact.Pass, 0},
		"its layout is mended":            {[]edit{add, {worker, "### Run 2030-01-04\n", "### The run of 2030-01-04\n"}}, fact.Fail, 0},
		"the stream moves before":         {[]edit{add, {who: "move"}, {worker, fail, ""}}, fact.Fail, 1},
		"the stream moves after":          {[]edit{add, {worker, fail, ""}, {who: "move"}}, fact.Fail, 1},
		"removed in a branch":             {[]edit{add, {who: "branch"}, {worker, fail, ""}, {who: "merge"}}, fact.Fail, 1},
		"its writer, in a branch":         {[]edit{add, {who: "branch"}, {verifier, fail, ""}, {who: "merge"}}, fact.Pass, 0},
	} {
		t.Run(name, func(t *testing.T) {
			root := demo(t, "\n")
			at := file
			git := func(who string, args ...string) {
				run(t, root, "git", append([]string{"-c", "user.name=" + who, "-c", "user.email=" + who + "@example.com", "-c", "commit.gpgsign=false"}, args...)...)
			}
			run(t, root, "git", "branch", "-M", "main")
			for _, e := range c.edits {
				switch e.who {
				case "branch":
					git("x", "checkout", "-q", "-b", "side")
				case "merge":
					git("x", "checkout", "-q", "main")
					git("board", "merge", "-q", "--no-ff", "-m", "Merge pull request #9", "side")
				case "move":
					run(t, root, "git", "mv", "docs/streams/demo", "docs/streams/shown")
					run(t, root, "sed", "-i", "s/^stream: demo$/stream: shown/; s#^brief: demo/#brief: shown/#", "docs/streams/shown/README.md", "docs/streams/shown/brief-01-a.md", "docs/streams/shown/brief-02-b.md")
					git("mover", "commit", "-qam", "move the stream")
					at = strings.Replace(file, "/demo/", "/shown/", 1)
				default:
					p := filepath.Join(root, at)
					raw, err := os.ReadFile(p)
					if err != nil || strings.Count(string(raw), e.old) != 1 {
						t.Fatalf("%q stands %d times: %v", e.old, strings.Count(string(raw), e.old), err)
					}
					if err := os.WriteFile(p, []byte(strings.Replace(string(raw), e.old, e.new, 1)), 0o644); err != nil {
						t.Fatal(err)
					}
					git(e.who, "commit", "-qam", "evidence")
				}
			}
			rep, err := convert.Run(context.Background(), root, convert.Options{})
			if err != nil {
				t.Fatal(err)
			}
			id := fact.ID("demo/01")
			if at != file {
				id = "shown/01"
			}
			if got := load(t, root).ByID[id].State.Result["1"].Result; got != c.want || len(rep.Withdrawn.Named) != c.named {
				t.Errorf("%s, want %s; %d rows gone, named %q", got, c.want, rep.Withdrawn.Rows, rep.Withdrawn.Named)
			}
		})
	}
}

func TestABriefGetsAVersion(t *testing.T) {
	const file = "docs/streams/demo/brief-02-b.md"
	for name, c := range map[string]struct {
		was, now string // the line of the version in the first commit and in the last
		want     string
		asks     bool
	}{
		"never had one":         {"", "", "\nversion: 1\n", false},
		"has one":               {"", "version: 3\n", "\nversion: 3\n", false},
		"its history says 1":    {"version: 1\n", "", "\nversion: 1\n", false},
		"its history says more": {"version: \"2\"\n", "", "", true},
	} {
		root := demo(t, "\n")
		for _, line := range []string{c.was, c.now} {
			text := "---\nschema: brief-v2\nbrief: demo/02\n" + line + "gate: model\n---\n# B\nversion: 7\n"
			if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			run(t, root, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-qam", "edit", "--allow-empty")
		}
		rep, err := convert.Run(context.Background(), root, convert.Options{})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(filepath.Join(root, file))
		front, _, _ := strings.Cut(string(raw)[4:], "\n---\n")
		if strings.Count(front, "version: ") != strings.Count(c.want, "version: ") || !strings.Contains(front+"\n", c.want) || rep.Revised["demo/02"] > 0 != c.asks {
			t.Errorf("%s: %v\n%s", name, rep.Revised, front)
		}
	}
}

// What the search cannot put back it names, so that a person looks.
func TestAFailLostInAnotherWay(t *testing.T) {
	const file, log = "docs/streams/demo/brief-01-a.md", "docs/streams/verify-outcomes.jsonl"
	const one = "docs/streams/verify-outcomes/2030/run.json"
	fail := "\n### Run 2030-01-04\n\n| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `" + demoCommand + "` | fail exit=1 | sha256:ffff00000001 | 2030-01-04 | ver[bot] @ 0123456789ab |\n"
	line := `{"ts":"2030-01-04T10:00:00Z","brief":"demo/01","outcome":"verify-fail","sha":"0123456789ab","verifier":"ver[bot]"}` + "\n"
	later := strings.ReplaceAll(line, "01-04", "01-05")
	for name, c := range map[string]struct {
		before, after func(files map[string]string)
		look          int
	}{
		"nothing": {func(map[string]string) {}, func(map[string]string) {}, 0},
		"the check has another number": {
			func(f map[string]string) { f[file] += fail },
			func(f map[string]string) {
				f[file] = strings.ReplaceAll(strings.Replace(f[file], fail, "", 1), "| 1 |", "| 7 |")
			}, 1},
		"the file has another name and other words": {
			func(f map[string]string) { f[file] += fail },
			func(f map[string]string) {
				f["docs/streams/demo/brief-01-other.md"] = "---\nschema: brief-v2\nbrief: demo/01\ngate: model\n---\n# Something else\n"
				delete(f, file)
			}, 1},
		"a line of the log is gone":    {func(f map[string]string) { f[log] += line }, func(f map[string]string) { f[log] = strings.Replace(f[log], line, "", 1) }, 1},
		"and a later fail is there":    {func(f map[string]string) { f[log] += line + later }, func(f map[string]string) { f[log] = strings.Replace(f[log], line, "", 1) }, 0},
		"the line went into a file":    {func(f map[string]string) { f[log] += line }, func(f map[string]string) { f[log] = strings.Replace(f[log], line, "", 1); f[one] = line }, 0},
		"a file of the log is gone":    {func(f map[string]string) { f[one] = line }, func(f map[string]string) { delete(f, one) }, 1},
		"a file of the log is changed": {func(f map[string]string) { f[one] = line }, func(f map[string]string) { f[one] = strings.Replace(line, "verify-fail", "verified", 1) }, 1},
	} {
		t.Run(name, func(t *testing.T) {
			root := demo(t, "\n")
			files := map[string]string{}
			for _, p := range []string{file, log} {
				raw, err := os.ReadFile(filepath.Join(root, p))
				if err != nil {
					t.Fatal(err)
				}
				files[p] = string(raw)
			}
			for _, edit := range []func(map[string]string){c.before, c.after} {
				old := maps.Clone(files)
				edit(files)
				for p := range old {
					if _, ok := files[p]; !ok {
						if err := os.Remove(filepath.Join(root, p)); err != nil {
							t.Fatal(err)
						}
					}
				}
				for p, text := range files {
					p = filepath.Join(root, p)
					if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				run(t, root, "git", "add", "-A")
				run(t, root, "git", "-c", "user.name=w", "-c", "user.email=w@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "edit")
			}
			rep, err := convert.Run(context.Background(), root, convert.Options{Dry: true})
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.Withdrawn.Look) != c.look {
				t.Errorf("want %d to look at: %q", c.look, rep.Withdrawn.Look)
			}
		})
	}
}

// A verdict that no row explains is about every check, so it comes back the same way.
func TestAVerdictWithoutARow(t *testing.T) {
	const file, verdict = "docs/streams/demo/brief-01-a.md", "\n**VERIFY: PASS** — both.\n"
	bare := "\n### Run 2030-01-04\n\n**VERIFY: FAIL** — the page is wrong.\n"
	row := "\n### Run 2030-01-04\n\n| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `" + demoCommand + "` | pass exit=0 | sha256:ffff00000001 | 2030-01-04 | ver[bot] @ 0123456789ab |\n\n**VERIFY: FAIL** — the page is wrong.\n"
	failed := strings.Replace(row, "pass exit=0", "fail exit=1", 1)
	early := strings.ReplaceAll(bare, "2030-01-04", "2020-01-04")
	for name, c := range map[string]struct {
		was, now    string
		by          string
		named, look int
	}{
		"it stands":                   {bare, bare, "wrk", 0, 0},
		"it is gone":                  {bare, "", "wrk", 1, 0},
		"its writer took it back":     {bare, "", "ver", 0, 1},
		"it stood over a passing row": {row, "", "wrk", 1, 0},
		"it says pass now":            {row, strings.Replace(row, "FAIL", "PASS", 1), "wrk", 1, 0},
		"the same run has a fail":     {row, failed, "wrk", 0, 0},
		"every pass is younger":       {early, "", "wrk", 0, 1},
	} {
		t.Run(name, func(t *testing.T) {
			root := demo(t, "\n")
			p := filepath.Join(root, file)
			raw, err := os.ReadFile(p)
			if err != nil || strings.Count(string(raw), verdict) != 1 {
				t.Fatal(err)
			}
			for i, text := range []string{c.was, c.now} {
				who := []string{"ver", c.by}[i]
				if err := os.WriteFile(p, []byte(strings.Replace(string(raw), verdict, verdict+text, 1)), 0o644); err != nil {
					t.Fatal(err)
				}
				run(t, root, "git", "-c", "user.name="+who, "-c", "user.email="+who+"@example.com", "-c", "commit.gpgsign=false", "commit", "-qam", "evidence", "--allow-empty")
			}
			rep, err := convert.Run(context.Background(), root, convert.Options{})
			if err != nil {
				t.Fatal(err)
			}
			last := load(t, root).ByID["demo/01"].State.LastRun
			if len(rep.Withdrawn.Named) != c.named || len(rep.Withdrawn.Look) != c.look || c.named == 1 && (last == nil || last.Run.Verdict != fact.Fail || len(last.Run.Checks) > 0) {
				t.Errorf("named %q, look %q, last run %+v", rep.Withdrawn.Named, rep.Withdrawn.Look, last)
			}
		})
	}
}

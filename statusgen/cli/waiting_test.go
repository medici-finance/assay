package cli

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// A brief that a person decides and that names no issue: what the lint asks for next comes from its
// last run and from the dates of the history, read from a real repository. Only a failure that
// stands asks for the issue; the other states name their own next step and never that one.
// regression: #862
func TestStaleFailVsMissingCard(t *testing.T) {
	const asks = "open the issue so that they are asked"
	for name, c := range map[string]struct {
		verdict fact.Result
		ran     string // the day of January 2030; the work is of the 3rd, and mended on the 5th and the 7th
		cut     bool   // the history does not go back to the run
		says    string
	}{
		"stale-fail":     {fact.Fail, "04", false, "its last run failed on 2030-01-04 and NEWEST changed the work after that, so the failure is stale: let somebody who did not do the work run the checks again."},
		"missing-card":   {fact.Pass, "04", false, "its last run passed, but the sign-off card is missing"},
		"current-fail":   {fact.Fail, "08", false, asks},
		"history-is-cut": {fact.Fail, "08", true, "whether the failure is stale is not known"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			on := func(day, message string) string {
				t.Setenv("GIT_AUTHOR_DATE", "2030-01-"+day+"T12:00:00Z")
				t.Setenv("GIT_COMMITTER_DATE", "2030-01-"+day+"T12:00:00Z")
				return r.commit(worker, message)
			}
			r.write(one, strings.Replace(brief("01", "depends: []\ngate-why: a person decides\nfiles: [src/01.txt, src/more.txt]\n"), "gate: model", "gate: human", 1))
			on("02", "plan it")
			r.write("src/01.txt", "done\n")
			r.write("src/more.txt", "done\n")
			work := on("03", "do it")
			event := `{"v":1,"kind":"%s","brief":"alpha/01","at":"2030-01-%sT12:00:00Z","by":{"login":"%s[bot]","uid":%d,"kind":"app"},"basis":"recorded",%s}`
			r.record(fmt.Sprintf(event, "state", "03", "worker", 11, `"state":{"to":"implemented"}`))
			r.record(fmt.Sprintf(event, "run", c.ran, "checker", 22, fmt.Sprintf(`"commit":%q,"run":{"tree":%q,"verdict":%q,"checks":[{"id":"c1","hash":%q,"result":%q}]}`,
				work, r.git("rev-parse", work+"^{tree}"), c.verdict, strings.Repeat("a", 40), c.verdict)))
			r.write("src/more.txt", "mended\n")
			on("05", "mend a part")
			r.write("src/01.txt", "mended\n")
			newest := on("07", "mend the rest")
			r.write("docs/spec.md", "# Spec, and more\n")
			last := on("09", "write about something else")
			if c.cut {
				r.write(".git/shallow", last+"\n")
			}
			_, out, errs := r.run("--lint", "--all")
			var said []string
			for line := range strings.Lines(out + errs) {
				if strings.Contains(line, "alpha/01") && strings.Contains(line, "[decision-unfiled]") {
					said = append(said, line)
				}
			}
			if want := strings.Replace(c.says, "NEWEST", newest[:9], 1); len(said) != 1 || !strings.Contains(said[0], want) {
				t.Fatalf("%q\nwant one line with %q in\n%s%s", said, want, out, errs)
			}
			if strings.Contains(said[0], asks) != (c.says == asks) {
				t.Errorf("it sends the reader to a person too soon: %s", said[0])
			}
		})
	}
}

// asksForAnIssue finds a text that tells the reader to open the issue on which a person decides.
var asksForAnIssue = regexp.MustCompile(`(?is)\b(open|file)\b.*\bdecision[- ]issue\b|\bdecision[- ]issue\b.*\b(open|file)\b|\b(open|file) the issue\b`)

// routes counts such texts by "file:declaration" in the sources of a folder that ship.
func routes(t *testing.T, root string) map[string]int {
	t.Helper()
	found := map[string]int{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		for _, d := range file.Decls {
			name := "a declaration"
			if f, ok := d.(*ast.FuncDecl); ok {
				name = f.Name.Name
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if s, ok := n.(*ast.BasicLit); ok && s.Kind == token.STRING {
					if text, err := strconv.Unquote(s.Value); err != nil {
						t.Error(err)
					} else if asksForAnIssue.MatchString(text) {
						found[filepath.ToSlash(rel)+":"+name]++
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// One place tells a brief that waits to ask a person: the one that first looks at the last run and
// the history. A second one would send a stale failure to a person again.
// class: #862
func TestOneRouteAsksForAnIssue(t *testing.T) {
	known := map[string]int{
		"rules/state.go:decisionUnfiled": 1, // the one place
		// These speak of something else than a brief that waits for its checks or for a person's word.
		"rules/registers.go:intakeWaits": 1, // an entry of the intake
		"gate/approval.go:theIssue":      1, // where the word of a person would count
		"board/owed.go:a declaration":    1, // work that landed before its brief was ruled on: the name of the act
		"board/status.go:a declaration":  1, // and its text
	}
	if got := routes(t, ".."); !maps.Equal(got, known) {
		t.Errorf("the places that ask for an issue are\n%v\nwant\n%v", got, known)
	}
	for name, text := range map[string]string{
		"in the old words": "no decision-issue — file one via --decision-issues",
		"in the new words": "a person decides this brief: open the issue so that they are asked.",
	} {
		t.Run("planted "+name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(filepath.Join(root, "rules"), os.DirFS("../rules")); err != nil {
				t.Fatal(err)
			}
			src := "package rules\n\nfunc planted() string { return " + strconv.Quote(text) + " }\n"
			if err := os.WriteFile(filepath.Join(root, "rules/planted.go"), []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
			got := slices.Sorted(maps.Keys(routes(t, root)))
			if want := []string{"rules/planted.go:planted", "rules/registers.go:intakeWaits", "rules/state.go:decisionUnfiled"}; !slices.Equal(got, want) {
				t.Errorf("found %v, want %v", got, want)
			}
		})
	}
}

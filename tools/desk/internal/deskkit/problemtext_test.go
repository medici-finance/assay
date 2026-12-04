package deskkit

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// problemRef finds a use of a Problems or Notices list: the roster's two lists of text that
// can quote a configured entry.
var problemRef = regexp.MustCompile(`\b(\w+)\.(Problems|Notices)\b`)

// problemRefSafe are the shapes that never print a list element: its length, the masked choke
// point, and building the list. Stripped from a line before problemRef looks again.
var problemRefSafe = regexp.MustCompile(`len\(\s*\w+\.(Problems|Notices)\s*\)` +
	`|\bproblemText\(\s*\w+\.Problems\b` +
	`|\b\w+\.(Problems|Notices)\s*=[^=]` +
	`|append\(\s*\w+\.(Problems|Notices)\s*,` +
	`|append\([^()]*\b\w+\.(Problems|Notices)\.\.\.\)`)

// problemSites are the reviewed uses that read list elements. Each key is file|line text.
var problemSites = map[string]string{
	"internal/deskkit/rosterconfig.go|for _, p := range c.Problems {":   "EffectiveConfigLines: printed only through the masked echo",
	"internal/deskkit/rosterconfig.go|for _, n := range c.Notices {":    "EffectiveConfigLines: printed only through the masked echo",
	"internal/deskkit/cellidentity.go|for _, p := range cfg.Problems {": "returns only the cell-identity refusal, whose text is a path",
}

// problemOther are file|receiver pairs whose Problems or Notices are not a roster's.
var problemOther = map[string]string{
	"cmd/untrustcorpus/main.go|res":                       "corpus check findings name corpus entries",
	"internal/deskkit/untrustcorpus/untrustcorpus.go|res": "corpus check findings name corpus entries",
	"cmd/deskcomms/gateway.go|resp":                       "gateway response notices",
	"internal/deskkit/preflight.go|r":                     "preflight report notices",
	"internal/deskkit/selfcontain.go|o":                   "an io.Writer option, not a list",
}

// rawProblemSites lists file:line of each use that may print a list element outside
// problemText and the reviewed sites.
func rawProblemSites(files map[string]string) []string {
	var hits []string
	for name, src := range files {
		for i, l := range strings.Split(src, "\n") {
			if c := strings.Index(l, "//"); c >= 0 {
				l = l[:c]
			}
			if _, ok := problemSites[name+"|"+strings.TrimSpace(l)]; ok {
				continue
			}
			for _, m := range problemRef.FindAllStringSubmatch(problemRefSafe.ReplaceAllString(l, ""), -1) {
				if _, ok := problemOther[name+"|"+m[1]]; !ok {
					hits = append(hits, name+":"+strconv.Itoa(i+1))
					break
				}
			}
		}
	}
	return hits
}

// TestProblemTextChokePoint pins the class behind #8360 across tools/desk: a roster problem or
// notice can quote the configured entry it is about, so every use that reads a list element
// goes through problemText (masked in CI) or is a reviewed site above. A join, an index, a
// range loop or any format verb elsewhere fails here.
//
// regression: #8360
func TestProblemTextChokePoint(t *testing.T) {
	// Positive controls: each way a list element reaches text must be flagged, so a matcher
	// that stopped matching cannot report clean.
	for _, plant := range []string{
		"\treturn fmt.Errorf(\"refused (%s)\", strings.Join(cfg.Problems, \"; \"))\n",
		"\treturn fmt.Errorf(\"refused: %v\", cfg.Problems)\n",
		"\treturn fmt.Errorf(\"first: %s\", cfg.Problems[0])\n",
		"\tfor _, p := range cfg.Problems {\n",
		"\tfmt.Fprintf(w, \"%q\", c.Notices)\n",
		"\tlog.Println(len(cfg.Problems), cfg.Problems)\n",
		"\tlog.Println(cfg.Problems...)\n",
	} {
		if len(rawProblemSites(map[string]string{"planted.go": plant})) != 1 {
			t.Errorf("control: the guard does not flag the planted use %q", plant)
		}
	}
	for _, safe := range []string{
		"\tif len(cfg.Problems) > 0 {\n",
		"\tdetail := problemText(c.Problems, \"; \")\n",
		"\tcfg.Notices = notices\n",
		"\tall := append(problems, cfg.Problems...)\n",
		"\tcfg.Problems = append(cfg.Problems, p)\n",
	} {
		if hits := rawProblemSites(map[string]string{"planted.go": safe}); len(hits) != 0 {
			t.Errorf("control: the guard flags the safe use %q", safe)
		}
	}
	files := map[string]string{}
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil || len(files) == 0 {
		t.Fatalf("could-not-check: no tools/desk sources (%v)", err)
	}
	if _, ok := files["internal/deskkit/rosterconfig.go"]; !ok {
		t.Fatal("could-not-check: the walk did not reach this package")
	}
	if hits := rawProblemSites(files); len(hits) > 0 {
		t.Errorf("a roster problem or notice reaches text outside problemText (unmasked in CI): %v", hits)
	}
}

// regression: #8360
func TestProblemTextMasksInCI(t *testing.T) {
	prev := configEchoMaskCI
	t.Cleanup(func() { configEchoMaskCI = prev })
	probs := []string{`KEY: cannot parse entry "probe-name-qx"`}
	configEchoMaskCI = true
	t.Setenv("CI", "true")
	if got := problemText(probs, "; "); strings.Contains(got, "probe-name-qx") || !strings.Contains(got, "cannot parse entry") {
		t.Fatalf("CI problem text must keep the reason and mask the value: %q", got)
	}
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	if got := problemText(probs, "; "); !strings.Contains(got, "probe-name-qx") {
		t.Fatalf("outside CI the problem text must name the entry: %q", got)
	}
}

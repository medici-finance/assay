package tree

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// soleReaders: what each of these patterns finds is read in the files named, and nowhere else
// below the root package. A new reader goes through one of them, or is named here with its reason.
var soleReaders = []struct {
	what  string
	re    *regexp.Regexp
	plant string
	files map[string]string
}{
	{
		"the roster: what is said of an entry is masked in a public log before anybody gets it",
		regexp.MustCompile(`trust\.(ParseDotenv|ParseHumanAssertions|ParseBot|SplitIdentity|SplitNameLoginList|SpacedNameNotice|UnusedProblems)\b|"[^"]*roster\.env`),
		`trust.ParseDotenv(raw)`,
		map[string]string{
			"tree/config.go": "reads it and masks it",
			"tree/copy.go":   "cuts it down for a check, and reads only what it wrote itself",
			"fact/roster.go": "the name of the file, which the runner needs for that copy",
		},
	},
	{
		"the whole environment: a row, a roster or a report takes only the names it knows",
		regexp.MustCompile(`(?m)^[^/\n]*os\.Environ\(\)`),
		`for _, kv := range os.Environ() {`,
		map[string]string{
			"cli/cli.go":                 "the environment of the call; commands ask it for a name",
			"tree/source.go":             "what git is started with",
			"internal/gitlaunch/main.go": "what the inventory starts git with",
			"gowatch/gowatch.go":         "what the real go is started with",
		},
	},
	{
		"the old outcome files: typed records replace them",
		// The bare name, in any kind of quotes and in a comment too.
		regexp.MustCompile(`verify-outcomes`),
		"os.ReadFile(`docs/streams/verify-outcomes.jsonl`)",
		map[string]string{
			"tree/load.go":                              "finds them and hands their bytes to legacy",
			"briefdoc/registers.go":                     "a name that no stream may have",
			"evaluation/outcomerecord/outcomerecord.go": "the codec of the desk tools that still write them",
		},
	},
	{
		"a cell that says who did something on which commit: typed records replace it",
		regexp.MustCompile(`(Cut|CutPrefix|Index|LastIndex|Split|SplitN)\(.*" @ "`),
		`who, at, _ := strings.Cut(cell, " @ ")`,
		map[string]string{"legacy/actor.go": "turns the cells of old tables into actors and commits"},
	},
}

// regression: #10497
func TestSoleReaders(t *testing.T) {
	src := map[string][]byte{}
	err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() && d.Name() == "testdata" {
			return cmp.Or(err, fs.SkipDir)
		}
		// The root package has readers of its own.
		if d.IsDir() || filepath.Dir(p) == ".." || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src[filepath.ToSlash(p[3:])], err = os.ReadFile(p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range soleReaders {
		if !r.re.MatchString(r.plant) {
			t.Errorf("%s: the pattern does not see its plant", r.what)
		}
		for f, b := range src {
			if _, ok := r.files[f]; !ok && r.re.Match(b) {
				t.Errorf("%s: %s reads it too", r.what, f)
			}
		}
		for f := range r.files {
			if !r.re.Match(src[f]) {
				t.Errorf("%s: %s is listed and does not read it", r.what, f)
			}
		}
	}
}

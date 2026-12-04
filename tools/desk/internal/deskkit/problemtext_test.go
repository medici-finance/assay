package deskkit

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// rawProblemJoin matches a roster problem list turned into text by any route but
// problemText: a strings.Join over, or a %v of, a value's Problems field.
var rawProblemJoin = regexp.MustCompile(`strings\.Join\(\s*[\w.]+\.Problems\b|%v[^\n]*,\s*[\w.]*\bProblems\b`)

// rawProblemSites lists file:line of each raw join in the given sources.
func rawProblemSites(files map[string]string) []string {
	var hits []string
	for name, src := range files {
		for i, l := range strings.Split(src, "\n") {
			if rawProblemJoin.MatchString(l) {
				hits = append(hits, name+":"+strconv.Itoa(i+1))
			}
		}
	}
	return hits
}

// TestProblemTextChokePoint pins the class behind #8360 in this package: a roster problem
// quotes the configured entry it refuses, so every route from a problem list to text must go
// through problemText, which masks those quotes in CI. A new raw join fails here.
//
// regression: #8360
func TestProblemTextChokePoint(t *testing.T) {
	// Positive control: a planted raw join must be flagged, so a matcher that stopped
	// matching cannot report clean.
	planted := map[string]string{"planted.go": "\treturn fmt.Errorf(\"refused (%s)\", strings.Join(cfg.Problems, \"; \"))\n"}
	if len(rawProblemSites(planted)) != 1 {
		t.Fatal("control: the guard does not flag a planted raw join of roster problems")
	}
	paths, err := filepath.Glob("*.go")
	if err != nil || len(paths) == 0 {
		t.Fatalf("could-not-check: no package sources (%v)", err)
	}
	files := map[string]string{}
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("could-not-check: %v", err)
		}
		files[p] = string(b)
	}
	if hits := rawProblemSites(files); len(hits) > 0 {
		t.Errorf("roster problems joined into text outside problemText (unmasked in CI): %v", hits)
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

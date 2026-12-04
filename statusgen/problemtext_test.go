package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// scanRawProblemJoin matches a problem list turned into text by any route but
// scanProblemText: a strings.Join over, or a %v of, a value's Problems field.
var scanRawProblemJoin = regexp.MustCompile(`strings\.Join\(\s*[\w.]+\.Problems\b|%v[^\n]*,\s*[\w.]*\bProblems\b`)

// scanProblemExempt are files whose Problems field is not a roster's. Each says why.
var scanProblemExempt = map[string]string{
	"boardhonesty.go": "a flip verdict's problems name board rows and PRs, never a configured value",
}

func scanRawProblemSites(files map[string]string) []string {
	var hits []string
	for name, src := range files {
		if _, ok := scanProblemExempt[name]; ok {
			continue
		}
		for i, l := range strings.Split(src, "\n") {
			if scanRawProblemJoin.MatchString(l) {
				hits = append(hits, name+":"+strconv.Itoa(i+1))
			}
		}
	}
	return hits
}

// TestScanProblemChokePoint pins the class behind #8360 in statusgen: a roster problem
// quotes the configured entry it refuses, so every route from a roster problem list to text
// goes through scanProblemText, which masks those quotes in CI. A new raw join fails here.
//
// regression: #8360
func TestScanProblemChokePoint(t *testing.T) {
	// Positive control: a planted raw join must be flagged.
	planted := map[string]string{"planted.go": "\treturn fmt.Errorf(\"refused (%s)\", strings.Join(cfg.Problems, \"; \"))\n"}
	if len(scanRawProblemSites(planted)) != 1 {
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
	if hits := scanRawProblemSites(files); len(hits) > 0 {
		t.Errorf("roster problems joined into text outside scanProblemText (unmasked in CI): %v", hits)
	}
}

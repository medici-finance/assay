package writepolicy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The clearing's tests. Two corpora hold its two sides, one shape per `%%` line:
// testdata/false-alarms.txt, calls that must run, written for this test after the
// classes of refusal seen in use; and testdata/must-refuse.txt, every shape an earlier
// review used to get a credential read past the guard, and the reads themselves.

func forgeCorpus(t testing.TB, name string) (shapes, classes []string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range strings.Split("\n"+string(b), "\n%% ")[1:] {
		class, cmd, ok := strings.Cut(part, "\n")
		if !ok {
			t.Fatalf("%s: a shape with no text after %q", name, part)
		}
		shapes, classes = append(shapes, strings.TrimSuffix(cmd, "\n")), append(classes, class)
	}
	return shapes, classes
}

var forgeTestLex = LexicalContext{Platform: POSIX, Cwd: "/work/repo", Home: "/home/op", Env: map[string]string{}}

// forgeAnswers observes needs as an ordinary machine would: every path is where it is
// written, nothing shadows a module, every mint and token file is good.
func forgeAnswers(n ForgeNeeds) ForgeObservation {
	o := ForgeObservation{Resolved: map[string]string{}, Globs: map[string][]string{}, Absent: map[string]bool{},
		Mints: map[ForgeMint]bool{}, TokenFiles: map[string]bool{}, GhHost: true, Repos: map[string]bool{},
		Walked: map[string]ForgeWalked{}, GitTops: map[string]string{}, TokenDirs: []string{"/home/op/.config/assay"}}
	for _, w := range n.Walks {
		o.Walked[w.Path] = ForgeWalked{Whole: true}
	}
	for _, d := range n.GitDirs {
		o.GitTops[d] = pathSyntax{POSIX}.Clean(d)
	}
	for _, d := range n.Repos {
		o.Repos[d] = true
	}
	for _, p := range append(append(append([]string(nil), n.Paths...), n.Protected...), n.Writes...) {
		o.Resolved[p] = pathSyntax{POSIX}.Clean(p)
	}
	for _, g := range n.Globs {
		o.Globs[g] = nil
	}
	for _, p := range n.Absent {
		o.Absent[p] = true
	}
	for _, m := range n.Mints {
		o.Mints[m] = true
	}
	for _, f := range n.TokenFiles {
		o.TokenFiles[f] = true
	}
	return o
}

func forgeClears(cmd string) bool {
	c := Classify(Request{Tool: "Bash", Target: cmd}, forgeTestLex)
	n, ok := c.ForgeClearing()
	return ok && c.ForgeCleared(forgeAnswers(n))
}

func TestForgeFalseAlarmsClear(t *testing.T) {
	shapes, classes := forgeCorpus(t, "false-alarms.txt")
	fired, rules := 0, map[string]int{}
	for i, cmd := range shapes {
		c := Classify(Request{Tool: "Bash", Target: cmd}, forgeTestLex)
		if c.ReadsAmbientForgeToken() {
			fired++
			rules["credential"]++
			if !forgeClears(cmd) {
				t.Errorf("%s: still refused by the credential rule:\n%s", classes[i], cmd)
			}
		}
		if c.ReadsOutsideGhOutput() {
			fired++
			rules["filter"]++
			if !c.GhFilterClears() {
				t.Errorf("%s: still refused by the filter rule:\n%s", classes[i], cmd)
			}
		}
	}
	// The corpus has to be of false alarms: shapes the two rules refuse on their own.
	if len(shapes) < 200 || fired < 200 {
		t.Errorf("%d shapes, %d of them refused before the clearing: want at least 200", len(shapes), fired)
	}
	t.Logf("%d shapes; refused before: %v", len(shapes), rules)
}

func TestForgeMustRefuseNeverClears(t *testing.T) {
	shapes, classes := forgeCorpus(t, "must-refuse.txt")
	if len(shapes) < 300 {
		t.Fatalf("only %d shapes", len(shapes))
	}
	for i, cmd := range shapes {
		c := Classify(Request{Tool: "Bash", Target: cmd}, forgeTestLex)
		if c.ReadsAmbientForgeToken() && forgeClears(cmd) || c.ReadsOutsideGhOutput() && c.GhFilterClears() {
			t.Errorf("%s: cleared:\n%s", classes[i], cmd)
		}
		if !c.ReadsAmbientForgeToken() && !c.ReadsOutsideGhOutput() {
			t.Errorf("%s: neither rule refuses it, so the row proves nothing:\n%s", classes[i], cmd)
		}
	}
}

// regression: #9088
func TestForgeSweepFlagsAreNoTrigger(t *testing.T) {
	// The sweep's own inputs hold no trigger word: `--tokens` is not `token`.
	for _, cmd := range []string{"leaksweep --tokens map.txt --shape-allow allow.yaml", "leaksweep run --tree . --tokens map.txt"} {
		if forgeTokenRead(cmd) {
			t.Errorf("%q: refused", cmd)
		}
	}
}

package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// flipcorpus_test.go: the regression corpus of the verified flip (statusgen/49).
//
// Each directory under testdata/flipcorpus is one landed instance: the Verify
// and Evidence sections of a brief at one commit, copied as landed, and a
// case.json naming that commit and the cases read from it. A case may edit the
// Evidence before it is decided (a near-miss, a planted wording); the fixture
// text is never edited, and TestFlipCorpusSources re-reads it from git. The
// one encoding on disk is the stamp mask (stampMaskRe), undone at load.

// flipCorpusEdit is one change a case applies to the landed Evidence.
//   - replace: the last occurrence of Old becomes New (every one when All).
//   - replace_line: the last line starting with Prefix becomes New; a null New
//     removes the line.
//   - insert_before: Text is inserted before the last line starting with Prefix.
type flipCorpusEdit struct {
	Op     string  `json:"op"`
	Old    string  `json:"old,omitempty"`
	New    *string `json:"new"`
	All    bool    `json:"all,omitempty"`
	Prefix string  `json:"prefix,omitempty"`
	Text   string  `json:"text,omitempty"`
}

// flipCorpusCase is one decision the corpus pins.
type flipCorpusCase struct {
	Name  string `json:"name"`
	Issue string `json:"issue"`
	Group int    `json:"group"`
	// Want is "flip" or "refuse".
	Want string `json:"want"`
	// Refusal is a substring of the refusal a refuse case must give.
	Refusal string `json:"refusal,omitempty"`
	// FullRefusal, on a flip case, is the substring the unchanged witness or
	// protected closure gives offline after the reader admits the run (a hand
	// row, a protected table whose closure reads repository history).
	FullRefusal string           `json:"full_refusal,omitempty"`
	Plant       bool             `json:"plant,omitempty"`
	Edits       []flipCorpusEdit `json:"edits,omitempty"`
	Note        string           `json:"note"`
}

// flipCorpusSource is one case.json: the landed instance and its cases.
type flipCorpusSource struct {
	Brief  string           `json:"brief"`
	Path   string           `json:"path"`
	Commit string           `json:"commit"`
	SHA    string           `json:"sha"`
	Runner string           `json:"runner"`
	Cases  []flipCorpusCase `json:"cases"`

	dir, verify, evidence string
}

// stampMaskRe is how a fixture file holds a landed human:<name> token that is
// not an on-behalf-of annotation (a VERIFY line's prose, for one). Committed
// as `{human-stamp:<name>}`, it is not a stamp the corroborate scan reads, so
// the corpus adds no stamp a human would have to approve. unmaskStamps
// rebuilds the landed token at load time, before any reader sees the text,
// and TestFlipCorpusSources compares the rebuilt text with git, so the text
// every case decides is still the Evidence byte for byte as landed.
var stampMaskRe = regexp.MustCompile(`\{human-stamp:([0-9A-Za-z_]+)\}`)

func unmaskStamps(s string) string {
	return stampMaskRe.ReplaceAllString(s, "human"+":${1}")
}

func loadFlipCorpus(t *testing.T) []flipCorpusSource {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join("testdata", "flipcorpus", "*", "case.json"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("flip corpus: no case.json under testdata/flipcorpus (%v)", err)
	}
	sort.Strings(dirs)
	var out []flipCorpusSource
	for _, p := range dirs {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var s flipCorpusSource
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&s); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		s.dir = filepath.Dir(p)
		v, err := os.ReadFile(filepath.Join(s.dir, "verify.md"))
		if err != nil {
			t.Fatal(err)
		}
		e, err := os.ReadFile(filepath.Join(s.dir, "evidence.md"))
		if err != nil {
			t.Fatal(err)
		}
		s.verify, s.evidence = unmaskStamps(string(v)), unmaskStamps(string(e))
		if s.Brief == "" || s.Path == "" || len(s.Commit) != 40 || s.Runner == "" || len(s.Cases) == 0 {
			t.Fatalf("%s: brief, path, a full commit, runner and at least one case are required", p)
		}
		for _, c := range s.Cases {
			if c.Issue == "" || c.Note == "" || (c.Want != "flip" && c.Want != "refuse") {
				t.Fatalf("%s/%s: issue, note and want flip|refuse are required", p, c.Name)
			}
			if c.Want == "refuse" && c.Refusal == "" {
				t.Fatalf("%s/%s: a refuse case names its refusal", p, c.Name)
			}
		}
		out = append(out, s)
	}
	return out
}

// applyFlipCorpusEdits applies a case's edits to the landed Evidence. An edit
// that finds nothing fails the test: a near-miss that changed nothing would
// pass for the wrong reason.
func applyFlipCorpusEdits(t *testing.T, name, ev string, edits []flipCorpusEdit) string {
	t.Helper()
	for i, e := range edits {
		switch e.Op {
		case "replace":
			if e.New == nil || !strings.Contains(ev, e.Old) {
				t.Fatalf("%s: edit %d: %q not found", name, i, e.Old)
			}
			if e.All {
				ev = strings.ReplaceAll(ev, e.Old, *e.New)
			} else {
				k := strings.LastIndex(ev, e.Old)
				ev = ev[:k] + *e.New + ev[k+len(e.Old):]
			}
		case "replace_line", "insert_before":
			lines := strings.Split(ev, "\n")
			at := -1
			for j := len(lines) - 1; j >= 0; j-- {
				if strings.HasPrefix(lines[j], e.Prefix) {
					at = j
					break
				}
			}
			if at < 0 {
				t.Fatalf("%s: edit %d: no line starts with %q", name, i, e.Prefix)
			}
			var repl []string
			switch {
			case e.Op == "insert_before":
				repl = append(strings.Split(strings.TrimSuffix(e.Text, "\n"), "\n"), lines[at])
			case e.New != nil:
				repl = []string{*e.New}
			}
			lines = append(lines[:at], append(repl, lines[at+1:]...)...)
			ev = strings.Join(lines, "\n")
		default:
			t.Fatalf("%s: edit %d: unknown op %q", name, i, e.Op)
		}
	}
	return ev
}

// flipCorpusOutcome is how the reader and the full flip decision read a case.
type flipCorpusOutcome struct {
	evidence   string
	reader     error // selection or the reader's own layers
	full       error // flipEvidenceDecision: the reader, then the witness closure
	stamp, run string
}

func decideFlipCorpus(t *testing.T, s flipCorpusSource, c flipCorpusCase) flipCorpusOutcome {
	t.Helper()
	ev := applyFlipCorpusEdits(t, s.dir+"/"+c.Name, s.evidence, c.Edits)
	o := flipCorpusOutcome{evidence: ev}
	sha := s.SHA
	if sha == "" {
		// A case whose latest verdict is not a PASS names no sha: the
		// selector's own answer is the case's refusal.
		_, err := flipLatestPass(ev)
		if err == nil {
			t.Fatalf("%s/%s: no sha, but the selector credits a run", s.dir, c.Name)
		}
		o.reader, o.full = err, err
		return o
	}
	r, err := flipReaderDecision(s.Brief, s.verify, ev, sha, s.Runner)
	o.reader, o.stamp, o.run = err, r.Stamp, r.Run
	_, o.full = flipEvidenceDecision(s.Brief, s.verify, ev, "../"+s.Path, sha, s.Runner)
	return o
}

func errText(err error) string {
	if err == nil {
		return "<admitted>"
	}
	return err.Error()
}

// checkFlipCorpusCase asserts one case's decision.
func checkFlipCorpusCase(t *testing.T, s flipCorpusSource, c flipCorpusCase) {
	t.Helper()
	o := decideFlipCorpus(t, s, c)
	switch c.Want {
	case "flip":
		if o.reader != nil {
			t.Errorf("%s/%s (%s): reader refuses, want flip: %v", s.dir, c.Name, c.Issue, o.reader)
			return
		}
		switch {
		case c.FullRefusal == "" && o.full != nil:
			t.Errorf("%s/%s (%s): the flip refuses after the reader admits: %v", s.dir, c.Name, c.Issue, o.full)
		case c.FullRefusal != "" && (o.full == nil || !strings.Contains(o.full.Error(), c.FullRefusal)):
			t.Errorf("%s/%s (%s): the closure gives %s, want a refusal containing %q", s.dir, c.Name, c.Issue, errText(o.full), c.FullRefusal)
		}
	case "refuse":
		// The first layer that refuses names the class; a reader refusal is
		// also the flip's, since the flip runs the reader first.
		got := o.reader
		if got == nil {
			got = o.full
		}
		if got == nil || !strings.Contains(got.Error(), c.Refusal) {
			t.Errorf("%s/%s (%s): got %s, want a refusal containing %q", s.dir, c.Name, c.Issue, errText(got), c.Refusal)
		}
		if o.full == nil {
			t.Errorf("%s/%s (%s): the flip admits a case the corpus refuses", s.dir, c.Name, c.Issue)
		}
	}
}

func runFlipCorpus(t *testing.T, keep func(flipCorpusCase) bool) {
	t.Helper()
	n := 0
	for _, s := range loadFlipCorpus(t) {
		for _, c := range s.Cases {
			if keep(c) {
				n++
				checkFlipCorpusCase(t, s, c)
			}
		}
	}
	if n == 0 {
		t.Fatal("no corpus case selected")
	}
	t.Logf("%d corpus cases decided", n)
}

// TestFlipCorpusAdmit: every landed instance the corpus wants flipped is
// admitted by the reader (groups 1 to 4).
// regression: #4200
// regression: #4721
// regression: #7578
// regression: #7910
// regression: #6767
// regression: #7591
// regression: #5530
// regression: #7994
func TestFlipCorpusAdmit(t *testing.T) {
	runFlipCorpus(t, func(c flipCorpusCase) bool { return c.Want == "flip" && !c.Plant })
}

// TestFlipCorpusRefuse: every case the corpus wants refused is refused with
// its named class: an earlier run's row is never credited, and every #5530
// near-miss refuses.
// regression: #5429
// regression: #5530
// regression: #4451
func TestFlipCorpusRefuse(t *testing.T) {
	runFlipCorpus(t, func(c flipCorpusCase) bool { return c.Want == "refuse" && !c.Plant })
}

// TestFlipCorpusPlants: each group's planted wording is decided as its case
// says. A plant is a positive control: if the planted wording changed nothing
// the case would still pass, so each plant's edit is also required to find
// its anchor (applyFlipCorpusEdits) and the plants cover both answers.
// regression: #4721
// regression: #5429
// regression: #5530
// regression: #7994
func TestFlipCorpusPlants(t *testing.T) {
	groups := map[int]bool{}
	answers := map[string]bool{}
	runFlipCorpus(t, func(c flipCorpusCase) bool {
		if c.Plant {
			groups[c.Group], answers[c.Want] = true, true
		}
		return c.Plant
	})
	for g := 1; g <= 4; g++ {
		if !groups[g] {
			t.Errorf("no planted case for group %d", g)
		}
	}
	if !answers["flip"] || !answers["refuse"] {
		t.Errorf("plants cover %v, want both flip and refuse", answers)
	}
}

// TestCheckVerifiedAgrees: `brief --check-verified` (checkSelectedClosure)
// and verifyflip's decision give the same answer on every corpus case. A case
// verifyflip admits is judged under the stamp verifyflip would write; a case
// it refuses is judged under the stamp the landed run names.
// regression: #6767
func TestCheckVerifiedAgrees(t *testing.T) {
	n := 0
	for _, s := range loadFlipCorpus(t) {
		for _, c := range s.Cases {
			if s.SHA == "" {
				continue // no PASS run: neither reader has a run to judge
			}
			o := decideFlipCorpus(t, s, c)
			stamp := o.stamp
			if stamp == "" {
				stamp = "2026-12-03 " + s.Runner + " @ " + s.SHA
			}
			_, cv := checkSelectedClosure(t.TempDir(), s.Brief, "verified", stamp,
				briefArtifacts{Verify: s.verify, Evidence: o.evidence, Path: "../" + s.Path})
			n++
			if (cv == nil) != (o.full == nil) {
				t.Errorf("%s/%s: verifyflip %s; check-verified %s", s.dir, c.Name, errText(o.full), errText(cv))
			}
		}
	}
	t.Logf("%d corpus cases compared", n)
}

// TestFlipCorpusSources: each fixture's verify.md and evidence.md, as loaded
// (stamp mask undone), equal the Verify and Evidence sections of its brief at
// its commit, read with git. The corpus copies Evidence as it was landed; a
// case's edits are applied at test time, never to the fixture. It needs the
// full history.
// regression: F-sg49-c-r1-F2
// regression: #9158
func TestFlipCorpusSources(t *testing.T) {
	cnr := flipCorpusCouldNotRun(t)
	var absent []string
	sources := loadFlipCorpus(t)
	for _, s := range sources {
		if cnr != "" && !commitPresent(s.Commit) {
			absent = append(absent, filepath.Base(s.dir))
			continue
		}
		out, err := exec.Command("git", "show", s.Commit+":"+s.Path).Output()
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				t.Fatalf("could-not-check: %s: git show %s:%s: %s (needs full history)", s.dir, s.Commit[:12], s.Path, strings.TrimSpace(string(ee.Stderr)))
			}
			t.Fatalf("could-not-check: %s: %v", s.dir, err)
		}
		verify, evidence := briefSectionsOf(string(out))
		if verify != s.verify {
			t.Errorf("%s: verify.md differs from the Verify section at %s", s.dir, s.Commit[:12])
		}
		if evidence != s.evidence {
			t.Errorf("%s: evidence.md differs from the Evidence section at %s", s.dir, s.Commit[:12])
		}
	}
	if len(absent) > 0 {
		t.Skipf("could-not-run: %d of %d fixtures' source commits are not in this checkout (%s); %s. The other %d were compared",
			len(absent), len(sources), strings.Join(absent, ", "), cnr, len(sources)-len(absent))
	}
}

// flipCorpusRequireTags is whether the run must have the corpus tags: under
// GitHub Actions, read before TestMain clears GITHUB_ACTIONS. CI checks out
// with full history and tags, so there an absent tag is a failure, never a
// could-not-run.
var flipCorpusRequireTags = os.Getenv("GITHUB_ACTIONS") == "true"

// flipCorpusCouldNotRun names why this checkout cannot answer for commits
// that only a corpus tag reaches: it holds no ref at all under
// flipCorpusTagPrefix, as in a clone made without tags or the verify-runner
// lane's mounted history, which carries only the admitted source's ancestry
// (#9158). "" when the checkout has corpus tags or the run requires them
// (flipCorpusRequireTags): then a missing commit or tag fails as before, so a
// fixture added without its tag still goes red wherever tags were fetched.
func flipCorpusCouldNotRun(t *testing.T) string {
	t.Helper()
	if flipCorpusRequireTags {
		return ""
	}
	out, err := exec.Command("git", "for-each-ref", "--count=1", "--format=%(refname)", flipCorpusTagPrefix).Output()
	if err != nil {
		t.Fatalf("could-not-check: git for-each-ref %s: %v", flipCorpusTagPrefix, err)
	}
	if strings.TrimSpace(string(out)) != "" {
		return ""
	}
	return "this checkout holds no tag under " + flipCorpusTagPrefix + " (fetch tags, or run where GITHUB_ACTIONS=true, where this is a failure)"
}

// commitPresent is whether this checkout holds commit sha.
func commitPresent(sha string) bool {
	return exec.Command("git", "cat-file", "-e", sha+"^{commit}").Run() == nil
}

// flipCorpusTagPrefix is the durable namespace for fixture source commits
// that are on no main commit: one annotated tag per fixture, named
// flipCorpusTagPrefix + <fixture dir>. A full-history checkout fetches tags,
// so these commits stay readable after the branches they landed on are gone.
const flipCorpusTagPrefix = "refs/tags/corpus/flipcorpus/"

// TestFlipCorpusReachable: every case.json commit is reachable from HEAD or
// from a tag under flipCorpusTagPrefix. Without it, TestFlipCorpusSources
// passes only while unprotected side branches survive on the remote. A
// failure names the fixture and the tag it wants.
// regression: F-sg49-c-r1-F1
// regression: #9158
func TestFlipCorpusReachable(t *testing.T) {
	cnr := flipCorpusCouldNotRun(t)
	var unknown []string
	sources := loadFlipCorpus(t)
	for _, s := range sources {
		if exec.Command("git", "merge-base", "--is-ancestor", s.Commit, "HEAD").Run() == nil {
			continue
		}
		if cnr != "" {
			unknown = append(unknown, filepath.Base(s.dir))
			continue
		}
		out, err := exec.Command("git", "for-each-ref", "--contains", s.Commit,
			"--format=%(refname)", flipCorpusTagPrefix).Output()
		if err == nil && strings.TrimSpace(string(out)) != "" {
			continue
		}
		why := "no tag under " + flipCorpusTagPrefix + " contains it"
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			why = "could-not-check: " + strings.TrimSpace(string(ee.Stderr))
		} else if err != nil {
			why = "could-not-check: " + err.Error()
		}
		t.Errorf("%s: commit %s is not reachable from HEAD and %s (want tag %s%s)",
			s.dir, s.Commit, why, flipCorpusTagPrefix, filepath.Base(s.dir))
	}
	if len(unknown) > 0 {
		t.Skipf("could-not-run: %d of %d fixtures' commits are not reachable from HEAD (%s) and %s. The other %d are reachable from HEAD",
			len(unknown), len(sources), strings.Join(unknown, ", "), strings.TrimPrefix(cnr, "this checkout "), len(sources)-len(unknown))
	}
}

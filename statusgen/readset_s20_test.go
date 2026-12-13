package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

// regression: #7235
// TestCoverageS20PathsClosedOn — build-less-brittle/15, review S20: with read sets
// honoured (the ON state), each release path the finding's table drove is
// held through autoflip's dry run, the reconcile fold and --coverage, by the
// judge prerequisite that owns it, never by the switch: an old-format
// listing (child kinds), a compiled file added with no listing (the floor at
// the item's revision), a go row with no compile step, and a read set a
// non-verifier landed (the landing-identity binding). The unchanged row
// still releases, and a listing with kinds releases an unrelated change and
// holds a listed child whose kind changed.
func TestCoverageS20PathsClosedOn(t *testing.T) {
	recordedReadSets(t)
	other := []string{".claude-plugin/marketplace.json", "{}\n", "run.sh", "#!/bin/sh\n"}
	unrelated := func(t *testing.T, root string) {
		mustWriteFile(t, root, ".claude-plugin/marketplace.json", "{\"v\":2}\n")
	}
	cases := []struct {
		name   string
		o      afRS
		change func(t *testing.T, root string)
		reason string // "" releases
	}{
		{"old-format listing, unrelated change", afRS{recorded: []string{"a.go", "b.go", "go.mod", "list ."}, extra: other}, unrelated,
			evaluation.ReasonListNoKinds},
		{"no listing, compiled file added", afRS{recorded: []string{"a.go", "b.go", "go.mod"}},
			func(t *testing.T, root string) {
				mustWriteFile(t, root, "c.go", "package af\n\nfunc C() int { return 3 }\n")
			}, "c.go is compiled at the item's revision"},
		{"go row, no compile step, code edited", afRS{noGoRun: true, recorded: []string{"a.go", "go.mod"}},
			func(t *testing.T, root string) {
				mustWriteFile(t, root, "b.go", "package af\n\nfunc B() int { return 2 }\n")
			}, evaluation.ReasonNoCompileStep},
		{"non-verifier landing, unrelated change", afRS{mail: vfMailWorker, recorded: []string{"a.go", "b.go", "go.mod"}, extra: other}, unrelated,
			".claude-plugin/marketplace.json differs"},
		{"listing with kinds, child kind changed", afRS{kinds: true, recorded: []string{"a.go", "b.go", "go.mod", "list ."}, extra: other},
			func(t *testing.T, root string) {
				if err := os.Chmod(filepath.Join(root, "run.sh"), 0o755); err != nil {
					t.Fatal(err)
				}
			}, "changed kind (file to exec)"},
		{"listing with kinds, unrelated change", afRS{kinds: true, recorded: []string{"a.go", "b.go", "go.mod", "list ."}, extra: other}, unrelated, ""},
		{"verifier, no later change", afRS{recorded: []string{"a.go", "b.go", "go.mod"}}, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := afReadSetBuild(t, c.o)
			if c.change != nil {
				c.change(t, root)
				mustGitCommitAll(t, root, "fixture: later change")
			}
			flip, folded, line := coverageAF01(t, root)
			if c.reason == "" {
				if flip.Outcome != flipDone || !folded || !strings.HasPrefix(line, "af/01 released ") {
					t.Errorf("want af/01 released through all three callers; got %v (%s), fold %v, %q", flip.Outcome, flip.Reason, folded, line)
				}
				return
			}
			if flip.Outcome == flipDone || folded || !strings.HasPrefix(line, "af/01 held ") {
				t.Errorf("want af/01 held through all three callers; got %v (%s), fold %v, %q", flip.Outcome, flip.Reason, folded, line)
			}
			if !strings.Contains(line, c.reason) || !strings.Contains(flip.Reason, c.reason) {
				t.Errorf("want the reason to name %q; got autoflip %q, --coverage %q", c.reason, flip.Reason, line)
			}
		})
	}
}

// regression: #7235
// TestCoverageAutoflipLanding — review S20, prerequisite 1: a row
// whose recorded read set releases it on --coverage is still refused by
// autoflip, as by the reconcile fold, when its Evidence carries a line the
// bound verifier did not land: autoflip runs the same flipProvenance.
func TestCoverageAutoflipLanding(t *testing.T) {
	recordedReadSets(t)
	root := afReadSetBuild(t, afRS{recorded: []string{"a.go", "b.go", "go.mod"}})
	p := filepath.Join(root, "docs", "streams", "af", "brief-01-model-approved-at-head.md")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	pass := "**VERIFY: PASS**\n"
	if !strings.Contains(string(raw), pass) {
		t.Fatal("af/01 PASS line not found: the fixture drifted")
	}
	edited := strings.Replace(string(raw), pass, pass+"\nAn additional observation.\n", 1)
	if err := os.WriteFile(p, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, root, vfMailWorker)
	flip, folded, line := coverageAF01(t, root)
	if !strings.HasPrefix(line, "af/01 released ") {
		t.Fatalf("--coverage: want af/01 released by its read set (the fixture's premise); got %q", line)
	}
	if folded {
		t.Errorf("reconcile fold: want af/01 refused by flipProvenance")
	}
	if flip.Outcome != flipRefused || !strings.Contains(flip.Reason, "the read-set row's landing is not bound") {
		t.Errorf("autoflip dry run: want refused, landing not bound; got %v (%s)", flip.Outcome, flip.Reason)
	}
}

// regression: F-carries-value-escaped
// TestCarriesValueEscaped pins that a declared value is found in a `list` or
// `go-run` entry even where the entry's JSON escapes it: a value holding `&`
// or a quote is written `&` or `\"` in the line, so a check of the raw
// line alone would let the read set record it.
func TestCarriesValueEscaped(t *testing.T) {
	const val = `s3&cr"t`
	tg := (&readSetTarget{}).withRedact(strings.NewReplacer(val, "[redacted V]"))
	for name, e := range map[string]string{
		"list dir":   evaluation.ListEntry("cfg/"+val, map[string]string{"a": evaluation.KindFile}),
		"list child": evaluation.ListEntry("cfg", map[string]string{"x-" + val: evaluation.KindFile}),
		"go-run dir": evaluation.GoRunEntry(evaluation.GoRun{Dir: "w/" + val, Args: []string{"build"}}),
		"go-run arg": evaluation.GoRunEntry(evaluation.GoRun{Dir: ".", Args: []string{"build", "-o", val}}),
		"read path":  evaluation.EntryRead + " cfg/" + val,
	} {
		if strings.Contains(e, val) && name != "read path" {
			t.Fatalf("%s: fixture does not escape the value: %s", name, e)
		}
		if !tg.carriesValue([]string{e}) {
			t.Errorf("%s: %q carries the declared value, carriesValue says it does not", name, e)
		}
	}
	clean := evaluation.ListEntry("cfg", map[string]string{"a": evaluation.KindFile})
	if tg.carriesValue([]string{clean}) {
		t.Errorf("a listing holding no declared value is reported as carrying one: %s", clean)
	}
}

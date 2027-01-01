package deskkit

// readybackstop_guard_test.go — the #6242 defect class: a ready flip whose caller reports
// success without the forge's own merge verdict agreeing. Ready means mergeable per the forge,
// so every function in this module that performs a ready flip must also run the post-flip
// backstop (a call to `readyBackstop`, the per-verb adapter over ReadyBackstop). The ready
// primitives themselves (a function NAMED like one, which only delegates or implements the
// mutation) are exempt. A committed positive control (testdata/readyflip_fixture) keeps the
// matcher honest: a guard that stopped matching would also report the fixture clean.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// readyFlipPrimitives are the calls that flip a change ready: the seam op, deskpost's
// postBackend op, and deskkit's identity-gated wrapper.
var readyFlipPrimitives = map[string]bool{
	"MarkReadyForReview": true, "markReadyForReview": true, "ReadyFlip": true,
}

// readyFlipsLacking returns "file:func" for every non-test function under root that calls a
// ready primitive and never calls required.
func readyFlipsLacking(root, required string) ([]string, error) {
	var hits []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" && p != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if perr != nil {
			return perr
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || readyFlipPrimitives[fn.Name.Name] {
				continue
			}
			flips, satisfied := false, false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				name := ""
				switch fun := call.Fun.(type) {
				case *ast.SelectorExpr:
					name = fun.Sel.Name
				case *ast.Ident:
					name = fun.Name
				}
				flips = flips || readyFlipPrimitives[name]
				satisfied = satisfied || name == required
				return true
			})
			if flips && !satisfied {
				rel, _ := filepath.Rel(root, p)
				hits = append(hits, filepath.ToSlash(rel)+":"+fn.Name.Name)
			}
		}
		return nil
	})
	sort.Strings(hits)
	return hits, err
}

// backstopExempt is every (file, func) that sets a change to ready and does not look afterwards
// whether the forge lets it merge. An entry that is no longer needed is a failure too.
var backstopExempt = map[string]string{
	"cmd/cellctl/upgrade_do.go:openReady": "the request of `cellctl upgrade` has a check that stays red until a person merges it " +
		"(gate-conversion), so the backstop would make every one a draft again",
}

// regression: #6242
func TestReadyFlipBackstopGuard(t *testing.T) {
	moduleRoot, err := filepath.Abs("../..") // internal/deskkit -> tools/desk
	if err != nil {
		t.Fatal(err)
	}
	hits, err := readyFlipsLacking(moduleRoot, "readyBackstop")
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	needed := map[string]bool{}
	hits = slices.DeleteFunc(hits, func(h string) bool {
		needed[h] = true
		return backstopExempt[h] != ""
	})
	for h := range backstopExempt {
		if !needed[h] {
			t.Errorf("%s is exempt and no longer needs to be; remove the line", h)
		}
	}
	if len(hits) > 0 {
		t.Fatalf("ready flip with no post-flip backstop (#6242: ready means mergeable per the forge; "+
			"call readyBackstop right after the flip): %s", strings.Join(hits, ", "))
	}

	fixture, err := filepath.Abs("testdata/readyflip_fixture")
	if err != nil {
		t.Fatal(err)
	}
	planted, err := readyFlipsLacking(fixture, "readyBackstop")
	if err != nil {
		t.Fatalf("fixture scan: %v", err)
	}
	if len(planted) != 1 || planted[0] != "planted_flip.go:flipWithoutBackstop" {
		t.Fatalf("positive control: the planted flip was not flagged (got %q) — the matcher is not live", planted)
	}
}

// The #8391 defect class: a ready flip that never reads the hold the change declares on itself.
// Every function in this module that flips a change ready must also call HoldUntilGate. The
// same planted flip is the positive control.
//
// regression: #8391
func TestReadyFlipHoldGuard(t *testing.T) {
	moduleRoot, err := filepath.Abs("../..") // internal/deskkit -> tools/desk
	if err != nil {
		t.Fatal(err)
	}
	hits, err := readyFlipsLacking(moduleRoot, "HoldUntilGate")
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(hits) > 0 {
		t.Fatalf("ready flip that never reads the declared hold (#8391: call deskkit.HoldUntilGate before "+
			"the flip): %s", strings.Join(hits, ", "))
	}

	fixture, err := filepath.Abs("testdata/readyflip_fixture")
	if err != nil {
		t.Fatal(err)
	}
	planted, err := readyFlipsLacking(fixture, "HoldUntilGate")
	if err != nil {
		t.Fatalf("fixture scan: %v", err)
	}
	if len(planted) != 1 || planted[0] != "planted_flip.go:flipWithoutBackstop" {
		t.Fatalf("positive control: the planted flip was not flagged (got %q) — the matcher is not live", planted)
	}
}

package main

import (
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

// A reviewed, data-only program. The interpreter is part of the admitted
// statusgen image. There are no shell, PATH, plugin or subject-code lookups.
// Its entire dependency set (including both fixtures) is in the digest.
type proofProgram struct {
	Lane                                             string
	Brief, Row, Parent, Delivery, CheckDigest, Image string
	Version                                          int
	Marked                                           bool
	Kind, Assertion, Fault                           string
	Operation, Path, Operand                         string
	Good, Bad, Before, After                         string
}

func proofHash(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return verifyTableSHA256(string(raw))
}

func (p proofProgram) observe(input string) evaluation.BaseObservation {
	if p.Operand == "" || strings.ContainsRune(input, 0) {
		return evaluation.BaseUnavailable
	}
	pass := false
	switch p.Operation {
	case "contains":
		pass = strings.Contains(input, p.Operand)
	case "excludes":
		pass = !strings.Contains(input, p.Operand)
	case "equals":
		pass = input == p.Operand
	case "forbid-import":
		f, err := parser.ParseFile(token.NewFileSet(), "subject.go", input, 0)
		if err != nil {
			return evaluation.BaseUnavailable
		}
		pass = true
		for _, imp := range f.Imports {
			name, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return evaluation.BaseUnavailable
			}
			if name == p.Operand {
				pass = false
			}
		}
	default:
		return evaluation.BaseUnavailable
	}
	if pass {
		return evaluation.BaseMatch
	}
	return evaluation.BaseMismatch
}

type proofTrace struct {
	Parent, Delivery evaluation.BaseObservation
	Steps            [3]evaluation.ComparisonStep
	Seal             controlProof
}

func (t *proofTrace) record(p proofProgram, side, input string, result evaluation.BaseObservation) evaluation.ComparisonStep {
	reason := ""
	if result == evaluation.BaseMismatch {
		reason = p.Assertion
	}
	// Canonical primary output from the typed checker. Never include file bytes.
	digest := verifyTableSHA256(input)
	output, _ := json.Marshal([]string{digest, evaluation.BaseProofState(result), reason})
	t.Seal.record(controlStep{Variant: p.Row, Side: side, Kind: p.Kind, Tree: digest, Command: p.CheckDigest}, int(result), output, nil)
	return evaluation.ComparisonStep{InputDigest: digest, Result: result, Reason: reason, RetainedOutput: output, OutputDigest: verifyTableSHA256(string(output))}
}

func (p proofProgram) execute(root, scratch, binding string, deadline time.Time) (proofTrace, error) {
	var t proofTrace
	fail := func() (proofTrace, error) {
		return proofTrace{}, fmt.Errorf("unsubstantiated comparison for row %s", p.Row)
	}
	if binding == "" || p.Assertion == "" || p.Fault == "" || p.CheckDigest == "" || !time.Now().Before(deadline) {
		return fail()
	}
	read := ordinaryGitCore(root)
	if read.err != nil || read.native != "" || !isObjectID(p.Delivery) || !isObjectID(p.Parent) {
		return fail()
	}
	parents, err := read.repo.ParentHashes(p.Delivery)
	if err != nil || len(parents) == 0 || parents[0] != p.Parent {
		return fail()
	}
	t.Seal.Binding = binding
	t.Seal.Cache = proofHash(p)
	switch p.Kind {
	case "delivery-range":
		// The real evaluator runs against the complete original range. Only
		// a negative ancestry answer for that precise parent is eligible.
		if p.Operation != "remove-route" || p.Operand == "" || p.Fault != p.Operand {
			return fail()
		}
		ancestor, err := historyAncestor(coverageRepo{root: root}, p.Delivery, p.Parent)
		if err != nil || ancestor {
			return fail()
		}
		probe := &consumerRouteProbe{route: p.Operand}
		t.Delivery = runDeliveryConsumers(root, p.Parent, p.Brief, p.Delivery, probe)
		if t.Delivery != evaluation.BaseMatch || !probe.detected {
			return fail()
		}
		t.Parent = evaluation.BaseParentRefusal
		t.record(p, "parent", p.Parent, t.Parent)
		for i, inventory := range probe.samples {
			raw, err := json.Marshal(inventory)
			if err != nil {
				return fail()
			}
			result := evaluation.BaseMatch
			if i == 1 {
				result = evaluation.BaseMismatch
			}
			t.Steps[i] = t.record(p, []string{"clean", "fault", "restored"}[i], string(raw), result)
		}
	case "preservation", "change":
		if !fs.ValidPath(p.Path) || p.Path == "." || strings.ContainsAny(p.Path, "\\:") || p.Good == "" || p.Bad == "" || p.Before == "" || p.Before == p.After {
			return fail()
		}
		for i, input := range []string{p.Good, p.Bad} {
			want := []evaluation.BaseObservation{evaluation.BaseMatch, evaluation.BaseMismatch}[i]
			if p.observe(input) != want {
				return fail()
			}
			t.record(p, []string{"positive", "negative"}[i], input, want)
		}
		for i, side := range []string{"parent", "clean", "fault", "restored"} {
			rev := p.Delivery
			if i == 0 {
				rev = p.Parent
			}
			if !time.Now().Before(deadline) {
				return fail()
			}
			input, err := p.copyInput(read, rev, scratch, i == 2)
			if err != nil {
				return fail()
			}
			result := p.observe(input)
			if result == evaluation.BaseUnavailable {
				return fail()
			}
			step := t.record(p, side, input, result)
			if i == 0 {
				t.Parent = result
				continue
			}
			if i == 1 {
				t.Delivery = result
			}
			t.Steps[i-1] = step
		}
	default:
		return fail()
	}
	if !time.Now().Before(deadline) || t.Delivery != evaluation.BaseMatch || t.Steps[1].Result != evaluation.BaseMismatch || t.Steps[0].InputDigest == t.Steps[1].InputDigest || t.Steps[2].InputDigest != t.Steps[0].InputDigest || t.Steps[2].Result != evaluation.BaseMatch {
		return fail()
	}
	return t, nil
}

// No checkout file is ever executed. Materialise a fresh, complete tree,
// compare the regular input against its Git blob, then plant one in-memory
// edit. All other paths remain read-only and cannot become dependencies.
func (p proofProgram) copyInput(read gitCoreRead, rev, scratch string, plant bool) (string, error) {
	original, large, err := read.repo.FileAtBounded(rev, p.Path, 8<<20)
	if err != nil || large {
		return "", fmt.Errorf("missing comparison input")
	}
	dir, err := freshControlTree(read.repo, rev, scratch)
	if err != nil {
		return "", err
	}
	defer removeRowScratch(dir)
	path := filepath.Join(dir, filepath.FromSlash(p.Path))
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("invalid subject")
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != original {
		return "", fmt.Errorf("subject changed")
	}
	if !plant {
		return original, nil
	}
	if strings.Count(original, p.Before) != 1 {
		return "", fmt.Errorf("ambiguous fault")
	}
	return strings.Replace(original, p.Before, p.After, 1), nil
}

// Parse one consumer invocation. A range pinned in the original command
// must match exactly; never rewrite it relative to the checked-out tree.
func (p proofProgram) exactRange(command string) bool {
	found := false
	for _, part := range splitSimpleCommands(tokenizeCommand(command)) {
		words := cmdWords(part.toks)
		if len(words) == 0 || filepath.Base(words[0]) != "statusgen" {
			continue
		}
		flags := map[string]string{}
		consumes := false
		for i := 1; i < len(words); i++ {
			if words[i] == "--consumers" {
				if consumes {
					return false
				}
				consumes = true
				continue
			}
			name, value, inline := strings.Cut(words[i], "=")
			switch name {
			case "--root", "--brief", "--base", "--delivery":
			default:
				continue
			}
			if !inline {
				i++
				if i == len(words) {
					return false
				}
				value = words[i]
			}
			if _, duplicate := flags[name]; duplicate || value == "" {
				return false
			}
			flags[name] = value
		}
		if !consumes {
			continue
		}
		if found || flags["--brief"] != p.Brief || flags["--root"] != "" && flags["--root"] != "." {
			return false
		}
		if flags["--delivery"] != p.Delivery || flags["--base"] != p.Parent {
			if flags["--delivery"] != "$ASSAY_DELIVERY_SHA" || flags["--base"] != "$ASSAY_DELIVERY_BASE_SHA" {
				return false
			}
		}
		found = true
	}
	return found
}

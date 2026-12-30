//go:build cellopfixture && (darwin || linux)

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/medici-finance/assay/tools/desk/internal/cellop"
)

// cellopOneYes asks its one question itself and stores no plan: the person merges what it proposes and
// types the root password. The terminal and desk-session gates hold for it as for every other verb.
const cellopOneYes = "cellctl upgrade"

// Rows 8 and 8b of the cell-operation contract, against the cellctl binary built with the fixture
// (`-tags cellopfixture`), on a real pseudo-terminal. The fixture registers stand-ins for every
// verb of the enumerated list whose brief has not landed, so the list is checked end to end today
// and each real verb, once registered, is checked in its stand-in's place.

// Keep the lifecycle variants in the walk even when a real command replaces
// a fixture verb. cycle takes a typed confirmation but has no --plan.
var requiredConsentForms = slices.Concat(cellopEnumerated, []cellopInvocation{
	{path: "cellctl cycle"},
	{path: "cellctl drain", flag: "now"},
	{path: "cellctl restart", flag: "now"},
	{path: "cellctl resume", flag: "foreign"},
})

// consentWalk schedules the required forms independently of annotations.
// Include new adopters via --plan, annotations and the reserved consent flag names.
// The broader terminal walk also tries read-only forms to detect unexpected applies.
func consentWalk(root *cobra.Command) (terminal, gated []cellopInvocation) {
	walkTree(root, func(c *cobra.Command) {
		if c.DisableFlagParsing {
			return
		}
		bare := cellopInvocation{path: c.CommandPath()}
		all := slices.Contains(requiredConsentForms, bare) || commandStateChanging(c)
		forms := []cellopInvocation{bare}
		if all {
			gated = append(gated, bare)
		}
		adopter := all || declaredFlag(c, "plan") != nil
		eachFlag(c, func(f *pflag.Flag) {
			if f.Name == "help" || f.Name == "cells-root" {
				return
			}
			inv := cellopInvocation{path: bare.path, flag: f.Name}
			forms = append(forms, inv)
			_, exempt := cellopConsentCarveOuts[inv.String()]
			if f.Name != "plan" && (all || flagStateChanging(f) || (!exempt && slices.Contains(cellopConsentNames, f.Name))) {
				gated = append(gated, inv)
				adopter = true
			}
		})
		if adopter {
			terminal = append(terminal, forms...)
		}
	})
	return terminal, gated
}

// cellopArgs supplies parseable values so a usage error cannot hide a missing gate.
func cellopArgs(t *testing.T, w *cellopWorld, root *cobra.Command, inv cellopInvocation) []string {
	t.Helper()
	c := commandAt(root, inv.path)
	args := append(strings.Fields(strings.TrimPrefix(inv.path, "cellctl ")), "example")
	if inv.flag == "" {
		return args
	}
	f := declaredFlag(c, inv.flag)
	switch f.Value.Type() {
	case "duration":
		return append(args, "--"+inv.flag+"=1s")
	case "string":
		if inv.path == cellopOneYes {
			return append(args, "--"+inv.flag+"=v9.9.9")
		}
		if inv.flag == "foreign" {
			// A real stop that pause did not set, confined to this fixture cell.
			stop := filepath.Join(w.cellDir, "home", ".config", "assay", "STOP.worker-desk")
			if err := os.WriteFile(stop, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			return append(args, "--foreign=STOP.worker-desk")
		}
	case "bool":
		return append(args, "--"+inv.flag)
	}
	return append(args, "--"+inv.flag+"="+w.fixturePlan(t, c.Name()).ID)
}

// parallel runs fn for each item with at most n at once.
func parallel[T any](items []T, n int, fn func(T)) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, n)
	for _, it := range items {
		wg.Add(1)
		sem <- struct{}{}
		go func(it T) {
			defer wg.Done()
			defer func() { <-sem }()
			fn(it)
		}(it)
	}
	wg.Wait()
}

// walkRun is one run of the behavioural walk and what it left at the apply path.
type walkRun struct {
	args  []string
	trace []string
	run   cellopRun
}

// An unannotated invocation, or one exempted from the terminal rule, could apply off a terminal (spec/cell-op-v1.md).
// regression: #2890, #10159
func TestEveryStateChangingInvocationRequiresTTY(t *testing.T) {
	root := buildRoot()
	invs := stateChangingInvocations(root)
	terminal, gated := consentWalk(root)

	t.Run("enumerated list registered and annotated", func(t *testing.T) {
		for _, inv := range requiredConsentForms {
			if !slices.Contains(gated, inv) || !slices.Contains(terminal, inv) {
				t.Errorf("missing required consent probe for %s", inv)
			}
		}
		if got := enumeratedProblems(root); len(got) != 0 {
			t.Fatalf("the enumerated state-changing list is not fully registered and annotated: %v", got)
		}
	})
	t.Run("apply, run, now and foreign annotated", func(t *testing.T) {
		if got := consentNameProblems(root); len(got) != 0 {
			t.Fatal(got)
		}
	})

	t.Run("refused off a terminal", func(t *testing.T) {
		type arm struct {
			inv  cellopInvocation
			mode ttyMode
		}
		var arms []arm
		for _, inv := range gated {
			for _, m := range []ttyMode{ttyNone, ttyStdin, ttyStdout} {
				arms = append(arms, arm{inv, m})
			}
		}
		var mu sync.Mutex
		var fails []string
		parallel(arms, 8, func(a arm) {
			w := newCellopWorld(t)
			args := cellopArgs(t, w, root, a.inv)
			r := runCellctl(t, w, a.mode, w.env("DRY_RUN=1"), nil, args...)
			var why []string
			if r.code != 5 || !strings.Contains(r.out, cellop.ReasonNotInteractive) {
				why = append(why, fmt.Sprintf("exit %d, want 5 not-interactive", r.code))
			}
			if tr := w.traced(t); len(tr) != 0 {
				why = append(why, fmt.Sprintf("reached the apply path: %v", tr))
			}
			if e := w.effects(t); len(e) != 0 {
				why = append(why, fmt.Sprintf("ran %v", e))
			}
			if len(why) != 0 {
				mu.Lock()
				fails = append(fails, fmt.Sprintf("%v (%s): %s\n%s", args, a.mode, strings.Join(why, "; "), r.out))
				mu.Unlock()
			}
		})
		for _, f := range fails {
			t.Error(f)
		}
	})

	t.Run("--plan works off a terminal", func(t *testing.T) {
		var planners []*cobra.Command
		walkTree(root, func(c *cobra.Command) {
			if declaredFlag(c, "plan") != nil && c.CommandPath() != cellopOneYes {
				planners = append(planners, c)
			}
		})
		if len(planners) < len(cellopEnumerated)-3 {
			t.Fatalf("only %d verbs have --plan", len(planners))
		}
		for _, c := range planners {
			w := newCellopWorld(t)
			if c.Name() == "up" {
				// up plans only what is stale: give the cell one stale role to plan.
				writeStale(t, &Cell{Name: "example", Dir: w.cellDir, Kind: "house"}, "worker-desk", deadPID(t), "", 0, "")
			}
			args := append(strings.Fields(strings.TrimPrefix(c.CommandPath(), "cellctl ")), "example", "--plan", "--json")
			r := runCellctl(t, w, ttyNone, w.env("DRY_RUN=1"), nil, args...)
			if r.code != 0 {
				t.Errorf("%v off a terminal: exit %d\n%s", args, r.code, r.out)
				continue
			}
			p, err := cellop.DecodePlan([]byte(r.stdout))
			if err != nil || p.Verb != c.Name() {
				t.Errorf("%v: stdout is not a %s plan (%v)\n%s", args, c.Name(), err, r.stdout)
				continue
			}
			if _, err := w.store().Load(p.ID); err != nil {
				t.Errorf("%v: the printed plan is not in the store: %v", args, err)
			}
			if len(w.traced(t)) != 0 || len(w.effects(t)) != 0 {
				t.Errorf("%v: --plan reached the apply path or ran an effect", args)
			}
		}
	})

	t.Run("bare read-only forms stay read-only off a terminal", func(t *testing.T) {
		for _, verb := range []string{"doctor", "gc", "cellop-fixture"} {
			w := newCellopWorld(t)
			r := runCellctl(t, w, ttyNone, w.env("DRY_RUN=1"), nil, verb, "example")
			if r.code != 0 || w.storedPlans(t) != 0 || len(w.traced(t)) != 0 {
				t.Errorf("bare %s off a terminal: exit %d, %d plans written, trace %v\n%s", verb, r.code, w.storedPlans(t), w.traced(t), r.out)
			}
		}
	})

	// Every arrival must be annotated. Every annotation needs an observed arrival.
	var runs []walkRun
	t.Run("every arrival at apply is annotated", func(t *testing.T) {
		var mu sync.Mutex
		parallel(terminal, 8, func(inv cellopInvocation) {
			w := newCellopWorld(t)
			args := cellopArgs(t, w, root, inv)
			r := runCellctl(t, w, ttyBoth, w.env("DRY_RUN=1"), func(string) string { return "not-the-code" }, args...)
			mu.Lock()
			runs = append(runs, walkRun{args: args, trace: w.traced(t), run: r})
			mu.Unlock()
		})
		var trace []string
		arrived := map[string]bool{}
		for _, r := range runs {
			if r.run.timedOut {
				t.Errorf("%v timed out on the terminal\n%s", r.args, r.run.out)
			}
			// An arrival met the typed confirm on the terminal, and the wrong code stopped it.
			if len(r.trace) != 0 && (r.run.code != 5 || !strings.Contains(r.run.out, cellop.ReasonConfirmMismatch)) {
				t.Errorf("%v reached apply but did not stop at the typed confirm: exit %d\n%s", r.args, r.run.code, r.run.out)
			}
			trace = append(trace, r.trace...)
			for _, l := range r.trace {
				arrived[l] = true
			}
		}
		if got := applyTraceViolations(root, trace); len(got) != 0 {
			t.Fatalf("forms reached the apply path without an annotation: %v", got)
		}
		var missing []string
		for _, inv := range invs {
			found := inv.path == cellopOneYes // it has no apply path; the enumerated list holds its annotation
			for l := range arrived {
				path, given, _ := strings.Cut(l, "\t")
				if path != inv.path {
					continue
				}
				if inv.flag == "" || strings.Contains(","+given+",", ","+inv.flag+",") {
					found = true
				}
			}
			if !found {
				missing = append(missing, inv.String())
			}
		}
		sort.Strings(missing)
		if len(missing) != 0 {
			t.Fatalf("annotated invocations never reached the apply path on a terminal (the walk is vacuous for them): %v", missing)
		}
	})

	t.Run("exempting any one invocation fails", func(t *testing.T) {
		var trace []string
		for _, r := range runs {
			trace = append(trace, r.trace...)
		}
		if len(trace) == 0 {
			t.Fatal("no traces from the behavioural walk")
		}
		for _, inv := range invs {
			if inv.path == cellopOneYes {
				continue
			}
			m := buildRoot()
			c := commandAt(m, inv.path)
			if inv.flag == "" {
				delete(c.Annotations, stateChanging)
			} else {
				delete(declaredFlag(c, inv.flag).Annotations, stateChanging)
			}
			// A trace from the unmodified tree is evidence only if the same
			// invocations would still be exercised after removing the annotation.
			mt, mg := consentWalk(m)
			if !slices.Equal(terminal, mt) || !slices.Equal(gated, mg) {
				t.Errorf("exempting %s changed the consent walk", inv)
			}
			if len(applyTraceViolations(m, trace)) == 0 {
				t.Errorf("exempting %s is not caught by the behavioural arm", inv)
			}
		}
	})
}

// A desk session (ASSAY_CELL, DESK_LOOP, DESK_SESSION) must not apply even on a terminal (spec/cell-op-v1.md).
// regression: #2890, #10159
func TestApplyRefusesDeskSession(t *testing.T) {
	root := buildRoot()
	type arm struct {
		inv    cellopInvocation
		marker string
	}
	var arms []arm
	_, gated := consentWalk(root)
	for _, inv := range gated {
		for _, m := range cellop.DeskSessionMarkers {
			arms = append(arms, arm{inv, m})
		}
	}
	if len(arms) == 0 {
		t.Fatal("no state-changing invocations")
	}
	var mu sync.Mutex
	var fails []string
	parallel(arms, 8, func(a arm) {
		w := newCellopWorld(t)
		args := cellopArgs(t, w, root, a.inv)
		r := runCellctl(t, w, ttyBoth, w.env("DRY_RUN=1", a.marker+"=fixture"), func(string) string { return "not-the-code" }, args...)
		if r.code != 5 || !strings.Contains(r.out, cellop.ReasonDeskSession) || len(w.traced(t)) != 0 || len(w.effects(t)) != 0 {
			mu.Lock()
			fails = append(fails, fmt.Sprintf("%v with %s set on a terminal: exit %d, trace %v, effects %v\n%s", args, a.marker, r.code, w.traced(t), w.effects(t), r.out))
			mu.Unlock()
		}
	})
	for _, f := range fails {
		t.Error(f)
	}
}

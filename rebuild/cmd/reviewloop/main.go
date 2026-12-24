// reviewloop turns a board sweep into the review desk's next steps. It only prints: it starts nothing and asks no forge.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	rf "github.com/medici-finance/assay/rebuild/internal/reviewflow"
)

func main() {
	kit.Main(kit.Command{Name: "reviewloop", Usage: usage, NoGuard: true, Report: kit.PrintError, Run: run})
}

func run(args []string) error {
	if os.Getenv("DESK_LOOP") == "" {
		_ = os.Setenv("DESK_LOOP", "review-desk")
	}
	if err := kit.Guard(); err != nil {
		return err
	}
	kit.WarnIfUnpinned(os.Stderr)
	if args[0] != "plan" {
		fmt.Fprintf(os.Stderr, "reviewloop: unknown subcommand %q\n\n%s\n", args[0], usage)
		return kit.Exit(kit.ExitRefused)
	}
	return plan(args[1:])
}

func plan(args []string) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	snapshot := fs.String("snapshot", "", "")
	selection := fs.String("selection", "", "")
	actions := fs.String("actions", "", "")
	prs := fs.String("prs", "", "")
	records := fs.String("records", "", "")
	at := fs.String("now", "", "")
	fs.Bool("dry-run", false, "")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("reviewloop plan: bad flags: " + err.Error())
	}
	given := func(s string) bool { return strings.TrimSpace(s) != "" }
	now := time.Now().UTC()
	if given(*at) {
		t, err := time.Parse(time.RFC3339, *at)
		if err != nil {
			return kit.Refused("reviewloop plan: --now is not RFC3339: " + err.Error())
		}
		now = t
	}
	switch {
	case *snapshot != "" && (*actions != "" || *prs != "" || *records != "" || !given(*at)):
		return kit.Refused("reviewloop plan: --snapshot requires explicit --now and excludes legacy inputs")
	case *snapshot != "":
		return planSnapshot(*snapshot, *selection, now)
	case *selection != "":
		return kit.Refused("reviewloop plan: --selection requires --snapshot")
	case !given(*actions):
		return kit.Refused("reviewloop plan: --actions is required. This tool refuses to run against no board at all: " +
			"a reactor with no sweep is BLIND, and blind is not idle (#79).")
	}
	actionsJSON, err := readInput(*actions)
	if err != nil {
		return kit.Unverifiable("reviewloop plan: cannot read the actions payload", err)
	}
	var prsJSON []byte
	if given(*prs) {
		if prsJSON, err = readInput(*prs); err != nil {
			return kit.Unverifiable("reviewloop plan: cannot read the prs payload", err)
		}
	}
	board, err := rf.ReadBoard(actionsJSON, prsJSON)
	if in := (*rf.InputError)(nil); errors.As(err, &in) {
		return kit.Unverifiable(in.Detail, in.Cause)
	}
	if _, err := fmt.Println("reviewloop plan — board-reactor for review-desk (archetype B; NOT a drain)"); err != nil {
		return kit.Unverifiable("reviewloop plan: cannot write the plan", err)
	}
	showBoard(board)
	if given(*records) {
		recordsJSON, err := readInput(*records)
		if err != nil {
			return kit.Unverifiable("reviewloop plan: cannot read the records payload", err)
		}
		if err := showFindings(recordsJSON); err != nil {
			return err
		}
	}
	verdict := board.Idle(now)
	fmt.Printf("\nIDLE GATE (#79, in code — a model cannot declare all-clear): %s\n", verdict)
	for _, r := range verdict.BlindReasons {
		fmt.Printf("  blind: %s\n", r)
	}
	fmt.Printf("\nBOARD SURFACES THIS REACTOR DOES NOT READ (%d) — stated every run, never inferred from silence:\n", len(unreadSurfaces))
	for _, s := range unreadSurfaces {
		fmt.Printf("  - %s\n      => %s\n", s.name, s.consequence)
	}
	fmt.Printf("\nSTOP POINT: cutover of the standing review window onto this driver is gate: human — BLOCKED-ON-HUMAN.\n")
	if verdict.State == rf.IdleCouldNotCheck {
		return kit.Unverifiable("reviewloop: the idle gate is COULD-NOT-CHECK — "+strings.Join(verdict.BlindReasons, "; "), nil)
	}
	return nil
}

func readInput(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(path)
}

func showBoard(b *rf.Board) {
	fmt.Printf("swept %s · %d row(s) · action table watches %d ACTION(s)\n", b.AsOf.Format(time.RFC3339), len(b.Rows), len(rf.KnownActions()))
	if b.Scope != nil {
		fmt.Printf("scope: %d repo(s) — %s\n", b.Scope.Count, b.Scope.Source)
	}
	fmt.Printf("\nROWS (every row, including the waiting states — a row is never dropped for having no verb):\n")
	var unresolved []string
	for _, r := range b.Rows {
		fmt.Printf("%-10s %-24s %-9s head=%-12s score=%-4d %s\n", r.ID(), r.Action, r.Rule.Disposition, rf.Short(r.Head), r.Score, r.Rule.Why)
		if r.Head == rf.HeadUnresolved {
			unresolved = append(unresolved, r.ID())
		}
	}
	depth := b.Depths()
	fmt.Printf("\ndispositions: %d DISPATCH · %d FLIP-VERB · %d SURFACE · %d WAIT · %d NO-OP\n", depth[rf.DispositionDispatch],
		depth[rf.DispositionFlip], depth[rf.DispositionSurface], depth[rf.DispositionWait], depth[rf.DispositionNoOp])
	if len(unresolved) > 0 {
		fmt.Printf("\nHEAD UNRESOLVED for %d row(s): %s\n"+
			"  => `deskboard actions` carries no head SHA; supply --prs so outward verbs can be keyed and de-duplicated.\n",
			len(unresolved), strings.Join(unresolved, ", "))
	}
	fmt.Printf("\nOUTWARD VERBS, coalesced on (repo, pr, head, verb):\n")
	verbs := b.Verbs()
	if len(verbs) == 0 {
		fmt.Printf("  (none — no row on this board carries an outward verb)\n")
	}
	for _, v := range verbs {
		state, why := "emit", ""
		if v.Suppressed {
			state, why = "SUPPRESSED", "      => "+v.Why+"\n"
		}
		fmt.Printf("  %-10s %s  (deltas coalesced: %d)\n%s", state, v.Key, v.Observations, why)
	}
	fmt.Printf("  the desk NEVER merges: `ready` flips a MERGE-NOW draft to ready under deskpost's existing gates; the merge stays the human's.\n")
}

type selectionRequest struct {
	Policy            rf.SelectionPolicy
	ObservationPolicy string
	Scope             []rf.Repository
	Oldest            time.Time
	Capacity          *int
}

func planSnapshot(path, selection string, now time.Time) error {
	var req selectionRequest
	d := json.NewDecoder(strings.NewReader(selection))
	d.DisallowUnknownFields()
	if err := d.Decode(&req); err != nil {
		return kit.Refused("reviewloop plan: --selection requires a complete JSON invocation: " + err.Error())
	}
	var extra any
	if d.Decode(&extra) != io.EOF || req.Capacity == nil || len(req.Scope) == 0 {
		return kit.Refused("reviewloop plan: selection requires capacity, scope and one JSON object")
	}
	raw, err := readInput(path)
	if err != nil {
		return kit.Unverifiable("reviewloop plan: cannot read snapshot", err)
	}
	seen, err := rf.DecodeObservation(raw)
	if err != nil {
		return kit.Unverifiable("reviewloop plan: invalid snapshot", err)
	}
	if !reflect.DeepEqual(req.Scope, seen.Inputs.Requested) {
		return kit.Unverifiable("reviewloop plan: access scope changed; refresh observation", nil)
	}
	p, err := rf.PlanCandidates(seen, rf.ObservationPolicy{Now: now, Oldest: req.Oldest, Policy: req.ObservationPolicy}, req.Policy, *req.Capacity)
	if err != nil {
		return kit.Unverifiable("reviewloop plan: snapshot cannot support selection; refresh or hold", err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(p); err != nil {
		return kit.Unverifiable("reviewloop plan: cannot write plan", err)
	}
	if p.Idle.State == rf.IdleCouldNotCheck {
		return kit.Unverifiable("reviewloop plan: "+p.Idle.String(), nil)
	}
	return nil
}

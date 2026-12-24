package board

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// `reconcile` compares each brief's row with what its records say, and may write a delivered row to implemented.

const (
	modeReconcile = "reconcile"
	outsideScope  = "outside trailer-writer scope (only todo/in-progress rows requested); use read-only reconcile for a full audit"
	doneUnread    = "verified over a backfill branch/body match, but the App approval is read only over a trailer-merged PR, so done was not decided"
)

// reconcileResult is the answer with --json.
type reconcileResult struct {
	Repo        string          `json:"repo"`
	LookedAt    bool            `json:"lookedAt"`
	Reason      string          `json:"reason"`
	Briefs      []lifecycleCell `json:"briefs"`
	Applied     []appliedRow    `json:"applied,omitempty"`
	WouldApply  *[]appliedRow   `json:"wouldApply,omitempty"`
	WouldRefuse string          `json:"wouldRefuse,omitempty"`
	Held        []keptRow       `json:"held,omitempty"`
	Unread      []string        `json:"unread,omitempty"`
}

type reconciler struct {
	root, repo, tokenFile                              string
	json, offline, backfill, report, apply, regenerate bool
	stdout, stderr                                     io.Writer

	v       *View
	onBoard bool
	in      lifecycleInput
	pulls   []listedPull // as listed, with the ones that name no brief
	judge   *classifier  // nil when the forge was not asked
	hands   map[string]map[string]handSaid
	reconcileResult
}

func Reconcile(args []string, stdout, stderr io.Writer) int {
	r := &reconciler{stdout: stdout, stderr: stderr, hands: map[string]map[string]handSaid{}}
	fs := verbFlags("reconcile", stderr)
	approvals := fs.Bool("acceptance-forge", false, forgeFlagHelp)
	fs.Usage = func() {}
	fs.StringVar(&r.root, "root", ".", "")
	fs.StringVar(&r.repo, "repo", "", "")
	fs.StringVar(&r.tokenFile, "token-file", "", "")
	fs.BoolVar(&r.json, "json", false, "")
	fs.BoolVar(&r.offline, "offline", false, "")
	fs.BoolVar(&r.backfill, "backfill", false, "")
	fs.BoolVar(&r.report, "report", false, "")
	fs.BoolVar(&r.apply, "apply", false, "")
	fs.BoolVar(&r.regenerate, "regenerate", false, "")
	switch err := fs.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		return 2
	case r.regenerate && !r.apply && !r.backfill:
		return r.stop("reconcile: --regenerate requires --apply or --backfill (it changes which rows the lint hold admits)")
	case r.report && !r.backfill:
		return r.stop("reconcile: --report requires --backfill (the report compares against the backfill-adjusted cells)")
	case r.backfill && NewView(r.root, nil, Options{}).hasNoGitDir():
		return r.stop("could-not-check: %s has no .git — --backfill reads the hand-said history from git log", r.root)
	}
	cfg := LoadConfig(inCI())
	above, onBoard := boardAbove(r.root)
	if r.onBoard = onBoard; !onBoard {
		above = r.root
	}
	r.v = NewView(above, cfg, Options{Mode: modeReconcile, Approvals: *approvals})
	defer r.v.git.close()
	if onBoard {
		if err := r.v.load(); err != nil {
			return r.stop("could-not-check: %v", err)
		}
		r.in.briefs = r.v.foldBriefs()
	}
	return r.run()
}

func (r *reconciler) stop(format string, a ...any) int {
	r.say(format, a...)
	return 2
}

func (r *reconciler) say(format string, a ...any) { fmt.Fprintf(r.stderr, format+"\n", a...) }

func (r *reconciler) run() int {
	scope := r.openRows()
	if err := r.ask(scope); err != nil {
		return r.stop("could-not-check: %v", err)
	}
	r.Repo, r.LookedAt, r.Reason, r.Briefs = r.repo, r.in.lookedAt, r.in.reason, r.in.derive()
	if scope != nil && r.LookedAt {
		for i, c := range r.Briefs {
			if !scope[canonicalKey(c.ID)] {
				r.Briefs[i] = lifecycleCell{ID: c.ID, Version: c.Version}.because(cellUnknown, sourceNone, outsideScope)
			}
		}
	}
	unlisted := ""
	if r.backfill {
		if r.judge != nil && !r.in.lookedAt {
			unlisted = r.in.reason
			r.say("reconcile --backfill: could-not-check the raw pull list: %s", unlisted)
		}
		for _, m := range r.backfillCells() {
			r.say("reconcile --backfill: %s", m)
			r.Unread = append(r.Unread, m)
		}
	}
	refusal := ""
	switch {
	case unlisted != "":
		refusal = "the raw pull list could not be read (" + unlisted + ")"
	case !r.in.lookedAt:
		refusal = r.in.reason
	case len(r.Unread) > 0:
		refusal = fmt.Sprintf("%d fold read(s) failed (see `unread`)", len(r.Unread))
	}
	if r.apply && refusal != "" {
		r.say("reconcile --apply: could-not-check — %s; nothing written", refusal)
		return 3
	}
	if err := r.write(refusal); err != nil {
		return r.stop("reconcile --%s: %v", map[bool]string{true: "apply", false: "backfill"}[r.apply], err)
	}
	if scope != nil && r.LookedAt {
		r.Reason = "trailer-writer scope: only todo/in-progress rows requested; other rows are unknown, not audited"
	}
	if r.report {
		if err := r.writeDrift(); err != nil {
			return r.stop("reconcile --report: writing drift report: %v", err)
		}
	}
	if !r.json {
		r.print()
		return 0
	}
	enc := json.NewEncoder(r.stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r.reconcileResult); err != nil {
		return r.stop("reconcile: encoding JSON: %v", err)
	}
	return 0
}

// openRows are the rows a plain --apply may write, nil for every other run.
func (r *reconciler) openRows() map[string]bool {
	if !r.apply || r.backfill {
		return nil
	}
	open := map[string]bool{}
	for _, s := range r.v.streams {
		for _, b := range s.Briefs {
			if openStatus(b.Status) {
				open[canonicalKey(s.Name+"/"+b.Num)] = true
			}
		}
	}
	return open
}

// forgeFor is where the pull requests are read: where the reviewer reviews.
func (v *View) forgeFor(tokenFile string) (forge pullForge, token string, err error) {
	if v.cfg.reviewerForge() == "gitlab" {
		return gitlabPulls{}, "", nil
	}
	if token, err = readToken(tokenFile); err != nil {
		return nil, "", err
	}
	return newRest(token), token, nil
}

func readToken(file string) (string, error) {
	if file == "" {
		return strings.TrimSpace(os.Getenv("GITHUB_TOKEN")), nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("reading --token-file %s: %w", file, err)
	}
	return strings.TrimSpace(string(raw)), nil
}

func (r *reconciler) ask(scope map[string]bool) error {
	switch {
	case r.offline:
		r.in.reason = "offline (--offline) — the PR fetch was not attempted"
		return nil
	case r.repo == "":
		r.in.reason = "no --repo given and not --offline — nothing to dereference PR-derived cells against"
		return nil
	}
	forge, token, err := r.v.forgeFor(r.tokenFile)
	if err != nil {
		return err
	}
	r.judge = r.v.newClassifier(forge, r.repo, token, r.stderr)
	if r.pulls, err = forge.pulls(r.repo); err != nil {
		r.in.reason = err.Error()
	} else {
		r.in.lookedAt = true
		r.in.pulls = slices.DeleteFunc(namingPulls(r.pulls), func(p namingPull) bool { return scope != nil && !scope[canonicalKey(p.brief)] })
	}
	r.Unread = r.v.lifecycle(&r.in, r.judge, token, r.onBoard)
	return nil
}

// Without a trailer: what a branch or a text says, and what hands wrote before the table was generated.

// unwitnessed is whether no pull request names the brief: with no run either, or with a run that passed.
func (r *reconciler) unwitnessed(c lifecycleCell) (plain, passed bool) {
	if c.Cell == cellTodo && c.Source == sourcePull {
		return true, false
	}
	if _, ran := r.in.runs[c.ID]; !ran || c.Cell != cellUnknown || c.Source != sourceRun || c.MergedPR != "" {
		return false, false
	}
	named := slices.ContainsFunc(r.in.pulls, func(p namingPull) bool { return p.state != pullClosed && canonicalKey(p.brief) == canonicalKey(c.ID) })
	return false, !named
}

func (r *reconciler) backfillCells() (unread []string) {
	if r.in.lookedAt {
		var briefs [][2]string
		for _, c := range r.Briefs {
			plain, passed := r.unwitnessed(c)
			if stream, num, ok := briefKey(c.ID); ok && (plain || passed) {
				briefs = append(briefs, [2]string{stream, num})
			}
		}
		r.judge.prefetchMentioned(r.pulls, briefs)
	}
	for i, c := range r.Briefs {
		plain, passed := r.unwitnessed(c)
		stream, num, ok := briefKey(c.ID)
		if !ok || !plain && !passed {
			continue
		}
		if r.in.lookedAt {
			p, err := r.judge.mentioned(r.pulls, stream, num)
			if err != nil {
				unread = append(unread, err.Error())
				continue
			}
			if p != nil {
				r.Briefs[i] = r.mentionedCell(c, p, passed)
				continue
			}
		}
		if hand, found := r.handSaid(stream, num); found && plain && settledByHand(hand.state) {
			c = c.because(cellUnknown, sourceBackfill, fmt.Sprintf("no witness — hand-asserted %s at %s", hand.state, short7(hand.sha)))
			c.Witness = "no PR carries a trailer; last hand edit " + short7(hand.sha)
			r.Briefs[i] = c
		}
	}
	return unread
}

func settledByHand(state string) bool { return in(state, "implemented", "verified", "done") }

func (r *reconciler) mentionedCell(c lifecycleCell, p *listedPull, passed bool) lifecycleCell {
	c = c.because(cellImplemented, sourceBackfill, "")
	c.Witness = fmt.Sprintf("PR #%d (merged %s) — backfill: branch/body match, no trailer", p.Number, short7(p.Merge))
	if !passed {
		return c
	}
	c.MergedPR = c.Witness
	at := slices.IndexFunc(r.in.briefs, func(b foldedBrief) bool { return b.id == c.ID })
	if c = r.in.verified(r.in.briefs[at], c); c.Cell == cellVerified && r.in.briefs[at].gate == "model" {
		c.Cell, c.Reason = cellUnknown, doneUnread
	}
	return c
}

type handSaid struct{ state, sha string }

// handSaid is the last status hands wrote for a brief before its table was generated.
func (r *reconciler) handSaid(stream, num string) (handSaid, bool) {
	rows, read := r.hands[stream]
	if !read {
		rows = map[string]handSaid{}
		r.hands[stream] = rows
		at := NewView(r.root, r.v.cfg, Options{})
		defer at.git.close()
		rel := "docs/streams/" + stream + "/README.md"
		commits, _ := at.commitsOf(rel)
		for _, c := range commits {
			raw, err := at.git.show(c.sha, rel)
			if err != nil {
				continue
			}
			if strings.Contains(string(raw), tableBegin) {
				break
			}
			_, briefs, _ := boardThen(raw, stream)
			for _, b := range briefs {
				rows[b.Num] = handSaid{b.Status, c.sha}
			}
		}
	}
	said, found := rows[num]
	return said, found
}

func (r *reconciler) writeDrift() error {
	type row struct{ id, line string }
	var rows []row
	for _, c := range r.Briefs {
		stream, num, ok := briefKey(c.ID)
		said, found := r.handSaid(stream, num)
		if !ok || !found || said.state == c.Cell {
			continue
		}
		derived := c.Cell
		if c.Cell == cellUnknown && c.Source == sourceBackfill {
			derived = fmt.Sprintf("unknown (%s)", c.Reason)
		}
		cell := strings.NewReplacer("|", "\\|")
		witness := cmp.Or(c.Witness, "no PR carries a trailer; last hand edit "+short7(said.sha))
		rows = append(rows, row{c.ID, fmt.Sprintf("| %s | %s | %s | %s |\n", c.ID, said.state, cell.Replace(derived), cell.Replace(witness))})
	}
	slices.SortStableFunc(rows, func(a, b row) int { return strings.Compare(a.id, b.id) })
	now := time.Now().UTC()
	var b strings.Builder
	fmt.Fprintf(&b, `# Board drift report — %s

Generated %s by `+"`statusgen reconcile --backfill --report`"+`. Every row below is a
brief whose last hand-edited stream README (before its table became generated)
disagrees with what this run derives from PR history. A row is resolved by
linking the PR — add the `+"`Brief:`"+` trailer to its (already-merged) body, which
the next reconcile reads — or by accepting the demotion; never by hand-editing
the generated table.

| Brief | Hand-said | Derived | Witness |
|---|---|---|---|
`, r.repo, now.Format(time.RFC3339))
	for _, l := range rows {
		b.WriteString(l.line)
	}
	if len(rows) == 0 {
		b.WriteString("| _none_ | — | — | every hand-said cell with pre-generation history agrees with the derived cell |\n")
	}
	rel := "docs/streams/board-drift-" + now.Format(time.DateOnly) + ".md"
	at := NewView(r.root, r.v.cfg, Options{})
	if err := at.replace(rel, []byte(b.String())); err != nil {
		return err
	}
	r.say("reconcile --report: wrote %s (%d drift row(s))", filepath.Join(r.root, rel), len(rows))
	return nil
}

// print shows the result as text.
func (r *reconciler) print() {
	out := func(format string, a ...any) { fmt.Fprintf(r.stdout, format+"\n", a...) }
	if !r.LookedAt {
		out("reconcile: could-not-check — %s", r.Reason)
	} else {
		out("reconcile: %s (%d brief(s))", r.Repo, len(r.Briefs))
		if r.Reason != "" {
			out("reconcile: %s", r.Reason)
		}
	}
	for _, c := range r.Briefs {
		detail := cmp.Or(c.Witness, c.Reason)
		if c.Witness != "" && c.Cell == cellUnknown && c.Reason != "" {
			detail = c.Reason + " — " + c.Witness
		}
		out("  %-40s %-12s %s", c.ID, c.Cell, detail)
	}
	label := "reconcile --backfill (read-only)"
	if r.report {
		label = "reconcile --backfill (no stream README written; --report wrote the drift report)"
	}
	if r.WouldRefuse != "" {
		out("%s: --apply would refuse — %s; it would write nothing", label, r.WouldRefuse)
	}
	regions := func(a appliedRow, verb string) {
		for _, g := range a.Generated {
			out("      %s: %s (drive-snapshot region, `statusgen --drive-snapshot %s`)", verb, g.Path, g.Drive)
		}
	}
	if r.WouldApply != nil && len(*r.WouldApply) > 0 {
		out("%s: --apply would write %d row(s)", label, len(*r.WouldApply))
		for _, a := range *r.WouldApply {
			out("  %-40s %s -> %s   %s", a.ID, a.From, a.To, a.Path)
			regions(a, "would regenerate")
		}
	}
	if len(r.Applied) > 0 {
		out("reconcile --apply: wrote %d row(s)", len(r.Applied))
		for _, a := range r.Applied {
			out("  %-40s %s -> %s   %s   [%s]", a.ID, a.From, a.To, a.Path, a.Witness)
			regions(a, "regenerated")
		}
	}
	if len(r.Held) > 0 {
		if r.apply {
			out("reconcile --apply: held %d row(s) — writing them would add a lint PROBLEM; not written", len(r.Held))
		} else {
			out("%s: --apply would hold %d row(s) — writing them would add a lint PROBLEM", label, len(r.Held))
		}
		for _, h := range r.Held {
			out("  %-40s %s -> %s   [%s]", h.ID, h.From, h.To, h.Witness)
			for _, p := range h.Problems {
				out("      would add: %s", p)
			}
		}
	}
}

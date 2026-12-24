package board

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// How much of the work runs without a person: who opened the merged pull requests, what gated them, and what the operator's own day
// file says of dispatches and tokens. The ladder puts one step on the same four measures.

const (
	gateListLimit = 500
	gateBatch     = 20
	gateDeadline  = 2 * time.Minute

	noValue   = "unmeasured"
	noMerged  = "no-merged-prs"
	noDayFile = "no-opmetrics-dayfile"
)

// gauge is one measure: a share in percent, or why there is none.
type gauge struct {
	share          float64
	reason, detail string
}

func (g gauge) known() bool { return g.reason == "" }

type authorship struct {
	Loop      int `json:"loop_initiated"`
	Ambiguous int `json:"ambiguous"`
	Human     int `json:"human"`
	Total     int `json:"total"`
}

type dayFile struct {
	date     string
	Schema   string `json:"schema"`
	Dispatch *struct {
		Loop     *int `json:"loop_initiated"`
		Operator *int `json:"operator_initiated"`
	} `json:"dispatch"`
	Tokens *struct {
		Subagent   *int `json:"subagent_tokens"`
		Merged     *int `json:"merged_prs"`
		Noop       *int `json:"noop_dispatches"`
		Dispatches *int `json:"total_dispatches"`
	} `json:"token_efficiency"`
}

type gauges struct {
	w                             window
	authors                       authorship
	loop, gated, dispatch, tokens gauge
	tokenText                     string // the token figures there are
}

func share(part, whole int) float64 { return float64(part) / float64(whole) * 100 }

func isAssayApp(login string) bool {
	l := strings.ToLower(strings.TrimSuffix(login, "[bot]"))
	return strings.HasPrefix(l, "assay-") && strings.HasSuffix(l, "-app")
}

func (v *View) gauges(since string) (g gauges, err error) {
	g.w = window{since: v.now.AddDate(0, 0, -28), until: v.now}
	if since != "" {
		if g.w.since, err = time.Parse(time.DateOnly, since); err != nil {
			return g, fmt.Errorf("--since must be YYYY-MM-DD: %w", err)
		}
	}
	if g.w.since.After(g.w.until) {
		return g, fmt.Errorf("--since is in the future")
	}
	return v.measured(g.w), nil
}

func (v *View) measured(w window) gauges {
	g := gauges{w: w}
	g.authorGauge(v)
	g.gateGauge(v)
	g.dayGauges(v.dayFile(w.until))
	return g
}

type mergedPull struct {
	Number   int       `json:"number"`
	MergedAt time.Time `json:"mergedAt"`
	Author   struct {
		Login string `json:"login"`
		Bot   bool   `json:"is_bot"`
	} `json:"author"`
}

func (w window) holds(t time.Time) bool {
	return !t.IsZero() && !t.Before(w.since) && !t.After(w.until)
}

func (g *gauges) authorGauge(v *View) {
	var pulls []mergedPull
	out, err := gh("pr", "list", "--state", "merged", "--limit", "500", "--json", "number,mergedAt,author").Output()
	if err != nil || json.Unmarshal(out, &pulls) != nil {
		g.loop = gauge{reason: "gh-unreadable", detail: "gh merged-PR authorship could not be read (offline / unauthenticated)"}
		return
	}
	a := &g.authors
	for _, p := range pulls {
		if !g.w.holds(p.MergedAt) {
			continue
		}
		a.Total++
		switch login := strings.ToLower(strings.TrimSuffix(p.Author.Login, "[bot]")); {
		case isAssayApp(p.Author.Login) || p.Author.Bot:
			a.Loop++
		case v.cfg.humanAccount(login):
			a.Human++
		default:
			a.Ambiguous++
		}
	}
	if a.Total == 0 {
		g.loop = gauge{reason: noMerged, detail: "no merged PRs in the window to bucket by authorship"}
		return
	}
	g.loop = gauge{share: share(a.Loop, a.Total), detail: fmt.Sprintf("loop=%d, human=%d, ambiguous=%d (shared/unattributed account — NOT folded into either side), total=%d merged PR(s)", a.Loop, a.Human, a.Ambiguous, a.Total)}
}

func (c *Config) humanAccount(login string) bool {
	for _, l := range c.HumanLogins {
		if l = lower(l); l != "" && l == login {
			return true
		}
	}
	return false
}

// Any check whose name holds one of these is a gate a program decides.
var codeGates = words("lint gate test vet build upgrade-check leak-sweep leaksweep check- -check consumers go-test")

func codeGated(checks []string) bool {
	more := strings.FieldsFunc(strings.ToLower(os.Getenv("ASSAY_DETERMINISTIC_GATE_PATTERNS")), func(r rune) bool { return strings.ContainsRune(", \t\n\r", r) })
	return slices.ContainsFunc(checks, func(name string) bool {
		name = strings.ToLower(name)
		for p := range codeGates {
			if strings.Contains(name, p) {
				return true
			}
		}
		return slices.ContainsFunc(more, func(p string) bool { return strings.TrimSpace(p) != "" && strings.Contains(name, strings.TrimSpace(p)) })
	})
}

func (w window) search() string {
	from, to := w.since.UTC().Truncate(time.Second), w.until.UTC().Truncate(time.Second)
	if to.Before(w.until.UTC()) {
		to = to.Add(time.Second)
	}
	return "merged:" + from.Format(time.RFC3339) + ".." + to.Format(time.RFC3339)
}

func (g *gauges) gateGauge(v *View) {
	pulls, cause := v.gatedPulls(g.w)
	fail := func(format string, a ...any) { g.gated = gauge{reason: cause, detail: fmt.Sprintf(format, a...)} }
	switch cause {
	case "":
	case "listing-cap":
		fail("the merged-PR listing for %s..%s returned its full %d-row cap, so the window cannot be proven complete and is not classified; narrow the window with --since", day(g.w.since), day(g.w.until), gateListLimit)
		return
	case "deadline":
		fail("the merged-PR status-check rollups (gh reads of %d in-window PRs each) were not all read inside the %s deadline; narrow the window with --since", gateBatch, gateDeadline)
		return
	case "gh-failed":
		fail("a gh command failed before the deadline (offline / unauthenticated / API error)")
		return
	default:
		fail("gh output did not have the expected shape (invalid JSON, a null listing, a missing PR, head commit or statusCheckRollup field, a context page without its cursor, or a non-positive PR number)")
		return
	}
	if len(pulls) == 0 {
		cause = noMerged
		fail("no merged PRs in the window to classify by gate path")
		return
	}
	n := 0
	for _, checks := range pulls {
		if codeGated(checks) {
			n++
		}
	}
	g.gated = gauge{share: share(n, len(pulls)), detail: fmt.Sprintf("%d/%d merged PR(s) had >=1 code gate at head; %d relied on model-judgment gates only (reviewer-App verdicts). The split is shown, not collapsed.", n, len(pulls), len(pulls)-n)}
}

const (
	checkNames = "pageInfo{hasNextPage endCursor} nodes{__typename ...on CheckRun{name} ...on StatusContext{context}}"
	checksPage = "query($owner:String!,$name:String!,$num:Int!,$after:String!){repository(owner:$owner,name:$name){" +
		"pullRequest(number:$num){commits(last:1){nodes{commit{statusCheckRollup{contexts(first:100,after:$after){" + checkNames + "}}}}}}}}"
)

type checkedPull struct {
	Commits struct {
		Nodes []struct {
			Commit struct {
				Checks json.RawMessage `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
}

// checks are the names on the pull request's head and the cursor of the next page. A head with no checks at all is null; a page must not be.
func (p *checkedPull) checks(paged bool) (names []string, next string, ok bool) {
	if p == nil || len(p.Commits.Nodes) != 1 {
		return nil, "", false
	}
	var rollup *struct {
		Contexts *struct {
			PageInfo *struct {
				More   bool   `json:"hasNextPage"`
				Cursor string `json:"endCursor"`
			} `json:"pageInfo"`
			Nodes []struct {
				Name    string `json:"name"`
				Context string `json:"context"`
			} `json:"nodes"`
		} `json:"contexts"`
	}
	raw := p.Commits.Nodes[0].Commit.Checks
	if len(raw) == 0 || json.Unmarshal(raw, &rollup) != nil {
		return nil, "", false
	}
	if rollup == nil {
		return nil, "", !paged || string(raw) != "null"
	}
	if rollup.Contexts == nil || rollup.Contexts.PageInfo == nil {
		return nil, "", false
	}
	if page := rollup.Contexts.PageInfo; page.More {
		if next = page.Cursor; next == "" {
			return nil, "", false
		}
	}
	for _, c := range rollup.Contexts.Nodes {
		names = append(names, filled([]string{c.Name, c.Context})...)
	}
	return names, next, true
}

// gatedPulls lists the checks of each pull request merged in the window, or names what kept it from being complete.
func (v *View) gatedPulls(w window) (pulls [][]string, cause string) {
	ctx, cancel := context.WithTimeout(context.Background(), gateDeadline)
	defer cancel()
	run := func(into any, args ...string) (cause string) {
		cmd := gh(args...)
		timed := exec.CommandContext(ctx, cmd.Path, cmd.Args[1:]...)
		timed.Env, timed.Err, timed.Dir = cmd.Env, cmd.Err, v.root
		out, err := timed.Output()
		switch {
		case err != nil && ctx.Err() != nil:
			return "deadline"
		case err != nil:
			return "gh-failed"
		case json.Unmarshal(out, into) != nil:
			return "malformed"
		}
		return ""
	}
	var listed []mergedPull
	if cause = run(&listed, "pr", "list", "--state", "merged", "--search", w.search(), "--limit", strconv.Itoa(gateListLimit), "--json", "number,mergedAt"); cause != "" {
		return nil, cause
	}
	if listed == nil {
		return nil, "malformed"
	}
	if len(listed) >= gateListLimit {
		return nil, "listing-cap"
	}
	var numbers []int
	for _, p := range listed {
		if w.holds(p.MergedAt) {
			if p.Number <= 0 {
				return nil, "malformed"
			}
			if !slices.Contains(numbers, p.Number) {
				numbers = append(numbers, p.Number)
			}
		}
	}
	for batch := range slices.Chunk(numbers, gateBatch) {
		query := "query($owner:String!,$name:String!){repository(owner:$owner,name:$name){"
		for _, n := range batch {
			query += fmt.Sprintf("pr%d: pullRequest(number:%d){commits(last:1){nodes{commit{statusCheckRollup{contexts(first:100){%s}}}}}} ", n, n, checkNames)
		}
		var reply struct {
			Data *struct {
				Repository map[string]*checkedPull `json:"repository"`
			} `json:"data"`
			Errors []json.RawMessage `json:"errors"`
		}
		if cause = run(&reply, "api", "graphql", "-f", "query="+query+"}}", "-F", "owner={owner}", "-F", "name={repo}"); cause != "" {
			return nil, cause
		}
		if len(reply.Errors) > 0 {
			return nil, "gh-failed"
		}
		if reply.Data == nil {
			return nil, "malformed"
		}
		for _, n := range batch {
			names, next, ok := reply.Data.Repository["pr"+strconv.Itoa(n)].checks(false)
			if !ok {
				return nil, "malformed"
			}
			for next != "" && !codeGated(names) {
				var page struct {
					Data *struct {
						Repository *struct {
							Pull *checkedPull `json:"pullRequest"`
						} `json:"repository"`
					} `json:"data"`
					Errors []json.RawMessage `json:"errors"`
				}
				if cause = run(&page, "api", "graphql", "-f", "query="+checksPage, "-F", "owner={owner}", "-F", "name={repo}",
					"-F", "num="+strconv.Itoa(n), "-f", "after="+next); cause != "" {
					return nil, cause
				}
				if len(page.Errors) > 0 {
					return nil, "gh-failed"
				}
				if page.Data == nil || page.Data.Repository == nil {
					return nil, "malformed"
				}
				more, cursor, ok := page.Data.Repository.Pull.checks(true)
				if !ok || cursor == next {
					return nil, "malformed"
				}
				names, next = append(names, more...), cursor
			}
			pulls = append(pulls, names)
		}
	}
	return pulls, ""
}

const dailyReports = "docs/reports/daily"

// dayFile is the newest day file up to until that reads.
func (v *View) dayFile(until time.Time) *dayFile {
	entries, _ := os.ReadDir(v.path(dailyReports))
	for _, e := range slices.Backward(entries) {
		d, err := time.Parse(time.DateOnly, e.Name())
		if !e.IsDir() || err != nil || d.After(until) {
			continue
		}
		raw, err := os.ReadFile(v.path(dailyReports + "/" + e.Name() + "/opmetrics.json"))
		f := dayFile{date: e.Name()}
		if err == nil && json.Unmarshal(raw, &f) == nil {
			return &f
		}
	}
	return nil
}

func (g *gauges) dayGauges(f *dayFile) {
	if f == nil {
		g.dispatch = gauge{reason: noDayFile, detail: "no opmetrics day-file under docs/reports/daily/ (operator collector did not run — mm/40)"}
		g.tokens = gauge{reason: noDayFile, detail: "no opmetrics day-file under docs/reports/daily/ — dispatch/token records are machine-local (mm/40)"}
		return
	}
	if d := f.Dispatch; d == nil || d.Loop == nil || d.Operator == nil {
		g.dispatch = gauge{reason: "dayfile-no-dispatch-split", detail: fmt.Sprintf("opmetrics day-file (%s, schema %s) carries no routine/operator dispatch split", f.date, f.Schema)}
	} else if total := *d.Loop + *d.Operator; total == 0 {
		g.dispatch = gauge{reason: "dayfile-no-dispatches", detail: fmt.Sprintf("opmetrics day-file (%s) recorded 0 dispatches", f.date)}
	} else {
		g.dispatch = gauge{share: share(*d.Loop, total), detail: fmt.Sprintf("loop=%d, operator=%d, total=%d dispatch(es) (day-file %s)", *d.Loop, *d.Operator, total, f.date)}
	}
	t := f.Tokens
	if t == nil {
		g.tokens = gauge{reason: "dayfile-no-token-block", detail: fmt.Sprintf("opmetrics day-file (%s, schema %s) carries no token block", f.date, f.Schema)}
		return
	}
	g.tokens = gauge{reason: "dayfile-token-block-empty", detail: fmt.Sprintf("opmetrics day-file (%s) token block has neither a tokens/merged-PR nor a no-op-rate numerator+denominator", f.date)}
	var parts []string
	if t.Subagent != nil && t.Merged != nil && *t.Merged > 0 {
		parts = append(parts, fmt.Sprintf("%.0f subagent tokens/merged PR", float64(*t.Subagent)/float64(*t.Merged)))
	}
	if t.Noop != nil && t.Dispatches != nil && *t.Dispatches > 0 {
		g.tokens = gauge{share: share(*t.Noop, *t.Dispatches), detail: "from opmetrics day-file " + f.date}
		parts = append(parts, fmt.Sprintf("%.0f%% no-op dispatch rate", g.tokens.share))
	}
	g.tokenText = strings.Join(parts, "; ")
	if g.tokenText != "" {
		g.tokens.detail = "from opmetrics day-file " + f.date
	}
}

type autonomyAxis struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Measured bool   `json:"measured"`
	Value    string `json:"value"`
	Reason   string `json:"reason,omitempty"`
	Detail   string `json:"detail,omitempty"`
	Source   string `json:"source"`
}

// Autonomy prints the four measures.
func (v *View) Autonomy(since string) int {
	g, err := v.gauges(since)
	if err != nil {
		return failed(1, err)
	}
	axis := func(key, name string, x gauge, value, source string) autonomyAxis {
		if !x.known() && value == "" {
			return autonomyAxis{Key: key, Name: name, Value: noValue, Reason: x.reason, Detail: x.detail, Source: source}
		}
		return autonomyAxis{Key: key, Name: name, Measured: true, Value: value, Detail: x.detail, Source: source}
	}
	percent := func(x gauge, of string) string {
		if !x.known() {
			return ""
		}
		return fmt.Sprintf("%.0f%% %s", x.share, of)
	}
	rep := struct {
		Since     string         `json:"since"`
		Until     string         `json:"until"`
		Generated string         `json:"generated"`
		Note      string         `json:"note"`
		Buckets   authorship     `json:"ci_proxy_buckets"`
		Axes      []autonomyAxis `json:"axes"`
	}{g.w.since.Format(time.DateOnly), g.w.until.Format(time.DateOnly), stampUTC(v.now), "Autonomy / token / gate-share are DIAGNOSTIC, per-project, for " +
		"continuous improvement — never a target, an individual scorecard, or a cross-team comparison " +
		"(Goodhart's law: a measure that becomes a target ceases to be a good measure). Token budgets " +
		"stay at the WORKFLOW level, never per-person. An axis with no source reads 'unmeasured' — never zero.",
		g.authors, []autonomyAxis{
			axis("autonomy_ci_proxy", "Autonomy ratio (CI proxy: merged-PR authorship)", g.loop, percent(g.loop, "loop-initiated"),
				"gh pr list --state merged --json number,author,mergedAt (authorship buckets)"),
			axis("autonomy_dispatch", "Autonomy ratio (dispatch-level: routine vs operator)", g.dispatch, percent(g.dispatch, "loop-initiated"),
				"mm/40 opmetrics day-file — dispatch.loop_initiated / dispatch.operator_initiated"),
			axis("token_efficiency", "Token efficiency (subagent tokens/merged PR + no-op rate)", g.tokens, g.tokenText,
				"mm/40 opmetrics day-file — token_efficiency.{subagent_tokens,merged_prs,noop_dispatches,total_dispatches}"),
			axis("deterministic_gate_share", "Deterministic-gate share (code gate vs model-judgment-only)", g.gated, percent(g.gated, "deterministic-gated"),
				fmt.Sprintf("gh pr list --state merged --search %s --limit %d --json number,mergedAt; gh api graphql (head-commit statusCheckRollup contexts of the in-window PRs, %d per request)", g.w.search(), gateListLimit, gateBatch)),
		}}
	if v.JSON {
		return emitIndented(rep)
	}
	p := &page{}
	p.line("Autonomy / token / gate-share — %s … %s (step-3 adoption-ladder gauges)", rep.Since, rep.Until)
	p.para("%s", rep.Note)
	for _, a := range rep.Axes {
		why := ""
		if a.Reason != "" {
			why = "  [reason: " + a.Reason + "]"
		}
		p.line("%s\n  %s%s", a.Name, a.Value, why)
		if a.Detail != "" {
			p.line("      %s", a.Detail)
		}
		p.para("      source: %s", a.Source)
	}
	fmt.Print(p.String())
	return 0
}

type rung struct {
	Step     int    `json:"step"`
	Key      string `json:"key"`
	Name     string `json:"name"`
	Measured bool   `json:"measured"`
	Pass     bool   `json:"pass"`
	Detail   string `json:"detail,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

type ladder struct {
	Since      string   `json:"since"`
	Until      string   `json:"until"`
	Generated  string   `json:"generated"`
	Note       string   `json:"note"`
	Low        int      `json:"step_low"`
	High       int      `json:"step_high"`
	Exact      bool     `json:"exact"`
	Constraint string   `json:"constraint"`
	Axes       []string `json:"constraint_axes,omitempty"`
	Rungs      []rung   `json:"rungs"`
}

func (rep ladder) Step() string {
	if rep.Exact {
		return strconv.Itoa(rep.Low)
	}
	return fmt.Sprintf("%d–%d", rep.Low, rep.High)
}

// climb is the step the measures put the project on: a range when one that decides it is unmeasured.
func (v *View) climb(g gauges) ladder {
	step := func(n int, key, name string, x gauge, pass bool, what, bound string, limit float64) rung {
		if !x.known() {
			return rung{Step: n, Key: key, Name: name, Reason: x.reason}
		}
		return rung{Step: n, Key: key, Name: name, Measured: true, Pass: pass, Detail: fmt.Sprintf("%.0f%% %s (%s %.0f%%)", x.share, what, bound, limit)}
	}
	rep := ladder{Since: g.w.since.Format(time.DateOnly), Until: g.w.until.Format(time.DateOnly), Generated: stampUTC(v.now),
		Note: "Adoption-ladder position is DIAGNOSTIC, per-project, for steering by " +
			"intent — never a target, an individual scorecard, or a cross-team comparison (Goodhart's law). The " +
			"step is computed from BEHAVIOR (autonomy ratio, gate share, dispatch autonomy, token efficiency), " +
			"never from installed tooling. An axis with no source reads 'unmeasured' and widens the step to a " +
			"RANGE — never a false-precision single number, never a silent zero.",
		Rungs: []rung{
			step(1, "autonomy_ci_proxy", "autonomy ratio (CI proxy)", g.loop, g.loop.share >= 25, "loop-initiated", "threshold", 25),
			step(2, "deterministic_gate_share", "deterministic-gate share", g.gated, g.gated.share >= 50, "deterministic-gated", "threshold", 50),
			step(3, "autonomy_dispatch", "dispatch autonomy (mm/40 day-file)", g.dispatch, g.dispatch.share >= 60, "loop-initiated dispatches", "threshold", 60),
			step(4, "token_efficiency", "token efficiency (mm/40 day-file)", g.tokens, g.tokens.share <= 20, "no-op dispatch rate", "cap", 20),
		}}
	rep.settle()
	return rep
}

// Ladder prints the step.
func (v *View) Ladder(since string) int {
	g, err := v.gauges(since)
	if err != nil {
		return failed(1, err)
	}
	rep := v.climb(g)
	if v.JSON {
		return emitIndented(rep)
	}
	p := &page{}
	p.line("Adoption-ladder step: %s — %s", rep.Step(), rep.Constraint)
	if !rep.Exact {
		p.line("  (operator axes unmeasured today — position is a range, not a fabricated point value)")
	}
	p.line("  %s … %s", rep.Since, rep.Until)
	for _, r := range rep.Rungs {
		said := noValue + " [reason: " + r.Reason + "]"
		if r.Measured {
			said = "below threshold (" + r.Detail + ")"
			if r.Pass {
				said = "pass (" + r.Detail + ")"
			}
		}
		p.line("    step %d — %s: %s", r.Step, r.Name, said)
	}
	p.line("  %s", rep.Note)
	p.WriteString("  source: methodology-metrics/42 adoption-ladder — behavioral axes (autonomy ratio, gate share, dispatch autonomy, token efficiency); rungs 3–4 read the mm/40 opmetrics day-file (operator-machine-local; unmeasured in a public checkout)\n")
	fmt.Print(p.String())
	return 0
}

func (rep *ladder) settle() {
	at := func(stop func(r rung) bool) int {
		if i := slices.IndexFunc(rep.Rungs, stop); i >= 0 {
			return i
		}
		return len(rep.Rungs)
	}
	rep.Low = at(func(r rung) bool { return !r.Pass })
	rep.High = at(func(r rung) bool { return r.Measured && !r.Pass })
	rep.Exact = rep.Low == rep.High
	if rep.Exact && rep.Low == len(rep.Rungs) {
		rep.Constraint = fmt.Sprintf("at the top rung (%d) — every measured axis clears its threshold", rep.Low)
		return
	}
	if rep.Exact {
		held := rep.Rungs[rep.Low]
		rep.Constraint, rep.Axes = fmt.Sprintf("held at %d by: %s", rep.Low, held.Name), []string{held.Key}
		return
	}
	var names []string
	for _, r := range rep.Rungs[rep.Low:rep.High] {
		if !r.Measured {
			names, rep.Axes = append(names, r.Name), append(rep.Axes, r.Key)
		}
	}
	rep.Constraint = fmt.Sprintf("held at %d–%d by: %s unmeasured today", rep.Low, rep.High, strings.Join(names, ", "))
}

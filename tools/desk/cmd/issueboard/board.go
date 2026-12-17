package main

// board.go — the data model, GET-only gh fetchers, local placeholder/intake readers,
// the pure classify function, and the report renderers. Every gh call here is a READ
// (`issue list`, `issue view`) — no mutating verb, ever. The PATH-shim test
// (issueboard_test.go) proves this end to end by enumerating every recorded gh
// invocation, mirroring tools/desk/cmd/deskboard/board.go + deskboard_test.go.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	handoff "github.com/medici-finance/assay/deskcore/issueflow"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/issueflow"
	"github.com/medici-finance/assay/tools/desk/internal/topology"
)

// ---------------------------------------------------------------------------
// owned repos + excluded labels.
//
// Both used to be hand-synced copies of statusgen's scanRepos /
// scanExcludedLabels, kept equal by a comment asking you to. The comment did not
// work: `excludedLabels` here was MISSING `review-request`, which statusgen's set
// carries (#829) — so this board asked for a placeholder on exactly the class of
// issue the scanner deliberately excludes, and the divergence became its own
// issue, which is how every one of these copies ends.
//
// Neither is a copy now. The repo set reads the roster (deskkit.ScanRepos /
// ASSAY_SCAN_REPOS — the identical key statusgen reads); the label sets read
// `topology.yaml` through tools/desk/internal/topology, the same declared source
// statusgen derives its copy from. One declared source per fact, with the
// derivations diffed in CI by TestTopologyDriftRegistry (#276).
// ---------------------------------------------------------------------------

// ownedRepos is the intake SCAN scope: the owned-repo set the issue lane READS.
// It reads the roster (ASSAY_SCAN_REPOS, via deskkit.ScanRepos) rather than
// compiling in one organisation's slugs — the desk-side half of the owned-repo
// roster externalised out of source. statusgen's
// scanRepos reads the IDENTICAL key, so ONE roster value now feeds the board's read
// surface and the scanner's write surface both. That is what keeps them from
// drifting into the "clean front door while issues sit unmonitored" bug (#784) the
// two hand-synced compiled lists produced — a single source of truth, not two lists
// a comment begged you to keep equal. The single-source coupling is enforced by
// TestOwnedReposEqualsStatusgenScanRepos (ownedrepos_coupling_test.go): it checks
// that this reads deskkit.ScanRepos and that statusgen consumes the same env key.
//
// It is a DISTINCT set from deskkit.AllowedRepos() (the WRITE boundary,
// ASSAY_ALLOWED_REPOS). The scan scope covers repos the desk is the front door for
// that are not write targets (e.g. site repos), and deliberately HOLDS OUT a
// write-boundary repo from this READ surface: the desk still POSTS to it
// (deskpost/deskpr/deskreply gate on deskkit.IsAllowedRepo, which still lists it),
// so narrowing this READ surface does not change the write boundary. Unset
// yields an empty read surface (fail safe).
func ownedRepos() []string { return deskkit.ScanRepos() }

// excludedLabelSet returns the system-STATE labels that disqualify an open issue
// from needing a placeholder: each names a closeable state the desk machinery
// emits, not a unit of work. Declared once in topology.yaml
// (labels.system_state), with the rationale for each entry beside it.
func excludedLabelSet() map[string]bool { return topology.Compiled().SystemStateLabelSet() }

// decisionLabelSet returns the labels that mark an issue decision-owed — the
// SLA-escalation scope (#703 classifyIssue spec): the
// needs-decision-class label plus the `question` escalation label. A
// decision-owed open issue is either AWAIT (fresh) or ESCALATE (past the SLA) —
// see classifyIssue. Declared once in topology.yaml (labels.decision_owed).
func decisionLabelSet() map[string]bool { return topology.Compiled().DecisionOwedLabelSet() }

// hasDecisionLabel reports whether any label marks the issue decision-owed
// (case-insensitive, mirrors hasExcludedLabel's matching style).
func hasDecisionLabel(labels []string) bool {
	set := decisionLabelSet()
	for _, l := range labels {
		if set[strings.ToLower(strings.TrimSpace(l))] {
			return true
		}
	}
	return false
}

// escalateSLADays is the default silence threshold before a decision-owed issue
// escalates — the market-scan "silent 6d" figure (desk-console-design.md §13.3's
// open threshold question). One line to change; overridable per invocation via
// issueboard's --sla-days flag (main.go).
const escalateSLADays = 6

// looksLikeBot mirrors deskkit/rosterconfig.go's unexported looksLikeBot (a
// documented duplicate, same pattern as the ownedRepos()/excludedLabels comment
// above: a small check kept in sync rather than exported across an unrelated
// module boundary). Used only to keep a bot's own comments from resetting the
// escalation clock — a desk ping must never look like a human answer.
func looksLikeBot(login string) bool {
	l := strings.ToLower(strings.TrimSpace(login))
	return strings.HasSuffix(l, "[bot]") ||
		strings.HasPrefix(l, "app/") ||
		strings.HasSuffix(l, "-app") ||
		strings.HasSuffix(l, "-bot")
}

// lastHumanResponseAt computes the escalation clock's start: the latest
// human-authored comment timestamp, or the issue's own creation time if no human
// has commented yet — the question was posed then, so silence is measured from
// that point ("last human response" per the brief, using the board's existing
// bot-vs-human identity split; a bot/desk comment never moves this forward).
func lastHumanResponseAt(issueCreatedAt time.Time, events []deskkit.ContentEvent) time.Time {
	last := issueCreatedAt
	for _, e := range events {
		if looksLikeBot(e.Author) {
			continue
		}
		if e.CreatedAt.After(last) {
			last = e.CreatedAt
		}
	}
	return last
}

// addresseeHasResponded reports whether the desk App bound to role has commented on the
// issue — the signal the desk-inbox ESCALATE arm turns on. It folds the two GitHub
// renderings of one App identity (`app/<slug>` and `<slug>[bot]`) through
// deskkit.SameActor, so a comment from the role's App counts however gh rendered it. An
// UNBOUND role (the roster has no App for it) yields false: nothing can prove that desk
// answered, so an aged unbound-addressee item still surfaces rather than being silently
// treated as answered.
func addresseeHasResponded(role string, events []deskkit.ContentEvent) bool {
	login, ok := deskkit.RoleAppLogin(role)
	if !ok {
		return false
	}
	for _, e := range events {
		if deskkit.SameActor(e.Author, login) {
			return true
		}
	}
	return false
}

// escalationAgeDays is the whole-days age since the escalation clock's last reset.
func escalationAgeDays(lastHumanResponse, now time.Time) int {
	return int(now.Sub(lastHumanResponse).Hours() / 24)
}

// escalationExceedsSLA is the pure threshold check (mirrors classifyIntakeAge):
// exactly at the SLA is NOT yet over — the same boundary convention the
// intake-staleness SLA already uses.
func escalationExceedsSLA(ageDays, slaDays int) bool {
	return ageDays > slaDays
}

// ---------------------------------------------------------------------------
// data model (the fields the classifier reads, mapped from the Forge summaries)
// ---------------------------------------------------------------------------

type ghLabel struct {
	Name string `json:"name"`
}

type ghAuthor struct {
	Login string `json:"login"` // gh CLI renders App authors as "app/<slug>"
}

type ghIssue struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	Author    ghAuthor  `json:"author"`
	Labels    []ghLabel `json:"labels"`
	CreatedAt time.Time `json:"createdAt"` // escalation clock baseline
}

// ---------------------------------------------------------------------------
// GET-only fetchers
// ---------------------------------------------------------------------------

// fetchOpenIssues returns every open issue for repo (state=open only — the caller
// cross-references against local placeholders to detect closed ones without ever
// querying the forge for closed issues). It reaches the forge through deskkit.ForgeFor's
// ListOpenIssues (never the `gh` CLI), which returns ISSUES only — a forge that serves
// issues and changes from one number sequence filters the changes out itself.
func (r *issueReader) fetchOpenIssues() ([]ghIssue, error) {
	f, fr, repo := r.forge, r.repo, r.repo.Slug()
	summaries, lerr := f.ListOpenIssues(fr)
	if lerr != nil {
		return nil, deskkit.Unverifiable("cannot read open issues for "+repo, lerr)
	}
	out := make([]ghIssue, 0, len(summaries))
	for _, s := range summaries {
		labels := make([]ghLabel, 0, len(s.Labels))
		for _, n := range s.Labels {
			labels = append(labels, ghLabel{Name: n})
		}
		created, perr := time.Parse(time.RFC3339, s.CreatedAt)
		if perr != nil && s.CreatedAt != "" {
			return nil, deskkit.Unverifiable(fmt.Sprintf("cannot parse createdAt for %s#%d", repo, s.Number), perr)
		}
		out = append(out, ghIssue{
			Number:    s.Number,
			Title:     s.Title,
			Author:    ghAuthor{Login: s.Author.Login},
			Labels:    labels,
			CreatedAt: created,
		})
	}
	return out, nil
}

// fetchIssueState positively reads ONE issue's current state (and title) through the typed
// issue read (GetIssueTyped, kind issue: a placeholder names an issue, and GitLab's separate
// merge-request sequence makes the bare number ambiguous, #6264) — the read every RETIRE row
// rests on (#1032). It is NOT best effort: an issue
// absent from the open listing is only "closed" once THIS read says `closed`. Before #1032
// this was a title-only read whose error the caller swallowed, so absence from the listing
// alone decided RETIRE — and a listing that stopped early (a slow/partial page, a rate
// limit, a timeout) retired every live placeholder it omitted. A read that fails, or that
// reports a state other than open/closed, is could-not-check for the whole board (this
// tool's contract: never a partial board), naming the issue.
func (r *issueReader) fetchIssueState(num int) (state, title string, err error) {
	f, fr, repo := r.forge, r.repo, r.repo.Slug()
	iss, gerr := f.GetIssueTyped(fr, num, deskkit.TargetIssue)
	if gerr != nil {
		return "", "", deskkit.Unverifiable(fmt.Sprintf(
			"could-not-check: %s#%d is absent from the open-issue listing but its state could not be read — "+
				"refusing to classify it (RETIRE needs a positive `closed` read for that issue, never its absence "+
				"from a listing)", repo, num), gerr)
	}
	switch iss.State {
	case "open", "closed":
		return iss.State, iss.Title, nil
	}
	return "", "", deskkit.Unverifiable(fmt.Sprintf(
		"could-not-check: %s#%d reported state %q, neither open nor closed — refusing to classify it",
		repo, num, iss.State), nil)
}

// fetchIssueBlessed evaluates the blessing for an issue whose AUTHOR is
// untrusted: ONE bounded `gh api graphql` read (deskkit.IssueTrustQuery) per such
// issue — trusted authors cost zero extra calls. The read is a GraphQL QUERY (the
// PATH-shim test allows graphql invocations only when no mutation appears). It needs
// lastEditedAt (content-edit tracking; REST updated_at moves on labels) and numeric
// databaseIds (recycled-login defense). An incomplete payload (any connection past
// first:100) is NOT blessed — fail closed to quarantine. A fetch/parse error is
// Unverifiable (exit 6): a blessing we cannot verify is never guessed either way.
func (r *issueReader) fetchIssueBlessed(num int) (bool, error) {
	bodyEdited, events, complete, err := r.fetchIssueTrustPayload(num)
	if err != nil {
		return false, err
	}
	if !complete {
		return false, nil // overflowed thread — quarantine, never silently admit
	}
	return deskkit.Blessed(bodyEdited, events), nil
}

// fetchIssueTrustPayload is the GraphQL read behind fetchIssueBlessed (the trust gate):
// ONE bounded `gh api graphql` read (deskkit.IssueTrustQuery) per issue, parsed into
// the item's body-edit time and its content events. A query, never a mutation — the
// PATH-shim test allows graphql invocations only when no mutation appears. The escalation
// clock does NOT route through here: it reads the WHOLE thread (fetchIssueEvents →
// Forge.IssueContentEvents, paginated) rather than the trust gate's deliberately-bounded
// single page.
func (r *issueReader) fetchIssueTrustPayload(num int) (bodyEdited time.Time, events []deskkit.ContentEvent, complete bool, err error) {
	f, fr, repo := r.forge, r.repo, r.repo.Slug()
	tp, terr := f.IssueTrustEvents(fr, num)
	if terr != nil {
		return time.Time{}, nil, false, deskkit.Unverifiable(fmt.Sprintf("cannot read events for %s#%d", repo, num), terr)
	}
	return tp.BodyEdited, tp.Events, tp.Complete, nil
}

// fetchIssueEvents reads a decision-owed / addressed issue's comment-event history for the
// escalation clock: last-human-response timestamp. Only decision-owed (needs-decision/
// question label) and addressed (`to:<role>`) issues pay this extra read; everything else
// costs nothing extra.
//
// It reads the WHOLE thread — Forge.IssueContentEvents paginates the comment connection to a
// hard page cap — rather than the trust gate's deliberately-bounded single page. That is the
// fix for the whole-board defect: the old escalation read shared the trust gate's single page
// and returned Unverifiable (exit 6) the moment ONE decision-owed thread overflowed 100
// comments, taking the ENTIRE board down. The trust gate can safely treat overflow as "not
// blessed" (quarantine is the safe default for an unreadable external thread); the escalation
// clock cannot guess "no escalation owed" from a partial page, so it reads the whole thread.
//
// complete is false only when even the bounded pagination could not reach the end of the
// thread. The caller then degrades THAT ONE row conservatively (escalate, could-not-check) and
// renders the rest of the board — an overflowed thread is never read as "no escalation owed",
// and one long thread never fails the whole board again.
func (r *issueReader) fetchIssueEvents(num int) (events []deskkit.ContentEvent, complete bool, err error) {
	f, fr, repo := r.forge, r.repo, r.repo.Slug()
	if r.eventNext < len(r.eventNumbers) && r.eventNumbers[r.eventNext] == num {
		end := min(r.eventNext+deskkit.IssueCommentBatchSize, len(r.eventNumbers))
		payloads, batchErr := deskkit.ReadIssueCommentEvents(f, fr, r.eventNumbers[r.eventNext:end])
		if batchErr != nil {
			return nil, false, deskkit.Unverifiable(fmt.Sprintf("cannot read events for %s#%d", repo, num), batchErr)
		}
		r.eventPayloads = payloads
		r.eventNext = end
	}
	if payload, ok := r.eventPayloads[num]; ok {
		delete(r.eventPayloads, num)
		return payload.Events, payload.Complete, nil
	}
	tp, terr := f.IssueContentEvents(fr, num)
	if terr != nil {
		return nil, false, deskkit.Unverifiable(fmt.Sprintf("cannot read events for %s#%d", repo, num), terr)
	}
	return tp.Events, tp.Complete, nil
}

// Only known-trusted, selected escalation rows can be read ahead. Untrusted
// authors keep their original trust-then-history sequence, including quarantine
// and body-edit/numeric-identity checks. Duplicate listing identities retain
// their original separate reads. This plan and its bounded results belong to
// this repository's current collection only.
func (r *issueReader) planIssueEvents(issues []ghIssue, byKey map[string]placeholderRow, projection issueflow.Projection, toFilter string) {
	if !deskkit.CanBatchIssueComments(r.forge) {
		return
	}
	seen := map[int]bool{}
	for _, candidate := range issues {
		if seen[candidate.Number] {
			r.eventNumbers = nil
			return
		}
		seen[candidate.Number] = true
		if !deskkit.TrustedAuthor(candidate.Author.Login) {
			continue
		}
		names := labelNames(candidate.Labels)
		decisionOwed := hasDecisionLabel(names)
		role, state := deskkit.AddressedToOf(names)
		addressed := state == deskkit.RaisedByStamped
		if !decisionOwed && !addressed {
			continue
		}
		if toFilter != "" && (!addressed || !addresseeMatches(role, toFilter)) {
			continue
		}
		_, hasPh := byKey[r.repo.Slug()+"#"+strconv.Itoa(candidate.Number)]
		helpWanted := false
		for _, label := range names {
			if strings.EqualFold(strings.TrimSpace(label), "help wanted") {
				helpWanted = true
			}
		}
		if projection != issueflow.Full && !issueflow.Select(projection, issueflow.Candidate{
			HasPlaceholder: hasPh, Excluded: hasExcludedLabel(names), DecisionOwed: decisionOwed,
			Addressed: addressed, Role: role, AddressUnknown: state == deskkit.RaisedByIndeterminate,
			HelpWanted: helpWanted,
		}, toFilter) {
			continue
		}
		r.eventNumbers = append(r.eventNumbers, candidate.Number)
	}
}

// labelHistoryHold is the issue board's SUPERSET test over an issue's label history
// (the label-removal hold). It is deliberately NOT the scanner's rule: the decision (who removed the
// label, whether a ratifying comment followed) lives in ONE place, statusgen's label-removal
// hold, and the board must not grow a second copy to keep in step. The board only asks the
// coarser question — does this history give the scanner anything to decide? — so it errs
// toward AWAIT: the history is incomplete, or holds ANY event for an excluded label (applied or
// removed, by anyone), or holds any event whose label the forge no longer names. A correctly
// released issue costs one scan interval at most: the scanner admits it and writes its
// placeholder, and an issue with a placeholder is no longer an un-briefed row.
//
// held is true in all three cases; reason is the bracketed text the row
// carries; unverifiable is true only when the history was incomplete (a could-not-check reason).
func labelHistoryHold(h *deskkit.LabelHistory) (held, unverifiable bool, reason string) {
	if h == nil || !h.Complete {
		return true, true, "label history could-not-check: the forge's history is incomplete — held until the scanner decides"
	}
	set := excludedLabelSet()
	for _, e := range h.Events {
		name := strings.ToLower(strings.TrimSpace(e.Name))
		if name == "" {
			return true, false, "label history holds an event for a label the forge no longer names — held until the scanner decides"
		}
		if set[name] {
			return true, false, fmt.Sprintf("label history holds an event for %q — held until the scanner decides", e.Name)
		}
	}
	return false, false, ""
}

// fetchLabelHistory reads an un-briefed issue's whole label history for labelHistoryHold. It is
// paid ONLY for an issue that would otherwise classify CREATE-PLACEHOLDER. A read error is
// returned as could-not-check and fails the board as fetchIssueEvents's does; an incomplete
// history is NOT an error — the caller degrades that one row.
func (r *issueReader) fetchLabelHistory(num int) (*deskkit.LabelHistory, error) {
	f, fr, repo := r.forge, r.repo, r.repo.Slug()
	h, herr := f.IssueLabelHistory(fr, num)
	if herr != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf("cannot read the label history for %s#%d", repo, num), herr)
	}
	return h, nil
}

// labelNames flattens gh's label objects to their names, dropping blanks.
func labelNames(labels []ghLabel) []string {
	out := make([]string, 0, len(labels))
	for _, l := range labels {
		if n := strings.TrimSpace(l.Name); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// hasExcludedLabel reports whether any label is in the system-state set
// (case-insensitive).
func hasExcludedLabel(labels []string) bool {
	set := excludedLabelSet()
	for _, l := range labels {
		if set[strings.ToLower(strings.TrimSpace(l))] {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// local readers — placeholders (docs/streams/issue-loop/) and intake
// (docs/streams/intake/). Both are stdlib-only, no gh, no third-party YAML: a
// small line-based frontmatter scan (identical technique to
// tools/statusgen's own applyCloseOut/unblockPlaceholderFile in-place editors)
// is all a flat key: value frontmatter block needs.
// ---------------------------------------------------------------------------

const (
	issueLoopDir        = "docs/streams/issue-loop"
	intakeDir           = "docs/streams/intake"
	intakeThresholdDays = 3 // the 3-day intake-age SLA
)

// placeholderNameRe matches a placeholder filename: issue-<NN>.md, optionally
// prefixed by a <repo-slug>- for a foreign-repo issue (e.g. agents-issue-21.md).
// Capture group 1 is the issue number. Mirrors tools/statusgen/placeholder.go's
// placeholderNameRe exactly.
var placeholderNameRe = regexp.MustCompile(`^(?:[a-z0-9][a-z0-9-]*-)?issue-([0-9]+)\.md$`)

// parseFrontmatter reads a file's YAML-ish frontmatter block (between --- markers)
// as a flat map of trimmed key -> trimmed, unquoted value. It is deliberately not a
// real YAML parser (stdlib-only, issue #703): every field this tool reads (repo,
// status, blocked, id, date, title, disposition) is a plain scalar on its own line.
func parseFrontmatter(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil, fmt.Errorf("%s: missing frontmatter", path)
	}
	fields := map[string]string{}
	closed := false
	for _, ln := range lines[1:] {
		t := strings.TrimSpace(ln)
		if t == "---" {
			closed = true
			break
		}
		key, val, ok := strings.Cut(t, ":")
		if !ok {
			continue
		}
		fields[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(val), `"`)
	}
	if !closed {
		return nil, fmt.Errorf("%s: unterminated frontmatter", path)
	}
	return fields, nil
}

// placeholderRow is the parsed frontmatter of one docs/streams/issue-loop placeholder
// file this tool cares about.
type placeholderRow struct {
	Handoff       string
	HandoffOpened string
	Path          string
	Issue         int
	Repo          string
	Status        string
	Blocked       string
}

// loadPlaceholders scans root/docs/streams/issue-loop for placeholder-named files and
// parses each one's frontmatter. A missing directory is not an error (empty result) —
// a fresh checkout may not have created it yet; a present-but-malformed placeholder
// file IS an error (fail closed — never silently drop a placeholder from the board).
func loadPlaceholders(root string) ([]placeholderRow, error) {
	dir := filepath.Join(root, issueLoopDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, deskkit.Unverifiable("cannot read "+issueLoopDir, err)
	}
	var out []placeholderRow
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := placeholderNameRe.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		num, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		path := filepath.Join(dir, e.Name())
		fields, err := parseFrontmatter(path)
		if err != nil {
			return nil, deskkit.Unverifiable("cannot parse placeholder "+path, err)
		}
		out = append(out, placeholderRow{
			Path:          path,
			Handoff:       fields["handoff"],
			HandoffOpened: fields["handoff-opened"],
			Issue:         num,
			Repo:          fields["repo"],
			Status:        strings.ToLower(fields["status"]),
			Blocked:       fields["blocked"],
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Repo != out[j].Repo {
			return out[i].Repo < out[j].Repo
		}
		return out[i].Issue < out[j].Issue
	})
	return out, nil
}

// intakeRow is the parsed frontmatter of one docs/streams/intake entry, restricted to
// disposition: new (or empty, which defaults to new — mirrors
// tools/statusgen/intake_alarm.go's intakeAlarm rule exactly).
type intakeRow struct {
	Path    string
	ID      string
	Title   string
	Date    string
	Days    int
	BadDate bool
	Over    bool
}

// classifyIntakeAge reports whether an age in days is past the untriaged threshold
// (the 3-day intake-age SLA). Pure, trivial, unit-tested alongside classifyIssue.
func classifyIntakeAge(days int) bool {
	return days > intakeThresholdDays
}

// loadIntakeRows scans root/docs/streams/intake for entries with disposition: new (or
// empty) and computes each one's age in days against now. A missing directory is not
// an error (empty result); a malformed entry file IS (fail closed).
func loadIntakeRows(root string, now time.Time) ([]intakeRow, error) {
	dir := filepath.Join(root, intakeDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, deskkit.Unverifiable("cannot read "+intakeDir, err)
	}
	var out []intakeRow
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		fields, err := parseFrontmatter(path)
		if err != nil {
			return nil, deskkit.Unverifiable("cannot parse intake entry "+path, err)
		}
		disposition := strings.TrimSpace(fields["disposition"])
		if disposition != "" && disposition != "new" {
			continue
		}
		row := intakeRow{Path: path, ID: fields["id"], Title: fields["title"], Date: fields["date"]}
		parsed, perr := time.Parse("2006-01-02", strings.TrimSpace(fields["date"]))
		if perr != nil {
			row.BadDate = true
		} else {
			row.Days = int(now.Sub(parsed).Hours() / 24)
			row.Over = classifyIntakeAge(row.Days)
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Days != out[j].Days {
			return out[i].Days > out[j].Days // oldest first
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// ---------------------------------------------------------------------------
// pure classifier — unit-tested directly, no gh, no filesystem.
// ---------------------------------------------------------------------------

const (
	actEscalate          = "ESCALATE"
	actAddressed         = "ADDRESSED"
	actCreatePlaceholder = "CREATE-PLACEHOLDER"
	actRetire            = "RETIRE"
	actAwait             = "AWAIT"
	actNone              = "NONE"
)

// issueClassifyInput carries everything the pure classifier needs for one repo+issue.
type issueClassifyInput struct {
	open            bool // issue is currently open (per the live gh read)
	hasPlaceholder  bool // a docs/streams/issue-loop placeholder file exists for it
	placeholderDone bool // that placeholder's status is "done" (already retired)
	excludedLabel   bool // the open issue carries a system-emitted label
	blocked         bool // that placeholder carries blocked: awaiting-issue-response
	decisionOwed    bool // carries a needs-decision/question label
	agedPastSLA     bool // age since last human response > SLA

	// addressed is set when the issue carries a `to:<role>` desk-inbox label naming ONE
	// role (deskkit.AddressedToOf → RaisedByStamped). An addressed item is someone else's
	// work item, not free work: it is EXCLUDED from CREATE-PLACEHOLDER and rendered
	// ADDRESSED→<role> so the addressee's own sweep leads with it.
	addressed bool
	// addressUnknown holds malformed or conflicting to: labels without guessing a role.
	addressUnknown bool
	// addresseeResponded is whether the addressed role's App has commented on the issue.
	// It is the SECOND, independent layer behind the inbox: an addressed item aged past
	// the SLA with no response from that role's App becomes visible (ESCALATE) without the
	// addressee's cooperation. The human-response clock rule (agedPastSLA) is unchanged.
	addresseeResponded bool

	// labelHistoryHold is set when the issue's label history is incomplete, holds ANY event for
	// an excluded label, or holds any unnamed event (labelHistoryHold). It turns what would be
	// CREATE-PLACEHOLDER into AWAIT and changes no other outcome (the label-removal hold).
	labelHistoryHold bool
}

// classifyIssue maps one repo+issue's state to its ACTION (issue #703 spec):
//   - ESCALATE           — open, decision-owed, aged past the SLA. Checked first and
//     unconditionally: an aged decision outranks whatever the placeholder machinery
//     below would otherwise say (top of issueActionPrio too).
//   - AWAIT              — placeholder exists, issue open, worker parked a question
//     (blocked: awaiting-issue-response) — OR the issue is decision-owed but still
//     within the SLA: both are "waiting on a human", the same class.
//   - CREATE-PLACEHOLDER — open issue, no placeholder, not a system-label state.
//   - RETIRE             — placeholder exists, its issue is now closed, not yet retired.
//   - NONE                — everything else (already retired, excluded label with no
//     placeholder, or a normal open+unblocked placeholder — nothing to do).
func classifyIssue(in issueClassifyInput) string {
	if in.open && in.decisionOwed {
		if in.agedPastSLA {
			return actEscalate
		}
		return actAwait
	}
	// A desk-inbox item (`to:<role>`) is checked ahead of the placeholder machinery: it is
	// the addressee's work, not free work for whoever swept it. Aged past the SLA with no
	// response from that role's App, it ESCALATES (the second, cooperation-free layer);
	// otherwise it is held ADDRESSED→<role> and, crucially, kept out of CREATE-PLACEHOLDER.
	if in.open && in.addressed {
		if in.agedPastSLA && !in.addresseeResponded {
			return actEscalate
		}
		return actAddressed
	}
	if in.open && in.addressUnknown {
		return actAwait
	}
	if in.hasPlaceholder {
		if !in.open {
			if in.placeholderDone {
				return actNone
			}
			return actRetire
		}
		if in.blocked {
			return actAwait
		}
		return actNone
	}
	if !in.open {
		return actNone // closed issue that never got a placeholder — nothing to do
	}
	if in.excludedLabel {
		return actNone // system-emitted label — a closeable state, not work
	}
	if in.labelHistoryHold {
		return actAwait // not un-briefed work: the scanner has a hold decision to make on its history
	}
	return actCreatePlaceholder
}

var issueActionPrio = map[string]int{
	actEscalate:          0,
	actAddressed:         1,
	actCreatePlaceholder: 2,
	actRetire:            3,
	actAwait:             4,
	actNone:              5,
}

// ---------------------------------------------------------------------------
// board assembly
// ---------------------------------------------------------------------------

type issueBoardRow struct {
	Repo     string
	Number   int
	Title    string
	Action   string
	AgeDays  int    // escalation-clock age in days; meaningful only when Action is ESCALATE
	AddrRole string // the addressed desk role; set only when the issue carries `to:<role>`
	// EscalationUnverifiable is set when the escalation read could not reach the end of the
	// issue's comment thread even after bounded pagination. The row is then treated as
	// ESCALATE (conservative) and rendered with a could-not-check marker instead of an age —
	// so one over-long thread surfaces for a human look rather than taking the whole board down.
	EscalationUnverifiable bool
	// HistoryHold is the bracketed reason an un-briefed issue is AWAIT for its label history
	// (the label-removal hold); HistoryUnverifiable marks the could-not-check form (an incomplete read).
	HistoryHold         string
	HistoryUnverifiable bool
}

// externalRow is an open issue quarantined by the trust gate: untrusted author and no
// blessing comment. Quarantined-visible — listed and counted, never actionable; one
// comment from the blessing authority admits it to the actionable lane on the next run.
type externalRow struct {
	Repo   string
	Number int
	Title  string
	Author string
}

// computeIssueBoard assembles the issue lane: one row per open issue across
// ownedRepos, plus one RETIRE/NONE row per existing placeholder whose issue is no
// longer open. Every gh call is a READ (issue list, issue view, comments GET).
//
// Trust gate (deskkit/trust.go): an open issue whose author is untrusted AND that
// carries no blessing comment never reaches classifyIssue — it is diverted to the
// external/unblessed list. Comment authors are fetched ONLY for untrusted-author
// issues (bounded API growth). RETIRE rows for closed issues are NOT gated: retiring
// removes OUR local placeholder; it does not act on the issue's content.
//
// Escalation: decision-owed issues (needs-decision/question
// label) that reach this point — i.e. already in the owned/blessed lane, past the
// trust gate above — pay ONE extra bounded events read to compute the escalation
// clock. slaDays is the silence threshold (escalateSLADays by default, overridable
// per invocation).
// toFilter, when non-empty, restricts the issue lane to items addressed to that role
// (`to:<role>`) — the `issueboard issues --to <role>` desk-inbox view. Empty shows every
// issue, with `to:*` items rendered ADDRESSED→<role> in their own priority band.
func computeIssueBoard(root string, now time.Time, slaDays int, toFilter string, observers ...deskkit.RequestObserver) ([]issueBoardRow, []externalRow, error) {
	return computeProjection(root, now, slaDays, toFilter, issueflow.Full, observers...)
}
func computeProjection(root string, now time.Time, slaDays int, toFilter string, projection issueflow.Projection, observers ...deskkit.RequestObserver) ([]issueBoardRow, []externalRow, error) {
	// Fail closed on an EMPTY scan scope BEFORE any read (#777). ownedRepos() is
	// ScanRepos(): unset ASSAY_SCAN_REPOS yields zero repos, the loop below then runs
	// zero iterations, makes no gh call, and the empty result renders as "(no open
	// issues across owned repos)" at exit 0 — a clean-and-empty board over a front door
	// that owns 200+ issues. An empty sweep is COULD-NOT-CHECK, never green-and-empty:
	// this is the scan-scope twin of the #489 BoardScope() guard, which only ever
	// covered the WRITE set. Both the `board` and `issues` paths route through here, so
	// this is the one place every scan-dependent verb provably passes; the intake lane
	// reads local files only and deliberately does NOT gate on the scan scope.
	if err := deskkit.ScanScopeError(); err != nil {
		return nil, nil, err
	}
	placeholders, err := loadPlaceholders(root)
	if err != nil {
		return nil, nil, err
	}
	byKey := map[string]placeholderRow{}
	for _, ph := range placeholders {
		byKey[ph.Repo+"#"+strconv.Itoa(ph.Issue)] = ph
	}

	var rows []issueBoardRow
	var external []externalRow
	for _, repo := range ownedRepos() {
		reader, err := newIssueReader(repo, observers...)
		if err != nil {
			return nil, nil, err
		}
		issues, err := reader.fetchOpenIssues()
		if err != nil {
			return nil, nil, err
		}
		reader.planIssueEvents(issues, byKey, projection, toFilter)
		seen := map[string]bool{}

		for _, iss := range issues {
			key := repo + "#" + strconv.Itoa(iss.Number)
			seen[key] = true // even quarantined issues are OPEN — never mistake one for closed

			names := labelNames(iss.Labels)
			ph, hasPh := byKey[key]
			decisionOwed := hasDecisionLabel(names)
			addrRole, addrState := deskkit.AddressedToOf(names)
			addressed := addrState == deskkit.RaisedByStamped
			helpWanted := false
			for _, n := range names {
				if strings.EqualFold(strings.TrimSpace(n), "help wanted") {
					helpWanted = true
				}
			}
			// Select before trust/comment/history reads. seen remains global above:
			// excluding a row must never make its open placeholder look closed.
			if projection != issueflow.Full && !issueflow.Select(projection, issueflow.Candidate{
				HasPlaceholder: hasPh, Excluded: hasExcludedLabel(names),
				DecisionOwed: decisionOwed, Addressed: addressed, Role: addrRole,
				AddressUnknown: addrState == deskkit.RaisedByIndeterminate,
				HelpWanted:     helpWanted,
			}, toFilter) {
				continue
			}

			// Trust gate: untrusted author → the ONE bounded trust-events read; no
			// CURRENT blessing (bless-then-edit aware) → quarantine (visible,
			// not actionable).
			if !deskkit.TrustedAuthor(iss.Author.Login) {
				blessed, cerr := reader.fetchIssueBlessed(iss.Number)
				if cerr != nil {
					return nil, nil, cerr
				}
				if !blessed {
					// The --to inbox view lists only that role's OWN items; an untrusted,
					// unblessed quarantine row is not part of it.
					if toFilter == "" {
						external = append(external, externalRow{Repo: repo, Number: iss.Number, Title: iss.Title, Author: iss.Author.Login})
					}
					continue
				}
			}

			// Desk-inbox addressee (`to:<role>`), ONE valid role only (a conflicting pair
			// is malformed and held as AWAIT, never offered as ordinary work).

			// The --to view shows ONLY that role's inbox: an issue addressed to a different
			// role (or to nobody) is not part of it and is dropped before any extra read.
			if toFilter != "" && (!addressed || !addresseeMatches(addrRole, toFilter)) {
				continue
			}

			// Decision-owed AND addressed items each pay ONE escalation-clock events read
			// (the whole thread, paginated); a plain issue costs nothing extra.
			var ageDays int
			var agedPastSLA, addresseeResponded, escalationUnverifiable bool
			if decisionOwed || addressed {
				events, complete, everr := reader.fetchIssueEvents(iss.Number)
				if everr != nil {
					// A genuine read failure (transport, permission, a missing issue) is a
					// real could-not-check for the whole sweep, unchanged.
					return nil, nil, everr
				}
				if !complete {
					// The escalation read could not reach the end of the thread even after
					// bounded pagination (a pathological thread beyond the page cap). Degrade
					// THIS ONE row: treat the clock as aged-past-SLA — the CONSERVATIVE
					// direction, surfacing it rather than silently reading an overflowed thread
					// as "no escalation owed" — and mark the row could-not-check, while the rest
					// of the board renders. This is the whole-board-exit-6 fix: one long thread
					// must never take the board down. addresseeResponded stays false: an
					// addressed row we cannot fully read still surfaces.
					agedPastSLA = true
					escalationUnverifiable = true
				} else {
					last := lastHumanResponseAt(iss.CreatedAt, events)
					ageDays = escalationAgeDays(last, now)
					agedPastSLA = escalationExceedsSLA(ageDays, slaDays)
					if addressed {
						addresseeResponded = addresseeHasResponded(addrRole, events)
					}
				}
			}

			action := classifyIssue(issueClassifyInput{
				open:               true,
				hasPlaceholder:     hasPh,
				placeholderDone:    hasPh && ph.Status == "done",
				excludedLabel:      hasExcludedLabel(names),
				blocked:            hasPh && ph.Blocked == "awaiting-issue-response",
				decisionOwed:       decisionOwed,
				agedPastSLA:        agedPastSLA,
				addressed:          addressed,
				addressUnknown:     addrState == deskkit.RaisedByIndeterminate,
				addresseeResponded: addresseeResponded,
			})
			row := issueBoardRow{Repo: repo, Number: iss.Number, Title: iss.Title, Action: action, AgeDays: ageDays, EscalationUnverifiable: escalationUnverifiable}
			// An issue that would be offered as un-briefed work pays ONE label-history read
			// (the label-removal hold): history that gives the scanner a hold decision to make turns the
			// row into AWAIT. An issue with a placeholder, or already NONE/ESCALATE/ADDRESSED,
			// pays nothing. A read error fails the board; an incomplete history degrades this row.
			if action == actCreatePlaceholder {
				hist, herr := reader.fetchLabelHistory(iss.Number)
				if herr != nil {
					return nil, nil, herr
				}
				if held, unver, reason := labelHistoryHold(hist); held {
					row.Action = classifyIssue(issueClassifyInput{
						open: true, hasPlaceholder: hasPh, labelHistoryHold: true,
						excludedLabel: hasExcludedLabel(names),
					})
					row.HistoryHold, row.HistoryUnverifiable = reason, unver
				}
			}
			intake := assessIssueHandoff(ph, key, names, now)
			if projection == issueflow.WorkReady && !handoff.RepairDispositionSettled(intake) {
				continue
			}
			// Keep classification visible in the ordinary intake/full board. A scan
			// placeholder and a routing comment cannot make this judgment disappear.
			if row.Action == actNone || row.Action == actCreatePlaceholder {
				row.Title = "[intake:" + intake.State + "] " + row.Title
			}
			if addressed {
				row.AddrRole = addrRole
			}
			rows = append(rows, row)
		}

		// Placeholders whose issue is ABSENT from the open listing. Absence is not evidence
		// of closure (#1032): RETIRE rests on a POSITIVE per-issue `closed` read, and an
		// absent issue that reads OPEN proves the listing was PARTIAL — the sweep is then
		// could-not-check as a whole, because a listing that omitted a live issue has also
		// silently omitted CREATE-PLACEHOLDER / ESCALATE work this board cannot see. Rows
		// are walked in placeholder order so the refusal names the same issue every run.
		// Gather only the same positive reads the serial loop needs. Observations
		// are held in this repository/invocation only; no closure is cached. The
		// wrapped capability batches bounded positive reads where supported and
		// preserves each original typed issue read everywhere else.
		var absent []int
		uniqueAbsent := map[int]bool{}
		groupPositive := true
		if toFilter == "" && projection != issueflow.Inbox {
			for _, ph := range placeholders {
				if ph.Repo == repo && ph.Status != "done" && !seen[repo+"#"+strconv.Itoa(ph.Issue)] {
					if uniqueAbsent[ph.Issue] {
						groupPositive = false
					}
					uniqueAbsent[ph.Issue] = true
					absent = append(absent, ph.Issue)
				}
			}
		}
		positive := map[int]deskkit.PositiveIssueState{}
		// Load at most the next bounded page when needed. A partial-listing or
		// failed read still stops the sweep before later pages are requested.
		absentOffset := 0
		for _, ph := range placeholders {
			if ph.Repo != repo || seen[repo+"#"+strconv.Itoa(ph.Issue)] {
				continue
			}
			// The --to inbox view is scoped to open `to:<role>` items; a closed-issue
			// placeholder (RETIRE/NONE) is not addressed to anyone and is not part of it.
			if toFilter != "" {
				continue
			}
			if projection == issueflow.Inbox {
				continue
			}
			if ph.Status == "done" {
				if projection == issueflow.WorkReady {
					continue
				}
				// Already retired: NONE whatever the issue's state — no read is spent on it,
				// so a forge that cannot answer for it cannot fail the sweep.
				rows = append(rows, issueBoardRow{Repo: repo, Number: ph.Issue, Title: "(placeholder already retired)", Action: actNone})
				continue
			}
			if _, ok := positive[ph.Issue]; !ok || !groupPositive {
				end := min(absentOffset+deskkit.PositiveIssueStateBatchSize, len(absent))
				if !groupPositive {
					end = absentOffset + 1
				}
				var observed []deskkit.PositiveIssueState
				var serr error
				if end-absentOffset == 1 {
					n := absent[absentOffset]
					state, title, err := reader.fetchIssueState(n)
					serr = err
					if err == nil {
						observed = []deskkit.PositiveIssueState{{Number: n, State: state, Title: title}}
					}
				} else {
					observed, serr = deskkit.ReadPositiveIssueStates(reader.forge, reader.repo, absent[absentOffset:end])
				}
				if serr != nil {
					return nil, nil, deskkit.Unverifiable(fmt.Sprintf("could-not-check: positive issue states for %s could not be read (RETIRE needs a positive closed read, never listing absence)", repo), serr)
				}
				for _, observation := range observed {
					positive[observation.Number] = observation
				}
				absentOffset = end
			}
			observation, ok := positive[ph.Issue]
			if !ok || (observation.State != "open" && observation.State != "closed") {
				return nil, nil, deskkit.Unverifiable(fmt.Sprintf("could-not-check: positive issue state for %s#%d was not returned", repo, ph.Issue), nil)
			}
			state, title := observation.State, observation.Title
			if state == "open" {
				return nil, nil, deskkit.Unverifiable(fmt.Sprintf(
					"could-not-check: the open-issue listing for %s is partial — %s#%d reads open but was absent "+
						"from it; refusing to classify the sweep (a truncated listing would retire live placeholders "+
						"and hide un-briefed work) — re-run once the forge answers in full", repo, repo, ph.Issue), nil)
			}
			if projection == issueflow.WorkReady {
				continue
			}
			action := classifyIssue(issueClassifyInput{open: false, hasPlaceholder: true})
			intake := assessIssueHandoff(ph, fmt.Sprintf("%s#%d", repo, ph.Issue), nil, now)
			if title == "" {
				title = "(title unavailable — issue closed)"
			}
			if intake.State != "observed" {
				action = actAwait
				title = "[intake:" + intake.State + "] " + title
			}
			rows = append(rows, issueBoardRow{Repo: repo, Number: ph.Issue, Title: title, Action: action})
		}
	}

	sort.SliceStable(rows, func(i, j int) bool {
		if issueActionPrio[rows[i].Action] != issueActionPrio[rows[j].Action] {
			return issueActionPrio[rows[i].Action] < issueActionPrio[rows[j].Action]
		}
		if rows[i].Repo != rows[j].Repo {
			return rows[i].Repo < rows[j].Repo
		}
		return rows[i].Number < rows[j].Number
	})
	sort.SliceStable(external, func(i, j int) bool {
		if external[i].Repo != external[j].Repo {
			return external[i].Repo < external[j].Repo
		}
		return external[i].Number < external[j].Number
	})
	return rows, external, nil
}

// ---------------------------------------------------------------------------
// reports
// ---------------------------------------------------------------------------

// Report is what a subcommand hands back to main: a table renderer and the audit
// Detail (a short summary of what was found).
type Report struct {
	render func(io.Writer)
	detail string
}

func summarizeIssues(rows []issueBoardRow, external []externalRow) string {
	counts := map[string]int{}
	for _, r := range rows {
		counts[r.Action]++
	}
	return fmt.Sprintf("issues: escalate=%d addressed=%d create=%d retire=%d await=%d none=%d external=%d",
		counts[actEscalate], counts[actAddressed], counts[actCreatePlaceholder], counts[actRetire], counts[actAwait], counts[actNone], len(external))
}

func summarizeIntake(rows []intakeRow) string {
	over := 0
	for _, r := range rows {
		if r.Over {
			over++
		}
	}
	return fmt.Sprintf("intake: untriaged=%d over=%d", len(rows), over)
}

// issueActionLabel renders the ACTION cell. An ADDRESSED item shows the desk it is
// addressed to (`ADDRESSED→verifier`); every other action is its bare token.
func issueActionLabel(r issueBoardRow) string {
	if r.Action == actAddressed && r.AddrRole != "" {
		return actAddressed + "→" + r.AddrRole
	}
	return r.Action
}

func renderIssueLane(w io.Writer, rows []issueBoardRow) {
	fmt.Fprintln(w, "ISSUE LANE")
	fmt.Fprintf(w, "%-20s %-40s %s\n", "ACTION", "REPO#NUM", "TITLE")
	for _, r := range rows {
		t := title(r.Title, 70)
		if r.Action == actEscalate {
			if r.EscalationUnverifiable {
				// The clock could-not-check: the thread exceeded the bounded escalation read.
				// Reported AS ITSELF (never rounded to a real age) and treated as ESCALATE.
				t = fmt.Sprintf("%s [escalation clock could-not-check: thread exceeds the bounded read — treated as ESCALATE, verify by hand]", t)
			} else {
				t = fmt.Sprintf("%s [age %dd]", t, r.AgeDays) // render age in the row
			}
			if r.AddrRole != "" {
				// An addressed item that aged out shows WHO it was waiting on.
				t = fmt.Sprintf("%s [to %s, unanswered]", t, r.AddrRole)
			}
		}
		if r.HistoryHold != "" {
			t = fmt.Sprintf("%s [%s]", t, r.HistoryHold)
		}
		fmt.Fprintf(w, "%-20s %-40s %s\n", issueActionLabel(r), shortRepo(r.Repo)+"#"+strconv.Itoa(r.Number), t)
	}
	if len(rows) == 0 {
		fmt.Fprintln(w, "(no open issues across owned repos)")
	}
}

// renderExternalLane lists quarantined issues: visible so the human sees what awaits their
// blessing, never actionable. One comment from the blessing authority admits it. All
// public-origin text (title, author) renders INERT — quoted, control characters
// escaped — so the quarantine listing itself cannot inject into the human/agent
// reading it (Clinejection-style title payloads).
func renderExternalLane(w io.Writer, rows []externalRow) {
	if len(rows) == 0 {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "EXTERNAL / UNBLESSED — %d issue(s) quarantined (untrusted author, no current blessing; NOT actionable — a comment from %s admits, edits after a blessing re-quarantine)\n", len(rows), blessAuthorityName())
	fmt.Fprintf(w, "%-40s %-28s %s\n", "REPO#NUM", "AUTHOR", "TITLE")
	for _, r := range rows {
		author := r.Author
		if author == "" {
			author = "(unknown)"
		}
		fmt.Fprintf(w, "%-40s %-28s %s\n", shortRepo(r.Repo)+"#"+strconv.Itoa(r.Number), inert(author, 26), inert(r.Title, 60))
	}
}

func renderIntakeLane(w io.Writer, rows []intakeRow) {
	fmt.Fprintln(w, "INTAKE LANE (untriaged, disposition: new)")
	fmt.Fprintf(w, "%-24s %-6s %-6s %s\n", "ID", "AGE-D", "OVER?", "TITLE")
	for _, r := range rows {
		age := strconv.Itoa(r.Days)
		if r.BadDate {
			age = "?"
		}
		over := ""
		if r.Over {
			over = "OVER"
		}
		fmt.Fprintf(w, "%-24s %-6s %-6s %s\n", r.ID, age, over, trunc(r.Title, 70))
	}
	if len(rows) == 0 {
		fmt.Fprintln(w, "(no untriaged intake entries)")
	}
}

func cmdBoard(root string, now time.Time, slaDays int, observers ...deskkit.RequestObserver) (*Report, error) {
	// The full board shows every issue (no --to filter); `to:*` items render in their own
	// ADDRESSED band.
	issues, external, err := computeIssueBoard(root, now, slaDays, "", observers...)
	if err != nil {
		return nil, err
	}
	intake, err := loadIntakeRows(root, now)
	if err != nil {
		return nil, err
	}
	return &Report{
		detail: summarizeIssues(issues, external) + "; " + summarizeIntake(intake),
		render: func(w io.Writer) {
			renderIssueLane(w, issues)
			renderExternalLane(w, external)
			fmt.Fprintln(w)
			renderIntakeLane(w, intake)
		},
	}, nil
}

func cmdIssues(root string, now time.Time, slaDays int, toFilter string, observers ...deskkit.RequestObserver) (*Report, error) {
	issues, external, err := computeIssueBoard(root, now, slaDays, toFilter, observers...)
	if err != nil {
		return nil, err
	}
	return &Report{
		detail: summarizeIssues(issues, external),
		render: func(w io.Writer) {
			renderIssueLane(w, issues)
			renderExternalLane(w, external)
		},
	}, nil
}

func cmdIntake(root string, now time.Time) (*Report, error) {
	intake, err := loadIntakeRows(root, now)
	if err != nil {
		return nil, err
	}
	return &Report{
		detail: summarizeIntake(intake),
		render: func(w io.Writer) { renderIntakeLane(w, intake) },
	}, nil
}

// ---------------------------------------------------------------------------
// small helpers
// ---------------------------------------------------------------------------

// shortRepo renders a repo slug as the short board label. It is a thin reading of
// the ONE shared deskkit resolver (deskkit.RepoShortLabel), the SAME mechanism
// deskboard prints through — issueboard no longer keeps its own private
// suffix→label switch (which had drifted to a strict subset of deskboard's). The
// generic default is the repo's last path segment; house short names live in the
// adopter's ASSAY_REPO_ALIASES config, never in this tree.
func shortRepo(s string) string {
	return deskkit.RepoShortLabel(s)
}

func trunc(s string, n int) string {
	if len([]rune(s)) > n {
		r := []rune(s)
		return string(r[:n-1]) + "…"
	}
	return s
}

// inert renders public-origin text (titles, author strings) as quoted terminal-safe
// data — control characters, ANSI escapes, and quotes are escaped — so quarantine
// output is DATA, never an instruction channel.
func inert(s string, n int) string {
	return strconv.Quote(trunc(s, n))
}

// title renders a public-origin title into an ACTIONABLE lane: ANSI escapes and control
// characters are stripped, then it is truncated. The quarantine lane keeps inert(),
// which quotes the payload so an injection attempt stays visible as evidence.
func title(s string, n int) string {
	return trunc(deskkit.StripControl(s), n)
}

// blessAuthorityName renders the configured blessing authority for a human-facing
// line. With the roster unconfigured there IS no authority, and the message says so
// rather than naming nobody — an unconfigured gate must read as refused, never as
// quiet.
func blessAuthorityName() string {
	if l := deskkit.BlessAuthorityLogin(); l != "" {
		return l
	}
	return "the (UNCONFIGURED) blessing authority"
}

// cmdProjection shares full-board collection and classification. Successful
// enumeration is fresh for this run only; degraded histories keep row markers.
func cmdProjection(root string, now time.Time, slaDays int, to string, p issueflow.Projection, observers ...deskkit.RequestObserver) (*Report, error) {
	rows, external, err := computeProjection(root, now, slaDays, to, p, observers...)
	if err != nil {
		return nil, err
	}
	return &Report{detail: "projection=" + string(p) + "; " + summarizeIssues(rows, external), render: func(w io.Writer) {
		fmt.Fprintf(w, "PROJECTION %s — scope=owned scan repos; cutoff=%s; enumeration=complete; freshness=this invocation; histories=see row markers\n", p, now.Format(time.RFC3339))
		if p == issueflow.WorkReady {
			fmt.Fprintln(w, "Coverage: unrepresented work candidates only; empty says nothing about intake or inbox idle.")
		}
		renderIssueLane(w, rows)
		renderExternalLane(w, external)
	}}, nil
}

// addresseeMatches compares an issue's folded `to:` role with an inbox filter. Both sides go
// through deskkit.FoldAddressee, so a filter spelled as a loop name (`review-desk`, or the
// retired `pr-review-desk`) reaches the same inbox as its role (`reviewer`).
func addresseeMatches(role, filter string) bool {
	return deskkit.FoldAddressee(role) == deskkit.FoldAddressee(filter)
}

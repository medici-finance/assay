package main

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// demands are what a brief asks of whoever dispatches it. One that cannot be parsed has the strictest.
type demands struct {
	id, execTier, gate string
	decision           int
	parsed             bool
}

func issueNumber(v string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(v, "#"))
	if err != nil {
		return 0
	}
	return max(n, 0)
}

func lineField(block, key string) string {
	m := regexp.MustCompile(`(?m)^` + key + `:[ \t]*(.*)$`).FindStringSubmatch(block)
	if m == nil {
		return ""
	}
	v, _, _ := strings.Cut(m[1], " #")
	return strings.Trim(strings.TrimSpace(v), `"'`)
}

// readBrief gives the text of the brief, "" for none that can be read.
func (o *options) readBrief() string {
	if strings.TrimSpace(o.brief) == "" {
		return ""
	}
	raw, _ := os.ReadFile(o.briefPath())
	return string(raw)
}

func (o *options) briefPath() string {
	if filepath.IsAbs(o.brief) {
		return o.brief
	}
	return filepath.Join(o.root, o.brief)
}

func demandsOf(text string) (d demands) {
	front, _, err := briefdoc.Split(text)
	if err != nil || front == "" {
		return d
	}
	f, err := briefdoc.ParseFields(front)
	if err != nil {
		return demands{gate: "human", execTier: "strong", id: lineField(front, "brief"),
			decision: issueNumber(lineField(front, "decision-issue"))}
	}
	return demands{f.Values["brief"], f.Values["exec-tier"], strings.ToLower(f.Values["gate"]),
		issueNumber(f.Values["decision-issue"]), true}
}

// gatesHuman reads the gate of a brief for the decision step; a brief it cannot parse is gated.
func (o *options) gatesHuman() bool {
	block, _, err := briefdoc.Split(o.readBrief())
	if err != nil {
		return true
	}
	f, err := briefdoc.ParseFields(block)
	return err != nil || strings.EqualFold(f.Values["gate"], "human")
}

func field(front, key string) string {
	f, err := briefdoc.ParseFields(front)
	if err != nil {
		return ""
	}
	return f.Values[key]
}

// shown is the brief as messages name it.
func (o *options) shown() string {
	if strings.TrimSpace(o.briefShown) != "" {
		return o.briefShown
	}
	return o.brief
}

func (o *options) label() string { return cmp.Or(strings.TrimSpace(o.briefShown), o.brief) }

// findBrief locates --brief, which is absolute or below one of the two roots.
func (o *options) findBrief() error {
	given := strings.TrimSpace(o.brief)
	if given == "" {
		return nil
	}
	path := ""
	if filepath.IsAbs(given) {
		path = given
	}
	for _, base := range []string{o.root, o.claimRoot} {
		if p := filepath.Join(base, filepath.FromSlash(given)); path == "" && strings.TrimSpace(base) != "" && exists(p) {
			path = p
		}
	}
	if !exists(path) {
		return refuse(stepClaim, "--brief %q does not resolve to a file (absolute, or relative to --root, then to "+
			"--claim-root). Its human gate and its deliverable repo cannot be read, so nothing is dispatched "+
			"on it. Nothing was claimed.", o.brief)
	}
	o.brief, o.briefShown = absolute(path), given
	if rel, err := filepath.Rel(absolute(o.root), o.brief); err != nil || strings.HasPrefix(rel, "..") {
		o.briefShown = o.brief
	}
	return nil
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func absolute(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// briefID is the brief an item key names, "" for a key that names none.
func briefID(item string) string {
	s := strings.TrimSpace(item)
	s = strings.Trim(s[strings.LastIndex(s, ":")+1:], "/")
	if strings.Contains(s, "/") {
		return s
	}
	parts := strings.Split(s, "--")
	if n := len(parts); n >= 2 && parts[n-2] != "" && parts[n-1] != "" {
		return parts[n-2] + "/" + parts[n-1]
	}
	return ""
}

// issueOf is the issue an item key names, 0 for none.
func issueOf(item string) int {
	s := strings.TrimSpace(item)
	s = s[strings.LastIndex(s, ":")+1:]
	if i := strings.LastIndex(s, "--"); i >= 0 {
		s = s[i+2:]
	}
	digits, ok := strings.CutPrefix(strings.Trim(s, "/"), "issue-")
	n, err := strconv.Atoi(digits)
	if !ok || err != nil {
		return 0
	}
	return max(n, 0)
}

func keyRefusal(item, format string, a ...any) error {
	return refuse(stepClaim, "could-not-check: item key %q names a brief but none resolved (%s); the human gate was not "+
		"read, so nothing is dispatched on it. Nothing was claimed. Check the item key and its stream directory.",
		item, fmt.Sprintf(format, a...))
}

// keyBrief finds the brief that the item key names, in the stream directories of the two roots.
func (o *options) keyBrief() (path, shown string, err error) {
	stream, num, bad := outcome.SplitBrief(briefID(o.item))
	if bad != nil {
		return "", "", nil
	}
	rel, prefix := filepath.Join("docs", "streams", stream), "brief-"+num+"-"
	var tried, bases []string
	for _, base := range []string{o.root, o.claimRoot} {
		if strings.TrimSpace(base) == "" || slices.Contains(bases, absolute(base)) {
			continue
		}
		base = absolute(base)
		bases = append(bases, base)
		dir := filepath.Join(base, rel)
		tried = append(tried, filepath.Join(dir, prefix+"*.md"))
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", "", keyRefusal(o.item, "%s cannot be read (%v)", dir, err)
		}
		var found []string
		for _, e := range entries {
			if n := e.Name(); !e.IsDir() && strings.HasPrefix(n, prefix) && strings.HasSuffix(n, ".md") {
				found = append(found, filepath.Join(dir, n))
			}
		}
		if len(found) == 0 {
			continue
		}
		if len(found) > 1 {
			return "", "", keyRefusal(o.item, "more than one brief matches (%s)", strings.Join(found, ", "))
		}
		p := found[0]
		if fi, err := os.Lstat(p); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return "", "", keyRefusal(o.item, "%s is a symlink; the key-named brief must be a regular file", p)
		}
		if _, err := os.ReadFile(p); err != nil {
			return "", "", keyRefusal(o.item, "%s cannot be read (%v)", p, err)
		}
		shown = p
		if base == absolute(o.root) {
			shown = filepath.ToSlash(filepath.Join(rel, filepath.Base(p)))
		}
		return p, shown, nil
	}
	return "", "", keyRefusal(o.item, "no file matches; tried %s", strings.Join(tried, ", then "))
}

// namedBrief checks that --brief declares the id the item key names, and gives what it demands.
func (o *options) namedBrief() (d demands, id string, err error) {
	d = demandsOf(o.readBrief())
	id = briefID(o.item)
	if _, _, err := outcome.SplitBrief(id); err != nil {
		return d, "", nil
	}
	if o.brief != "" && (!d.parsed || workref.CanonicalBriefID(d.id) != id) {
		return d, "", refuse(stepClaim, "--brief %q must declare a valid brief ID matching %s. Nothing was claimed.", o.label(), id)
	}
	return d, id, nil
}

// admitBrief holds the brief given against the one its tracking tree holds, and the tier against what it demands.
func (p *plan) admitBrief(o *options, d demands, id string) error {
	if id != "" && o.brief == "" && p.dl.crossBrief {
		tracking, terr := os.Stat(p.dl.trackingRoot)
		delivery, derr := os.Stat(o.root)
		if terr != nil || derr != nil || os.SameFile(tracking, delivery) {
			return keyRefusal(o.item, "key-only split delivery needs --claim-root to name a tracking checkout distinct from --root")
		}
	}
	split := p.dl.crosses(o.root)
	if id != "" && (o.brief != "" || split) {
		look := *o
		if split {
			look.root, look.claimRoot = p.dl.trackingRoot, ""
		}
		path, shown, err := look.keyBrief()
		if err != nil {
			return err
		}
		if look.root != o.root {
			shown = path
		}
		p.keyBrief, p.keyShown = path, shown
		own := demandsOf(p.gated(o).readBrief())
		if path == "" || !own.parsed || workref.CanonicalBriefID(own.id) != id {
			return keyRefusal(o.item, "cannot verify the canonical brief for %s", id)
		}
		if o.brief != "" && (d.gate != own.gate || cmp.Or(d.execTier, "any") != cmp.Or(own.execTier, "any")) {
			return refuse(stepClaim, "--brief %q must match the canonical gate and exec-tier for %s. Nothing was claimed.", o.label(), id)
		}
		d, p.gateHuman = own, own.gate == "human"
		o = p.sourced(o)
	}
	if o.brief == "" {
		return nil
	}
	vocabulary := strings.Join(change.Tiers, "|")
	tier, wants := canonicalTier(o.tier), canonicalTier(cmp.Or(strings.Trim(strings.TrimSpace(d.execTier), `"'`), "any"))
	switch {
	case tier == "":
		note("tier check: dispatch tier %q is outside the tier vocabulary (%s) (brief %s) — not compared; dispatching at --tier %s.",
			o.tier, vocabulary, o.label(), o.tier)
	case wants == "":
		note("tier check: brief exec-tier %q is outside the tier vocabulary (%s) (brief %s) — not compared; dispatching at --tier %s.",
			d.execTier, vocabulary, o.label(), o.tier)
	case slices.Index(change.Tiers, tier) < slices.Index(change.Tiers, wants):
		return refuse(stepClaim, "brief %s declares `exec-tier: %s`, which is stricter than this dispatch's --tier %s. "+
			"Nothing was claimed and no worktree was created. Dispatch it with --tier %s from a session that "+
			"can launch that tier, or leave it for one.", o.label(), d.execTier, o.tier, d.execTier)
	}
	return nil
}

// canonicalTier is the tier a spelling means, "" for none.
func canonicalTier(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	if !slices.Contains(change.Tiers, t) {
		return ""
	}
	return t
}

// gated is the dispatch with the brief that its key names, sourced only when none was given.
func (p *plan) gated(o *options) *options {
	c := *o
	if p.keyBrief != "" {
		c.brief, c.briefShown = p.keyBrief, p.keyShown
	}
	return &c
}

func (p *plan) sourced(o *options) *options {
	if o.brief != "" {
		return o
	}
	return p.gated(o)
}

const (
	decisionLabel = "needs-decision"
	decidedLabel  = "human-decided"
)

func hasLabel(labels []string, want string) bool {
	return slices.ContainsFunc(labels, func(l string) bool { return is(l, want) })
}

type rulingState int

const (
	rulingUnknown rulingState = iota
	rulingRecorded
	rulingMissing
)

// itemRuling says whether the ratifying identity has written on an item since its decision label was applied. The error is
// for what could not be read.
func itemRuling(f forge.Forge, repo forge.Repo, n int, isChange bool) (state rulingState, events, trust error) {
	labels, writings := f.ListIssueLabelEvents, f.IssueTrustEvents
	if isChange {
		labels, writings = f.ListLabelEvents, f.PRTrustEvents
	}
	history, err := labels(repo, n)
	if err != nil {
		return rulingUnknown, err, nil
	}
	said, err := writings(repo, n)
	if err != nil {
		return rulingUnknown, nil, err
	}
	var applied time.Time
	for _, e := range history {
		if !is(e.Name, decisionLabel) {
			continue
		}
		applied = time.Time{}
		if !e.Removed {
			if applied, err = time.Parse(time.RFC3339, e.CreatedAt); err != nil {
				return rulingUnknown, nil, nil
			}
		}
	}
	if applied.IsZero() || said == nil {
		return rulingUnknown, nil, nil
	}
	for _, e := range said.Events {
		if kit.IsBlessAuthorityID(e.Author, e.AuthorID) && e.CreatedAt.After(applied) {
			return rulingRecorded, nil, nil
		}
	}
	if !said.Complete {
		return rulingUnknown, nil, nil
	}
	return rulingMissing, nil, nil
}

var decisionMark = regexp.MustCompile(forge.DecisionGatePrefix + `:\s*([^\s>]+)`)

// decisionIssue finds the decision issue of a brief that does not name one, by the mark in its body.
func decisionIssue(f forge.Forge, repo forge.Repo, id string) (n int, why string) {
	if id = strings.TrimSpace(id); id == "" {
		return 0, ""
	}
	spellings := []string{id}
	if other := ruling.OtherSpelling(id); other != "" {
		spellings = append(spellings, other)
	}
	names := func(body string, any []string) bool {
		return slices.ContainsFunc(decisionMark.FindAllStringSubmatch(body, -1), func(m []string) bool { return slices.Contains(any, m[1]) })
	}
	var found []int
	for _, s := range spellings {
		hits, err := f.SearchIssues(repo, forge.SearchIssuesInput{DecisionGateMarkers: true, DecisionGateBrief: s})
		if err != nil {
			return 0, forge.DecisionSearchUnknown(repo, id, err)
		}
		for _, h := range hits {
			if names(h.Body, []string{s}) && !slices.Contains(found, h.Number) {
				found = append(found, h.Number)
			}
		}
	}
	slices.Sort(found)
	for _, n := range found {
		issue, err := f.GetIssue(repo, n)
		if err != nil || issue == nil {
			return 0, "a candidate decision issue " + ref(repo.Slug(), n) + " for " + id + " could not be read"
		}
		if names(issue.Body, spellings) {
			return n, ""
		}
	}
	return 0, ""
}

func ref(repo string, n int) string { return repo + "#" + strconv.Itoa(n) }

// awaitsRuling says whether a brief's open decision issue has no ruling yet, or why that is not known.
func awaitsRuling(f forge.Forge, repo forge.Repo, d demands) (n int, waiting bool, unknown string) {
	if n = d.decision; n == 0 {
		if n, unknown = decisionIssue(f, repo, d.id); n == 0 {
			return 0, false, unknown
		}
	}
	at := ref(repo.Slug(), n)
	issue, err := f.GetIssue(repo, n)
	if err != nil || issue == nil {
		return n, false, "decision issue " + at + " could not be read"
	}
	if !is(issue.State, "open") || !hasLabel(issue.Labels, decisionLabel) || hasLabel(issue.Labels, decidedLabel) {
		return n, false, ""
	}
	if kit.BlessAuthorityLogin() == "" {
		return n, false, "decision issue " + at + " is open and no ratifying identity is configured to read its ruling"
	}
	state, events, trust := itemRuling(f, repo, n, false)
	switch {
	case events != nil:
		return n, false, "decision issue " + at + "'s label history could not be read"
	case trust != nil:
		return n, false, "decision issue " + at + "'s comments could not be read"
	case state == rulingUnknown:
		return n, false, "whether a ruling is recorded on decision issue " + at + " could not be read"
	}
	return n, state == rulingMissing, ""
}

// decisionHold refuses a fresh implementation of a brief whose human decision is still open.
func (p *plan) decisionHold(o *options) error {
	if o.kit != "worker" || o.pr != 0 || !p.gateHuman || strings.TrimSpace(o.brief) == "" || !readable(o.briefPath()) {
		return nil
	}
	pass := func(why string) error {
		note("decision hold: %s — dispatching; the human gate still binds approval.", why)
		return nil
	}
	repo := cmp.Or(strings.TrimSpace(p.decisionRepo), strings.TrimSpace(p.repo))
	if !kit.ValidRepoSlug(repo) || !kit.ValidRepoSlug(p.repo) {
		return pass("could not resolve the repository the brief's decision issue lives in")
	}
	f, r, err := openForge(repo, dispatcherRole)
	if err != nil {
		return pass("could not reach the forge to read the brief's decision issue")
	}
	n, waiting, unknown := awaitsRuling(f, r, demandsOf(o.readBrief()))
	if unknown != "" {
		return pass(unknown)
	}
	if !waiting {
		return nil
	}
	return kit.Refusedf("dispatch HELD on an unruled decision — step %s: brief %s is `gate: human` and its decision issue %s#%d is "+
		"open, carries `%s`, and has no ruling recorded since that label was applied. Nothing was claimed and no worktree was "+
		"created; this is a delay, not a verdict. Dispatch again once the ruling is recorded on %s#%d.",
		stepClaim, o.label(), r.Slug(), n, decisionLabel, r.Slug(), n)
}

func readable(path string) bool { _, err := os.ReadFile(path); return err == nil }

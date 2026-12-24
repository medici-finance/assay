package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// The issues a person is asked to answer: a decision, a sign-off, a missing brief, a board nobody has written lately.

const (
	cardDecision   = "decision"
	cardAcceptance = "verification-acceptance"
	cardMark       = "<!-- assay-card: "
	signer         = "human:reviewer"
	onGitHub       = "https://github.com/"
)

var (
	decisionMarkerRe = regexp.MustCompile(`<!-- needs-decision: [^>]*? -->`)
	owedMarkerRe     = regexp.MustCompile(`<!-- authoring-owed: [^>]*? -->`)
	gateMarkerRe     = regexp.MustCompile(`<!-- verify-gate: [^>]*? -->`)
)

// gateCard ties an issue to the brief it is about, and to the exact text that was put to the reader.
type gateCard struct {
	Schema         string `json:"schema"`
	Purpose        string `json:"purpose"`
	Brief          string `json:"brief"`
	Local          string `json:"local"`
	Repository     string `json:"repository,omitempty"`
	ID             string `json:"id,omitempty"`
	Version        int    `json:"version"`
	SourceRevision string `json:"source_revision,omitempty"`
	SourceURL      string `json:"source_url,omitempty"`
	VerifyRevision string `json:"verification_revision,omitempty"`
	VerifyURL      string `json:"verification_url,omitempty"`
	DecisionURL    string `json:"decision_url,omitempty"`
	AcceptanceURL  string `json:"acceptance_url,omitempty"`
	Unavailable    string `json:"could_not_check,omitempty"`
}

// refError is a reference that could not be turned into a brief of this tree.
type refError struct {
	unchecked bool // rather than refused
	why       string
}

func (e *refError) Error() string { return e.why }

// ownAlias is the short name the registry gives this tree.
func (v *View) ownAlias() (string, error) {
	m := migration{root: v.root}
	err := m.readRegistry()
	return m.self, err
}

// localRef turns any spelling of a brief of this tree into <stream>/<NN>, and refuses one of another tree.
func (v *View) localRef(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	p := strings.Split(ref, ":")
	var cell, alias, local string
	switch {
	case refInRepoBrief.MatchString(ref):
		return ref, nil
	case refCrossCellBrief.MatchString(ref):
		cell, alias, local = p[0], p[1], p[2]
	case refCrossRepoBrief.MatchString(ref):
		alias, local = p[0], p[1]
	default:
		c, a, stream, num, ok := splitGlobalID(ref)
		if !ok {
			return ref, nil
		}
		cell, alias, local = c, a, stream+"/"+num
	}
	bad := func(unchecked bool, format string, a ...any) (string, error) {
		return "", &refError{unchecked, fmt.Sprintf(format, a...)}
	}
	reg, err := v.aliases()
	if err != nil {
		return bad(true, "ref %q names repo alias %q but the alias registry cannot be read: %v", ref, alias, err)
	}
	if reg == nil {
		return bad(true, "ref %q names repo alias %q but this tree carries no %s — the alias cannot be resolved, and it is never guessed", ref, alias, registryFile)
	}
	entry, known := reg.Repos[alias]
	if !known {
		return bad(false, "ref %q names repo alias %q, which is not in %s — refusing to guess which repo it means; nothing was flipped", ref, alias, registryFile)
	}
	if cell != "" && cell != reg.Cell {
		return bad(false, "ref %q names cell %q, but this tree's %s is cell %q — a cross-cell item closes in its own cell; nothing was flipped", ref, cell, registryFile, reg.Cell)
	}
	self, err := v.ownAlias()
	if err != nil {
		return bad(true, "ref %q names repo alias %q, but this tree's own alias cannot be determined: %v", ref, alias, err)
	}
	if alias != self {
		named := func(repo string, unpublished bool) string {
			if unpublished || repo == "" {
				return "repo unpublished in this registry"
			}
			return repo
		}
		own := reg.Repos[self]
		return bad(false, "ref %q resolves through %s to alias %q (%s), but this tree is alias %q (%s) — a cross-repo item closes in the tree of the repo that tracks it, never here; nothing was flipped", ref, registryFile, alias, named(entry.Repo, entry.Unpublished), self,
			named(own.Repo, own.Unpublished))
	}
	return local, nil
}

// cardIdentity is the brief's full id and its id in this tree.
func (v *View) cardIdentity(c Card) (full, local string, err error) {
	if local, err = v.localRef(c.File.Brief); err != nil {
		return "", "", err
	}
	if local != filepath.Base(filepath.Dir(c.File.Path))+"/"+c.Num || !refInRepoBrief.MatchString(local) {
		return "", "", errors.New("card identity does not match brief path")
	}
	reg, err := v.aliases()
	if err != nil {
		return "", "", err
	}
	if reg == nil {
		return local, local, nil
	}
	self, err := v.ownAlias()
	if err != nil {
		return "", "", err
	}
	return reg.Cell + ":" + self + ":" + strings.Replace(local, "/", ":", 1), local, nil
}

// settledHead is the commit checked out, or "" where replaced objects or the caller's settings could show something else.
func (v *View) settledHead() string {
	if !v.settled() {
		return ""
	}
	return v.git.line("rev-parse", "--verify", "HEAD")
}

func (v *View) settled() bool {
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_REPLACE_REF_BASE", "GIT_GRAFT_FILE"} {
		if _, set := os.LookupEnv(k); set {
			return false
		}
	}
	common := v.git.line("rev-parse", "--path-format=absolute", "--git-common-dir")
	grafts, err := os.ReadFile(filepath.Join(common, "info", "grafts"))
	return (err == nil || os.IsNotExist(err)) && strings.TrimSpace(string(grafts)) == "" && v.git.line("for-each-ref", "refs/replace/") == ""
}

func (v *View) gateCard(c Card, purpose string) (g gateCard) {
	g = gateCard{Schema: "gate-card/v1", Purpose: purpose, Repository: v.cfg.HomeRepo, ID: c.File.ID, Version: max(c.File.Version, 1)}
	var err error
	if g.Brief, g.Local, err = v.cardIdentity(c); err != nil {
		g.Unavailable = "brief identity unresolved"
		return g
	}
	if g.Repository == "" {
		if reg, err := v.aliases(); err == nil && reg != nil {
			if self, err := v.ownAlias(); err == nil && !reg.Repos[self].Unpublished {
				g.Repository = reg.Repos[self].Repo
			}
		}
	}
	rel, head := v.rel(c.File.Path), v.settledHead()
	g.Unavailable = "source revision unavailable or brief differs from HEAD"
	if head != "" {
		was, wasErr := v.git.show(head, rel)
		now, nowErr := os.ReadFile(c.File.Path)
		if wasErr == nil && nowErr == nil && string(was) == string(now) {
			g.SourceRevision, g.Unavailable = head, ""
		}
	}
	if run, err := v.latestPass(c.File.Evidence); err == nil {
		g.VerifyRevision = run.sha
	}
	if g.Repository == "" {
		return g
	}
	base := onGitHub + g.Repository
	if g.SourceRevision != "" {
		g.SourceURL = base + "/blob/" + head + "/" + rel
	}
	if g.VerifyRevision != "" {
		g.VerifyURL = base + "/tree/" + g.VerifyRevision
	}
	search := func(label string) string {
		return base + "/issues?q=" + url.QueryEscape("is:issue label:"+label+" in:body \""+g.Local+"\"")
	}
	g.DecisionURL, g.AcceptanceURL = search(decisionLabel), search("verify-gate")
	if n := c.File.DecisionIssue; n > 0 {
		g.DecisionURL = fmt.Sprintf("%s/issues/%d", base, n)
	}
	return g
}

func (g gateCard) links(p *page) {
	raw, _ := json.Marshal(g)
	p.para("%s%s -->", cardMark, raw)
	p.para("**Card purpose:** `%s`. Related records remain separate; links grant no acceptance authority.", g.Purpose)
	if g.Brief != "" {
		p.para("**Canonical brief:** `%s` (revision %d).", g.Brief, g.Version)
	}
	for _, l := range [][2]string{{"Decision record (or search)", g.DecisionURL}, {"Verification acceptance records (search)", g.AcceptanceURL},
		{"Brief source revision", g.SourceURL}, {"Recorded verification revision (not acceptance)", g.VerifyURL}} {
		if l[1] != "" {
			p.line("- [%s](%s)", l[0], l[1])
		}
	}
	if g.Unavailable != "" {
		p.line("\nLink provenance: could-not-check — %s.", g.Unavailable)
	}
	p.section("%s", "A closed earlier decision does not satisfy verification. Final acceptance still requires the independent verification "+
		"prerequisite and the existing human-only close path. Combined decision/acceptance cards are not supported.")
}

type gateIssue struct {
	Card       gateCard `json:"card"`
	Brief      string   `json:"brief"`
	Title      string   `json:"title"`
	Labels     []string `json:"labels"`
	Marker     string   `json:"marker"`
	Body       string   `json:"body"`
	Adjudicate bool     `json:"adjudicationRoute,omitempty"`
}

func newGateIssue(card gateCard, c Card, label, marker, body string) gateIssue {
	return gateIssue{Card: card, Brief: c.File.Brief, Title: issueTitle(label+": "+c.File.Brief, c.File.Title),
		Labels: []string{label}, Marker: marker, Body: body}
}

func (bf *BriefFile) gateReasons() string {
	return strings.Join(slices.DeleteFunc(briefdoc.RiskKeys(), func(k string) bool { return bf.Risk[k] != "yes" }), ", ")
}

// whys say why a person is asked and why the work exists.
func (bf *BriefFile) whys(p *page, asked string) {
	for _, l := range [][2]string{{asked, bf.GateWhy}, {"Why this work exists", bf.Why}} {
		if why := strings.TrimSpace(l[1]); why != "" {
			p.para("> **%s:** %s", l[0], why)
		}
	}
	p.para("**Gate reason** — `gate: human` because these risk answers are `yes`: %s.", bf.gateReasons())
}

var mdLinkRe = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)

// pulls are the pull requests the brief's text links to.
func (bf *BriefFile) pulls() string {
	var links, seen []string
	for _, m := range mdLinkRe.FindAllStringSubmatch(bf.Body, -1) {
		if strings.Contains(m[2], "/pull/") && !in(m[2], seen...) {
			links, seen = append(links, m[0]), append(seen, m[2])
		}
	}
	return strings.Join(links, ", ")
}

func (v *View) briefLink(bf *BriefFile) string {
	return fmt.Sprintf("**Brief:** [%s](%s%s/blob/main/%s)", bf.Brief, onGitHub, v.cfg.HomeRepo, v.rel(bf.Path))
}

func (v *View) decisionBody(c Card, card gateCard, marker string) string {
	p, bf, status := &page{}, c.File, c.Row.Status
	reasons := bf.gateReasons()
	p.para("%s", marker)
	card.links(p)
	p.para("## Situation")
	p.WriteString(fmt.Sprintf("**%s** has been **%s** and is awaiting a human decision. This decision does not accept the later Verify results or mark the brief `done`.\n\n", bf.Title, status))
	bf.whys(p, "Why this needs your decision")
	p.para("## Options")
	p.para("### Option A: Sign off — accept the brief as-is")
	p.para("The brief proceeds through verification and eventually to `done`.")
	p.para("**Why we'd want it:** the proposed direction and documented risks are acceptable. " +
		"Verification results require their own independent check and final acceptance.")
	p.para("**What it limits or costs:** signing off on a human-gated brief means accepting the risks (%s) the brief documents. "+
		"Once accepted, the work enters the verification queue and moves toward irreversibility.", reasons)
	p.para("### Option B: Request changes")
	p.para("The brief is held at its current status (`%s`) until corrective work is done.", status)
	p.para("**Why we'd want it:** there are gaps in the implementation, evidence, or risk mitigation that need addressing before a human can sign off.")
	p.para("**What it limits or costs:** delays the brief and anything it unblocks. Each round trip adds latency to the delivery pipeline.")
	p.para("## What happens on each answer")
	p.line("| Answer | Effect |\n|--------|--------|")
	p.line("| Option A (sign off) | Brief can proceed to verification; a verify-gate issue will be filed at `verified` for the final done-close |")
	p.line("| Option B (request changes) | Brief stays at `%s`; implementer addresses feedback and resubmits for review |", status)
	if len(bf.Unblocks) > 0 {
		p.line("\n**Blocked by this brief:** %s", strings.Join(bf.Unblocks, ", "))
	}
	p.section("## Links")
	p.line("- %s", v.briefLink(bf))
	if prs := bf.pulls(); prs != "" {
		p.line("- **PR:** %s", prs)
	}
	for _, l := range [][2]string{{"Recorded results (Evidence)", bf.Evidence}, {"Verify", bf.Verify}} {
		if text := strings.TrimSpace(l[1]); text != "" {
			p.section("### %s", l[0])
			p.line("%s", text)
		}
	}
	p.section("### Decider")
	p.line("Close this issue with a comment stating the chosen option (A or B). Only a verified human account is honored.")
	return p.String()
}

// gateIssues opens the streams, reads what is filed already, and collects one issue per brief that lacks one, in order.
func (v *View) gateIssues(markers string, read func(string) (map[string]bool, error), issue func(c Card, filed map[string]bool) (gateIssue, bool)) int {
	if err := v.open(false); err != nil {
		return failed(1, err)
	}
	filed, err := read(markers)
	if err != nil {
		return failed(1, err)
	}
	return emitIndented(v.collect(filed, issue))
}

func (v *View) collect(filed map[string]bool, issue func(c Card, filed map[string]bool) (gateIssue, bool)) []gateIssue {
	out := []gateIssue{}
	for c := range v.cards(v.streams) {
		if c.File.Gate != "human" || c.Num == "" || c.Row == nil {
			continue
		}
		if it, ok := issue(c, filed); ok {
			out = append(out, it)
		}
	}
	slices.SortStableFunc(out, func(a, b gateIssue) int { return strings.Compare(a.Brief, b.Brief) })
	return out
}

// DecisionIssues prints an issue for each finished human-gated brief whose decision nobody was asked for.
func (v *View) DecisionIssues(markers string) int {
	read := func(path string) (map[string]bool, error) { return marked(path, "", decisionMarkerRe) }
	return v.gateIssues(markers, read, func(c Card, filed map[string]bool) (it gateIssue, ok bool) {
		marker := "<!-- needs-decision: " + c.File.Brief + " -->"
		if c.File.DecisionIssue != 0 || !in(c.Row.Status, "implemented", "verified") || filed[marker] {
			return it, false
		}
		card := v.gateCard(c, cardDecision)
		return newGateIssue(card, c, decisionLabel, marker, v.decisionBody(c, card, marker)), true
	})
}

type owedIssue struct {
	Doc    string   `json:"doc"`
	Title  string   `json:"title"`
	Labels []string `json:"labels"`
	Marker string   `json:"marker"`
	Body   string   `json:"body"`
}

// OwedIssues prints an issue for each approved document no brief works from.
func (v *View) OwedIssues(markers string) int {
	if err := v.open(false); err != nil {
		return failed(1, err)
	}
	filed, err := marked(markers, "owed ", owedMarkerRe)
	if err != nil {
		return failed(1, err)
	}
	headers, _ := v.lifecycleDocs()
	out, sources := []owedIssue{}, v.sources()
	for _, h := range headers {
		marker := "<!-- authoring-owed: " + h.Rel + " -->"
		if h.State != "approved" || cites(sources, h.Rel) || filed[marker] {
			continue
		}
		p := &page{}
		p.para("%s", marker)
		p.para("## Authoring owed")
		p.para("**`%s`** is **approved** (the plan of record) but no brief's `sources:` frontmatter dereferences its path, "+
			"so brief-authoring against it is **owed** (spec/lifecycle-v1.md §8.5).", h.Rel)
		if h.RoutesTo != "" {
			p.para("It routes into **`%s`** (`**Routes-to:**`).", h.RoutesTo)
		}
		p.para("## What closes this")
		p.para(strings.TrimSuffix("Author at least one brief whose `sources:` frontmatter contains the repo-relative path `%s`. Once a brief cites the path, the document is **routed** (§8.4) and this issue's condition no longer holds — a re-run of the emitter files nothing.\n\n", "\n\n"), h.Rel)
		p.para("%s", strings.TrimSuffix("This issue does not judge WHICH stream the work belongs in, nor auto-author the brief; it only records that the approved→authored edge is open.\n\n", "\n\n"))
		p.para("## Links")
		if repo := v.cfg.HomeRepo; repo != "" {
			p.line("- **Document:** [`%s`](%s%s/blob/main/%s)", h.Rel, onGitHub, repo, h.Rel)
		} else {
			p.line("- **Document:** `%s`", h.Rel)
		}
		p.line("- **Convention:** `spec/lifecycle-v1.md` §8 (the spec/scoping-doc lifecycle)")
		out = append(out, owedIssue{h.Rel, capped("authoring-owed: " + h.Rel + " — approved spec has no brief"), []string{"authoring-owed"}, marker, p.String()})
	}
	return emitIndented(out)
}

type frozenIssue struct {
	Title  string   `json:"title"`
	Labels []string `json:"labels"`
	Marker string   `json:"marker"`
	Body   string   `json:"body"`
}

// Watchdog asks only when the board was last written, never what it says.
func (v *View) Watchdog() int {
	const cadence, marker = 48 * time.Hour, "<!-- board-freeze -->"
	board := filepath.Join(v.root, "STATUS.md")
	var at time.Time
	if c := v.git.lastCommit("STATUS.md"); c != nil {
		at = time.Unix(c.unix, 0)
	} else if info, err := os.Stat(board); err != nil {
		fmt.Fprintln(os.Stderr, "statusgen: watchdog could-not-check:", err)
		return 2
	} else {
		at = info.ModTime()
	}
	old := v.now.Sub(at)
	if old <= cadence {
		return 0
	}
	age := fmt.Sprintf("%.1f days", old.Hours()/24)
	fmt.Fprintf(os.Stderr, "BOARD FROZEN — %s last regenerated %s ago (threshold: 2× regen cadence = %s). The board may look healthy and be stale.\n", board, age, "2.0 days")
	p := &page{}
	p.para("%s", marker)
	p.para("## BOARD FROZEN — the streams board is stale")
	p.para("**%s** has not been successfully regenerated for **%s** — beyond the 2× regen-cadence threshold (%s).", board, age, "2.0 days")
	p.WriteString("A frozen board keeps *looking* healthy while every stall / WAITING-ON-OPERATOR / STUCK signal it should surface is stale and invisible. The verdict above is a pure function of WHEN the board was last written, never WHAT it says — so \"the content reads fine\" is not evidence against this alarm.\n\n")
	p.para("### What to check")
	p.WriteString("1. The regen job (STATUS.md's single writer) — a single statusgen PROBLEM aborts the whole write and freezes the board silently.\n")
	p.WriteString("2. The board sources (`docs/streams/**`) — fix the PROBLEM the regen reports, and the next successful regen clears this alarm.\n\n")
	p.WriteString("Close this issue only after a successful regen has rewritten the board; this marker is the idempotency key — a persistent freeze updates THIS issue rather than filing another.\n")
	emitIndented([]frozenIssue{{"BOARD FROZEN — STATUS.md is stale (" + age + " since last successful regen)", []string{"board-freeze"}, marker, p.String()}})
	return 1
}

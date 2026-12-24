package board

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// A verified gate:model brief is closed by the reviewer App: it goes to done when the pull request that delivered it
// carries that App's approval at the commit that was merged.

const (
	closeUnchecked = iota
	closeRefused
	closeDone
)

// closing is what came of one brief.
type closing struct {
	brief, reason string
	state         int
	pull          int
	sha, stamp    string
	setup         bool // the roster or the stream has to be fixed first
}

func (c closing) refused(format string, a ...any) closing {
	c.state, c.reason = closeRefused, fmt.Sprintf(format, a...)
	return c
}

func (c closing) unchecked(format string, a ...any) closing {
	c.state, c.reason = closeUnchecked, fmt.Sprintf(format, a...)
	return c
}

// deliveredPull is what a pull request says about itself.
type deliveredPull struct {
	files, was    []string
	patches       map[string]string
	heads         map[string]string // files as the pull request left them
	base, trunk   string
	merge, tip    string // the merge commit and the last commit of the branch
	commits       int
	trailers      int
	briefs        []string
	reviews       []pullReview
	merged        bool
	mergedAt      time.Time
	head          string
	shape, review error
}

type pullReview struct {
	login, body, sha string
	approved         bool // by the forge's own approval
}

// closingForge reads pull requests where the reviewer reviews.
type closingForge interface {
	mergedWith(repo, sha string) (int, error) // 0 when no merged pull request brought the commit
	naming(repo, brief string) ([]int, error)
	readShape(repo string, n int, p *deliveredPull) error
	readReviews(repo string, n int, p *deliveredPull) error
	bodyEdited(repo string, n int) (time.Time, error)
}

// closer decides one brief.
type closer struct {
	v       *View
	forge   closingForge
	accepts []string // the reviewer's logins
	notes   bool     // approvals outlive a push there, so a note must name the commit
	unread  string   // why the reviewer cannot be recognised

	repo     string
	key      string
	declared bool // the brief names files
	files    []string
	foreign  []string // entries that name nothing in this repository
	walked   []string
}

// AutoFlipModel closes every verified gate:model brief whose delivering pull request the reviewer App approved.
func (v *View) AutoFlipModel(dryRun, check bool) int {
	if err := v.open(false); err != nil {
		return failed(1, err)
	}
	c := v.newCloser("")
	all, err := c.closeAll(dryRun)
	if err != nil {
		return failed(1, err)
	}
	return c.report(all, dryRun, check)
}

// newCloser finds who the reviewer is and where they review.
func (v *View) newCloser(token string) *closer {
	c := &closer{v: v, forge: githubClosing{token}}
	if slug := strings.TrimSpace(v.cfg.RoleBots["reviewer"]); slug != "" {
		ident, ok := v.cfg.BotIdents[lower(slug)]
		if !ok {
			ident = BotIdentity{Forge: "github", Slug: lower(slug)}
		}
		if ident.Forge == "unknown" {
			c.unread = fmt.Sprintf("the reviewer role is bound to slug %q on forge %q, which this build does not understand (it recognises github and gitlab) — no approval can be matched to the reviewer, so no gate:model row is flipped by this run; an unrecognised forge is could-not-check, never a pass", slug, ident.ForgeRaw)
		} else {
			c.accepts = ident.acceptedLogins()
		}
		if c.notes = ident.Forge == "gitlab" && len(c.accepts) > 0; c.notes {
			c.forge = gitlabClosing{}
		}
	}
	return c
}

func (c *closer) name() string {
	if len(c.accepts) == 0 {
		return ""
	}
	return c.accepts[0]
}

func (c *closer) closeAll(dryRun bool) (all []closing, err error) {
	for _, s := range c.v.streams {
		readme, table, changed := filepath.Join(s.Dir, "README.md"), "", false
		judged := map[string]string{} // the file that speaks for each number: the last
		for _, p := range c.v.briefPaths(s) {
			if bf, err := c.v.brief(p); err == nil && bf != nil {
				if num, named := briefNum(p); named {
					judged[num] = p
				}
			}
		}
		for _, p := range c.v.briefPaths(s) {
			bf, err := c.v.brief(p)
			num, named := briefNum(p)
			if err != nil || bf == nil || bf.Gate != "model" || !named {
				continue
			}
			row := s.row(num)
			if row == nil || row.Status != "verified" {
				continue
			}
			got := c.decide(s, num, bf, judged[num])
			if got.state != closeDone {
				all = append(all, got)
				continue
			}
			got.stamp = fmt.Sprintf("%s %s (approved PR #%d @ %s)", c.v.now.Format(time.DateOnly), c.name(), got.pull, got.sha)
			if !dryRun {
				if table == "" {
					raw, err := os.ReadFile(readme)
					if err != nil {
						return all, err
					}
					table = string(raw)
				}
				if next, err := closeRow(table, num, got.stamp, ""); err != nil {
					got = got.unchecked("%s: %v", readme, err)
				} else {
					table, changed = next, true
				}
			}
			all = append(all, got)
		}
		if changed {
			if err := os.WriteFile(readme, []byte(table), 0o644); err != nil {
				return all, err
			}
		}
	}
	return all, nil
}

func (c *closer) report(all []closing, dryRun, check bool) int {
	who := c.name()
	if who == "" {
		who = "(no reviewer App configured — nothing can flip)"
	}
	fmt.Println("# model-path verified→done auto-flip")
	fmt.Println("# Scope: gate:model briefs at `verified` whose merge PR carries an APPROVED")
	fmt.Printf("# review from %q at the merged head. gate:human briefs are not candidates.\n", who)
	if dryRun {
		fmt.Println("# --dry-run: decisions only, nothing written.")
	}
	setup, unresolved, stuck := 0, 0, 0
	for _, r := range all {
		word := "REFUSED"
		switch {
		case r.state == closeDone:
			fmt.Printf("%s FLIPPED verified→done — %s\n", r.brief, r.stamp)
			continue
		case r.state == closeRefused:
		case r.setup:
			setup++
			word = "COULD-NOT-CHECK"
		default:
			unresolved++
			word = "NOTICE COULD-NOT-CHECK"
		}
		stuck++
		fmt.Printf("%s %s (stays verified) — %s\n", r.brief, word, r.reason)
	}
	if len(all) == 0 {
		fmt.Println("(no gate:model briefs at `verified`)")
	}
	if unresolved > 0 {
		fmt.Fprintf(os.Stderr, "statusgen: NOTICE: %d candidate(s) are structurally unresolvable (no merged PR in the brief's window, or a transient read) — none was flipped, each stays `verified`; non-fatal, mirroring evidenceactor.go / archivecheck.go\n", unresolved)
	}
	if setup > 0 {
		fmt.Fprintf(os.Stderr, "statusgen: %d candidate(s) could not be checked because of a fixable MISCONFIGURATION (no `reviewer=` App bound / no owning repo) — fix the roster or `repo:` frontmatter; a brief stays `verified` until an App approval at its merged head can be read\n", setup)
		return 1
	}
	if check && stuck > 0 {
		fmt.Fprintf(os.Stderr, "statusgen: --check: %d gate:model brief(s) at `verified` were not flipped (REFUSED or COULD-NOT-CHECK above, each with its reason) — exit 2\n", stuck)
		return 2
	}
	return 0
}

func (c *closer) decide(s *Stream, num string, bf *BriefFile, judged string) closing {
	res := closing{brief: bf.Brief}
	speaks, err := c.v.brief(judged)
	if err != nil || speaks == nil {
		speaks = bf
	}
	head := c.v.git.line("rev-parse", "HEAD")
	if cover := c.v.cover(s.Name+"/"+num, speaks, head[:min(len(head), shortSHALen)]); !cover.Released {
		return res.refused("%s", cover.refusal())
	} else if readSealed(bf.Evidence) {
		p, err := c.v.creditedPass(bf.Evidence, cover)
		if err == nil {
			h := &tableHistory{v: c.v, bf: bf, rel: c.v.rel(bf.Path)}
			err = h.vouched(p)
		}
		if isRefusal(err) {
			return res.refused("the read-set row's landing is not bound: %v", err)
		}
		if err != nil {
			return res.unchecked("could-not-check provenance: %v", err)
		}
	}
	return c.approval(s, bf)
}

// approval asks of a covered brief whether the reviewer approved the pull request that delivered it.
func (c *closer) approval(s *Stream, bf *BriefFile) closing {
	res := closing{brief: bf.Brief}
	if why := c.v.heldPass(bf); why != "" {
		return res.refused("Evidence reads %q on a row not marked deferred — a **VERIFY: PASS** marker is not a flip signal while a non-deferred row still says HELD/could-not-check; this brief's `verified` cell needs a re-run or an explicit deferral before the model autoflip will close it", why)
	}
	if len(c.accepts) == 0 {
		res.setup, res.reason = true, c.unread
		if res.reason == "" {
			res.reason = "no `reviewer=` App bound in ASSAY_TRUSTED_BOT_SLUGS — there is no identity whose approval could be corroborated"
		}
		return res
	}
	if c.repo = s.Repo; c.repo == "" {
		c.repo = c.v.cfg.HomeRepo
	}
	if c.repo == "" {
		res.setup = true
		return res.unchecked("no owning repo for this stream (`repo:` frontmatter / ASSAY_HOME_REPO) — no PR to read reviews from")
	}
	rel := c.v.rel(bf.Path)
	log, err := c.v.git.run("log", fmt.Sprintf("-%d", closingDepth), "--format=%H", "--", rel)
	if err != nil {
		return res.unchecked("could not read the brief file's history: git log %s: %v", rel, err)
	}
	c.key, c.walked = canonicalKey(bf.Brief), nil
	c.splitDeclared(bf)
	named, searched, stop := c.byTrailer(res)
	if stop != nil {
		return *stop
	}
	out := c.byHistory(res, strings.Fields(log), rel, named)
	if searched != "" && out.state != closeDone {
		out.reason += "; " + searched
	}
	return out
}

const closingDepth = 25

func readSealed(evidence string) bool {
	return slices.ContainsFunc(readsTokenRe.FindAllStringSubmatch(evidence, -1), func(m []string) bool { return m[2] != "" })
}

// heldPass is the line that holds a recorded PASS back, unless every row of the latest run stands on its own witness.
func (v *View) heldPass(bf *BriefFile) string {
	if !strictPass(bf.Evidence) {
		return ""
	}
	live, past := v.refusalsIn(bf.Evidence, false, false)
	if live = append(live, past...); len(live) == 0 {
		return ""
	}
	p, err := v.latestPass(bf.Evidence)
	if err != nil {
		return live[0].text
	}
	evidence := bf.Evidence
	if !anchored(evidence) {
		evidence = p.text
		if anchored(evidence) {
			return live[0].text
		}
	}
	if openComment(bf.Verify, evidence) != "" {
		return live[0].text
	}
	plan, refusal := v.acceptance(&BriefFile{Path: bf.Path, Verify: bf.Verify, Evidence: evidence})
	if refusal != "" || len(compileRows(plan.Verify)) == 0 || len(plan.open()) > 0 {
		return live[0].text
	}
	if now := v.refusals(bf.Evidence, true); len(now) > 0 {
		return now[0].text
	}
	return ""
}

// anchored is whether the section points at an immutable delivery.
func anchored(evidence string) bool {
	stripped, _ := stripComments(evidence)
	return slices.ContainsFunc([]string{verificationTable, transitionMark, rebaselineMark}, func(m string) bool { return len(markers(stripped, m)) > 0 })
}

// splitDeclared sorts the brief's declared files into those of this repository and the rest.
func (c *closer) splitDeclared(bf *BriefFile) {
	c.files, c.foreign, c.declared = nil, nil, len(bf.DeclaredPaths) > 0
	name := c.repo[strings.LastIndex(c.repo, "/")+1:]
	for _, d := range declaredEntries(nil, bf.DeclaredPaths) {
		e := d
		if name != "" {
			e = strings.TrimPrefix(e, "../"+name+"/")
		}
		if !declarable(e) || verifyWritten(strings.TrimSuffix(e, "/")) {
			c.foreign = append(c.foreign, d)
			continue
		}
		c.files = append(c.files, e)
	}
}

// touches is whether the pull request changed a file the brief declared.
func (c *closer) touches(p *deliveredPull) bool {
	return !c.declared || slices.ContainsFunc(append(slices.Clone(p.files), p.was...), func(f string) bool {
		return !verifyWritten(f) && slices.ContainsFunc(c.files, func(d string) bool { return declares(d, f) })
	})
}

func (c *closer) declaredText() string {
	if len(c.files) == 0 {
		return "none of its declared entries names a path in this repo: " + strings.Join(c.foreign, ", ")
	}
	return strings.Join(c.files, ", ")
}

func (c *closer) missed() string {
	return fmt.Sprintf("it names %s but touches none of its files: (%s) — not the delivering PR", c.key, c.declaredText())
}

// pass notes a pull request that is not the delivery.
func (c *closer) pass(n int, format string, a ...any) {
	c.walked = append(c.walked, fmt.Sprintf("#%d (%s)", n, fmt.Sprintf(format, a...)))
}

func (c *closer) told(r closing) closing {
	if len(c.walked) > 0 && r.state != closeDone {
		r.reason += " — walked past (not credited as this brief's delivering PR; each entry says why): " + strings.Join(c.walked, ", ")
	}
	return r
}

// candidate reads a pull request and says whether the reviewer approved what was merged. One that only records
// evidence is passed over unread.
func (c *closer) candidate(res closing, n int) (p *deliveredPull, got closing, skip bool) {
	p = &deliveredPull{}
	if p.shape = c.forge.readShape(c.repo, n, p); p.shape == nil && p.recordsOnly() {
		c.pass(n, "%s", "Evidence-only or status-only by diff shape — not a delivery candidate, and no reviewer-App approval is asked of it, exactly as for a direct-to-main Evidence commit")
		return p, res, true
	}
	res.pull = n
	err := c.forge.readReviews(c.repo, n, p)
	switch {
	case err != nil:
		return p, res.unchecked("could not read the reviews of PR #%d: %v", n, err), false
	case !p.merged:
		return p, res.unchecked("PR #%d is not merged", n), false
	case p.head == "":
		return p, res.unchecked("PR #%d reports no head commit — nothing to corroborate an approval against", n), false
	}
	res.sha = p.head
	return p, c.approved(res, p), false
}

func (c *closer) isReviewer(login string) bool {
	return slices.ContainsFunc(c.accepts, func(l string) bool { return strings.EqualFold(l, login) })
}

func (c *closer) approved(res closing, p *deliveredPull) closing {
	res.state = closeDone
	if c.notes {
		if !slices.ContainsFunc(p.reviews, func(r pullReview) bool { return r.approved && c.isReviewer(r.login) }) {
			return res.refused("MR #%d carries no approval from %s", res.pull, c.name())
		}
		if !slices.ContainsFunc(p.reviews, func(r pullReview) bool {
			return !r.approved && c.isReviewer(r.login) && strings.Contains(strings.ToLower(r.body), strings.ToLower(p.head))
		}) {
			return res.refused("MR #%d is approved by %s but no note by that identity pins the head %s — on GitLab CE an approval persists across a push, so the at-head verdict lives in the note's pinned SHA, not the approval flag", res.pull, c.name(), p.head)
		}
		return res
	}
	stale := ""
	for _, login := range c.accepts {
		mine := slices.DeleteFunc(slices.Clone(p.reviews), func(r pullReview) bool { return !r.approved || !strings.EqualFold(r.login, login) })
		if slices.ContainsFunc(mine, func(r pullReview) bool { return strings.EqualFold(r.sha, p.head) }) {
			return res
		}
		if stale == "" && len(mine) > 0 {
			stale = fmt.Sprintf("PR #%d merged at %s but the %s approval is against %s — a stale approval does not close a brief", res.pull, p.head, c.name(), mine[0].sha)
		}
	}
	if stale != "" {
		return res.refused("%s", stale)
	}
	return res.refused("PR #%d carries no APPROVED review from %s", res.pull, c.name())
}

const (
	credits = iota
	notDelivery
	unattributable
)

func (p *deliveredPull) readBody(body string) {
	for _, t := range workref.ScanTrailers(body) {
		switch t.Kind {
		case workref.TrailerAuthors:
			p.trailers++
		case workref.TrailerBrief:
			p.trailers++
			p.briefs = append(p.briefs, canonicalKey(strings.TrimRight(t.Value, ".,;:")))
		}
	}
}

// delivers is whether the pull request is a delivery of this brief and of it alone.
func (c *closer) delivers(p *deliveredPull, brief string) (verdict int, why string) {
	const docs = "docs/streams/"
	names := strings.Join(p.briefs, ", ")
	switch {
	case len(p.files) > 0 && !slices.ContainsFunc(p.files, func(f string) bool { return !strings.HasPrefix(filepath.ToSlash(f), docs) }):
		return notDelivery, fmt.Sprintf("its diff touches only %s paths (%d file(s)) — a brief-migration/reformat shape, not a delivering PR", docs, len(p.files))
	case p.trailers >= 3:
		return notDelivery, fmt.Sprintf("its body carries %d Brief:/Authors: trailers — a bulk multi-brief shape, not a single delivering PR", p.trailers)
	case len(p.briefs) == 0 && p.trailers > 0:
		return notDelivery, "it carries only `Authors:` trailers — a brief-AUTHORING PR, not a delivery"
	case len(p.briefs) == 0:
		return unattributable, fmt.Sprintf("it carries no `Brief:` trailer, so whether it delivered %s is not a readable fact", canonicalKey(brief))
	case !slices.Contains(p.briefs, c.key):
		return notDelivery, fmt.Sprintf("its `Brief:` trailer names %s, not %s", names, c.key)
	case len(p.briefs) > 1:
		return unattributable, fmt.Sprintf("it carries %d `Brief:` trailers (%s) — a PR body links exactly one brief", len(p.briefs), names)
	}
	return credits, ""
}

// delivery is the pull request a Brief: trailer credits, and every other one that names the brief too.
type closingDelivery struct {
	closing
	mergedAt time.Time
	all      []int
}

func (c *closer) offTrunk(n int, p *deliveredPull) bool {
	if p.base != p.trunk {
		c.pass(n, "merged into %q, not the default branch %q — not a delivery", p.base, p.trunk)
	}
	return p.base != p.trunk
}

// byTrailer looks for merged pull requests whose Brief: trailer names the brief. stop is a verdict no history can change.
func (c *closer) byTrailer(res closing) (best closingDelivery, searched string, stop *closing) {
	hits, err := c.forge.naming(c.repo, c.key)
	if err != nil {
		return best, fmt.Sprintf("the `Brief:`-trailer search for %s could not be read (%v), so only the brief file's history was consulted", c.key, err), nil
	}
	var all []int
	var seen []int
	for _, n := range hits {
		if slices.Contains(seen, n) {
			continue
		}
		seen = append(seen, n)
		p, got, skip := c.candidate(res, n)
		if skip {
			continue
		}
		halt := func(r closing) (closingDelivery, string, *closing) { return closingDelivery{}, "", &r }
		if p.shape != nil {
			if got.state == closeDone {
				got = got.unchecked("could not read the diff shape of PR #%d (it names %s in a `Brief:` trailer search): %v", n, c.key, p.shape)
			}
			return halt(got)
		}
		if c.offTrunk(n, p) {
			continue
		}
		verdict, why := c.delivers(p, res.brief)
		switch {
		case verdict == notDelivery:
			c.pass(n, "%s", why)
			continue
		case verdict == unattributable && len(p.briefs) == 0:
			continue
		case verdict == unattributable:
			if got.state == closeDone {
				got = got.unchecked("PR #%d cannot be attributed to %s: %s", n, res.brief, why)
			}
			return halt(got)
		}
		if why := c.bodyChanged(n, p.mergedAt); why != "" {
			got.pull = n
			return halt(c.told(got.unchecked("PR #%d names %s in a `Brief:` trailer, but %s — a trailer the PR did not merge with was never reviewed, so it can neither credit this brief nor end the guard over the brief file's history", n, c.key, why)))
		}
		if got.state != closeDone {
			return halt(c.told(got))
		}
		all = append(all, n)
		if !c.touches(p) {
			c.pass(n, "%s", c.missed())
			continue
		}
		later := n > best.pull
		if !p.mergedAt.IsZero() && !best.mergedAt.IsZero() {
			later = p.mergedAt.After(best.mergedAt)
		}
		if best.pull == 0 || later {
			best = closingDelivery{closing: got, mergedAt: p.mergedAt}
		}
	}
	best.all = all
	return best, "", nil
}

// bodyChanged says why the trailer may not be the one the pull request was merged with.
func (c *closer) bodyChanged(n int, merged time.Time) string {
	edited, err := c.forge.bodyEdited(c.repo, n)
	at := edited.UTC().Format(time.RFC3339)
	switch {
	case err != nil:
		return fmt.Sprintf("when its body was last edited could not be read (%v)", err)
	case edited.IsZero():
	case merged.IsZero():
		return fmt.Sprintf("its body was edited (%s) and its merge time is unknown, so the edit cannot be ordered against the merge", at)
	case edited.After(merged):
		return fmt.Sprintf("its body was last edited %s, after it merged %s", at, merged.UTC().Format(time.RFC3339))
	}
	return ""
}

// byHistory walks the commits of the brief file, newest first. With a credited delivery it only guards: a later pull
// request that delivered the brief without approval stops the close.
func (c *closer) byHistory(res closing, commits []string, rel string, named closingDelivery) closing {
	found := named.pull != 0
	var seen []int
	for _, sha := range commits {
		n, err := c.forge.mergedWith(c.repo, sha)
		if err != nil {
			return c.told(res.unchecked("could not resolve commit %s to a pull request: %v", sha, err))
		}
		if n == 0 || slices.Contains(seen, n) {
			continue
		}
		seen = append(seen, n)
		if found && slices.Contains(named.all, n) {
			continue
		}
		p, got, skip := c.candidate(res, n)
		switch {
		case skip:
			continue
		case found && !p.mergedAt.IsZero() && !named.mergedAt.IsZero() && p.mergedAt.Before(named.mergedAt):
			c.pass(n, "merged before the delivering PR #%d — outside the guard", named.pull)
			continue
		case got.state != closeDone:
			return c.told(got)
		case p.shape != nil:
			return c.told(got.unchecked("could not read the diff shape of PR #%d: %v", n, p.shape))
		case c.offTrunk(n, p):
			continue
		}
		verdict, why := c.delivers(p, res.brief)
		if verdict == credits && !c.touches(p) {
			verdict, why = notDelivery, c.missed()
		}
		switch {
		case verdict == credits:
			return got
		case found || verdict == notDelivery:
			c.pass(n, "%s", why)
		default:
			return c.told(got.unchecked("PR #%d is App-approved at its merged head but cannot be attributed to %s: %s", n, res.brief, why))
		}
	}
	switch {
	case found:
		return named.closing
	case c.declared:
		return c.told(res.unchecked("no PR touches the brief's files (%s) — neither a `Brief:`-trailer PR nor a PR in the last %d commits touching %s", c.declaredText(), closingDepth, rel))
	case len(c.walked) > 0:
		return c.told(res.unchecked("no merged pull request from the last %d commits touching %s is this brief's delivering PR", closingDepth, rel))
	}
	return res.unchecked("no merged pull request resolves from the last %d commits touching %s", closingDepth, rel)
}

// recordsOnly is whether the pull request did no more than record a run: Evidence sections, status cells, STATUS.md and
// outcome records. Anything that cannot be shown to be that counts as more.
func (p *deliveredPull) recordsOnly() bool {
	return len(p.files) > 0 && len(p.was) == 0 && !slices.ContainsFunc(p.files, func(f string) bool {
		if strings.Contains(f, "\\") || path.Clean(f) != f {
			return true
		}
		if f == "STATUS.md" || isOutcomeRecord(f) {
			return false
		}
		edits, err := patchEdits(p.patches[f])
		head, read := p.heads[f]
		switch {
		case err != nil || !read:
			return true
		case isBoardFile(f, "README.md"):
			return statusCellsOnly(f, edits, head) != ""
		case isBoardFile(f, "brief-*.md"):
			return evidenceOnly(f, edits, head) != ""
		}
		return true
	})
}

func isOutcomeRecord(p string) bool {
	log, _ := path.Match("docs/streams/verify-outcomes*.jsonl", p)
	return log || strings.HasPrefix(p, outcomeDir+"/")
}

func isBoardFile(p, name string) bool {
	ok, _ := path.Match("docs/streams/*/"+name, p)
	return ok
}

var hunkRe = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

// patchEdit is one run of removed and added lines; each line knows where it stands in the new file.
type patchEdit struct{ del, add []patchLine }

type patchLine struct {
	text string
	at   int
}

func patchEdits(patch string) (edits []patchEdit, err error) {
	at, inHunk, open := 0, false, false
	current := func() *patchEdit {
		if !open {
			edits, open = append(edits, patchEdit{}), true
		}
		return &edits[len(edits)-1]
	}
	for l := range strings.SplitSeq(strings.TrimRight(patch, "\n"), "\n") {
		if m := hunkRe.FindStringSubmatch(l); m != nil {
			start, err := strconv.Atoi(m[1])
			if err != nil {
				return nil, err
			}
			if m[2] != "" && strings.Trim(m[2], "0") == "" {
				start++
			}
			at, inHunk, open = start, true, false
			continue
		}
		if !inHunk {
			return nil, fmt.Errorf("patch line %q precedes any hunk header", l)
		}
		switch {
		case strings.HasPrefix(l, `\`):
		case strings.HasPrefix(l, "+"):
			e := current()
			e.add = append(e.add, patchLine{l[1:], at})
			at++
		case strings.HasPrefix(l, "-"):
			e := current()
			e.del = append(e.del, patchLine{l[1:], at})
		case strings.HasPrefix(l, " "), l == "":
			open = false
			at++
		default:
			return nil, fmt.Errorf("patch line %q is not a diff line", l)
		}
	}
	if len(edits) == 0 {
		return nil, errors.New("the patch changes no line")
	}
	return edits, nil
}

// evidenceOnly is how a change of a brief reaches outside its Evidence section, "" when it does not.
func evidenceOnly(file string, edits []patchEdit, head string) string {
	content := strings.ReplaceAll(head, "\r\n", "\n")
	_, body, err := briefdoc.Split(content)
	if err != nil {
		return fmt.Sprintf("%s has no frontmatter the brief parser can split (%v), so it reads no `## Evidence` section from it at the PR's head", file, err)
	}
	start, stop, ok := briefdoc.SectionBounds(strings.Split(body, "\n"), "Evidence", false)
	if !ok {
		return fmt.Sprintf("%s has no `## Evidence` section at the PR's head", file)
	}
	above := strings.Count(content, "\n") - strings.Count(body, "\n")
	first, end := above+start+1, above+stop+1
	for _, e := range edits {
		for i, l := range slices.Concat(e.del, e.add) {
			last := end
			if i >= len(e.del) {
				last--
			}
			if briefdoc.IsSection(l.text) {
				return fmt.Sprintf("it changes the section heading %q in %s", strings.TrimSpace(l.text), file)
			}
			if l.at < first || l.at > last {
				return fmt.Sprintf("it changes line %d of %s, outside the `## Evidence` section", l.at, file)
			}
		}
	}
	return ""
}

// statusCellsOnly is how a change of a README does more than rewrite states in rows of the briefs table, "" when it does not.
func statusCellsOnly(file string, edits []patchEdit, head string) string {
	lines := strings.Split(head, "\n")
	var at map[string]int
	from, to := 0, 0
	for i, line := range lines {
		if !isTableRow(line) {
			continue
		}
		at = map[string]int{}
		for j, c := range splitRow(line) {
			at[lower(c)] = j
		}
		if titled(at, "#", "brief", "status") {
			from = i + 3
			for to = from - 1; to < len(lines) && isTableRow(lines[to]); to++ {
			}
			break
		}
		at = nil
	}
	if at == nil {
		return fmt.Sprintf("%s has no briefs table at the PR's head", file)
	}
	free := map[int]bool{}
	for _, name := range []string{"status", "verified", "reviewed"} {
		if j, ok := at[name]; ok {
			free[j] = true
		}
	}
	for _, e := range edits {
		if len(e.del) != len(e.add) {
			return fmt.Sprintf("it adds or removes lines in %s rather than rewriting status cells in place", file)
		}
		for i, now := range e.add {
			was, is := splitRow(e.del[i].text), splitRow(now.text)
			if now.at < from || now.at > to {
				return fmt.Sprintf("it changes line %d of %s, outside the briefs table", now.at, file)
			}
			if !isTableRow(e.del[i].text) || len(was) != len(is) || len(is) <= at["#"] {
				return fmt.Sprintf("it changes line %d of %s into a different row shape", now.at, file)
			}
			for j := range is {
				if !free[j] && strings.TrimSpace(was[j]) != strings.TrimSpace(is[j]) {
					return fmt.Sprintf("it changes a cell other than Status, Verified or Reviewed on line %d of %s", now.at, file)
				}
			}
		}
	}
	return ""
}

func titled(at map[string]int, names ...string) bool {
	return !slices.ContainsFunc(names, func(name string) bool { _, ok := at[name]; return !ok })
}

// declarable is whether an entry can be matched against a path of this repository at all.
func declarable(d string) bool {
	_, err := path.Match(d, "x")
	return err == nil && !in(d, "", ".", "..") && !strings.HasPrefix(d, "/") && !strings.HasPrefix(d, "../") &&
		!strings.ContainsAny(d, "{}") && !strings.Contains(d, "**")
}

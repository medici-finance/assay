package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// The round of a review: how often its lane has reviewed the change, and whether it may read only what is new since then.

const (
	correctness = "correctness"
	security    = "security"

	deltaCommits = 20
	deltaPaths   = 10
	comparePage  = 300 // a comparison with this many files may have been cut
)

var reviewLanes = []string{correctness, security}

func roundNote(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "deskdispatch: review round: "+format+"\n", a...)
}

var verdictLine = regexp.MustCompile(`(?mi)^[ \t]*(Verdict|Security-Review):[ \t]*(approve|request-changes|pass|fail)[ \t]*$`)

// bodyLane is the lane whose verdict line a review carries: "both", or "" for none.
func bodyLane(body string) (lane string) {
	for _, m := range verdictLine.FindAllStringSubmatch(body, -1) {
		l := security
		if strings.EqualFold(m[1], "Verdict") {
			l = correctness
		}
		if lane != "" && lane != l {
			return "both"
		}
		lane = l
	}
	return lane
}

// verdict is an earlier review by the lane itself.
type verdict struct {
	id         int64
	head, body string
	blocking   bool
}

func verdictsOf(reviews []forge.Review, reviewer, lane string) (out []verdict) {
	for _, r := range reviews {
		if r.Author.Login != reviewer || is(r.State, "PENDING") || bodyLane(r.Body) != lane {
			continue
		}
		v := verdict{r.ID, strings.TrimSpace(r.CommitID), r.Body, true}
		for _, m := range verdictLine.FindAllStringSubmatch(r.Body, -1) {
			v.blocking = v.blocking && slices.Contains([]string{"request-changes", "fail"}, strings.ToLower(m[2]))
		}
		out = append(out, v)
	}
	return out
}

var (
	headLabel   = regexp.MustCompile("(?mi)(?:\\bhead reviewed\\*{0,2}:|^[ \\t>*_-]*head\\*{0,2}:)\\*{0,2}[ \\t]*`?((?:[0-9a-f]{64}|[0-9a-f]{40}))\\b")
	headOpening = regexp.MustCompile("(?i)\\bat head[ \\t]+`?((?:[0-9a-f]{64}|[0-9a-f]{40}))\\b")
)

// disputed says why the head that the forge records for a verdict cannot be relied on, if the verdict's own text names another.
func disputed(vs []verdict) string {
	held := map[string]bool{}
	for _, v := range vs {
		head := strings.ToLower(v.head)
		held[head] = true
		named := headLabel.FindAllStringSubmatch(v.body, -1)
		for line := range strings.SplitSeq(v.body, "\n") {
			if line = strings.TrimRight(line, "\r"); strings.TrimSpace(line) != "" && !verdictLine.MatchString(line) {
				named = append(named, headOpening.FindAllStringSubmatch(line, -1)...)
				break
			}
		}
		findings, _, err := change.ParseFindings(v.body)
		if err != nil {
			return fmt.Sprintf("this lane's review %d carries a typed finding block that cannot be read, so the head it records cannot be checked", v.id)
		}
		wrong := slices.ContainsFunc(named, func(m []string) bool { return !strings.EqualFold(m[1], v.head) })
		for _, f := range findings {
			at, from := lowered(f.EvidenceHead), lowered(f.OriginHead)
			wrong = wrong || isCommit(at) && at != head || isCommit(from) && !held[from]
		}
		if wrong {
			return fmt.Sprintf("this lane's review %d names, in its own text or typed block, a different head than the forge records for it", v.id)
		}
	}
	return ""
}

// round is what a review's prompt says of it.
type round struct {
	read               bool
	lane, head         string
	number             int
	firstHead, unknown string // unknown says why there is no number
	prev               *verdict

	reasons, detail   []string // for a full pass
	commits, ownPaths int      // of the delta otherwise
}

func (r *round) full(reason, format string, a ...any) {
	r.reasons, r.detail = append(r.reasons, reason), append(r.detail, fmt.Sprintf(format, a...))
}

const undetermined = "could-not-determine"

func (p *plan) readRound(o *options) error {
	r := &p.round
	*r = round{read: true, lane: claimref.ReviewLane(p.claimKey, p.repo, o.pr)}
	blind := func(why string) error {
		roundNote("%s — dispatching; the scope is a full pass and the round is not determined.", why)
		r.full(undetermined, "%s", why)
		r.unknown = why
		return nil
	}
	var f forge.Forge
	var repo forge.Repo
	if p.prepared != nil {
		f, repo = p.prepared, p.prepared.repo
	} else {
		var err error
		if f, repo, err = openForge(p.repo, reviewerRole); err != nil {
			return blind("could not reach the forge")
		}
	}
	pr, err := f.GetPullRequest(repo, o.pr)
	if err != nil || pr == nil {
		return blind("could not read the change")
	}
	r.head = strings.TrimSpace(pr.HeadSHA)
	var mine []verdict
	unknown := ""
	reviewer, bound := kit.RoleAppLogin(reviewerRole)
	reviews, err := f.ReviewsAtHead(repo, o.pr)
	switch {
	case r.lane == "":
		unknown = "the claim key names no single lane"
	case !bound || reviewer == "":
		unknown = "the reviewer identity is not bound here"
	case err != nil:
		unknown = "could not read the change's reviews"
	default:
		mine = verdictsOf(reviews, reviewer, r.lane)
		if unknown = disputed(mine); unknown != "" {
			mine = nil
		}
	}
	if err := (&gate{f: f, repo: repo, n: o.pr, pr: pr}).judge(mine); err != nil {
		return err
	}
	if unknown != "" {
		return blind(unknown)
	}
	r.count(mine)
	if p.prepared != nil && !isCommit(pr.BaseSHA) {
		r.full(undetermined, "the provider supplied no exact base endpoint")
		return nil
	}
	r.scope(f, repo, o.pr, pr)
	return nil
}

func (r *round) count(mine []verdict) {
	if len(mine) > 0 {
		r.prev = &mine[len(mine)-1]
	}
	if !isCommit(r.head) {
		r.unknown = "the dispatched head is not a full commit id"
		return
	}
	heads := map[string]bool{strings.ToLower(r.head): true}
	for _, v := range mine {
		if !isCommit(v.head) {
			r.unknown = "the forge does not pin one of this lane's earlier verdicts to a commit"
			return
		}
		heads[strings.ToLower(v.head)] = true
	}
	if r.number = len(heads); len(mine) > 0 {
		r.firstHead = mine[0].head
	}
}

// scope decides between a full pass and the delta since the lane's own last verdict.
func (r *round) scope(f forge.Forge, repo forge.Repo, n int, pr *forge.PullRequest) {
	const noDiff = "inter-head-diff-not-computable"
	switch {
	case r.prev == nil:
		r.full("no-verdict-of-its-own", "this lane has no verdict of its own on the change")
		return
	case !isCommit(r.prev.head) || !isCommit(r.head):
		r.full(undetermined, "the previous verdict's head or the dispatched head is not a full commit id")
		return
	case strings.EqualFold(r.prev.head, r.head):
		r.full("verdict-already-at-this-head", "this lane's latest verdict is already at the dispatched head")
		return
	}
	files, err := f.ListChangedFiles(repo, n)
	if err != nil || len(files) != pr.ChangedFiles {
		r.full(undetermined, "the change's file list at the dispatched head is not provably complete")
		return
	}
	base := pr.BaseRef
	if strings.TrimSpace(base) == "" {
		r.full(undetermined, "the change's base branch is not known")
		return
	}
	if isCommit(pr.BaseSHA) {
		base = pr.BaseSHA
	}
	was, err := f.CompareRefs(repo, base, r.prev.head)
	if err != nil || was == nil || len(was.Files) >= comparePage {
		r.full(undetermined, "the change's file list at the previous head is not provably complete")
		return
	}
	since, err := f.CompareRefs(repo, r.prev.head, r.head)
	if err != nil || since == nil {
		r.full(noDiff, "the forge could not compare the two heads")
		return
	}
	if !since.CommitsComplete {
		r.full(noDiff, "the interval's commit list is not complete")
		return
	}
	chain, why := firstParents(since.Commits, r.prev.head, r.head)
	if why != "" {
		r.full(noDiff, "%s", why)
		return
	}
	delta, merged := paths{}, paths{}
	if r.commits = len(chain); r.commits <= deltaCommits {
		for _, c := range chain {
			detail, err := f.GetCommit(repo, c.SHA)
			if err != nil || detail == nil || !detail.FilesComplete {
				r.full(noDiff, "a commit in the interval has no complete file list")
				return
			}
			delta.add(detail.Files)
			if len(c.Parents) < 2 {
				continue
			}
			merged.add(detail.Files)
			for _, side := range c.Parents[1:] {
				in, err := f.CompareRefs(repo, c.Parents[0], side)
				if err != nil || in == nil || len(in.Files) >= comparePage {
					r.full(undetermined, "what a merge in the interval brought in is not provably complete")
					return
				}
				merged.add(in.Files)
			}
		}
	}
	now, before, own := paths{}, paths{}, paths{}
	now.add(files)
	before.add(was.Files)
	own.add(files)
	own.add(was.Files)
	if len(now) == 0 {
		r.full(undetermined, "the change's file list at the dispatched head is empty")
		return
	}
	if r.ownPaths = delta.in(own); r.commits > deltaCommits || r.ownPaths > deltaPaths {
		r.full("large-delta", "the delta is %d commit(s) touching %d of the change's own path(s); "+
			"the limits are %d commits and %d paths", r.commits, r.ownPaths, deltaCommits, deltaPaths)
	}
	if n := merged.in(own); n > 0 {
		r.full("merge-in-files-the-change-touches", "a merge in the delta changed, or brought in a change to, %d file(s) the change touches", n)
	}
	if n := len(now) - now.in(before); n > 0 {
		r.full("path-not-reviewed-before", "the change now touches %d path(s) it did not touch at the previous head", n)
	}
}

type paths map[string]bool

// add takes a file's name and, for a rename, the one it had.
func (p paths) add(files []forge.ChangedFile) {
	for _, f := range files {
		p[f.Filename], p[f.PreviousFilename] = true, true
	}
	delete(p, "")
}

func (p paths) in(set paths) (n int) {
	for f := range p {
		if set[f] {
			n++
		}
	}
	return n
}

// firstParents walks from head to base; the interval must hold every commit on the way.
func firstParents(commits []forge.RepoCommit, base, head string) (chain []forge.RepoCommit, why string) {
	byID := map[string]forge.RepoCommit{}
	for _, c := range commits {
		if c.Parents == nil || c.SHA == "" {
			return nil, "a commit in the interval carries no parent evidence"
		}
		byID[strings.ToLower(c.SHA)] = c
	}
	for at := strings.ToLower(head); at != strings.ToLower(base); {
		c, ok := byID[at]
		if !ok || len(chain) >= len(byID) || len(c.Parents) == 0 {
			return nil, "the dispatched head's first-parent chain does not reach the previously reviewed head"
		}
		chain, at = append(chain, c), strings.ToLower(c.Parents[0])
	}
	return chain, ""
}

func (r *round) String() string {
	var b strings.Builder
	b.WriteString("### This round — stated by the dispatcher\n\n")
	if !r.read {
		return b.String() + "- Round: NOT DETERMINED (no forge read ran for this dispatch). Clause 20's lane round cap does not apply.\n" +
			"- Scope: FULL PASS — reason `" + undetermined + "`: no forge read ran for this dispatch.\n\n"
	}
	lane := r.lane
	if lane == "" {
		lane = "not readable off the claim key"
	}
	switch {
	case r.unknown != "":
		fmt.Fprintf(&b, "- Lane: %s. Round: NOT DETERMINED (%s). Clause 20's lane round cap does not apply.\n", lane, r.unknown)
	case r.firstHead == "":
		fmt.Fprintf(&b, "- Lane: %s. Round: %d — this lane has not reviewed the change before.\n", lane, r.number)
	default:
		fmt.Fprintf(&b, "- Lane: %s. Round: %d. This lane's FIRST review was at head `%s`.\n", lane, r.number, r.firstHead)
	}
	if len(r.reasons) > 0 {
		fmt.Fprintf(&b, "- Scope: FULL PASS — reason `%s`: %s.\n\n", strings.Join(r.reasons, "`, `"), strings.Join(r.detail, "; "))
		return b.String()
	}
	v := r.prev
	fmt.Fprintf(&b, "- Scope: DELTA (clause 19) — from this lane's previous verdict (review %d, at head `%s`) to head `%s`: "+
		"%d commit(s) touching %d of the change's own path(s).\n", v.id, v.head, r.head, r.commits, r.ownPaths)
	b.WriteString("- Findings to answer" + v.findings() + ".\n")
	fmt.Fprintf(&b, "- The delta: `git diff %s %s`. If that command fails, or you find this scope wrong, do the full pass and say so.\n\n", v.head, r.head)
	return b.String()
}

var findingID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)

func (v *verdict) findings() string {
	list, typed, err := change.ParseFindings(v.body)
	if err != nil || !typed {
		return fmt.Sprintf(": review %d carries no readable typed finding block — answer every finding its body states", v.id)
	}
	ids, unprintable := map[string]bool{}, 0
	for _, f := range list {
		if id := strings.TrimSpace(f.ID); findingID.MatchString(id) {
			ids[id] = true
		} else {
			unprintable++
		}
	}
	if len(ids)+unprintable == 0 {
		return fmt.Sprintf(": review %d's typed block lists none", v.id)
	}
	line := fmt.Sprintf(", each resolved / not resolved with evidence: %d in review %d's typed block", len(ids)+unprintable, v.id)
	if len(ids) > 0 {
		line += " — `" + strings.Join(kit.SortedKeys(ids), "`, `") + "`"
	}
	if unprintable > 0 {
		line += fmt.Sprintf(" — %d more whose ids are not printed here; read them in the review", unprintable)
	}
	return line
}

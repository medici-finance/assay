package main

import (
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Every lane reads the same few facts through the same few helpers (fetchItem, readThread,
// requireMergedPR, fetchCommentAt), each judging its answer before the next one asks. ask sends the
// reads a lane is about to need together; the helper that needs one takes its answer when its turn
// comes. So the order of the gates, and which of them speaks, is unchanged.
//
// An answer is taken once. A second look at the same object is a new request, and a write drops
// whatever has not been taken (forget), so nothing read before a write is ever read as its result.

// askedFor names one read. n and kind are zero where the read has none.
type askedFor struct {
	repo string
	op   string
	n    int
	kind deskkit.TargetKind
}

const (
	opItem    = "item"
	opPull    = "pull"
	opThread  = "thread"
	opDefault = "default-branch"
)

type answer func() (any, error)

var (
	asked = map[askedFor]answer{}
	// ahead makes the reads asked for, all of one repository (aheadOf). One set of reads is one
	// share of the requests this host may have in flight, so a command has only one.
	ahead   *deskkit.ReadAhead
	aheadOf deskkit.ForgeRepo
)

// ask sends reads of one repository together. A repository whose forge cannot be resolved is left to
// the helper that needs it, which reports that in its own words. So is a second repository: its reads
// are made one at a time, as each is needed.
func ask(repo string, reads ...askedFor) {
	if ahead != nil && repo != aheadOf.Slug() {
		return
	}
	if ahead == nil {
		fg, fr, err := forgeForFn(repo)
		if err != nil {
			return
		}
		ahead, aheadOf = deskkit.NewReadAhead(fg), fr
	}
	fg, fr := ahead.Forge(), aheadOf
	for _, r := range reads {
		r.repo = repo
		if _, already := asked[r]; already {
			continue
		}
		asked[r] = deskkit.Ahead(ahead, func() (any, error) { return read(fg, fr, r) })
	}
}

func read(fg deskkit.Forge, fr deskkit.ForgeRepo, r askedFor) (any, error) {
	switch r.op {
	case opItem:
		return readItem(fg, fr, r.n, r.kind)
	case opPull:
		return fg.GetPullRequest(fr, r.n)
	case opThread:
		return fg.ListCommentsTyped(fr, r.n, r.kind)
	default:
		return fg.RepoDefaultBranch(fr)
	}
}

// taken returns the answer to r: the one asked for ahead of time, or a new read.
func taken[T any](fg deskkit.Forge, fr deskkit.ForgeRepo, r askedFor) (T, error) {
	get, ok := asked[r]
	delete(asked, r)
	if !ok {
		get = func() (any, error) { return read(fg, fr, r) }
	}
	v, err := get()
	if err != nil {
		var none T
		return none, err
	}
	return v.(T), nil
}

// forget drops what has been asked for and not taken.
func forget() {
	clear(asked)
	if ahead != nil {
		ahead.Stop()
		ahead = nil
	}
}

// defaultBranch is the repository whose default branch RequireDefaultBranchMerge asks for.
type defaultBranch struct{ fg deskkit.Forge }

func (d defaultBranch) RepoDefaultBranch(fr deskkit.ForgeRepo) (string, error) {
	return taken[string](d.fg, fr, askedFor{repo: fr.Slug(), op: opDefault})
}

// askMergedTarget sends what verifyLane reads of a target that must be a merged change: the item,
// the change and the branch it had to merge into.
func askMergedTarget(t resolvedRef) {
	reads := []askedFor{{op: opItem, n: t.number, kind: t.kind}}
	if t.kind != deskkit.TargetIssue {
		reads = append(reads, askedFor{op: opPull, n: t.number}, askedFor{op: opDefault})
	}
	ask(t.repo, reads...)
}

// askRuling sends the read of the comment that authorizes the close lanes. A ruling that is
// unsigned, or a link that does not parse, is left to authorize.
func askRuling(rulings string) {
	if cachedGrant != nil {
		return
	}
	url, err := readRulingSignOff(rulings)
	if err != nil {
		return
	}
	m := commentURLRe.FindStringSubmatch(url)
	link, err := deskkit.ParseCommentPermalink(url)
	if m == nil || err != nil {
		return
	}
	kind := deskkit.TargetIssue
	if m[3] == "pull" {
		kind = deskkit.TargetChange
	}
	ask(link.Item.Repo, askedFor{op: opThread, n: link.Item.Number, kind: kind})
}

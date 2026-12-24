package board

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// The state a brief's records give its row: the pull requests that name it, a verified run, an approval or a sign-off.
// The row itself is never a source.

const (
	cellTodo        = "todo"
	cellInProgress  = "in-progress"
	cellImplemented = "implemented"
	cellUnknown     = "unknown"
	cellVerified    = "verified"
	sourcePull      = "pr"
	sourceRun       = "witness"
	sourceBackfill  = "backfill"
	sourceNone      = "none"
)

// lifecycleCell is one brief's derived state, and what stands behind it.
type lifecycleCell struct {
	ID       string `json:"id"`
	Cell     string `json:"cell"`
	Source   string `json:"source"`
	Witness  string `json:"witness"`
	Reason   string `json:"reason"`
	Version  int    `json:"version"`
	MergedPR string `json:"mergedPR,omitempty"`
}

func (c lifecycleCell) because(cell, source, reason string) lifecycleCell {
	c.Cell, c.Source, c.Reason = cell, source, reason
	return c
}

const (
	pullOpen   = "open"
	pullMerged = "merged"
	pullClosed = "closed" // unmerged
)

// namingPull is a pull request whose one Brief: trailer names a brief.
type namingPull struct {
	brief, repo    string // repo is "" for this one
	number         int
	state          string
	draft, partial bool
	head, merge    string
}

func (p *namingPull) ref() string { return fmt.Sprintf("PR %s#%d", p.repo, p.number) }

// foldedBrief is a brief of the board as the derivation knows it; file is nil when it does not parse.
type foldedBrief struct {
	id, gate string
	version  int
	path     string
	file     *BriefFile
	stream   *Stream
	key      string // <stream>/<NN>
	reviewed string // its row's Reviewed cell
}

type verifiedRun struct {
	version  int
	released bool
	by       string
}

// lifecycleInput is everything read about the briefs.
type lifecycleInput struct {
	briefs       []foldedBrief
	pulls        []namingPull
	lookedAt     bool
	reason       string // why the pull requests were not looked at
	runs         map[string]verifiedRun
	approved     map[string]string // the approval of what was merged, in words
	signed       map[string]string // a person's sign-off
	undecided    map[string]string // why a read could not be done
	labels       map[string][]string
	labelsUnread map[string]string
}

func (in *lifecycleInput) doubt(id, why string) {
	if in.undecided == nil {
		in.undecided = map[string]string{}
	}
	if _, taken := in.undecided[id]; !taken {
		in.undecided[id] = why
	}
}

func (in *lifecycleInput) derive() []lifecycleCell {
	naming := map[string][]namingPull{}
	for _, p := range in.pulls {
		naming[canonicalKey(p.brief)] = append(naming[canonicalKey(p.brief)], p)
	}
	cells := make([]lifecycleCell, 0, len(in.briefs))
	for _, b := range in.briefs {
		cells = append(cells, in.deriveOne(b, naming[canonicalKey(b.id)]))
	}
	return cells
}

const passUnmerged = "a verify witness passed but no merged PR carries this brief's trailer"

func (in *lifecycleInput) deriveOne(b foldedBrief, pulls []namingPull) lifecycleCell {
	c := lifecycleCell{ID: b.id, Version: b.version, Source: sourcePull}
	merged, open := newestPulls(pulls)
	switch {
	case !in.lookedAt:
		c.Cell, c.Reason = cellUnknown, in.reason
	case merged != nil:
		c.Cell, c.Witness = cellImplemented, fmt.Sprintf("%s (merged %s)", merged.ref(), short7(merged.merge))
		c.MergedPR = c.Witness
	case open != nil:
		c.Cell, c.Witness = cellInProgress, open.progress()
	default:
		c.Cell, c.Reason = cellTodo, "PR search ran; no open or merged PR carries this brief's trailer"
	}
	if why, ok := in.undecided[b.id]; ok && in.lookedAt {
		return c.because(cellUnknown, sourceRun, why)
	}
	if c.Cell == cellImplemented {
		return in.verified(b, c)
	}
	if _, ran := in.runs[b.id]; ran && in.lookedAt {
		return c.because(cellUnknown, sourceRun, passUnmerged)
	}
	return in.blocked(b, c)
}

// newestPulls are the newest merge that delivered the brief and the newest work on it, this repository's own first.
func newestPulls(pulls []namingPull) (merged, open *namingPull) {
	pulls = slices.Clone(pulls)
	slices.SortStableFunc(pulls, func(a, b namingPull) int {
		return cmp.Or(strings.Compare(a.repo, b.repo), cmp.Compare(b.number, a.number))
	})
	for i := range pulls {
		p := &pulls[i]
		if p.state == pullMerged && !p.partial {
			merged = cmp.Or(merged, p)
		} else if p.state != pullClosed {
			open = cmp.Or(open, p)
		}
	}
	return merged, open
}

func (p *namingPull) progress() string {
	switch {
	case p.state == pullMerged:
		return fmt.Sprintf("%s (merged %s, a declared partial delivery)", p.ref(), short7(p.merge))
	case p.draft:
		return fmt.Sprintf("%s (draft %s)", p.ref(), short7(p.head))
	}
	return fmt.Sprintf("%s (ready %s)", p.ref(), short7(p.head))
}

// verified takes a merged brief on to verified and done, as far as its run and the act after it go.
func (in *lifecycleInput) verified(b foldedBrief, c lifecycleCell) lifecycleCell {
	run, ok := in.runs[b.id]
	switch {
	case !ok:
		return c
	case b.version != 0 && run.version != 0 && run.version != b.version:
		c = c.because(cellUnknown, sourceRun, fmt.Sprintf("witness for v%d, brief is v%d", run.version, b.version))
		c.Witness = fmt.Sprintf("verifyrun --check witness for v%d, brief is v%d", run.version, b.version)
		return c
	case !run.released:
		c = c.because(cellUnknown, sourceRun, "verifyrun witness passed but evidence coverage is not released")
		c.Witness = fmt.Sprintf("verifyrun --check pass (v%d), coverage NOT released", run.version)
		return c
	}
	c.Cell, c.Source, c.Witness = cellVerified, sourceRun, fmt.Sprintf("verifyrun --check pass (v%d)", run.version)
	if run.by != "" {
		c.Witness += " by " + run.by
	}
	if by := in.approved[b.id]; b.gate == "model" && by != "" {
		c.Cell, c.Witness = "done", by
	}
	if by := in.signed[b.id]; b.gate == "human" && by != "" {
		c.Cell, c.Witness = "done", "human sign-off "+by
	}
	return c
}

func (in *lifecycleInput) blocked(b foldedBrief, c lifecycleCell) lifecycleCell {
	if c.Cell == cellUnknown {
		return c
	}
	for _, l := range in.labels[b.id] {
		if slices.Contains([]string{"question", "needs-decision", "help wanted"}, l) {
			c.Witness = fmt.Sprintf("linked issue label %q", l)
			return c.because("blocked", sourceNone, "linked issue carries a blocking label")
		}
	}
	if why, ok := in.labelsUnread[b.id]; ok {
		return c.because(cellUnknown, sourceNone, why)
	}
	return c
}

// foldBriefs are the briefs of the board, one per ID; a file that does not parse goes by its name.
func (v *View) foldBriefs() (out []foldedBrief) {
	seen := map[string]bool{}
	for _, s := range v.streams {
		for _, path := range v.briefPaths(s) {
			num, named := briefNum(path)
			b := foldedBrief{path: path, stream: s, version: 1}
			if bf, err := v.brief(path); err == nil && bf != nil {
				b.file, b.id, b.gate = bf, bf.Brief, bf.Gate
				if bf.Version > 0 {
					b.version = bf.Version
				}
			} else if named {
				b.id = filepath.Base(s.Dir) + "/" + num
			}
			if b.id == "" || seen[b.id] {
				continue
			}
			seen[b.id] = true
			if named {
				b.key = s.Name + "/" + num
				if row := s.row(num); row != nil {
					b.reviewed = row.Reviewed
				}
			}
			out = append(out, b)
		}
	}
	return out
}

package priority

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/deskd/internal/adapter"
	"gopkg.in/yaml.v3"
)

// A transition requiring a ruling is different from a merge failure. Keep
// the exact reason and link for each object, including related-only work.
type Evidence struct{ Name, Title, URL, State, Reason string }
type Impact struct {
	Briefs, Held, Related, Later []Evidence
	Checked                      bool
}

func (i Impact) count() int { return len(i.Briefs) + len(i.Held) }

type Coverage struct {
	Enabled                                          bool
	Repositories, Checked, Pulls, NoBranch, Unlisted int
	Incomplete                                       bool
	Cut                                              int // repositories with more open PRs than one scan reads
}

// PRCeiling is that number, for the page.
func (Coverage) PRCeiling() int { return adapter.OpenPRCeiling }

type pull struct {
	src             adapter.DeliveryPR
	repo, home, key string
	refs            []string
}

var trailer = regexp.MustCompile(`(?m)^[ \t]*(Brief|Issue|Authors|Cross-repo-brief):[ \t]*([^\r\n]+)`)
var directHold = regexp.MustCompile(`(?im)^[ \t*-]*(?:blocked[- ](?:by|on)|waiting (?:on|for)|depends[- ]on):?[ \t*]*(?:decision(?: issue)?[ \t:]+)?(?:(?:https://github\.com/)?([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+))?(?:#|/issues/)([0-9]+)(?:[ \t*.,;)]|$)`)

func parsePR(repo string, pr adapter.DeliveryPR, aliases map[string]string) pull {
	p := pull{src: pr, repo: repo, home: repo}
	text := hidden.ReplaceAllString(strings.ReplaceAll(pr.Body, "\r", ""), "")
	for _, m := range directHold.FindAllStringSubmatch(text, -1) {
		slug := m[1]
		if slug == "" {
			slug = repo
		}
		p.refs = append(p.refs, "https://github.com/"+slug+"/issues/"+m[2])
	}
	ts := trailer.FindAllStringSubmatch(text, -1)
	if len(ts) != 1 {
		return p
	}
	ref := strings.TrimSpace(ts[0][2])
	switch ts[0][1] {
	case "Brief":
		words := strings.Split(ref, ":")
		if len(words) >= 3 && aliases[words[len(words)-3]] != repo {
			return p
		}
		p.key = short(ref)
	case "Cross-repo-brief":
		a, v, ok := strings.Cut(ref, ":")
		if ok && simpleID.MatchString(v) && aliases[a] != "" {
			p.home = aliases[a]
			p.key = v
		}
	}
	return p
}
func (p pull) proof(choice Pick, w work, board *board) (Evidence, bool) {
	pr := p.src
	e := Evidence{Name: fmt.Sprintf("%s #%d", p.repo, pr.Number), Title: pr.Title, URL: fmt.Sprintf("https://github.com/%s/pull/%d", p.repo, pr.Number), State: "Open"}
	if pr.IsDraft {
		e.State = "Draft"
	}
	if slices.Contains(p.refs, choice.URL) {
		e.Reason = "The PR explicitly lists this decision as a dependency."
		return e, true
	}
	if w.key == "" {
		return Evidence{}, false
	}
	e.Reason = "Delivers " + w.key + ". No decision hold confirmed for this PR."
	if p.repo != p.home || pr.BaseRefName != board.snap.Branch {
		return e, false
	}
	if w.partial[pr.Number] {
		e.Reason = "Partial delivery of " + w.key + ". It does not advance the brief."
		return e, false
	}
	if w.status == "todo" || w.status == "in-progress" {
		e.Reason = "Delivery would move " + w.key + " to implemented. That step requires your ruling."
		return e, true
	}
	return e, false
}
func briefEvidence(b *board, w work) Evidence {
	reason := map[string]string{
		"todo":        "A ruling is required before implementation can be recorded.",
		"in-progress": "Recording implementation requires a ruling.",
		"blocked":     "The board marks this brief blocked. A human ruling is required to advance.",
		"implemented": "A ruling is required before verification can be recorded.",
		"verified":    "A ruling is required to mark this brief done.",
	}[w.status]
	return Evidence{Name: w.key, Title: w.title, State: w.status, Reason: reason, URL: b.link(w)}
}

func each(ctx context.Context, boards map[string]*board, fn func(*board)) {
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for _, b := range boards {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				b.failed = true
				return
			}
			fn(b)
		}()
	}
	wg.Wait()
}
func (l *List) inspect(ctx context.Context, src adapter.DeliveryReader, repos []string) {
	if src == nil || len(l.Picks) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	boards := map[string]*board{}
	for _, slug := range repos {
		repo, err := adapter.ParseRepo(slug)
		if err != nil {
			continue
		}
		boards[slug] = &board{repo: repo, files: map[string]string{}, work: map[string]work{}}
	}
	coverage := Coverage{Enabled: true, Repositories: len(boards)}
	numbers := map[string][]int{}
	for _, p := range l.Picks {
		numbers[p.Repo] = append(numbers[p.Repo], p.number)
	}
	each(ctx, boards, func(b *board) {
		s, err := src.Delivery(ctx, b.repo, numbers[b.repo.String()])
		if err != nil {
			b.failed = true
			return
		}
		b.snap = s
		b.failed = s.Partial
	})
	// Only a target repository's own checked-in registry can identify that
	// repository. Never follow a repo named in a PR or an issue.
	const registry = "docs/streams/graph-repos.yaml"
	aliases := map[string]string{}
	var pulls []pull
	byRepo := map[string][]string{}
	for _, p := range l.Picks {
		for _, ref := range p.markers {
			if id := short(ref); id != "" {
				byRepo[p.Repo] = append(byRepo[p.Repo], id)
			}
		}
	}
	each(ctx, boards, func(b *board) {
		if b.snap.Head == "" || len(numbers[b.repo.String()]) == 0 {
			return
		}
		f, err := src.BoardFiles(ctx, b.repo, b.snap.Head, []string{registry})
		if err != nil {
			b.failed = true
			return
		}
		b.files[registry] = f[registry]
	})
	for repo, b := range boards {
		var reg struct {
			Repos map[string]struct{ Repo string }
		}
		if yaml.Unmarshal([]byte(b.files[registry]), &reg) == nil {
			for alias, t := range reg.Repos {
				if t.Repo != repo {
					continue
				}
				if previous, exists := aliases[alias]; exists && previous != repo {
					aliases[alias] = ""
					continue
				}
				aliases[alias] = repo
			}
		}
	}
	for repo, b := range boards {
		if b.snap.NoBranch {
			coverage.NoBranch++
		} else if b.snap.Head == "" {
			continue
		}
		coverage.Checked++
		for _, raw := range b.snap.Pulls {
			if raw.State != "OPEN" {
				continue
			}
			p := parsePR(repo, raw, aliases)
			pulls = append(pulls, p)
			if p.key != "" && len(numbers[p.home]) > 0 {
				byRepo[p.home] = append(byRepo[p.home], p.key)
			}
		}
	}
	coverage.Pulls = len(pulls)
	each(ctx, boards, func(b *board) {
		ids := byRepo[b.repo.String()]
		slices.Sort(ids)
		b.load(ctx, src, slices.Compact(ids))
		var children []string
		for _, w := range b.work {
			if !w.active() || w.gate != "human" || w.ruling != "" {
				continue
			}
			for _, ref := range w.unblocks {
				if id := localRef(ref, b.repo.String(), aliases); id != "" {
					children = append(children, id)
				}
			}
		}
		slices.Sort(children)
		b.load(ctx, src, slices.Compact(children))
	})
	for _, b := range boards {
		coverage.Unlisted += b.unlisted
		if b.snap.Cut {
			coverage.Cut++
		}
		if b.failed {
			coverage.Incomplete = true
		}
	}
	kept := make([]Pick, 0, len(l.Picks))
	for _, p := range l.Picks {
		b := boards[p.Repo]
		if b == nil {
			coverage.Incomplete = true
			kept = append(kept, p)
			continue
		}
		current, ok := b.snap.Decisions[p.number]
		if !ok || p.updated.IsZero() {
			coverage.Incomplete = true
			kept = append(kept, p)
			continue
		}
		if current.State != "OPEN" || !current.UpdatedAt.Equal(p.updated) {
			l.Unknown++
			l.Skipped = append(l.Skipped, Skipped{p.ID, p.Reference, "The issue changed since the inbox checked it. Refresh after the next sync."})
			continue
		}
		p.Impact.Checked = !b.failed
		gated := map[string]work{}
		for _, w := range b.work {
			if !w.holds(p.number, p.markers) {
				continue
			}
			gated[w.key] = w
			p.Impact.Briefs = append(p.Impact.Briefs, briefEvidence(b, w))
		}
		for _, w := range b.work {
			if !w.active() || gated[w.key].key != "" || (w.status != "todo" && w.status != "blocked" && w.status != "in-progress") {
				continue
			}
			for _, dep := range w.depends {
				id := localRef(dep, p.Repo, aliases)
				if parent := gated[id]; parent.key == "" || !slices.ContainsFunc(parent.unblocks, func(ref string) bool { return localRef(ref, p.Repo, aliases) == w.key }) {
					continue
				}
				p.Impact.Later = append(p.Impact.Later, Evidence{Name: w.key, Title: w.title, URL: b.link(w), State: w.status, Reason: "Depends on " + id + ". The parent brief must advance first."})
				break
			}
		}
		for _, pr := range pulls {
			var w work
			if pr.home == p.Repo {
				w = gated[pr.key]
			}
			ev, held := pr.proof(p, w, b)
			if held {
				p.Impact.Held = append(p.Impact.Held, ev)
			} else if ev.URL != "" {
				p.Impact.Related = append(p.Impact.Related, ev)
			}
		}
		for _, set := range [][]Evidence{p.Impact.Held, p.Impact.Related, p.Impact.Later, p.Impact.Briefs} {
			sort.Slice(set, func(i, j int) bool { return set[i].Name < set[j].Name })
		}
		kept = append(kept, p)
	}
	l.Picks = kept
	l.Coverage = coverage
}
func localRef(ref, repo string, aliases map[string]string) string {
	parts := strings.Split(ref, ":")
	if len(parts) >= 3 && aliases[parts[len(parts)-3]] != repo {
		return ""
	}
	if len(parts) == 2 && simpleID.MatchString(parts[1]) {
		if aliases[parts[0]] != repo {
			return ""
		}
		return parts[1]
	}
	return short(ref)
}

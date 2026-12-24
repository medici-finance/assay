package tree

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Landing is a change that landed in another repository, as the clone beside this one tells it.
type Landing struct {
	Cite
	Hash, Subject string
	At            time.Time
	Authors       []fact.Actor
	Briefs        []fact.ID // briefs of this repository that it names itself
	Work          bool      // it holds more than board, briefs and records
}

// landedThere looks up the pull requests of other repositories that open briefs and the change under
// judgement name. One that is not found stays absent, and a rule that needs it cannot check.
func (l *loader) landedThere(ctx context.Context) {
	t := l.t
	want := slices.Clone(t.Cites)
	for _, side := range []*Tree{t, t.Base} {
		if side == nil {
			continue
		}
		for _, b := range side.ByID {
			if b.State.Status.Rank() >= fact.Implemented.Rank() {
				continue
			}
			for _, d := range b.Delivers {
				want = append(want, side.cites(d.In)...)
			}
			for _, e := range b.Events {
				if e.Delivery != nil {
					want = append(want, Cite{e.Delivery.Repo, e.Delivery.PR})
				}
			}
		}
	}
	byRepo := map[string][]int{}
	for _, c := range want {
		if c.Repo != "" && !strings.EqualFold(c.Repo, t.Repo) && c.PR > 0 && !slices.Contains(byRepo[c.Repo], c.PR) {
			byRepo[c.Repo] = append(byRepo[c.Repo], c.PR)
		}
	}
	for repo, prs := range byRepo {
		dir := filepath.Join(filepath.Dir(t.Root), path.Base(repo))
		main := t.beside(ctx, dir, repo)
		if main == "" {
			continue
		}
		out, err := git(ctx, dir, "log", "--first-parent", "--format=%H %s", main, "--")
		if err != nil {
			l.gap("", fmt.Errorf("history of %s: %w", dir, err), false)
			continue
		}
		for line := range strings.SplitSeq(string(out), "\n") {
			hash, subject, _ := strings.Cut(line, " ")
			if n := subjectPR(subject); slices.Contains(prs, n) {
				g := readHistory(ctx, dir, hash+"^1.."+hash)
				if g.Err != nil || len(g.Commits) == 0 {
					continue
				}
				t.There = append(t.There, t.landing(g, Cite{repo, n}))
			}
		}
	}
	slices.SortFunc(t.There, func(a, b Landing) int { return strings.Compare(a.Hash, b.Hash) })
	if t.Base != nil {
		t.Base.There = t.There
	}
}

// beside is the main branch of the clone next to this repository, "" when it is not that one.
func (t *Tree) beside(ctx context.Context, dir, repo string) string {
	if up, err := git(ctx, dir, "rev-parse", "--show-prefix"); err != nil || strings.TrimSpace(string(up)) != "" {
		return "" // git would search upwards and answer for a repository around it
	}
	origin, _ := git(ctx, dir, "config", "--get", "remote.origin.url")
	known := false
	for _, a := range t.Reg.Aliases {
		known = known || strings.EqualFold(a.Repo, repo)
	}
	if of := repoOf(string(origin)); !strings.EqualFold(of, repo) && (of != "" || !known) {
		return ""
	}
	for _, ref := range []string{"refs/remotes/origin/HEAD", "refs/remotes/origin/main", "refs/remotes/origin/master", "refs/heads/main", "refs/heads/master"} {
		if at, err := git(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil {
			return strings.TrimSpace(string(at))
		}
	}
	return ""
}

func (t *Tree) landing(g *Git, c Cite) Landing {
	m := g.Commits[0]
	x := Landing{Cite: c, Hash: m.Hash, Subject: m.Subject, At: m.At}
	for i, k := range g.Commits {
		if i > 0 || len(g.Commits) == 1 {
			x.Authors = append(x.Authors, k.Author)
		}
		x.Work = x.Work || k.Code || slices.ContainsFunc(k.Files, IsWork)
		for _, v := range k.Trailers["brief"] {
			for r := range strings.SplitSeq(v, ",") {
				// Without a repository it is a brief of the other one.
				if ref, ok := ParseRef(strings.TrimSpace(r)); ok && ref.Repo != "" && ref.ID != "" && t.ownAlias(ref.Repo) {
					x.Briefs = append(x.Briefs, ref.ID)
				}
			}
		}
	}
	if _, from, ok := strings.Cut(m.Subject, "/feat/"); ok {
		if p := strings.Split(from, "--"); len(p) == 3 && t.ownAlias(p[0]) {
			x.Briefs = append(x.Briefs, fact.ID(p[1]+"/"+p[2]))
		}
	}
	return x
}

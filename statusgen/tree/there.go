package tree

import (
	"cmp"
	"context"
	"fmt"
	"os"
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

// landedThere looks up the pull requests of other repositories that unfinished briefs and the change under
// judgement name. One that is not found stays absent, and a rule that needs it cannot check.
func (l *loader) landedThere(ctx context.Context) {
	t := l.t
	want := slices.Clone(t.Cites)
	for _, side := range []*Tree{t, t.Base} {
		if side == nil {
			continue
		}
		for _, b := range side.ByID {
			if b.State.Status.Rank() >= fact.Done.Rank() {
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
		dir := t.Clone(ctx, repo)
		main := mainOf(ctx, dir)
		if main == "" {
			continue
		}
		out, err := git(ctx, dir, "log", "--first-parent", "--format=%H %s", main, "--")
		if err != nil {
			l.gap("", fmt.Errorf("history of %s: %w", dir, err), false)
			continue
		}
		if t.Mains == nil {
			t.Mains = map[string][]string{}
		}
		key := strings.ToLower(repo)
		for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
			hash, subject, _ := strings.Cut(line, " ")
			t.Mains[key] = append(t.Mains[key], hash)
			if n := subjectPR(subject); slices.Contains(prs, n) {
				g := readHistory(ctx, dir, hash+"^1.."+hash)
				t.Config.names(g.Commits)
				if g.Err != nil || len(g.Commits) == 0 {
					continue
				}
				t.There = append(t.There, t.landing(g, Cite{repo, n}))
			}
		}
	}
	slices.SortFunc(t.There, func(a, b Landing) int { return strings.Compare(a.Hash, b.Hash) })
	if t.Base != nil {
		t.Base.There, t.Base.Mains = t.There, t.Mains
	}
}

// Clone is the folder with the clone of another repository: where DESK_ROOTS puts it, or next to
// this one and under its name. It is "" when there is none, or when its origin does not say that it
// is that repository.
func (t *Tree) Clone(ctx context.Context, repo string) string {
	dir := cmp.Or(deskRoot(repo), filepath.Join(filepath.Dir(t.Root), path.Base(repo)))
	if up, err := git(ctx, dir, "rev-parse", "--show-prefix"); err != nil || strings.TrimSpace(string(up)) != "" {
		return "" // git would search upwards and answer for a repository around it
	}
	origin, _ := git(ctx, dir, "config", "--local", "--get", "remote.origin.url")
	if of := t.Config.repoOf(string(origin)); !strings.EqualFold(of, repo) && (of != "" || !t.Registered(repo)) {
		return ""
	}
	return dir
}

// deskRoot reads the operator's own map, owner/name=folder,owner/name=folder.
func deskRoot(repo string) string {
	for entry := range strings.SplitSeq(os.Getenv("DESK_ROOTS"), ",") {
		if name, dir, _ := strings.Cut(entry, "="); strings.EqualFold(strings.TrimSpace(name), repo) {
			return strings.TrimSpace(dir)
		}
	}
	return ""
}

// Registered reports a repository that the register of this one lists by name.
func (t *Tree) Registered(repo string) bool {
	for _, a := range t.Reg.Aliases {
		if repo != "" && strings.EqualFold(a.Repo, repo) {
			return true
		}
	}
	return false
}

// Hides reports whether nothing here may name repo, since a reader of this repository may not know
// of it. What nobody stated is taken for the worse: this one is public, and that one is not.
func (t *Tree) Hides(repo string) bool {
	own := t.visibility(t.Repo)
	return own != "private" && own != "internal" && t.visibility(repo) != "public"
}

func (t *Tree) visibility(repo string) string {
	if t.Config == nil {
		return ""
	}
	for slug, v := range t.Config.Repos {
		if strings.EqualFold(slug, repo) {
			return v
		}
	}
	return ""
}

func mainOf(ctx context.Context, dir string) string {
	if dir == "" {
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
		if p := strings.Split(from, "--"); len(p) == 3 && t.own(p[0]) {
			x.Briefs = append(x.Briefs, fact.ID(p[1]+"/"+p[2]))
		}
	}
	return x
}

// InPlaceOf: entry, of a check's repos, names with its owner a repository whose folder is this one's.
// Laid beside the work under test it would cover it, and the check would judge the wrong files.
func (t *Tree) InPlaceOf(entry string) bool {
	name, _, _ := fact.ParseRepo(entry)
	return fact.RepoSlug(entry) != "" && t.Repo != "" && strings.EqualFold(name, path.Base(t.Repo))
}

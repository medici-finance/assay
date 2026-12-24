package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

var (
	objectID  = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
	mergeWord = regexp.MustCompile(`(?i)^merged?\b`)
)

func short(sha string) string { return sha[:min(12, len(sha))] }

func (g *guard) resolve(ref string) (string, error) {
	if g.openErr != nil {
		return "", g.openErr
	}
	return g.repo.Resolve(ref)
}

// history is the set of commits reachable from a revision.
func (g *guard) history(rev string) (map[string]bool, error) {
	if set, ok := g.ancestors[rev]; ok {
		return set, nil
	}
	ids, err := g.repo.Log(rev)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	if g.ancestors == nil {
		g.ancestors = map[string]map[string]bool{}
	}
	g.ancestors[rev] = set
	return set, nil
}

// ahead lists the commits of head that base lacks.
func (g *guard) ahead(base, head string) (ids []string, known map[string]bool, err error) {
	if known, err = g.history(base); err != nil {
		return nil, nil, err
	}
	all, err := g.repo.Log(head)
	for _, id := range all {
		if !known[id] {
			ids = append(ids, id)
		}
	}
	return ids, known, err
}

const skipped = "base checks NOT performed (foreign-commit, merge-masquerade, stray-base, and register-id collision)"

// commits refuses commits that another remote branch also holds, a rebase posing as a merge, and a branch cut from a
// stray local origin/main. What it cannot establish it reports, and lets through.
func (g *guard) commits(r pushed) {
	cannot := func(format string, a ...any) { g.cannotCheck(r.branch, format, a...) }
	if g.remote == "" {
		cannot("the hook was not told which remote this push goes to (no remote-name " +
			"argument), so which refs/remotes/<remote>/main is the base cannot be established — no " +
			"fall-back to origin; " + skipped)
		return
	}
	if !objectID.MatchString(r.sha) {
		cannot("local sha %q is not a well-formed object id — %s", r.sha, skipped)
		return
	}
	base, err := g.resolve("refs/remotes/" + g.remote + "/main")
	stray, noStray := g.resolve("refs/heads/origin/main")
	if err != nil {
		reason := fmt.Sprintf("refs/remotes/%s/main does not resolve: %v", g.remote, err)
		if noStray == nil {
			reason += fmt.Sprintf(" — and a stray local branch refs/heads/origin/main (%s) IS present, "+
				"so the bare spelling would resolve to it; refusing to guess", short(stray))
		}
		cannot("%s — %s", reason, skipped)
		return
	}
	if !g.repo.HasCommit(r.sha) {
		cannot("commit %s is not present in this repository — %s", short(r.sha), skipped)
		return
	}
	if noStray == nil && stray != base {
		g.strayBase(r, stray, base)
	}
	ids, known, err := g.ahead(base, r.sha)
	if err != nil {
		cannot("could not enumerate refs/remotes/%s/main..%s (%v) — foreign-commit and masquerade checks NOT performed",
			g.remote, short(r.sha), err)
		return
	}
	if len(ids) == 0 {
		return
	}
	tips, err := g.repo.Refs()
	if err != nil {
		cannot("could not list refs (%v) — foreign-commit checks NOT performed", err)
		return
	}
	history, err := g.repo.HistoryOf("refs/remotes/")
	if err != nil {
		cannot("could not list refs (%v) — foreign-commit checks NOT performed", err)
		return
	}
	for _, id := range ids {
		message, err := g.repo.CommitMessage(id)
		if err != nil {
			cannot("could not read the subject of %s (%v) — that commit was NOT checked", short(id), err)
			continue
		}
		subject, _, _ := strings.Cut(message, "\n")
		if parents, err := g.repo.Parents(id); !mergeWord.MatchString(subject) {
		} else if err != nil {
			cannot("could not read the parents of %s (%v) — masquerade check NOT performed for that commit", short(id), err)
		} else if len(parents) < 2 {
			g.masquerade.add(fmt.Sprintf("%s: commit %s (%q) claims to be a merge but has fewer than two parents — fake rebase masquerade (#72).",
				r.branch, short(id), subject), fmt.Sprintf("%s: merge-masquerade %s", r.branch, short(id)))
		}
		refs, err := history.Containing(id)
		if err != nil {
			cannot("could not list remote branches containing %s (%v) — foreign-commit check NOT performed for that commit", short(id), err)
			continue
		}
		for _, ref := range refs {
			from := strings.TrimPrefix(ref, "refs/remotes/")
			if from == g.remote+"/"+r.branch || from == g.remote+"/main" || known[tips[ref]] {
				continue
			}
			g.foreign.add(fmt.Sprintf("%s: commit %s (%q) is also reachable from %s — foreign commit dragged in from a sibling branch, "+
				"not main. Re-cut with `git worktree add <path> refs/remotes/%s/main --detach` (#22).", r.branch, short(id), subject, from, g.shown),
				fmt.Sprintf("%s: foreign-commit %s from %s", r.branch, short(id), from))
			break
		}
	}
}

func (g *guard) strayBase(r pushed, stray, base string) {
	from, err := g.repo.MergeBase(r.sha, base)
	if err != nil {
		g.cannotCheck(r.branch, "could not compute the branch point of %s off refs/remotes/%s/main "+
			"(git merge-base failed: %v) — stray-base check NOT performed", short(r.sha), g.remote, err)
		return
	}
	if from != stray {
		return
	}
	behind := ""
	if missing, _, err := g.ahead(r.sha, base); err == nil {
		behind = fmt.Sprintf(", leaving it %d commit(s) behind main", len(missing))
	}
	g.stray.add(fmt.Sprintf("%s: branch point %s is the tip of the STRAY LOCAL branch refs/heads/origin/main, not refs/remotes/%s/main (%s)%s — "+
		"this ref was cut from a stale shadow of main. `git worktree add <path> origin/main --detach` picks refs/heads/ over refs/remotes/ "+
		"and only warns. Re-cut with `git worktree add <path> refs/remotes/%s/main --detach` (#22).",
		r.branch, short(stray), g.shown, short(base), behind, g.shown),
		fmt.Sprintf("%s: stray-base cut from refs/heads/origin/main %s", r.branch, short(stray)))
}

func inRegister(path string) bool {
	return strings.HasPrefix(path, "docs/streams/findings/") || strings.HasPrefix(path, "docs/streams/intake/")
}

// registerID is the id a register entry's frontmatter gives, or "".
func (g *guard) registerID(rev, path string) string {
	if !inRegister(path) {
		return ""
	}
	content, err := g.repo.FileAt(rev, path)
	var front struct {
		ID string `yaml:"id"`
	}
	if err != nil || yaml.Unmarshal([]byte(briefdoc.Frontmatter(content)), &front) != nil {
		return ""
	}
	return front.ID
}

// registerIDs refuses a new register id that another open branch of the same remote claims at another path.
// Whatever cannot be read here is let through.
func (g *guard) registerIDs(r pushed) {
	main, err := g.resolve("refs/remotes/" + g.remote + "/main")
	if err != nil || g.remote == "" || !objectID.MatchString(r.sha) || !g.repo.HasCommit(r.sha) {
		return
	}
	changes, _ := g.repo.Changes(main, r.sha)
	own := map[string]string{}
	for _, c := range changes {
		if c.Status != "A" && c.Status != "M" {
			continue
		}
		if id := g.registerID(r.sha, c.Path); id != "" && g.registerID(main, c.Path) != id {
			own[id] = c.Path
		}
	}
	if len(own) == 0 {
		return
	}
	merged, err := g.history(main)
	if err != nil {
		return
	}
	tips, _ := g.repo.Refs()
	prefix := "refs/remotes/" + g.remote + "/"
	for _, ref := range kit.SortedKeys(tips) {
		head, ours := strings.CutPrefix(ref, prefix)
		if !ours || head == r.branch || head == "main" || head == "HEAD" || strings.Contains(head, "->") || merged[tips[ref]] {
			continue
		}
		source, alive := g.remote+"/"+head, ""
		paths, _ := g.repo.Files(source)
		for _, path := range paths {
			id := g.registerID(source, path)
			if id == "" || own[id] == "" || own[id] == path {
				continue
			}
			if alive == "" {
				alive = g.liveness(head)
			}
			if alive == stale {
				break
			}
			g.claimed.add(fmt.Sprintf("%s: register entry %s claims id %q, already claimed by %s on %s (%s) — rename/re-derive the id before pushing.",
				r.branch, own[id], id, path, source, alive),
				fmt.Sprintf("%s: id %q (%s) also claimed by %s on %s", r.branch, id, own[id], path, source))
		}
	}
}

const stale = "source ref stale"

func (g *guard) liveness(head string) string {
	const unknown = "source ref liveness unverified (remote unreachable)"
	if strings.HasPrefix(g.remote, "-") {
		return unknown
	}
	out, err := exec.Command("git", "ls-remote", "--heads", g.remote, "refs/heads/"+head).Output()
	switch {
	case err != nil:
		return unknown
	case strings.TrimSpace(string(out)) == "":
		return stale
	}
	return "source ref live"
}

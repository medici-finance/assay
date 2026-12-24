package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func merge(args []string) error {
	o, err := parse("merge", args)
	if err != nil {
		return err
	}
	authority := ""
	if !o.dry {
		if authority, err = authorize(o.rulings); err != nil {
			return err
		}
	}
	root, err := checkoutOf(o.repo, o.root)
	if err != nil {
		return err
	}
	p, err := o.fetchPR()
	if err != nil {
		return err
	}
	if err := o.eligible(p); err != nil {
		return err
	}
	if err := pushable(p); err != nil {
		return err
	}
	t, err := assess(root, o, p)
	defer t.close()
	if err != nil {
		return err
	}
	t.print(o.json)
	if t.current {
		fmt.Printf("noop: %s#%d is already current with %s\n", o.repo, o.pr, p.BaseRef)
		return t.logRefused(o, "already-current")
	}
	why := "conflicted"
	switch t.Mergeability {
	case conflicted:
		err = refused("%s has conflicts outside the compiled-in regenerable list (%s):\n  %s\nConflict resolution is AUTHORSHIP, and the "+
			"desk never approves its own content. Dispatch a worker. (Regenerable conflicts also present: %s)",
			o.name(), generated, strings.Join(t.Unlisted, "\n  "), orNone(t.Listed))
	case regenerable:
		why, err = "regenerator-failed", t.regenerate()
	case mergesClean:
	default:
		return unknown(nil, "mergeability was never determined")
	}
	if err == nil && t.Semantic == checkedFailed {
		why, err = "probe-failed", refused("%s — %s", o.name(), t.ProbeDetail)
	}
	if err == nil {
		why, err = "push-destination-refused", checkDestination(t.dir, o.repo)
	}
	if err != nil {
		_ = t.logRefused(o, why)
		return err
	}
	parents := fmt.Sprintf("parent1=%s parent2=%s", short(t.HeadSHA), short(t.BaseSHA))
	how := "clean"
	if t.Listed != nil {
		how = "regenerable-only(" + strings.Join(t.Listed, ",") + ")"
	}
	if o.dry {
		fmt.Printf("dry-run: would merge %s (%s) into %s#%d and push; nothing written\n", short(t.BaseSHA), p.BaseRef, o.repo, o.pr)
		return t.log(o, kit.ResultDryRun, "would-merge "+parents+" disposition="+how)
	}
	if err := kit.AllowWrite(tool, o.repo, o.pr); err != nil {
		return err
	}
	sha, err := t.commit(p, authority)
	if err != nil {
		return err
	}
	if err := t.checkParents(sha, p); err != nil {
		return err
	}
	spec := "HEAD:refs/heads/" + p.HeadRef
	if _, err := runGit(t.dir, "push", "origin", spec); err != nil {
		return unknown(err, "the push of %s was rejected or did not complete. The merge exists only in a scratch worktree that is about to "+
			"be removed, so the PR is unchanged; re-run", clean(spec))
	}
	fmt.Printf("merged: %s#%d now carries a two-parent merge %s of %s (%s)\n", o.repo, o.pr, short(sha), short(t.BaseSHA), p.BaseRef)
	return t.log(o, kit.ResultOK, fmt.Sprintf("%s merge=%s disposition=%s authority=%s", parents, short(sha), how, authority))
}

func (t *trial) log(o options, result, detail string) error {
	return kit.Log(kit.Entry{Tool: tool, Verb: "merge", ArgsDigest: kit.ArgsDigest([]string{o.repo, fmt.Sprint(o.pr)}),
		Repo: o.repo, PR: &o.pr, HeadSHA: &t.HeadSHA, Result: result, Detail: rulingID + " " + detail})
}

func (t *trial) logRefused(o options, why string) error {
	return t.log(o, kit.ResultRefused, fmt.Sprintf("no-write=%s parent1=%s parent2=%s unlisted=%s",
		why, short(t.HeadSHA), short(t.BaseSHA), orNone(t.Unlisted)))
}

func orNone(paths []string) string {
	if paths == nil {
		return "none"
	}
	return strings.Join(paths, " ")
}

func pushable(p *forge.PullRequest) error {
	head := strings.TrimSpace(p.HeadRef)
	if head == "" {
		return unknown(nil, "the PR reported no head branch name, so deskmerge cannot say WHERE a push would land — and it will not find "+
			"out by trying")
	}
	defaults := []string{"main", "master", "trunk", "develop", "release"}
	if slices.Contains(defaults, strings.ToLower(head)) || strings.EqualFold(head, p.BaseRef) {
		return refused("the PR's head branch is %q — deskmerge never pushes to a default branch. R-5 authorizes merging main INTO a PR "+
			"branch and nothing else; merging a PR into main is the human's alone, and deskmerge holds no merge authority over any "+
			"branch but the PR's own", clean(head))
	}
	return nil
}

func checkDestination(dir, repo string) error {
	to, err := originURLs(dir, "--push")
	if err != nil {
		return unknown(err, "cannot resolve where `git push origin` would push from the scratch worktree")
	}
	if len(to) != 1 {
		return refused("`git push origin` would push to %d destinations (%s) — git pushes to every remote.origin.pushurl value, and "+
			"deskmerge pushes to exactly one. Set exactly one push URL naming %s. Nothing was committed or pushed",
			len(to), hide(strings.Join(to, ", ")), clean(repo))
	}
	if !names(to[0], repo) {
		return refused("`git push origin` would push to %s, which does not name %s (pushurl, insteadOf or pushInsteadOf resolve it "+
			"elsewhere) — deskmerge will not push one project's merge to another's. Nothing was committed or pushed",
			hide(to[0]), clean(repo))
	}
	return nil
}

// regenerate settles a conflict in the generated file by running its generator.
func (t *trial) regenerate() error {
	if t.Unlisted != nil {
		return refused("resolveRegenerable called with unlisted conflicts present — refusing rather than resolving half a merge")
	}
	for _, path := range t.Listed {
		if path != generated {
			return refused("%s is not on the regenerable list", clean(path))
		}
	}
	if _, err := command(t.dir, "statusgen", "--root", "."); err != nil {
		return refused("the generator for %s (statusgen) failed, so the conflict is UNRESOLVED. deskmerge commits nothing — a partial "+
			"resolution would be desk-authored content wearing a transport commit's clothes: %s",
			generated, clean(firstLines(err.Error(), 2)))
	}
	body, err := os.ReadFile(filepath.Join(t.dir, generated))
	if err != nil {
		return unknown(err, "cannot read the regenerated %s back", generated)
	}
	if text := "\n" + string(body); strings.Contains(text, "\n<<<<<<< ") && strings.Contains(text, "\n>>>>>>> ") {
		return refused("%s still carries git conflict markers after its generator ran, so the generator did not regenerate it. Staging "+
			"that would put merge markers in the PR's head under a transport commit's message. Nothing committed.", generated)
	}
	if _, err := runGit(t.dir, "add", "--", generated); err != nil {
		return unknown(err, "cannot stage the regenerated %s", generated)
	}
	left, err := unmerged(t.dir)
	if err != nil {
		return unknown(err, "cannot confirm the regenerated tree has no conflicts left")
	}
	if left != "" {
		return refused("hunks remain unmerged after regeneration: %s", clean(strings.Join(strings.Fields(left), " ")))
	}
	return nil
}

func (t *trial) commit(p *forge.PullRequest, authority string) (string, error) {
	how := "a clean auto-merge with zero conflict hunks"
	if t.Listed != nil {
		how = "conflicts confined to the regenerable list (" + strings.Join(t.Listed, " ") + "), resolved by re-running each generator"
	}
	message := fmt.Sprintf(`Merge %s into %s (merge-currency)

Brought current with %[1]s by deskmerge under %[3]s. This commit introduces no
reviewable content: %[4]s.

deskmerge-ruling: %[3]s
deskmerge-authority: %[5]s
deskmerge-parent1: %[6]s
deskmerge-parent2: %[7]s
`, p.BaseRef, p.HeadRef, rulingID, how, authority, t.HeadSHA, t.BaseSHA)
	r, err := git.Open(t.dir)
	sha := ""
	if err == nil {
		sha, err = r.Commit(message, t.HeadSHA, t.BaseSHA)
	}
	if err != nil {
		return "", unknown(err, "the merge commit could not be written; nothing was pushed")
	}
	return sha, nil
}

// checkParents reads the new commit back before it is pushed.
func (t *trial) checkParents(sha string, p *forge.PullRequest) error {
	r, err := git.Open(t.dir)
	if err != nil {
		return unknown(err, "cannot reopen the scratch worktree to verify the commit just written")
	}
	parents, err := r.Parents(sha)
	if err != nil {
		return unknown(err, "cannot read the parents of the commit just written — deskmerge will not push a commit whose shape it could "+
			"not verify")
	}
	if len(parents) != 2 {
		return refused("the resulting commit has %d parent(s), not 2 — this is not a merge. A single-parent result is the #72 masquerade: a "+
			"head that reads as current with %s while carrying none of its history. Rolled back; nothing pushed.",
			len(parents), clean(p.BaseRef))
	}
	if !strings.EqualFold(parents[0], t.HeadSHA) {
		return refused("parent 1 is %s but the PR head was %s — the first parent must be the PR's own history, unchanged. Rolled back; "+
			"nothing pushed.", short(parents[0]), short(t.HeadSHA))
	}
	if !strings.EqualFold(parents[1], t.BaseSHA) {
		return refused("parent 2 is %s but the fetched %s head was %s — the second parent must be the exact base commit this run measured "+
			"against. Rolled back; nothing pushed.", short(parents[1]), clean(p.BaseRef), short(t.BaseSHA))
	}
	return nil
}

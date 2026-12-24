package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/gitkeep"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	checkedClean  = "checked-clean"
	checkedFailed = "checked-failed"
	couldNotCheck = "could-not-check"
	notChecked    = "not-checked"

	mergesClean = "clean"
	regenerable = "regenerable-only" // every conflict is in the one generated file
	conflicted  = "conflicted"

	generated = "STATUS.md" // statusgen writes it, so a conflict in it can be settled without a decision
)

var gitVerbs = []string{"add", "diff", "merge", "push", "remote", "worktree"}

// trial is a merge tried out in a worktree of its own, and the report of it.
type trial struct {
	Repo         string   `json:"repo"`
	PR           int      `json:"pr"`
	Base         string   `json:"base"`
	Head         string   `json:"head"`
	BaseSHA      string   `json:"baseSHA"`
	HeadSHA      string   `json:"headSHA"`
	MergeBase    string   `json:"mergeBase"`
	Behind       int      `json:"behind"`
	Ahead        int      `json:"ahead"`
	BehindState  string   `json:"behindState"`
	Mergeability string   `json:"mergeability"`
	Listed       []string `json:"conflictedListedPaths"`
	Unlisted     []string `json:"conflictedUnlistedPaths"`
	Drift        []string `json:"ciContractDriftPaths"`
	DriftState   string   `json:"ciContractDriftState"`
	Semantic     string   `json:"semanticValidity"`
	ProbeDetail  string   `json:"probeDetail,omitempty"`
	Notes        []string `json:"notes,omitempty"`

	root, dir string
	current   bool
}

func (t *trial) note(s string) { t.Notes = append(t.Notes, s) }

func (t *trial) print(asJSON bool) {
	if asJSON {
		b, _ := json.MarshalIndent(t, "", "  ")
		fmt.Println(string(b))
		return
	}
	var w strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&w, format+"\n", a...) }
	line("%s#%d  %s -> %s", t.Repo, t.PR, t.Head, t.Base)
	line("  head          %s", short(t.HeadSHA))
	line("  base          %s (%s)", short(t.BaseSHA), t.Base)
	line("  merge-base    %s", short(t.MergeBase))
	line("  currency      %s — behind %d, ahead %d", t.BehindState, t.Behind, t.Ahead)
	line("  mergeability  %s (TEXTUAL only)", t.Mergeability)
	if t.Listed != nil {
		line("    regenerable conflicts: %s", strings.Join(t.Listed, " "))
	}
	if t.Unlisted != nil {
		line("    UNLISTED conflicts:    %s", strings.Join(t.Unlisted, " "))
	}
	if t.Drift == nil {
		line("  ci-contract   %s", t.DriftState)
	} else {
		line("  ci-contract   %s — main gained CI machinery this branch has never run:\n    %s\n"+
			"    A check failing on this branch may be THIS, not a defect in the branch.", t.DriftState, strings.Join(t.Drift, "\n    "))
	}
	switch {
	case t.Semantic == notChecked:
		line("  semantic      %s — deskmerge did NOT evaluate whether the merged tree is self-consistent.\n"+
			"    A textually-clean merge of two individually-green branches can still be invalid\n"+
			"    (#912/#913). Re-run with --probe to build the merged tree.", t.Semantic)
	case t.ProbeDetail != "":
		line("  semantic      %s — %s", t.Semantic, t.ProbeDetail)
	default:
		line("  semantic      %s", t.Semantic)
	}
	for _, n := range t.Notes {
		line("  note: %s", n)
	}
	fmt.Print(w.String())
}

func short(sha string) string {
	if sha == "" {
		return "(unknown)"
	}
	return sha[:min(12, len(sha))]
}

func runGit(dir string, args ...string) (string, error) {
	if !slices.Contains(gitVerbs, args[0]) {
		return "", fmt.Errorf("gitexec: %s: verb %q is not allowlisted for this tool", tool, args[0])
	}
	out, err := git.Tool(tool, dir, args...)
	if err != nil {
		err = errors.New(clean(err.Error()))
	}
	return out, err
}

// command runs a program with this process's own environment.
func command(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	var out, errs bytes.Buffer
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, &out, &errs
	err := cmd.Run()
	if err != nil {
		err = fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, forge.RedactUserinfo(clean(strings.TrimSpace(errs.String()))))
	}
	return strings.TrimSpace(out.String()), err
}

// checkoutOf finds the local checkout of repo and refuses one whose origin is not, or not only, that repository.
func checkoutOf(repo, dir string) (string, error) {
	if dir = strings.TrimSpace(dir); dir == "" {
		dir = kit.RootFor(repo)
	}
	if dir == "" {
		return "", unknown(nil, "no local checkout is configured for %s — set DESK_ROOTS or pass --repo-root <dir>. deskmerge computes "+
			"the merge locally and cannot answer without one", clean(repo))
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", unknown(err, "cannot resolve %s", dir)
	}
	if _, err := git.Open(root); err != nil {
		return "", unknown(err, "%s is not a git checkout", root)
	}
	urls, err := originURLs(root)
	if err != nil {
		return "", unknown(err, "%s has no `origin` remote git can resolve to fetch from", root)
	}
	if len(urls) != 1 {
		return "", refused("%s's origin resolves to %d fetch URLs (%s) — a multi-valued remote.origin.url list names no single project, "+
			"so deskmerge will not compute a merge in it. Set exactly one", root, len(urls), hide(strings.Join(urls, ", ")))
	}
	if !names(urls[0], repo) {
		return "", refused("%s's origin is %s, which does not name %s — deskmerge will not compute a merge in one project's checkout "+
			"and push it to another's", root, hide(urls[0]), clean(repo))
	}
	return root, nil
}

func hide(url string) string { return forge.RedactUserinfo(clean(url)) }

func originURLs(dir string, more ...string) (urls []string, err error) {
	out, err := runGit(dir, append(append([]string{"remote", "get-url"}, more...), "--all", "origin")...)
	if err != nil {
		return nil, err
	}
	if urls = lines(out); urls == nil {
		return nil, errors.New("git resolved no URL for origin")
	}
	return urls, nil
}

func lines(text string) (out []string) {
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func names(url, repo string) bool {
	url = strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(url)), "/"), ".git")
	repo = strings.ToLower(repo)
	return strings.HasSuffix(url, "/"+repo) || strings.HasSuffix(url, ":"+repo)
}

// fetch reads the origin's address again: the checkout's settings may have changed since it was first checked.
func fetch(root, repo string, refspecs ...string) error {
	urls, err := originURLs(root)
	if err != nil {
		return err
	}
	if len(urls) != 1 {
		return fmt.Errorf("origin resolves to %d fetch URLs; fetching from exactly one", len(urls))
	}
	url := urls[0]
	if !names(url, repo) {
		return fmt.Errorf("origin %s does not name %s", hide(url), clean(repo))
	}
	from := git.Remote{URL: url}
	switch lower := strings.ToLower(url); {
	case strings.HasPrefix(lower, "https://"):
		role, _, err := cred.SessionRole(tool)
		if err != nil {
			return unknown(err, "cannot resolve the deskmerge App role to fetch %s", clean(repo))
		}
		if from, _, err = forge.GitRemote(repo, role, url); err != nil {
			return err
		}
	case !filepath.IsAbs(url) && !strings.HasPrefix(lower, "file://"):
		return fmt.Errorf("origin %s is not an https URL or a local repository — no in-process transport carries it", hide(url))
	}
	r, err := git.Open(root)
	if err != nil {
		return err
	}
	return r.Fetch(from, false, refspecs...)
}

// fetchBoth fetches the base and the pull request's head, which is kept in a temporary reference only for as long as the
// fetch needs one.
func (t *trial) fetchBoth(o options, p *forge.PullRequest) error {
	temp, err := gitkeep.BeginTempRef(t.root)
	if err != nil {
		return unknown(err, "cannot reserve the operation's temporary fetch reference")
	}
	head := ""
	defer func() {
		if head == "" {
			_, _ = temp.Observe()
		}
		if err := temp.Complete(); err != nil {
			fmt.Fprintf(os.Stderr, "deskmerge: warning: temporary fetch ref %s was not removed (%s); its receipt is retained; recovery "+
				"requires confirmed producer completion before a later `deskwt maintain objects --apply` pass\n",
				temp.Name, clean(err.Error()))
		}
	}()
	tracked := "refs/remotes/origin/" + p.BaseRef
	if err := fetch(t.root, o.repo, "+refs/heads/"+p.BaseRef+":"+tracked, fmt.Sprintf("+refs/pull/%d/head:%s", p.Number, temp.Name)); err != nil {
		return unknown(err, "cannot fetch %s's %s and refs/pull/%d/head — an unfetched ref makes every currency verdict unverifiable. "+
			"deskmerge reports could-not-check rather than answering from a stale local ref", clean(o.repo), clean(p.BaseRef), p.Number)
	}
	r, err := t.reopen()
	if err != nil {
		return err
	}
	base, err := r.Resolve(tracked)
	if err != nil {
		return unknown(err, "cannot resolve origin/%s after fetching it", clean(p.BaseRef))
	}
	if head, err = temp.Observe(); err != nil {
		return unknown(err, "cannot resolve the fetched PR head")
	}
	if !strings.EqualFold(head, p.HeadSHA) {
		return unknown(nil, "GitHub reported head %s but refs/pull/%d/head fetched %s — the PR moved mid-run. Every verdict is relative "+
			"to a head, so deskmerge answers about neither; re-run", short(clean(p.HeadSHA)), p.Number, short(head))
	}
	t.BaseSHA, t.HeadSHA = base, head
	return nil
}

func (t *trial) reopen() (*git.Repo, error) {
	r, err := git.Open(t.root)
	if err != nil {
		return nil, unknown(err, "cannot reopen %s after fetching", clean(t.root))
	}
	return r, nil
}

// assess tries the merge. The trial it returns must be closed, also after an error.
func assess(root string, o options, p *forge.PullRequest) (*trial, error) {
	t := &trial{Repo: o.repo, PR: p.Number, Base: p.BaseRef, Head: p.HeadRef, Mergeability: couldNotCheck, BehindState: couldNotCheck,
		DriftState: couldNotCheck, Semantic: notChecked, root: root}
	if err := t.fetchBoth(o, p); err != nil {
		return t, err
	}
	r, err := t.reopen()
	if err != nil {
		return t, err
	}
	if t.MergeBase, err = r.MergeBase(t.HeadSHA, t.BaseSHA); err != nil {
		return t, unknown(err, "the head and the base have no common ancestor git can find — deskmerge cannot compute currency between "+
			"two unrelated histories")
	}
	if t.Ahead, err = r.AheadCount(t.MergeBase, t.HeadSHA); err != nil {
		return t, unknown(err, "cannot count the head's own commits since the merge base")
	}
	if t.Behind, err = r.AheadCount(t.MergeBase, t.BaseSHA); err != nil {
		return t, unknown(err, "cannot count the distance between the head and the base")
	}
	t.BehindState = checkedClean

	onBase, err := r.Changes(t.MergeBase, t.BaseSHA)
	if err != nil {
		t.note("could-not-check: the CI-contract diff failed, so a check failing on this branch cannot be told apart from a defect in it")
	} else {
		t.DriftState = checkedClean
		for _, c := range onBase {
			if strings.HasPrefix(c.Path+"/", ".github/workflows/") || strings.HasPrefix(c.Path+"/", ".github/scripts/") {
				t.Drift = append(t.Drift, c.Path)
			}
		}
	}
	if t.Behind == 0 {
		t.current, t.Mergeability = true, mergesClean
		if o.probe {
			t.note("--probe not run: the branch is already current, so there is no merged tree distinct from the head that CI already builds")
		}
		return t, nil
	}

	dir, err := os.MkdirTemp("", "deskmerge-")
	if err != nil {
		return t, unknown(err, "cannot create a scratch directory")
	}
	if _, err := runGit(root, "worktree", "add", "--detach", "--quiet", dir, t.HeadSHA); err != nil {
		_ = os.RemoveAll(dir)
		return t, unknown(err, "cannot create a scratch worktree at %s", short(t.HeadSHA))
	}
	t.dir = dir
	if _, err := runGit(dir, "merge", "--no-ff", "--no-commit", t.BaseSHA); err != nil {
		return t, t.conflicts()
	}
	t.Mergeability = mergesClean
	if o.probe {
		t.probe(r, onBase)
	}
	return t, nil
}

func (t *trial) close() {
	if t.dir == "" {
		return
	}
	_, _ = runGit(t.dir, "merge", "--abort")
	_, _ = runGit(t.root, "worktree", "remove", "--force", t.dir)
	_ = os.RemoveAll(t.dir)
	_, _ = runGit(t.root, "worktree", "prune")
}

func unmerged(dir string) (string, error) {
	return runGit(dir, "diff", "--name-only", "--diff-filter=U")
}

func (t *trial) conflicts() error {
	out, err := unmerged(t.dir)
	if err != nil {
		return unknown(err, "the merge failed and the conflicted path list could not be read either — deskmerge cannot say WHY it "+
			"failed, so it says nothing about it")
	}
	paths := lines(out)
	if paths == nil {
		return unknown(nil, "`git merge` failed but reported ZERO unmerged paths — the failure is something other than a conflict (a "+
			"hook, a lock, a full disk), and deskmerge will not report a conflict it cannot name")
	}
	slices.Sort(paths)
	for _, path := range paths {
		if path == generated {
			t.Listed = append(t.Listed, path)
		} else {
			t.Unlisted = append(t.Unlisted, path)
		}
	}
	t.Mergeability = regenerable
	if t.Unlisted != nil {
		t.Mergeability = conflicted
	}
	return nil
}

// probe builds every Go module of the merged tree that either side changed.
func (t *trial) probe(r *git.Repo, onBase []git.Change) {
	t.Semantic = couldNotCheck
	onHead, err := r.Changes(t.MergeBase, t.HeadSHA)
	if err != nil || t.DriftState == couldNotCheck {
		t.ProbeDetail = "the changed-path sets could not be read, so there is nothing to scope a probe to"
		return
	}
	modules := goModules(t.dir)
	hit := map[string]bool{}
	for _, c := range slices.Concat(onBase, onHead) {
		hit[moduleOf(modules, c.Path)] = true
	}
	modules = slices.DeleteFunc(modules, func(m string) bool { return !hit[m] })
	if len(modules) == 0 {
		t.ProbeDetail = "no buildable module in the merged tree was touched by either side — deskmerge has no probe that applies here, " +
			"which is not the same as a tree that builds"
		return
	}
	for _, m := range modules {
		out, err := command(filepath.Join(t.dir, m), "go", "build", "./...")
		if err != nil {
			t.Semantic = checkedFailed
			t.ProbeDetail = fmt.Sprintf("the MERGED tree does not build: `go build ./...` in %s failed. This is the class no textual "+
				"conflict check can see — two individually-green branches, invalid against each other. It is worker work, not "+
				"merge-currency work. %s", m, clean(firstLines(out+" "+err.Error(), 3)))
			return
		}
	}
	t.Semantic = checkedClean
	t.ProbeDetail = "the merged tree builds under the compiled-in probe — which is a BUILD, not a test run, and is blind to any collision " +
		"the compiler cannot see"
}

func firstLines(s string, n int) string {
	all := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(all[:min(n, len(all))], " / ")
}

func goModules(root string) (dirs []string) {
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil: // an unreadable directory is left out
		case d.IsDir():
			if slices.Contains([]string{".git", "vendor", "node_modules", "testdata"}, d.Name()) {
				return filepath.SkipDir
			}
		case d.Name() == "go.mod":
			if rel, err := filepath.Rel(root, filepath.Dir(path)); err == nil {
				dirs = append(dirs, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	slices.Sort(dirs)
	return dirs
}

// moduleOf is the deepest module that holds file, or "".
func moduleOf(modules []string, file string) (best string) {
	for _, m := range modules {
		if m == "." && best == "" || strings.HasPrefix(file, m+"/") && len(m) > len(best) {
			best = m
		}
	}
	return best
}

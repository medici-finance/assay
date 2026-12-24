package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cellcache"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// resolved follows the links of the part of a path that exists.
func resolved(path string) string {
	path = filepath.Clean(path)
	tail := ""
	for at := path; ; {
		if real, err := filepath.EvalSymlinks(at); err == nil {
			return filepath.Join(real, tail)
		}
		up := filepath.Dir(at)
		if up == at {
			return path
		}
		tail = filepath.Join(filepath.Base(at), tail)
		at = up
	}
}

// within is whether path lies in dir, whatever names lead there.
func within(dir, path string) bool {
	rel, err := filepath.Rel(resolved(dir), resolved(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func gitSays(dir string, args ...string) (string, error) {
	r := call(dir, nil, "git", args...)
	if r.Failed() {
		return "", r.Fail(kit.ExitUnverifiable, "`git %s` failed in %s", strings.Join(args, " "), dir)
	}
	return strings.TrimSpace(r.Stdout), nil
}

const homesDir = "/private/tmp"

// operatorHome checks the worktree that a dry run is to be shown with.
func operatorHome(root, path string) (string, error) {
	common, err := gitSays(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", unsure(stepWorktree, err, "cannot resolve the item repo's git-common-dir under %s — the stated --worktree "+
			"cannot be checked against a repo whose own state is unreadable.", root)
	}
	common = resolved(common)
	shared := resolved(filepath.Dir(common))
	home, err := filepath.Abs(path)
	if err != nil {
		return "", refuse(stepWorktree, "--worktree %q cannot be made absolute (%v).", path, err)
	}
	home = resolved(home)
	if home == shared {
		return "", refuse(stepWorktree, "--worktree %q resolves to the shared checkout (%s) — the isolation floor. An agent's "+
			"home is never the shared checkout; that is exactly the placement this verb refuses to render.", path, shared)
	}
	if !(filepath.Dir(home) == resolved(homesDir) && strings.HasPrefix(filepath.Base(home), "tracker-")) &&
		!strings.HasPrefix(home, resolved(filepath.Join(shared, ".claude", "worktrees"))+string(filepath.Separator)) {
		return "", refuse(stepWorktree, "--worktree %q resolves to %s, outside the sanctioned worktree prefixes "+
			"(%s/tracker-* or <repo-root>/.claude/worktrees/).", path, home, homesDir)
	}
	if top, err := gitSays(home, "rev-parse", "--show-toplevel"); err != nil || resolved(top) != home {
		return "", refuse(stepWorktree, "--worktree %q is not a registered git worktree (its `rev-parse --show-toplevel` is not "+
			"the path itself) — a typo or a plain directory is refused, never rendered.", path)
	}
	if own, err := gitSays(home, "rev-parse", "--path-format=absolute", "--git-common-dir"); err != nil || resolved(own) != common {
		return "", refuse(stepWorktree, "--worktree %q is a worktree of a DIFFERENT repo (its git-common-dir is not the item "+
			"repo's) — the item's agent must be homed in the item's own repo.", path)
	}
	return home, nil
}

// resumed is the source of the open change that a dispatch continues.
type resumed struct {
	branch, head string
	verified     bool
	fromBrief    bool // the change delivers a brief of its own repository
}

var fullID = regexp.MustCompile("^[0-9a-f]{40}$|^[0-9a-f]{64}$")

// readResume reads the change that --pr names and fetches its branch, so that the worktree starts at the forge's head.
func (p *plan) readResume(o *options) error {
	if !o.resumes() {
		return nil
	}
	pr, err := func() (*forge.PullRequest, error) {
		f, repo, err := openForge(p.repo, dispatcherRole)
		if err != nil {
			return nil, err
		}
		pr, err := f.GetPullRequest(repo, o.pr)
		if err == nil && pr == nil {
			err = fmt.Errorf("forge returned no change")
		}
		return pr, err
	}()
	if err != nil {
		return kit.Unverifiablef(err, "cannot read resume source for %s#%d; nothing was claimed", p.repo, o.pr)
	}
	b := pr.HeadRef
	switch {
	case pr.State != "open" || pr.MergedAt != "":
		return kit.Refused("resume requires an open change; nothing was claimed")
	case pr.CrossRepo != forge.CrossRepoSame:
		return kit.Refused("resume requires a source branch confirmed in the target repository; fork or unknown source repository " +
			"cannot use origin")
	case !branchName.MatchString(b), strings.HasSuffix(b, "/"), strings.HasSuffix(b, "."), strings.HasSuffix(b, ".lock"),
		strings.Contains(b, ".."), strings.Contains(b, "//"), strings.Contains(b, "/."):
		return kit.Unverifiable("resume source branch is missing or invalid; nothing was claimed", nil)
	case !fullID.MatchString(pr.HeadSHA):
		return kit.Unverifiable("resume head is missing or invalid; nothing was claimed", nil)
	case o.branch != "" && o.branch != b:
		return kit.Refusedf("--branch %q differs from the change's source branch %q; nothing was claimed", o.branch, b)
	}
	p.branch, p.resume = b, &resumed{branch: b, head: pr.HeadSHA, fromBrief: workref.DeliveredBrief(pr.Body) != ""}
	if o.dryRun {
		return nil
	}
	if err := fetchBranch(o.root, p.repo, b); err != nil {
		return kit.Unverifiable("cannot refresh resume source branch; nothing was claimed", err)
	}
	r := call(o.root, nil, "git", "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+b+"^{commit}")
	if r.Failed() || strings.TrimSpace(r.Stdout) != pr.HeadSHA {
		return kit.Unverifiable("resume source branch does not resolve to the forge head; nothing was claimed — refresh and retry", r.Err)
	}
	p.resume.verified = true
	return nil
}

func fetchBranch(root, slug, branch string) error {
	role, _, err := cred.SessionRole("deskdispatch resume")
	if err != nil {
		return err
	}
	remote, err := forge.CheckoutRemote(root, slug, role)
	if err != nil {
		return err
	}
	r, err := git.Open(root)
	if err != nil {
		return err
	}
	return r.Fetch(remote, false, "+refs/heads/"+branch+":refs/remotes/origin/"+branch)
}

// makeHome has deskwt cut the worktree. The error is for a base that was not verified.
func (p *plan) makeHome(o *options) (r kit.ToolRun) {
	args := []string{"add", p.name}
	if p.detached {
		args = append(args, "--detach")
	} else {
		args = append(args, "--branch", p.branch)
	}
	base := "refs/remotes/origin/main"
	switch {
	case o.targeted():
		if base = o.targetHead; !o.verifier() || !p.detached || o.target().Problem() != "" {
			r.Err = kit.Refused("pre-merge verifier allocation lacks a detached verifier home and a full target head")
			return r
		}
	case o.resumes():
		s := p.resume
		if s == nil || !s.verified || s.branch != p.branch || !fullID.MatchString(s.head) || p.detached {
			r.Err = kit.Refused("resume allocation lacks a verified source branch and head")
			return r
		}
		base = s.head
		args = append(args, "--upstream", "refs/remotes/origin/"+p.branch, "--adopt-run", p.claimKey)
		if s.fromBrief {
			args = append(args, "--handoff-brief")
		}
	}
	args = append(args, "--base", base)
	if o.verifier() {
		args = append(args, "--verify-parent")
		for _, s := range p.siblings {
			args = append(args, "--sibling", s)
		}
	}
	return call(o.root, nil, "deskwt", append(args, "--role", p.role)...)
}

func isAbsolute(home string) bool {
	return filepath.IsAbs(home) || runtime.GOOS == "windows" && windowsPath.MatchString(home)
}

var windowsPath = regexp.MustCompile(`^(\\\\|//|[A-Za-z]:[\\/])`)

// The markers by which deskwt says why it kept or refused a worktree.
const (
	holderFree     = "All four holder checks passed"
	holderKept     = "Holder kept:"
	holderStranded = "\nStranded holder:"
	briefHandoff   = "brief-checkout-handoff-v1"
)

var staleTarget = regexp.MustCompile(`(?m)never clobbered\): ([^\r\n]+)`)

// homeHint explains the refusals of deskwt that have a known cause.
func homeHint(o *options, branch, said string) string {
	has := func(s string) bool { return strings.Contains(said, s) }
	reclaim := "`deskwt remove <path>`"
	if m := staleTarget.FindStringSubmatch(said); m != nil && isAbsolute(m[1]) {
		reclaim = removeCommand(m[1])
	}
	switch {
	case o.review():
		return "Each review dispatch allocates a fresh detached reviewer worktree. Preserve earlier review " +
			"evidence; cleanup is not a prerequisite. Stop on this allocation failure and inspect deskwt's diagnostic."
	case o.verifier():
		return "A verifier worktree is cut DETACHED off origin/main under its own name and touches no feature " +
			"branch, so this is not a branch collision — most often the verifier's own target dir already exists " +
			"from an earlier pass on the same session key; reclaim it (" + reclaim + ") before re-dispatching."
	case has(holderFree) && !has(holderKept):
		return "The branch " + branch + " is held by another worktree that is clean, pushed, unlocked and " +
			"unclaimed (deskwt reports each check below). Nothing was removed. Once no process is still working " +
			"there, run the `deskwt remove` line deskwt printed, then re-dispatch."
	case has(holderStranded):
		return "The branch " + branch + " is held by a worktree outside the sanctioned prefixes that is clean, " +
			"pushed and locked by no session (deskwt names it below). No desk verb removes it: a person runs the " +
			"two git commands `deskwt stranded` prints for it, then re-dispatches."
	case has("Not adopted as a finished home"):
		return "An earlier home of this item exists but is NOT provably finished (deskwt names the failed clause " +
			"below) — it may hold work the forge does not. Inspect it; push or discard that work, or let its owner " +
			"finish, then re-dispatch. Do not remove it unread."
	case has("never clobbered"):
		return "The worktree TARGET DIRECTORY already exists and deskwt never clobbers one — this is a stale " +
			"directory on this session key, NOT a branch collision and NOT a delivered brief, so do not look " +
			"for a PR. Reclaim the directory deskwt named (" + reclaim + ") and re-dispatch."
	case has("CHECKED OUT in the worktree"):
		return "The brief's branch " + branch + " is CHECKED OUT and ACTIVE in another worktree — an agent may " +
			"still be working on it. Find that worktree (deskwt named it) and finish or reclaim it before " +
			"re-dispatching; do not look for a PR first."
	case has("no worktree holds it"),
		has("checked out in NO worktree"):
		return "The brief's branch " + branch + " already exists and no worktree holds it — the brief is DELIVERED " +
			"(look for a merged or open PR before re-dispatching), not a transient tree fault."
	case has("cannot parse origin repo"),
		has("cannot parse owner/repo"):
		return "the checkout's origin remote could not be parsed — run `git -C <root> remote get-url origin` " +
			"and see the deskwt README's supported remote shapes; the branch was NOT the cause."
	case has("already exists"):
		return "For a fresh dispatch this is most often the brief's branch " + branch + " already existing " +
			"— i.e. the brief is already delivered or in progress (look for a merged or open PR before " +
			"re-dispatching), not a transient tree fault."
	}
	return "no cause is guessed for this failure — it matches neither a known branch-collision nor an " +
		"origin-remote-parse pattern; nothing was created."
}

// admitStorage defers a dispatch while a volume is short of space, under the cell's cache policy or the operator's floor.
func admitStorage(o *options) error {
	var policy *cellcache.Policy
	if v := os.Getenv(cellcache.EnvPolicy); v != "" {
		policy = &cellcache.Policy{}
		err := json.Unmarshal([]byte(v), policy)
		if err != nil {
			err = fmt.Errorf("invalid managed cache policy: %w", err)
		} else {
			err = policy.Validate()
		}
		if err != nil {
			return kit.Unverifiable("storage-deferred: invalid cache policy", err)
		}
	}
	floor := uint64(0)
	if policy != nil {
		floor = policy.Floor
	}
	if v, set := os.LookupEnv("DESK_MIN_FREE_BYTES"); set {
		var err error
		if floor, err = strconv.ParseUint(v, 10, 64); err != nil {
			return kit.Unverifiable("storage-deferred: DESK_MIN_FREE_BYTES must be a nonnegative byte count", err)
		}
	}
	if policy != nil {
		r := cellcache.Admit(*policy, o.dryRun)
		raw, _ := json.Marshal(r)
		fmt.Fprintf(os.Stderr, "storage-admission %s\n", raw)
		if r.Outcome != cellcache.Clean {
			err := &cellcache.DeferredError{Report: r}
			return kit.Unverifiable(err.Error(), err)
		}
	}
	if floor == 0 {
		return nil
	}
	root := o.root
	if root == "" {
		root = "."
	}
	for _, path := range []string{root, os.TempDir()} {
		free, err := freeBytes(path)
		report := struct {
			Path      string  `json:"path"`
			Minimum   uint64  `json:"minimum_free_bytes"`
			Available *uint64 `json:"available_bytes"`
			DryRun    bool    `json:"dry_run"`
			Outcome   string  `json:"outcome"`
		}{path, floor, &free, o.dryRun, "admitted"}
		if err != nil {
			report.Available = nil
		}
		if err != nil || free < floor {
			report.Outcome = "storage-deferred"
		}
		raw, _ := json.Marshal(report)
		fmt.Fprintf(os.Stderr, "storage-volume %s\n", raw)
		if err != nil {
			return kit.Unverifiable("storage-deferred: cannot measure available space at "+path, err)
		}
		if free < floor {
			return kit.Unverifiablef(nil, "storage-deferred: %s has %d available bytes, requires %d; free space and retry the same "+
				"item (nothing claimed)", path, free, floor)
		}
	}
	return nil
}

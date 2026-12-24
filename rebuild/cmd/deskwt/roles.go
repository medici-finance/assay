package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/preflight"
)

// roleNames is how each role's worktree and branch start. retired is a start that older worktrees have.
var roleNames = []struct{ role, prefix, retired string }{
	{"desk", "the-desk", ""},
	{"intake-loop", "intake-loop", ""},
	{"issue-loop", "intake-desk", ""},
	{"reviewer", "review-desk", "pr-review-desk"},
	{"verifier", "verify-desk", ""},
	{"worker", "worker-desk", ""},
}

// findRole takes a role or a name of the loop that acts as it.
func findRole(raw string) (role, prefix, retired string, ok bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	acts, _ := cred.RoleForLoop(raw)
	for _, name := range []string{raw, acts} {
		for _, r := range roleNames {
			if r.role == name {
				return r.role, r.prefix, r.retired, true
			}
		}
	}
	return "", "", "", false
}

func roleSpellings() string {
	var roles []string
	for _, r := range roleNames {
		roles = append(roles, r.role)
	}
	return strings.Join(roles, ", ") + " (or a loop name: " + strings.Join(cred.RoleLoops(), ", ") + ")"
}

// roleOfPath names the loop whose role worktree a path is, or "".
func roleOfPath(path string) (loop string) {
	longest := 0
	for _, r := range roleNames {
		for _, prefix := range []string{r.prefix, r.retired} {
			if n := len(prefix); n > longest && strings.HasPrefix(filepath.Base(path), leaf+prefix+"-") {
				loop, longest = r.prefix, n
			}
		}
	}
	return loop
}

// identity is a role's account as a committer. The zero identity commits as nobody.
type identity struct{ role, name, email string }

func roleIdentity(raw string) (id identity, err error) {
	role, _, _, ok := findRole(raw)
	if !ok {
		return id, kit.Refused("refused: --role " + raw + " is not a desk role; must be one of: " + roleSpellings())
	}
	id.role = role
	id.name, id.email, err = kit.RoleCommitIdentity(role)
	return id, err
}

// stamp makes a worktree commit as this identity whatever the shared configuration says.
func (id identity) stamp(rt string) error {
	if _, err := gitIn(rt, "config", "extensions.worktreeConfig", "true"); err != nil {
		return kit.Unverifiable("cannot enable worktree-scoped config at "+rt, err)
	}
	for _, key := range []string{"author.name", "author.email", "committer.name", "committer.email"} {
		if _, err := gitIn(rt, "config", "--worktree", "--unset-all", key); err != nil && !exitedWith(err, nothingToUnset) {
			return kit.Unverifiable("cannot remove the inherited worktree "+key+" at "+rt, err)
		}
	}
	return id.set(rt, "user")
}

const nothingToUnset = 5

func (id identity) set(rt, section string) error {
	for _, kv := range [][2]string{{section + ".name", id.name}, {section + ".email", id.email}} {
		if _, err := gitIn(rt, "config", "--worktree", kv[0], kv[1]); err != nil {
			return kit.Unverifiable("cannot set worktree "+kv[0]+" at "+rt, err)
		}
	}
	return nil
}

// equip stamps a worktree and, for a role, gives it the role's own transport. It returns what it did.
func (id identity) equip(rt, slug string) (string, error) {
	if err := id.stamp(rt); err != nil {
		return "", err
	}
	if id.role == "" {
		return "identity CLEARED (no --role; a commit here fails closed until an identity is set)", nil
	}
	transport, err := wire(rt, id.role, slug)
	return "identity " + kit.RoleAccountLabel(id.role) + "; " + transport, err
}

func (a *act) wireRole() error {
	id, err := roleIdentity(a.String("role"))
	if id.role == "" {
		return err
	}
	path := a.args[0]
	if strings.TrimSpace(path) == "" {
		return kit.Refused("refused: wire-role needs the path of the worktree to wire")
	}
	rt := resolved(path)
	if info, statErr := os.Stat(rt); statErr != nil || !info.IsDir() {
		return kit.Unverifiable("wire-role: "+path+" is not an existing directory", statErr)
	}
	if err := mustBeLinked(rt); err != nil {
		return err
	}
	if err != nil {
		return err
	}
	slug, err := slugOf(rt)
	if err != nil {
		return kit.Unverifiable("wire-role: cannot read the owner/repo of origin at "+rt, err)
	}
	if err := id.stamp(rt); err != nil {
		return err
	}
	for _, section := range []string{"author", "committer"} {
		if err := id.set(rt, section); err != nil {
			return err
		}
	}
	transport, err := wire(rt, id.role, slug)
	if err != nil {
		return err
	}
	for _, who := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		line, err := gitIn(rt, "var", who)
		if err != nil {
			return kit.Unverifiable("wire-role: cannot read "+who+" at "+rt, err)
		}
		if name, email := parseIdent(line); name != id.name || email != id.email {
			return kit.Refusedf("refused: %s resolves to %q <%s> at %s after stamping the %s App identity, not %q <%s>: an author.*, "+
				"committer.* or GIT_AUTHOR_*/GIT_COMMITTER_* setting overrides the worktree's user.*",
				who, name, email, rt, id.role, id.name, id.email)
		}
	}
	a.row.Repo, a.row.Detail = slug, "wire-role "+rt+": identity "+kit.RoleAccountLabel(id.role)+"; "+transport
	if _, err := fmt.Println(a.row.Detail); err != nil {
		return kit.Unverifiable("wire-role: cannot report the result", err)
	}
	return nil
}

func mustBeLinked(rt string) error {
	own, err := git.Dir(rt)
	if err != nil {
		return kit.Unverifiable("wire-role: "+rt+" is not a git worktree", err)
	}
	common, err := git.CommonDir(rt)
	if err != nil {
		return kit.Unverifiable("wire-role: cannot read the common git dir of "+rt, err)
	}
	if resolved(own) == resolved(common) || filepath.Base(filepath.Dir(own)) != "worktrees" {
		return kit.Refused("refused: " + rt + " is not a linked worktree; wire-role never writes the shared checkout's config")
	}
	return nil
}

func parseIdent(line string) (name, email string) {
	line = strings.TrimSpace(line)
	from, to := strings.Index(line, "<"), strings.LastIndex(line, ">")
	if from < 0 || to < from {
		return "", ""
	}
	return strings.TrimSpace(line[:from]), line[from+1 : to]
}

// roleTree is a role's own worktree for one session.
type roleTree struct {
	*repo
	role, prefix, retired, session string
	target, rt                     string
	set                            map[string]bool
}

func (t *roleTree) branch() string { return t.prefix + "/" + t.session }

func (t *roleTree) reason() string {
	return t.prefix + " live session (deskwt role-init session=" + t.session + ")"
}

func (a *act) roleTree() (*roleTree, error) {
	raw := strings.TrimSpace(a.String("role"))
	if len(a.args) == 1 {
		first, _, _, ok := findRole(raw)
		second, _, _, ok2 := findRole(a.args[0])
		if raw != "" && ok && ok2 && first != second {
			return nil, kit.Refused("refused: role given twice and differently (positional " + a.args[0] + " → " + second + ", --role " + raw +
				" → " + first + ") — name it once")
		}
		raw = a.args[0]
	}
	if raw == "" {
		return nil, kit.Refused("refused: " + a.row.Verb + " needs a role (positional or --role): one of " + roleSpellings())
	}
	t, ok := &roleTree{}, false
	if t.role, t.prefix, t.retired, ok = findRole(raw); !ok {
		return nil, kit.Refused("refused: role " + raw + " is not a desk role; must be one of: " + roleSpellings())
	}
	root := strings.TrimSpace(a.String("repo-root"))
	if strings.HasPrefix(root, "-") {
		return nil, kit.Refused("refused: --repo-root value looks like a flag: " + root)
	}
	if root != "" {
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, kit.Refused("refused: --repo-root " + root + " cannot be made absolute: " + err.Error())
		}
		root = abs
	}
	if t.session = kit.ResolveSessionName(a.String("session")); !plainName(t.session) {
		return nil, kit.Refused("refused: session id must be a single safe segment (pass --session or set $DESK_SESSION / $CLAUDE_SESSION_ID; " +
			"no slashes, no leading dash/dot, no '..')")
	}
	t.repo = &repo{dir: root}
	return t, nil
}

// open finds the repository to work from. ready runs before anything is read of its worktrees.
func (t *roleTree) open(ready func(dir string) error) error {
	dir := t.dir
	if dir != "" {
		if checkout, err := git.Open(dir); err != nil || !checkout.InsideWorkTree() {
			return kit.Unverifiable("--repo-root "+dir+" is not inside a git worktree", err)
		}
	} else if wd, err := workingDir(); err != nil {
		return err
	} else {
		dir = wd
	}
	if err := ready(dir); err != nil {
		return err
	}
	var err error
	if t.repo, err = openRepo(dir); err != nil {
		return err
	}
	t.target = t.repo.target(leaf + t.prefix + "-" + t.session)
	if t.rt, err = t.check(t.target); err != nil {
		return err
	}
	if t.set, err = t.registered(); err != nil {
		return err
	}
	t.adoptRetired()
	return nil
}

// adoptRetired takes the worktree that this session has under the role's retired name, if it has none under the present one.
func (t *roleTree) adoptRetired() {
	if t.set[t.rt] || t.retired == "" || kit.ForeignRetiredReviewSession(t.session, kit.CellMarker()) {
		return
	}
	if _, err := os.Lstat(t.target); err == nil {
		return
	}
	old := t.repo.target(leaf + t.retired + "-" + t.session)
	rt, err := t.check(old)
	if err != nil || !t.set[rt] {
		return
	}
	if _, err := os.Lstat(old); err == nil {
		t.prefix, t.target, t.rt = t.retired, old, rt
	}
}

func (t *roleTree) mustBeRepo(slug string) error {
	have, err := slugOf(t.rt)
	if err != nil {
		return kit.Unverifiable("cannot read the worktree's repo identity at "+t.rt, err)
	}
	if have != slug {
		return kit.Refused("refused: " + t.rt + " belongs to a different repo (" + have + ", booted from " + slug + ") — never re-pointed or reset")
	}
	return nil
}

func (a *act) roleInit() error {
	t, err := a.roleTree()
	if err != nil {
		return err
	}
	id := identity{role: t.role}
	if id.name, id.email, err = kit.RoleCommitIdentity(t.role); err != nil {
		return err
	}
	if err := t.open(func(dir string) error {
		if a.row.Repo, err = slugOf(dir); err != nil {
			return err
		}
		return mustBeAllowed(a.row.Repo)
	}); err != nil {
		return err
	}
	slug, recovered := a.row.Repo, ""
	_, err = os.Lstat(t.target)
	if t.set[t.rt] && os.IsNotExist(err) {
		if recovered, err = t.dropOwnStale(); err != nil {
			return err
		}
		say("role-init %s", recovered)
		_, err = os.Lstat(t.target)
	}
	reused := err == nil
	if reused {
		if !t.set[t.rt] {
			return kit.Refused("refused: " + t.target + " exists but is not a registered worktree of this repo — refusing to clobber a stray directory")
		}
		if err := t.mustBeRepo(slug); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return kit.Unverifiable("cannot stat target "+t.target, err)
	} else if err := t.create(slug, !a.Bool("no-fetch")); err != nil {
		return err
	}
	if err := t.lock(t.reason(), t.target); err != nil && !strings.Contains(strings.ToLower(err.Error()), "already locked") {
		return kit.Unverifiable("git worktree lock failed for "+t.target, err)
	}
	if _, err := id.equip(t.target, slug); err != nil {
		return err
	}
	a.row.Detail = "provisioned role worktree " + t.target + " (branch " + t.branch() + " tracking origin/main, identity " + id.email + ")"
	if reused {
		a.noop("reused role worktree " + t.target + " (branch " + t.branch() + ", identity " + id.email + ")")
	} else if recovered != "" {
		a.row.Detail += "; " + recovered
	}
	fmt.Println(t.target)
	if err := (preflight.Request{Role: t.role, Root: t.target, Repo: slug, Dir: t.target, Remote: "origin"}).Run().Err(); err != nil {
		return err
	}
	say("role-init preflight green for %s at %s", t.role, t.target)
	return nil
}

func mustBeAllowed(slug string) error {
	if !kit.IsAllowedRepo(slug) {
		return kit.Refused("refused: origin " + slug + " is not in the desk-tools repo set")
	}
	return nil
}

func (t *roleTree) create(slug string, fetch bool) error {
	if fetch {
		if err := fetchMain(t.dir, t.role, slug); err != nil {
			if kit.ExitCodeOf(err) != kit.ExitUnverifiable {
				return err
			}
			return kit.Unverifiable("cannot fetch origin/main for "+t.dir+" — a role worktree starts from a FRESH origin/main; fix the fetch, or "+
				"pass --no-fetch to cut it from the local origin/main as-is", err)
		}
	}
	if err := unambiguous(t.dir, "origin/main"); err != nil {
		return err
	}
	checkout, err := git.Open(t.dir)
	if err != nil || !checkout.HasCommit("origin/main") {
		return kit.Unverifiable("refused: origin/main does not resolve to a commit", err)
	}
	if err := makeParent(t.target); err != nil {
		return err
	}
	if checkout.HasCommit("refs/heads/" + t.branch()) {
		if _, err := gitIn(t.dir, "worktree", "add", t.target, t.branch()); err != nil {
			return kit.Unverifiable("git worktree add (existing branch "+t.branch()+") failed", err)
		}
	} else if _, err := gitIn(t.dir, "worktree", "add", "--track", "-b", t.branch(), t.target, "origin/main"); err != nil {
		return kit.Unverifiable("git worktree add failed", err)
	}
	return t.mustList(t.target)
}

func makeParent(target string) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return kit.Unverifiable("cannot create the sanctioned worktree parent dir "+dir, err)
	}
	return nil
}

func (r *repo) mustList(target string) error {
	set, err := r.registered()
	if err == nil && !set[resolved(target)] {
		return kit.Unverifiable("git worktree add reported success but "+target+" is not in `git worktree list`", nil)
	}
	return err
}

// dropOwnStale clears the registration this same role and session left, whose directory is gone.
func (t *roleTree) dropOwnStale() (string, error) {
	locks, err := t.locks()
	if err != nil {
		return "", err
	}
	reason, locked := locks[t.rt]
	if !locked || reason != t.reason() {
		state := "not locked"
		if locked {
			state = "locked " + quoteReason(reason)
		}
		return "", kit.Refused("refused: " + t.target + " is a registered worktree whose directory is missing, and it is " + state +
			" — role-init clears only its own stale registration (lock reason \"" + t.reason() + "\"); inspect it and clear it with `deskwt remove " +
			t.target + "`, then re-run role-init")
	}
	stale := "the stale registration of " + t.target
	if err := t.mustKeepHead(t.rt, "cannot clear "+stale, "refused: cannot clear "+stale+": "); err != nil {
		return "", err
	}
	if err := t.unlock(t.rt); err != nil {
		return "", kit.Unverifiable("could not unlock the stale registration "+t.target, err)
	}
	restore := func(cause error) error {
		if err := t.lock(reason, t.rt); err != nil {
			return kit.Unverifiable("could not clear "+stale+" and could not restore its lock: "+cause.Error(), err)
		}
		return cause
	}
	if _, err := gitIn(t.dir, "worktree", "remove", t.rt); err != nil {
		return "", restore(kit.Unverifiable("could not clear "+stale, err))
	}
	if t.set, err = t.registered(); err != nil {
		return "", err
	}
	if t.set[t.rt] {
		return "", restore(kit.Unverifiable("git worktree remove reported success but "+t.target+" is still registered", nil))
	}
	return "cleared its own stale registration at " + t.target + " (directory missing; lock " + quoteReason(reason) + " retired)", nil
}

func (a *act) roleClean() error {
	t, err := a.roleTree()
	if err != nil {
		return err
	}
	if err := t.open(func(string) error { return nil }); err != nil {
		return err
	}
	if !t.set[t.rt] {
		if _, err := os.Lstat(t.target); os.IsNotExist(err) {
			a.noop("no role worktree at " + t.target + " to clean")
			fmt.Println("noop: nothing to clean at " + t.target)
			return nil
		}
		return kit.Refused("refused: " + t.target + " is not a registered worktree of this repo")
	}
	if a.row.Repo, err = slugOf(t.dir); err != nil {
		return err
	}
	if err := t.mustBeRepo(a.row.Repo); err != nil {
		return err
	}
	if err := mustBePushed(t.rt, "role worktree", func() error {
		return kit.Refused("refused: role worktree is in detached HEAD (no upstream to prove pushed) — refusing to remove")
	}); err != nil {
		return err
	}
	_ = t.unlock(t.target)
	if err := t.deleteWorktree(t.rt); err != nil {
		return err
	}
	a.row.Detail = "cleaned role worktree " + t.target
	fmt.Println("removed " + t.target)
	return nil
}

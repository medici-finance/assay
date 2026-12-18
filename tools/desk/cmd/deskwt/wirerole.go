package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// wirerole.go — `deskwt wire-role <path> --role <role>`.
//
// A tool that creates a linked worktree by a route other than `deskwt add --role` or `role-init`
// (cellctl's per-session verify roots are cut with a bare `git worktree add`) would leave it with
// no worktree-scoped config at all, so git resolves the operator's global credential helper and
// global commit identity inside a desk root. wire-role is the ONE verb such a creator calls
// afterwards: it gives an existing linked worktree the role App's own commit identity, App-only
// origin transport and host-scoped credential helper — the same writers `add --role` uses — and
// reads back what git resolves. Idempotent, so a creator can call it on every refresh and repair
// a root whose admin directory was re-created without a config.worktree.
//
// FAIL CLOSED. Every failure is a named refusal (exit 5/6) and the creator must treat the root
// as unusable. The verb touches worktree scope only: it refuses the primary checkout, whose
// "worktree" config is the shared one.

// runWireRole implements the verb.
func runWireRole(path, role string) (err error) {
	ac := &auditCtx{verb: "wire-role"}
	defer func() { ac.finalize(err) }()

	key, ok := resolveRoleKey(role)
	if !ok {
		return deskkit.Refused("refused: --role " + role + " is not a desk role; must be one of: " + roleSpellings())
	}
	if strings.TrimSpace(path) == "" {
		return deskkit.Refused("refused: wire-role needs the path of the worktree to wire")
	}
	target := resolvePath(path)
	if fi, serr := os.Stat(target); serr != nil || !fi.IsDir() {
		return deskkit.Unverifiable("wire-role: "+path+" is not an existing directory", serr)
	}
	if lerr := requireLinkedWorktree(target); lerr != nil {
		return lerr
	}
	name, email, ierr := deskkit.RoleWorktreeCommitIdentity(key)
	if ierr != nil {
		return ierr
	}
	repo, rerr := currentRepo(target)
	if rerr != nil {
		return deskkit.Unverifiable("wire-role: cannot read the owner/repo of origin at "+target, rerr)
	}
	if serr := setCommitIdentity(target, name, email); serr != nil {
		return serr
	}
	transport, terr := wireRoleTransport(target, key, repo)
	if terr != nil {
		return terr
	}
	// Read back the EFFECTIVE identity, not what was written: a scope that shadows the
	// worktree's would defeat the stamp.
	for k, want := range map[string]string{"user.name": name, "user.email": email} {
		got, gerr := runGit(target, "config", "--get", k)
		if gerr != nil || strings.TrimSpace(got) != want {
			return deskkit.Refused(fmt.Sprintf("refused: %s resolves to %q at %s after stamping the %s App identity, not %q", k, got, target, key, want))
		}
	}
	ac.repo = repo
	ac.detail = "wire-role " + target + ": identity " + deskkit.RoleIdentityLabel(key) + "; " + transport
	fmt.Fprintln(os.Stdout, ac.detail)
	return nil
}

// requireLinkedWorktree refuses a path that is not a LINKED worktree: in the primary checkout
// --worktree config is the shared config, which a role stamp must never write.
func requireLinkedWorktree(target string) error {
	gitDir, err := runGit(target, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return deskkit.Unverifiable("wire-role: "+target+" is not a git worktree", err)
	}
	common, err := runGit(target, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return deskkit.Unverifiable("wire-role: cannot read the common git dir of "+target, err)
	}
	if resolvePath(strings.TrimSpace(gitDir)) == resolvePath(strings.TrimSpace(common)) ||
		filepath.Base(filepath.Dir(strings.TrimSpace(gitDir))) != "worktrees" {
		return deskkit.Refused("refused: " + target + " is not a linked worktree; wire-role never writes the shared checkout's config")
	}
	return nil
}

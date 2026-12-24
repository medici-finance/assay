package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// push is what was checked about a push before it is made.
type push struct {
	source string // what to push: a ref or HEAD
	branch string // the remote's branch
	head   string // the commit that source stood at
	proof  *proof // for a new branch or one no pull request vouches for
}

type proof struct {
	dest, url string
	tip       string // the commit the remote's branch stands at, or ""
}

func (p push) ref() string { return "refs/heads/" + p.branch }

// remote resolves origin's push URL again, and opens it with the role's credential.
func (a *act) remote() (dest string, to git.Remote, err error) {
	refuse := func(format string, args ...any) (string, git.Remote, error) {
		return "", git.Remote{}, kit.Refused("refused: " + fmt.Sprintf(format, args...))
	}
	out, err := a.run("remote", "get-url", "--push", "--all", "origin")
	if err != nil {
		return "", to, kit.Unverifiable("cannot resolve origin's push destination", err)
	}
	dests := nonBlankLines(out)
	if len(dests) != 1 {
		return refuse("origin resolves to %d push destinations; deskpr pushes to exactly one", len(dests))
	}
	dest = dests[0]
	if urlKind(dest) != isHTTPS {
		return refuse("origin's push destination %s is not an https URL", forge.RedactUserinfo(dest))
	}
	if slug, err := forge.RemoteSlug(dest); err != nil || slug != a.repo {
		return refuse("origin's push destination %s does not name %s", forge.RedactUserinfo(dest), a.repo)
	}
	to, _, err = forge.GitRemote(a.repo, a.role, a.origin)
	return dest, to, err
}

// prove reads where the remote's branch stands, and refuses unless HEAD descends from there and every commit beyond
// it is the role's own.
func (a *act) prove(p *push, base string) error {
	dest, to, err := a.remote()
	if err != nil {
		return err
	}
	refs, err := to.Refs()
	if err != nil && !errors.Is(err, transport.ErrEmptyRemoteRepository) {
		return kit.Unverifiable("cannot confirm the destination branch for publish-identity", err)
	}
	tip := ""
	for _, r := range refs {
		if r.Name().String() != p.ref() {
			continue
		}
		if r.Type() != plumbing.HashReference || r.Hash().IsZero() || tip != "" {
			return kit.Refused("refused: destination returned an invalid or ambiguous branch head")
		}
		tip = r.Hash().String()
	}
	if a.git, err = git.Open(a.dir); err != nil {
		return kit.Unverifiable("cannot open the repository for publish-identity", err)
	}
	if p.head, err = a.git.Resolve(p.source); err != nil {
		return kit.Unverifiable("cannot resolve the source for publish-identity", err)
	}
	if now, err := a.git.Resolve("HEAD"); err != nil || now != p.head {
		return kit.Refused("refused: push source differs from the worktree HEAD; re-run from the source branch")
	}
	if tip != "" {
		if ok, err := a.git.IsAncestor(tip, p.head); err != nil || !ok {
			return kit.Refusedf("refused: cannot prove HEAD descends from destination %s at %s; fetch and merge before retrying", p.ref(), short(tip))
		}
	}
	p.proof = &proof{dest, to.URL, tip}
	a.head = p.head
	return a.checkIdentity(base, tip, "")
}

// push refuses when anything differs from what was checked, runs the pre-push hook, and pushes.
func (a *act) push(p push) (moved bool, err error) {
	dest, to, err := a.remote()
	if err != nil {
		return false, err
	}
	if a.git, err = git.Open(a.dir); err != nil {
		return false, kit.Unverifiable("cannot open "+a.dir+" as a git repository", err)
	}
	id, err := a.git.Resolve(p.source)
	if err != nil {
		return false, kit.Unverifiable("cannot resolve "+p.source, err)
	}
	holds := ""
	if p.proof == nil && id != p.head {
		return false, kit.Refused("refused: push source changed after publish-identity checking; re-run")
	}
	if p.proof != nil {
		if p.proof.dest != dest || p.proof.url != to.URL || id != p.head {
			return false, kit.Refused("refused: push destination or source changed after publish-identity checking; re-run")
		}
		holds = p.proof.tip
	}
	hook, err := a.run("rev-parse", "--path-format=absolute", "--git-path", "hooks/pre-push")
	if err != nil {
		err = fmt.Errorf("cannot resolve the pre-push hook path: %w", err)
	} else if err = change.RunPrePush(a.dir, hook, dest, p.source, id, p.ref(), os.Stderr); err == nil {
		moved, err = a.git.Push(to, id, p.ref(), holds)
	}
	if err != nil {
		return false, kit.Unverifiable("git push failed", err)
	}
	if err := a.git.Track("origin", p.ref(), id); err != nil {
		notice("WARNING — pushed, but could not record the remote-tracking ref for %s: %v", p.ref(), err)
	}
	return moved, nil
}

// follow makes the pushed branch the upstream of the local one.
func (a *act) follow(branch, ref string) {
	for _, kv := range [][2]string{{"branch." + branch + ".remote", "origin"}, {"branch." + branch + ".merge", ref}} {
		if _, err := a.run("config", kv[0], kv[1]); err != nil {
			notice("WARNING — pushed, but could not set %s: %v", kv[0], err)
			return
		}
	}
}

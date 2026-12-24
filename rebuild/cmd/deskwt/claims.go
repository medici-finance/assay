package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/reviewhome"
)

type claimState int

const (
	claimUnknown claimState = iota
	claimHeld
	claimFree
)

const (
	forgeStore    = "forge-ref"
	remoteTimeout = 60 * time.Second
)

// claim is the dispatch claim of the run that a worktree was made for. A worktree of no run has no key.
type claim struct {
	key, why, remote string
	state            claimState
}

func (c claim) released() bool { return c.key != "" && c.state == claimFree }

// holds is true for a claim that could not be read, too.
func (c claim) holds() bool { return c.key != "" && c.state != claimFree }

func unknownClaim(why string) claim { return claim{key: "?", why: unread + "run key (" + why + ")"} }

// claims reads each repository's claims, and this checkout's origin, at most once.
type claims struct {
	*repo
	listed map[string]claimList
	origin struct {
		read      bool
		url, slug string
		err       error
	}
}

type claimList struct {
	keys map[string]bool
	err  error
}

// listClaims reads which claims exist now.
func listClaims(dir, remote string) (map[string]bool, error) {
	shown := forge.RedactUserinfo(remote)
	if remote == "" || strings.HasPrefix(remote, "-") {
		return nil, kit.Unverifiable(fmt.Sprintf("refusing to list dispatch claims at %q", shown), nil)
	}
	const now, once = "refs/dispatch/", "refs/heads/dispatch/"
	ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
	defer cancel()
	r := remoteCall(ctx, dir, "git", "ls-remote", remote, now+"*", once+"*")
	if r.Failed() {
		return nil, r.Fail(kit.ExitUnverifiable, "git ls-remote %s (dispatch claims)", shown)
	}
	keys := map[string]bool{}
	for line := range strings.SplitSeq(r.Stdout, "\n") {
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		if len(words) != 2 {
			return nil, kit.Unverifiable("unparseable dispatch-claim listing line", nil)
		}
		for _, prefix := range []string{now, once} {
			if key, ok := strings.CutPrefix(strings.TrimSuffix(words[1], "^{}"), prefix); ok && key != "" {
				keys[key] = true
			}
		}
	}
	return keys, nil
}

// remote says where to read the claim of a stamp, or why it cannot be read here.
func (c *claims) remote(stamp reviewhome.Stamp) (remote, hold string) {
	hold = unread + "dispatch claim " + stamp.Key
	switch stamp.Store {
	case "":
		return "", hold + " (the home records no claim store, so a listing here proves nothing about it; " +
			"if it predates recorded claim namespaces, name the repository its dispatch claimed in: " +
			"deskwt remove <home> --claim-repo <owner/name>. A worker or review dispatch claims in this " +
			"checkout's origin, a cross-repository verifier in its tracking repository)"
	case forgeStore:
	default:
		return "", hold + " (taken in the " + stamp.Store + " store; only the " + forgeStore + " listing is read here)"
	}
	if stamp.Repo == "" {
		return "", hold + " (the home records no claim repository, so a listing here proves nothing about it)"
	}
	if o := &c.origin; !o.read {
		o.read = true
		o.url, o.slug, o.err = origin(c.dir)
	}
	if c.origin.err != nil {
		return "", hold + " (this checkout's origin cannot be read: " + c.origin.err.Error() + ")"
	}
	if strings.EqualFold(c.origin.slug, stamp.Repo) {
		return "origin", ""
	}
	url, err := sibling(c.origin.url, stamp.Repo)
	if err != nil {
		return "", hold + " (taken in " + stamp.Repo + ", not in this checkout's origin " + c.origin.slug +
			", and that repository's address cannot be derived from origin: " + err.Error() + ")"
	}
	return url, ""
}

// sibling is the address of another repository on the host of an origin.
func sibling(origin, repo string) (string, error) {
	if !kit.ValidRepoSlug(repo) {
		return "", fmt.Errorf("the recorded claim repository %q is not an owner/name", repo)
	}
	slug, err := forge.RemoteSlug(origin)
	if err != nil {
		return "", err
	}
	base, git := strings.CutSuffix(strings.TrimRight(strings.TrimSpace(origin), "/"), ".git")
	host, ok := strings.CutSuffix(base, slug)
	if !ok || !strings.HasSuffix(host, "/") && !strings.HasSuffix(host, ":") {
		return "", fmt.Errorf("origin %s does not end in its own %s", forge.RedactUserinfo(origin), slug)
	}
	if git {
		repo += ".git"
	}
	return host + repo, nil
}

func (c *claims) of(stamp reviewhome.Stamp) claim {
	if stamp.Key == "" {
		return claim{}
	}
	remote, hold := c.remote(stamp)
	if hold != "" {
		return claim{key: stamp.Key, why: hold}
	}
	list, read := c.listed[remote]
	if !read {
		list.keys, list.err = listClaims(c.dir, remote)
		if c.listed == nil {
			c.listed = map[string]claimList{}
		}
		c.listed[remote] = list
	}
	found, where := claim{key: stamp.Key, remote: remote, state: claimFree}, ""
	if remote != "origin" {
		where = " in " + stamp.Repo
	}
	switch what := "dispatch claim " + stamp.Key; {
	case list.err != nil:
		found.state, found.why = claimUnknown, unread+what+" (claim listing"+where+" unreadable: "+list.err.Error()+")"
	case list.keys[stamp.Key]:
		found.state, found.why = claimHeld, what+" is held"+where
	default:
		found.why = what + " is released" + where
	}
	return found
}

func readStamp(admin string) (reviewhome.Stamp, error) {
	stamp, err := reviewhome.ReadStamp(admin)
	if err != nil {
		return stamp, kit.Unverifiable("cannot read the worktree's config.worktree", err)
	}
	return stamp, nil
}

// claimOf reads the claim of one worktree. named, if given, is where the caller says that the claim was taken.
func (r *repo) claimOf(rt, named string) (claim, error) {
	var stamp reviewhome.Stamp
	admin, err := r.ownAdmin(rt)
	if err == nil {
		stamp, err = readStamp(admin)
	}
	if err != nil {
		return unknownClaim(err.Error()), nil
	}
	if named != "" {
		switch {
		case stamp.Key == "":
			return claim{}, kit.Refused("refused: --claim-repo names a claim repository, but the home records no dispatch run key (assay.runKey)")
		case stamp.Repo != "" && !strings.EqualFold(stamp.Repo, named):
			return claim{}, kit.Refused("refused: --claim-repo " + named + " contradicts the claim repository the home records (" + stamp.Repo + ")")
		case stamp.Store != "" && stamp.Store != forgeStore:
			return claim{}, kit.Refused("refused: --claim-repo asserts a " + forgeStore + " claim, but the home records the " + stamp.Store + " store")
		}
		stamp.Repo, stamp.Store = named, forgeStore
	}
	return (&claims{repo: r}).of(stamp), nil
}

// retaken reads a released claim again, just before its worktree is deleted.
func (r *repo) retaken(c claim) string {
	keys, err := listClaims(r.dir, c.remote)
	if err != nil {
		return unread + "dispatch claim " + c.key + " (re-read before removal failed: " + err.Error() + ")"
	}
	if keys[c.key] {
		return "dispatch claim " + c.key + " was re-acquired after the sweep's listing; kept"
	}
	return ""
}

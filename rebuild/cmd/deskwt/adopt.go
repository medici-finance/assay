package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/dispatch"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// adoptHome hands an existing worktree to this run instead of refusing it, once it is proven finished or this session's own.
func (a *act) adoptHome(n *addition, home, refusal string, report func() string) error {
	rt, why, err := n.finished(home)
	if err != nil {
		return err
	}
	note := "adopted finished home " + rt + " of run " + n.adopt + " (branch " + n.branch + " at " + n.base + "; clean, unlocked)"
	handed := why != ""
	if handed {
		refusal += " Not adopted as a finished home of run " + n.adopt + ": " + why + "."
		if !n.handoff {
			return kit.Refused(refusal + report())
		}
		if rt, err = n.handOff(home); err != nil {
			return fmt.Errorf("%s Brief handoff: %w%s", refusal, err, report())
		}
		note = "resumed the same session's brief checkout " + rt + " for " + n.adopt
	}
	if _, err := gitIn(rt, "branch", "--set-upstream-to", n.upstream, n.branch); err != nil {
		return kit.Unverifiable("cannot set the adopted home's upstream", err)
	}
	what, err := n.id.equip(rt, n.slug)
	if err != nil {
		return err
	}
	locked, err := n.lockIfAsked(rt)
	if err != nil {
		return err
	}
	what += locked
	a.row.Detail = note + "; " + what
	say("%s", note)
	say("%s at %s", what, rt)
	fmt.Println(rt)
	if handed {
		fmt.Println("brief-checkout-handoff-v1") // deskdispatch looks for this line
	}
	return nil
}

func ownConfig(rt string) bool {
	on, err := gitIn(rt, "config", "--bool", "--get", "extensions.worktreeConfig")
	return err == nil && on == "true"
}

// finished says why a home is not one that its run is done with, or "".
func (n *addition) finished(home string) (rt, why string, err error) {
	rt, err = n.check(home)
	if err != nil {
		return "", err.Error(), nil
	}
	set, err := n.registered()
	if err != nil {
		return "", "", err
	}
	if !set[rt] {
		return "", "it is not a registered worktree of this repo", nil
	}
	locks, err := n.locks()
	if err != nil {
		return "", "", err
	}
	if reason, locked := locks[rt]; locked {
		return "", "it is locked (" + reason + ") — a lock marks a live owner", nil
	}
	if top, err := kit.Toplevel(rt); err != nil || resolved(top) != rt {
		return "", "its git link is missing or broken", nil
	}
	if !ownConfig(rt) {
		return "", "it carries no worktree-scoped run key", nil
	}
	if key, _ := gitIn(rt, "config", "--worktree", "--get", "assay.runKey"); key != n.adopt {
		return "", fmt.Sprintf("its assay.runKey is %q, not this run's %q", key, n.adopt), nil
	}
	if ref, _ := gitIn(rt, "symbolic-ref", "-q", "HEAD"); ref != "refs/heads/"+n.branch {
		return "", "it is not on branch " + n.branch, nil
	}
	if head, err := gitIn(rt, "rev-parse", "--verify", "HEAD^{commit}"); err != nil || head != n.base {
		return "", "its HEAD is not the pinned head " + n.base, nil
	}
	status, err := gitIn(rt, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return "", "", kit.Unverifiable("cannot read the status of "+rt, err)
	}
	if status != "" {
		return "", "it has uncommitted or untracked changes", nil
	}
	op, err := operation(rt)
	if op != "" {
		op = "it has " + op
	}
	return rt, op, err
}

// handOff proves that a checkout is this session's own for the brief that the change delivers, and that the brief's claim was
// given up for the change's.
func (n *addition) handOff(home string) (string, error) {
	unknown := func(why string, err error) (string, error) { return "", kit.Unverifiable(why, err) }
	refuse := func(why string) (string, error) { return "", kit.Refused(why) }
	rt, err := n.check(home)
	if err != nil {
		return "", err
	}
	admin, err := n.ownAdmin(rt)
	if err != nil {
		return "", err
	}
	session := kit.SessionTag()
	if session == "unknown" || !dispatch.ValidField("session_tag", session) {
		return refuse("brief handoff requires a known worker session")
	}
	locks, err := n.locks()
	if err != nil {
		return "", err
	}
	if reason, locked := locks[rt]; locked && lockSession(reason) != session {
		return refuse("the checkout has another owner's lock")
	}
	if !ownConfig(rt) {
		return refuse("the checkout has no worktree-scoped configuration")
	}
	checkout, err := git.Open(rt)
	if err != nil {
		return unknown("cannot open the registered checkout", err)
	}
	if ref, err := checkout.SymbolicTarget("HEAD"); err != nil || ref != "refs/heads/"+n.branch {
		return refuse("the checkout no longer holds the PR branch")
	}
	if tip, err := checkout.HeadID(); err != nil || tip != n.base {
		return refuse("the checkout is not at the confirmed PR head")
	}
	stamp, err := readStamp(admin)
	if err != nil {
		return "", err
	}
	if stamp.Repo != n.slug || stamp.Store != forgeStore {
		return refuse("the original dispatch's claim repository or store cannot be confirmed")
	}
	from := stamp.Attempt
	if stamp.Key == n.adopt {
		from = stamp.HandoffSource
	}
	briefKey, _, ok := strings.Cut(from, "@")
	if !ok || briefKey == n.adopt || stamp.Key != briefKey && stamp.Key != n.adopt || !dispatch.ValidRef(briefKey, from) {
		return refuse("the checkout has no matching original brief dispatch receipt")
	}
	d, err := dispatch.Latest(briefKey)
	if err != nil || *d.DispatchRef != from || d.Repo != n.slug || d.Branch == nil || *d.Branch != n.branch || d.SessionTag != session ||
		d.PR != nil || d.Kit == nil || !slices.Contains([]string{"worker", "worker-objective"}, *d.Kit) {
		return refuse("the original worker dispatch does not match this session, repository and branch")
	}
	prefix := kit.RepoShortLabel(n.slug) + "--"
	number, err := strconv.Atoi(strings.TrimPrefix(n.adopt, prefix+"pr-"))
	if err != nil || number <= 0 || n.adopt != prefix+"pr-"+strconv.Itoa(number) {
		return refuse("the new run key is not a PR in this repository")
	}
	target := forge.RepoOf(n.slug)
	f, _, err := forge.Open(target, "worker")
	var pr *forge.PullRequest
	if err == nil {
		pr, err = f.GetPullRequest(target, number)
	}
	if err != nil {
		return unknown("could not read the PR for this handoff", err)
	}
	if pr == nil || pr.Number != number || pr.MergedAt != "" || pr.CrossRepo != forge.CrossRepoSame || pr.HeadSHA != n.base ||
		pr.HeadRef != n.branch || change.CheckOwn(tool, change.Checkout{Branch: n.branch, Head: n.base}, pr) != nil {
		return refuse("the open PR no longer matches the checkout's repository, branch and head")
	}
	if brief := workref.DeliveredBrief(pr.Body); brief == "" || briefKey != prefix+strings.ReplaceAll(brief, "/", "--") {
		return refuse("the PR does not deliver the brief that owns this checkout")
	}
	keys, err := listClaims(n.dir, "origin")
	if err != nil {
		return unknown("could not read the original and new dispatch claims", err)
	}
	if keys[briefKey] || !keys[n.adopt] {
		return refuse("the brief claim must be released and the PR claim acquired before handoff")
	}
	owned, err := n.ownsClaim(session)
	if err != nil {
		return unknown("cannot confirm the new claim holder", err)
	}
	if !owned {
		return refuse("the new PR claim does not belong to this session")
	}
	if _, err := git.Tool(tool, rt, "config", "--file", filepath.Join(admin, "config.worktree"), "assay.handoffSourceRef", from); err != nil {
		return unknown("could not preserve the original dispatch receipt for retry", err)
	}
	return rt, nil
}

// ownsClaim asks deskclaim-ref who holds the claim of the change.
func (n *addition) ownsClaim(session string) (bool, error) {
	urls, err := originURLs(n.dir, false)
	if err != nil {
		return false, err
	}
	if len(urls) == 0 {
		return false, errors.New("no fetch URL for the claim repository")
	}
	path, err := tokenPath("worker", n.slug, urls[0])
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
	defer cancel()
	r := remoteCall(ctx, n.dir, "deskclaim-ref", "show", n.adopt, "--repo", n.slug, "--token-file", path)
	if r.Failed() {
		return false, r.Fail(kit.ExitUnverifiable, "cannot confirm the PR claim owner")
	}
	line := strings.TrimSpace(r.Stdout)
	return !strings.ContainsAny(line, "\r\n") && strings.HasPrefix(line, "dispatch-claim: HELD "+n.adopt+" — dispatch-claim "+n.adopt+
		" owner="+session+" state=claimed branch="), nil
}

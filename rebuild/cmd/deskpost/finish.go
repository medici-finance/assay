package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/dispatch"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/reviewhome"
)

// finish posts a verdict, reads it back, and releases the dispatch claim of the review.
func finish(args []string) error {
	say := func(format string, args ...any) { note(" finish: "+format, args...) }
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: deskpost finish review|security-review <owner/repo> <pr> --verdict <…> "+
			"--head <full-40-or-64-char-sha> --body-file F --claim <claim key>")
		return kit.Exit(misused)
	}
	verb := args[1]
	if verdictWords[verb] == "" {
		say("the first argument names the verdict to post — `review` or `security-review` — got %q", verb)
		return kit.Exit(misused)
	}
	var claim string
	var checkout reviewhome.Receipt
	a, err := parseVerdict(verb, args[1:], func(fs *flag.FlagSet) {
		fs.StringVar(&checkout.Home, "review-home", "", "dispatched checkout for retirement")
		fs.StringVar(&checkout.Attempt, "dispatch-ref", "", "exact checkout dispatch attempt")
		fs.StringVar(&claim, "claim", "", "the dispatch claim key to release once the verdict is confirmed (required)")
	})
	if err != nil {
		if kit.ExitCodeOf(err) == misused {
			say("`finish %s` takes `deskpost %[1]s`'s arguments plus --claim <claim key>", verb)
		}
		return err
	}
	a.args = args
	if why := a.checkClaim(&claim, checkout); why != "" {
		say("%s", why)
		return kit.Exit(misused)
	}
	if checkout.Home == "" {
		checkout.Home, checkout.Attempt = handedOff(say)
	}
	if checkout.Home != "" {
		if checkout.Home, err = filepath.EvalSymlinks(checkout.Home); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return kit.Exit(kit.ExitUnverifiable)
		}
		checkout.Repo, checkout.PR, checkout.Key, checkout.Head = a.repo, a.number, claim, a.wantHead
		if _, _, err := checkout.Identity(); err != nil {
			say("checkout handoff: %v", err)
			return kit.Exit(kit.ExitUnverifiable)
		}
	}
	if a.shape.state == "" {
		return kit.Exit(a.reviewOrRecipe())
	}
	stdout = os.Stderr
	code := a.reviewOrRecipe()
	stdout = os.Stdout
	if code != kit.ExitOK {
		say("STOPPED at step 1 of 3 (post) — `deskpost %s` exited %d; its message is above. "+
			"Nothing was confirmed and the claim %s is still held. A refusal posted nothing: fix what the message names and run this command again. "+
			"A failure after the write was sent may have left the verdict on the change: running this command again does not post it a second time, "+
			"and where the forge has a merge-hold it checks the hold against the recorded verdict before it exits 0", verb, code, claim)
		return kit.Exit(code)
	}
	if a.dry {
		say("dry run — the post step was rehearsed and nothing was posted, so nothing was confirmed and the claim %s is still held", claim)
		return nil
	}
	review, err := a.confirm()
	if err != nil {
		say("STOPPED at step 2 of 3 (confirm) — %s. The claim %s was NOT released. "+
			"Run this command again: a verdict already on the change is found there and is not posted a second time", err, claim)
		return kit.Exit(kit.ExitUnverifiable)
	}
	link := strings.TrimSpace(review.URL)
	if a.forge.github == nil || link == "" || strings.ContainsAny(link, " \t\r\n") {
		link = fmt.Sprintf("%s#%d/review-%d", a.repo, a.number, review.ID)
	}
	if checkout.Home != "" {
		checkout.Review = link
		if err := checkout.Confirm(); err != nil {
			say("verdict confirmed, checkout handoff failed before claim release: %v", err)
			return kit.Exit(kit.ExitUnverifiable)
		}
	}
	state, err := a.release(claim)
	a.recordRelease(claim, state, err)
	if err != nil {
		say("STOPPED at step 3 of 3 (release) — the verdict IS posted and confirmed (%s, %s at %s), "+
			"but the claim %s is STILL HELD: %s. Retry from the original review checkout for a transient failure. "+
			"If ownership is unproven, leave the claim with the dispatching desk", link, review.State, a.wantHead, claim, firstLine(err))
		return kit.Exit(kit.ExitCodeOf(err))
	}
	fmt.Printf("deskpost finish: review=%s state=%s head=%s claim=%s\n", link, review.State, a.wantHead, state)
	return nil
}

// checkClaim wants a claim of this change and lane, and says why it is not one.
func (a *act) checkClaim(claim *string, checkout reviewhome.Receipt) string {
	key := strings.TrimSpace(*claim)
	*claim = key
	if key == "" {
		return "--claim <claim key> is required — it is the dispatch claim this command releases once the verdict is confirmed " +
			"(the key your assignment names). Nothing was posted"
	}
	if err := claimref.CheckReviewKey(key, a.repo, a.number); err != nil {
		return "--claim: " + err.Error() + ". Nothing was posted"
	}
	const nothing = "Nothing was posted and no claim was released"
	switch security := a.shape.verb == "security-review"; {
	case claimref.IsSecurityKey(key, a.number) == security:
	case security:
		return fmt.Sprintf("--claim: %q is not the security lane's claim key for %s#%d — it has no `--%s` segment after `--pr-%[3]d`, "+
			"so it is the correctness lane's. `finish security-review` releases only the security lane's claim. %[5]s",
			key, a.repo, a.number, claimref.SecuritySegment, nothing)
	default:
		return fmt.Sprintf("--claim: %q is the security lane's claim key for %s#%d (a `--%s` segment after `--pr-%[3]d`). "+
			"`finish review` releases only the correctness lane's claim. %[5]s", key, a.repo, a.number, claimref.SecuritySegment, nothing)
	}
	if (checkout.Home == "") != (checkout.Attempt == "") || checkout.Attempt != "" && !dispatch.ValidRef(key, checkout.Attempt) {
		return "--review-home and its matching --dispatch-ref are required together"
	}
	return ""
}

// handedOff finds the checkout that a dispatch stamped for this review, when the command runs in it.
func handedOff(say func(string, ...any)) (home, attempt string) {
	top, err := kit.Toplevel(".")
	if err != nil {
		return "", ""
	}
	var stamp reviewhome.Stamp
	admin, err := git.Dir(top)
	if err == nil {
		stamp, err = reviewhome.ReadStamp(admin)
	}
	if err != nil {
		say("no checkout handoff (the review stamp in %s cannot be read: %v)", top, err)
		return "", ""
	}
	if stamp.ReviewAttempt == "" {
		return "", ""
	}
	return top, stamp.Attempt
}

// confirm reads back the review that was posted.
func (a *act) confirm() (r forge.Review, err error) {
	var reviews []forge.Review
	if a.forge, err = connect(a.target); err == nil {
		reviews, err = a.forge.ReviewsAtHead(a.target, a.number)
	}
	if err != nil {
		return r, fmt.Errorf("the reviews of %s#%d could not be read back: %s", a.repo, a.number, firstLine(err))
	}
	at, _ := a.findRecorded(reviews)
	if at < 0 {
		return r, fmt.Errorf("no %s review by %s with this body is recorded on %s#%d at head %s (%d review(s) read)",
			a.shape.state, reviewerName(), a.repo, a.number, a.wantHead, len(reviews))
	}
	return reviews[at], nil
}

const (
	released = "released"
	gone     = "already-released"
)

func (a *act) recordRelease(claim, state string, err error) {
	a.verb, a.head, a.digest = "finish:release", a.wantHead, ""
	e := a.row()
	switch {
	case err != nil:
		e.Result, e.Detail = kit.ResultForError(err), "claim "+claim+" NOT released (it may still be held): "+firstLine(err)
	case state == gone:
		e.Result, e.Detail = kit.ResultNoop, "claim "+claim+" was already released; nothing was deleted"
	default:
		e.Result, e.Detail = kit.ResultOK, "claim "+claim+" released as "+reviewerName()
	}
	if err := kit.Log(e); err != nil {
		note(": WARNING: could not write the release step's audit line: %v", err)
	}
}

// release deletes the claim if this directory's dispatch still holds it.
func (a *act) release(key string) (state string, err error) {
	store, err := claimref.Resolve(a.repo, nil)
	if err != nil {
		return "", err
	}
	if !kit.ValidRepoSlug(a.repo) {
		return "", kit.Refused("invalid repository for review claim release")
	}
	remote, _, err := forge.GitRemoteHere(a.repo, reviewer)
	if err != nil {
		return "", err
	}
	lease := &claimref.Lease{Remote: remote}
	unknown := func(what string) (string, error) {
		return "", kit.Unverifiable(fmt.Sprintf("could not %s %s from %s: %s", what, key, store.Label(), lease.Cause()), nil)
	}
	held, answer := lease.Read(key)
	if answer == claimref.No {
		return gone, nil
	}
	if answer != claimref.Yes {
		return unknown("read")
	}
	holder, run := dispatch.ReviewLease(a.repo, key)
	if held.Version == "" || !leaseMatches(held.Msg, key, holder, run) {
		dir, err := os.Getwd()
		if err != nil {
			return "", kit.Unverifiable("could not identify the current review directory; run finish from the assigned review checkout", err)
		}
		return "", kit.Refusedf("directory %q and the held review lease do not identify the same dispatch run and holder; "+
			"run finish from the review checkout named in your assignment", dir)
	}
	switch lease.Remove(key, held.Version) {
	case claimref.Yes:
		return released, nil
	case claimref.No:
		return "", kit.Refused("the lease changed after its holder and dispatch run were read; the current claim was preserved")
	}
	return unknown("conditionally release")
}

// leaseMatches reads "dispatch-claim <key> owner=.. state=.. branch=.. [cell=..] review-run=.. note=..".
func leaseMatches(message, key, holder, run string) bool {
	if holder == "" || holder == "unknown" || !dispatch.ValidRef(key, run) {
		return false
	}
	text, _, _ := strings.Cut(message, " note=")
	f := strings.Fields(text)
	if len(f) == 7 {
		if cell, ok := strings.CutPrefix(f[5], "cell="); !ok || cell == "" {
			return false
		}
		f = append(f[:5:5], f[6])
	}
	return len(f) == 6 && f[0] == "dispatch-claim" && f[1] == key && f[2] == "owner="+holder &&
		(f[3] == "state=claimed" || f[3] == "state=dispatched") &&
		strings.HasPrefix(f[4], "branch=") && f[4] != "branch=" && f[5] == "review-run="+run
}

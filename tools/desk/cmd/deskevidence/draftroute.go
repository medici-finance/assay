package main

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// draftroute.go — the side-branch + draft-change lane, and the gate that routes into it (#8550).
//
// Two things reach the lane: a human-gated main/master (the gate below) and a forge that
// reports its default branch not directly writable. Both lanes' writes name a side branch cut
// from the base and never the base itself; the merge stays with the reviewer and the human.

// gateMain is the main-branch write guard (#1282). A forge commit is NOT a local commit
// awaiting a push: it writes to the remote branch immediately, so committing with branch=main
// IS a write to main. main/master are human-gated, so no direct write happens there unless the
// caller has explicitly sanctioned it via VERIFIER_MAIN_OK.
//
// The comparison is made on the ref name with any "refs/heads/" prefix stripped, so spelling
// the branch "refs/heads/main" cannot walk past the guard. The sanction must be exactly "1",
// matching this repo's convention for an arming variable (internal/deskkit/killswitch.go);
// VERIFIER_MAIN_OK=0 therefore does NOT sanction a main write.
//
// Unsanctioned, a landing that names the dispatched verifier home (--root) takes the draft
// route and the bare base name is returned. Without --root, or for a shape that needs the
// branch already holding its Evidence, it is refused here, before any network call.
//
// A --dry-run is previewed, never refused here: it writes nothing, so the gate has nothing to
// stop, and refusing it hid the plan the operator asked to see. The refusal a real run would
// meet is printed ahead of the plan, and the run's forge is wrapped by guardBase all the same,
// so no write naming the gated branch can leave a gated dry run either.
func gateMain(branch, root string, needsBranch, dryRun bool, ac *auditCtx) (string, error) {
	bare := strings.TrimPrefix(branch, "refs/heads/")
	if !humanGated(branch) || os.Getenv("VERIFIER_MAIN_OK") == "1" {
		return branch, nil
	}
	refusal := "refused: branch " + branch +
		" is human-gated — a forge commit lands on the remote branch immediately; " +
		"set VERIFIER_MAIN_OK=1 to sanction a main-branch Evidence commit"
	switch {
	case needsBranch:
		refusal += "; this landing shape has no draft route, so run it on the branch that holds its Evidence"
	case root == "":
		refusal += ", or pass --root <dispatched verifier home> to land it as a draft change"
	default:
		ac.draftRoute = true
		return bare, nil
	}
	if !dryRun {
		return "", deskkit.Refused(refusal)
	}
	ac.gatedDryRun = true
	_, _ = fmt.Fprintln(stdout, "dry-run: a real run would be refused: "+refusal)
	return branch, nil
}

func humanGated(branch string) bool {
	bare := strings.TrimPrefix(branch, "refs/heads/")
	return bare == "main" || bare == "master"
}

// guardBase is the draft route's backstop, applied where every landing shape obtains its
// forge: whatever a shape does with the branch it was handed, no write naming a human-gated
// branch leaves a routed run, nor a dry run the gate would have refused.
func (a *auditCtx) guardBase(fg deskkit.Forge) deskkit.Forge {
	if !a.draftRoute && !a.gatedDryRun {
		return fg
	}
	return gatedForge{fg}
}

type gatedForge struct{ deskkit.Forge }

func (g gatedForge) WriteFile(repo deskkit.ForgeRepo, in deskkit.WriteFileInput) (*deskkit.WriteFileResult, error) {
	if humanGated(in.Branch) {
		return nil, deskkit.Refused("refused: this landing is on the draft route or a gated dry run, so nothing is written to " +
			"the human-gated branch " + in.Branch)
	}
	return g.Forge.WriteFile(repo, in)
}

// readsOf is the forge inside guardBase's wrapper, for a function that only reads. The tree
// listing (GitHub) and the descendant read (GitLab) are served by the backend alone, and deskkit
// cannot see through a type of this package: they read as not served on the draft route.
func readsOf(fg deskkit.Forge) deskkit.Forge {
	if g, ok := fg.(gatedForge); ok {
		return g.Forge
	}
	return fg
}

// refusePinnedDraft stops a verified outcome on the draft route: its closure is pinned to the
// head of the branch that holds its Evidence, and a side branch cut now is not that branch.
func (a *auditCtx) refusePinnedDraft(landedHead string) error {
	if !a.draftRoute || landedHead == "" {
		return nil
	}
	return deskkit.Refused("refused: a verified outcome has no draft route from a human-gated branch: " +
		"land it on the branch that holds its Evidence")
}

// sideBranchFor names the side branch a draft landing of content at target uses. The content
// digest makes a re-run of the same landing find its own branch.
func sideBranchFor(target string, content []byte) string {
	return "evidence/" + sanitizeBranchComponent(path.Base(target)) + "-" + deskkit.Sha256Hex(content)[:8]
}

// planBranch is the destination a --dry-run plan names.
func (a *auditCtx) planBranch(base, target string, content []byte) string {
	if !a.draftRoute {
		return "branch " + base
	}
	return "side branch " + sideBranchFor(target, content) + " cut from the human-gated " + base +
		", then a draft change onto " + base
}

var numberedBriefRe = regexp.MustCompile(`^docs/streams/([^/]+)/brief-([^/-]+)-[^/]*\.md$`)

// draftBriefTrailer is the draft body's `Brief:` link line for the attested brief, or "" when
// its path is not a numbered brief.
func draftBriefTrailer(brief string) string {
	m := numberedBriefRe.FindStringSubmatch(brief)
	if m == nil {
		return ""
	}
	if _, _, err := deskkit.SplitBriefKey(m[1] + "/" + m[2]); err != nil {
		return ""
	}
	return "\n\nBrief: " + m[1] + "/" + m[2] + "\n"
}

// landAsDraft writes in to its side branch (in.Branch, cut from in.StartBranch) and opens a
// held draft change from it. what opens the change's body; delta is the row delta for the
// report, "" for a new record file.
//
// A side branch that already holds these exact bytes is an earlier run of this landing: it is
// not rewritten, and the run finishes what is missing — a draft change — rather than reporting
// success with none open.
func landAsDraft(fg deskkit.Forge, fr deskkit.ForgeRepo, repoSlug string, in deskkit.WriteFileInput, what, delta string, ac *auditCtx) error {
	base, side, target := in.StartBranch, in.Branch, in.File
	// This lane's branch never passes through admitLanding, so it is checked here.
	if err := refuseDoneBranch(fg, fr, side); err != nil {
		return err
	}

	held, rerr := fg.ReadFile(fr, deskkit.ReadFileInput{File: target, Ref: side})
	if rerr != nil && !deskkit.IsForgeNotFound(rerr) {
		return rerr
	}
	resumed := ac.batch == "" && rerr == nil && held != nil && held.Exists && bytes.Equal(held.Content, in.Content)
	var res *deskkit.WriteFileResult
	if !resumed {
		var werr error
		if res, werr = landWrite(fg, fr, in); werr != nil {
			return werr
		}
		if res.DefaultBranchNotWritable {
			// The side branch is not the default; a sentinel here is a backend contradiction,
			// not a lane to fall further through.
			return deskkit.Unverifiable(fmt.Sprintf(
				"could-not-check: the forge reported side branch %s not directly writable either — "+
					"%s was NOT landed", side, target), nil)
		}
		resumed = !res.Changed
	}
	if resumed {
		// Asked by head branch, so an open change older than the recent-changes window is seen.
		onSide, err := deskkit.ChangesOnBranch(fg, fr, side)
		if err != nil {
			return deskkit.Unverifiable("could-not-check: cannot read whether a change is open on "+side, err)
		}
		var open []deskkit.ChangeRef
		for _, c := range onSide {
			if strings.EqualFold(c.State, "OPEN") {
				open = append(open, c)
			}
		}
		if len(open) > 0 {
			ac.successResult = deskkit.ResultNoop
			ac.detail = fmt.Sprintf("noop: %s already carries %s and change #%d is open on it", side, target, open[0].Number)
			_, _ = fmt.Fprintln(stdout, ac.detail)
			return nil
		}
		tip, err := fg.GetCommit(fr, side)
		if err != nil || tip == nil {
			return deskkit.Unverifiable("could-not-check: cannot read the head of "+side, err)
		}
		res = &deskkit.WriteFileResult{CommitSHA: deskkit.CommitSHA(tip.SHA)}
		// Never open a draft under this identity over a commit it did not author.
		if _, aerr := checkWriteAttribution(fg, fr, res); aerr != nil {
			return aerr
		}
	}

	target = firstOf(ac.batch, target)
	// CreateHeldDraftChange, never the raw CreateDraftChange: the draft must carry the desk's
	// merge-hold marker thread, or deskflip's reviewer-approved condition has nothing to release
	// and refuses the Evidence change however it was reviewed (#2254).
	why := "the default branch `" + base + "` takes no direct write on this forge"
	// The audit detail and the stdout line give the same reason as the draft body: on the
	// human-gated route that is the missing sanction, never a forge limit.
	detailWhy, outWhy := "default branch not directly writable", base+" takes no direct write"
	if ac.draftRoute {
		why = "`" + base + "` is human-gated and this landing carries no direct-write sanction"
		detailWhy = base + " is human-gated and this landing carries no direct-write sanction"
		outWhy = detailWhy
	}
	pr, perr := deskkit.CreateHeldDraftChange(fg, fr, deskkit.DraftChangeInput{
		Title: "Evidence: " + target,
		Body: what + ", landed on branch `" + side + "` and opened as a draft change because " + why +
			". A reviewer verdict lands it.\n\n" + ac.attestationRecord() + draftBriefTrailer(ac.brief),
		Head: side,
		Base: base,
	})
	if perr != nil {
		if pr != nil {
			ac.detail = fmt.Sprintf("landed %s on %s in %s via %s, but its merge-hold was NOT opened",
				target, repoSlug, side, draftChangeLabel(pr))
		}
		return perr
	}

	// Attribute the exact write receipt, never the draft change's mutable head.
	attr, aerr := checkWriteAttribution(fg, fr, res)
	loc := fmt.Sprintf("change #%d", pr.Number)
	if pr.URL != "" {
		loc = pr.URL
	}
	commit := "commit " + string(res.CommitSHA)
	if delta != "" {
		commit += ", " + delta
	}
	ac.detail = fmt.Sprintf("landed %s on %s in %s via draft %s (%s) — %s — %s",
		target, repoSlug, side, loc, commit, detailWhy, attr)
	if aerr != nil {
		return aerr
	}
	_, _ = fmt.Fprintf(stdout, "landed %s on %s: %s, so wrote branch %s and opened draft %s (%s) — %s\n",
		target, repoSlug, outWhy, side, loc, commit, attr)
	if ac.batch != "" {
		return nil // nothing is added to a batch
	}
	_, _ = fmt.Fprintf(stdout, "further rows of this run, the status flip included, land on branch %s (pass it in place of %s)\n",
		side, base)
	return nil
}

// sanitizeBranchComponent renders a file-base into a git-branch-safe component: only letters,
// digits, dot, dash and underscore survive, and everything else collapses to a dash.
func sanitizeBranchComponent(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-.")
	if out == "" {
		out = "evidence"
	}
	return out
}

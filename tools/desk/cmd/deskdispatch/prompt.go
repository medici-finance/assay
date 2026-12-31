package main

// prompt.go — the assembled agent prompt.
//
// THE SHAPE, AND WHY IT IS THIS SHAPE. A dispatch prompt has two halves that must not be
// mixed: the ASSIGNMENT (which item, which repo, which worktree, which tier — different
// every time) and the CLAUSES (the rules every agent of that class receives — identical
// every time). Prose dispatch mixed them, which is how a clause got dropped whenever a
// dispatcher was in a hurry and how the wording drifted whenever one was thorough.
//
// So the assignment is COMPUTED from the invocation and the clauses are QUOTED from the
// kit, and the boundary between them is a heading a reader can see. Two sessions
// dispatching the same item produce byte-identical text, which is the repeatability aim:
// identical behaviour because the machinery is computed, not re-interpreted.
//
// FOUR THINGS GO IN VERBATIM, FROM THE INVOCATION, and no agent infers any of them: the
// target repo, the repo root the worktree is cut from, the literal instruction to isolate
// in an owned worktree OF THAT REPO with the command that produces one, and the
// instruction to open the draft PR IN THAT REPO. An agent handed an item from one repo and
// a worktree of another will helpfully recreate the work in the wrong place, and the
// result reads as real work on a repo that never asked for it.
//
// NO SHARED-CHECKOUT PATH EVER APPEARS HERE AS A PLACE TO WORK. A path carried in a
// prompt overrides every isolation layer beneath it, because the agent simply uses the
// path it was given. The only absolute path this prompt states as somewhere to BE is the
// agent's OWN worktree. One narrow exception is a TOOL path: with --claim-root the claim
// script does not exist in the agent's worktree at all, so the release command must name
// the script where it actually is — invoked, never worked in — or the instruction is one
// the agent cannot follow.

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// tierClause is the pickup-time STOP a strong-tier item carries. It is emitted VERBATIM
// and only for the strong tier: an item that does not demand a strong implementer must
// not carry a line telling a cheap-tier agent to hand back, or every dispatch becomes a
// negotiation.
const tierClause = "If you are a fast/cheap-tier model, STOP — this item requires a strong " +
	"implementer. Report which model you are and hand back."

// shellHome renders the agent's home as one word of a printed command. The --dry-run stand-in
// is not a path, so it stays as written.
func shellHome(home string) string {
	if home == homeUnknown {
		return home
	}
	return deskkit.ShellQuote(home)
}

// homeUnknown is what the prompt shows for the agent's worktree on a --dry-run, where no
// worktree was created and therefore none can be named.
//
// It is NOT a predicted path. deskwt owns where a worktree lands, and a second prediction
// of that location here would be a second source of truth for the one value the isolation
// floor rests on — so the dry-run prompt says plainly that the path is not yet known
// rather than printing a guess an operator might paste into a real dispatch.
const homeUnknown = "<not created: --dry-run; the real dispatch names the path `deskwt add` printed>"

// assemblePrompt builds the full prompt: assignment, then the kit's clauses verbatim.
// home is the agent's worktree path as REPORTED by deskwt, or "" on a dry run. The plan
// carries the values validation derived — the repo, the branch, and the resolved claim
// script — so the prompt states what was checked, never a re-derivation of it.
func assemblePrompt(o dispatchOpts, plan dispatchPlan, home string) (string, error) {
	repo, branch := plan.repo, plan.branch
	common, err := commonKitText()
	if err != nil {
		return "", err
	}
	// The class kit as THIS dispatch quotes it: a review kit is cut for its lane
	// (reviewlane.go), a worker kit for the kind of run (workerkind.go); every other kit is
	// the file as written.
	kit, lane, err := classKitText(o, plan)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(home) == "" {
		home = homeUnknown
	}
	// The checkout base is stated ABSOLUTE. A relative path means nothing to the agent:
	// it resolves against whatever directory that process happens to start in, which is
	// exactly the ambiguity the isolation clauses exist to remove. If it cannot be made
	// absolute, the caller's spelling is used as given rather than silently dropped.
	base := o.root
	if abs, err := filepath.Abs(base); err == nil {
		base = abs
	}

	review := reviewKit(o.kit)
	verifier := verifierKit(o.kit)

	var b strings.Builder
	shownItem := o.item
	if o.itemAlias != "" {
		shownItem = o.itemAlias + ":" + o.item
	}
	fmt.Fprintf(&b, "# Assignment — %s\n\n", shownItem)
	if plan.performancePath != "" {
		fmt.Fprintf(&b, "## Optional local performance context\n\nPrivate local handoff: `%s`. Apply only its seven documented ASSAY_PERF_* environment entries; ignore every other environment key. Use the loop-role override only as --perf-loop-role, never as DESK_LOOP. Apply entries per tool call with quoted env KEY=value arguments or supported --perf-* flags; never eval the file or export it into a persistent shell. Apply this context only for this launch and before expiresBeforeUtc; never copy them into logs, replies or a shared shell. This context is descriptive, never custody or dispatch authority. Preserve the operator-selected ASSAY_TELEMETRY setting; the handoff does not opt you in. Missing runtime propagation remains unavailable coverage.\n\n", plan.performancePath)
	}
	fmt.Fprintf(&b, "- **Item key:** `%s`\n", shownItem)
	switch {
	case review:
		// A reviewer opens no PR, so the "the PR opens THERE" framing is not just noise here —
		// it is the very scaffold that leads a reviewer to open a spurious draft PR. The repo
		// is named as the tree the PR under review belongs to, which is the value the review
		// clauses require path claims to be resolved against.
		fmt.Fprintf(&b, "- **Target repo:** `%s` — the repository the PR under review belongs to; resolve every path claim there.\n", repo)
	case verifier && o.hasVerifierTarget():
		// A pre-merge run (#7623) executes an unmerged head: say so, and say that it
		// never lands Evidence and dies with the head.
		fmt.Fprintf(&b, "- **Target repo:** `%s` — your Verify table runs against change %d at EXACTLY head `%s`, an UNMERGED head the reviewer App approved. This run never lands Evidence; if the change's head moves, the admission is void and every row refuses.\n", repo, o.targetChange, o.targetHead)
	case verifier:
		// A verifier opens no PR either — its deliverable is a written verdict against MERGED
		// main, never an implementer's branch. Naming the repo as where a PR "opens" would be
		// exactly the scaffold #1029 reported leaking into a verifier's Assignment.
		fmt.Fprintf(&b, "- **Target repo:** `%s` — the repository whose MERGED MAIN your Verify table runs against; resolve every path claim there.\n", repo)
	case workerResume(o):
		// A resumed change is already open: "the PR opens THERE" would invite a second one.
		fmt.Fprintf(&b, "- **Target repo:** `%s` — the open change you are resuming belongs THERE; open no other.\n", repo)
	default:
		fmt.Fprintf(&b, "- **Target repo:** `%s` — the PR opens THERE, not anywhere else.\n", repo)
	}
	if plan.dl.crossRepo(o.root) {
		readOnly := "The tracking checkout is READ-ONLY for you."
		if verifier {
			// A verifier DOES write the tracking side — its Evidence — but only in the isolated
			// tracking clone admission binds, never the dispatcher's shared checkout (#5999).
			readOnly = fmt.Sprintf("Your claim, Evidence and outcome record land in %s. The shared tracking checkout "+
				"is READ-ONLY for you; the brief's Evidence is edited only in the isolated tracking clone the "+
				"Specification line names.", trackingLabel(plan.dl))
		}
		fmt.Fprintf(&b, "- **Tracked in:** %s — the brief and its board row live there; the deliverable lands in `%s` "+
			"(alias `%s`, resolved from %s through the alias registry). %s\n",
			trackingLabel(plan.dl), repo, plan.dl.alias, plan.dl.source, readOnly)
	}
	fmt.Fprintf(&b, "- **Checkout base:** `%s` — the `git -C` source your worktree is cut FROM. It is not your writable root.\n", base)
	fmt.Fprintf(&b, "- **Your home worktree:** `%s` — every file operation stays under it.\n", home)
	if verifier {
		writeVerifyParentLine(&b, home, plan.verifySiblings)
	}
	// The auto-cut worktree branch is the IMPLEMENTER's output surface. A reviewer produces
	// no branch and must review the PR's HEAD, not this fresh branch off main, and a verifier's
	// worktree is a TEMPORARY one cut off origin/main at the merged head and removed when the
	// pass ends — so naming a branch here would only invite either class to work on, or push,
	// the wrong tree.
	if !review && !verifier {
		fmt.Fprintf(&b, "- **Branch:** `%s`\n", branch)
	}
	fmt.Fprintf(&b, "- **Execution tier:** `%s`\n", o.tier)
	if strings.TrimSpace(o.brief) != "" {
		spec := briefArg(o)
		switch {
		case verifier && plan.dl.crossRepo(o.root) && plan.verifierBriefRoot != "":
			// The admitted, isolated tracking clone: the ONE tree whose brief Evidence a cross-repo
			// verifier edits. Calling it read-only and "implement to its contract" contradicted the
			// Evidence instruction below (#5999).
			fmt.Fprintf(&b, "- **Specification:** `%s` (the isolated tracking clone admission bound) — run its Verify "+
				"table against the target repo; its Evidence section is the only thing you edit, here and nowhere else.\n", spec)
		case verifier && plan.dl.crossRepo(o.root):
			fmt.Fprintf(&b, "- **Specification:** `%s` (the shared tracking checkout — READ-ONLY for you) — run its Verify "+
				"table against the target repo. The real dispatch names the isolated tracking clone admission binds; "+
				"its Evidence section is the only thing you edit, and only there.\n", spec)
		case spec == o.brief && filepath.IsAbs(spec) && plan.dl.crossRepo(o.root):
			// Found only in the tracking checkout — name it there, and say it is a READ source.
			fmt.Fprintf(&b, "- **Specification:** `%s` (in the tracking checkout — READ-ONLY for you) — implement to "+
				"its contract; do not expand scope.\n", spec)
		default:
			fmt.Fprintf(&b, "- **Specification:** `%s` — implement to its contract; do not expand scope.\n", spec)
		}
	}
	if plan.gateHuman {
		b.WriteString("- **Human-gated item:** a decision issue is open for it. Do not pre-empt the decision; " +
			"implement what is already settled and stop where the decision begins.\n")
	}
	b.WriteString("\n## Isolate first\n\n")
	if workerResume(o) {
		writeResumeIsolation(&b, plan, base, home)
	} else {
		b.WriteString("Work in an owned worktree OF THAT REPO. It already exists; if you must recreate it:\n\n")
		fmt.Fprintf(&b, "```\ngit -C %s worktree add %s refs/remotes/origin/main --detach\n```\n\n", deskkit.ShellQuote(base), shellHome(home))
	}
	b.WriteString("Check `git rev-parse --show-toplevel` before your first write and ABORT if it resolves " +
		"anywhere but your home worktree.\n\n")
	writeScratchFolder(&b, plan.scratchPath)
	// The assignment's action half is the ONE thing that differs by class: an implementer
	// OPENS a PR and stops at `implemented`; a reviewer opens nothing, produces a VERDICT,
	// and reviews the PR's head; a verifier opens nothing either, and produces a VERDICT
	// against merged main. Emitting the implementer scaffold to a reviewer or a verifier is
	// the defect this split fixes — a reviewer or verifier handed "open the draft PR" (and,
	// for a verifier, the worker's own `DESK_LOOP=worker-desk` identity) can open a spurious
	// PR under the wrong App identity (#1029).
	switch {
	case review:
		writeReviewAssignment(&b, o, plan, repo, home)
	case verifier:
		writeVerifierAssignment(&b, o, plan, repo, home)
	default:
		writeWorkerAssignment(&b, o, plan, repo)
	}
	// The read-ahead packet, when one was written for this dispatch: one line, every kit.
	writePacketLine(&b, plan)
	writeConsumerReceipts(&b, o, plan.receipts)

	if o.attestWorker && o.pr <= 0 && !review && !verifier {
		writeWorkerAttestationSection(&b, o, repo, plan.workerAttestation)
	} else if o.pr <= 0 && strings.TrimSpace(o.model) != "" && !review && !verifier {
		fmt.Fprintf(&b, "\n## Pending model stamp\n\nAfter opening the draft PR, return its number to the dispatching worker-desk. That desk sends the PR and this exact dispatch model/tier selection to the coordinator desk (the-desk), which runs:\n\n```\ndeskdispatch --stamp-only --repo %s --pr <N> --model %s --tier %s --kit %s\n```\n\nThe model and tier are the original dispatcher's selection, backed by its real dispatch receipt. Both worker-desk and its child worker are refused by this verb; a shared DESK_SESSION is claim custody, not stamp authority. Do not run this command as the worker or change your session identity to apply it. A stamp-only receipt does not renew a review claim. It writes the authoring pair (authored-model:, authored-tier:), never the dispatched-* pair a later review dispatch writes.\n", repo, o.model, o.tier, o.kit)
	}
	// The same normalisation the gate, the stamp label and the record use.
	if c, _ := deskkit.CanonicalDispatchTier(o.tier); c == "strong" {
		fmt.Fprintf(&b, "\n%s\n", tierClause)
	}

	// The COMMON clauses come first, then the class kit. Order matters for a reader: the
	// isolation floor is what every later clause assumes, so it is the first thing after
	// the assignment rather than something the agent meets halfway down.
	b.WriteString("\n---\n\n# Standing clauses — common (quoted verbatim, not paraphrased)\n\n")
	b.WriteString(common)
	// A review kit cut for a lane says so in its heading: the reader, and anyone comparing
	// two dispatches' prompts, can see which cut this is without diffing the clause text.
	kitName := o.kit
	if lane != "" {
		kitName += ", " + lane + " lane"
	}
	fmt.Fprintf(&b, "\n\n---\n\n# Standing clauses — %s (quoted verbatim, not paraphrased)\n\n", kitName)
	b.WriteString(kit)
	b.WriteString("\n")
	writeDispatchRules(&b, plan.rules)
	return b.String(), nil
}

// writeScratchFolder names the run's own scratch folder (#9799), for every kit and both
// kinds of worker run. The kit text is fixed at build time, so the path can only be said here.
// It is spelled out rather than exported: a variable set in one shell call may not reach the
// next.
func writeScratchFolder(b *strings.Builder, dir string) {
	if dir == "" {
		return
	}
	fmt.Fprintf(b, "## Your scratch folder\n\nThis run's own scratch folder is `%s`. Write every body, decision "+
		"and workpad file there and pass it by its full path:\n\n```\nBODY=$(mktemp %s)\n```\n\n"+
		"Other workers of this session share the rest of `TMPDIR`. Never choose a file by how recent it is: use "+
		"the path your own command printed. A variable you set may not reach your next shell call, so write "+
		"paths out.\n\n", dir, deskkit.ShellQuote(filepath.Join(dir, "pr-body.XXXXXX")))
}

// reviewKit reports whether this dispatch is a REVIEW dispatch. A reviewer's assignment is
// read-only and PR-head-shaped rather than the implementer's open-a-PR scaffold, so the one
// place the assignment differs by class turns on this.
func reviewKit(kit string) bool { return strings.EqualFold(strings.TrimSpace(kit), "review") }

// verifierKit reports whether this dispatch is a VERIFIER dispatch. A verifier's assignment
// is read-only against MERGED main and produces a written verdict, never a PR — it must not
// receive the implementer's open-a-PR scaffold or adopt the worker's own `DESK_LOOP=worker-desk`
// identity, which is exactly the defect #1029 reported: `--kit verifier` fell into the same
// `else` branch as every kit that is not `review`, so it inherited the WORKER assignment
// wholesale.
func verifierKit(kit string) bool { return strings.EqualFold(strings.TrimSpace(kit), "verifier") }

// kitRole maps a --kit value to the DESK ROLE whose App commit identity a worktree
// dispatched on that kit must carry: worker and worker-objective → worker, review →
// reviewer, verifier → verifier. It is the identity twin of stampRoleForKit (which names the
// DISPATCHER's role for the model stamp); this names the DISPATCHED agent's role for the
// worktree commit identity. ok=false only for a kit with no dispatched-agent role — the
// vocabulary is closed and kitText has already refused an unknown kit upstream, so a false
// here is a build defect, never a caller error.
func kitRole(kit string) (role string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(kit)) {
	case "worker", "worker-objective":
		return "worker", true
	case "review":
		return "reviewer", true
	case "verifier":
		return "verifier", true
	}
	return "", false
}

// staleTargetRe captures the path in deskwt's target-directory refusal,
// "refused: target already exists (never clobbered): <target>". The path is a `tracker-*`
// name deskwt validated to a single safe segment; its parent can contain spaces.
var staleTargetRe = regexp.MustCompile(`(?m)never clobbered\): ([^\r\n]+)`)

// reclaimCommand is the exact command that reclaims the stale target deskwt named in its
// refusal, so the operator pastes it instead of reconstructing a path (#2746). It is a
// placeholder only when deskwt's message carried no absolute path to quote — never a guess.
// `deskwt remove` itself refuses a directory that is not a registered worktree, or one with
// tracked changes, unpushed commits, or an untracked or ignored file nothing rebuilds; that refusal is the safety, so the command is the
// right first move either way and its refusal says what to inspect next.
func reclaimCommand(deskwtSaid string) string {
	if m := staleTargetRe.FindStringSubmatch(deskwtSaid); m != nil && homeIsAbsolute(m[1]) {
		return removeCommand(m[1])
	}
	return "`deskwt remove <path>`"
}

// removeCommand quotes a path as one shell argument, including a spaced parent.
// Single quotes work in POSIX shells and PowerShell; an embedded quote needs the
// platform's escape spelling. Simple paths retain the existing copyable spelling.
func removeCommand(path string) string {
	arg := path
	if strings.ContainsAny(path, " \t\r\n'\"`$;&|()<>*?[]{}!#~") || (runtime.GOOS != "windows" && strings.Contains(path, "\\")) {
		if runtime.GOOS == "windows" {
			arg = "'" + strings.ReplaceAll(path, "'", "''") + "'"
		} else {
			arg = "'" + strings.ReplaceAll(path, "'", "'\"'\"'") + "'"
		}
	}
	return "`deskwt remove " + arg + "`"
}

// worktreeCreateHint returns the "commonest cause" sentence for a failed worktree-create
// step, SELECTED BY KIT (#851) and, on the brief lane, BY WHAT DESKWT SAID (#1309 item 6).
// The lanes fail for different reasons and the wrong hint misleads:
//
//   - The WORKER lane fails most often on the brief's own `feat/<id>` branch already
//     existing. That has TWO distinct meanings deskwt's own message distinguishes: the branch
//     is CHECKED OUT in another worktree (an agent may still be ACTIVE on it — find that
//     worktree before anything else) vs the branch merely EXISTS with no worktree holding it
//     (the brief is DELIVERED — look for a merged/open PR). One sentence that said "already
//     delivered or in progress" for both sent operators to look for a PR while a live agent
//     held the tree. A THIRD deskwt refusal reaches this lane and is not about a branch at
//     all: the target DIRECTORY already exists ("never clobbered"). It shares the substring
//     "already exists" with the branch messages, so it must be discriminated FIRST or it
//     renders the DELIVERED hint and sends the operator PR-hunting over a stale local dir.
//
//   - The VERIFIER lane touches no feature branch at all (its worktree is cut detached off
//     origin/main under its own name), so a branch collision cannot be its cause; the
//     commonest one is its own stale target dir on the same session key.
//
//   - The REVIEW lane allocates a fresh detached home for every pass. Earlier trees
//     are retained evidence, never a prerequisite cleanup target. Surface the actual
//     child diagnostic without inventing a collision cause.
//
//   - A FOURTH shape reaches the worker/verifier-less default lane and is not about a branch
//     OR a directory: `deskwt add` resolves the checkout's own origin repo (currentRepo,
//     called before any branch logic even runs) and that resolution can fail on its own —
//     `cannot parse origin repo: cannot parse owner/repo from remote "<url>"` (a scp-style
//     or otherwise unsupported remote shape; the parser names the url with any userinfo
//     redacted). Before this fix that
//     message fell through to the generic "branch already existing" sentence below (it names
//     no branch and contains no "already exists" substring the earlier cases test for, but
//     the OLD code applied that sentence unconditionally to everything the earlier cases did
//     not catch) and sent the operator hunting for a nonexistent PR (issue 1470 lane B) —
//     while the actual defect was the origin remote itself, which the branch/PR hint does
//     not even mention. Matched by STRING only: deskwt's `currentRepo`/`parseRepo` failures
//     are built with `deskkit.Unverifiable`, but so is one of the branch-collision shapes
//     ("no worktree holds it, but its commits ahead of … could not be counted") a few lines
//     above, so the exit code alone (both ExitUnverifiable) cannot tell the two apart and the
//     message text is the only discriminator deskwt exposes for this pair.
//
//     Everything else that reaches this lane (an origin outside the allowed repo set, an
//     ambiguous --base, the push-transport gate, …) names neither a branch nor a remote-parse
//     failure, and now gets NO guessed cause at all — deskwt's own words, already appended
//     verbatim by the caller, are the whole answer; inventing a branch story for a cause this
//     function cannot identify is exactly the failure mode this fix closes.
func worktreeCreateHint(kit, branch, deskwtSaid string) string {
	switch {
	case reviewKit(kit):
		return "Each review dispatch allocates a fresh detached reviewer worktree. Preserve earlier review " +
			"evidence; cleanup is not a prerequisite. Stop on this allocation failure and inspect deskwt's diagnostic."
	case verifierKit(kit):
		return "A verifier worktree is cut DETACHED off origin/main under its own name and touches no feature " +
			"branch, so this is not a branch collision — most often the verifier's own target dir already exists " +
			"from an earlier pass on the same session key; reclaim it (" + reclaimCommand(deskwtSaid) + ") before re-dispatching."
	// DIRECTORY collision, tested BEFORE any branch-shaped case. deskwt's target-dir refusal is
	// "refused: target already exists (never clobbered): <target>" — it names no branch at all,
	// but it does contain the substring "already exists", so a bare "already exists" test
	// swallowed it and rendered the DELIVERED hint: the operator was sent to hunt for a merged or
	// open PR when the real obstruction was an unrelated stale local directory. "never clobbered"
	// appears in that message and in no branch message, so it is the discriminator. The answer
	// mirrors the verifier arm above — point at the stale dir and `deskwt remove`, never at a PR.
	// The branch holder passed all four of deskwt's checks (#4827), the dead-session leftover.
	// Tested before the two cases below, whose advice is to leave the tree alone. The kept
	// marker wins: the report quotes text, such as a lock reason, that somebody else wrote.
	case strings.Contains(deskwtSaid, deskkit.HolderRemovableMarker) &&
		!strings.Contains(deskwtSaid, deskkit.HolderKeptMarker):
		return "The branch " + branch + " is held by another worktree that is clean, pushed, unlocked and " +
			"unclaimed (deskwt reports each check below). Nothing was removed. Once no process is still working " +
			"there, run the `deskwt remove` line deskwt printed, then re-dispatch."
	// The holder sits outside the sanctioned prefixes, so no desk verb removes it, but deskwt
	// found it clean, pushed and locked by no session (#8074). Its marker opens a line of
	// deskwt's own; a quoted lock reason sits mid-line, so it cannot select this hint.
	case strings.Contains(deskwtSaid, "\n"+deskkit.HolderStrandedMarker):
		return "The branch " + branch + " is held by a worktree outside the sanctioned prefixes that is clean, " +
			"pushed and locked by no session (deskwt names it below). No desk verb removes it: a person runs the " +
			"two git commands `deskwt stranded` prints for it, then re-dispatches."
	// A resume's earlier home was found but failed deskwt's finished-home proof (#4272): it
	// holds something the forge does not, is locked, or belongs to another run. Removing it
	// blind would lose exactly that, so the hint points at the clause deskwt named.
	case strings.Contains(deskwtSaid, "Not adopted as a finished home"):
		return "An earlier home of this item exists but is NOT provably finished (deskwt names the failed clause " +
			"below) — it may hold work the forge does not. Inspect it; push or discard that work, or let its owner " +
			"finish, then re-dispatch. Do not remove it unread."
	case strings.Contains(deskwtSaid, "never clobbered"):
		return "The worktree TARGET DIRECTORY already exists and deskwt never clobbers one — this is a stale " +
			"directory on this session key, NOT a branch collision and NOT a delivered brief, so do not look " +
			"for a PR. Reclaim the directory deskwt named (" + reclaimCommand(deskwtSaid) + ") and re-dispatch."
	case strings.Contains(deskwtSaid, "CHECKED OUT in the worktree"):
		return "The brief's branch " + branch + " is CHECKED OUT and ACTIVE in another worktree — an agent may " +
			"still be working on it. Find that worktree (deskwt named it) and finish or reclaim it before " +
			"re-dispatching; do not look for a PR first."
	// The DELIVERED hint is now keyed on the BRANCH-shaped substrings deskwt actually emits for a
	// branch that exists with nothing holding it ("no worktree holds it" / "checked out in NO
	// worktree"), rather than on bare "already exists" — so a message about something that is not
	// a branch can no longer reach it.
	case strings.Contains(deskwtSaid, "no worktree holds it"),
		strings.Contains(deskwtSaid, "checked out in NO worktree"):
		return "The brief's branch " + branch + " already exists and no worktree holds it — the brief is DELIVERED " +
			"(look for a merged or open PR before re-dispatching), not a transient tree fault."
	// ORIGIN-REMOTE-PARSE class (issue 1470 lane B), tested BEFORE the generic "already
	// exists" fallback below — checked FIRST because `deskwt add` resolves the checkout's own
	// origin repo (currentRepo/parseRepo, tools/desk/cmd/deskwt/deskwt.go) before it ever
	// reaches branch logic, and that failure names no branch at all. Matched by string only
	// (comment above the func): deskwt's own exit code for this shape (Unverifiable) is not
	// unique to it, so it cannot discriminate this case from the "commits ahead … could not
	// be counted" branch-collision shape a few lines above, which shares the same code.
	case strings.Contains(deskwtSaid, "cannot parse origin repo"),
		strings.Contains(deskwtSaid, "cannot parse owner/repo"):
		return "the checkout's origin remote could not be parsed — run `git -C <root> remote get-url origin` " +
			"and see the deskwt README's supported remote shapes; the branch was NOT the cause."
	// BRANCH-EXISTS class, kept as the ONLY remaining case that gets a guessed cause: deskwt's
	// own message still names the branch shape ("already exists") even though it did not match
	// any of the more specific patterns above. Scoping this to the substring — rather than
	// applying it unconditionally to everything unmatched, as the prior code did — is what
	// stops an unrelated failure (the remote-parse class above, or anything in the default
	// case below) from being mis-told as a branch collision.
	case strings.Contains(deskwtSaid, "already exists"):
		return "For a fresh dispatch this is most often the brief's branch " + branch + " already existing " +
			"— i.e. the brief is already delivered or in progress (look for a merged or open PR before " +
			"re-dispatching), not a transient tree fault."
	}
	// UNKNOWN class: matches neither a branch-shaped message nor the origin-remote-parse
	// pattern above. Guessing a cause here is exactly the defect issue 1470 reported — no
	// speculation: nothing was created (the worktree-create step is what failed), the claim
	// state is already stated by the sentence right before this one, and deskwt's own words
	// follow verbatim right after it.
	return "no cause is guessed for this failure — it matches neither a known branch-collision nor an " +
		"origin-remote-parse pattern; nothing was created."
}

// writeWorkerAssignment emits the IMPLEMENTER's action half: open the draft PR in the target
// repo, self-register the instant it opens, and release the dispatch claim once the branch is
// pushed so branch-as-claim takes over. This is the scaffold an agent that PRODUCES a change
// needs; a reviewer, which produces a verdict and no branch, gets writeReviewAssignment. A
// run dispatched onto an open change (`--pr`) gets the shepherding half instead, first branch
// below; for every other worker dispatch the text is what a worker dispatch carried before
// the kinds were told apart.
func writeWorkerAssignment(b *strings.Builder, o dispatchOpts, plan dispatchPlan, repo string) {
	if workerResume(o) {
		// A run dispatched onto an OPEN change opens nothing — it gets the shepherding half
		// (workerkind.go), never "open the draft PR". Everything below is the implementing half.
		writeShepherdAssignment(b, o, plan, repo)
		return
	}
	if plan.followUpOf > 0 && plan.followUpPartial {
		// The partial-delivery shape (#8364): the brief's merged PRs are all declared `covers:
		// partial`, so the brief is still open work — but the newest merged branch is merged history,
		// so this run, too, goes on a new branch and never re-cuts or pushes to it.
		fmt.Fprintf(b, "## FOLLOW-UP — a partial delivery is already MERGED\n\n"+
			"`%s` has a merged PARTIAL delivery, `%s#%d`, which the brief's `delivery:` list declares `covers: partial`. "+
			"This dispatch continues the brief on the NEW branch `%s`, never a resume: do not push to, re-open, or "+
			"re-create the merged PR's branch. Open a NEW draft PR that names #%d as the partial delivery it follows, "+
			"and deliver the scope that PR left open.\n\n",
			briefIDFromItem(o.item), repo, plan.followUpOf, plan.branch, plan.followUpOf)
	} else if plan.followUpOf > 0 {
		// The rework-after-merge shape: the brief's PR is already MERGED, so this is a FOLLOW-UP on
		// a new branch — never a resume, and never a push to (or a re-cut of) the merged branch.
		fmt.Fprintf(b, "## FOLLOW-UP — the original PR is already MERGED\n\n"+
			"`%s` was delivered by `%s#%d`, which is MERGED. This dispatch is a FOLLOW-UP on the NEW branch `%s`, "+
			"never a resume: do not push to, re-open, or re-create the merged PR's branch. Open a NEW draft PR that "+
			"names #%d as the change it follows up, and fix only what the failed verdict found.\n\n",
			briefIDFromItem(o.item), repo, plan.followUpOf, plan.branch, plan.followUpOf)
	}
	b.WriteString("## Open the draft PR in that repo\n\n")
	fmt.Fprintf(b, "Run `deskpr create` from INSIDE your worktree, so the PR lands against `%s`'s own main. "+
		"Stop at `implemented`: never set verified/done and never flip a PR ready.\n\n", repo)
	if plan.dl.crossRepoBrief {
		// --cross-repo (medici-finance/assay#2748): the brief is homed in the tracking repo and its
		// PR opens HERE. A `Brief:` line would be read against THIS repo's board, where the brief is
		// not — so the PR names its home with the one explicit Cross-repo-brief: line instead, and
		// deskpr runs against this worktree as on any other dispatch.
		fmt.Fprintf(b, "CROSS-REPO delivery: this brief is homed in %s, not in `%s`. Your `deskpr create` body MUST "+
			"carry the trailer line `%s` — and NO `Brief:` line, which would be read against `%s`'s own board. The "+
			"tracking checkout is READ-ONLY for you — never write, commit or branch there — and this PR cannot flip "+
			"the tracking repo's board row: say in the PR body that the home row is handed back separately.\n\n",
			trackingLabel(plan.dl), repo, plan.dl.crossRepoTrailer(o.item), repo)
	} else if plan.dl.crossRepo(o.root) {
		// CROSS-REPO: the PR lands HERE, but its `Brief:` trailer must resolve against the TRACKING
		// repo's board, which this worktree does not carry — so deskpr is pointed at the tracking
		// checkout with --root. That checkout is named as a READ source, never a place to work.
		fmt.Fprintf(b, "CROSS-REPO delivery: this brief is tracked in %s, not in `%s`. Run `deskpr create --root %s` "+
			"(still from INSIDE your worktree) so the `Brief:` trailer resolves against the tracking repo's board. "+
			"That checkout is READ-ONLY for you — never write, commit or branch there — and this PR cannot flip the "+
			"tracking repo's board row: say in the PR body that the home row is handed back separately, and that "+
			"the brief's status is the minimum over its constituent PRs.\n\n",
			trackingLabel(plan.dl), repo, deskkit.ShellQuote(plan.dl.trackingRoot))
	}

	// Every desk WRITE verb (`deskpr create`, `deskfile`, `deskreply`) refuses with
	// $DESK_LOOP unset — the kill switch's per-loop `STOP.<loop>` flag has nothing to
	// match, so a stop a human is holding would silently fail. A dispatched worker must
	// NOT inherit the dispatching desk's DESK_LOOP (that resolves to the desk's App and
	// mints the WRONG identity for this worker's PR and comments); its OWN loop is
	// `worker-desk`, which resolves to the worker App. State it here, at the first write,
	// so the worker sets it now rather than meeting the refusal at the PR ceremony.
	b.WriteString("Before `deskpr create` — and before any desk write verb (`deskfile`, `deskreply`) — " +
		"set your OWN loop identity in this shell (do NOT inherit the dispatching desk's):\n\n")
	b.WriteString("```\nexport DESK_LOOP=worker-desk\n```\n\n")

	if n, ok := issueNumFromItem(o.item); ok {
		// An issue-only item carries an `Issue:` trailer, not a `Brief:` one — and
		// `deskpr create` REFUSES a body with neither. The emitted key never named which
		// line to add, so every issue-only worker discovered the refusal at the PR
		// ceremony; name the exact trailer here.
		fmt.Fprintf(b, "This is ISSUE-ONLY work: your `deskpr create` body MUST carry the trailer line "+
			"`Issue: #%d` (an issue-only PR carries `Issue: #<N>`, never a `Brief:` line).\n\n", n)
		// The sanctioned verb for a comment on the dispatched-from ISSUE — a
		// BLOCKED-ON-HUMAN report, a could-not-check note. `deskreply` is PR-only; a
		// hand-rolled `gh` write bypasses deskfile's dedupe/budget/self-containment gates.
		fmt.Fprintf(b, "To post on the ISSUE you were dispatched from (a `BLOCKED-ON-HUMAN` report, a "+
			"could-not-check note), the sanctioned verb is `deskfile attach -R %s --to %d --body-file F` "+
			"(with DESK_LOOP set, above). `deskreply` is for your OWN open PR only, and a hand-rolled `gh` "+
			"write on the issue bypasses deskfile's dedupe, budget and self-containment gates.\n\n", repo, n)
	}

	b.WriteString("Self-register the instant your draft PR opens:\n\n")
	fmt.Fprintf(b, "```\nDESK_SESSION=<your-session> deskroster set --repo %s --pr <N> --what %q\n```\n\n",
		shortRepo(repo), o.item)
	b.WriteString("Release the dispatch claim once your branch is pushed — branch-as-claim takes over:\n\n")
	writeReleaseClaim(b, o, plan, repo)
}

// trackingLabel names the tracking repo for the prompt: its published owner/name when the registry
// names it, else "the tracking repo (alias `<a>`)" — an unpublished repo is never spelled out.
func trackingLabel(d deliverable) string {
	switch {
	case d.trackingRepo != "":
		return "`" + d.trackingRepo + "`"
	case d.homeAlias != "":
		return "the tracking repo (alias `" + d.homeAlias + "`)"
	}
	return "the tracking repo"
}

// writeReviewAssignment emits the REVIEWER's action half. A reviewer is READ-ONLY: it opens
// no PR, runs no `deskpr create`, pushes no branch, and does not stop at `implemented` —
// those are the implementer's scaffold, and a reviewer handed them can open a spurious draft
// PR for a PR that is already open or waste a round pushing a branch it must never touch. A
// reviewer reviews the PULL REQUEST's HEAD, so the assignment fetches pull/<N>/head into the
// worktree rather than leaving it on the fresh branch off main the worktree was cut on; a
// reviewer that does not fetch the head reviews the wrong tree. Its output is a VERDICT posted
// via `deskpost` per the review clauses below — never a PR, a merge, or a ready-flip.
func writeReviewAssignment(b *strings.Builder, o dispatchOpts, plan dispatchPlan, repo, home string) {
	b.WriteString("## Review the open PR — READ-ONLY\n\n")
	fmt.Fprintf(b, "You are REVIEWING %s in `%s`. This is a REVIEW, not an implementation: you produce a "+
		"VERDICT, never a change. Do not create a pull request, do not push a branch, and do not advance "+
		"the item past review. A reviewer posts its verdict via `deskpost` (per the standing review "+
		"clauses below); it never implements, merges, or flips a PR ready.\n\n", prRef(o.pr), repo)
	b.WriteString("Review the PULL REQUEST's HEAD, not the fresh branch your worktree was cut on. Fetch the " +
		"head into your worktree and check it out first:\n\n")
	// The server-side ref the change's HEAD is advertised under is FORGE-specific — GitHub
	// publishes it at refs/pull/<N>/head, GitLab at refs/merge-requests/<iid>/head (the MR's
	// own pipeline.ref). The refspec MUST follow the resolved forge of the target repo, or a
	// GitLab reviewer that follows this prompt verbatim fetches a GitHub-shaped coordinate that
	// does not exist and cannot check out the head it was dispatched to verdict (#773). The
	// forge was resolved pre-claim (validateCallerPreconditions) and carried on the plan.
	head := reviewHeadRefPrefix(plan.forgeKind)
	if o.pr > 0 {
		fmt.Fprintf(b, "```\ngit -C %s fetch origin %s/%d/head && git -C %s checkout FETCH_HEAD\n```\n\n",
			shellHome(home), head, o.pr, shellHome(home))
	} else {
		fmt.Fprintf(b, "```\ngit -C %s fetch origin %s/<N>/head && git -C %s checkout FETCH_HEAD\n```\n\n",
			shellHome(home), head, shellHome(home))
	}
	writeReviewRound(b, plan.round)
	if writeReviewFinish(b, o, plan, repo, home) {
		b.WriteString("If the release step fails, retry from this checkout after a transient error. If the lease has changed or ownership cannot be proved, leave it with the dispatching desk.\n\n")
		return
	}
	b.WriteString("Release the dispatch claim once your verdict is posted:\n\n")
	writeReleaseClaim(b, o, plan, repo)
}

// writeReviewFinish emits the one-step post for a review whose claim key `deskpost finish`
// accepts: it posts the verdict, reads it back, and releases the claim, so the reviewer is
// not left to remember a separate release (or to run one that fails as printed). It reports
// whether it wrote anything. The key and lane are judged by the SAME deskkit functions finish
// itself judges them by — a key finish would refuse gets no finish line, only the release line,
// and the lane verb is the one finish pairs with this key, never one it would refuse.
func writeReviewFinish(b *strings.Builder, o dispatchOpts, plan dispatchPlan, repo, home string) bool {
	if o.pr <= 0 || deskkit.ValidateReviewClaimKey(plan.claimKey, repo, o.pr) != nil {
		return false
	}
	verb, verdicts := "review", "approve|request-changes"
	if deskkit.ReviewClaimKeyIsSecurity(plan.claimKey, o.pr) {
		verb, verdicts = "security-review", "pass|fail"
	}
	b.WriteString("Post your verdict, confirm it and release the dispatch claim in ONE step from the assigned review checkout. Supply the verdict body file by absolute path:\n\n")
	var handoff string
	if o.run != nil && o.run.reviewHomeStamped {
		handoff = " --review-home " + deskkit.ShellSingleQuote(home) + " --dispatch-ref " + deskkit.ShellSingleQuote(o.run.dispatchRef)
	}
	fmt.Fprintf(b, "```\ncd -- %s && deskpost finish %s %s %d --verdict %s --head <full head sha> --body-file <file> --claim %q%s\n```\n\n",
		deskkit.ShellSingleQuote(home), verb, repo, o.pr, verdicts, plan.claimKey, handoff)
	if handoff != "" {
		fmt.Fprintf(b, "Save supporting evidence outside the checkout and return its location with the verdict. After the reviewer exits, the dispatching desk runs this from the checkout base named above (the repository the checkout was cut from, which may differ from the PR's repository): `deskwt review-exited %s %s`. Retirement also waits for the prune idle window (60 minutes by default), so the command usually queues the checkout for a later sweep.\n\n", deskkit.ShellSingleQuote(home), deskkit.ShellSingleQuote(o.run.dispatchRef))
	}
	return true
}

// writeVerifierAssignment emits the VERIFIER's action half. A verifier is READ-ONLY against
// the item's own deliverable: it runs the item's Verify table against MERGED main and records
// what it observed, producing a written VERDICT — never a PR, never a pushed branch, and never
// `implemented`/`verified`/`done` self-certified. This is the split #1029 reported missing:
// before this, `--kit verifier` fell into the same `else` branch as the worker and inherited
// "Open the draft PR in that repo" plus `export DESK_LOOP=worker-desk` wholesale, which would
// have had a verifier agent open a spurious draft PR for a plain verify pass under the WORKER
// App's identity. Neither belongs to this class: the verifier's own loop identity (if any) is
// carried by the standing verifier clauses below, never minted here, and its dispatch claim is
// released once the verdict LANDS (Evidence recorded, per the verifier-prompt kit's own
// contract), not on a branch push — a verifier does not push a branch as its ordinary output.
func writeVerifierAssignment(b *strings.Builder, o dispatchOpts, plan dispatchPlan, repo, home string) {
	brief := o.brief
	if filepath.IsAbs(brief) {
		if rel, ok := workerPacketRelUnder(o.root, brief); ok {
			brief = rel
		}
	}
	fmt.Fprintf(b, "## Pre-work admission\n\nBefore any Verify row or model-attested result, run `deskdispatch --check-verifier --root %s --brief %s`. Only a successfully verified dispatcher receipt admits this exact run. PENDING, missing, refused or unreadable records admit no work. Do not edit any file in the home before the check; afterwards edit only the brief's Evidence section, never the stream index (after you return, the desk edits this brief's own row for its row-scoped landing; any stream-index change in the home refuses this check). Repeat the check before Evidence landing and carry its Verification-Attestation binding. Never stamp an implementation PR or self-stamp to pass this gate.\n\n", shellHome(home), deskkit.ShellQuote(brief))
	writeVerifierGitEnv(b)
	if keepsRecords(o) {
		writeRecordedRun(b, o, plan, repo, home, brief)
		writeReleaseClaim(b, o, plan, repo)
		return
	}
	b.WriteString("## Run the Verify table against merged main — READ-ONLY, no PR\n\n")
	fmt.Fprintf(b, "You are VERIFYING `%s` in `%s`. This is a VERIFY pass, not an implementation: you run "+
		"the item's Verify table against MERGED main and produce a written VERDICT (Evidence rows plus "+
		"the BOLD marker `**VERIFY: PASS**`, `**VERIFY: FAIL**` or `**VERIFY: BLOCKED**`, any qualifier after the closing "+
		"asterisks), never a change. Do not create a pull request, do not push a "+
		"branch for implementation changes. An Evidence-only draft follows the deskevidence lane after verification. Do not adopt the implementer's `DESK_LOOP=worker-desk` identity — those belong to the "+
		"worker kit, not this one. A verifier never sets verified/done itself and never flips a PR ready "+
		"(per the standing verifier clauses below).\n\n", o.item, repo)
	writeOutcomeRecordLine(b, plan, home)
	b.WriteString("Release the dispatch claim once your verdict has LANDED — Evidence recorded and the item " +
		"advanced or routed to the human gate — not on a branch push, which is not this class's output:\n\n")
	writeReleaseClaim(b, o, plan, repo)
}

// writeRecordedRun is the assignment for a brief of a stream that keeps records.
func writeRecordedRun(b *strings.Builder, o dispatchOpts, plan dispatchPlan, repo, home, brief string) {
	// The record lands where the brief is, and that need not be where the work landed.
	land, flag := cmp.Or(strings.Trim(plan.outcomeTarget.Repo.Slug(), "/"), repo), approvalFlag(plan)
	fmt.Fprintf(b, "## Run the checks against merged main and land the record — READ-ONLY, no PR\n\n"+
		"You are VERIFYING `%s` in `%s`. Its stream keeps records: write no Evidence table, no outcome record and no status. "+
		"With nothing changed in the home, run\n\n```\ndeskdispatch --run-checks --root %s --brief %s\n```\n\n"+
		"It takes the model, the tier and the person from your admission. Set none of them yourself: a record that names "+
		"another tier than the admitted one is refused. The token in use must be the verifier role's. It prints `record: <path>` and "+
		"`VERIFY: PASS|FAIL|UNKNOWN|HELD`; UNKNOWN and HELD are a blocked run, never a pass. The path starts in the checkout that holds the brief. Move the record file out of it, unchanged, and land it with\n\n"+
		"```\ndeskevidence %s main --run-record <absolute path> --root %s%s\n```\n\n"+
		"A check of class `model` is yours to answer: read the code, never the implementer's word for it. First "+
		"add `--rows <its id> --dry-run` to the `deskdispatch --run-checks` command: it prints the question with its digest and the output of the command that may come with it, and records nothing. Then write, outside the home,\n\n"+
		"```\n{\"v\": 1, \"answers\": [{\"id\": \"<id>\", \"digest\": \"<digest>\", \"result\": \"pass|fail|unknown\", \"at\": {\"path\": \"<file>\", \"lines\": \"12-20\"}, \"reason\": \"<one line>\"}]}\n```\n\n"+
		"and add `--answers <absolute path>` to the run. Say unknown when the code does not show it. A command's check or a person's is never answered so.\n\n"+
		"A record is never edited: if it is refused, repair the cause and run the checks again. Do not adopt the implementer's "+
		"identity, and never change the deliverable. Release the dispatch claim once the record has LANDED:\n\n",
		o.item, repo, deskkit.ShellSingleQuote(home), deskkit.ShellSingleQuote(brief), land, deskkit.ShellSingleQuote(home), flag)
}

// writeVerifierGitEnv declares the verifier lane's controlled Git launch environment
// (#4823): the operator's global and system Git configuration, and any includeIf they
// carry, never reach a Verify row. It isolates the input of the origin-authority reader;
// the reader stays strict, so an include that may affect authority is still refused.
func writeVerifierGitEnv(b *strings.Builder) {
	fmt.Fprintf(b, "## Git environment\n\nRun every Verify row in a shell started with the declared verifier Git environment "+
		"(the listed variables are removed, never set empty):\n\n"+
		"```sh\n%s\n```\n\n"+
		"Identity, credential helper and remote keys for this home live in the clone's own config "+
		"(`git config --worktree`), never through an include.path file. If an authority read still "+
		"reports could-not-check, report it as observed; never retry by stripping or rewriting Git "+
		"configuration.\n\n", deskkit.VerifierGitShell())
}

// writeReleaseClaim emits the dispatch-claim release command. The release names the CLAIM key
// — the one the acquire was taken under (translated from the plan item key when they differ)
// — or the agent would release a key nobody holds and the real claim would sit until its TTL.
// With no --claim-root the script sits in the agent's own worktree, so the stable
// repo-relative spelling is kept (it is also machine-independent, which keeps two dispatchers'
// prompts byte-identical). With --claim-root the worktree does NOT carry the script, so the
// resolved path is stated — a tool to invoke, not a place to work.
func writeReleaseClaim(b *strings.Builder, o dispatchOpts, plan dispatchPlan, repo string) {
	// The release hint was resolved once (validateCallerPreconditions) alongside the claim
	// tool itself: the repo-relative script path when the script sits in the agent's own
	// worktree, the resolved absolute path under --claim-root, or the bare goClaimBinary name
	// when the pure-Go fallback is in use (a tool on PATH, not a place in the tree).
	releaseTool := plan.claimReleaseHint
	if releaseTool == "" {
		releaseTool = claimScriptRel
	}
	role, _ := kitRole(o.kit)
	if plan.claimRepo != "" {
		repo = plan.claimRepo // the claim namespace, not the deliverable (#5999)
	}
	fmt.Fprintf(b, "```\n%s release %q --repo %s%s\n```\n", deskkit.ShellQuote(releaseTool), plan.claimKey, repo,
		claimCredArg(releaseTool, role, repo, agentLoop(role)))
}

// claimCredArg is the credential argument a PRINTED claim-tool command needs to run as
// printed. The pure-Go claim binary opens the forge-ref store only with a token: without
// --token-file (or a token in the environment) it exits 6, so a hint that omits it is a
// command that fails as written and reads like a guard refusal to an agent told to stop on
// one. The legacy script reads the ambient credential itself and takes no flag, so it gets
// none. role is the desk role whose credential the reader holds; "" (an unknown kit) falls
// back to the dispatcher's own.
//
// readerLoop is the $DESK_LOOP of the shell that will run the command. desktoken refuses a
// role that loop does not act as (#6069), and this command uses another role by design (a
// worker-desk window claims as the desk App; a verifier dispatched from the-desk releases as
// verifier). In that case the printed mint carries the audited --cross-role override, so the
// command still runs as printed. A verify-desk window claims a verifier dispatch as verifier
// (claimRoleForKit, #7815), so its own hints carry no override.
func claimCredArg(tool, role, repo, readerLoop string) string {
	if tool != goClaimBinary {
		return ""
	}
	if role == "" {
		role = deskkit.DispatcherRole
	}
	override := ""
	if reason := deskkit.CrossRoleReasonFor(readerLoop, claimHintVerb, role); reason != "" {
		override = fmt.Sprintf(" --cross-role %q", reason)
	}
	return fmt.Sprintf(` --token-file "$(desktoken --no-rotate %s --repo %s%s)"`, role, repo, override)
}

// claimHintVerb names the printed claim command in a cross-role override reason.
const claimHintVerb = "a deskdispatch claim command"

// dispatcherLoop is the loop of this dispatching window: the reader of every claim command
// deskdispatch prints for its own operator.
func dispatcherLoop() string { return os.Getenv("DESK_LOOP") }

// agentLoop is the loop a dispatched agent's shell runs under. A worker exports
// DESK_LOOP=worker-desk before any desk verb (the envelope says so). A review or verifier
// agent sets no loop and inherits the dispatching window's.
func agentLoop(role string) string {
	if role == "worker" {
		return "worker-desk"
	}
	return dispatcherLoop()
}

// issueNumFromItem extracts the GitHub issue number from an ISSUE-ONLY item key. The
// worker's dispatch key for issue-only work is `issue-<N>` (also carried in the
// repo-qualified plan-key form `<owner>/<name>:issue-<N>` and the claim-key form
// `<repo>--issue-<N>`); this reduces any of them to <N>. ok=false for a brief-based item —
// which carries a `Brief:` trailer, not an `Issue:` one — so the issue-shaped assignment
// lines are emitted for issue work only, mirroring briefIDFromItem's inverse case.
func issueNumFromItem(item string) (int, bool) {
	s := strings.TrimSpace(item)
	// Drop a `<owner>/<name>:` repo qualifier, then a `<repo>--` claim-key prefix, so the
	// tail is the bare item segment in every form deskdispatch is handed.
	if i := strings.LastIndex(s, ":"); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.LastIndex(s, "--"); i >= 0 {
		s = s[i+2:]
	}
	s = strings.Trim(s, "/")
	const pfx = "issue-"
	if !strings.HasPrefix(s, pfx) {
		return 0, false
	}
	n, err := strconv.Atoi(s[len(pfx):])
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// reviewHeadRefPrefix is the forge-specific server-side ref NAMESPACE under which a change's
// HEAD commit is advertised, so a reviewer can fetch the reviewed head: GitHub publishes it at
// refs/pull/<N>/head, GitLab at refs/merge-requests/<iid>/head (the MR's own pipeline.ref).
// The prefix follows the resolved forge because a GitHub `pull/<N>/head` fetch against a GitLab
// MR is the wrong coordinate — the reviewer cannot check out the head it was dispatched to
// verdict (#773). GitHub is the fallback shape: a review dispatch always resolves the forge
// pre-claim (an unresolvable one refuses the dispatch), so an empty kind here is only reachable
// on a code path that bypassed that resolution, where the historical GitHub shape is the safe
// default rather than an empty ref.
func reviewHeadRefPrefix(kind deskkit.ForgeKind) string {
	if kind == deskkit.ForgeGitLab {
		return "merge-requests"
	}
	return "pull"
}

// prRef names the PR under review for the assignment prose. --pr is optional on a review
// dispatch, so when it is absent the prose points at "the PR named in your dispatch" rather
// than printing a wrong number.
func prRef(pr int) string {
	if pr > 0 {
		return fmt.Sprintf("PR #%d", pr)
	}
	return "the PR named in your dispatch"
}

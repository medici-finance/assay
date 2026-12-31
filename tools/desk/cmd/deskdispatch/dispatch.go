package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/perfrec"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/packet"
)

const toolName = "deskdispatch"

// Step names — the verb's contract. A caller reads which step stopped the dispatch out of
// the failure line, so these strings are as load-bearing as the exit codes.
const (
	// stepAdmission is the reservation gate (example-stream/18). It is NOT a member of
	// dispatchSteps below — that slice is the always-run 7-step contract, and this gate runs
	// ONLY when ASSAY_REPAIR_ADMISSION=on, before the claim. Naming it here lets its OK/refusal
	// lines identify themselves exactly as the numbered steps do.
	stepAdmission      = "admission"
	stepClaimAcquire   = "claim-acquire"
	stepWorktreeCreate = "worktree-create"
	stepRosterRegister = "roster-register"
	stepDecisionGate   = "decision-gate"
	stepModelStamp     = "model-stamp"
	stepQueueLabel     = "queue-label"
	stepPromptEmit     = "prompt-emit"
)

// queueLabelAuthorizationNeeded is the review-lane entry signal: a change a reviewer has
// been dispatched onto is "waiting on the reviewer's work before it is ready for a human".
// deskflip removes it and applies `approval-needed` at the ready-flip (deskflip's
// labelBeforeFlip/labelAfterFlip). It is defined here as well as in deskflip because each
// verb owns the label at its own end of the lane; the two spellings must stay identical.
// queueLabelColorHex is the bare hex the label is CREATED with when the repo does not yet
// carry it — no leading `#` (each backend renders its own form), matching deskflip.
const (
	queueLabelAuthorizationNeeded = "authorization-needed"
	queueLabelColorHex            = "0e8a16"
)

// stampLabelColorHex / stampLabelDescription are the cosmetics a dispatched-* stamp label is
// CREATED with when the repo or project does not yet carry it. The NAME is the load-bearing
// part (deskkit.ModelStampLabels); these exist because a forge's label-create call needs a
// colour (GitLab requires one) and a reader deserves to be told what the label attests.
const (
	stampLabelColorHex    = "ededed"
	stampLabelDescription = "Dispatch attestation: the model/tier the dispatcher launched for this change, applied under the dispatcher's own identity"
)

// dispatchSteps is the ordered step list, pinned by a test so a step cannot be silently
// dropped or reordered. The order is the safety property: the CLAIM is first, before any
// worktree exists and before any prompt is emitted, because everything after it is work
// that a second dispatcher must not also be doing.
var dispatchSteps = []string{
	stepClaimAcquire,
	stepWorktreeCreate,
	stepRosterRegister,
	stepDecisionGate,
	stepModelStamp,
	stepQueueLabel,
	stepPromptEmit,
}

// claimScriptRel / decisionScriptRel are the consumer scripts this verb wraps. They are
// named by path and invoked; their content is never carried here. See main.go's
// "WRAP, NEVER RE-IMPLEMENT".
//
// WHERE THEY RESOLVE. Both are resolved under --claim-root when it is given, else under
// --root. The scripts were centralized out of the consumer repos when tools/desk was
// relocated, so the checkout that carries the TOOLS is no longer always the checkout the
// item belongs to. The claim itself does not move with the script: it is a ref in the
// TARGET repo (--repo), created via the forge API by the script from wherever the script
// sits — so decoupling the script's location from the worktree source changes which FILE
// runs and nothing about where the claim durably lands.
const (
	claimScriptRel    = "tools/dispatch-claim.sh"
	decisionScriptRel = "tools/decision-issue.sh"
)

// goClaimBinary is the pure-Go port of the claim script (cmd/deskclaim-ref). It is the
// PREFERRED claim tool: whenever it resolves on PATH (by bare name, the way deskwt/deskroster
// are), this verb invokes it and hands it the dispatching role's token as `--token-file`;
// the legacy tools/dispatch-claim.sh is the fallback for a tree that predates the binary,
// and it receives the same token as GH_TOKEN in its environment. A green-field adopter —
// including a native-Windows one, where a shebang `.sh` will not run under CreateProcess —
// therefore dispatches with NO consumer script on disk and NO tribal --claim-root. It speaks
// the SAME wire protocol as the script (the refs/dispatch/<id> claim namespace, the same
// holder encoding, the same 0/5/6 exit codes), so which one runs never changes where the
// claim lands or whether two dispatchers collide. Issues 708 and 1151.
const goClaimBinary = "deskclaim-ref"

// goDecisionBinary is the pure-Go port of the decision helper's `ensure` verb
// (cmd/deskdecision), installed with desk-tools. It is resolved the claim tool's way: on PATH
// FIRST, then tools/decision-issue.sh under the resolved root, then a refusal naming both — so a
// repo that carries no decision script still gates its human-gated items (issue 6131). It speaks
// the script's protocol (argument contract, exit codes, issue title and body, the
// `decision-gate:` and legacy `needs-decision:` markers, a read-only `decision-issue:`
// frontmatter field), so a brief filed by either is found by the other. Unlike the script it
// reads no credential from its environment: it resolves the dispatching role's own credential
// through the deskkit forge resolver (GitHub or GitLab), named by `--as`.
const goDecisionBinary = "deskdecision"

// itemKeyRe bounds what may be passed to a shell script as a claim key. The key goes into
// an argv slice, never a shell string, so this is defence in depth rather than the only
// guard — but a key carrying a path segment or a leading dash is a key that would be read
// as a flag, or would escape the ref namespace it is supposed to name.
var itemKeyRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)

// worktreeNameMax is the longest worktree name deskdispatch derives. Every name builder
// (sessionScopedName, freshReviewName) bounds against this one constant, and the grammar
// below is built from it, so the bound and the check cannot drift apart.
const worktreeNameMax = 64

// worktreeNameRe bounds the worktree name derived from the item key.
var worktreeNameRe = regexp.MustCompile(fmt.Sprintf(`^[A-Za-z0-9][A-Za-z0-9._-]{0,%d}$`, worktreeNameMax-1))

// branchNameRe MIRRORS the worktree verb's own --branch constraint. That verb remains the
// authority; this copy exists only so a branch name it would reject is refused BEFORE the
// durable claim is taken rather than after. It is deliberately no LOOSER than the original
// — a pre-check that accepted more than the real one would hand the rejection back to the
// expensive path it exists to protect.
var branchNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)

type dispatchOpts struct {
	performanceWorkExplicit bool
	measurement             *perfrec.Session
	performance             perfrec.Context
	observation             string
	stampReceipt            string
	stampOnly               bool
	// attestWorker is --attest-worker: a fresh worker dispatch gets a pre-work attestation record
	// (workerattestation.go) stamped and read back before its prompt is emitted.
	attestWorker bool
	// attestation is --stamp-only's --attestation: the worker attestation record the change's
	// stamp must agree with (also read from the change's Worker-Attestation: line).
	attestation int
	item        string
	tier        string
	kit         string
	repo        string
	root        string
	claimRoot   string
	model       string
	branch      string
	brief       string
	gateHuman   bool
	pr          int
	promptFile  string
	quiet       bool
	dryRun      bool

	// npmPackage, npmCache and npmBuild are --stage-npm's --package, --cache and
	// --build: the admitted npm staging step of a verifier run (#7572).
	npmPackage string
	npmCache   string
	npmBuild   bool
	// checks is what --run-checks takes besides the admission.
	checks checkRun
	// signal is --signal-gate's input (cli.go executeSignalGate).
	signal signalGateOpts
	// itemAlias is the `<alias>:` prefix split off the item key (deliverable.go) — the alias the
	// brief is TRACKED under. item carries the key WITHOUT it, so every derivation below (claim
	// key, branch, worktree name) sees the ordinary grammar.
	itemAlias string
	// rework marks a dispatch of a row awaiting implementer REWORK (implemented, last verdict FAIL).
	// When the brief's PR is already MERGED the dispatch becomes a FOLLOW-UP on a new branch
	// rather than a phantom refusal or a resume (phantom.go).
	rework bool
	// crossRepo is --cross-repo (medici-finance/assay#2748): the brief is homed in the tracking
	// repo its item-key prefix or brief-v2 id names, and its deliverable PR opens in --repo. Without
	// it, a --repo that differs from the resolved repo stays the HARD FAIL (deliverable.go).
	crossRepo bool
	// targetChange and targetHead are --target-change / --target-head (#7623): a verifier
	// run admitted at an UNMERGED change head instead of merged main. Both or neither;
	// verifier kit only; admission rules live in deskkit.AdmitVerifierHead.
	targetChange int
	targetHead   string
	// contextSnapshot and contextReceipt are flags of the last release; giving one is refused.
	contextSnapshot, contextReceipt string
	openShellProof, openShellBundle string
	openShellRequested              bool
	// briefShown is how the prompt spells the specification: the caller's own spelling when the file
	// sits under --root, else its absolute path (resolveBrief). brief itself is the resolved absolute
	// path every reader uses.
	briefShown string
	// worktree is an operator-STATED home for the agent, accepted ONLY with --dry-run.
	// A real dispatch names the path deskwt printed and nothing else — this flag never
	// reaches one. See validateOperatorWorktree for the fail-closed checks it must pass.
	worktree string
	// run carries what the dispatch minted back to cmdDispatch's audit line. A POINTER, because
	// dispatch() works on copies of the options (resolveBrief returns a new value) and the audit
	// line is written from the caller's copy. nil on paths that mint nothing (--stamp-only).
	reviewRun string // embedded by the Go claim tool at review acquisition
	run       *dispatchRun
}

// dispatchRun is the per-run state a dispatch hands back to its own audit line.
type dispatchRun struct {
	// dispatchRef is the dispatch_ref minted after claim-acquire, or ""
	// when none was minted (a dry run, a dispatch that stopped before the claim, a failed mint).
	dispatchRef       string
	reviewHomeStamped bool
}

// dispatchClock and dispatchEntropy are the production clock and secure entropy source the
// dispatch_ref is minted from. They are copied onto the dispatch plan (plan.now, plan.entropy)
// before the claim, so a test fixes both by replacing these package seams.
var (
	dispatchClock             = func() time.Time { return time.Now().UTC() }
	dispatchEntropy io.Reader = rand.Reader
)

// executeDispatch receives only parsed, typed options. Domain admission and rollback
// remain in dispatch, exactly as for direct callers.
func executeDispatch(o dispatchOpts, override string) error {
	if strings.TrimSpace(override) != "" {
		if err := deskkit.ValidateScanOverride(override); err != nil {
			return err
		}
	}
	deskkit.SetOutboundContext(deskkit.OutboundContext{Tool: toolName, Verb: "dispatch", OverrideReason: override})
	o.itemAlias, o.item = splitItemAlias(o.item)
	o.run = &dispatchRun{}
	err := dispatch(o)
	audit(o, err)
	return err
}

func dispatch(o dispatchOpts) error {
	// A window holding a role-secret path never dispatches a review kit or an item with no
	// forge item behind it; refused before any other check or child process (rolesecret.go).
	if err := roleSecretPrecheck(o); err != nil {
		return err
	}
	if err := storageAdmission(o.dryRun, o.root); err != nil {
		return err
	}
	// Resolve the caller's specification before comparing it with the key's record.
	o, err := resolveBrief(o)
	if err != nil {
		return err
	}
	// EVERY caller-controlled precondition is checked HERE, before the claim. See
	// validateCallerPreconditions for why that placement is a correctness property and not
	// a tidiness preference.
	plan, err := validateCallerPreconditions(o)
	if err != nil {
		return err
	}
	// The role-secret trust boundary: in a holding window, an untrusted item or a --pr item whose
	// head commits are not all attributed to roster logins is refused here, before the claim
	// (rolesecret.go).
	admittedHead, err := roleSecretAdmission(o, plan.repo)
	if err != nil {
		return err
	}
	// PICKUP — before the claim (pickup.go): a context receipt that must be reconciled or
	// cannot be confirmed holds here, before any child process; then every consumer receipt
	// that admits this brief is derived again against main, and a stale or wrong-consumer
	// one holds here too, never after a launch.
	if plan.receipts, err = pickupAdmit(o, plan.sourceOpts(o)); err != nil {
		return err
	}
	for _, r := range plan.receipts {
		o.say("%s", receiptSummary(r))
	}
	if err := resolveResume(o, &plan); err != nil {
		return err
	}
	if err := roleSecretPinHead(admittedHead, plan); err != nil {
		return err
	}
	if err := orderAdmit(o, plan); err != nil {
		return err
	}
	repo, branch, wtName := plan.repo, plan.branch, plan.wtName
	plan.now, plan.entropy = dispatchClock, dispatchEntropy
	role := "implement"
	switch o.kit {
	case "review":
		role = "review"
	case "verifier":
		role = "verify"
	}
	// Work is selected explicitly per dispatch; never inherit a standing desk subject.
	var work []perfrec.WorkRef
	if o.performanceWorkExplicit {
		work = o.performance.Data().Work
	}
	plan.childPerformance = perfrec.ChildContext(o.performance, role, work, nil)

	if o.dryRun {
		wtBanner := ""
		if plan.home != "" {
			// The banner records that the path was CHECKED, not predicted — a transcript reader
			// can tell an operator-supplied verified home from the placeholder the verb renders
			// when it does not know where the worktree will land.
			wtBanner = fmt.Sprintf(" worktree=%s (operator-supplied, verified)", plan.home)
		}
		shownBranch := branch
		if plan.detached {
			shownBranch = fmt.Sprintf("(detached off %s — %s touches no branch)", detachedBaseLabel(o), o.kit)
		}
		claimBanner := ""
		if ns := plan.claimNamespace(); ns != repo {
			claimBanner = " claim-repo=" + ns
		}
		fmt.Printf("deskdispatch: PLAN (dry run — nothing touched) item=%s repo=%s%s tier=%s kit=%s branch=%s%s\n",
			o.item, repo, claimBanner, o.tier, o.kit, shownBranch, wtBanner)
		for i, s := range dispatchSteps {
			fmt.Printf("  %d %s\n", i+1, s)
		}
		// Step 2 records the run key worktree-locally on a real dispatch; name it here so an
		// operator can see which STOP.run.<key> would stop this run before launching it.
		fmt.Printf("  run key (recorded at step %s as assay.runKey): %s\n", stepWorktreeCreate, plan.claimKey)
		if plan.gateHuman {
			fmt.Printf("  %s: would ensure the decision issue in %s (the repo that tracks the brief); not run in a "+
				"dry run\n", stepDecisionGate, plan.decision.repo)
		}
		if o.rework {
			// The phantom check is a forge read and a dry run makes none, so it cannot say whether this
			// rework row's PR is merged. State that, rather than let the branch above read as final.
			fmt.Printf("  --rework: the phantom check is NOT run in a dry run; if %s's PR is MERGED the real "+
				"dispatch moves to a FOLLOW-UP branch %s-followup-<N> instead of the branch shown above\n",
				briefIDFromItem(o.item), "feat/"+sanitizeSegment(o.item))
		}
		if o.attestWorker {
			fmt.Printf("  --attest-worker: step %s would create a %s<run> record in %s, stamp it %s, close it and "+
				"read it back before the prompt; nothing is written in a dry run\n",
				stepModelStamp, deskkit.WorkerAttestationTitle, repo, "authored-model:"+o.model+" + authored-tier:"+o.tier)
		}
		if line, herr := deskkit.HookDryRunLine(deskkit.HookBeforeRun); herr != nil {
			return herr
		} else {
			fmt.Println("  " + line)
		}
		if o.kit == "verifier" {
			// Resolved and checked, never created: a dry run touches nothing. A refusal here is
			// the same refusal the real dispatch would give.
			dir, oerr := outcomeDirFor(o, plan, plan.home)
			if oerr != nil {
				return oerr
			}
			plan.outcomePath = dir
			// The snapshot retention, listed and never applied: a dry run removes nothing.
			reportVerifySnaps(plan.claimKey, true)
		}
		scratch, serr := deskkit.ClaimScratchDir(plan.claimKey)
		if serr != nil {
			return serr
		}
		plan.scratchPath = scratch
		prompt, perr := assemblePrompt(o, plan, plan.home)
		if perr != nil {
			return perr
		}
		return emitPrompt(o, prompt)
	}

	// PHANTOM CHECK — before the claim (phantom.go). A fresh worker dispatch whose brief already
	// has an OPEN or MERGED PR is refused here, keyed on that PR's `Brief:` trailer rather than a
	// derived branch name, so the branch-naming mismatch that let phantom rows through is closed. It
	// wedges nothing (no claim yet) and is a no-op for a review/verifier dispatch or a --pr resume.
	// A --rework dispatch whose brief already has a MERGED PR, and a fresh dispatch whose only merged
	// PRs are declared `covers: partial` deliveries (#8364), come back as a FOLLOW-UP: the plan's
	// branch is moved off the merged branch's name here, still pre-claim, so the worktree, the claim
	// and the prompt all see the follow-up branch. With no --brief it reads the brief the item key
	// names (plan.sourceOpts), so the `delivery:` set-aside (#6751) holds on the key-only path too.
	followUp, err := phantomCheckFor(plan.sourceOpts(o), repo, plan.dl)
	if err != nil {
		return err
	}
	// The sibling-merge seam (phantom.go, siblingPhantomsFn): nil until the stream's `phantoms` verb
	// ships. When wired, a CROSS-REPO fresh dispatch also asks whether the TRACKING repo's home row
	// already has a merged sibling change, and a hit is refused like any other phantom — pre-claim.
	if siblingPhantomsFn != nil && o.kit == "worker" && o.pr == 0 && plan.dl.crossRepo(o.root) {
		if id := briefIDFromItem(o.item); id != "" {
			hit, serr := siblingPhantomsFn(plan.dl.trackingRoot, id)
			if serr != nil {
				return deskkit.Unverifiable(fmt.Sprintf(
					"step %s: the sibling-merge check for %s could not run (%v) — could-not-check is not clear; "+
						"nothing was claimed.", stepClaimAcquire, id, serr), serr)
			}
			if hit != "" {
				return deskkit.Refused(fmt.Sprintf(
					"step %s: %s's home row already has a merged sibling change (%s) — reconcile the tracking row; "+
						"do not fresh-dispatch over it.", stepClaimAcquire, id, hit))
			}
		}
	}
	if followUp.pr > 0 {
		if err := plan.applyFollowUp(o, followUp); err != nil {
			return err
		}
		branch = plan.branch
		if followUp.partial {
			o.say("%s FOLLOW-UP: %s has a merged partial delivery %s#%d; this dispatch continues it on a NEW branch %s",
				stepClaimAcquire, briefIDFromItem(o.item), repo, followUp.pr, branch)
		} else {
			o.say("%s FOLLOW-UP: %s was delivered by merged %s#%d; this rework dispatches on a NEW branch %s",
				stepClaimAcquire, briefIDFromItem(o.item), repo, followUp.pr, branch)
		}
	}

	// DECISION HOLD — before the claim (briefadmission.go). A fresh worker dispatch of a
	// human-gated brief whose decision issue is open and unruled is held here, so no claim
	// cycle or worker slot is spent discovering the open decision after pickup.
	if err := briefDecisionHold(plan.gateOpts(o), plan, repo); err != nil {
		return err
	}

	// Advisory write-scope overlap echo, BEFORE the claim — a coordination hint
	// the operator sees, then the dispatch PROCEEDS. It never blocks, never gates the claim,
	// and carries no exit code: a foreseeable merge collision on a shared file is surfaced now
	// rather than at merge, and proceeding over it is correct when the overlap is intended.
	echoWriteOverlap(os.Stderr, o)

	// The review round (#2444), BEFORE the claim: the pre-dispatch gate may HOLD the head
	// (a refusal — nothing has been claimed or written), and otherwise the lane's scope and
	// round number are read for the assignment. A read that fails never holds: it yields a
	// full pass with the round not determined (reviewroundread.go).
	if reviewKit(o.kit) && o.pr > 0 {
		ctx, cerr := newPreparedReview(o, repo)
		if cerr != nil {
			return cerr
		}
		plan.reviewContext = ctx
		if ctx != nil {
			defer func() { ctx.cancel() }()
		}
		round, herr := prepareReviewRound(o, plan, repo)
		if herr != nil {
			return herr
		}
		plan.round = round
	}

	// 1 — the durable claim, FIRST. Everything after this is work a second dispatcher
	// must not also be doing. The claim child is handed the DISPATCHING role's credential
	// before it runs (resolveClaimAuth): the claim is a forge write, and the stamp step's mint
	// comes four steps too late to serve it — so the claim step mints on demand, from the
	// same seam, and fails closed on the same refusal. Issue 1151. The same resolution also
	// carries the credential the decision-gate script (step 4) runs under, so it too is taken
	// HERE, before anything durable, rather than at step 4 with the claim already held — issue
	// 1146.
	//
	// The credential is minted ONLY when the resolved claim store needs one:
	// the forge-ref store writes refs on the forge; a store that writes none is handed none.
	// (Every store this build can resolve to is the forge-ref store, so every dispatch still
	// mints here exactly as before; the decision gate below reads the same resolution.)
	claimRepo := plan.claimNamespace()
	var auth claimAuth
	if plan.claimStore.NeedsForgeCredential {
		var aerr error
		claimKind := plan.forgeKind
		if plan.claimForgeKind != "" {
			claimKind = plan.claimForgeKind
		}
		auth, aerr = resolveClaimAuth(o, claimRepo, claimKind, plan.claimToolIsScript)
		if aerr != nil {
			return aerr
		}
	}

	// A review checkout and its claim share this per-run identity. Reusing the
	// desk session and claim key for a later review must not reuse its lease.
	var dispatchRef string
	if reviewKit(o.kit) {
		dispatchRef = mintDispatchRef(plan)
		o.reviewRun = dispatchRef
	}
	// ADMISSION (example-stream/18) then the durable item claim, as one sequence: see admitAndClaim.
	if err := admitAndClaim(o, plan, claimRepo, auth, func() error {
		return stepClaim(o, claimRepo, plan.claimTool, plan.claimToolIsScript, auth, plan.claimKey)
	}); err != nil {
		return err
	}
	o.say("%s OK: %s claimed in %s (claim key %s) via %s, store %s, authenticated by %s",
		stepClaimAcquire, o.item, claimRepo, plan.claimKey, plan.claimTool, plan.claimStore.Label(), auth.source)
	// From here every abort returns through held.settle, which releases the claim (#2355).
	held := &heldClaim{o: o, tool: plan.claimTool, key: plan.claimKey, repo: claimRepo, auth: auth}
	graph, gaErr := admitGraph(o, held)
	if gaErr != nil {
		return held.settle(gaErr)
	}

	// dispatch_ref: the per-RUN key, minted right after the claim stands —
	// the claim key alone names the ITEM, which every re-dispatch, re-review and stale reclaim
	// reuses. A mint failure (the secure source failing) is a WARNING: the dispatch proceeds with
	// no ref and never falls back to a weaker source.
	if !reviewKit(o.kit) {
		dispatchRef = mintDispatchRef(plan)
	}
	if o.run != nil {
		o.run.dispatchRef = dispatchRef
	}

	// 2 — the agent's worktree, in the ITEM's repo. deskwt owns the safety here (a
	// sanctioned path prefix, an unambiguous base, no clobber of an existing target), so
	// this step delegates rather than re-deriving any of it — INCLUDING where the
	// worktree lands: the path the prompt names is the one deskwt printed, never one this
	// verb predicted.
	// Fresh and read-only allocations use mainlineRef. Worker resumes require the
	// source branch and immutable head verified before the claim (resolveResume).
	// The single allocation boundary refuses a resume lacking that proof.
	//
	// --role names the DISPATCHED agent's role (plan.identityRole, resolved pre-claim), so
	// deskwt stamps that role's commit identity AND replaces the transport the worktree would
	// inherit from the shared checkout — an SSH origin, an operator's pushurl sentinel — with
	// that role App's own worktree-scoped https transport and credential helper, refusing when
	// git does not then resolve exactly that (#861). Without it the worktree fetched with the
	// operator's SSH key and pushed to wherever the shared config pointed.
	wt := createDispatchWorktree(o, plan)
	if wt.err != nil {
		// The durable claim was placed one step ago and this dispatch is now aborting, so
		// RELEASE it — exactly as the before_run failure path below does — rather than leave it
		// orphaned. An orphaned claim WEDGES the item: every later attempt, including the
		// operator's corrected re-run a second later, is told "already claimed by a LIVE holder",
		// and a human has to hand-delete the ref. A worktree-create abort that placed a claim and
		// never released it is the field defect this line closes.
		released := held.release()
		// deskwt's OWN message is forwarded whole (SaidAll: preamble stripped, SCRUBBED —
		// see runtool.go), because it is the line that names the cause (which branch, which
		// worktree holds it, what to do). Not toolMessage(wt.stderr): that strips only the
		// `assay-config:` preamble and never scrubs, and this message reaches the operator
		// verbatim via FailVerbatim on every DESK_TRACE setting, on or off. The wrapper no
		// longer guesses that a retained reviewer tree caused this failure: each
		// review pass gets a fresh detached home, so earlier evidence stays intact.
		said := wt.run.SaidAll()
		msg := fmt.Sprintf(
			"step %s: `deskwt add %s` failed in %s. The claim was %s. %s deskwt said:\n%s",
			stepWorktreeCreate, wtName, o.root, released, worktreeCreateHint(o.kit, branch, said), said)
		// deskwt's exit code passes THROUGH: a refusal (5) is a decision it made — the branch
		// is held by a live worktree, or carries unpushed work — and flattening a decision
		// into "could not be established" tells the operator to retry something that will
		// never succeed on its own.
		// FailVerbatim, not Fail: the message above already carries deskwt's words in full,
		// so it is kept exactly as composed and only the out-of-band detail DESK_TRACE prints
		// (the `deskwt add` argv as executed, deskwt's exit status, its stderr whole) is
		// attached. The verdict is unchanged either way.
		if exitCodeOf(wt.err) == deskkit.ExitRefused {
			return held.settle(wt.run.FailVerbatim(deskkit.ExitRefused, msg))
		}
		return held.settle(wt.run.FailVerbatim(deskkit.ExitUnverifiable, msg))
	}
	home := firstLine(wt.stdout)
	_, receipt, _ := strings.Cut(strings.TrimSpace(wt.stdout), "\n")
	handoff := workerResume(o) && strings.TrimSpace(receipt) == deskkit.BriefHandoffReceipt
	if handoff && dispatchRef == "" {
		return held.settle(deskkit.Unverifiable("brief handoff requires a new dispatch receipt; the original home is retained", nil))
	}
	// Absoluteness is tested with homeIsAbsolute (filepath.IsAbs under the host-OS seam), not a
	// literal leading-slash prefix: deskwt is Windows-aware and on native Windows deliberately picks
	// the sanctioned <repo-root>/.claude/worktrees/ prefix, whose home is a drive-rooted `C:\...`
	// that never starts with `/`. A POSIX-only `HasPrefix(home, "/")` here rejected that legitimate
	// home and made dispatch impossible on Windows (#757), the consumer half of the #727/#732 family.
	// This step delegates path SAFETY to deskwt (the sanctioned-prefix guard, comment above) and only
	// asserts the home is absolute — the same portable test brief.go uses — so producer and consumer
	// judge "absolute" the same way per OS and cannot disagree again.
	if home == "" || home == "(no output)" || !homeIsAbsolute(home) {
		// This abort is AFTER the durable claim was placed one step ago, so RELEASE it — exactly as
		// the deskwt-add-failed branch above does — rather than leave a phantom HELD claim that wedges
		// the item (every corrected re-run told "already claimed by a LIVE holder" until a human
		// hand-deletes the ref). A refused dispatch must not be a queue suppressor.
		released := held.release()
		return held.settle(deskkit.Unverifiable(fmt.Sprintf(
			"step %s: `deskwt add %s` exited 0 but named no absolute worktree path (%q). The agent's home "+
				"is the isolation floor every other clause rests on, so a home this verb cannot state is a "+
				"dispatch it must not make. The claim was %s.", stepWorktreeCreate, wtName, wt.stdout, released), nil))
	}
	// From here an abort also removes the home this run created (abortHome), so a refused
	// dispatch leaves no full checkout behind. A resumed worker's adopted home is never this
	// run's to discard. A verifier's is until its attestation, which names it (step 5).
	if !workerResume(o) {
		held.home = home
	}
	// IDENTITY, worktree-scoped (#1490). The dispatched agent's worktree must commit under its
	// OWN role's App identity, not the identity the shared checkout carries — otherwise a
	// verifier dispatched from a desk checkout reports the desk App as its runner and statusgen
	// stamps that wrong identity into every Evidence witness Runner cell. `deskwt add` has
	// already CLEARED the inherited identity worktree-scoped (its no-role floor is FATAL there),
	// so the worktree is FAIL-CLOSED — a commit refuses "Author identity unknown" — until this
	// stamps the right one. That floor is why this stamp is best-effort, the SAME class as the
	// run-key layer below: if the stamp cannot run, the worst outcome is a fail-closed worktree
	// whose first commit refuses loudly, NEVER one that silently inherits and misattributes. A
	// failure is REPORTED, never silent, and the identity is printed on the OK line only when it
	// was actually stamped, so the transcript never claims an identity the worktree lacks.
	idStamped := false
	if ext := runCmd(home, "git", "config", "extensions.worktreeConfig", "true"); ext.err == nil {
		nm := runCmd(home, "git", "config", "--worktree", "user.name", plan.identityName)
		em := runCmd(home, "git", "config", "--worktree", "user.email", plan.identityEmail)
		idStamped = nm.err == nil && em.err == nil
		if !idStamped {
			said := nm.run.Said()
			if nm.err == nil {
				said = em.run.Said()
			}
			o.say("%s WARNING: could not stamp the agent's %s-role commit identity in %s (%s) — the worktree "+
				"stays identity-CLEARED by deskwt add (fail-closed); a commit there refuses until an identity is set",
				stepWorktreeCreate, plan.identityRole, home, said)
		}
	} else {
		o.say("%s WARNING: could not enable extensions.worktreeConfig in %s (%s), so the agent's %s-role commit "+
			"identity was not stamped; the worktree stays identity-CLEARED (fail-closed) until one is set",
			stepWorktreeCreate, home, ext.run.Said(), plan.identityRole)
	}
	idSuffix := ""
	if idStamped {
		idSuffix = " identity=" + deskkit.RoleIdentityLabel(plan.identityRole)
	}
	if plan.detached {
		o.say("%s OK: %s detached off %s (%s: no branch)%s", stepWorktreeCreate, home, detachedBaseLabel(o), o.kit, idSuffix)
	} else {
		o.say("%s OK: %s on %s%s", stepWorktreeCreate, home, branch, idSuffix)
	}

	// Record the run key worktree-locally (assay.runKey) so the per-run stop layer
	// (deskkit.Guard's STOP.run.<key> check) resolves it from cwd with
	// NO agent cooperation: every desk verb the worker runs next reads the key from its own
	// worktree and refuses if that run has been stopped. extensions.worktreeConfig is already
	// on from the identity stamp above (a benign, idempotent repo setting). This is Layer A of
	// the two-layer stop; a failure here degrades to Layer B (the desk window's cadence sweep)
	// and is REPORTED, never silent — but it never fails the dispatch, which is already claimed,
	// homed and identity-stamped.
	if !handoff {
		if ext := runCmd(home, "git", "config", "extensions.worktreeConfig", "true"); ext.err == nil {
			// Where the claim was taken, recorded BEFORE the key so a key never exists without
			// its namespace unless the write failed (deskwt holds a key with no recorded namespace:
			// "absent from this repo's claim listing" proves a release only for the repo and
			// store the claim was taken in). A cross-repository verifier claims in the TRACKING
			// repo while its home is cut from the deliverable checkout.
			recordClaimNamespace(o, home, plan)
			if rk := runCmd(home, "git", "config", "--worktree", "assay.runKey", plan.claimKey); rk.err == nil {
				o.say("%s OK: recorded run key %s (assay.runKey) in %s", stepWorktreeCreate, plan.claimKey, home)
			} else {
				o.say("%s WARNING: could not record assay.runKey=%s in %s (%s) — the per-run stop's "+
					"cooperative layer is off for this run; the desk-window sweep still covers it",
					stepWorktreeCreate, plan.claimKey, home, rk.run.Said())
			}
		} else {
			o.say("%s WARNING: could not enable extensions.worktreeConfig in %s (%s) — the per-run "+
				"stop's cooperative layer is off for this run; the desk-window sweep still covers it",
				stepWorktreeCreate, home, ext.run.Said())
		}
		recordDispatchRefInWorktree(o, home, dispatchRef)

	}

	// The run's own scratch folder (#9799). Every worker of this session inherits one TMPDIR,
	// so without it two runs write the same names in the same place. No folder, no prompt: a
	// run told nothing falls back to the shared one.
	scratch, scratchErr := deskkit.MakeClaimScratchDir(plan.claimKey)
	if scratchErr != nil {
		released := held.release()
		return held.settle(deskkit.Unverifiable(fmt.Sprintf(
			"step %s: could not create this run's scratch folder, so no prompt is emitted. The claim was %s. %v",
			stepWorktreeCreate, released, scratchErr), scratchErr))
	}
	plan.scratchPath = scratch
	o.say("%s OK: scratch folder %s", stepWorktreeCreate, scratch)

	// before_run — runs after the worktree is prepared and BEFORE the prompt is emitted (the
	// agent's "run"). FATAL failure class: a failure ABORTS the attempt — no prompt is
	// emitted — and, because this is the one lifecycle point AFTER the durable claim, the
	// claim is RELEASED so a corrected re-run is not wedged behind a dispatcher that never
	// dispatched. The hook is the checked form of the KUBECONFIG=/dev/null envelope every
	// agent is otherwise asked to remember.
	if _, herr := runLifecycleHook(deskkit.HookBeforeRun, deskkit.HookEnv{
		RunKey: plan.claimKey, Worktree: home, Repo: repo, Role: o.kit,
	}); herr != nil {
		released := held.release()
		return held.settle(deskkit.Unverifiable(fmt.Sprintf(
			"step before_run: the before_run hook failed, so no prompt is emitted. The claim was %s. Hook: %v",
			released, herr), herr))
	}

	// The read-ahead packet (packet.go) and the prompt, assembled BEFORE the side-effecting
	// steps below for every kit but the verifier, so an assembly failure leaves no roster,
	// stamp, dispatch record or queue label behind. The verifier's packet and prompt read
	// the attested tracking tree, so they are assembled after its attestation instead.
	var prompt string
	var perr error
	if o.kit != "verifier" {
		plan.packetPath = buildPacketFn(o, plan, repo, home)
		if plan.reviewContext != nil && !plan.reviewContext.checked {
			if err := plan.reviewContext.recheck(); err != nil {
				why := "review preparation could not be rechecked"
				if errors.Is(err, errPreparedInputsChanged) {
					why = "review preparation changed before dispatch"
				}
				return held.settle(deskkit.Unverifiable(why, err))
			}
		}
		plan.performancePath = writePerformanceHandoff(plan.childPerformance)
		if prompt, perr = assemblePrompt(o, plan, home); perr != nil {
			return held.settle(perr)
		}
	}

	// 3 — roster registration.
	o.say("%s %s", stepRosterRegister, stepRoster(o, repo))

	// 4 — the human-decision gate. The effective gate (flag OR brief metadata) was decided
	// pre-claim and is carried on the plan.
	// The script child runs under the credential the claim step resolved (auth.scriptEnv), never
	// the ambient login — issue 1146.
	// It ensures the issue in the brief's TRACKING repo (plan.decision), not the deliverable repo
	// the claim was taken in — #5525.
	gate, gerr := stepDecision(plan.gateOpts(o), plan.gateHuman, plan.decision, plan.decisionTool, plan.ruling, auth)
	if gerr != nil {
		return held.settle(gerr)
	}
	if !plan.gateHuman && plan.keyBrief != "" {
		gate += fmt.Sprintf(" (read %s, named by the item key: it does not gate on a human)", plan.keyBriefShown)
	}
	o.say("%s %s", stepDecisionGate, gate)

	// 5 — the dispatcher's model attestation.
	var stamp string
	var serr error
	switch {
	case o.kit == "verifier":
		held.home = "" // from here on a record may name this home, so no later abort removes it
		stamp, serr = attestVerifierDispatchFn(o, repo, home)
	case o.attestWorker:
		// The worker pre-work attestation (#3056). A failure at create, stamp, close or readback
		// emits NO prompt and releases the claim; the worktree is kept, and an abandoned record
		// stays open, which never binds a change and is never listed as work.
		receipt, aerr := attestWorkerDispatchFn(o, plan, repo, home)
		if aerr != nil {
			held.home = "" // the attestation record names this home: keep it for recovery
			released := held.release()
			return held.settle(deskkit.Unverifiable(fmt.Sprintf("step %s: worker pre-work attestation failed; NO prompt emitted. "+
				"The claim was %s; the worktree %s is kept. Re-dispatch for a new run after investigating: %v",
				stepModelStamp, released, home, aerr), aerr))
		}
		plan.workerAttestation = &receipt
		stamp = workerStampLine(o, repo, receipt)
		// The prompt was assembled before the record existed; re-assemble it so the worker is
		// handed this run's exact binding line.
		if prompt, perr = assemblePrompt(o, plan, home); perr != nil {
			return held.settle(perr)
		}
	default:
		stamp, serr = stepStamp(o, repo)
	}
	if serr != nil {
		if o.kit == "verifier" {
			released := held.release()
			return held.settle(deskkit.Unverifiable(fmt.Sprintf("verifier attestation failed; NO prompt emitted. Claim %s; retained worktree %s for recovery (deskdispatch --attest-verifier --root <home>). Reacquire the original claim before launching a recovered run: %v", released, home, serr), serr))
		}
		return held.settle(serr)
	}
	o.say("%s %s", stepModelStamp, stamp)
	if handoff {
		// Preserve the previous key until all fallible preparation has finished.
		// Write the run record before exposing its PR key to the resumed worker.
		rec := buildDispatchRecord(o, plan, dispatchRef, stamp)
		if err := appendDispatchRecord(&rec); err != nil {
			return held.settle(deskkit.Unverifiable("could not record the brief-to-PR dispatch; original checkout retained", err))
		}
		if r := runCmd(home, "git", "config", "--worktree", "assay.runKey", plan.claimKey); r.err != nil {
			return held.settle(deskkit.Unverifiable("could not record the PR run key; retry the PR dispatch", r.err))
		}
		if r := runCmd(home, "git", "config", "--worktree", "assay.dispatchRef", dispatchRef); r.err != nil {
			return held.settle(deskkit.Unverifiable("could not record the PR dispatch receipt; retry the PR dispatch", r.err))
		}
	} else {
		writeDispatchRecord(o, plan, dispatchRef, stamp)
	}

	// 6 — the review-lane queue label. When a reviewer is dispatched onto a known change,
	// apply `authorization-needed` forge-neutrally (the resolved forge's idempotent label
	// ensure+apply, under the reviewer role's own credential — a GitHub App token or a GitLab
	// PAT, never the deskpost verdict-write path), so a GitLab adopter's MR carries the same
	// queue signal a GitHub PR does (#795 §4). NON-FATAL: a label the forge would not accept
	// or a credential gap is a provisioning issue to file, never a reason to fail a dispatch
	// whose claim and worktree already stand — mirroring stepRoster and deskflip's
	// ensureLabelSwap.
	o.say("%s %s", stepQueueLabel, stepQueueLabelApply(o, repo))

	if o.kit == "verifier" {
		// Cross-repository prompts and packets read the SAME isolated tracking tree
		// bound by the completed attestation, never the dispatcher's shared checkout.
		if plan.dl.crossRepo(o.root) {
			br, brief, rev, err := deskkit.VerifierBriefLocation(home, plan.outcomeTarget.Repo.Slug())
			if err != nil {
				return held.settle(err)
			}
			plan.verifierBriefRoot, plan.verifierBriefRevision = br, rev
			o.brief, o.briefShown = filepath.Join(br, brief), filepath.Join(br, brief)
			if err := verifierPrivatePromptDestination(verifierEmittedDest(o.promptFile)); err != nil {
				return held.settle(err)
			}
		}
		// The outcome-record directory: outside the home and the dispatcher root, or no
		// prompt at all. A refusal never falls back to another location.
		dir, oerr := allocateOutcomeDir(o, plan, home)
		if oerr != nil {
			return held.settle(oerr)
		}
		plan.outcomePath = dir
		// Idle verification snapshots go, as week-old outcome records just did; never this claim's.
		reportVerifySnaps(plan.claimKey, false)
		// The verifier's read-ahead packet is built only after provenance is established.
		plan.packetPath = buildPacketFn(o, plan, repo, home)
		plan.performancePath = writePerformanceHandoff(plan.childPerformance)
		if prompt, perr = assemblePrompt(o, plan, home); perr != nil {
			return held.settle(perr)
		}
	}

	// 7 — the prompt.
	if prompt, perr = graph.launch(prompt); perr != nil {
		return held.settle(perr)
	}
	emitErr := emitPrompt(o, prompt)
	if emitErr == nil {
		// 8 — say what has NOT happened. This verb prepares a run; it never starts the agent, so
		// the claim just placed has no progress behind it until the caller launches and advances it.
		o.notLaunched(plan, plan.claimNamespace(), home)
	}
	return held.settle(emitErr)
}

// notLaunched prints the closing NOT LAUNCHED line, on stderr and regardless of --quiet (it is
// a warning, not a step report). A caller that ends its session, misreads this verb as the
// launch, or errors before launching leaves the claim at state=claimed; the line names the
// grace window after which another dispatcher reclaims it and spells out both ways forward —
// launch the agent and advance the claim, or release it — so neither is left to memory.
func (o dispatchOpts) notLaunched(plan dispatchPlan, repo, home string) {
	tool := plan.claimReleaseHint
	if tool == "" {
		tool = claimScriptRel
	}
	cred := claimCredArg(tool, claimRoleForKit(o.kit), repo, dispatcherLoop())
	branch := plan.branch
	if branch == "" {
		branch = "-" // a detached review/verify home has no branch; the claim records "-"
	}
	fmt.Fprintf(os.Stderr, "deskdispatch: NOT LAUNCHED: %s is prepared, not running — no agent has been started in %s. "+
		"The claim %s stays at state=claimed and another dispatcher reclaims it after %dm with no progress "+
		"(CLAIMED_TTL_MIN, default %dm). Launch the agent with the emitted prompt, then run `%s progress %q --repo %s "+
		"--branch %s%s`; or, if it will not be launched, release it with `%s release %q --repo %s%s`.\n",
		o.item, home, plan.claimKey, int(claimedClaimTTL.Minutes()), int(claimedClaimTTL.Minutes()),
		deskkit.ShellQuote(tool), plan.claimKey, repo, deskkit.ShellQuote(branch), cred,
		deskkit.ShellQuote(tool), plan.claimKey, repo, cred)
}

// dispatchPlan is what validateCallerPreconditions derives once, so no later step
// re-derives a value the validation was performed against. Re-deriving is how a check and
// the thing it checked drift apart.
type dispatchPlan struct {
	reviewContext                            *preparedReview
	childPerformance                         perfrec.Context
	verifierBriefRoot, verifierBriefRevision string
	resume                                   *resumeSource
	repo                                     string
	branch                                   string
	wtName                                   string
	// verifySiblings are the sibling repositories a verifier's brief declares
	// (`../<repo>/<path>`), sorted and unique: deskwt snapshots each read-only from its merged
	// main into the home's per-run parent (#7972). Empty for every other kit.
	verifySiblings []string
	// gateHuman is the EFFECTIVE human-decision gate: the explicit --gate-human flag OR a
	// --brief whose own frontmatter gates on a human (`gate: human`). Derived once here so
	// the decision-gate step, its pre-claim precondition (the decision script must exist),
	// and the prompt's human-gated line all read the SAME answer — keying the gate on
	// --gate-human alone silently dropped the metadata half of the contract.
	gateHuman bool
	// keyBrief is the canonical file named by a brief-shaped item key. The gate
	// uses it even when --brief names a copy.
	keyBrief, keyBriefShown string
	// claimKey is the key the durable claim is taken (and later released) under —
	// derived once from the item key by claimKeyFor, so the acquire call and the release
	// hint in the prompt cannot drift onto two different keys.
	claimKey string
	// claimRepo is the repository whose claim namespace holds the durable claim. It is the
	// deliverable repo (repo) for every dispatch but a cross-repository VERIFIER, whose claim is
	// taken in the TRACKING repo — where the brief, its board row, its Evidence and its outcome
	// record live — so the one invocation verifyloop prints claims, verifies and lands in the
	// same tracking namespace (#5999). Read it through claimNamespace, never directly.
	claimRepo string
	// claimForgeKind is the forge serving claimRepo; empty when it is repo's own forge.
	claimForgeKind deskkit.ForgeKind
	// claimTool is the RESOLVED claim-tool invocation target: the absolute
	// tools/dispatch-claim.sh path when the resolved root carries it, else the bare
	// goClaimBinary name (deskclaim-ref) resolved on PATH. claimToolIsScript records which,
	// so the presence backstop knows to os.Stat a path or lookPath a binary. Derived once so
	// the presence check and the invocation cannot drift onto two different tools.
	claimTool         string
	claimToolIsScript bool
	// claimReleaseHint is how the emitted prompt spells the claim tool in the agent's
	// release command: the repo-relative script path (machine-independent) for a legacy
	// script under --root, the resolved absolute path under --claim-root, or the bare
	// goClaimBinary name when the Go fallback is in use.
	claimReleaseHint string
	// decisionTool is the RESOLVED decision-gate tool, set only for a human-gated item: the bare
	// goDecisionBinary name when it resolves on PATH, else the absolute tools/decision-issue.sh
	// path under the resolved root (--claim-root when given, else --root). Derived once so the
	// presence check and the invocation cannot drift onto two different tools; stepDecision
	// tells the two apart by that bare name.
	decisionTool string
	// decision is where the decision gate ensures its issue: the brief's TRACKING repo, resolved
	// pre-claim by deliverable.decisionTarget, set only for a human-gated item (#5525).
	decision decisionTarget
	// ruling is the brief's RECORDED ruling (#2079, recordedruling.go) — a `**Ruling (<date>):
	// option <N>.**` line transcribed as a decision record — parsed offline before the claim;
	// nil when the brief records none, and the decision gate then runs the script as before.
	ruling *recordedRuling
	// home is the operator-supplied, VALIDATED home worktree to render the dry-run prompt
	// against (from --worktree). It is "" on every path but a --dry-run that passed
	// validateOperatorWorktree — an empty value renders the not-yet-known placeholder, so a
	// real dispatch, which never sets it, is unaffected.
	home string
	// Review and verifier kits start detached off mainline without creating,
	// reclaiming, or naming a feature branch.
	detached bool
	// identityRole is the DISPATCHED agent's own desk role — the one whose App commit
	// identity its worktree must carry (kitRole: worker/worker-objective→worker,
	// review→reviewer, verifier→verifier). It is distinct from stampRoleForKit, which names
	// the DISPATCHER's role for the model stamp; this names the AGENT's role for the worktree
	// commit identity. identityName/identityEmail are that role's resolved committer name and
	// email, resolved pre-claim through the SAME deskkit resolver role-init and `deskwt add
	// --role` use, so a role with no roster identity refuses BEFORE any durable state exists
	// (#1490) rather than a worktree inheriting the dispatching desk's identity and
	// misattributing every Evidence Runner cell.
	identityRole  string
	identityName  string
	identityEmail string
	// dl is the cross-repo resolution (deliverable.go): which repo the deliverable lands in, resolved
	// through the alias registry, and the tracking checkout the PR's `Brief:` trailer resolves
	// against. Inactive when the item declared no alias — the legacy path, unchanged.
	dl deliverable
	// receipts are the consumer receipts the pickup derived again and admitted
	// (receiptpickup.go), or nil when no handoff edge admits this brief.
	receipts []receiptHandoff
	// followUpOf is the MERGED PR a --rework dispatch follows up (0 = not a follow-up). Set by
	// applyFollowUp, pre-claim, so the worktree branch and the prompt agree. followUpPartial marks a
	// fresh dispatch following a declared `covers: partial` merged PR (#8364) rather than a rework.
	followUpOf      int
	followUpPartial bool
	// now and entropy are the clock and the secure entropy source the dispatch_ref is minted
	// from — fields on the plan so a test can fix both.
	now     func() time.Time
	entropy io.Reader
	// forgeKind serves the dispatch checkout and its claim. Outcomes are
	// published in the repository that tracks the brief.
	forgeKind     deskkit.ForgeKind
	outcomeTarget deskkit.ForgeResolution
	// claimStore is where the dispatch claim is kept, as deskkit.ResolveClaimStore decided it
	// from the roster — never a flag. Resolved pre-claim, so a store that
	// cannot be used refuses before any worktree is cut and before any credential is minted.
	claimStore deskkit.ClaimStoreResolution
	// packetPath is the absolute path of the read-ahead packet written for this dispatch, or
	// "" when none was (no provider for the kit, --dry-run, or the build did not succeed).
	// Set once, after the worktree exists; the prompt carries a `Packet:` line iff it is set.
	packetPath string
	// Optional attribution stays in an owner-only local sidecar, never prompt logs.
	performancePath string
	// scratchPath is this claim's own scratch folder, named in the prompt (#9799): every
	// dispatched run has one. A dry run names it without creating it.
	scratchPath string
	// outcomePath is the absolute directory a VERIFIER writes its outcome record into before
	// landing it with `deskevidence --outcome-record` (outcomepath.go): outside the home and the
	// dispatcher root, per run. "" for every other kit; the prompt names it iff it is set.
	outcomePath string
	// workerAttestation is the read-back pre-work worker attestation (--attest-worker), set at
	// step 5 before the prompt is emitted; nil otherwise, and on a dry run.
	workerAttestation *deskkit.WorkerReceipt
	// round is the review round this dispatch opens: the lane's scope (full pass or delta)
	// and its round number, read before the claim. The zero value — every non-review
	// dispatch, --dry-run, and a run with no forge read wired — states a full pass.
	round reviewRound
	// rules is the role's dispatch-instruction file this run's kit took from
	// ASSAY_DISPATCH_INSTRUCTIONS, read and digest-checked before the claim
	// (dispatchinstructions.go); nil when the value is unset or names other kits only.
	rules *dispatchRules
}

// validateCallerPreconditions checks EVERY caller-controlled precondition, and it runs
// BEFORE the claim is acquired.
//
// WHY THE PLACEMENT IS THE WHOLE POINT. The claim is a DURABLE, cross-machine lock and the
// worktree is real state on disk. A refusal raised after either exists does not merely
// fail — it WEDGES the item: the claim stays held by a dispatcher that never dispatched, so
// every later attempt (including the operator's corrected re-run one second later) is told
// "already claimed by a LIVE holder", and the worktree is leaked with nothing recording
// that it should be reclaimed. The cost of a bad flag value must be a refusal, not an item
// nobody can pick up until a human hand-deletes a ref.
//
// So the rule this function exists to enforce is: **anything the CALLER controls, and that
// is therefore knowable without touching any durable state, is decided here.** After this
// returns, the only remaining failures are ones that could not have been known earlier — a
// claim someone else holds, a tree that would not yield a worktree, a forge that would not
// answer. Those are genuinely unverifiable, and they say so.
//
// A validation that migrates back down into a step is a regression this file's tests are
// written to catch: TestNoCallerPreconditionIsCheckedAfterTheClaim drives the whole table
// of bad inputs and asserts NOTHING was executed.
func validateCallerPreconditions(o dispatchOpts) (dispatchPlan, error) {
	var plan dispatchPlan
	if o.observation != "" && (o.kit != "review" || o.pr <= 0) {
		return plan, deskkit.Refused("--observation requires --kit review and --pr")
	}
	if o.kit == "verifier" {
		role, _, err := deskkit.SessionTokenRole(toolName)
		if err != nil {
			return plan, err
		}
		if role != deskkit.DispatcherRole && role != "verifier" {
			return plan, deskkit.Refused("verifier dispatch requires a dispatching desk session")
		}
	}
	if o.kit == "verifier" && (o.model == "" || o.brief == "" || o.pr != 0) {
		return plan, deskkit.Refused("verifier dispatch requires explicit --model and a source brief; --pr is not a pre-work attestation target")
	}
	if err := verifierTargetShape(o); err != nil {
		return plan, err
	}

	// --worktree is accepted ONLY together with --dry-run. On a real dispatch the home is the
	// path deskwt printed and nothing else, so an operator-stated one must never reach it —
	// letting it through would override deskwt's own placement, the one value the isolation
	// floor rests on. Checked FIRST, before any durable state or child process, so the refusal
	// costs nothing and TestWorktreeFlagRefusedOnRealDispatch can prove zero processes ran.
	if strings.TrimSpace(o.worktree) != "" && !o.dryRun {
		return plan, deskkit.Refused(fmt.Sprintf(
			"step %s: --worktree is accepted only with --dry-run. A real dispatch names the home worktree "+
				"deskwt printed and nothing else; an operator-stated path must not override that placement.",
			stepWorktreeCreate))
	}

	if reviewKit(o.kit) && strings.TrimSpace(o.branch) != "" {
		return plan, deskkit.Refused("--branch is not accepted with --kit review: reviewer worktrees are detached")
	}

	if !itemKeyRe.MatchString(o.item) {
		return plan, deskkit.Refused(fmt.Sprintf(
			"step %s: %q is not a usable item key (letters, digits, dot, dash, underscore, slash; no "+
				"leading dash). The claim key is derived from it by a fixed rule every desk shares, so a key "+
				"outside this alphabet is one another desk would not derive the same claim from — and a claim "+
				"that does not collide is not a claim.",
			stepClaimAcquire, o.item))
	}

	// The tier vocabulary is CLOSED and is not a second list: it is derived from the
	// dispatch-tier set the stamp reader validates against.
	if !validTier(o.tier) {
		return plan, deskkit.Refused(fmt.Sprintf(
			"step %s: --tier %q is outside the tier vocabulary (%s). The tier is an attestation of what was "+
				"launched, so an unrecognised value must not be recorded as though it meant something.",
			stepModelStamp, o.tier, strings.Join(deskkit.DispatchTiers(), "|")))
	}
	admission, admissionID, err := explicitAdmission(o)
	if err != nil {
		return plan, err
	}

	// BOTH kits must be readable now. The common kit is checked here and not only at
	// assembly time because a binary built without it would otherwise take the claim and
	// then discover it cannot produce a prompt.
	kit, err := kitText(o.kit)
	if err != nil {
		return plan, err
	}
	if reviewKit(o.kit) {
		if err := checkReviewKitLanes(kit); err != nil {
			return plan, err
		}
	}
	if _, err := commonKitText(); err != nil {
		return plan, err
	}

	// The DISPATCHED agent's worktree commit identity, resolved HERE, pre-claim (#1490). The
	// worktree-create step stamps this into the new worktree's own config so it never inherits
	// the shared checkout's identity — the misattribution this closes: a verifier dispatched
	// from a desk checkout committed, and reported its runner, under the desk App's identity,
	// and statusgen stamped that wrong identity into every Evidence witness Runner cell. A kit
	// whose role has NO roster binding is REFUSED here, before any durable state exists, naming
	// the kit, the role and the roster key — never a worktree left to inherit an unrelated
	// identity. The resolver is the SAME one role-init and `deskwt add --role` use.
	idRole, ok := kitRole(o.kit)
	if !ok {
		return plan, deskkit.Refused(fmt.Sprintf(
			"step %s: --kit %q maps to no dispatched-agent identity role — this is a build defect (the kit "+
				"vocabulary is closed and was already validated), not a caller error.", stepWorktreeCreate, o.kit))
	}
	idName, idEmail, ierr := deskkit.RoleWorktreeCommitIdentity(idRole)
	if ierr != nil {
		return plan, deskkit.Refused(fmt.Sprintf(
			"step %s: --kit %s dispatches under the %s role, but that role has no commit identity in the roster "+
				"(%s), so the agent's worktree would INHERIT the dispatching desk's identity and misattribute every "+
				"Evidence Runner cell — refusing rather than stamping or inheriting a wrong identity. %v",
			stepWorktreeCreate, o.kit, idRole, deskkit.EnvTrustedBotSlugs, ierr))
	}
	plan.identityRole = idRole
	plan.identityName = idName
	plan.identityEmail = idEmail

	// The model stamp is validated HERE, not in its own step. The stamp is applied last,
	// but its INPUT is a caller flag: discovering a malformed slug at step 5 would mean
	// discovering it with the claim held and the worktree built.
	if strings.TrimSpace(o.model) != "" {
		if _, err := stampKindForKit(o.kit).Labels(o.model, o.tier); err != nil {
			return plan, deskkit.Refused(fmt.Sprintf("step %s: %v", stepModelStamp, err))
		}
	}

	if err := validateWorkerAttestation(o); err != nil {
		return plan, err
	}

	// --rework is a FRESH worker dispatch of a rework row: it is meaningless for a review/verifier
	// dispatch, and contradicts --pr (a resume of an OPEN PR). Both refused here, pre-claim.
	if o.rework {
		if o.kit != "worker" {
			return plan, deskkit.Refused(fmt.Sprintf(
				"step %s: --rework is a fresh implementer dispatch of a rework row and needs --kit worker, not %q.",
				stepClaimAcquire, o.kit))
		}
		if o.pr != 0 {
			return plan, deskkit.Refused(fmt.Sprintf(
				"step %s: --rework and --pr contradict each other — --pr resumes an OPEN PR, --rework follows up a "+
					"MERGED one on a new branch. Pass one.", stepClaimAcquire))
		}
	}

	// CROSS-REPO (deliverable.go). An item that names a repo alias — the brief's deliverable_repo or
	// homed-in, or an `<alias>:` item-key prefix — resolves its deliverable repo through the alias
	// registry and HARD-FAILS here, before anything durable, when that repo is not --root's own.
	// Otherwise the legacy resolution (--repo, else --root's origin) applies unchanged.
	dl, err := resolveDeliverable(o)
	if err != nil {
		return plan, err
	}
	plan.dl = dl
	if err := plan.checkBriefAdmission(o, admission, admissionID); err != nil {
		return plan, err
	}
	if o.kit == "verifier" && dl.crossRepo(o.root) {
		if err := verifierPrivatePromptDestination(verifierEmittedDest(o.promptFile)); err != nil {
			return plan, err
		}
	}
	var repo string
	if dl.active {
		repo = dl.repo
	} else if repo, err = o.resolveRepo(); err != nil {
		return plan, err
	}
	if o.hasVerifierTarget() {
		if err := verifierTargetPreconditions(o, dl, repo); err != nil {
			return plan, err
		}
	}
	if !deskkit.IsAllowedRepo(repo) {
		return plan, deskkit.Refused(fmt.Sprintf(
			"step %s: %s is not in the desk repo set — this verb dispatches work only into repos the desk "+
				"is rostered to act on.", stepClaimAcquire, repo))
	}
	plan.repo = repo
	plan.claimKey = claimKeyFor(o.item, repo)
	if dl.active && dl.homeAlias != "" && !strings.Contains(o.item, "--") {
		// A cross-repo item's claim key is prefixed with its TRACKING alias, not the deliverable
		// repo's short label: two repos can own a stream of the same name, and the tracking alias is
		// the one that names this brief. The claim still lands in the deliverable repo (--repo).
		plan.claimKey = dl.homeAlias + "--" + strings.ReplaceAll(strings.Trim(o.item, "/"), "/", "--")
		// The composed key reaches the claim tool's positional argv, the run-key config and the
		// prompt's release line, so it passes the SAME grammar a caller-supplied key does.
		if !itemKeyRe.MatchString(plan.claimKey) {
			return plan, deskkit.Refused(fmt.Sprintf(
				"step %s: the cross-repo claim key %q is outside the item-key grammar, so it is not handed to the "+
					"claim tool. Nothing was claimed.", stepClaimAcquire, plan.claimKey))
		}
	}

	if reviewKit(o.kit) && o.pr > 0 {
		if err := deskkit.ValidateReviewClaimKey(plan.claimKey, repo, o.pr); err != nil {
			return plan, err
		}
	}

	// WHERE the claim is kept is the resolver's answer, read from the roster
	// and never from a flag. A shipped store that cannot be used is a refusal HERE — exit 6,
	// before any child process, any worktree and any credential mint — and is never replaced by
	// another store. An unset key, or a valid key naming a store this build does not ship
	// (medici-finance/assay#2753), is the one-window legacy resolution, whose NOTICE is printed
	// on every run.
	// A cross-repository VERIFIER claims in the TRACKING repo (#5999): the Verify rows run against
	// the deliverable, but the brief, its Evidence and its outcome record land in the tracking repo,
	// so its claim does too — one invocation that claims, verifies and lands, all keyed to the repo
	// the verify queue names the item by. Worker and review dispatches keep the deliverable claim.
	if verifierKit(o.kit) && dl.crossRepo(o.root) {
		target, terr := verifierTrackingTarget(o, dl)
		if terr != nil {
			return plan, terr
		}
		tracking := target.Repo.Slug()
		if !deskkit.IsAllowedRepo(tracking) {
			return plan, deskkit.Refused(fmt.Sprintf(
				"step %s: the tracking repo %s is not in the desk repo set — a cross-repository verifier "+
					"claims there, so it must be rostered. Nothing was claimed.", stepClaimAcquire, tracking))
		}
		plan.claimRepo = tracking
		plan.claimForgeKind = target.Kind
		plan.outcomeTarget = target
	}
	store, serr := deskkit.ResolveClaimStore(plan.claimNamespace())
	if serr != nil {
		return plan, deskkit.Unverifiable(fmt.Sprintf(
			"step %s: no dispatch claim can be taken for %s — the claim store did not resolve. Nothing was "+
				"claimed, cut or minted.", stepClaimAcquire, plan.claimNamespace()), serr)
	}
	plan.claimStore = store
	if store.Notice != "" {
		fmt.Fprintf(os.Stderr, "%s: %s\n", toolName, store.Notice)
	}

	// A contradictory local branch must be refused before any forge read.
	if verifierKit(o.kit) || reviewKit(o.kit) {
		if strings.TrimSpace(o.branch) != "" {
			return plan, deskkit.Refused(fmt.Sprintf(
				"step %s: --branch is not accepted with --kit %s — its worktree is cut DETACHED "+
					"off origin/main and never touches a feature branch.", stepWorktreeCreate, o.kit))
		}
	}

	// A REVIEW dispatch's prompt is forge-shaped: the reviewer fetches the change's HEAD from
	// the forge-specific server-side ref namespace (GitHub refs/pull/<N>/head ↔ GitLab
	// refs/merge-requests/<iid>/head). Resolve WHICH forge serves the target repo now, pre-claim,
	// so a GitHub-shaped fetch is never emitted into a GitLab reviewer's prompt (#773) and so a
	// repo whose forge cannot be determined refuses HERE, before any durable state exists, rather
	// than handing a reviewer a coordinate it cannot check out. A worker dispatch emits no
	// forge-shaped ref, so its path stays byte-for-byte unchanged. A verifier
	// also resolves here so only GitHub outcome recipes request GitHub approval
	// reads; other forges retain their ordinary landing path.
	if reviewKit(o.kit) || verifierKit(o.kit) {
		target, ferr := resolveTargetForge(repo, o.root)
		if ferr != nil {
			return plan, ferr
		}
		plan.forgeKind = target.Kind
		if verifierKit(o.kit) && !dl.crossRepo(o.root) {
			plan.outcomeTarget = target
		}
	}

	// Read-only kits allocate detached. A reviewer checks out the PR head
	// afterward; no disposable feature branch or upstream is needed.
	if verifierKit(o.kit) || reviewKit(o.kit) {
		plan.detached = true
	} else {
		plan.branch = o.branch
		if plan.branch == "" && o.pr == 0 {
			plan.branch = "feat/" + sanitizeSegment(o.item)
		}
		// The worktree verb is the AUTHORITY on what branch and worktree names it accepts; this
		// is a pre-check, deliberately no looser than its constraint, whose only job is to keep
		// a name it would reject from costing a held claim. It does not replace that check.
		if plan.branch != "" && (!branchNameRe.MatchString(plan.branch) || strings.Contains(plan.branch, "..")) {
			return plan, deskkit.Refused(fmt.Sprintf(
				"step %s: --branch %q is not a plain branch name (letters, digits, dot, dash, underscore, "+
					"slash; no leading dash, no '..'), so the worktree verb would refuse it.",
				stepWorktreeCreate, plan.branch))
		}
	}
	// The worktree DIR name is session-scoped so a FOREIGN session's leftover canonical dir
	// (`/private/tmp/tracker-<item>`) cannot dead-end an otherwise-valid dispatch with
	// `deskwt add … target already exists` (exit 5). deskdispatch used to derive the dir name
	// deterministically from the item key with no session-uniqueness, so any item whose
	// canonical dir was taken by another live/stale session (e.g. a role worktree) could not be
	// dispatched at all. The BRANCH and the CLAIM KEY stay deterministic — they are the
	// deliverable's cross-session identity — so only the local scratch dir gains the suffix,
	// mirroring `deskwt role-init`'s own `tracker-<prefix>-<sess>` naming. A session that does
	// not resolve to a safe single segment falls back to the bare item-derived name (the
	// pre-session behaviour). A base long enough that the suffix would push the name past the
	// worktree-name bound is shortened by sessionScopedName, which keeps the session suffix
	// whole; it never drops the suffix, and it refuses when no session-unique name fits.
	base := sanitizeSegment(o.item)
	if verifierKit(o.kit) {
		// The verifier's OWN name: a worker worktree for the same item (tracker-<item>-<sess>)
		// must never be the dir a verifier lands in or is refused by.
		base = "verify-" + base
	}
	if !worktreeNameRe.MatchString(base) {
		return plan, deskkit.Refused(fmt.Sprintf(
			"step %s: the item key %q does not reduce to a usable worktree name — pass --branch and a key "+
				"that does.", stepWorktreeCreate, o.item))
	}
	if reviewKit(o.kit) {
		var err error
		plan.wtName, err = freshReviewName(base)
		if err != nil {
			return plan, deskkit.Unverifiable("cannot allocate a fresh reviewer worktree name; nothing was claimed", err)
		}
	} else {
		scoped, err := sessionScopedName(base, dispatchSessionSuffix())
		if err != nil {
			return plan, deskkit.Refused(fmt.Sprintf("step %s: %v; nothing was claimed.", stepWorktreeCreate, err))
		}
		plan.wtName = scoped
	}
	// A verifier home lives in its own per-run parent, with a read-only merged-main snapshot
	// of each sibling repository its brief declares beside it, so a Verify row's
	// `../<repo>/...` resolves to this run's snapshot (#7972). A brief whose declarations do
	// not parse is refused here, before the claim.
	if verifierKit(o.kit) {
		sibs, err := verifierSiblings(resolveBriefPath(o))
		if err != nil {
			return plan, deskkit.Refused(fmt.Sprintf("step %s: the brief's declared files do not parse (%v), so its "+
				"sibling repositories cannot be snapshotted; nothing was claimed.", stepWorktreeCreate, err))
		}
		plan.verifySiblings = sibs
	}

	// The consumer scripts' HOME. --root is the ITEM's repo and stays the worktree source;
	// --claim-root exists because the scripts were centralized out of the consumer repos,
	// so a cross-repo dispatch needs "where the claim tool lives" and "which checkout the
	// worker branches from" to be two different answers. An explicit --claim-root is
	// AUTHORITATIVE — there is no silent fall-back to --root, because a fall-back would
	// turn a mispointed flag into a dispatch that only looked configured.
	scriptsRoot := o.root
	if s := strings.TrimSpace(o.claimRoot); s != "" {
		abs := s
		if a, err := filepath.Abs(s); err == nil {
			abs = a
		}
		fi, err := os.Stat(abs)
		if err != nil || !fi.IsDir() {
			return plan, deskkit.Refused(fmt.Sprintf(
				"step %s: --claim-root %q is not a directory this verb can read — it must name the checkout "+
					"that carries %s.", stepClaimAcquire, s, claimScriptRel))
		}
		scriptsRoot = abs
	}
	// The claim TOOL: prefer the pure-Go goClaimBinary when it resolves on PATH (it is
	// installed with desk-tools, takes the role credential as a --token-file flag, and runs
	// with no shell on every host), else fall back to the legacy tools/dispatch-claim.sh
	// when the resolved root carries it (a consumer whose tree predates the binary; the two
	// speak the same wire protocol). Only when NEITHER is available is this a fail-closed
	// refusal — a claim this verb cannot place is not permission to proceed. Resolved BEFORE
	// the claim, from disk/PATH alone, so it costs nothing durable and keeps the "no state
	// before this returns" invariant total. Issue 1151 inverted the order: the script used to
	// win when both resolved, which kept the ambient-`gh` claim path in use on every tree that
	// still carried the script.
	claimScriptPath := filepath.Join(scriptsRoot, filepath.FromSlash(claimScriptRel))
	_, goErr := lookPath(goClaimBinary)
	switch {
	case goErr == nil:
		plan.claimTool = goClaimBinary
		plan.claimToolIsScript = false
		plan.claimReleaseHint = goClaimBinary
	case fileExists(claimScriptPath):
		plan.claimTool = claimScriptPath
		plan.claimToolIsScript = true
		if strings.TrimSpace(o.claimRoot) != "" {
			plan.claimReleaseHint = claimScriptPath // the worktree does not carry it — state the path
		} else {
			plan.claimReleaseHint = claimScriptRel // in the agent's own worktree — stable relative spelling
		}
	default:
		return plan, deskkit.Unverifiable(fmt.Sprintf(
			"step %s: no claim tool is available — %s, so no durable claim can be taken. A claim this "+
				"verb cannot place is NOT permission to proceed: a machine-local lock would serialise two "+
				"dispatchers on one machine and nothing at all across two, which is the case that "+
				"double-dispatches%s.",
			stepClaimAcquire, helperLocationsTried(o, claimScriptRel, scriptsRoot), claimRootHint(o)), goErr)
	}

	// The human-decision gate's own preconditions: the flag pairing AND the script's
	// presence. Both are knowable now, and both used to be discovered at step 4.
	//
	// An item is human-gated when the caller says so (--gate-human) OR when the brief's own
	// frontmatter gates on a human (`gate: human`). The metadata half is not a nicety — it is
	// half the contract the skills state, and keying the gate on --gate-human alone silently
	// defeated it: a `gate: human` brief passed by --brief alone printed "not human-gated" and
	// dispatched a worker against an EMPTY decision surface. The explicit flag stays the
	// guaranteed path; brief-detection is additive and best-effort (an unreadable brief falls
	// back to the flag — briefGatesHuman never yields a false positive).
	if o.gateHuman && strings.TrimSpace(o.brief) == "" {
		return plan, deskkit.Refused(fmt.Sprintf(
			"step %s: --gate-human needs --brief <path> — the decision issue's content is DERIVED from "+
				"the item's own specification, never invented by the dispatcher.", stepDecisionGate))
	}
	plan.gateHuman = o.gateHuman || plan.gateHuman
	// No --brief: a brief-shaped item key still names a brief, and its `gate: human` binds the same
	// way (#6173). It is resolved here, pre-claim, and a key whose brief cannot be read is REFUSED
	// rather than reported as "not human-gated". It feeds the gate steps and the phantom check's
	// `delivery:` set-aside (gateOpts).
	// Keep the tracking path already selected at split-repo admission.
	if !plan.gateHuman && plan.keyBrief == "" && strings.TrimSpace(o.brief) == "" {
		kb, shown, kerr := keyBriefFn(o)
		if kerr != nil {
			return plan, kerr
		}
		plan.keyBrief, plan.keyBriefShown = kb, shown
	}
	g := plan.gateOpts(o)
	if !plan.gateHuman && strings.TrimSpace(g.brief) != "" && briefGatesHuman(g.root, g.brief) {
		plan.gateHuman = true
	}
	if plan.gateHuman {
		// The decision issue belongs to the repo that TRACKS the brief, not the one its deliverable
		// lands in (#5525): the helper's dedupe reads only the repo it is given, so a homed-in or
		// --cross-repo dispatch keyed on the deliverable missed the existing issue and filed (or
		// failed on) a second one there. An unknown tracking repo refuses here, before the claim,
		// rather than fall through to the deliverable.
		target, err := plan.dl.decisionTarget(o.root, plan.repo)
		if err != nil {
			return plan, err
		}
		plan.decision = target
		// The decision helper resolves in the claim tool's order (issue 6131): its pure-Go PATH
		// port goDecisionBinary FIRST, then tools/decision-issue.sh under the same resolved root as
		// the claim script (--claim-root when given, else --root). Only when NEITHER is available
		// does this REFUSE — it never skips the gate. The refusal names every location in that
		// order and the --claim-root way out.
		decisionScriptPath := filepath.Join(scriptsRoot, filepath.FromSlash(decisionScriptRel))
		_, portErr := lookPath(goDecisionBinary)
		switch {
		case portErr == nil:
			plan.decisionTool = goDecisionBinary
		case fileExists(decisionScriptPath):
			plan.decisionTool = decisionScriptPath
		default:
			return plan, deskkit.Unverifiable(fmt.Sprintf(
				"step %s: no decision helper is available, so the human-decision gate cannot be ensured — %s. "+
					"Dispatching a human-gated item with nothing in front of the human is the failure this "+
					"gate exists to close, so this refuses rather than skip the gate%s. Installing desk-tools "+
					"puts %s in %s.",
				stepDecisionGate, helperLocationsTried(o, decisionScriptRel, scriptsRoot), claimRootHint(o), goDecisionBinary, deskkit.DefaultDeskToolsBin), portErr)
		}
		// A recorded ruling is parsed and its corroborating tool probed HERE, before the claim, so a
		// line this gate cannot accept costs nothing durable (#2079).
		ruling, rerr := readRecordedRuling(g.root, g.brief, briefArg(g))
		if rerr != nil {
			return plan, rerr
		}
		if ruling != nil {
			if _, lerr := lookPath(statusgenBinary); lerr != nil {
				return plan, deskkit.Unverifiable(fmt.Sprintf(
					"step %s: %s records a ruling, but %s cannot be started, so the ruling cannot be corroborated — "+
						"this refuses rather than take the ruling on the brief's word. Nothing was claimed.",
					stepDecisionGate, ruling.where(briefArg(g)), statusgenBinary), lerr)
			}
		}
		plan.ruling = ruling
	}

	// --prompt-file's directory. The prompt is written LAST, so an unwritable destination
	// would otherwise be discovered with the claim held, the worktree built, and the
	// decision issue filed — the most expensive possible moment to learn it.
	if p := strings.TrimSpace(o.promptFile); p != "" {
		dir := filepath.Dir(p)
		fi, err := os.Stat(dir)
		if err != nil {
			return plan, deskkit.Refused(fmt.Sprintf(
				"step %s: --prompt-file %q names a directory that does not exist (%s).",
				stepPromptEmit, p, dir))
		}
		if !fi.IsDir() {
			return plan, deskkit.Refused(fmt.Sprintf(
				"step %s: --prompt-file %q sits under %s, which is not a directory.",
				stepPromptEmit, p, dir))
		}
		// The flag names a FILE (the caller's own task file; the emitted prompt goes to a sibling
		// of it). A directory here would send the prompt to a sibling of the directory — never
		// what was meant — so refuse it while nothing durable exists.
		if pi, err := os.Stat(p); err == nil && pi.IsDir() {
			return plan, deskkit.Refused(fmt.Sprintf(
				"step %s: --prompt-file %q is a directory; name a file (the prompt is written beside it as <name>%s).",
				stepPromptEmit, p, emittedSuffix))
		}
	}

	// The operator-supplied home worktree (--dry-run only; the flag pairing was refused above
	// otherwise). All three checks fail closed with their own reason. On success plan.home
	// carries the RESOLVED path both placeholder sites render against.
	if strings.TrimSpace(o.worktree) != "" {
		home, err := validateOperatorWorktree(o.root, o.worktree)
		if err != nil {
			return plan, err
		}
		plan.home = home
	}

	// The role's dispatch-instruction file: read, custody-checked and
	// digest-checked here, so a refusal leaves no claim, worktree or record line.
	rules, err := resolveDispatchRules(o)
	if err != nil {
		return plan, err
	}
	plan.rules = rules

	return plan, nil
}

// stepClaim acquires the durable claim by invoking the CONSUMER repo's own claim script.
//
// The script's exit codes ARE the deskkit contract (0 acquired · 5 refused · 6 could not
// be established), so they pass straight through with no re-interpretation. But exit 5
// covers two OPPOSITE conditions and only the script's other verbs can tell them apart: a
// LIVE holder owns the key (a collision — do not proceed, never steal), or the script
// refused the INVOCATION itself (a malformed key, a bad flag) and no claim was ever read.
// Reporting the second as the first turned every claim-tool refusal into a phantom
// "already claimed by a LIVE holder — (no output)" that no release or steal could clear,
// because there was nothing to clear. So on exit 5 this asks `show` for the holder and
// reports a collision ONLY when a holder was actually read; otherwise it surfaces the
// script's own refusal text as the error it is.
// The script runs with the ITEM's checkout as its working directory even when the script
// FILE resolves under --claim-root: the target repo is always passed explicitly via
// --repo, and any cwd-derived fallback inside the script should resolve to the item's
// repo, never to the checkout that merely happens to carry the tool.
// Every child here — acquire, and the show that qualifies an exit 5 — runs under the
// credential resolveClaimAuth handed over (auth), never the ambient one.
func stepClaim(o dispatchOpts, repo, script string, isScript bool, auth claimAuth, claimKey string) error {
	if err := claimToolAvailable(script, isScript); err != nil {
		return deskkit.Unverifiable(fmt.Sprintf(
			"step %s: the claim tool %s is not available, so no durable claim can be taken. A claim this verb "+
				"cannot place is NOT permission to proceed — a machine-local lock would serialise two "+
				"dispatchers on one machine and nothing at all across two, which is the case that "+
				"double-dispatches.", stepClaimAcquire, script), err)
	}
	args := []string{"acquire", claimKey, "--repo", repo}
	if o.reviewRun != "" && !isScript {
		args = append(args, "--review-run", o.reviewRun)
	}
	if o.branch != "" {
		args = append(args, "--branch", o.branch)
	}
	r := runCmdEnv(o.root, auth.env, script, append(args, auth.args...)...)
	if r.err == nil {
		return nil
	}
	switch exitCodeOf(r.err) {
	case deskkit.ExitRefused:
		show := runCmdEnv(o.root, auth.env, script, append([]string{"show", claimKey, "--repo", repo}, auth.args...)...)
		holder := firstLine(show.stdout)
		var primary string
		for line := range strings.SplitSeq(show.stdout, "\n") {
			fields := strings.Fields(strings.TrimPrefix(line, "dispatch-claim: "))
			if len(fields) >= 2 && fields[0] == "HELD" && fields[1] == claimKey {
				primary = line
				holder = line
				break
			}
		}
		// ALIAS-HELD: the key itself reads FREE but another spelling of the same PR is live
		// (medici-finance/assay#3700). That is a live holder by definition, so it is named as
		// one and never run through the staleness read below, which would take state/age from
		// the alias line of a claim the tool already judged live.
		// Only when the key itself reads FREE: when it is HELD too, its own holder is the one to name
		// (and to run through the staleness read below), not the alias's.
		if alias := aliasHolderLine(show.stdout); show.err == nil && alias != "" &&
			strings.Contains(show.stdout, "FREE "+claimKey) {
			return deskkit.Refused(fmt.Sprintf(
				"step %s: %s is already claimed by a LIVE holder under another spelling of the same PR — "+
					"do not proceed. Existing claim: %s. This verb never steals: breaking a live claim is a "+
					"deliberate, auditable act with a stated reason, and it belongs to a human or to the claim "+
					"tool's own steal verb.", stepClaimAcquire, claimKey, alias))
		}
		// `show` exits unverifiable when it could not read the claim set or one alias leg: a collision
		// with another spelling cannot be ruled out, so this is not a claim-acquire error to "fix".
		if show.err != nil && exitCodeOf(show.err) == deskkit.ExitUnverifiable {
			return deskkit.Refused(fmt.Sprintf(
				"step %s: the claim tool refused to acquire %s (%s) and its `show` could not read the claim set or "+
					"another spelling of the same PR (%s). A collision cannot be ruled out — unverifiable, NOT a "+
					"key error. Re-run once the forge read recovers.",
				stepClaimAcquire, claimKey, r.run.Said(), firstLine(show.stderr+show.stdout)))
		}
		// A holder was READ: the show verb succeeded, said something, and did not say the
		// key is FREE. Only this is a collision — but a collision is not the same as a LIVE
		// holder. The two-phase claim TTL (dispatch-claim.sh: state=claimed→20m,
		// state=dispatched→120m) makes a claim past its TTL DEAD and reclaimable, not live.
		// Reporting any non-FREE holder as "a LIVE holder — do not proceed" is what wedged an
		// item behind a dead dispatcher's claim for days: the operator was sent to hand-clear
		// a ref the claim tool would reclaim on its very next acquire.
		if show.err == nil && strings.TrimSpace(show.stdout) != "" &&
			!strings.Contains(show.stdout, "FREE "+claimKey) {
			if stale, state, ageMin := holderIsStale(primary); stale {
				return deskkit.Refused(fmt.Sprintf(
					"step %s: %s is held by a STALE claim (state=%s age=%dm, past its TTL) — a dead "+
						"dispatcher's claim, NOT a live holder. It is reclaimable: the claim tool reclaims a "+
						"stale claim on its next `acquire`, so re-run; if it persists (its branch is still in "+
						"flight, a branch-as-claim the tool keeps) reclaim deliberately with `%s steal %s "+
						"--repo %s --reason <why>%s`. If you reclaim an unlaunched lease, release it in that session before rerunning dispatch (see --help). Existing claim: %s.",
					stepClaimAcquire, claimKey, state, ageMin, script, claimKey, repo,
					claimCredArg(script, claimRoleForKit(o.kit), repo, dispatcherLoop()), holder))
			}
			return deskkit.Refused(fmt.Sprintf(
				"step %s: %s is already claimed by a LIVE holder — do not proceed. Existing claim: %s. "+
					"This verb never steals: breaking a live claim is a deliberate, auditable act with a stated "+
					"reason, and it belongs to a human or to the claim tool's own steal verb.",
				stepClaimAcquire, claimKey, holder))
		}
		return deskkit.Refused(fmt.Sprintf(
			"step %s: the claim tool refused to acquire %s (%s). No live holder was read (show: %s), so "+
				"this is a claim-acquire error, NOT a collision — fix the key or the invocation and re-run.",
			stepClaimAcquire, claimKey, r.run.Said(), holder))
	default:
		return r.run.FailVerbatim(deskkit.ExitUnverifiable, fmt.Sprintf(
			"step %s: the claim on %s could not be established (%s) — fail closed, NEVER 'assume free'.",
			stepClaimAcquire, claimKey, r.run.Said()))
	}
}

// fileExists reports whether path names an existing file (or directory). Used to decide
// whether the resolved root carries the legacy claim script before falling back to the Go
// binary.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// claimToolAvailable is stepClaim's presence backstop, matching how the tool was resolved:
// a legacy script is checked on disk (os.Stat), the Go binary on PATH (lookPath). It repeats
// the resolution's finding so the step that must not proceed without a claim tool cannot be
// reached with one that has vanished since validation.
func claimToolAvailable(tool string, isScript bool) error {
	if isScript {
		if _, err := os.Stat(tool); err != nil {
			return err
		}
		return nil
	}
	_, err := lookPath(tool)
	return err
}

// goos is the host-OS seam, mirroring cmd/deskwt's own `goos` var so the PRODUCER (deskwt,
// which selects the worktree prefix) and this CONSUMER (which accepts the home it printed)
// judge "absolute" the same way and cannot disagree again — the #757 defect, the consumer
// half of the #727/#732 Windows-portability family. Production reads runtime.GOOS; white-box
// tests set it to exercise the Windows codepath on a POSIX runner. Genuine drive-root
// resolution is a compile-time property of path/filepath and cannot otherwise be reproduced
// off-Windows, exactly as cmd/deskwt/windowsprefix_test.go documents for the producer half.
var goos = runtime.GOOS

// homeIsAbsolute reports whether the worktree home deskwt reported is an absolute path,
// using filepath.IsAbs — the portable test brief.go already uses, and the one that on a
// native-Windows build accepts the drive-rooted <repo-root>\.claude\worktrees\... home
// deskwt selects there. The `goos == "windows"` arm exists ONLY for the seam above: on a
// POSIX test binary filepath.IsAbs cannot see a `C:\...` path as absolute, so this lets the
// consumer half of the contract be pinned and shown red-first on the POSIX CI runner. On a
// real Windows build filepath.IsAbs already answers, so windowsAbs is never reached there.
func homeIsAbsolute(home string) bool {
	if filepath.IsAbs(home) {
		return true
	}
	return goos == "windows" && windowsAbs(home)
}

// windowsAbs recognises the two Windows absolute-path forms deskwt can emit — a drive-rooted
// path (`C:\...` or `C:/...`) and a UNC path (`\\host\share\...`). It serves the goos seam in
// homeIsAbsolute only; a real Windows build never consults it (filepath.IsAbs answers first).
func windowsAbs(p string) bool {
	if strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, `//`) { // UNC
		return true
	}
	if len(p) < 3 || p[1] != ':' || (p[2] != '\\' && p[2] != '/') {
		return false
	}
	return (p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z') // <drive>:\ or <drive>:/
}

// releaseClaim releases the durable claim via the consumer claim script's own `release`
// verb — the same tool the acquire went through, never a re-implementation. It is used when
// a lifecycle failure AFTER the claim (a failed before_run hook) must not wedge the item
// behind a dispatcher that never dispatched. It returns a human phrase for the report; a
// release that itself fails is surfaced in that phrase rather than swallowed, because a
// claim this verb believed it released but did not is worse than one it never touched.
func releaseClaim(o dispatchOpts, script string, auth claimAuth, claimKey, repo string) string {
	r := runCmdEnv(o.root, auth.env, script, append([]string{"release", claimKey, "--repo", repo}, auth.args...)...)
	if r.err != nil {
		return "NOT released (release failed: " + r.run.Said() + ") — release it by hand: " +
			deskkit.ShellQuote(script) + " release " + claimKey + " --repo " + repo + claimCredArg(script, claimRoleForKit(o.kit), repo, dispatcherLoop())
	}
	return "released"
}

// claimNamespace is the repository the durable claim is taken, advanced and released in:
// claimRepo when the plan routed it (a cross-repository verifier, #5999), else the deliverable.
func (p dispatchPlan) claimNamespace() string {
	if p.claimRepo != "" {
		return p.claimRepo
	}
	return p.repo
}

// heldClaim is the item claim from the moment stepClaim places it until the dispatch either
// emits its prompt or aborts. It is the ONE place a post-claim abort releases: every return in
// dispatch() after the claim goes through settle, so a refusal later in the run (the decision
// gate, the model stamp, prompt assembly) never leaves the claim HELD for the next attempt to read
// as a LIVE holder (#2355). TestClaimReleaseChokepoint pins that shape.
type heldClaim struct {
	o            dispatchOpts
	tool, key    string
	repo, phrase string
	auth         claimAuth
	// home is the worktree this run created, set once it stands; "" when there is none, when
	// it must be kept (an adopted home, or a verifier's from its attestation on), or once abortHome
	// has handled it. A release that succeeds removes it (abortHome); when the release fails
	// the home stays, and settle names the exact command that reclaims it.
	home string
	// graph is the item's graph admission, nil outside the cohort. release settles it first, while
	// the claim that admission is bound to is still held.
	graph *graphRun
}

// release releases the claim once and returns releaseClaim's phrase; later calls return the
// same phrase without a second release.
func (h *heldClaim) release() string {
	if h.phrase == "" {
		unsettled := h.graph.abort()
		h.phrase = releaseClaim(h.o, h.tool, h.auth, h.key, h.repo)
		if h.home != "" && h.phrase == "released" {
			h.phrase += abortHome(h.o, h.home)
			h.home = "" // handled: the phrase above says whether it went
		}
		h.phrase += unsettled
	}
	return h.phrase
}

// abortHome removes the home an aborted dispatch created, through `deskwt remove` so every
// one of its gates (dirty, unpushed, a live claim, a foreign lock) still applies — never a
// raw delete. It runs only after the claim release succeeded: with the claim still held,
// deskwt would rightly refuse, and a home whose claim could not be released is evidence.
// A refusal is reported, never fatal: the abort's own error is what the caller acts on.
func abortHome(o dispatchOpts, home string) string {
	r := runCmd(o.root, "deskwt", "remove", home)
	if r.err != nil {
		return "; its worktree " + home + " was NOT removed (" + r.run.Said() + ") — remove it with " + removeCommand(home)
	}
	return "; its worktree " + home + " was removed"
}

// settle passes a nil error through (the dispatch succeeded and the claim is the agent's). A
// non-nil one releases the claim — unless an abort path already did and named it in its own
// message — and appends the outcome to the error, keeping its exit code.
func (h *heldClaim) settle(err error) error {
	if err == nil {
		return err
	}
	note := ""
	if h.phrase == "" {
		note = fmt.Sprintf(" The dispatch claim %s was %s, so a re-run is not refused behind it.", h.key, h.release())
	}
	if h.home != "" {
		note += fmt.Sprintf(" The worktree %s this run created is still in place; reclaim it with %s once the claim is released. "+
			"Cleanup is needed before reusing this directory name; review passes use fresh names.", h.home, removeCommand(h.home))
	}
	if note == "" {
		return err
	}
	if de, ok := err.(*deskkit.DeskError); ok {
		cp := *de
		cp.Msg += note
		return &cp
	}
	// Anything else — a plain error, or a *DeskError wrapped with %w — keeps its whole chain: the
	// note rides on a wrapper that Unwraps to err, so errors.As still reaches a wrapped DeskError's
	// Code, Err, RetryAfter and Finding (and ExitCodeOf still reads its Code).
	return &settledError{err: err, note: note}
}

// settledError is a post-claim abort's error with the claim-release outcome appended to its
// message. It adds text only; the cause and everything errors.As can reach through it are err's.
type settledError struct {
	err  error
	note string
}

func (e *settledError) Error() string { return e.err.Error() + e.note }
func (e *settledError) Unwrap() error { return e.err }

// claimAuth is the credential hand-off for every claim-tool child this verb starts (acquire,
// show, release) and, via scriptEnv, for the decision-gate script (issue 1146). Exactly one of
// the two claim carriers is populated per tool, matching how each tool reads its credential:
// the Go binary takes `--token-file <0600 path>` (args), the legacy script reads GH_TOKEN from
// its environment (env). A zero claimAuth means the claim child inherits
// the calling environment unchanged — the explicit-GH_TOKEN case, where the operator's export
// already IS the credential and both tools read it as-is.
//
// The token VALUE never appears in a message: source names the explicit export or the role and
// token-file PATH, which is what an operator needs and is safe to print.
//
// SCRIPT CHILDREN (issue 1146). The claim tool is not the only child that writes to the forge:
// the decision gate runs the consumer's tools/decision-issue.sh, a script that shells out to
// the forge CLI itself. A child named anything but the CLI never matched a "hand the token to
// `gh`" rule, so it ran on whatever login was ambient. scriptEnv is the ENVIRONMENT-shaped
// hand-over of the SAME credential — populated whatever shape the claim tool takes it in — so
// every script child this verb starts runs as the dispatching role, from ONE resolution (one
// mint, one identity for the claim and the decision issue alike). nil means the explicit
// GH_TOKEN export (inherited as-is) — or, on a zero claimAuth, that nothing was resolved,
// which stepDecision refuses rather than running the script on ambient auth.
type claimAuth struct {
	env    []string // non-nil REPLACES the child's environment (os/exec contract); nil inherits
	args   []string // appended after the verb's own positionals and flags
	source string   // for the claim-acquire report line

	scriptEnv    []string // env for a forge-CLI-shelling SCRIPT child (the decision gate); nil inherits
	scriptSource string   // for that child's report line
}

// resolveClaimAuth obtains the credential the claim child runs under. Issue 1151: the claim
// tools read only the AMBIENT credential — bare `gh api` in the script, GH_TOKEN/--token-file
// in the binary — so a dispatch from a sandboxed desk window, which holds no ambient `gh`
// login, failed closed at claim-acquire on every fresh item while every other write verb
// minted its own role token and succeeded. The mint is the dispatching loop's claim role
// (claimRoleForKit), taken here through mintTokenFn because the claim runs four steps before
// the stamp — which reads its own credential inside deskkit.ResolveForge. That is the stamp's
// role too, except for a verifier dispatch from a verify-desk window, which claims as verifier
// so its own window can advance and release the claim without a cross-role mint (#7815).
//
// PRECEDENCE. An explicit GH_TOKEN already in the environment wins and nothing is minted —
// but only once verifyInheritedToken shows it IS the dispatching role's credential (issue
// 1631: a launcher exported the operator's ambient login there, and the claim ran as the
// human). A verified export is read as-is by both tools — the Go binary via its env fallback
// (no --token-file is passed, because that flag would outrank the export inside the binary).
// Any other identity is ignored with a NOTICE and the role token minted; an unreadable one
// refuses. Otherwise the role token is minted and handed over
// in the tool's own shape: `--token-file <path>` for the binary (the minter's 0600 cache file,
// never a copy written anywhere new) and GH_TOKEN in the child environment for the script.
//
// FAIL CLOSED. A mint failure is UNVERIFIABLE and stops the dispatch before any claim child
// runs. The alternative — letting the child fall back to whatever `gh` is logged in as — is
// the field defect: nothing (401) in a sandboxed window, or a human OAuth login with no write
// on the target (404), and in the worst case a claim ref minted under a human's identity.
//
// FORGE (issue 1203). The GitHub App mint above is a GitHub-only custody. On a repo whose
// forge resolves to GitLab (ASSAY_REPO_FORGES=<slug>=gitlab) there is no App to mint against,
// and requiring a GitHub App ID there failed closed at claim-acquire even though deskboot had
// already cached the GitLab role PAT and every other write verb (deskpost/deskflip via
// deskkit.ResolveForge) uses it. So the claim child's credential FOLLOWS the resolved forge:
// GitLab-resolved repos hand the child the same role PAT custody the other verbs use, GitHub
// keeps the App mint unchanged. The explicit-GH_TOKEN override and the fail-closed direction
// hold for both — a forge that cannot be resolved refuses here, before any claim, rather than
// guessing.
func resolveClaimAuth(o dispatchOpts, repo string, forgeKind deskkit.ForgeKind, isScript bool) (claimAuth, error) {
	role := claimRoleForKit(o.kit)
	// forgeKind is pre-resolved by planClaim for review and verifier dispatches;
	// a worker dispatch leaves it empty, so resolve it HERE, at execution time — after every
	// caller-flag precondition has passed, so a flag-mistake refusal never pays for this git
	// read (the "nothing durable before the flags are good" contract the zero-process tests pin).
	kind := forgeKind
	if strings.TrimSpace(string(kind)) == "" {
		target, ferr := resolveTargetForge(repo, o.root)
		if ferr != nil {
			return claimAuth{}, ferr
		}
		kind = target.Kind
	}
	// ISSUE 1631. An inherited GH_TOKEN wins only once it is shown to BE the dispatching role's
	// credential. A launcher (a cell shim) exported the operator's ambient gh login there, and
	// this verb took it for a deliberate override: no mint, and the claim went out under the
	// human's identity. A token that is not the role's is dropped from this process — so neither
	// the claim child nor any later child inherits it — and the role token is minted below as if
	// nothing had been exported. One whose identity cannot be read refuses (verifyInheritedToken).
	if inherited := strings.TrimSpace(os.Getenv("GH_TOKEN")); inherited != "" {
		honoured, source, verr := o.verifyInheritedToken(role, repo, kind, inherited)
		if verr != nil {
			return claimAuth{}, verr
		}
		if honoured {
			return claimAuth{source: source, scriptSource: source}, nil
		}
		_ = os.Unsetenv("GH_TOKEN")
	}
	if kind == deskkit.ForgeGitLab {
		return resolveClaimAuthGitLab(role, repo, isScript)
	}
	tok, tokPath, err := mintTokenFn(role, repo)
	if err != nil {
		return claimAuth{}, deskkit.Unverifiable(fmt.Sprintf(
			"step %s: the %s App installation token for %s could not be minted or read (%s): %v — so the "+
				"identity the claim would be taken under cannot be established. NO claim was attempted: the "+
				"claim tool is never run on the ambient `gh` credential (nothing at all in a sandboxed desk "+
				"window, or a human login with no write on the target — the two ways this step failed before "+
				"it minted its own token). Export the role App's own token as GH_TOKEN to override the mint deliberately.",
			stepClaimAcquire, role, deskkit.OwnerOf(repo), tokenPathForMessage(tokPath), err), err)
	}
	scriptEnv := append(os.Environ(), "GH_TOKEN="+tok)
	scriptSource := fmt.Sprintf("the %s App token (GH_TOKEN in the child environment, %s)", role, tokenPathForMessage(tokPath))
	if isScript {
		return claimAuth{env: scriptEnv, source: scriptSource, scriptEnv: scriptEnv, scriptSource: scriptSource}, nil
	}
	if strings.TrimSpace(tokPath) == "" {
		return claimAuth{}, deskkit.Unverifiable(fmt.Sprintf(
			"step %s: the %s App installation token for %s was minted but the minter named no token file, "+
				"so it cannot be handed to %s as --token-file. NO claim was attempted.",
			stepClaimAcquire, role, deskkit.OwnerOf(repo), goClaimBinary), nil)
	}
	return claimAuth{
		args:         []string{"--token-file", tokPath},
		source:       fmt.Sprintf("the %s App token (--token-file, %s)", role, tokenPathForMessage(tokPath)),
		scriptEnv:    scriptEnv,
		scriptSource: scriptSource,
	}, nil
}

// verifyInheritedToken decides whether an inherited GH_TOKEN may stand in for the role mint
// (issue 1631). It answers one of three ways:
//
//   - honoured (true, source): the token IS the dispatching role's credential — on GitHub, the
//     account it acts as (one GraphQL viewer read, tokenIdentityFn) is the role's App as the
//     roster binds it, login and pinned bot USER id alike; on GitLab, it is byte-equal to the
//     role's PAT custody file. The operator's deliberate override keeps working exactly as before.
//     The GitHub read is built by the forge resolver for the TARGET repo and the origin read from
//     --root (deskkit.GitHubTokenIdentityForRepo), so the inherited token is offered only to the
//     host the role's own GitHub credential would be — a non-github.com origin refuses unsent.
//   - ignored (false, "", nil): it is readably SOMEONE ELSE — a human login, another role's App, a
//     different PAT. A NOTICE says so on stderr and the caller mints the role token instead.
//   - refused (error): whose it is cannot be established — the probe failed (transport, 401), the
//     roster binds no identity to the role, or the GitLab custody is unreadable. Nothing is
//     claimed: the claim is never taken under a credential whose identity is unknown, and it is
//     never silently swapped for one either. Unsetting GH_TOKEN is always the way through.
//
// The token VALUE never appears in any message; the login it acts as, and paths, do.
func (o dispatchOpts) verifyInheritedToken(role, repo string, kind deskkit.ForgeKind, tok string) (bool, string, error) {
	if kind == deskkit.ForgeGitLab {
		custody, custodyPath, err := deskkit.GitLabRoleToken(role)
		if err != nil {
			return false, "", deskkit.RefusedWithCause(fmt.Sprintf(
				"step %s: a GH_TOKEN is exported in this environment, but on a GitLab repo it is honoured only "+
					"when it IS the %s role's GitLab PAT, and that custody could not be read to compare against (%v). "+
					"The export was NOT used, and NO claim was attempted. Provision the role's GitLab PAT custody "+
					"file, or unset GH_TOKEN.", stepClaimAcquire, role, err), err)
		}
		if strings.TrimSpace(custody) == tok {
			return true, fmt.Sprintf("the GH_TOKEN exported in this environment (verified: it is the %s GitLab role PAT, %s)",
				role, tokenPathForMessage(custodyPath)), nil
		}
		noticeIgnoredToken(role, "is not the "+role+" GitLab role PAT ("+tokenPathForMessage(custodyPath)+")")
		return false, "", nil
	}
	expected := deskkit.RoleAppLoginOrEmpty(role)
	owner, name, _ := strings.Cut(repo, "/")
	id, err := tokenIdentityFn(deskkit.ForgeRepo{Owner: owner, Name: name}, targetOriginURL(o.root), tok)
	if err != nil {
		return false, "", deskkit.Unverifiable(fmt.Sprintf(
			"step %s: a GH_TOKEN is exported in this environment, but the account it acts as could not be read "+
				"(%v). It is honoured only when it is the %s App's own token (%s), so it was NOT used, and NO claim "+
				"was attempted — the claim is never taken under a credential whose identity cannot be established. "+
				"Unset GH_TOKEN to let this verb mint the %s App token itself.",
			stepClaimAcquire, err, role, expected, role), err)
	}
	login := deskkit.StripControl(id.Login)
	match, bound := id.ActsAsRole(role)
	if !bound {
		return false, "", deskkit.Refused(fmt.Sprintf(
			"step %s: a GH_TOKEN is exported in this environment (it acts as %s), but the roster binds no App "+
				"identity to the %s role, so whether it is that role's App cannot be checked. It was NOT used, and "+
				"NO claim was attempted. Bind the role in %s, or unset GH_TOKEN.",
			stepClaimAcquire, login, role, deskkit.EnvTrustedBotSlugs))
	}
	if match {
		return true, fmt.Sprintf("the GH_TOKEN exported in this environment (verified: it acts as %s, the %s App)", login, role), nil
	}
	noticeIgnoredToken(role, fmt.Sprintf("acts as %s, not the %s App (%s)", login, role, expected))
	return false, "", nil
}

// noticeIgnoredToken is the one line an ignored inherited GH_TOKEN earns: it is not an error (the
// dispatch goes ahead under the role's own token), but a silent swap would hide a launcher that is
// putting the wrong credential in front of every desk verb.
func noticeIgnoredToken(role, why string) {
	fmt.Fprintf(os.Stderr, "deskdispatch: NOTICE — step %s: the GH_TOKEN inherited by this process %s. It is "+
		"NOT treated as an operator override and is IGNORED; the %s role token is minted instead (issue 1631: a "+
		"launcher can export an ambient human login there). Export the %s App's own token to override the mint.\n",
		stepClaimAcquire, why, role, role)
}

// resolveClaimAuthGitLab is resolveClaimAuth's GitLab branch: it reads the role's already-
// provisioned GitLab PAT custody file (deskkit.GitLabRoleToken — the same custody
// deskpost/deskflip act under, NEVER the GitHub App minter) and hands it to the claim child in
// the tool's own shape. The Go binary (deskclaim-ref) resolves the forge itself and picks the
// GitLab git-basic-auth username (oauth2), so it needs only the right token file via
// --token-file; the legacy script reads GH_TOKEN/GITLAB_TOKEN from its environment, so both are
// set. A missing/loose/empty custody file is Refused (exit 5) — a precondition an operator
// fixes — and stops the dispatch before any claim child runs, the same fail-closed direction
// the GitHub mint takes. The token VALUE never appears in a message; the PATH and role do.
func resolveClaimAuthGitLab(role, repo string, isScript bool) (claimAuth, error) {
	tok, tokPath, err := deskkit.GitLabRoleToken(role)
	if err != nil {
		return claimAuth{}, deskkit.RefusedWithCause(fmt.Sprintf(
			"step %s: the %s GitLab role PAT for %s could not be read (%s) — so the identity the claim "+
				"would be taken under cannot be established. NO claim was attempted: the claim tool is never "+
				"run on the ambient credential. Provision the role's GitLab PAT custody file, or export "+
				"the role's own GitLab PAT as GH_TOKEN to override deliberately.",
			stepClaimAcquire, role, deskkit.OwnerOf(repo), err), err)
	}
	scriptEnv := append(os.Environ(), "GH_TOKEN="+tok, "GITLAB_TOKEN="+tok)
	scriptSource := fmt.Sprintf("the %s GitLab role PAT (GH_TOKEN/GITLAB_TOKEN in the child environment, %s)", role, tokenPathForMessage(tokPath))
	if isScript {
		return claimAuth{env: scriptEnv, source: scriptSource, scriptEnv: scriptEnv, scriptSource: scriptSource}, nil
	}
	if strings.TrimSpace(tokPath) == "" {
		return claimAuth{}, deskkit.Unverifiable(fmt.Sprintf(
			"step %s: the %s GitLab role PAT for %s was read but named no custody file, so it cannot be "+
				"handed to %s as --token-file. NO claim was attempted.",
			stepClaimAcquire, role, deskkit.OwnerOf(repo), goClaimBinary), nil)
	}
	return claimAuth{
		args:         []string{"--token-file", tokPath},
		source:       fmt.Sprintf("the %s GitLab role PAT (--token-file, %s)", role, tokenPathForMessage(tokPath)),
		scriptEnv:    scriptEnv,
		scriptSource: scriptSource,
	}, nil
}

// claimedClaimTTL is the age past which a `state=claimed` dispatch claim — acquired but never
// advanced to `dispatched` — is DEAD (its dispatcher never reached the `progress` verb). It
// mirrors the two-phase dispatch-claim contract's CLAIMED_TTL_MIN. The `dispatched` half of
// that contract IS deskkit.DefaultStaleClaim (the one named "120m, no live branch" constant,
// reused so the two do not drift); the `claimed` half has no deskkit constant to borrow, so it
// is named here against the same contract rather than as a bare literal.
const claimedClaimTTL = 20 * time.Minute

// claimLineFields reads the `state=` and `age=<N>m` fields from the claim tool's primary HELD
// line by their POSITION in the wire grammar, never by the first match anywhere on the line.
// The tool prints `HELD <id> — dispatch-claim <id> owner=… state=… branch=… [note=…] at=<date>
// age=<N>m[ PREPARED-NOT-LAUNCHED …]`. The note is holder-written text: a steal reason, or a tag
// minted by another writer, can leave whitespace in it, so a note may hold standalone `state=`
// or `age=` words (medici-finance/assay#7305). So:
//
//   - state is the first `state=` word BEFORE the first `note=` word, where the builder writes
//     it; one found only after the note is not the claim's own and reads as absent;
//   - age is the LAST `age=` word on the line: the tool writes its own after the whole claim
//     message, and the PREPARED-NOT-LAUNCHED suffix carries no `age=` word. An unreadable last
//     age (`age=?m`) stays unreadable; it never falls back to an earlier, note-supplied one.
func claimLineFields(line string) (state, age string) {
	inNote := false
	for _, word := range strings.Fields(line) {
		if strings.HasPrefix(word, "note=") {
			inNote = true
		}
		if v, ok := strings.CutPrefix(word, "state="); ok && !inNote && state == "" {
			state = v
		}
		if v, ok := strings.CutPrefix(word, "age="); ok {
			age = v
		}
	}
	return state, age
}

// holderIsStale reports whether a claim tool's primary HELD line describes a holder past its
// state's TTL — a DEAD claim the two-phase dispatch-claim contract makes reclaimable, not a live
// holder. The fields come from claimLineFields, never from a first match on the line.
//
// The TTLs are that contract: state=dispatched → deskkit.DefaultStaleClaim (120m),
// state=claimed → claimedClaimTTL (20m). A missing or unparseable state/age, or an
// unrecognised state, yields FALSE — a claim this verb cannot PROVE dead is treated as live
// and never reported as reclaimable, the same fail-closed direction deskkit's own isStale
// takes (never steal a claim you cannot prove is dead). state and ageMin are returned for the
// message even when stale is false, so the caller can name what it read.
func holderIsStale(line string) (stale bool, state string, ageMin int) {
	ageMin = -1
	rawState, rawAge := claimLineFields(line)
	state = strings.ToLower(rawState)
	digits, ok := strings.CutSuffix(rawAge, "m")
	if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" {
		return false, state, ageMin
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return false, state, ageMin
	}
	ageMin = n

	var ttlMin int
	switch state {
	case "dispatched":
		ttlMin = int(deskkit.DefaultStaleClaim.Minutes())
	case "claimed":
		ttlMin = int(claimedClaimTTL.Minutes())
	default:
		return false, state, ageMin // unknown/absent state — cannot prove dead
	}
	return ageMin >= ttlMin, state, ageMin
}

// stepRoster registers the work entry when a PR is already known.
//
// At first dispatch there is usually no PR yet, and the roster's work entry is keyed on
// one. Rather than inventing a placeholder number — a roster row pointing at a PR that
// does not exist is worse than no row, because a sweep will act on it — the registration
// becomes the AGENT's first act after its PR opens, and the exact command is carried in
// the prompt. This step says which of the two happened; it never goes silent.
func stepRoster(o dispatchOpts, repo string) string {
	if o.kit == "verifier" {
		return "VERIFIER: pre-work attestation is the run target; no PR roster entry is fabricated"
	}
	if o.pr <= 0 {
		return "DEFERRED: no PR yet — the agent self-registers the instant its draft PR opens " +
			"(the exact command is in the emitted prompt)"
	}
	short := shortRepo(repo)
	r := runCmd("", "deskroster", "set", "--repo", short, "--pr", fmt.Sprint(o.pr), "--what", o.item)
	if r.err != nil {
		// A roster row is a legibility aid, not a correctness gate: the claim already
		// serialises the dispatch. Failing the whole dispatch here would trade a real
		// dispatch for a bookkeeping miss, so this reports and continues — loudly.
		return fmt.Sprintf("WARNING: could not register %s#%d on the roster (%s) — dispatch continues; "+
			"`deskroster list` will not show this work until the agent registers it", short, o.pr, r.run.Said())
	}
	return fmt.Sprintf("OK: %s#%d registered", short, o.pr)
}

// stepDecision ensures a human-gated item has a decision issue in front of the human
// BEFORE its agent starts.
//
// The gate exists because a human-gated item used to wait on a decision nobody had been
// asked to make: the item sat there with the human-decision surface empty. Filing at first
// dispatch is what puts a concrete thing in the queue. The consumer script owns the
// content rules and the dedupe; this verb only ensures it runs at the right moment.
// Its caller-controlled preconditions — the --gate-human/--brief pairing and the script's
// presence — are validated in validateCallerPreconditions, before the claim exists. What
// remains here is only what running the script can tell us.
//
// THE SCRIPT RUNS AS THE DISPATCHING ROLE, NEVER ON AMBIENT AUTH (issue 1146). The decision
// script files a forge issue by shelling out to the forge CLI itself, so it authenticates from
// its environment. It is handed auth.scriptEnv — the environment-shaped form of the credential
// the claim step resolved (resolveClaimAuth, before the claim: a mint failure has already
// stopped the dispatch with nothing durable taken). With no handed-over environment AND no
// explicit GH_TOKEN export, this REFUSES rather than start the script: an unresolved credential
// reaching here is a wiring defect, and running the script anyway would file the decision issue
// under whatever login the calling shell holds — the gap this step exists not to have.
//
// A RECORDED RULING (#2079) is the one other way through: when the brief transcribes its human's
// ruling as a decision record (recordedruling.go), the record's ruling is corroborated through
// statusgen under the SAME handed-over credential, and on a pass no decision issue is ensured —
// the decision it would ask for is already made. A ruling that does not corroborate REFUSES.
func stepDecision(o dispatchOpts, gateHuman bool, target decisionTarget, script string, ruling *recordedRuling, auth claimAuth) (string, error) {
	if !gateHuman {
		return "SKIPPED: item is not human-gated", nil
	}
	repo := target.repo
	if strings.TrimSpace(repo) == "" {
		return "", deskkit.Unverifiable(fmt.Sprintf(
			"step %s: no decision repo was resolved for %s, so the gate cannot say where its issue lives. NOT run.",
			stepDecisionGate, o.brief), nil)
	}
	// The PATH port resolves the dispatching role's own credential itself and reads none from
	// its environment, so only an environment-authenticated child — the script, or the ruling
	// corroboration — needs the handed-over credential.
	port := script == goDecisionBinary
	if (ruling != nil || !port) && auth.scriptEnv == nil && strings.TrimSpace(os.Getenv("GH_TOKEN")) == "" {
		child := script
		if ruling != nil {
			child = statusgenBinary
		}
		return "", deskkit.Unverifiable(fmt.Sprintf(
			"step %s: no credential was handed to %s and no GH_TOKEN is exported, so the decision issue for %s "+
				"would be filed under the AMBIENT forge login. NOT run: this verb never starts a forge-writing "+
				"script on ambient auth. Export GH_TOKEN to choose the identity deliberately.",
			stepDecisionGate, child, o.brief), nil)
	}
	if ruling != nil {
		return checkRecordedRuling(o, ruling, auth.scriptEnv)
	}
	// Either tool runs from --root, so a brief under --root keeps the caller's own relative
	// spelling (briefArg); a brief found only under --claim-root is handed over by its resolved
	// absolute path, so the gate is filed from the SAME file the gate detection read.
	var r runResult
	source := auth.scriptSource
	if port {
		// The port takes the script's argv plus --as: the role the claim was taken under, whose
		// own credential it resolves through the roster. It is handed no credential.
		role := claimRoleForKit(o.kit)
		r = runCmdEnv(o.root, nil, goDecisionBinary, "ensure", briefArg(o), "--repo", repo, "--at", "start", "--as", role)
		source = "the " + role + " role credential (resolved by " + goDecisionBinary + ")"
	} else {
		r = runCmdEnv(o.root, auth.scriptEnv, script, "ensure", briefArg(o), "--repo", repo, "--at", "start")
	}
	if r.err != nil {
		return "", r.run.FailVerbatim(deskkit.ExitUnverifiable, fmt.Sprintf(
			"step %s: the decision-issue gate for %s could not be ensured (%s) — a possible duplicate is the "+
				"cheap direction and a missing gate is the expensive one, so this fails closed.",
			stepDecisionGate, o.brief, r.run.Said()))
	}
	return "OK: " + firstLine(r.stdout) + ", authenticated by " + source, nil
}

// stepStamp computes the dispatcher's model attestation and applies it when a PR is known.
//
// THE STAMP IS ATTESTATION OF DISPATCH, NOT SURVEILLANCE OF EXECUTION. The dispatcher
// knows exactly which model it launched; that is the one input on this axis that is not
// self-report. It does NOT claim to have observed every token the agent later produced.
// The labels are therefore applied under the DISPATCHER's identity — a stamp an agent
// could apply to itself reads as indeterminate by design, which is the whole point.
//
// With no --pr there is no PR to label yet, so the step computes and VALIDATES the labels
// and emits them for the moment the draft PR opens. Validating early is deliberate: a
// malformed slug discovered at label time is discovered after the agent has already run.
func stepStamp(o dispatchOpts, repo string) (string, error) {
	if strings.TrimSpace(o.model) == "" {
		return "SKIPPED: no --model given — this dispatch contributes NO model-keyed signal " +
			"(unknown is never a default model)", nil
	}
	// The slug and tier were already validated in validateCallerPreconditions, before the
	// claim existed; this re-derives the labels from the same inputs. An error here would
	// mean the two calls disagreed, which is a defect rather than a caller mistake — so it
	// is UNVERIFIABLE, not a refusal, and it names the contradiction.
	stampKind := stampKindForKit(o.kit)
	labels, err := stampKind.Labels(o.model, o.tier)
	if err != nil {
		return "", deskkit.Unverifiable(fmt.Sprintf(
			"step %s: the model stamp validated before the claim was taken but will not build now (%v) — "+
				"the two reads of the same inputs disagree", stepModelStamp, err), err)
	}
	if o.pr <= 0 {
		return "PENDING: apply " + strings.Join(labels, " + ") +
			fmt.Sprintf("; send the opened PR and this dispatch selection to the coordinator desk; coordinator runs deskdispatch --stamp-only --repo %s --pr <N> --model %s --tier %s --kit %s after the draft PR opens; never run this as the worker", repo, o.model, o.tier, o.kit), nil
	}
	// The identity comes FIRST, before any label is written. The role is the one deskkit
	// declares as the dispatcher — the same declaration the floor's reader resolves the
	// accepted applier login from — so the identity a stamp is WRITTEN under and the
	// identity it is VERIFIED against cannot drift apart. Writing the labels under the
	// calling session's own credential is what made a correctly dispatched strong-tier PR
	// read as a forged self-report and refuse every verdict and ready-flip on it.
	//
	// A credential the resolver cannot read is UNVERIFIABLE and stops the step: the
	// alternative — stamping under the ambient credential — produces an attestation the floor
	// must refuse, and a PR carrying an untrusted stamp is in a WORSE state than an unstamped
	// one (absent reads UNKNOWN and proceeds with a NOTICE). So no stamp at all is the safe
	// failure here.
	//
	// THE LANE'S OWN DISPATCHER. The role resolved here is the role that DISPATCHED this
	// session, which is not always the desk App: the review lane is dispatched by the
	// reviewer App, and stamping a review dispatch under the desk App would re-open the
	// dispatcher/applier split from the other side — an attestation written by an identity
	// that did not launch the session. deskkit accepts both roles (DispatcherRoles) precisely
	// so each lane's own dispatcher can attest for it, and stampRole is where that choice is
	// made once for every stamp this verb writes.
	//
	// THE FORGE IS RESOLVED, NEVER CHOSEN. ResolveForge answers GitHub or GitLab from the
	// roster/remote and reads the lane's own dispatcher credential for whichever it is (a
	// GitHub App installation token, a GitLab PAT). Every read and write below goes through
	// that one backend — the same seam the queue-label step uses — so a GitLab-served project
	// is stamped by the same code path a GitHub one is. Before #1154 this step read and wrote
	// labels through the GitHub CLI, so a stamped review dispatch on a GitLab project failed
	// closed here and the forge-neutral queue label (step 6) was never reached.
	stampRole := stampRoleForKit(o.kit)
	fr, ferr := forgeRepoOf(repo)
	if ferr != nil {
		return "", deskkit.Unverifiable(fmt.Sprintf("step %s: %v", stepModelStamp, ferr), ferr)
	}
	fg, res, rerr := deskkit.ResolveForge(fr, stampRole)
	if rerr != nil {
		return "", deskkit.Unverifiable(fmt.Sprintf(
			"step %s: the forge serving %s could not be resolved under the %s role, or that role's credential "+
				"could not be read (%s) — so the identity the stamp would be applied under cannot be "+
				"established. NO label was applied: a stamp written under this session's own credential reads "+
				"as a non-dispatcher stamp and refuses every authority-bearing write on the PR, which is worse "+
				"than leaving it unstamped.",
			stepModelStamp, repo, stampRole, firstLine(rerr.Error())), rerr)
	}
	forge := string(res.Kind)

	// RE-STAMP, NOT ADD-ON-TOP. Labels are a SET, so applying a label the PR already carries
	// is a NO-OP — the kind-scoped reader must instead verify a complete, trusted pair.
	// Re-running this step therefore changed nothing on the PRs that needed it most. A
	// forge's label history is APPEND-ONLY, so the only repair it offers is to REMOVE the
	// offending labels and re-apply the intended pair under the dispatcher; that is what the
	// kind-scoped reader resolves (the actor of the last standing application event), so it is
	// what this step must do. The set to remove comes from stampKind.ReStampRemovals:
	// every present label of this kind that is not part of the pair being applied (a
	// conflicting, stale, or malformed stamp — INCLUDING one an earlier run of the dispatcher
	// itself left), plus any half of the pair whose standing application is foreign. Clearing
	// only the foreign labels (the old ForeignStampLabels set) left a dispatcher-applied
	// conflicting label standing, so the re-dispatch reported OK while readback kept
	// failing — the present-but-unreadable deadlock this recovery exists to break. Reader
	// and writer project the standing-applier resolution from one place — and read it through
	// the same two enumerated operations (GetPullRequest for the present set, ListLabelEvents
	// for who applied each) — so they cannot disagree about it.
	//
	// The reads are UNVERIFIABLE on failure rather than best-effort: proceeding blind would
	// silently re-create the no-op — the labels would be "applied" and the PR would still
	// carry the foreign stamp, which is the failure this whole step exists to prevent.
	change, perr := fg.GetPullRequest(fr, o.pr)
	if perr != nil {
		return "", deskkit.Unverifiable(fmt.Sprintf(
			"step %s: could not read the labels currently on %s#%d through the %s backend (%s) — whether "+
				"this PR already carries a foreign stamp is unknown, and adding a label over one is a no-op, "+
				"so stamping blind would report success on a PR that stays refused.",
			stepModelStamp, repo, o.pr, forge, firstLine(perr.Error())), perr)
	}
	if change == nil {
		return "", deskkit.Unverifiable("model-stamp: forge returned no change", nil)
	}
	if o.stampOnly && (change.State != "open" || change.MergedAt != "") {
		return "", deskkit.Refused("stamp-only requires an open change")
	}
	// A resume dispatch onto a change that names a worker attestation never writes the
	// authoring pair: the record's original author stands, and only --stamp-only, bound to that
	// record below, may write it (#8122). Read-only; returns before any write or dry-run plan.
	if held, ok := attestedResumeHold(o, repo, change); ok {
		return held, nil
	}
	// A change admitted under a worker pre-work attestation is stamped only with the selection,
	// repository, kit and branch that attestation binds (#3056). Read-only; refuses before any write.
	bound := ""
	if o.stampOnly {
		var berr error
		if bound, berr = checkStampOnlyAttestation(o, fg, fr, change); berr != nil {
			return "", berr
		}
	}
	events, eerr := fg.ListLabelEvents(fr, o.pr)
	if eerr != nil {
		return "", deskkit.Unverifiable(fmt.Sprintf(
			"step %s: could not read the label history of %s#%d through the %s backend (%s) — WHO applied "+
				"the stamp this PR carries cannot be established, so a foreign application could not be "+
				"replaced.",
			stepModelStamp, repo, o.pr, forge, firstLine(eerr.Error())), eerr)
	}
	tl := deskkit.StampTimeline{Present: change.Labels, Events: events}
	// A family alias (`opus`) over a standing full id of that family (`claude-opus-5-5`) keeps
	// the full id, so two spellings of one model never replace each other. Only when NO
	// attestation is named: a bound run stamps exactly the selection the record binds, so a
	// settlement never replaces an attestation that is already bound. The receipt says so.
	settled := ""
	if bound == "" {
		asked := labels
		labels = stampKind.SettleRequest(tl, labels, deskkit.IsStampAuthorityLogin)
		if !slices.Equal(asked, labels) {
			settled = fmt.Sprintf(" (SETTLED: requested %s kept as the standing %s, the full id of that model family)",
				asked[0], labels[0])
		}
	}
	// Only labels of THIS kit's pair are read, removed or verified: an authoring re-stamp
	// never removes a review session's dispatched-* pair, and the reverse (#2760).
	stale := stampKind.ReStampRemovals(tl, labels, deskkit.IsStampAuthorityLogin)
	if o.dryRun {
		return fmt.Sprintf("PLAN: repo=%s pr=%d role=%s model=%s tier=%s remove=%v apply=%v (%s)%s; nothing written or verified", repo, o.pr, stampRole, o.model, o.tier, stale, labels, forge, bound+settled), nil
	}
	if len(stale) == 0 && labelsPresent(change.Labels, labels) {
		// An IDENTICAL stamp already standing under the dispatcher is a no-op: nothing is
		// removed and nothing is re-applied, so a re-dispatch neither churns the label
		// history nor leaves the PR briefly unstamped.
		return fmt.Sprintf("OK: verified %s already standing on %s#%d under accepted stamp authority (%s)%s — an identical stamp is a no-op, nothing was written",
			strings.Join(labels, " + "), repo, o.pr, forge, bound+settled), nil
	}
	if err := deskkit.ApplyVerifiedStamp(fg, fr, o.pr, deskkit.TargetChange, stampKind, labels, deskkit.IsStampAuthorityLogin); err != nil {
		return "", err
	}
	// BOTH events are reported. A silent removal is a label disappearing from a PR with no
	// record of why; the removal is half the repair and belongs in the step report next to
	// the application it made possible.
	restamped := ""
	if len(stale) > 0 {
		restamped = fmt.Sprintf(" (RE-STAMPED: removed %s — a conflicting, stale, or foreign-applied "+
			"stamp its reader cannot accept — before applying the intended stamp, since adding over a "+
			"present label is a no-op)", strings.Join(stale, " + "))
	}
	if stampKind == deskkit.StampAuthored {
		return fmt.Sprintf("OK: applied and verified %s to %s#%d as the %s App — the authoring attestation; "+
			"no dispatched-* label was read or written, and the capability floor does not read this pair (%s)%s%s",
			strings.Join(labels, " + "), repo, o.pr, stampRole, forge, restamped, bound+settled), nil
	}
	return fmt.Sprintf("OK: applied and verified %s to %s#%d as the %s App, the identity the capability floor accepts (%s)%s%s",
		strings.Join(labels, " + "), repo, o.pr, stampRole, forge, restamped, settled), nil
}

// labelsPresent reports whether every wanted label is already on the change, by the same
// case-insensitive comparison the stamp reader uses for label names.
func labelsPresent(present, want []string) bool {
	for _, w := range want {
		found := false
		for _, p := range present {
			if strings.EqualFold(strings.TrimSpace(p), strings.TrimSpace(w)) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// forgeRepoOf splits an owner/name slug into the coordinate the Forge seam addresses.
func forgeRepoOf(repo string) (deskkit.ForgeRepo, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" {
		return deskkit.ForgeRepo{}, fmt.Errorf("repo %q does not split into owner/name", repo)
	}
	return deskkit.ForgeRepo{Owner: owner, Name: name}, nil
}

// applyQueueLabelFn applies the review-lane queue label to a picked-up change. It is a SEAM
// so a full-run dispatch test drives the step without real forge credentials or network. The default resolves the forge under the reviewer role and calls
// the forge's idempotent label ensure+apply — the SAME forge-neutral path deskflip's
// ensureLabelSwap uses, so GitHub and GitLab are labelled by one code path.
var applyQueueLabelFn = applyQueueLabelReal

// applyQueueLabelReal resolves the forge serving repo under the reviewer role and applies
// queueLabelAuthorizationNeeded to the change, creating the label first if the repo does not
// carry it (Forge.ApplyLabels' ensure step is idempotent — an already-exists is the success
// case). It returns the labels actually added (empty when the label was already present) and
// the resolved forge kind for the step report. Credential custody (GitHub App token / GitLab
// PAT) is resolved inside ResolveForge; this never touches the deskpost verdict-write path.
func applyQueueLabelReal(repo string, pr int) (added []string, forge string, err error) {
	fr, ferr := forgeRepoOf(repo)
	if ferr != nil {
		return nil, "", ferr
	}
	fg, res, rerr := deskkit.ResolveForge(fr, deskkit.ReviewDispatcherRole)
	if rerr != nil {
		return nil, "", rerr
	}
	out, aerr := fg.ApplyLabels(fr, pr, deskkit.LabelChange{
		Target: deskkit.TargetChange,
		Add: []deskkit.LabelSpec{{
			Name:        queueLabelAuthorizationNeeded,
			Color:       queueLabelColorHex,
			Description: "Queue: this change is in the review lane and still needs the reviewer's work before it is ready for a human",
		}},
	})
	if aerr != nil {
		return nil, string(res.Kind), aerr
	}
	if out != nil {
		added = out.Added
	}
	return added, string(res.Kind), nil
}

// stepQueueLabelApply applies the review-lane queue label when a reviewer is dispatched onto
// a known change, and is a documented no-op otherwise.
//
//   - Not a review dispatch → SKIPPED: the queue label is a review-lane signal only.
//   - Review dispatch with no --pr → DEFERRED: there is no change to label yet.
//   - Review dispatch with --pr → apply authorization-needed, idempotently and NON-FATALLY.
//
// It never returns an error: a queue label is a legibility aid, not a correctness gate (the
// claim already serialises the dispatch), so a forge/credential failure is a loud WARNING and
// the dispatch continues — the same contract as stepRoster and deskflip's ensureLabelSwap.
func stepQueueLabelApply(o dispatchOpts, repo string) string {
	if !reviewKit(o.kit) {
		kind := strings.TrimSpace(o.kit)
		if kind == "" {
			kind = "worker"
		}
		return "SKIPPED: authorization-needed is a review-lane signal; this is a " + kind + " dispatch"
	}
	if o.pr <= 0 {
		return "DEFERRED: no --pr — there is no change to label yet; authorization-needed is " +
			"applied when a reviewer is dispatched onto a known MR/PR"
	}
	added, forge, err := applyQueueLabelFn(repo, o.pr)
	if err != nil {
		return fmt.Sprintf("WARNING: could not apply %s on %s#%d (%s) — the queue label is a "+
			"provisioning/credential gap to file; the review dispatch stands (the label is a "+
			"legibility aid, not a claim on the change)",
			queueLabelAuthorizationNeeded, repo, o.pr, firstLine(err.Error()))
	}
	if len(added) == 0 {
		return fmt.Sprintf("OK: %s already present on %s#%d (%s)",
			queueLabelAuthorizationNeeded, repo, o.pr, forge)
	}
	return fmt.Sprintf("OK: applied %s on %s#%d (%s)",
		queueLabelAuthorizationNeeded, repo, o.pr, forge)
}

// stampRoleForKit names the App identity a dispatch of this kit must stamp under: the role
// that actually DISPATCHED the session.
//
// The review lane is dispatched by the reviewer App (review-desk drives its own reviewers),
// every other lane by the desk App. The floor accepts both, and only these two — so this
// choice is the writer's half of the same one-list rule deskkit.DispatcherRoles holds for the
// reader: a lane whose dispatcher is not in that set has no way to mint a trusted stamp, which
// is the fail-closed direction.
func stampRoleForKit(kit string) string {
	if reviewKit(kit) {
		return deskkit.ReviewDispatcherRole
	}
	return deskkit.DispatcherRole
}

// claimRoleForKit names the App role every write to this dispatch's CLAIM runs under: the
// acquire (and the show on contention), the release on an abort, the decision gate that rides
// the same credential resolution, and every claim command printed for the dispatching window
// (the NOT LAUNCHED progress/release hint, the stale-claim steal hint, the release-by-hand hint).
//
// One role for all of them, and it is the dispatching loop's own (#7815). A verify-desk window
// that claimed as the desk App could advance and release its own claim only through a
// cross-role desk mint, which a session's permission layer is right to refuse; when it did,
// verifier dispatch stopped and the prepared claims expired at their TTL. So a verifier
// dispatch from a window whose loop acts as the verifier role claims as verifier, and the
// printed follow-up commands name the verifier credential that window already holds.
//
// Every other case keeps stampRoleForKit: the-desk claims as desk, a review kit as reviewer,
// a worker kit as desk. An unset or unknown loop also falls back, so the printed command
// still meets desktoken's own loop check. The claim's holder is the session name the claim
// tool records, never the App, so no claim reader changes with the role it is written under.
// The model stamp is a separate attestation and stays on stampRoleForKit.
func claimRoleForKit(kit string) string {
	if verifierKit(kit) {
		if role, _, err := deskkit.SessionTokenRole(toolName); err == nil && role == verifierClaimRole {
			return verifierClaimRole
		}
	}
	return stampRoleForKit(kit)
}

// verifierClaimRole is the App role a verify-desk window claims a verifier dispatch under.
const verifierClaimRole = "verifier"

// stampKindForKit picks the label pair a kit's stamp is written to (#2760). The review
// and verifier kits write dispatched-*, the session attestation their readers consume.
// Worker kits stamp the session that AUTHORS the change, so they write authored-* and
// never touch dispatched-*. Verifier issue admission retains its separate apply path.
// When both used dispatched-*, whichever stamp ran later replaced the other.
func stampKindForKit(kit string) deskkit.StampKind {
	if reviewKit(kit) || verifierKit(kit) {
		return deskkit.StampDispatch
	}
	return deskkit.StampAuthored
}

// tokenPathForMessage renders the token file path for a step report or refusal. The PATH is
// what an operator needs and is safe to print; the token VALUE never is, and never reaches
// a message from anywhere in this verb. The claim step (resolveClaimAuth) is its caller.
func tokenPathForMessage(path string) string {
	if strings.TrimSpace(path) == "" {
		return "the minter named no token path"
	}
	return "token file " + path
}

// validTier checks the tier against the dispatch-tier vocabulary the stamp reader owns,
// through the one normalisation the stamp label and the dispatch record also use.
func validTier(t string) bool {
	_, ok := deskkit.CanonicalDispatchTier(t)
	return ok
}

// consumerHelper is one consumer script this verb wraps, with its PATH port: the binary the
// resolver looks up BEFORE the file under the resolved root (the claim tool's order, issue
// 1151). "" = no port ships, so the file under the resolved root is the ONLY location and its
// absence is a refusal. pathPort must name a lookup the resolver really performs —
// TestHelperPathPortsAreLookedUp fails if an entry claims a port no lookup honours.
type consumerHelper struct {
	rel      string
	pathPort string
}

// consumerHelpers is EVERY consumer script this verb wraps. It is the one list the
// missing-helper refusals read their PATH half from, and the class guard in
// decisionhelper_test.go fails if a wrapped `tools/*.sh` is declared without joining it — so
// a new helper cannot ship with a refusal that names one directory and leaves the operator to
// guess whether anywhere else was consulted (the shape the decision gate's refusal had).
//
// Both helpers have a PATH port (issue 6131 shipped the decision helper's), so a target repo
// that carries neither script dispatches with no --claim-root once desk-tools is installed.
// TestHelperPathPortsAreBuilt fails if an entry names a port no tools/desk/cmd directory builds.
var consumerHelpers = []consumerHelper{
	{rel: claimScriptRel, pathPort: goClaimBinary},
	{rel: decisionScriptRel, pathPort: goDecisionBinary},
}

// helperLocationsTried states every location this verb looked for the consumer helper rel, for
// a missing-helper refusal: the file under the resolved root (naming which flag chose that
// root, and that an explicit --claim-root is authoritative) and the install folder — for the port
// that was looked up, or that no port exists to look up. The refusal ends on why the port was not
// taken. Locations are named in the resolver's order: the port first when one exists, then the file.
// Both refusals (the claim tool's and the decision gate's) are phrased through this one function.
func helperLocationsTried(o dispatchOpts, rel, scriptsRoot string) string {
	under := "under --root, since no --claim-root was given"
	if strings.TrimSpace(o.claimRoot) != "" {
		under = "under --claim-root, which is authoritative: --root is not consulted when it is given"
	}
	// Named absolute: --root defaults to "." and is never made absolute, and a refusal that
	// reads "tools/x.sh is not present" does not say which directory was searched.
	path := filepath.Join(scriptsRoot, filepath.FromSlash(rel))
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	file := fmt.Sprintf("%s is not present (%s)", path, under)
	port := ""
	for _, h := range consumerHelpers {
		if h.rel == rel {
			port = h.pathPort
		}
	}
	if port != "" {
		return fmt.Sprintf("the pure-Go %s binary cannot be started from %s (why is at the end), and %s", port, deskkit.DefaultDeskToolsBin, file)
	}
	return fmt.Sprintf("%s, and no pure-Go port of %s ships, so PATH holds no fallback", file, rel)
}

// claimRootHint names the way out of a missing-claim-script failure when no --claim-root
// was given: the scripts were centralized, so the target repo lacking them is the
// EXPECTED cross-repo shape, not a broken checkout.
func claimRootHint(o dispatchOpts) string {
	if strings.TrimSpace(o.claimRoot) != "" {
		return ""
	}
	return " — if the item's repo does not carry the consumer scripts (they are centralized), " +
		"point --claim-root at the checkout that does; --root stays the item's own repo"
}

// claimKeyFor derives the durable claim key the repo's claim tool requires from a plan
// item key.
//
// dispatch-claim.sh's key grammar is `<repo>--<stream>--<NN>` (or `<repo>--issue-<NN>`):
// the `<repo>` prefix is MANDATORY (two repos can own a stream of the same name), and any
// key with no `--` in it is refused outright. The drain planners, though, name items in
// board form — verifyloop plan emits `<stream>/<NN>` — and passing that form through
// unchanged made every verifier dispatch die at claim-acquire on a malformed-key refusal.
//
// The rule is deterministic, which is the property a claim key must have — two desks
// dispatching the same item MUST derive the same key or their claims do not collide:
//
//   - a key already carrying `--` IS a claim key (the worker/reviewer paths pass
//     `<repo>--<stream>--<NN>` directly) and passes through byte-for-byte;
//   - anything else is a plan item key: the repo's short label — the ONE shared resolver,
//     deskkit.RepoShortLabel: the configured repo-alias short name, else the repo
//     basename — is prefixed, and every `/` becomes `--`, so `verdict-lane/05` in
//     owner/name becomes `<short>--verdict-lane--05`.
//
// Because the alias short name participates in the key, desks that co-dispatch a repo
// must share their alias configuration on this path — the alias is part of the
// coordination contract here, not display.
//
// Only the CLAIM calls (acquire, the show on contention, the release hint in the prompt)
// use the derived key. The human-facing derivations — worktree name, branch, brief path,
// the prompt's item key — stay on the ORIGINAL item key: reshaping those is exactly what
// made passing the translated key by hand corrupt the dispatch instead of working around
// it.
func claimKeyFor(item, repo string) string {
	// Preserve the complete spelling for the qualified claim adapter. Returning
	// a selector in a new transport key would create a second lock for one work.
	if deskkit.NegotiatedWorkSyntax(item) || strings.Contains(item, ":") {
		return item
	}
	if strings.Contains(item, "--") {
		return item
	}
	return deskkit.RepoShortLabel(repo) + "--" + strings.ReplaceAll(strings.Trim(item, "/"), "/", "--")
}

// dispatchSessionSuffix returns the session id used to disambiguate the worktree DIR name,
// or "" when none resolves to a safe single segment. It reads $DESK_SESSION then
// $CLAUDE_SESSION_ID — the same order `deskwt role-init` resolves a session — so the worker
// dispatch and the role worktrees share one notion of "which session". A value outside the
// worktree-name grammar is DROPPED (returns "") rather than sanitized into a different
// session's spelling: a wrong suffix would be worse than none.
func dispatchSessionSuffix() string {
	for _, env := range []string{"DESK_SESSION", "CLAUDE_SESSION_ID"} {
		if s := strings.TrimSpace(os.Getenv(env)); s != "" && worktreeNameRe.MatchString(s) {
			return s
		}
	}
	return ""
}

// sanitizeSegment reduces an item key to one filesystem/branch-safe segment.
func sanitizeSegment(item string) string {
	s := strings.Trim(item, "/")
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, "..", "-")
	return s
}

// shortRepo is the roster's short repo name (the name half of owner/name).
func shortRepo(repo string) string {
	if i := strings.LastIndex(repo, "/"); i >= 0 {
		return repo[i+1:]
	}
	return repo
}

// resolveRepo returns the owner/name the item belongs to: --repo, else the root's origin.
func (o dispatchOpts) resolveRepo() (string, error) {
	if strings.TrimSpace(o.repo) != "" {
		return strings.TrimSpace(o.repo), nil
	}
	r := runCmd(o.root, "git", "remote", "get-url", "origin")
	if r.err != nil {
		return "", r.run.FailVerbatim(deskkit.ExitUnverifiable, fmt.Sprintf(
			"step %s: cannot read origin's URL in %s (%s) — pass --repo <owner/name>. An item dispatched "+
				"into the wrong repo is work nobody asked that repo for.",
			stepClaimAcquire, o.root, r.run.Said()))
	}
	slug := repoSlugFromURL(r.stdout)
	if slug == "" {
		return "", deskkit.Unverifiable(fmt.Sprintf(
			"step %s: origin %q does not parse to an owner/name — pass --repo <owner/name>.",
			stepClaimAcquire, deskkit.RedactRemoteUserinfo(r.stdout)), nil)
	}
	return slug, nil
}

// resolveTargetForge reads the named checkout's origin. Deskkit owns roster-first
// resolution and host mapping for review refs, claim custody and outcome publication.
func resolveTargetForge(repo, root string) (deskkit.ForgeResolution, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || strings.TrimSpace(owner) == "" || strings.TrimSpace(name) == "" {
		return deskkit.ForgeResolution{}, deskkit.Unverifiable(fmt.Sprintf(
			"step %s: %q does not parse to an owner/name, so the forge serving it cannot be resolved.",
			stepClaimAcquire, repo), nil)
	}
	return deskkit.ForgeKindForRepoRemote(deskkit.ForgeRepo{Owner: owner, Name: name}, targetOriginURL(root))
}

// targetOriginURL reads the target checkout's origin remote through the runCmd seam, or
// "" when it cannot be read — deskkit then answers from the roster alone. The raw URL is handed
// to deskkit and never printed (an https origin can carry userinfo).
func targetOriginURL(root string) string {
	if r := runCmd(root, "git", "remote", "get-url", "origin"); r.err == nil {
		return r.stdout
	}
	return ""
}

func (o dispatchOpts) say(format string, args ...any) {
	if o.quiet {
		return
	}
	fmt.Fprintf(os.Stderr, "deskdispatch: "+format+"\n", args...)
}

// emittedSuffix names the file the assembled prompt is written to when --prompt-file is given.
const emittedSuffix = ".emitted.md"

// emittedPathFor is where the assembled prompt goes for a --prompt-file value: the sibling
// "<prompt file without extension>.emitted.md", next to the packet. --prompt-file names the
// caller's own file, and that file is NEVER written: a caller who re-reads its task file after
// the dispatch must get what it wrote, not the ~40 KB expanded assignment. The result always
// differs from its input (it ends in ".emitted.md" after the extension is stripped), so no
// spelling of the flag can make the emitted file alias the caller's.
func emittedPathFor(promptFile string) string {
	if abs, err := filepath.Abs(promptFile); err == nil {
		promptFile = abs
	}
	return strings.TrimSuffix(promptFile, filepath.Ext(promptFile)) + emittedSuffix
}

// emitPrompt writes the assembled prompt to stdout, or — with --prompt-file F — to the NEW
// file emittedPathFor(F) and prints that path alone on stdout. The emitted file is written with
// 0600 and never appended to: an emitted file that accumulated two dispatches would hand the
// second agent the first one's item. A re-dispatch replaces it.
func emitPrompt(o dispatchOpts, prompt string) error {
	if strings.TrimSpace(o.promptFile) == "" {
		fmt.Println(prompt)
		return nil
	}
	dest := emittedPathFor(o.promptFile)
	write := func() error { return packet.Write(dest, packet.Packet{Text: prompt + "\n"}) }
	if o.kit == "verifier" && filepath.IsAbs(o.brief) && !vpWithin(o.root, o.brief) {
		write = func() error { return writeVerifierPrompt(dest, []byte(prompt+"\n")) }
	}
	if err := write(); err != nil {
		return deskkit.Unverifiable(fmt.Sprintf(
			"step %s: cannot write the prompt to %s", stepPromptEmit, dest), err)
	}
	o.say("%s OK: prompt written to %s (%d bytes)", stepPromptEmit, dest, len(prompt))
	fmt.Println(dest)
	return nil
}

func audit(o dispatchOpts, err error) {
	verb := "dispatch"
	if o.stampOnly {
		verb = "stamp-only"
	}
	result := deskkit.ResultOK
	detail := "dispatch prepared item=" + o.item + " tier=" + o.tier + " kit=" + o.kit
	if o.stampOnly {
		detail = fmt.Sprintf("repo=%s pr=%d model=%s tier=%s kit=%s: %s", o.repo, o.pr, o.model, o.tier, o.kit, o.stampReceipt)
	}
	if o.dryRun {
		detail = "dry-run item=" + o.item
	}
	// The audit log is local state (mode 0600), so the visibility rule lets the ref appear here
	// in clear — it is how an operator joins this line to the dispatch record.
	if o.run != nil && o.run.dispatchRef != "" && !o.stampOnly && !o.dryRun {
		detail += " dispatch_ref=" + o.run.dispatchRef
	}
	if err != nil {
		switch deskkit.ExitCodeOf(err) {
		case deskkit.ExitRefused:
			result = deskkit.ResultRefused
		default:
			result = deskkit.ResultUnverifiable
		}
		detail = firstLine(err.Error())
	}
	var auditPR *int
	var auditRepo string
	if o.stampOnly {
		auditRepo = o.repo
		if o.pr > 0 {
			auditPR = &o.pr
		}
	}
	if lerr := deskkit.Log(deskkit.Entry{
		Repo:   auditRepo,
		PR:     auditPR,
		Tool:   toolName,
		Verb:   verb,
		Result: result,
		Detail: detail,
		Title:  o.item,
	}); lerr != nil {
		fmt.Fprintf(os.Stderr, "deskdispatch: WARNING: could not write audit line: %v\n", lerr)
	}
}

// aliasHolderLine returns the first `ALIAS-HELD <id> — …` line of the claim tool's `show` output,
// or "" when it printed none.
func aliasHolderLine(showOut string) string {
	for _, line := range strings.Split(showOut, "\n") {
		if strings.Contains(line, "ALIAS-HELD ") {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

var runLifecycleHook = deskkit.RunHook

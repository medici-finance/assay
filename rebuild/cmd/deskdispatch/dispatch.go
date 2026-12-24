package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/dispatch"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/loop"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
	"github.com/medici-finance/assay/rebuild/internal/scan"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

func dispatchMode(o *options) error {
	if strings.TrimSpace(o.override) != "" {
		if err := scan.OverrideByFlag.Validate(o.override); err != nil {
			return err
		}
	}
	scan.SetContext(scan.Context{Tool: tool, Verb: "dispatch", OverrideReason: o.override, OverrideForm: scan.OverrideByFlag})
	if m := itemAlias.FindStringSubmatch(o.item); m != nil {
		o.alias, o.item = m[1], m[2]
	}
	err := prepareItem(o)
	audit(o, err)
	return err
}

// prepareItem runs the ceremony of one item, up to its prompt.
func prepareItem(o *options) error {
	if err := secretItem(o); err != nil {
		return err
	}
	if err := admitStorage(o); err != nil {
		return err
	}
	if err := o.findBrief(); err != nil {
		return err
	}
	p, err := newPlan(o)
	if err != nil {
		return err
	}
	head, err := secretTrust(o, p.repo)
	if err != nil {
		return err
	}
	if err := p.pickUp(o); err != nil {
		return err
	}
	for _, r := range p.receipts {
		o.say("consumer receipt %s from %s: landing commit %s, contract row %s %s", r.Digest, r.Producer, r.Landing, r.Contract, r.Result)
	}
	if err := p.readResume(o); err != nil {
		return err
	}
	if head != "" && (p.resume == nil || p.resume.head != head) {
		return untrusted("the change's head moved after the role-secret trust check")
	}
	role := "implement"
	if o.kit == "review" {
		role = "review"
	} else if o.kit == "verifier" {
		role = "verify"
	}
	var work []perfrec.WorkRef
	if o.workExplicit {
		work = o.performance.Data().Work
	}
	p.child = perfrec.ChildContext(o.performance, role, work, nil)
	if o.dryRun {
		return p.show(o)
	}
	return p.carryOut(o)
}

// show prints the plan of a dry run, and the prompt as far as it can be known.
func (p *plan) show(o *options) error {
	home, branch, claim := "", p.branch, ""
	if p.home != "" {
		home = fmt.Sprintf(" worktree=%s (operator-supplied, verified)", p.home)
	}
	if p.detached {
		branch = fmt.Sprintf("(detached off %s — %s touches no branch)", o.base(), o.kit)
	}
	if p.claimRepo != p.repo {
		claim = " claim-repo=" + p.claimRepo
	}
	fmt.Printf("deskdispatch: PLAN (dry run — nothing touched) item=%s repo=%s%s tier=%s kit=%s branch=%s%s\n",
		o.item, p.repo, claim, o.tier, o.kit, branch, home)
	for i, s := range steps {
		fmt.Printf("  %d %s\n", i+1, s)
	}
	fmt.Printf("  run key (recorded at step %s as assay.runKey): %s\n", stepWorktree, p.claimKey)
	if p.gateHuman {
		fmt.Printf("  %s: would ensure the decision issue in %s (the repo that tracks the brief); not run in a "+
			"dry run\n", stepDecision, p.decisionRepo)
	}
	if o.rework {
		fmt.Printf("  --rework: the phantom check is NOT run in a dry run; if %s's PR is MERGED the real "+
			"dispatch moves to a FOLLOW-UP branch feat/%s-followup-<N> instead of the branch shown above\n",
			briefID(o.item), segment(o.item))
	}
	if o.attest {
		fmt.Printf("  --attest-worker: step %s would create a [worker-attestation] <run> record in %s, stamp it %s, close it and "+
			"read it back before the prompt; nothing is written in a dry run\n",
			stepStamp, p.repo, "authored-model:"+o.model+" + authored-tier:"+o.tier)
	}
	line, err := kit.HookDryRunLine(kit.HookBeforeRun)
	if err != nil {
		return err
	}
	fmt.Println("  " + line)
	if o.kit == "verifier" {
		if p.outcomeDir, err = p.outcomePath(o, p.home); err != nil {
			return err
		}
		reportSnaps(p.claimKey, true)
	}
	return p.emit(o, p.home)
}

func (p *plan) emit(o *options, home string) error {
	text, err := p.prompt(o, home)
	if err != nil {
		return err
	}
	return o.emit(text)
}

func (p *plan) carryOut(o *options) error {
	if err := p.phantom(p.sourced(o)); err != nil {
		return err
	}
	if p.followUp > 0 && p.partial {
		o.say("%s FOLLOW-UP: %s has a merged partial delivery %s; this dispatch continues it on a NEW branch %s",
			stepClaim, briefID(o.item), ref(p.repo, p.followUp), p.branch)
	} else if p.followUp > 0 {
		o.say("%s FOLLOW-UP: %s was delivered by merged %s; this rework dispatches on a NEW branch %s",
			stepClaim, briefID(o.item), ref(p.repo, p.followUp), p.branch)
	}
	if err := p.decisionHold(p.gated(o)); err != nil {
		return err
	}
	if raw, err := os.ReadFile(o.brief); err == nil {
		if own := loop.ScopesOf(o.item, string(raw)); own.Known {
			for _, line := range loop.OverlapWarnings([]loop.Scoped{own}, loop.InFlight(o.root)) {
				fmt.Fprintln(os.Stderr, line)
			}
		}
	}
	if o.review() && o.pr > 0 {
		var err error
		if p.prepared, err = prepare(o, p.repo); err != nil {
			return err
		}
		if p.prepared != nil {
			defer func() { p.prepared.cancel() }()
		}
		if err := p.readRound(o); err != nil {
			return err
		}
	}
	c := &claimer{o: o, tool: p.claimTool, key: p.claimKey, repo: p.claimRepo, script: p.claimScript}
	at := p.kind
	if p.claimKind != "" {
		at = p.claimKind
	}
	var err error
	if c.auth, err = authorizeClaim(o, p.claimRepo, at, p.claimScript); err != nil {
		return err
	}
	if o.review() {
		o.ref = p.mint()
	}
	if err := c.claimAdmitted(); err != nil {
		return err
	}
	o.say("%s OK: %s claimed in %s (claim key %s) via %s, store %s, authenticated by %s",
		stepClaim, o.item, p.claimRepo, p.claimKey, p.claimTool, p.claimStore, c.auth.source)
	if !o.review() {
		o.ref = p.mint()
	}
	return c.settle(p.underClaim(o, c))
}

func (p *plan) mint() string {
	id, err := dispatch.MintRef(p.claimKey, time.Now().UTC(), rand.Reader)
	if err != nil {
		note("WARNING: could not mint dispatch_ref for claim key %s: %v — "+
			"this run's dispatch_ref is null (no weaker source is used)", p.claimKey, err)
		return ""
	}
	return id
}

// underClaim does what follows the claim. An error lets the claim go.
func (p *plan) underClaim(o *options, c *claimer) error {
	home, handoff, err := p.openHome(o, c)
	if err != nil {
		return err
	}
	if _, err := kit.RunHook(kit.HookBeforeRun, kit.HookEnv{RunKey: p.claimKey, Worktree: home, Repo: p.repo, Role: o.kit}); err != nil {
		return kit.Unverifiablef(err, "step before_run: the before_run hook failed, so no prompt is emitted. The claim was %s. Hook: %v",
			c.release(), err)
	}
	text := ""
	if o.kit != "verifier" {
		if text, err = p.dossier(o, home); err != nil {
			return err
		}
	}
	o.say("%s %s", stepRoster, p.roster(o))
	gate, err := p.decide(p.gated(o), c.auth)
	if err != nil {
		return err
	}
	if !p.gateHuman && p.keyBrief != "" {
		gate += fmt.Sprintf(" (read %s, named by the item key: it does not gate on a human)", p.keyShown)
	}
	o.say("%s %s", stepDecision, gate)
	stamped, err := p.stampRun(o, c, home)
	if err != nil {
		return err
	}
	o.say("%s %s", stepStamp, stamped)
	if o.attest {
		if text, err = p.prompt(o, home); err != nil {
			return err
		}
	}
	if err := p.logRun(o, home, stamped, handoff); err != nil {
		return err
	}
	o.say("%s %s", stepQueue, p.queue(o))
	if o.kit == "verifier" {
		if p.dl.crosses(o.root) {
			root, brief, commit, err := verifier.BriefLocation(home, p.outcomeRepo.Repo.Slug())
			if err != nil {
				return err
			}
			p.tracking, p.trackingAt = root, commit
			o.brief = filepath.Join(root, brief)
			o.briefShown = o.brief
			if err := outsideRepositories(o.emitted()); err != nil {
				return err
			}
		}
		if err := p.makeOutcomeDir(o, home); err != nil {
			return err
		}
		reportSnaps(p.claimKey, false)
		if text, err = p.dossier(o, home); err != nil {
			return err
		}
	}
	if err := o.emit(text); err != nil {
		return err
	}
	hint := credHint(p.hint, claimRole(o), p.claimRepo, os.Getenv("DESK_LOOP"))
	branch := p.branch
	if branch == "" {
		branch = "-"
	}
	note("NOT LAUNCHED: %s is prepared, not running — no agent has been started in %s. "+
		"The claim %s stays at state=claimed and another dispatcher reclaims it after %dm with no progress "+
		"(CLAIMED_TTL_MIN, default %dm). Launch the agent with the emitted prompt, then run `%s progress %q --repo %s "+
		"--branch %s%s`; or, if it will not be launched, release it with `%s release %q --repo %s%s`.",
		o.item, home, p.claimKey, claimedTTL, claimedTTL, p.hint, p.claimKey, p.claimRepo, branch, hint, p.hint, p.claimKey, p.claimRepo, hint)
	return nil
}

// dossier writes the files that go with a prompt, and then the prompt.
func (p *plan) dossier(o *options, home string) (string, error) {
	p.buildPacket(o, home)
	if r := p.prepared; r != nil && !r.checked {
		if err := r.recheck(); err != nil {
			why := "review preparation could not be rechecked"
			if errors.Is(err, errInputsChanged) {
				why = "review preparation changed before dispatch"
			}
			return "", kit.Unverifiable(why, err)
		}
	}
	p.writePerformance()
	return p.prompt(o, home)
}

// openHome has the worktree made and marks it as this run's. handoff says that a brief's own checkout was taken over.
func (p *plan) openHome(o *options, c *claimer) (home string, handoff bool, err error) {
	r := p.makeHome(o)
	if r.Failed() {
		code := kit.ExitUnverifiable
		if kit.ExitStatusOf(r.Err) == kit.ExitRefused {
			code = kit.ExitRefused
		}
		released, said := c.release(), r.SaidAll()
		return "", false, r.FailVerbatim(code, fmt.Sprintf("step %s: `deskwt add %s` failed in %s. The claim was %s. %s deskwt said:\n%s",
			stepWorktree, p.name, o.root, released, homeHint(o, p.branch, said), said))
	}
	home = firstLine(r.Stdout)
	_, receipt, _ := strings.Cut(strings.TrimSpace(r.Stdout), "\n")
	handoff = o.resumes() && strings.TrimSpace(receipt) == briefHandoff
	if handoff && o.ref == "" {
		return "", false, kit.Unverifiable("brief handoff requires a new dispatch receipt; the original home is retained", nil)
	}
	if home == "(no output)" || !isAbsolute(home) {
		return "", false, unsure(stepWorktree, nil, "`deskwt add %s` exited 0 but named no absolute worktree path (%q). The agent's home "+
			"is the isolation floor every other clause rests on, so a home this verb cannot state is a "+
			"dispatch it must not make. The claim was %s.", p.name, r.Stdout, c.release())
	}
	if !o.resumes() && !o.verifier() {
		c.home = home
	}
	who := p.commitAs(o, home)
	if p.detached {
		o.say("%s OK: %s detached off %s (%s: no branch)%s", stepWorktree, home, o.base(), o.kit, who)
	} else {
		o.say("%s OK: %s on %s%s", stepWorktree, home, p.branch, who)
	}
	if !handoff {
		p.markHome(o, home)
	}
	return home, handoff, nil
}

func configure(home, key, value string) kit.ToolRun {
	return call(home, nil, "git", "config", "--worktree", key, value)
}

func ownConfig(home string) kit.ToolRun {
	return call(home, nil, "git", "config", "extensions.worktreeConfig", "true")
}

// commitAs gives the worktree the identity its agent commits under, and says so.
func (p *plan) commitAs(o *options, home string) string {
	if r := ownConfig(home); r.Failed() {
		o.say("%s WARNING: could not enable extensions.worktreeConfig in %s (%s), so the agent's %s-role commit "+
			"identity was not stamped; the worktree stays identity-CLEARED (fail-closed) until one is set",
			stepWorktree, home, r.Said(), p.role)
		return ""
	}
	name, email := configure(home, "user.name", p.userName), configure(home, "user.email", p.email)
	if name.Failed() || email.Failed() {
		if !name.Failed() {
			name = email
		}
		o.say("%s WARNING: could not stamp the agent's %s-role commit identity in %s (%s) — the worktree "+
			"stays identity-CLEARED by deskwt add (fail-closed); a commit there refuses until an identity is set",
			stepWorktree, p.role, home, name.Said())
		return ""
	}
	who, bound := kit.EffectiveConfig().RoleBotIdentity(p.role)
	switch {
	case !bound:
		return " identity="
	case who.ID == 0:
		return " identity=" + who.Slug
	}
	return fmt.Sprintf(" identity=%s %d", who.Slug, who.ID)
}

// markHome records in the worktree whose run it is, for deskwt and for the stop of a single run.
func (p *plan) markHome(o *options, home string) {
	if r := ownConfig(home); r.Failed() {
		o.say("%s WARNING: could not enable extensions.worktreeConfig in %s (%s) — the per-run "+
			"stop's cooperative layer is off for this run; the desk-window sweep still covers it", stepWorktree, home, r.Said())
	} else {
		for _, kv := range [][2]string{{"assay.claimRepo", p.claimRepo}, {"assay.claimStore", claimref.ForgeRef}} {
			if r := configure(home, kv[0], kv[1]); r.Failed() {
				o.say("%s WARNING: could not record %s in %s (%s) — deskwt keeps this home until a person releases it",
					stepWorktree, kv[0], home, r.Said())
			}
		}
		if r := configure(home, "assay.runKey", p.claimKey); r.Failed() {
			o.say("%s WARNING: could not record assay.runKey=%s in %s (%s) — the per-run stop's "+
				"cooperative layer is off for this run; the desk-window sweep still covers it", stepWorktree, p.claimKey, home, r.Said())
		} else {
			o.say("%s OK: recorded run key %s (assay.runKey) in %s", stepWorktree, p.claimKey, home)
		}
	}
	if o.ref == "" {
		return
	}
	if r := configure(home, "assay.dispatchRef", o.ref); r.Failed() {
		o.say("%s WARNING: could not record assay.dispatchRef in %s (%s) — the release line for this run "+
			"will carry a null dispatch_ref and pairs by claim key instead", stepWorktree, home, r.Said())
		return
	}
	if o.review() {
		if o.homeBound = !configure(home, "assay.reviewAttempt", o.ref).Failed(); !o.homeBound {
			o.say("%s WARNING: could not bind this review home for retirement; retain the checkout for inspection", stepWorktree)
		}
	}
	o.say("%s OK: recorded dispatch ref (assay.dispatchRef) in %s", stepWorktree, home)
}

// stampRun records which model was chosen. A run whose record failed keeps its worktree, for the recovery.
func (p *plan) stampRun(o *options, c *claimer, home string) (string, error) {
	switch {
	case o.kit == "verifier":
		done, err := p.attestVerifier(o, home)
		if err != nil {
			c.home = ""
			return "", kit.Unverifiablef(err, "verifier attestation failed; NO prompt emitted. Claim %s; retained worktree %s for recovery "+
				"(deskdispatch --attest-verifier --root <home>). Reacquire the original claim before launching a recovered run: %v", c.release(), home, err)
		}
		return done, nil
	case o.attest:
		done, err := p.attestWorker(o, home)
		if err != nil {
			c.home = ""
			return "", unsure(stepStamp, err, "worker pre-work attestation failed; NO prompt emitted. "+
				"The claim was %s; the worktree %s is kept. Re-dispatch for a new run after investigating: %v", c.release(), home, err)
		}
		return done, nil
	}
	return stamp(o, p.repo)
}

// logRun writes the dispatch record. One that takes over a brief's checkout does not go on without it.
func (p *plan) logRun(o *options, home, stamped string, handoff bool) error {
	r := p.runRecord(o, stamped)
	err := dispatch.Append(&r)
	if !handoff {
		if err != nil {
			note("WARNING: could not write dispatch record: %v", err)
		}
		return nil
	}
	if err != nil {
		return kit.Unverifiable("could not record the brief-to-PR dispatch; original checkout retained", err)
	}
	if r := configure(home, "assay.runKey", p.claimKey); r.Failed() {
		return kit.Unverifiable("could not record the PR run key; retry the PR dispatch", r.Err)
	}
	if r := configure(home, "assay.dispatchRef", o.ref); r.Failed() {
		return kit.Unverifiable("could not record the PR dispatch receipt; retry the PR dispatch", r.Err)
	}
	return nil
}

func (p *plan) runRecord(o *options, stamped string) dispatch.Record {
	given := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	valid := func(name, s string) *string {
		if s == "" || !dispatch.ValidField(name, s) {
			return nil
		}
		return &s
	}
	front, item, tier, state := "", o.item, o.tier, dispatch.StampSkipped
	if strings.TrimSpace(o.brief) != "" {
		if raw, err := os.ReadFile(o.briefPath()); err == nil {
			front = briefdoc.Frontmatter(string(raw))
		}
	}
	if o.alias != "" {
		item = o.alias + ":" + item
	}
	if t := canonicalTier(o.tier); t != "" {
		tier = t
	}
	if strings.HasPrefix(stamped, "OK") {
		state = dispatch.StampApplied
	} else if strings.HasPrefix(stamped, "PENDING") {
		state = dispatch.StampPending
	}
	session := kit.SessionTag()
	if o.review() {
		session = kit.ResolveSessionName("")
	}
	if session == "" || !dispatch.ValidField("session_tag", session) {
		session = "unknown"
	}
	var digests []string
	for _, r := range p.receipts {
		digests = append(digests, r.Digest)
	}
	r := dispatch.Record{Event: "dispatched", DispatchRef: given(o.ref), ClaimKey: p.claimKey, Repo: p.repo, Item: given(item),
		Brief: valid("brief", field(front, "brief")), Kit: given(lowered(o.kit)), SessionTag: session, Tier: given(tier),
		BriefExec: valid("brief_exec_tier", field(front, "exec-tier")), BriefEffort: valid("brief_effort", field(front, "effort")),
		ModelStamp: &state, ReceiptDigest: given(strings.Join(digests, ","))}
	if !p.detached {
		r.Branch = valid("branch", p.branch)
	}
	if o.pr > 0 {
		r.PR = &o.pr
	}
	if p.rules != nil {
		r.InstructionsSHA256 = given(p.rules.digest)
	}
	return r
}

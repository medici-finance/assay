package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

func stampKind(o *options) change.StampKind {
	if o.review() || o.verifier() {
		return change.Dispatched
	}
	return change.Authored
}

const queueLabel = "authorization-needed"

func (p *plan) queue(o *options) string {
	switch {
	case !o.review():
		return "SKIPPED: authorization-needed is a review-lane signal; this is a " + cmp.Or(strings.TrimSpace(o.kit), "worker") + " dispatch"
	case o.pr <= 0:
		return "DEFERRED: no --pr — there is no change to label yet; authorization-needed is " +
			"applied when a reviewer is dispatched onto a known MR/PR"
	}
	at := ref(p.repo, o.pr)
	repo, err := splitSlug(p.repo)
	var f forge.Forge
	var on forge.Resolution
	var done *forge.LabelOutcome
	if err == nil {
		f, on, err = forge.Open(repo, reviewerRole)
	}
	if err == nil {
		done, err = f.ApplyLabels(repo, o.pr, forge.LabelChange{Target: forge.TargetChange, Add: []forge.LabelSpec{{Name: queueLabel, Color: "0e8a16",
			Description: "Queue: this change is in the review lane and still needs the reviewer's work before it is ready for a human"}}})
	}
	if err != nil {
		return fmt.Sprintf("WARNING: could not apply %s on %s (%s) — the queue label is a "+
			"provisioning/credential gap to file; the review dispatch stands (the label is a "+
			"legibility aid, not a claim on the change)", queueLabel, at, firstLine(err.Error()))
	}
	if done == nil || len(done.Added) == 0 {
		return fmt.Sprintf("OK: %s already present on %s (%s)", queueLabel, at, on.Kind)
	}
	return fmt.Sprintf("OK: applied %s on %s (%s)", queueLabel, at, on.Kind)
}

// stamp records on an open change which model the dispatch selected.
func stamp(o *options, slug string) (string, error) {
	if strings.TrimSpace(o.model) == "" {
		return "SKIPPED: no --model given — this dispatch contributes NO model-keyed signal " +
			"(unknown is never a default model)", nil
	}
	kind := stampKind(o)
	labels, err := kind.Labels(o.model, o.tier)
	if err != nil {
		return "", unsure(stepStamp, err, "the model stamp validated before the claim was taken but will not build now (%v) — "+
			"the two reads of the same inputs disagree", err)
	}
	if o.pr <= 0 {
		return "PENDING: apply " + strings.Join(labels, " + ") +
			fmt.Sprintf("; send the opened PR and this dispatch selection to the coordinator desk; coordinator runs "+
				"deskdispatch --stamp-only --repo %s --pr <N> --model %s --tier %s --kit %s after the draft PR opens; "+
				"never run this as the worker", slug, o.model, o.tier, o.kit), nil
	}
	role, at := stampRole(o), ref(slug, o.pr)
	repo, err := splitSlug(slug)
	if err != nil {
		return "", unsure(stepStamp, err, "%v", err)
	}
	f, on, err := forge.Open(repo, role)
	if err != nil {
		return "", unsure(stepStamp, err, "the forge serving %s could not be resolved under the %s role, or that role's credential "+
			"could not be read (%s) — so the identity the stamp would be applied under cannot be "+
			"established. NO label was applied: a stamp written under this session's own credential reads "+
			"as a non-dispatcher stamp and refuses every authority-bearing write on the PR, which is worse "+
			"than leaving it unstamped.", slug, role, firstLine(err.Error()))
	}
	pr, err := f.GetPullRequest(repo, o.pr)
	if err != nil {
		return "", unsure(stepStamp, err, "could not read the labels currently on %s through the %s backend (%s) — whether "+
			"this PR already carries a foreign stamp is unknown, and adding a label over one is a no-op, "+
			"so stamping blind would report success on a PR that stays refused.", at, on.Kind, firstLine(err.Error()))
	}
	if pr == nil {
		return "", kit.Unverifiable("model-stamp: forge returned no change", nil)
	}
	only := o.mode == modeStamp
	if only && (pr.State != "open" || pr.MergedAt != "") {
		return "", kit.Refused("stamp-only requires an open change")
	}
	bound := ""
	if only {
		if bound, err = o.checkRecord(f, repo, pr); err != nil {
			return "", err
		}
	} else if held := o.attestedBefore(slug, pr); held != "" {
		return held, nil
	}
	events, err := f.ListLabelEvents(repo, o.pr)
	if err != nil {
		return "", unsure(stepStamp, err, "could not read the label history of %s through the %s backend (%s) — WHO applied "+
			"the stamp this PR carries cannot be established, so a foreign application could not be replaced.", at, on.Kind, firstLine(err.Error()))
	}
	tl := change.Timeline{Present: pr.Labels, Events: events}
	settled := ""
	if bound == "" {
		asked := labels
		if labels = kind.Settle(tl, labels, change.IsStampAuthority); !slices.Equal(asked, labels) {
			settled = fmt.Sprintf(" (SETTLED: requested %s kept as the standing %s, the full id of that model family)", asked[0], labels[0])
		}
	}
	stale := kind.Removals(tl, labels, change.IsStampAuthority)
	if o.dryRun {
		return fmt.Sprintf("PLAN: repo=%s pr=%d role=%s model=%s tier=%s remove=%v apply=%v (%s)%s; nothing written or verified",
			slug, o.pr, role, o.model, o.tier, stale, labels, on.Kind, bound+settled), nil
	}
	both := strings.Join(labels, " + ")
	missing := slices.ContainsFunc(labels, func(l string) bool { return !hasLabel(pr.Labels, strings.TrimSpace(l)) })
	if len(stale) == 0 && !missing {
		return fmt.Sprintf("OK: verified %s already standing on %s under accepted stamp authority (%s)%s — an identical stamp is a "+
			"no-op, nothing was written", both, at, on.Kind, bound+settled), nil
	}
	if err := kind.Apply(f, repo, o.pr, forge.TargetChange, labels, change.IsStampAuthority); err != nil {
		return "", err
	}
	again := ""
	if len(stale) > 0 {
		again = fmt.Sprintf(" (RE-STAMPED: removed %s — a conflicting, stale, or foreign-applied "+
			"stamp its reader cannot accept — before applying the intended stamp, since adding over a "+
			"present label is a no-op)", strings.Join(stale, " + "))
	}
	if kind == change.Authored {
		return fmt.Sprintf("OK: applied and verified %s to %s as the %s App — the authoring attestation; "+
			"no dispatched-* label was read or written, and the capability floor does not read this pair (%s)%s%s",
			both, at, role, on.Kind, again, bound+settled), nil
	}
	return fmt.Sprintf("OK: applied and verified %s to %s as the %s App, the identity the capability floor accepts (%s)%s%s",
		both, at, role, on.Kind, again, settled), nil
}

// stampMode stamps a change that was opened after its dispatch.
func stampMode(o *options) (err error) {
	defer func() {
		if !o.dryRun {
			audit(o, err)
		}
	}()
	if o.attestation < 0 {
		return kit.Refused("stamp-only: --attestation must be a positive record number")
	}
	if o.pr <= 0 || strings.TrimSpace(o.repo) == "" || strings.TrimSpace(o.model) == "" || o.tier == "" {
		return kit.Refused("stamp-only requires --repo, positive --pr, explicit --model and --tier")
	}
	if _, err := stampKind(o).Labels(o.model, o.tier); err != nil {
		return kit.Refused(err.Error())
	}
	if _, err := kitText(o.kit); err != nil {
		return err
	}
	if _, err := splitSlug(o.repo); err != nil {
		return kit.Refused(err.Error())
	}
	if !kit.IsAllowedRepo(o.repo) {
		return kit.Refused("stamp-only: repo is outside the desk repo set")
	}
	role, _, err := cred.SessionRole(tool)
	if err != nil {
		return kit.Refused("stamp-only requires the original dispatcher's session: " + err.Error())
	}
	if want := stampRole(o); role != want {
		return kit.Refusedf("stamp-only: session role %q is not the dispatcher role %q for kit %q; the dispatched worker cannot attest itself",
			role, want, o.kit)
	}
	if _, bound := kit.RoleAppLogin(role); !bound {
		return kit.Refused("stamp-only: dispatcher role has no roster binding")
	}
	if o.stamped, err = stamp(o, o.repo); err != nil {
		return err
	}
	fmt.Println("deskdispatch: stamp-only " + o.stamped)
	return nil
}

// checkRecord ties a stamp to the record that the worker's change names, if there is one.
func (o *options) checkRecord(f forge.Forge, repo forge.Repo, pr *forge.PullRequest) (string, error) {
	n := o.attestation
	if stampKind(o) != change.Authored {
		if n > 0 {
			return "", kit.Refusedf("stamp-only: --attestation binds a worker-kit authoring stamp, not --kit %s", o.kit)
		}
		return "", nil
	}
	in, named, run, err := change.FindRecordLine(pr.Body)
	if err != nil {
		return "", err
	}
	if run != "" {
		if in != o.repo {
			return "", kit.Refusedf("stamp-only: the change names a worker attestation in %s, not %s; nothing written", in, o.repo)
		}
		if n > 0 && n != named {
			return "", kit.Refusedf("stamp-only: --attestation %d disagrees with the change's %s#%d; nothing written", n, in, named)
		}
		n = named
	}
	if n <= 0 {
		return "", nil
	}
	r, err := change.ReadWorkerRun(f, repo, n)
	if err != nil {
		return "", err
	}
	if run != "" && run != r.Run {
		return "", kit.Refusedf("stamp-only: the change's run %s is not attestation %s#%d's run; nothing written", run, o.repo, n)
	}
	labels, err := change.Authored.Labels(o.model, o.tier)
	if err != nil {
		return "", kit.Refused(err.Error())
	}
	want, _ := change.Authored.Read(labels)
	var not []string
	differ := func(same bool, format string, a ...any) {
		if !same {
			not = append(not, fmt.Sprintf(format, a...))
		}
	}
	differ(r.Repo == o.repo, "repo %s != attested %s", o.repo, r.Repo)
	differ(r.Kit == o.kit, "kit %s != attested %s", o.kit, r.Kit)
	differ(want.Model == r.Model && want.Tier == r.Tier, "selection %s/%s != attested %s/%s", want.Model, want.Tier, r.Model, r.Tier)
	differ(pr.HeadRef == r.Branch, "change branch %q != attested %q", pr.HeadRef, r.Branch)
	if len(not) > 0 {
		return "", kit.Refusedf("stamp-only: the change disagrees with its worker attestation %s#%d: %s; nothing written",
			r.Repo, n, strings.Join(not, "; "))
	}
	return fmt.Sprintf(" (bound to worker attestation %s#%d run=%s)", o.repo, n, r.Run), nil
}

// attestedBefore says why a resumed change keeps its authoring stamp: a record names who wrote it.
func (o *options) attestedBefore(slug string, pr *forge.PullRequest) string {
	if stampKind(o) != change.Authored {
		return ""
	}
	in, n, run, err := change.FindRecordLine(pr.Body)
	if err != nil {
		return fmt.Sprintf("SKIPPED: %s#%d's description carries an unreadable %s line (%s), so whether a worker "+
			"attestation binds its authoring pair is could-not-check; this resume dispatch (model=%s tier=%s) "+
			"left authored-model:/authored-tier: as they stand; nothing written",
			slug, o.pr, change.WorkerRecordLine, firstLine(err.Error()), o.model, o.tier)
	}
	if run == "" {
		return ""
	}
	return fmt.Sprintf("SKIPPED: %s#%d names worker attestation %s#%d; authorship is the attested original, so this "+
		"resume dispatch (fix-round model=%s tier=%s) left authored-model:/authored-tier: as they stand; only "+
		"--stamp-only bound to that record writes them; nothing written", slug, o.pr, in, n, o.model, o.tier)
}

// checkAttestation admits --attest-worker, the record of a worker's model before there is a change to stamp.
func (o *options) checkAttestation() error {
	if !o.attest {
		return nil
	}
	switch {
	case kitRole(o.kit) != workerRole:
		return refuse(stepStamp, "--attest-worker attests a worker-kit dispatch only, not --kit %s", o.kit)
	case o.pr != 0:
		return refuse(stepStamp, "--attest-worker is the pre-work attestation for a dispatch with no change yet; "+
			"with --pr the open change itself is stamped")
	case strings.TrimSpace(o.model) == "":
		return refuse(stepStamp, "--attest-worker requires an explicit --model (and --tier); unknown is never a default model")
	case o.brief == "" && issueOf(o.item) == 0:
		return refuse(stepStamp, "--attest-worker binds the run's source: pass --brief, or dispatch an issue-<N> item")
	}
	role, _, err := cred.SessionRole(tool)
	if err != nil {
		return err
	}
	if role != dispatcherRole && role != workerRole {
		return kit.Refused("--attest-worker requires a dispatching desk or worker-desk session")
	}
	return change.WorkerDispatchReady()
}

func (p *plan) attestWorker(o *options, home string) (string, error) {
	f, _, err := openForge(p.repo, stampRole(o))
	if err != nil {
		return "", kit.Unverifiable("cannot resolve the dispatcher forge for the worker attestation", err)
	}
	r := change.WorkerRun{Repo: p.repo, Item: p.claimKey, Kit: o.kit, Branch: p.branch, Model: o.model, Tier: o.tier}
	if o.brief == "" {
		r.SourceIssue = issueOf(o.item)
	}
	if r, err = verifier.BindWorker(f, home, o.brief, r); err != nil {
		return "", err
	}
	n, url, err := r.File(f)
	if err != nil {
		return "", err
	}
	p.attested, p.record = &r, n
	source := "brief=" + r.Brief
	if r.SourceIssue > 0 {
		source = fmt.Sprintf("issue=%d", r.SourceIssue)
	}
	return fmt.Sprintf("OK: pre-work worker attestation applied and verified (%s); %s item=%s branch=%s base=%s %s model=%s tier=%s kit=%s. "+
		"The change stamp stays post-open: coordinator runs deskdispatch --stamp-only --repo %s --pr <N> --model %s --tier %s --kit %s --attestation %d",
		url, r.Line(n), r.Item, r.Branch, r.Base, source, r.Model, r.Tier, r.Kit, p.repo, o.model, o.tier, o.kit, n), nil
}

// roster registers a review or a resumption with the other desks.
func (p *plan) roster(o *options) string {
	if o.kit == "verifier" {
		return "VERIFIER: pre-work attestation is the run target; no PR roster entry is fabricated"
	}
	if o.pr <= 0 {
		return "DEFERRED: no PR yet — the agent self-registers the instant its draft PR opens " +
			"(the exact command is in the emitted prompt)"
	}
	short := p.repo[strings.LastIndex(p.repo, "/")+1:]
	if r := call("", nil, "deskroster", "set", "--repo", short, "--pr", fmt.Sprint(o.pr), "--what", o.item); r.Failed() {
		return fmt.Sprintf("WARNING: could not register %s#%d on the roster (%s) — dispatch continues; "+
			"`deskroster list` will not show this work until the agent registers it", short, o.pr, r.Said())
	}
	return fmt.Sprintf("OK: %s#%d registered", short, o.pr)
}

// decide has the decision issue of a human-gated item ensured, or the ruling that its brief records confirmed.
func (p *plan) decide(o *options, auth claimAuth) (string, error) {
	if !p.gateHuman {
		return "SKIPPED: item is not human-gated", nil
	}
	repo := p.decisionRepo
	if strings.TrimSpace(repo) == "" {
		return "", unsure(stepDecision, nil, "no decision repo was resolved for %s, so the gate cannot say where its issue lives. NOT run.", o.brief)
	}
	binary := p.decisionTool == decisionBinary
	if (p.ruling != nil || !binary) && auth.scriptEnv == nil && strings.TrimSpace(os.Getenv("GH_TOKEN")) == "" {
		child := p.decisionTool
		if p.ruling != nil {
			child = statusgen
		}
		return "", unsure(stepDecision, nil, "no credential was handed to %s and no GH_TOKEN is exported, so the decision issue for %s "+
			"would be filed under the AMBIENT forge login. NOT run: this verb never starts a forge-writing "+
			"script on ambient auth. Export GH_TOKEN to choose the identity deliberately.", child, o.brief)
	}
	if p.ruling != nil {
		return p.ruling.check(o, auth.scriptEnv)
	}
	args, env, by := []string{"ensure", o.shown(), "--repo", repo, "--at", "start"}, auth.scriptEnv, auth.scriptSource
	if binary {
		role := claimRole(o)
		args, env, by = append(args, "--as", role), nil, "the "+role+" role credential (resolved by "+decisionBinary+")"
	}
	r := call(o.root, env, p.decisionTool, args...)
	if r.Failed() {
		return "", r.FailVerbatim(kit.ExitUnverifiable, fmt.Sprintf("step %s: the decision-issue gate for %s could not be ensured (%s) — "+
			"a possible duplicate is the cheap direction and a missing gate is the expensive one, so this fails closed.",
			stepDecision, o.brief, r.Said()))
	}
	return "OK: " + firstLine(r.Stdout) + ", authenticated by " + by, nil
}

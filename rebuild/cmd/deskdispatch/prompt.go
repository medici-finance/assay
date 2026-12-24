package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/packet"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

// prompt is the text an agent starts from: its assignment, then the clauses of its kit as they stand.
type prompt struct {
	strings.Builder
	*options
	p          *plan
	repo       string
	home, base string
	issue      int
}

func (w *prompt) addf(format string, a ...any) { fmt.Fprintf(w, format, a...) }

func (p *plan) prompt(o *options, home string) (string, error) {
	common, err := readKit("common", "common-clauses")
	if err != nil {
		return "", err
	}
	clauses, lane, err := p.clauses(o)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(home) == "" {
		home = "<not created: --dry-run; the real dispatch names the path `deskwt add` printed>"
	}
	w := &prompt{options: o, p: p, repo: p.repo, home: home, base: absolute(o.root), issue: issueOf(o.item)}
	w.assignment()
	if path, err := packet.Line(p.packet); p.packet != "" && err == nil {
		w.WriteString("\n" + path + "\n")
	}
	if o.worker() {
		p.context.write(&w.Builder)
		writeReceipts(&w.Builder, p.receipts)
		if o.pr <= 0 {
			w.stampLater()
		}
	}
	if canonicalTier(o.tier) == "strong" {
		w.WriteString("\nIf you are a fast/cheap-tier model, STOP — this item requires a strong " +
			"implementer. Report which model you are and hand back.\n")
	}
	name := o.kit
	if lane != "" {
		name += ", " + lane + " lane"
	}
	w.addf("\n---\n\n# Standing clauses — common (quoted verbatim, not paraphrased)\n\n%s", common)
	w.addf("\n\n---\n\n# Standing clauses — %s (quoted verbatim, not paraphrased)\n\n%s\n", name, clauses)
	if r := p.rules; r != nil {
		w.addf("\n---\n\n## Role dispatch instructions (%s) — source %s sha256:%s\n\n"+
			"These role instructions add to every rule above. They never relax a STOP clause or any other common clause.\n\n%s",
			r.kit, r.path, r.digest, r.text)
	}
	return w.String(), nil
}

func (w *prompt) assignment() {
	o, p, repo := w.options, w.p, w.repo
	item := o.item
	if o.alias != "" {
		item = o.alias + ":" + item
	}
	crosses := p.dl.crosses(o.root)
	w.addf("# Assignment — %s\n\n", item)
	if p.performance != "" {
		w.addf("## Optional local performance context\n\nPrivate local handoff: `%s`. Apply only its seven documented ASSAY_PERF_* environment entries; ignore every other environment key. Use the loop-role override only as --perf-loop-role, never as DESK_LOOP. Apply entries per tool call with quoted env KEY=value arguments or supported --perf-* flags; never eval the file or export it into a persistent shell. Apply this context only for this launch and before expiresBeforeUtc; never copy them into logs, replies or a shared shell. This context is descriptive, never custody or dispatch authority. Preserve the operator-selected ASSAY_TELEMETRY setting; the handoff does not opt you in. Missing runtime propagation remains unavailable coverage.\n\n", p.performance)
	}
	w.addf("- **Item key:** `%s`\n", item)
	switch {
	case o.review():
		w.addf("- **Target repo:** `%s` — the repository the PR under review belongs to; resolve every path claim there.\n", repo)
	case o.verifier() && o.targeted():
		w.addf("- **Target repo:** `%s` — your Verify table runs against change %d at EXACTLY head `%s`, an UNMERGED head the reviewer App approved. This run never lands Evidence; if the change's head moves, the admission is void and every row refuses.\n", repo, o.targetChange, o.targetHead)
	case o.verifier():
		w.addf("- **Target repo:** `%s` — the repository whose MERGED MAIN your Verify table runs against; resolve every path claim there.\n", repo)
	case o.resumes():
		w.addf("- **Target repo:** `%s` — the open change you are resuming belongs THERE; open no other.\n", repo)
	default:
		w.addf("- **Target repo:** `%s` — the PR opens THERE, not anywhere else.\n", repo)
	}
	if crosses {
		readOnly := "The tracking checkout is READ-ONLY for you."
		if o.verifier() {
			readOnly = fmt.Sprintf("Your claim, Evidence and outcome record land in %s. The shared tracking checkout "+
				"is READ-ONLY for you; the brief's Evidence is edited only in the isolated tracking clone the "+
				"Specification line names.", p.dl.label())
		}
		w.addf("- **Tracked in:** %s — the brief and its board row live there; the deliverable lands in `%s` "+
			"(alias `%s`, resolved from %s through the alias registry). %s\n",
			p.dl.label(), repo, p.dl.alias, p.dl.source, readOnly)
	}
	w.addf("- **Checkout base:** `%s` — the `git -C` source your worktree is cut FROM. It is not your writable root.\n", w.base)
	w.addf("- **Your home worktree:** `%s` — every file operation stays under it.\n", w.home)
	if o.verifier() {
		w.verifyParent()
	}
	if o.worker() {
		w.addf("- **Branch:** `%s`\n", p.branch)
	}
	w.addf("- **Execution tier:** `%s`\n", o.tier)
	if strings.TrimSpace(o.brief) != "" {
		spec := o.shown()
		switch {
		case o.verifier() && crosses && p.tracking != "":
			w.addf("- **Specification:** `%s` (the isolated tracking clone admission bound) — run its Verify "+
				"table against the target repo; its Evidence section is the only thing you edit, here and nowhere else.\n", spec)
		case o.verifier() && crosses:
			w.addf("- **Specification:** `%s` (the shared tracking checkout — READ-ONLY for you) — run its Verify "+
				"table against the target repo. The real dispatch names the isolated tracking clone admission binds; "+
				"its Evidence section is the only thing you edit, and only there.\n", spec)
		case spec == o.brief && filepath.IsAbs(spec) && crosses:
			w.addf("- **Specification:** `%s` (in the tracking checkout — READ-ONLY for you) — implement to "+
				"its contract; do not expand scope.\n", spec)
		default:
			w.addf("- **Specification:** `%s` — implement to its contract; do not expand scope.\n", spec)
		}
	}
	if p.gateHuman {
		w.WriteString("- **Human-gated item:** a decision issue is open for it. Do not pre-empt the decision; " +
			"implement what is already settled and stop where the decision begins.\n")
	}
	w.WriteString("\n## Isolate first\n\n")
	if o.resumes() {
		w.isolateResumed()
	} else {
		w.WriteString("Work in an owned worktree OF THAT REPO. It already exists; if you must recreate it:\n\n")
		w.addf("```\ngit -C %s worktree add %s refs/remotes/origin/main --detach\n```\n\n", w.base, w.home)
	}
	w.WriteString("Check `git rev-parse --show-toplevel` before your first write and ABORT if it resolves " +
		"anywhere but your home worktree.\n\n")
	switch {
	case o.review():
		w.forReview()
	case o.verifier():
		w.forVerifier()
	case o.resumes():
		w.forShepherd()
	default:
		w.forWorker()
	}
}

// stampLater says how the change gets its stamp once it is open.
func (w *prompt) stampLater() {
	if w.attest {
		w.attestation()
	} else if strings.TrimSpace(w.model) != "" {
		w.addf("\n## Pending model stamp\n\nAfter opening the draft PR, return its number to the dispatching worker-desk. That desk sends the PR and this exact dispatch model/tier selection to the coordinator desk (the-desk), which runs:\n\n```\ndeskdispatch --stamp-only --repo %s --pr <N> --model %s --tier %s --kit %s\n```\n\nThe model and tier are the original dispatcher's selection, backed by its real dispatch receipt. Both worker-desk and its child worker are refused by this verb; a shared DESK_SESSION is claim custody, not stamp authority. Do not run this command as the worker or change your session identity to apply it. A stamp-only receipt does not renew a review claim. It writes the authoring pair (authored-model:, authored-tier:), never the dispatched-* pair a later review dispatch writes.\n", w.repo, w.model, w.tier, w.kit)
	}
}

func (w *prompt) forWorker() {
	o, p, repo := w.options, w.p, w.repo
	if p.followUp > 0 && p.partial {
		w.addf("## FOLLOW-UP — a partial delivery is already MERGED\n\n"+
			"`%s` has a merged PARTIAL delivery, `%s#%d`, which the brief's `delivery:` list declares `covers: partial`. "+
			"This dispatch continues the brief on the NEW branch `%s`, never a resume: do not push to, re-open, or "+
			"re-create the merged PR's branch. Open a NEW draft PR that names #%d as the partial delivery it follows, "+
			"and deliver the scope that PR left open.\n\n",
			briefID(o.item), repo, p.followUp, p.branch, p.followUp)
	} else if p.followUp > 0 {
		w.addf("## FOLLOW-UP — the original PR is already MERGED\n\n"+
			"`%s` was delivered by `%s#%d`, which is MERGED. This dispatch is a FOLLOW-UP on the NEW branch `%s`, "+
			"never a resume: do not push to, re-open, or re-create the merged PR's branch. Open a NEW draft PR that "+
			"names #%d as the change it follows up, and fix only what the failed verdict found.\n\n",
			briefID(o.item), repo, p.followUp, p.branch, p.followUp)
	}
	w.WriteString("## Open the draft PR in that repo\n\n")
	w.addf("Run `deskpr create` from INSIDE your worktree, so the PR lands against `%s`'s own main. "+
		"Stop at `implemented`: never set verified/done and never flip a PR ready.\n\n", repo)
	if p.dl.crossBrief {
		w.addf("CROSS-REPO delivery: this brief is homed in %s, not in `%s`. Your `deskpr create` body MUST "+
			"carry the trailer line `%s` — and NO `Brief:` line, which would be read against `%s`'s own board. The "+
			"tracking checkout is READ-ONLY for you — never write, commit or branch there — and this PR cannot flip "+
			"the tracking repo's board row: say in the PR body that the home row is handed back separately.\n\n",
			p.dl.label(), repo, p.dl.trailer(o.item), repo)
	} else if p.dl.crosses(o.root) {
		w.addf("CROSS-REPO delivery: this brief is tracked in %s, not in `%s`. Run `deskpr create --root %s` "+
			"(still from INSIDE your worktree) so the `Brief:` trailer resolves against the tracking repo's board. "+
			"That checkout is READ-ONLY for you — never write, commit or branch there — and this PR cannot flip the "+
			"tracking repo's board row: say in the PR body that the home row is handed back separately, and that "+
			"the brief's status is the minimum over its constituent PRs.\n\n",
			p.dl.label(), repo, p.dl.trackingRoot)
	}
	w.WriteString("Before `deskpr create` — and before any desk write verb (`deskfile`, `deskreply`) — " +
		"set your OWN loop identity in this shell (do NOT inherit the dispatching desk's):\n\n")
	w.WriteString("```\nexport DESK_LOOP=worker-desk\n```\n\n")
	if w.issue > 0 {
		w.addf("This is ISSUE-ONLY work: your `deskpr create` body MUST carry the trailer line "+
			"`Issue: #%d` (an issue-only PR carries `Issue: #<N>`, never a `Brief:` line).\n\n", w.issue)
		w.onIssue()
	}
	w.WriteString("Self-register the instant your draft PR opens:\n\n")
	w.addf("```\nDESK_SESSION=<your-session> deskroster set --repo %s --pr <N> --what %q\n```\n\n",
		repo[strings.LastIndex(repo, "/")+1:], o.item)
	w.WriteString("Release the dispatch claim once your branch is pushed — branch-as-claim takes over:\n\n")
	w.release()
}

func (w *prompt) forShepherd() {
	o, p, repo := w.options, w.p, w.repo
	w.WriteString("## Work the open change — do not open another\n\n")
	w.addf("This dispatch RESUMES `%s#%d`. The change is already open and your worktree is on its source "+
		"branch `%s`", repo, o.pr, p.branch)
	if p.resume != nil && p.resume.head != "" {
		w.addf(", cut at `%s` — the head the forge reported at dispatch", p.resume.head)
	}
	w.WriteString(". Do NOT run `deskpr create`: one item is one branch and one draft PR, and this item has its " +
		"PR. Push follow-up commits with `deskpr update` from INSIDE your worktree, correct the PR's own body or " +
		"title with `deskpr edit`, and reply on it with `deskreply`. " +
		"Stop at `implemented`: never set verified/done and never flip a PR ready.\n\n")
	w.WriteString("Every clause below binds the change you now carry, whoever opened it: what the kit requires of " +
		"a change before hand-back — its board row, fail-first evidence for a test it adds, a changelog fragment " +
		"where the repo enforces one — is required of this one. Where a clause is timed \"before `deskpr create`\" " +
		"or \"before you open the PR\", read it for this run as \"before the push that carries it\".\n\n")
	if p.dl.crossBrief {
		w.addf("CROSS-REPO delivery: this brief is homed in %s, not in `%s`. Run `deskpr update` from INSIDE "+
			"your worktree with no tracking `--root`. The PR body MUST keep the trailer line `%s` — and NO `Brief:` "+
			"line, which would be read against `%s`'s own board. The tracking checkout is READ-ONLY for you — never "+
			"write, commit or branch there — and this PR cannot flip the tracking repo's board row: say in the PR "+
			"body that the home row is handed back separately.\n\n",
			p.dl.label(), repo, p.dl.trailer(o.item), repo)
	} else if p.dl.crosses(o.root) {
		w.addf("CROSS-REPO delivery: this brief is tracked in %s, not in `%s`. Run `deskpr update --root %s` "+
			"(still from INSIDE your worktree) so the `Brief:` trailer resolves against the tracking repo's board. "+
			"That checkout is READ-ONLY for you — never write, commit or branch there — and this PR cannot flip the "+
			"tracking repo's board row: say in the PR body that the home row is handed back separately, and that "+
			"the brief's status is the minimum over its constituent PRs.\n\n",
			p.dl.label(), repo, p.dl.trackingRoot)
	}
	w.WriteString("Before any desk write verb (`deskpr update`, `deskpr edit`, `deskfile`, `deskreply`) — " +
		"set your OWN loop identity in this shell (do NOT inherit the dispatching desk's):\n\n")
	w.WriteString("```\nexport DESK_LOOP=worker-desk\n```\n\n")
	if w.issue > 0 {
		w.onIssue()
	}
	w.WriteString("Release the dispatch claim once your branch is pushed — branch-as-claim takes over:\n\n")
	w.release()
}

func (w *prompt) isolateResumed() {
	p, base := w.p, w.base
	w.WriteString("Work in an owned worktree OF THAT REPO. It already exists, on the open change's source branch; " +
		"if you must recreate it:\n\n")
	w.addf("```\ngit -C %s fetch origin\ngit -C %s worktree add %s %s\n```\n\n", base, base, w.home, p.branch)
	if p.resume != nil && p.resume.head != "" {
		w.addf("A recreated worktree must be at, or ahead of, the head recorded at dispatch — "+
			"`git merge-base --is-ancestor %s HEAD` must succeed inside it; if it does not, stop and report.\n\n",
			p.resume.head)
	}
}

func (w *prompt) forReview() {
	p, home := w.p, w.home
	w.WriteString("## Review the open PR — READ-ONLY\n\n")
	subject, number := "the PR named in your dispatch", "<N>"
	if w.pr > 0 {
		number = fmt.Sprint(w.pr)
		subject = "PR #" + number
	}
	w.addf("You are REVIEWING %s in `%s`. This is a REVIEW, not an implementation: you produce a "+
		"VERDICT, never a change. Do not create a pull request, do not push a branch, and do not advance "+
		"the item past review. A reviewer posts its verdict via `deskpost` (per the standing review "+
		"clauses below); it never implements, merges, or flips a PR ready.\n\n", subject, w.repo)
	w.WriteString("Review the PULL REQUEST's HEAD, not the fresh branch your worktree was cut on. Fetch the " +
		"head into your worktree and check it out first:\n\n")
	refs := "pull"
	if p.kind == forge.KindGitLab {
		refs = "merge-requests"
	}
	w.addf("```\ngit -C %s fetch origin %s/%s/head && git -C %s checkout FETCH_HEAD\n```\n\n", home, refs, number, home)
	w.WriteString(p.round.String())
	if w.finishReview() {
		w.WriteString("If the release step fails, retry from this checkout after a transient error. If the lease has changed or ownership cannot be proved, leave it with the dispatching desk.\n\n")
		return
	}
	w.WriteString("Release the dispatch claim once your verdict is posted:\n\n")
	w.release()
}

func (w *prompt) finishReview() bool {
	key, home := w.p.claimKey, kit.ShellSingleQuote(w.home)
	if w.pr <= 0 || claimref.CheckReviewKey(key, w.repo, w.pr) != nil {
		return false
	}
	verb, verdicts := "review", "approve|request-changes"
	if claimref.IsSecurityKey(key, w.pr) {
		verb, verdicts = "security-review", "pass|fail"
	}
	w.WriteString("Post your verdict, confirm it and release the dispatch claim in ONE step from the assigned review checkout. Supply the verdict body file by absolute path:\n\n")
	var handoff string
	if w.homeBound {
		handoff = " --review-home " + home + " --dispatch-ref " + kit.ShellSingleQuote(w.ref)
	}
	w.addf("```\ncd -- %s && deskpost finish %s %s %d --verdict %s --head <full head sha> --body-file <file> --claim %q%s\n```\n\n",
		home, verb, w.repo, w.pr, verdicts, key, handoff)
	if handoff != "" {
		w.addf("Save supporting evidence outside the checkout and return its location with the verdict. After the reviewer exits, the dispatching desk runs this from the checkout base named above (the repository the checkout was cut from, which may differ from the PR's repository): `deskwt review-exited %s %s`. Retirement also waits for the prune idle window (60 minutes by default), so the command usually queues the checkout for a later sweep.\n\n", home, kit.ShellSingleQuote(w.ref))
	}
	return true
}

func (w *prompt) forVerifier() {
	brief := w.brief
	if filepath.IsAbs(brief) && within(w.root, brief) {
		if rel, err := filepath.Rel(w.root, brief); err == nil {
			brief = rel
		}
	}
	w.addf("## Pre-work admission\n\nBefore any Verify row or model-attested result, run `deskdispatch --check-verifier --root %s --brief %s`. Only a successfully verified dispatcher receipt admits this exact run. PENDING, missing, refused or unreadable records admit no work. Do not edit any file in the home before the check; afterwards edit only the brief's Evidence section, never the stream index (after you return, the desk edits this brief's own row for its row-scoped landing; any stream-index change in the home refuses this check). Repeat the check before Evidence landing and carry its Verification-Attestation binding. Never stamp an implementation PR or self-stamp to pass this gate.\n\n", w.home, brief)
	w.gitEnv()
	w.WriteString("## Run the Verify table against merged main — READ-ONLY, no PR\n\n")
	w.addf("You are VERIFYING `%s` in `%s`. This is a VERIFY pass, not an implementation: you run "+
		"the item's Verify table against MERGED main and produce a written VERDICT (Evidence rows plus "+
		"the BOLD marker `**VERIFY: PASS**`, `**VERIFY: FAIL**` or `**VERIFY: BLOCKED**`, any qualifier after the closing "+
		"asterisks), never a change. Do not create a pull request, do not push a "+
		"branch for implementation changes. An Evidence-only draft follows the deskevidence lane after verification. Do not adopt the implementer's `DESK_LOOP=worker-desk` identity — those belong to the "+
		"worker kit, not this one. A verifier never sets verified/done itself and never flips a PR ready "+
		"(per the standing verifier clauses below).\n\n", w.item, w.repo)
	w.p.writeOutcome(&w.Builder, w.home)
	w.WriteString("Release the dispatch claim once your verdict has LANDED — Evidence recorded and the item " +
		"advanced or routed to the human gate — not on a branch push, which is not this class's output:\n\n")
	w.release()
}

func (w *prompt) gitEnv() {
	w.addf("## Git environment\n\nRun every Verify row in a shell started with the declared verifier Git environment "+
		"(the listed variables are removed, never set empty):\n\n"+
		"```sh\n%s\n```\n\n"+
		"Identity, credential helper and remote keys for this home live in the clone's own config "+
		"(`git config --worktree`), never through an include.path file. If an authority read still "+
		"reports could-not-check, report it as observed; never retry by stripping or rewriting Git "+
		"configuration.\n\n", verifier.LaunchShell())
}

func (w *prompt) verifyParent() {
	parent, siblings := filepath.Dir(w.home), w.p.siblings
	if !strings.HasPrefix(filepath.Base(parent), "verify-") {
		return
	}
	cache := filepath.Join(parent, ".modcache")
	if len(siblings) > 0 {
		var names []string
		for _, s := range siblings {
			names = append(names, fmt.Sprintf("`../%s` → `%s`", s, filepath.Join(parent, s)))
		}
		w.addf("- **Sibling snapshots:** %s — READ-ONLY git checkouts of each declared sibling repository's merged "+
			"main (HEAD detached at the commit `refs/remotes/origin/main` names), owned by this run alone, so a "+
			"Verify row's `git -C ../<repo>` reads that commit. Never write there; never read a sibling's "+
			"shared working tree instead.\n", strings.Join(names, ", "))
	}
	w.addf("- **Module cache:** `%s` — this run's own, empty at start, removed with your home. "+
		"Keep passing the inherited `GOCACHE` and `GOMODCACHE` on every Go command (common clause C7); "+
		"only when this run inherited no `GOMODCACHE` at all, use `GOMODCACHE=%s` with `GOPROXY=off`.\n", cache, cache)
}

func (w *prompt) attestation() {
	line, number := change.WorkerRecordLine+" <created at step "+stepStamp+">", "<attestation>"
	if r := w.p.attested; r != nil {
		line, number = r.Line(w.p.record), fmt.Sprint(w.p.record)
	}
	w.addf("\n## Pre-work worker attestation\n\nThis run was admitted under a dispatcher-authored attestation record, stamped and read back before this prompt was emitted. "+
		"Put this exact line, on its own line, in the draft PR's description:\n\n```\n%s\n```\n\n"+
		"After opening the draft PR, return its number to the dispatching worker-desk. That desk sends the PR and this exact dispatch model/tier selection to the coordinator desk (the-desk), which runs:\n\n"+
		"```\ndeskdispatch --stamp-only --repo %s --pr <N> --model %s --tier %s --kit %s --attestation %s\n```\n\n"+
		"That call refuses when the PR's branch, repository, kit or the stated model/tier disagree with the attestation; it never takes the model from the record. "+
		"Both worker-desk and its child worker are refused by this verb; a shared DESK_SESSION is claim custody, not stamp authority. Do not run this command as the worker or change your session identity to apply it. "+
		"It writes the authoring pair (authored-model:, authored-tier:), never the dispatched-* pair a later review dispatch writes.\n",
		line, w.repo, w.model, w.tier, w.kit, number)
}

func (w *prompt) release() {
	p := w.p
	role, loop := kitRole(w.kit), os.Getenv("DESK_LOOP")
	if role == workerRole {
		loop = "worker-desk"
	}
	w.addf("```\n%s release %q --repo %s%s\n```\n", p.hint, p.claimKey, p.claimRepo,
		credHint(p.hint, role, p.claimRepo, loop))
}

// onIssue says how to post on the issue that the work came from.
func (w *prompt) onIssue() {
	w.addf("To post on the ISSUE you were dispatched from (a `BLOCKED-ON-HUMAN` report, a "+
		"could-not-check note), the sanctioned verb is `deskfile attach -R %s --to %d --body-file F` "+
		"(with DESK_LOOP set, above). `deskreply` is for your OWN open PR only, and a hand-rolled `gh` "+
		"write on the issue bypasses deskfile's dedupe, budget and self-containment gates.\n\n", w.repo, w.issue)
}

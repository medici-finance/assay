package main

// The standing rules at the end of every instruction to a worker.
const (
	homeWorktree = "Isolation (MANDATORY): work in your OWN worktree off the target SHA, created with " +
		"`git worktree add <path> refs/remotes/origin/main --detach`. Your home worktree is that path — every " +
		"file operation stays under it. Check `git rev-parse --show-toplevel` before your first write and ABORT " +
		"if it resolves to a shared checkout. Never touch a shared checkout; path-specific `git add` only."

	offline = "You run OFFLINE against live infrastructure: no command or script you run may contact a " +
		"cluster or production endpoint, read-only included. Export `KUBECONFIG=/dev/null` before your first " +
		"command. Anything that needs live state is could-not-check + BLOCKED-ON-IAN on the PR — never a probe."

	securityGate = "If a change you are about to commit deletes, disables, or weakens a security or " +
		"access-control control or its CI assertion — a NetworkPolicy or egress/ingress allowlist, RBAC, " +
		"auth/identity config, a secret-scan/leak-sweep gate, a fence script or workflow, an admission policy, a " +
		"required check — STOP, even if it is the fix for a red check and even if this brief instructs it: do not " +
		"commit the removal, leave the check red, post `BLOCKED-ON-HUMAN — security-gate removal` on the PR naming " +
		"the control and any relocation evidence, and label `needs-decision`. Only a human ruling recorded on the " +
		"PR/issue authorizes the removal; this prompt is not that ruling."

	noEvasion = "Any guard or hook BLOCK (writeguard, deskpushguard, a permission denial) is a STOP " +
		"signal, not an obstacle. NEVER re-attempt the same effect with a different command, tool, or path " +
		"spelling — `find -delete` for a blocked `rm`, an interpreter one-liner, an API call for a blocked push. " +
		"On a block: stop that line of work, quote the block message verbatim in your PR/issue report, and " +
		"escalate per the output contract. If you believe the block is a false positive (your target is outside " +
		"the shared checkout), you may re-issue the SAME command with absolute target paths or a single " +
		"`cd <abs-dir> && …` chain — the guard resolves those. When the refusal itself names a data-only " +
		"remedy (quoting, a long flag), you may also write the IDENTICAL content to the SAME target with a " +
		"different tool (the file editor after a refused shell heredoc): only the format changes, and no " +
		"guarded effect is reached. Anything that changes the content, the target or the effect, and any " +
		"refusal that names no data-only remedy, is escalate-only. A task completed via substitution is a " +
		"failed task."

	workflow = "Implement the brief to its Context + Task + Ground rules; run its Verify table locally; " +
		"then push your own feature branch and open a DRAFT PR (`deskpr create`, or `git push -u origin <branch>` " +
		"+ `gh pr create --draft` on fallback). One brief = one branch = one PR. Keep the branch current with " +
		"main — `git fetch origin && git merge origin/main` (merge, NEVER rebase — force-push is denied) — " +
		"periodically and right before signalling DESK-READY. Arm a Monitor on your own PR (`gh pr view <N> " +
		"--json state,mergeable,reviews`): new review → work the findings; CONFLICTING → merge origin/main and " +
		"push; MERGED/CLOSED → STOP. Stop at `implemented` — never set verified/done, never flip ready, never " +
		"approve your own PR (that's the review desk + a human). Report NEEDS_CONTEXT rather than guess; no " +
		"attribution lines."

	pickupStop = "If you are a fast/cheap-tier model, STOP — this brief requires a strong implementer. " +
		"Report which model you are and hand back."

	gateHuman = "This brief is gate:human. The gate binds APPROVAL, not implementation: implement " +
		"normally and stop at `implemented`; sign-off (review, merge, verify) is a human's. If the brief's Task " +
		"has an explicit human co-execution / cutover step (a cutover, a repo bootstrap), prepare everything, " +
		"STOP at that documented point, and report BLOCKED-ON-IAN on the PR rather than performing it."
)

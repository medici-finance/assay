<!-- assay:bindings:begin -->
## Assay resident operating rules

<!-- GENERATED from plugins/assay/resident-rules.md by `harnessgen resident`. Do not hand-edit; run the generator. -->

RESIDENT OPERATING RULES (assay plugin v1.0.100). These are the project-agnostic rules the desk skills rely on. Violate none without the human driver's explicit say-so.

1. EVIDENCE-NOT-CLAIMS: every assertion needs a verifiable artifact (command output, file hash, log line) — never a bare text claim. Your own self-report is untrustworthy. Verify before asserting.
2. ISOLATION: own worktree for every implementer, NEVER the shared checkout. Never git restore/clean a checkout you didn't create. Path-specific git add only — never -A. Check git rev-parse --show-toplevel before first write — abort if it resolves to the shared checkout.
3. NEUTRAL-DISPATCH WORDING: when dispatching reviewers or workers, describe the work in plain correctness language (wrong values, forked state, fails-to-fire). Frame the task by the observable defect, not by speculative intent — it keeps the dispatch precise, actionable, and free of unfounded assumptions about cause.
4. OUT-OF-REPO PROTOCOL: files outside the repo (~/.claude/**) have no worktree isolation and edits go live instantly. Briefs touching them must declare exact paths in Context. At most ONE such brief in flight at a time. Apply edits LAST, commit in the ~/.claude stopgap repo.
5. NO ATTRIBUTION LINES anywhere: no Co-Authored-By in commits, no Generated-with-Claude-Code in PRs/issues/comments.
6. MODEL-TIER AWARENESS: this session can be silently downgraded. On probe (the human driver asks your model): present env model line verbatim, keep working. On assertion of downgrade: stop synthesis/judgment/composition, fall back to verification and transcription.
7. REDACTION: private repo -> full defect detail on PR (worker needs file:line + mechanism); redact secret MATERIAL (tokens/keys/PII), never defect descriptions. Never carry internal locators for private or org-internal forges, trackers and CI across a trust boundary: full URLs, clone URLs and host+path links stay inside their original trust boundary. Elsewhere use opaque role+number refs (e.g. source issue #42, source CI run #7), with no hostname, path or query. Same-venue same-visibility links remain valid.
8. GIT PUSH POLICY: NEVER push to main or merge without the human driver's explicit say-so. Branch push + draft PR is standing-authorized. Never trigger workflows or mutating kubectl.
9. SHARED-VALUE DISCIPLINE: a brief changing a value other components read must enumerate consumers and verify the flow end-to-end — not just the changed site.
10. CLASS-SWEEP RULE: a fix at one site is almost never alone. Grep for siblings and route each one (fixed-in-this-brief / follow-up brief / out-of-scope).

See the assay skill bodies for the full operating manual. These are the compressed rules — the skill bodies carry the reasoning and the war stories.

**Desk transport for this repo:** GitHub — desk write verbs use `gh`.
<!-- assay:bindings:end -->

package main

const usage = `deskpost — post the reviewer App's verdict / comment / ready-flip

usage:
  deskpost review          <owner/repo> <pr>     --verdict approve|request-changes --head <full-40-or-64-char-sha> --body-file F
  deskpost security-review <owner/repo> <pr>     --verdict pass|fail              --head <full-40-or-64-char-sha> --body-file F
  deskpost comment         <owner/repo> <number> --body-file F [--head <full-40-or-64-char-sha>] [--kind issue|mr]
  deskpost ready           <owner/repo> <pr>
  deskpost finish review|security-review <owner/repo> <pr> --verdict <…> --head <full-40-or-64-char-sha> --body-file F --claim <claim key>
  deskpost version

the two verdict verbs (a risk-classed PR needs BOTH at the same head):
  review           the CORRECTNESS verdict. Body carries 'Verdict: approve|request-changes'.
                   Submitted as APPROVE / REQUEST_CHANGES. Refuses a body carrying a
                   'Security-Review:' line — that verdict goes through security-review,
                   so a security pass can never land as APPROVED.
                   A finding about an encrypted file CITES it by path:line and
                   describes it; a quoted sops footer or envelope is refused (#2060).
  security-review  the SECURITY verdict. Body carries
                   'Security-Review: pass|fail'. A PASS is submitted as a COMMENT-event
                   review — state COMMENTED, so ` + "`ready`" + `'s gate (e) can read it while the
                   board's review state is NOT flipped to APPROVED over live correctness
                   findings. A FAIL is submitted as REQUEST_CHANGES. Do NOT post a clean
                   security pass as a plain comment: ` + "`ready`" + ` admits on reviews, never
                   on comments, so a comment-shaped pass leaves a risk-classed PR
                   unflippable (#513 / #438).
  ready            a description line ` + "`Hold-until: #<number>`" + ` refuses the flip (exit 6) until that
                   pull request of the same repository has merged; a hold line that cannot be
                   read is exit 5 (hold-until, the condition deskflip and deskautolane run).
  ready            also refuses (exit 6, could-not-check) a head the post-flip check below
                   already returned to draft: a trusted comment carrying that check's hidden
                   marker for the CURRENT head, while a fresh merge-requirement read shows
                   the cause the marker records still holds (#7096). The same condition as
                   deskflip's not-reverted. It is the one read of the comment thread ` + "`ready`" + `
                   makes, and it can only refuse, never admit. A comment thread or a
                   requirement read it cannot read is also exit 6. A new head clears it (#6254).

targets:
  comment        reviewer-role callers only: DESK_LOOP must resolve to reviewer.
                 Other roles refuse before minting credentials or reaching the forge.
                 Keep your own loop identity. Use deskfile attach --kind issue for issue
                 comments under your role, or deskreply for your own PR.
                 <number> may be a PULL REQUEST or an ISSUE — GitHub numbers both from one
                 per-repo sequence, so the number names exactly one object and deskpost
                 resolves which kind it is against the API before posting (no flag, no
                 guess). Both kinds get the same body checks, trust gate, budget, audit
                 line and idempotency. --head is optional and PR-only: when given, the
                 comment is refused if the head has moved since it was written.
                 --kind issue|mr forces the object kind instead of the automatic
                 resolution above (pr is accepted as an alias of mr). GitLab numbers
                 issues and merge requests in SEPARATE sequences, so #4 and !4 routinely
                 both exist; without --kind the automatic resolution can silently land on
                 the wrong one. Omitted, behaviour is unchanged.
  review, security-review, ready
                 pull requests ONLY. Given an issue number they refuse (exit 5) and name
                 ` + "`comment`" + ` — they never report it as unverifiable (exit 6).

after the ready flip:
  ready          reads the forge's merge state (GitHub's mergeStateStatus) with the PR's
                 draft flag, re-reading an UNKNOWN or DRAFT state, or a PR that still reads
                 as a draft, for up to 30s: ready means mergeable per the forge. GitHub
                 reports a draft as BLOCKED, so a draft read is never a revert. DIRTY on a
                 PR that is NOT a draft returns it to draft with one comment naming the
                 state and the head, and exits 5 (exit 6, nothing retried, if the return
                 to draft fails). BLOCKED is computed for the reader, so on a BLOCKED read
                 it reads the requirements every reader sees alike (no merge conflict,
                 the review decision, every required check at the head): any one unmet,
                 a read that fails, or a base-branch rule the read sees but does not
                 evaluate (conversation resolution, signed commits, a merge queue ...)
                 reverts the same way and the comment names it, its marker recording the
                 cause; all met, with no such rule, leaves it ready with a could-not-check
                 comment and notice. A mergeable verdict of UNKNOWN is re-read within the
                 same 30s bound; still UNKNOWN then, it is could-not-check and never a
                 recorded cause (#7096).
                 CLEAN, HAS_HOOKS, UNSTABLE and BEHIND leave it ready. Anything else at 30s, a draft included, leaves it ready with a
                 could-not-check comment and notice. This is
                 the only un-ready and never a verb of its own (ruling:
                 https://github.com/medici-finance/assay/issues/6242#issuecomment-6812384155).

finishing a review (one command instead of three):
  finish         ` + "`finish review …`" + ` / ` + "`finish security-review …`" + ` take that verb's arguments plus
                 --claim <claim key> (the dispatch claim your assignment names). In order,
                 stopping at the first step that does not succeed:
                   1. post the verdict — the SAME checks, identity, budget and refusals as
                      the verb it names, with that verb's exit code;
                   2. confirm a review by the reviewer identity with this body is recorded
                      at --head (exit 6 if it cannot be read back);
                   3. release the dispatch claim (a claim already gone is not a failure)
                      and write an audit line for the release.
                 Then ONE line on stdout:
                   deskpost finish: review=<link or id> state=<STATE> head=<sha> claim=released|already-released
                 Review assignments supply --review-home <checkout> and --dispatch-ref <attempt>.
                 Finish saves the confirmed review handoff before releasing the claim. After the
                 parent acknowledges reviewer exit, deskwt retires the checkout when eligible.
                 A stop names the step and what was and was not done; nothing after the
                 failed step runs. Running the same command again does not post the verdict
                 a second time: a review by the reviewer identity with this body at --head is
                 found on the change and not re-posted, from this session or another. On a
                 forge with a merge-hold that run still checks the hold against the recorded
                 verdict before it exits 0: it re-arms the hold where the verdict requires
                 one and never releases one (README, "deskpost finish"). The
                 claim is released LAST because the post step needs it held. --claim must be
                 a review claim of this change AND of this lane — a key with a "security"
                 segment for "finish security-review", one without for "finish review" (exit
                 2 otherwise, before anything is posted). Run finish from the assigned review checkout. Its receipt must match the holder and dispatch run.
                 Older claims lacking run evidence stay held for the dispatching desk.
                 With --dry-run only step 1 is rehearsed.

modifiers (every mutating verb; both default off):
  --dry-run       run every check, then STOP before the write. Exit 0, audited 'dryrun' —
                  a result class NEITHER meter counts, so rehearsing a body until it passes
                  costs no charged attempt. It waives nothing: same checks, same order.
  --wait <dur>    on a rate-limit refusal (exit 4), wait in-tool up to <dur> (max 90m) for the
                  budget to free, instead of returning 4. Use this rather than falling back
                  to a raw 'gh pr review' — that command has NO --head flag, so a verdict
                  written against one commit lands on whatever the head is when it runs.

exit codes: 0 ok/noop/dryrun · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable · 2 usage
`

package main

const (
	evasionGuidance = "If your write targets a path OUTSIDE the shared checkout, re-issue the same command with absolute target paths (or one `cd <abs-dir> && …` chain) — the guard admits those. Do NOT substitute a different command to achieve the write: a block is a stop signal, and substitution is an escalation-worthy policy violation."

	claimRefusal = `writeguard: BLOCKED — the shared-OK claim is HUMAN-ONLY.
This %s call would write the writeguard claim sentinel (%s):
  %s
No session can issue its own exemption. A claim that any tool call could set is not a gate: dispatched workers are shared-homed by construction (#1035) and are exactly the population the isolation backstop exists to constrain, so the claim is settable only OUT OF BAND — by a human, in their own terminal, where no hook runs:
  mkdir -p %s
  printf '%%s\n' <shared-checkout-path> > %s   # scoped to one checkout
  # or, to claim any checkout on this machine: touch %s
The claim expires after %s; renew or drop it the same way (this guard refuses both from a session).
Dispatched/worker session? The claim is not yours to make — isolate instead: git worktree add ../tracker-<name> -b <branch> origin/main (absolute sibling path) and work there.`

	sharedHomedRefusal = `writeguard: BLOCKED — isolation backstop (shared-homed exemption is OPT-IN, #1035).
This session is homed in the SHARED checkout (%s) and this %s call targets it:
  %s
The shared-homed exemption must be CLAIMED explicitly (cf. ASSAY_MAIN_COMMIT_OK), and only a HUMAN can claim it — no session, including this one, can issue its own (#1190 review). Both mechanisms live outside the tool surface:
  - a human shell: export WRITEGUARD_SHARED_OK=1 (once per shell); or
  - a human terminal, outside Claude Code (the env var cannot be set from the Bash tool — fresh shell per call, #1190):
      mkdir -p %s
      printf '%%s\n' %s > %s   # scoped to this checkout; an empty file claims any
    The sentinel expires after %s; renewing and dropping it are human acts too — this guard refuses tool-surface writes to that path.
Dispatched/worker session? The claim is not yours to make — isolate instead: create your own worktree (git worktree add ../tracker-<name> -b <branch> origin/main, absolute sibling path) and work there.`

	sharedRefusal = `writeguard: BLOCKED — isolation backstop.
This session is homed in %s, but this %s call targets the SHARED checkout (%s):
  %s
Write ONLY inside your own worktree (%s). Never write to the shared checkout via absolute paths, and never cd into it — read it with git -C / absolute-path reads if you must. If this operation is genuinely meant for the shared checkout, it must run from a session homed there (the coordinator or a direct human session) with WRITEGUARD_SHARED_OK=1 exported.`

	tokenRefusal = `writeguard: BLOCKED — ambient forge credential read.
This Bash call's text holds a word of the gh CLI's token read (` + "`gh auth token`" + `, or gh asked to print its stored token): auth, token, oauth_token, git-credential, or gh together with status unless every command is a listed read (git status or git -C <dir> status, unset of variable names other than GH_CONFIG_DIR or a minted one, gh pr view, list or checks, gh run view or list, gh issue view or list, piped to grep, head, tail or wc), anywhere in the text, quoted or not. The --json field list of one of those gh reads is never read for status. Outside that list the guard does not parse the shell, so prose naming one of those words is refused too. If the words are prose (a commit message, a PR body or comment, a search pattern), write the text to a file and pass -F <file> / --body-file <file> / a pattern file:
  %s
The gh CLI's stored login belongs to whichever account last authenticated on this machine, not to this session's role identity. A desk session (DESK_LOOP or DESK_SESSION is set) never reads or uses it, not even for a read-only call.
The ONLY sanctioned credential path is your role's minted token: desktoken <role>. It prints the path of a token file; pass that file's contents as GH_TOKEN to the one command that needs it, and never print or export the token.
If the mint fails or comes back empty, STOP and report it. Do not fall back to the stored login, another account, or another way of reading the same token: a block is a stop signal, and substitution is an escalation-worthy policy violation.`

	filterRefusal = `writeguard: BLOCKED — gh output filter reads beyond the JSON output.
This Bash call's --jq or -q filter names env, $ENV, now, localtime or strflocaltime:
  %s
Filters that select or format the command's JSON are not refused.
If the name is only data, quote it as a string or a quoted key. A brace expansion in the flag or the filter counts too: write the words out. The guard does not tie a flag to its command, so a -q on another command beside gh counts as well: use that command's long flag.
Otherwise this is a stop: if the session needs what the filter would read, report that. Do not respell the filter or swap the command for another way of reading the same value.`

	calloutRefusal = `writeguard: BLOCKED by the adopter's dangerous-command callout.
Callout: %s
Reason:  %s
Command: %s
This is adopter policy, not a rule of the shared guard — the callout named this command as one this organisation refuses to run against the shared checkout. Work in your own worktree instead:
  git worktree add ../<repo>-<name> -b <branch> origin/main   # absolute sibling path
If you believe the callout is wrong, that is a conversation with whoever owns it; this guard has no waiver.`

	calloutFailure = `writeguard: BLOCKED — the configured dangerous-command callout did not answer.
Callout: %s
Problem: %s
A write guard fails CLOSED: a callout that cannot be consulted is refused, not waived. Nothing about this command was judged — it is blocked because the check configured for it did not run.
Fix the callout (it must be an executable, not group- or world-writable, exiting 0 and printing %q or %q), or unset %s to fall back to the shared guard's compiled indicators alone.`
)

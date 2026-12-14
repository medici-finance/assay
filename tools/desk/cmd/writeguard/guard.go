package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/medici-finance/assay/deskcore/writepolicy"
)

// Denial text belongs to the hook protocol. All decisions come from writepolicy.
func (c Config) sentinelBlock(tool, target string) Verdict {
	sentinel := sentinelPathForMessage()
	return Verdict{
		Block: true,
		Reason: fmt.Sprintf(`writeguard: BLOCKED — the shared-OK claim is HUMAN-ONLY.
This %s call would write the writeguard claim sentinel (%s):
  %s
No session can issue its own exemption. A claim that any tool call could set is not a gate: dispatched workers are shared-homed by construction (#1035) and are exactly the population the isolation backstop exists to constrain, so the claim is settable only OUT OF BAND — by a human, in their own terminal, where no hook runs:
  mkdir -p %s
  printf '%%s\n' <shared-checkout-path> > %s   # scoped to one checkout
  # or, to claim any checkout on this machine: touch %s
The claim expires after %s; renew or drop it the same way (this guard refuses both from a session).
Dispatched/worker session? The claim is not yours to make — isolate instead: git worktree add ../tracker-<name> -b <branch> origin/main (absolute sibling path) and work there.`,
			tool, sentinel, target,
			filepath.Dir(sentinel), sentinel, sentinel, sentinelTTL()),
	}
}

// blockEvasionGuidance is appended to every block message (#1193): it names
// the ONE sanctioned exit for an out-of-checkout false positive (re-issue the
// SAME command with targets the guard can resolve) and forbids substituting a
// different command. The 2026-08-16 incident's worker answered a
// false-positive `rm` block with `find … -delete` instead of re-issuing —
// this line turns that confusion into a correct self-service re-issue.
const blockEvasionGuidance = "If your write targets a path OUTSIDE the shared checkout, re-issue the same command with absolute target paths (or one `cd <abs-dir> && …` chain) — the guard admits those. Do NOT substitute a different command to achieve the write: a block is a stop signal, and substitution is an escalation-worthy policy violation."

func (c Config) renderBlock(detail writepolicy.Detail) Verdict {
	tool, target := detail.Tool, detail.Target
	if detail.SharedHomed {
		// Shared-homed session WITHOUT the opt-in token (#1035): with the
		// token it would have been exempt and never reached here. The
		// generic message below would name the shared checkout as "your own
		// worktree" — wrong guidance for this population.
		return Verdict{
			Block: true,
			Reason: fmt.Sprintf(`writeguard: BLOCKED — isolation backstop (shared-homed exemption is OPT-IN, #1035).
This session is homed in the SHARED checkout (%s) and this %s call targets it:
  %s
The shared-homed exemption must be CLAIMED explicitly (cf. ASSAY_MAIN_COMMIT_OK), and only a HUMAN can claim it — no session, including this one, can issue its own (#1190 review). Both mechanisms live outside the tool surface:
  - a human shell: export WRITEGUARD_SHARED_OK=1 (once per shell); or
  - a human terminal, outside Claude Code (the env var cannot be set from the Bash tool — fresh shell per call, #1190):
      mkdir -p %s
      printf '%%s\n' %s > %s   # scoped to this checkout; an empty file claims any
    The sentinel expires after %s; renewing and dropping it are human acts too — this guard refuses tool-surface writes to that path.
Dispatched/worker session? The claim is not yours to make — isolate instead: create your own worktree (git worktree add ../tracker-<name> -b <branch> origin/main, absolute sibling path) and work there.`,
				c.SharedRoot, tool, target,
				filepath.Dir(sentinelPathForMessage()), c.SharedRoot, sentinelPathForMessage(), sentinelTTL()) +
				"\n" + blockEvasionGuidance,
		}
	}
	home := detail.Home
	return Verdict{
		Block: true,
		Reason: fmt.Sprintf(`writeguard: BLOCKED — isolation backstop.
This session is homed in %s, but this %s call targets the SHARED checkout (%s):
  %s
Write ONLY inside your own worktree (%s). Never write to the shared checkout via absolute paths, and never cd into it — read it with git -C / absolute-path reads if you must. If this operation is genuinely meant for the shared checkout, it must run from a session homed there (the coordinator or a direct human session) with WRITEGUARD_SHARED_OK=1 exported.`,
			home, tool, c.SharedRoot, target, home) +
			"\n" + blockEvasionGuidance,
	}
}

// deskSession reports whether the hook's OWN environment marks a desk session:
// DESK_LOOP or DESK_SESSION non-empty. The core reads no environment, so this
// gate is the adapter's (docs/write-policy.md, "Core and adapters").
func deskSession() bool {
	return os.Getenv("DESK_LOOP") != "" || os.Getenv("DESK_SESSION") != ""
}

// ambientTokenRefusal refuses a Bash command that runs the gh CLI's token read
// (#4821); run calls it only in a desk session, so outside one the hook stays
// silent. call is the call's one classification (classifyCall), shared with
// the path policy. The decision is writepolicy's trigger-word match on the raw
// command text: a trigger word anywhere refuses, whatever surrounds it.
func ambientTokenRefusal(call *classifiedCall) (Verdict, bool) {
	if !call.cl.ReadsAmbientForgeToken() {
		return Verdict{}, false
	}
	return Verdict{
		Block: true,
		Reason: fmt.Sprintf(`writeguard: BLOCKED — ambient forge credential read.
This Bash call's text holds a word of the gh CLI's token read (`+"`gh auth token`"+`, or gh asked to print its stored token): auth, token, oauth_token, git-credential, or gh together with the word status unless every command is a listed read, anywhere in the text, quoted or not. A field path such as .status, or a name such as statusCheckRollup or a /status API path, is not the word; status in echo text, a heredoc or a jq shorthand such as {name,status} is. The listed reads are: git status or git -C <dir> status; unset of variable names other than GH_CONFIG_DIR or a minted one; gh pr view, list or checks, gh run view or list, gh issue view or list, with -R OWNER/REPO, the listed flags and a --jq or -q that is only a field path such as .state; piped to grep, head, tail or wc; and the mint T=$(desktoken <role>), TF=$(desktoken <role>) or GH_TOKEN=$(desktoken <role>), optionally ending in 2>/dev/null inside the $( ) and with no pipe inside it, read back only as GH_TOKEN=$(cat "$T") or GH_TOKEN=$(cat "$TF") before one of those gh commands. Any other command (echo, awk, gh api, export), a redirection such as 2>&1, any other $ or $( ), or a quoted blank makes the call not a listed read. Outside that list the guard does not parse the shell, so prose naming one of those words is refused too. If the words are prose (a commit message, a PR body or comment, a search pattern), write the text to a file and pass -F <file> / --body-file <file> / a pattern file:
  %s
The gh CLI's stored login belongs to whichever account last authenticated on this machine, not to this session's role identity. A desk session (DESK_LOOP or DESK_SESSION is set) never reads or uses it, not even for a read-only call.
The ONLY sanctioned credential path is your role's minted token: desktoken <role>. It prints the path of a token file; pass that file's contents as GH_TOKEN to the one command that needs it, and never print or export the token.
If the mint fails or comes back empty, STOP and report it. Do not fall back to the stored login, another account, or another way of reading the same token: a block is a stop signal, and substitution is an escalation-worthy policy violation.`, call.target),
	}, true
}

// ghFilterRefusal refuses a Bash command whose gh --jq / -q filter reads beyond
// the JSON output (#5078; docs/write-policy.md states the limits); like
// ambientTokenRefusal, run calls it only in a desk session. The decision is
// writepolicy's, over the call's one classification.
func ghFilterRefusal(call *classifiedCall) (Verdict, bool) {
	if !call.cl.ReadsOutsideGhOutput() {
		return Verdict{}, false
	}
	return Verdict{
		Block: true,
		Reason: fmt.Sprintf(`writeguard: BLOCKED — gh output filter reads beyond the JSON output.
This Bash call's --jq or -q filter names env, $ENV, now, localtime or strflocaltime:
  %s
Filters that select or format the command's JSON are not refused.
If the name is only data, quote it as a string or a quoted key. A brace expansion counts too, refused without being worked out: one that could build the flag (a - after a brace, a comma or an expansion, which can split the word, with a q after it; a range of characters such as {+../}, however quotes, backslashes or expansions spell its ends or its ..; or a $'…' or $"…" piece in the brace word), or a brace in an unquoted filter value: write the words out. A quote elsewhere in the call (an apostrophe in a comment or heredoc, another quoted filter) can make the guard read a quoted jq object as unquoted, so a second object filter holding a comma, such as '{c,d}', can be refused: run that gh call as its own Bash call. The guard does not tie a flag to its command, so a -q on another command beside gh counts as well: use that command's long flag.
Otherwise this is a stop: if the session needs what the filter would read, report that. Do not respell the filter or swap the command for another way of reading the same value.`, call.target),
	}, true
}

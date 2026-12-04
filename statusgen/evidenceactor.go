package main

// evidenceactor.go — the EVIDENCE-ACTOR check (desk-apps/07).
//
// THE HOLE IT CLOSES. `F-verify-self-attest` (open since 2026-07-17):
// "Model-gated verified/done is fully self-attestable: 'independent verification'
// and verifier-tier are substring matches on free-text the verifying session
// writes about itself." Every existing control on a `verified` row reads text the
// verifying session authored — attribution.go's verifier-floor reads the Verified
// cell's runner token, evidenceHasIndependentRow reads the Evidence table's Runner
// column, and both are prose in a file the same session committed. A session that
// wants a green row writes `2026-07-20 opus-verifier` and an Evidence row whose
// Runner cell says something other than "implementer", and every one of those
// checks passes.
//
// THE MECHANISM. A `## Evidence` section is a set of LINES IN GIT. Who committed
// each of those lines is not free text — it is commit metadata, written by
// whatever identity pushed, not by the sentence being asserted. This check reads
// it: for every README row at `verified` or `done`, `git blame` the brief file's
// Evidence section and ask whether ANY of its current lines is owned by an
// ACCEPTED VERIFIER ACTOR. A section owned entirely by the implementing identity
// is the F-verify-self-attest shape, and now says so out loud.
//
// DERIVE-OR-DIFF. One declared source: the accepted actor is the roster's
// `verifier=<slug>:<id>` role binding in ASSAY_TRUSTED_BOT_SLUGS (rosterconfig.go),
// which topology.yaml names as "the identity whose Evidence commits count as
// PROVEN attribution". Nothing is hardcoded here and no new roster key is added —
// a second key would have to be recognised by BOTH readers of one roster.env, and
// an unknown ASSAY_ key draws a NOTICE from the desk-tools reader (#1261) and still
// refuses statusgen's whole configuration.
//
// ── WHICH SIGNAL IS TRUSTED, AND WHY (this is the load-bearing decision) ───────
//
// TRUSTED: the commit's AUTHOR EMAIL, in GitHub's noreply form
// `<numeric-id>+<login>@users.noreply.github.com`, matched on the NUMERIC ID
// against the roster binding. The id is GitHub's permanent handle for an account;
// a login is not (a deleted login can be re-registered by someone else, which is
// the argument rosterconfig.go already makes for requiring an id on
// ASSAY_BLESS_LOGIN). When the roster binding carries no id the match degrades to
// login-only, and the check SAYS SO in its own output rather than quietly
// accepting the weaker key.
//
// NOT TRUSTED: the author DISPLAY NAME. `git -c user.name='<verifier>[bot]' commit`
// sets it to anything. It is read here only to NAME a mismatch (see the impostor
// case below), never to accept one.
//
// NOT TRUSTED: the GPG signature, and this is measured rather than assumed. Every
// App commit in this repo — verifier and worker alike — carries `%G? = G` signed by
// ONE operator key (`%GS` resolves to the same single signer for both roles),
// because the signing happens on the operator's machine after the App identity has
// already been chosen. The signature therefore attests WHICH MACHINE produced the
// commit, not WHICH ACTOR authored it, so keying acceptance on it would accept a
// worker-authored Evidence section. The human-authored commits in the same range
// report `%G? = E` (key not in the verifying keyring), so a signature-keyed check
// would additionally reject the strongest actor in the fleet. Signature is a
// machine-provenance signal here, not an actor signal.
//
// NOT CONSULTED AT ALL: any GitHub API field, including a review's `commit_id`. A
// live case on 2026-08-13 had a review's `commit_id` reporting the current head
// while the same review's body said it had read an earlier commit — a check that
// pins "who verified what, at which head" to one API field inherits that
// disagreement. This check does not pin a head at all: it asks only "did an
// accepted actor commit these Evidence lines", which the local object database
// answers. It is also why --lint stays offline and network-free.
//
// WHAT THIS IS: TAMPER-EVIDENT, NOT TAMPER-PROOF. Whoever holds the working copy
// can `git -c user.email='<id>+<slug>[bot]@users.noreply.github.com' commit` and
// mint an accepted-looking author. The check does not claim otherwise, and the
// honest framing is verifyrun.go's, for the same reason: the value is that the
// forgery becomes a SPECIFIC, NAMED, DIFFABLE ACT recorded in commit metadata
// rather than an unremarkable sentence in a markdown table, and that the same
// commit is visible on GitHub's push events under the identity that actually
// pushed it. It raises the cost and the visibility of a false `verified`; it does
// not make one impossible. Closing that residual needs the desk-apps/08 server-side
// ruleset (who may push what to main), which has not landed.
//
// ── THREE-STATE (desk-hardening/01) ───────────────────────────────────────────
//
//	checked-clean      an accepted actor owns at least one current Evidence line
//	checked-failed     the section exists and NO accepted actor owns any of it
//	could-not-check    the accepted-actor set is unknown, blame could not run, or
//	                   the clone is shallow/grafted and blame cannot see the backing
//
// could-not-check is load-bearing and is never rendered as either of the others.
// The shapes that produce it:
//
//   - THE ROSTER IS UNCONFIGURED, or configures no `verifier=` role. There is then
//     no accepted actor to compare against, and "no accepted actor committed this"
//     would be trivially true for every row in the corpus — a checked-failed
//     verdict derived from the checker's own ignorance. One could-not-check NOTICE,
//     zero findings.
//
//   - GIT BLAME FAILED for a row (untracked file, no .git, a tree exported with
//     `git archive`). Reported as its own could-not-check line naming the count;
//     those rows are excluded from the clean AND the flagged tally, never folded
//     into either.
//
//   - THE CLONE IS SHALLOW OR GRAFTED (`.git/shallow`), and blame for the row
//     bottoms out at the graft boundary. This is the failure this check was
//     hardened against: a `.git/shallow` graft (a `--depth` fetch anywhere in the
//     shared object DB is enough) truncates history, so `git blame` cannot walk
//     past the boundary commit and attributes every pre-graft line to that boundary
//     — which is typically a status-regen/worker commit, not the verifier who
//     actually authored the Evidence. The backing commit is UNREACHABLE, not
//     ABSENT. Reading that as "unbacked" would make a single shallow fetch silently
//     flip a tamper sensor toward "everything is self-attested" for every session on
//     the box — a sensor failing toward the UNSAFE verdict, which is as wrong as one
//     failing open. Detected via `git rev-parse --is-shallow-repository` AND the
//     `boundary` marker git blame emits for the grafted commit, so it fires ONLY on
//     graft-induced unreachability: a genuinely-absent backing on a FULL clone
//     (is-shallow == false) still reports unbacked, and a shallow clone whose
//     backing commit is visible past the graft is still judged normally. The remedy
//     is `git fetch --unshallow`; the sensor only reports honestly, it does not
//     attempt the fetch (offline, and out of its scope).
//
// A tamper-evidence check that fails open is worse than no check, because it
// launders an unverified row as checked; one that fails toward "unbacked" on a
// blind spot is just as wrong, because it launders a blind spot as a finding. So
// every path that cannot establish the actor says so by name.
//
// ── SEVERITY: NOTICE, AND THE NUMBER THAT DECIDED IT ──────────────────────────
//
// MEASURED before choosing, against this repo at 1910eff7 on 2026-08-13:
// 141 README rows sit at `verified` or `done`. 92 of them (65%) have an Evidence
// section that no accepted actor owns — in almost every case the section is owned
// end-to-end by the WORKER App, i.e. the implementing identity wrote its own
// verification evidence, which is F-verify-self-attest observed rather than
// hypothesised. 48 are backed by the verifier App, all of them post-dating the
// deskevidence cutover (desk-apps/04). One (issue-flow/04) came back
// UNRESOLVED-IDENTITY: its Evidence commit carries the verifier LOGIN with the
// App's numeric App-id in the noreply address where the bot USER id belongs — the
// same mint defect that leaves `.author.login` null on GitHub, and 245 commits in
// this repo's history carry that malformed address. That row is why the notice for
// this class refuses to call it forgery: the misconfiguration and the forgery look
// identical from here, and only a human reading the commit can tell them apart.
//
// Arming a PROBLEM against a corpus that is 65% drifted would red every unrelated
// PR on day one and the fleet would learn to route around the gate. So this ships
// at NOTICE with a named reconciliation backlog, which is exactly the precedent
// mergedstatus.go set for the same situation. Promotion to PROBLEM is a later
// ruling, once the backlog is reconciled or explicitly grandfathered — and the
// grandfathering has to be a DATE CUTOFF recorded here, not a silent allowlist.
//
// ── WHAT THIS CHECK DOES NOT COVER (no silent caps) ───────────────────────────
//
//  1. IT PROVES WHO COMMITTED, NEVER WHAT WAS RUN. An accepted actor can commit an
//     Evidence section full of fiction. Execution is verifyrun.go's question; the
//     two are complements and neither subsumes the other.
//  2. IT IS DEAD IN CI TODAY. `--lint` under GitHub Actions loads the roster from
//     the environment, and .github/workflows/tools.yml sets no ASSAY_ variables, so
//     every CI run reports could-not-check. The check is live only where the roster
//     is — the desk's local pre-push lint. Supplying the roster to CI is a human
//     act (Actions variables) and is named in the hand-back, not worked around.
//  3. BLAME IS ABOUT CURRENT LINES. An Evidence section the verifier wrote and the
//     implementer later rewrote END TO END flips to flagged — correct. One the
//     implementer partially edited stays backed on the lines it did not touch —
//     deliberate: an editorial pass (a name scrub, a link fix) must not invalidate
//     a real verification. Measured cost of the alternative: attributing the
//     section to its LAST-TOUCHING COMMIT instead of blaming it makes a single
//     repo-wide scrub commit re-attribute 93 of the 133 rows that measurement covered to the
//     scrubber, which is
//     noise, not signal.
//  4. IT READS `verified`/`done` ROWS ONLY, and only where a `schema: brief-v1`
//     brief file exists with an exact `## Evidence` heading. Legacy briefs, rows
//     with no brief file, and the `Reviewed` column are all out of scope — the
//     review gate is a separate mechanism with its own actor.
//  5. UNCOMMITTED EVIDENCE IS NOT BACKED, on purpose. Blame runs against the
//     WORKING TREE, so lines not yet committed are owned by nobody and cannot
//     satisfy the check. A row cannot be greened by editing a file.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// noreplyEmailRe matches GitHub's noreply commit address,
// `<numeric-id>+<login>@users.noreply.github.com`. The numeric id is the whole
// point of parsing it — see the trusted-signal note in the file header.
var noreplyEmailRe = regexp.MustCompile(`^(\d+)\+([^@]+)@users\.noreply\.github\.com$`)

// githubIdentityFromEmail resolves a commit author email to the GitHub identity it
// pins. ok is false for any address that is not the noreply form: a plain address
// carries no GitHub identity at all, so it can never satisfy the check.
//
// The `[bot]` suffix is stripped from the login so a bot address compares against
// the roster's bare App slug, which is the form ASSAY_TRUSTED_BOT_SLUGS stores.
func githubIdentityFromEmail(email string) (login string, id int64, ok bool) {
	m := noreplyEmailRe.FindStringSubmatch(strings.TrimSpace(email))
	if m == nil {
		return "", 0, false
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n <= 0 {
		return "", 0, false
	}
	return strings.TrimSuffix(m[2], "[bot]"), n, true
}

// actorRef is one accepted identity: a login, and the permanent numeric id when
// the roster pinned one. ID == 0 means UNPINNED — see matches.
type actorRef struct {
	Login string
	ID    int64
}

// matches reports whether a commit identity is this actor.
//
// When the ref is id-pinned, the ID IS THE COMPARISON and the login is ignored:
// that is what makes a login re-registered by somebody else fail to match. Only an
// UNPINNED ref falls back to comparing logins, which is the weaker key the policy
// summary states in its output.
func (a actorRef) matches(login string, id int64) bool {
	if a.ID != 0 {
		return id == a.ID
	}
	return a.Login != "" && strings.EqualFold(a.Login, login)
}

// evidenceActorPolicy is the accepted-actor set, derived from the roster.
//
// Unavailable is the could-not-check state: non-empty means the policy could not
// be established and NO row may be judged against it.
type evidenceActorPolicy struct {
	Verifier actorRef
	// VerifierForge is the forge the accepted verifier lives on (forge-neutral/07).
	// It selects which commit-address form classify matches against: the GitHub
	// noreply regex, or the GitLab service-account noreply shape. The zero value
	// (forgeUnknown) is treated as github by classify's dispatch, but a verifier
	// whose roster entry names a forge this build does not understand never reaches
	// classify at all — evidenceActorPolicyFromRoster returns Unavailable for it, so
	// an unrecognised forge is could-not-check, never a pass.
	VerifierForge forgeKind
	// VerifierDisplayName is the bound GitLab verifier's DISPLAY name, from the roster's
	// ASSAY_GITLAB_DISPLAY_NAMES map (#1477). It is the OFFLINE fallback: a GitLab commit
	// carries the account's display name in author_name while the roster binds the account by
	// USERNAME, so on `--lint` (offline, network-free) the gate compares the commit's author
	// name against this declared display name when it does not already match the username. It
	// is set ONLY for a GitLab verifier and ONLY when the roster declares one; empty otherwise,
	// in which case the display-name path is simply not available (the ONLINE resolution, which
	// deskevidence performs via the typed forge, is the preferred path). Never consulted for a
	// GitHub verifier — a GitHub display name is free text the header already refuses to trust.
	VerifierDisplayName string
	Humans              []actorRef
	Unavailable         string
}

// idPinned reports whether acceptance of the verifier is keyed on the PERMANENT
// numeric id rather than only on the login. It is true only for a GitHub verifier
// carrying a numeric id: a GitLab verifier is matched by username + service-account
// address SHAPE, because the numeric user id that would pin it is not present in the
// commit metadata (see the file header on the GitLab address), so GitLab is always
// the weaker LOGIN-ONLY form and idPinned reports false for it (Verifier.ID is left 0
// for a GitLab verifier).
func (p evidenceActorPolicy) idPinned() bool {
	return p.VerifierForge != forgeGitLab && p.Verifier.ID != 0
}

// matchStrengthNote describes, for the NOTICE, how the accepted verifier is matched
// and why that strength — id-pinned on GitHub, login-only on GitHub without an id, or
// login-only-by-shape on GitLab. The three are not interchangeable: a reader deciding
// whether to promote this check to a hard gate needs to know which one is in force.
func (p evidenceActorPolicy) matchStrengthNote() string {
	switch {
	case p.VerifierForge == forgeGitLab:
		return "LOGIN-ONLY by GitLab service-account username + address shape (a GitLab commit " +
			"address carries a per-account suffix, not the roster's numeric user id, so the id " +
			"cannot pin the match — weaker than GitHub's id-pinned form)"
	case p.idPinned():
		return "id-pinned"
	default:
		return fmt.Sprintf("LOGIN-ONLY (the %s verifier entry carries no numeric id, so acceptance "+
			"rests on a re-registerable login)", scanEnvTrustedBotSlugs)
	}
}

// evidenceActorPolicyFromRoster derives the accepted-actor set from the effective
// roster configuration.
//
// It fails closed in three distinguishable ways, each with its own message,
// because "the gate did not run" and "the gate ran and found nothing" have to stay
// separable for whoever reads the NOTICE.
func evidenceActorPolicyFromRoster() evidenceActorPolicy {
	cfg := scanEffectiveConfig()

	if len(cfg.Problems) > 0 {
		return evidenceActorPolicy{Unavailable: fmt.Sprintf(
			"the trust roster (%s) is absent or invalid, so no accepted verifier identity could be "+
				"resolved (%d configuration problem(s), first: %s)",
			scanShownPath(scanConfigHomePath()), len(cfg.Problems), scanProblemText(cfg.Problems[:1], ""))}
	}

	slug := strings.TrimSpace(cfg.RoleBots["verifier"])
	if slug == "" {
		return evidenceActorPolicy{Unavailable: fmt.Sprintf(
			"no verifier role is bound: %s carries no `verifier=<forge>:<slug>[:<id>]` entry in %s. Without a "+
				"declared verifier identity there is nothing to compare an Evidence commit against, and "+
				"reporting every row unbacked would be a verdict about this checker's own ignorance",
			scanEnvTrustedBotSlugs, cfg.Source)}
	}

	// THE THIRD could-not-check reason (forge-neutral/07 task 3): the verifier role is
	// bound, but its entry names a forge this build does not understand. An Evidence
	// commit's author cannot be matched against a forge whose commit-address form is
	// unknown, so no row may be reported backed OR unbacked — that would be a verdict
	// derived from the checker's own ignorance of the forge, the exact false-clean the
	// three-state rule exists to prevent. Never rounds up to a pass.
	verifierForge := forgeGitHub
	if ident, ok := cfg.BotIdents[strings.ToLower(slug)]; ok {
		if ident.Forge == forgeUnknown {
			return evidenceActorPolicy{Unavailable: fmt.Sprintf(
				"the verifier role is bound to slug %q on forge %q, which this build does not understand "+
					"(it recognises github and gitlab). An Evidence commit authored on a forge whose "+
					"commit-address form is unknown cannot be matched to the accepted verifier, so no "+
					"`verified`/`done` row is reported backed or unbacked by this run — an unrecognised "+
					"forge is could-not-check, never a pass",
				slug, ident.ForgeRaw)}
		}
		verifierForge = ident.Forge
	}

	// The flat Bots view carries the numeric id for GitHub entries only; a GitLab
	// verifier is matched login-only by username + address shape (see idPinned), so its
	// actorRef is left id-unpinned regardless of the numeric user id the roster records.
	verifierID := int64(0)
	if verifierForge == forgeGitHub {
		verifierID = cfg.Bots[slug]
	}
	p := evidenceActorPolicy{
		Verifier:      actorRef{Login: slug, ID: verifierID},
		VerifierForge: verifierForge,
	}
	// The OFFLINE display-name fallback (#1477): a GitLab verifier's commit carries the
	// account's DISPLAY name, not the roster username, so on `--lint` (offline) the gate needs
	// a declared display name to compare against. Set it only for a GitLab verifier the roster
	// declares one for; a GitHub verifier's display name stays untrusted free text (file
	// header), so this is left empty there.
	if verifierForge == forgeGitLab {
		if dn := strings.TrimSpace(cfg.GitLabDisplayNames[strings.ToLower(slug)]); dn != "" {
			p.VerifierDisplayName = dn
		}
	}
	for login, id := range cfg.Humans {
		p.Humans = append(p.Humans, actorRef{Login: login, ID: id})
	}
	sort.Slice(p.Humans, func(i, j int) bool { return p.Humans[i].Login < p.Humans[j].Login })
	return p
}

// actorVerdict is what the policy makes of one commit identity.
type actorVerdict int

const (
	// actorRejected — not an accepted identity. The ordinary flagged case.
	actorRejected actorVerdict = iota
	// actorVerifier — the bound verifier App.
	actorVerifier
	// actorHuman — a roster-known human.
	actorHuman
	// actorImpostor — the author claims the verifier identity but the pinned id
	// disagrees, or the display name claims it while the address pins nobody.
	// Rejected exactly like actorRejected; separated because it is a TAMPER
	// SIGNAL rather than a backlog row and is reported on its own line.
	actorImpostor
)

// classify judges one commit author (display name + email) against the policy,
// dispatching on the accepted verifier's forge. A GitLab verifier is matched by the
// GitLab service-account address shape plus the git author username; every other case
// (github, and the zero-value default) takes the GitHub path unchanged. An
// unrecognised forge never reaches here — evidenceActorPolicyFromRoster returns
// Unavailable for it, so no row is judged against a forge this build cannot match.
func (p evidenceActorPolicy) classify(name, email string) (actorVerdict, string) {
	if p.VerifierForge == forgeGitLab {
		return p.classifyGitLab(name, email)
	}
	return p.classifyGitHub(name, email)
}

// classifyGitLab judges a commit author against a GitLab verifier binding. The match
// is LOGIN-ONLY by construction (see the file header and idPinned): the git author
// EMAIL must be a GitLab service-account noreply address (the shape gate — a random
// person's address, or a GitHub noreply address, does not match it), and the git
// author NAME must be the verifier's roster username. The numeric user id is not in the
// commit metadata, so it cannot pin the match — this is the weaker form the brief and
// identity.md record as such. A DIFFERENT GitLab service account (the implementer/
// worker) fails the name test and is rejected, which is the negative control the pilot
// needed: a worker's own Evidence commit reads unbacked. Roster-known humans
// (ASSAY_TRUSTED_LOGINS, GitHub-shaped) are still honoured via the GitHub address form,
// so a human who verified is not spuriously rejected on a GitLab deployment.
func (p evidenceActorPolicy) classifyGitLab(name, email string) (actorVerdict, string) {
	e := strings.ToLower(strings.TrimSpace(email))
	if scanGitlabServiceAccountRe.MatchString(e) {
		trimmedName := strings.TrimSpace(name)
		// ACCEPT 1 — the author name is the roster verifier USERNAME. The original exact
		// match, still honoured: it fires on a deployment whose admin set the service
		// account's display name equal to its username (the local workaround #1477 notes).
		if p.Verifier.Login != "" && strings.EqualFold(trimmedName, p.Verifier.Login) {
			return actorVerifier, fmt.Sprintf(
				"committed by the bound GitLab verifier service account (author name %q matches the roster "+
					"verifier username, commit address %q is the GitLab service-account form) — LOGIN-ONLY "+
					"match: the address carries a per-account suffix, not the roster's numeric user id, so "+
					"the id cannot pin it", name, email)
		}
		// ACCEPT 2 (#1477, offline fallback) — the author name is the bound verifier's declared
		// DISPLAY name. GitLab writes the account's DISPLAY name into author_name, never the
		// username the roster binds, so ACCEPT 1 could never fire on an ordinary deployment and
		// `implemented -> verified` was permanently blocked. The roster's
		// ASSAY_GITLAB_DISPLAY_NAMES declares the display name so the OFFLINE gate has a value
		// to compare against instead of one it cannot derive. Still LOGIN-ONLY — the address
		// pins no numeric id — and this is the same class of trust as ACCEPT 1: a declared
		// value the roster owner set, not something inferred from the commit.
		if p.VerifierDisplayName != "" && strings.EqualFold(trimmedName, p.VerifierDisplayName) {
			return actorVerifier, fmt.Sprintf(
				"committed by the bound GitLab verifier service account (author name %q matches the roster's "+
					"declared display name for verifier username %q; commit address %q is the GitLab "+
					"service-account form) — LOGIN-ONLY match by declared display name: the address carries a "+
					"per-account suffix, not the roster's numeric user id, so the id cannot pin it",
				name, p.Verifier.Login, email)
		}
		// A service-account address whose author name matches neither. NAME the
		// display-name-vs-username gap (#1477 suggestion 3): as written this rejection reads
		// like a wrong-account tamper signal, but the everyday cause is exactly that gap —
		// GitLab put the account's DISPLAY name in author_name while the roster binds the
		// USERNAME. State the remedy so a reader is not sent hunting a tamper that is not there.
		return actorRejected, fmt.Sprintf(
			"committed by GitLab service account with author name %q, which matches neither the roster "+
				"verifier username %q nor a declared display name for it. If this IS the bound verifier "+
				"account, GitLab is writing its DISPLAY name into the commit while the roster binds its "+
				"USERNAME — declare the display name in %s (`%s=<display name>`) so the offline gate accepts "+
				"it, or let the account be resolved online (deskevidence resolves the commit's GitLab account "+
				"to its username via the typed forge). If it is a DIFFERENT account, the row is genuinely "+
				"unbacked.", name, p.Verifier.Login, scanEnvGitLabDisplayNames, p.Verifier.Login)
	}
	// A roster-known GitLab HUMAN backs a row via GitLab's PRIVATE commit noreply address
	// (`<id>-<username>@users.noreply.<host>`, #1477). A human who verified on a GitLab
	// deployment commits under that address, not the GitHub noreply form, so without this arm
	// a GitLab human verifier was rejected exactly as the service account was. The numeric id
	// IS carried in this address, so the match id-pins wherever the roster human entry pinned
	// one — the stronger key, unlike the service-account form.
	if user, id, ok := gitlabHumanIdentityFromEmail(email); ok {
		for _, h := range p.Humans {
			if h.matches(user, id) {
				return actorHuman, fmt.Sprintf("committed by human:%s (GitLab private commit address)", h.Login)
			}
		}
	}
	// A roster-known human on the GitHub noreply form still backs a row (a human whose commits
	// carry the GitHub-shaped address even on a GitLab-verifier deployment).
	if login, id, ok := githubIdentityFromEmail(email); ok {
		for _, h := range p.Humans {
			if h.matches(login, id) {
				return actorHuman, fmt.Sprintf("committed by human:%s", h.Login)
			}
		}
	}
	return actorRejected, fmt.Sprintf(
		"address %q is neither the bound verifier's GitLab service-account form nor a roster-known "+
			"human's commit address (GitLab private `<id>-<username>@users.noreply.<host>` or GitHub "+
			"noreply) — it matches no accepted actor", email)
}

// classifyGitHub judges a commit author against a GitHub verifier binding — the
// original policy, unchanged. reason is a short human-readable clause naming what was
// decided and why.
func (p evidenceActorPolicy) classifyGitHub(name, email string) (actorVerdict, string) {
	login, id, pinned := githubIdentityFromEmail(email)

	if !pinned {
		// No GitHub identity in the address. If the DISPLAY NAME nonetheless
		// claims the verifier, that is the local-spoof shape and is named.
		if p.claimsVerifierByName(name) {
			return actorImpostor, fmt.Sprintf(
				"author name %q claims the verifier identity but the commit address %q is not a GitHub "+
					"noreply address, so it pins no account — a display name is free text",
				name, email)
		}
		return actorRejected, fmt.Sprintf("address %q pins no GitHub account", email)
	}

	if p.Verifier.matches(login, id) {
		if p.idPinned() {
			return actorVerifier, fmt.Sprintf("committed by the bound verifier App (id %d)", id)
		}
		return actorVerifier, fmt.Sprintf(
			"committed by login %q, which matches the bound verifier slug — LOGIN-ONLY match, because "+
				"the %s entry for the verifier role carries no numeric id", login, scanEnvTrustedBotSlugs)
	}

	// Right login, wrong id: the pinned identity is what refuses this.
	if p.idPinned() && strings.EqualFold(login, p.Verifier.Login) {
		return actorImpostor, fmt.Sprintf(
			"address %q carries the verifier login but GitHub id %d, and the roster pins the verifier "+
				"role to id %d — a login that does not resolve to the pinned account is not that account",
			email, id, p.Verifier.ID)
	}

	for _, h := range p.Humans {
		if h.matches(login, id) {
			return actorHuman, fmt.Sprintf("committed by human:%s", h.Login)
		}
	}

	return actorRejected, fmt.Sprintf("committed by %s (id %d), which the roster does not accept as a verifier", login, id)
}

// claimsVerifierByName reports whether a display name reads as the verifier App.
// Used ONLY to name an impostor, never to accept one.
func (p evidenceActorPolicy) claimsVerifierByName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	slug := strings.ToLower(p.Verifier.Login)
	return slug != "" && (n == slug || n == slug+"[bot]" || n == "app/"+slug)
}

// ---------------------------------------------------------------------------
// Reading the Evidence section's line range and its blame
// ---------------------------------------------------------------------------

// evidenceLineRange locates the `## Evidence` section in a RAW brief file and
// returns its body's 1-based inclusive line range.
//
// The heading test is `strings.TrimSpace(line) == "## Evidence"`, character for
// character what extractEvidence uses, so the range this returns is the range of
// the text the rest of statusgen calls Evidence. A decorated heading
// (`## Evidence (notes)`) is not the section, here as there.
//
// ok is false when there is no heading or the section body is empty.
func evidenceLineRange(raw string) (start, end int, ok bool) {
	return sectionLineRange(raw, isEvidenceHeading)
}

// isEvidenceHeading is the `## Evidence` heading test — exact after trimming,
// so a decorated `## Evidence (notes)` or a `### Evidence` subsection is not
// the section.
func isEvidenceHeading(trimmed string) bool {
	return trimmed == "## Evidence"
}

// sectionLineRange is the line-range parser behind evidenceLineRange, with the
// heading test passed in: the FIRST line whose trimmed text satisfies isHeading
// opens the section, and the next `## ` heading (or EOF) closes it. It returns
// the body's 1-based inclusive line range, heading excluded; ok is false when no
// line matches or the body is empty. The record-section exemption in the
// backticked-path check (recordsection.go) reuses this parser rather than
// carrying a second section detector.
func sectionLineRange(raw string, isHeading func(trimmed string) bool) (start, end int, ok bool) {
	// A terminal newline ends the last physical line; Split's extra empty
	// element is not a line Git can blame. Remove exactly that delimiter,
	// retaining real trailing blank lines and unterminated final content.
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	head := -1
	for i, l := range lines {
		if isHeading(strings.TrimSpace(l)) {
			head = i
			break
		}
	}
	if head < 0 {
		return 0, 0, false
	}
	last := len(lines) - 1
	for i := head + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "## ") {
			last = i - 1
			break
		}
	}
	if last <= head {
		return 0, 0, false
	}
	return head + 2, last + 1, true // 1-based, body only (heading excluded)
}

// blameAuthor is one distinct (name, email) pair owning at least one blamed line.
type blameAuthor struct {
	Name  string
	Email string
}

// blamePorcelainAuthors parses `git blame --line-porcelain` output into the set of
// distinct authors owning the CONTENT-BEARING lines of the blamed range.
//
// CONTENT-BEARING IS THE WHOLE POINT, and it is a fail-open this check had before
// the positive control caught it: a blank line inside an Evidence section is
// structure, not evidence, and it survives an edit that replaces every real row.
// Attributing it made a section whose entire table had been rewritten by the
// implementer still read as verifier-backed, on the strength of one unchanged
// empty line. Boilerplate inside HTML comments is excluded for the same reason —
// the brief template ships the Evidence contract comment, so whoever created the
// file owns it, and owning a template line is not having verified anything.
//
// This is why the parse is --line-porcelain rather than --porcelain: the cheaper
// form emits author fields once per distinct commit with no way to tell which
// LINES they cover, so it cannot answer "who owns the non-blank ones".
//
// sawBoundary reports whether any CONTENT-BEARING line is owned by a git-blame
// BOUNDARY commit — the marker git emits for a commit whose parents blame could not
// walk to. In a shallow/grafted clone that is the graft point, and a content line
// pinned to it means the real backing commit is unreachable behind the graft, not
// absent. The caller pairs this with `--is-shallow-repository` so it fires only on
// graft-induced unreachability, never on a genuine root commit in a full clone.
// --line-porcelain repeats the `boundary` header for every line of the boundary
// commit (verified against a real shallow clone), so it is read per line-group.
//
// It takes records that already went through blameRawLines: the author fields
// blame prints are not the commit's own (see blameRawLines).
func blamePorcelainAuthors(lines []blameLine) (authors []blameAuthor, sawBoundary bool) {
	seen := map[string]bool{}
	inComment := false
	for _, bl := range lines {
		var bearing bool
		bearing, inComment = blameLineBearsContent(bl.Content, inComment)
		if !bearing {
			continue
		}
		if bl.Boundary {
			sawBoundary = true
		}
		key := bl.Author.Name + "\x00" + bl.Author.Email
		if !seen[key] {
			seen[key] = true
			authors = append(authors, bl.Author)
		}
	}
	return authors, sawBoundary
}

// blameLine is one blamed line of `git blame --line-porcelain` output: its
// author, its content (the text after the leading TAB, trimmed), whether the
// owning commit carried the `boundary` header, and that commit's id (empty when
// the record's header line did not name one).
type blameLine struct {
	Author   blameAuthor
	Content  string
	Boundary bool
	Commit   string
}

// blameHeaderRe is the first line of a --line-porcelain record:
// `<commit> <orig-line> <final-line>[ <group-size>]`.
var blameHeaderRe = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64}) [0-9]+ [0-9]+( [0-9]+)?$`)

// blamePorcelainLines parses `git blame --line-porcelain` output into ONE
// record per blamed line, in output order, with no filtering. A line whose
// group carried no author header comes back with an empty Author — never with
// the previous line's. It is the unfiltered layer under blamePorcelainAuthors:
// a caller that must account for EVERY line it asked about (the verify flip's
// provenance check) counts these records against the lines it requested,
// rather than inferring coverage from a content-filtered author set.
func blamePorcelainLines(out string) []blameLine {
	var lines []blameLine
	var cur blameLine
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "author "):
			cur.Author.Name = strings.TrimSpace(strings.TrimPrefix(line, "author "))
		case strings.HasPrefix(line, "author-mail "):
			cur.Author.Email = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "author-mail ")), "<>")
		case line == "boundary":
			cur.Boundary = true
		case blameHeaderRe.MatchString(line):
			cur.Commit = line[:strings.IndexByte(line, ' ')]
		case strings.HasPrefix(line, "\t"):
			// The blamed line's own content, verbatim after the leading TAB.
			cur.Content = strings.TrimSpace(line[1:])
			lines = append(lines, cur)
			cur = blameLine{}
		}
	}
	return lines
}

// blameLineBearsContent reports whether a line carries any non-space text
// OUTSIDE HTML comments, given whether a comment is already open when the
// line starts, and returns whether one is still open when it ends. A line
// that only opens, continues or closes a comment carries no evidence; text
// before an opening marker or after a closing one does.
//
// The answer ACCUMULATES across the whole line: once any portion outside a
// comment is content, a later comment on the same line never takes it back.
// (The earlier inline form reset the verdict at each `<!--` preceded by
// blanks, so `text <!-- a --> <!-- b -->` read as non-bearing and its author
// dropped out of the set — the flip-verdict-provenance gap on assay#2095.)
func blameLineBearsContent(content string, inComment bool) (bearing, stillInComment bool) {
	for rest := content; ; {
		if inComment {
			_, after, found := strings.Cut(rest, "-->")
			if !found {
				return bearing, true
			}
			inComment = false
			rest = after
			continue
		}
		before, after, found := strings.Cut(rest, "<!--")
		if strings.TrimSpace(before) != "" {
			bearing = true
		}
		if !found {
			return bearing, false
		}
		inComment = true
		rest = after
	}
}

// blameEvidenceAuthors blames one Evidence line range and returns its authors.
//
// It deliberately blames the WORKING TREE (no revision argument): the line range
// was computed from the file on disk, so blaming a revision instead would apply
// on-disk line numbers to a different version of the file, and uncommitted lines
// would be attributed to whoever last touched that region rather than to nobody.
// Uncommitted lines come back owned by git's `not.committed.yet` address, which
// pins no GitHub account and therefore cannot back a row.
//
// A line whose commit carries an ambiguous author header (see rawCommitAuthor)
// is read as the fixed ambiguousAuthor identity, which backs nothing, rather
// than failing the whole range: this is the lint's lower layer, and an
// unreadable header must never turn a row's PROBLEM into a could-not-check
// NOTICE. The verb keeps could-not-check (exit 2), where it fails closed.
func blameEvidenceAuthors(root, rel string, start, end int) (authors []blameAuthor, sawBoundary bool, err error) {
	cmd := historyGit(root, "blame", "--line-porcelain",
		"-L", fmt.Sprintf("%d,%d", start, end), "--", rel)
	out, cerr := cmd.Output()
	if cerr != nil {
		return nil, false, fmt.Errorf("git blame -L %d,%d %s: %w", start, end, rel, cerr)
	}
	lines, rerr := blameRawLines(root, string(out), true)
	if rerr != nil {
		return nil, false, fmt.Errorf("git blame -L %d,%d %s: %w", start, end, rel, rerr)
	}
	authors, sawBoundary = blamePorcelainAuthors(lines)
	return authors, sawBoundary, nil
}

// blameRawLines parses `git blame --line-porcelain` output (blamePorcelainLines)
// and replaces every record's author with the author recorded in that line's
// COMMIT OBJECT. It is the only way blame output may become an identity.
//
// Why: the author fields blame prints are not the commit's. Blame rewrites them
// through the repository's identity-mapping configuration, which any commit to
// the repository can change, and it has no switch to turn that off. Judged
// as printed, a line committed by one identity can read as another's while
// every commit object stays truthful. The commit object's own author header is
// what the commit says, and only that is judged.
//
// A record whose commit is the all-zero id (not committed yet) gets git's fixed
// not-committed-yet identity whatever blame printed, so it can never read as an
// accepted actor. A record naming no commit keeps an empty author, which every
// caller treats as could-not-check. A commit that cannot be read is an error.
//
// A commit whose author header is ambiguous is an error too (the verb's
// could-not-check, exit 2), unless ambiguousAsUnbacked is set: then its lines
// read as ambiguousAuthor, an identity no roster entry matches, so the
// Evidence-actor lint can only reject them, never skip the row.
func blameRawLines(dir, out string, ambiguousAsUnbacked bool) ([]blameLine, error) {
	lines := blamePorcelainLines(out)
	for i := range lines {
		c := lines[i].Commit
		switch {
		case c == "":
			lines[i].Author = blameAuthor{}
		case strings.Trim(c, "0") == "":
			lines[i].Author = blameAuthor{Name: "Not Committed Yet", Email: "not.committed.yet"}
		default:
			a, err := rawCommitAuthor(dir, c)
			var amb *ambiguousAuthorError
			switch {
			case err == nil:
			case ambiguousAsUnbacked && errors.As(err, &amb):
				a = ambiguousAuthor
			default:
				return nil, err
			}
			lines[i].Author = a
		}
	}
	return lines, nil
}

// ambiguousAuthor is the identity a line reads as when its commit's author
// header is ambiguous and the caller asked for a verdict, not a refusal. It
// pins no account, so classify can never accept it.
var ambiguousAuthor = blameAuthor{Name: "Ambiguous Author Header", Email: "ambiguous.author.header"}

// ambiguousAuthorError is a commit author header another reader could see
// differently (or that cannot be read as an author at all).
type ambiguousAuthorError struct{ msg string }

func (e *ambiguousAuthorError) Error() string { return e.msg }

func ambiguousAuthorf(format string, args ...any) error {
	return &ambiguousAuthorError{msg: fmt.Sprintf(format, args...)}
}

// rawCommitAuthors caches rawCommitAuthor by commit id. A commit id names its
// content, so one id has one author header in any repository.
var rawCommitAuthors sync.Map

// rawCommitAuthor returns the author name and address written in commit c's
// object header (`author <name> <<email>> <time> <tz>`), read with
// `git cat-file commit` (historyGit: no replacement object, no graft), which
// applies no identity mapping.
//
// The header must be UNAMBIGUOUS, or the read is an error (could-not-check,
// never a verdict): another reader of the same commit — `git log`'s %an/%ae,
// which the publish-identity gate uses — must not be able to see a different
// identity. git log re-encodes a header from the commit's declared `encoding`
// and splits at the first `<` and `>` without trimming, while this reader
// takes the bytes as stored, so it refuses: an `encoding` header other than
// UTF-8; more than one `author` header; a header that is not exactly
// `author <name> <<email>> <digits> <+|-><4 digits>`; a name or address with
// surrounding whitespace, an address with any whitespace, or either holding a
// `<`, a `>`, a control character or invalid UTF-8.
func rawCommitAuthor(dir, c string) (blameAuthor, error) {
	if a, ok := rawCommitAuthors.Load(c); ok {
		return a.(blameAuthor), nil
	}
	read := gitCoreFor(dir)
	var out []byte
	err := read.err
	if err == nil {
		if read.native != "" {
			out, err = historyGit(dir, "cat-file", "commit", c).Output()
		} else {
			out, err = read.repo.RawCommit(c)
		}
	}
	if err != nil {
		return blameAuthor{}, fmt.Errorf("git cat-file commit %.12s: %v", c, err)
	}
	a, err := parseRawAuthor(string(out))
	if err != nil {
		return blameAuthor{}, fmt.Errorf("commit %.12s: %w", c, err)
	}
	rawCommitAuthors.Store(c, a)
	return a, nil
}

// rawAuthorLineRe is the one author header shape parseRawAuthor accepts: a
// name and an address with no surrounding whitespace, separated by exactly
// one space, then the timestamp and zone.
var rawAuthorLineRe = regexp.MustCompile(`^author ([^\s<>](?:[^<>]*[^\s<>])?) <([^\s<>]+)> [0-9]+ [+-][0-9]{4}$`)

// parseRawAuthor reads the author from a raw commit object (see
// rawCommitAuthor for what makes a header ambiguous).
func parseRawAuthor(obj string) (blameAuthor, error) {
	head, _, _ := strings.Cut(obj, "\n\n")
	var authors []string
	for _, line := range strings.Split(head, "\n") {
		if rest, ok := strings.CutPrefix(line, "encoding "); ok {
			if e := strings.ToLower(strings.TrimSpace(rest)); e != "utf-8" && e != "utf8" {
				return blameAuthor{}, ambiguousAuthorf("ambiguous author: the commit declares encoding %q, which other readers re-encode", rest)
			}
		}
		if strings.HasPrefix(line, "author ") {
			authors = append(authors, line)
		}
	}
	switch len(authors) {
	case 0:
		return blameAuthor{}, ambiguousAuthorf("no author header")
	case 1:
	default:
		return blameAuthor{}, ambiguousAuthorf("ambiguous author: %d author headers", len(authors))
	}
	m := rawAuthorLineRe.FindStringSubmatch(authors[0])
	if m == nil || !utf8.ValidString(m[1]+m[2]) || strings.IndexFunc(m[1]+m[2], isRawAuthorControl) >= 0 {
		return blameAuthor{}, ambiguousAuthorf("ambiguous or unreadable author header")
	}
	return blameAuthor{Name: m[1], Email: m[2]}, nil
}

// isRawAuthorControl reports a control character, which no identity holds.
func isRawAuthorControl(r rune) bool { return r < 0x20 || r == 0x7f }

// historyGitPrefix is the argument prefix of every provenance git read. The
// reads must be independent of the runner's own checkout: none of this state
// travels with a fetch, but whoever can write the runner's checkout or its
// user-level configuration could otherwise change what the provenance layers
// see. --no-replace-objects reads the object store's own commits, never a
// refs/replace/ substitution (statusgen/coverage.go's precedent), and
// diff.algorithm is pinned to git's default so configuration cannot move a
// line between commits. `-c` outranks every configuration file and the
// environment.
func historyGitPrefix(dir string) []string {
	return []string{"--no-replace-objects", "-c", "diff.algorithm=myers", "-C", dir}
}

// historyRepoEnv are the environment variables that tell git WHICH repository
// (or which object store) to read, overriding the -C directory. A runner (or a
// hook that launched it) that exports one would otherwise redirect every
// provenance read to a decoy repository.
var historyRepoEnv = []string{
	"GIT_DIR",
	"GIT_WORK_TREE",
	"GIT_COMMON_DIR",
	"GIT_INDEX_FILE",
	"GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES",
}

// historyGitEnv also points git at an empty graft file, so a runner-local
// .git/info/grafts cannot rewrite a commit's parents, and removes the
// repository-locating variables (historyRepoEnv) so the -C directory alone
// names the repository.
func historyGitEnv(cmd *exec.Cmd) *exec.Cmd {
	cmd.Env = append(historyCleanEnv(os.Environ()), "GIT_GRAFT_FILE="+os.DevNull)
	return cmd
}

// historyCleanEnv returns env without any historyRepoEnv entry.
func historyCleanEnv(env []string) []string {
	out := make([]string, 0, len(env))
next:
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		for _, drop := range historyRepoEnv {
			if k == drop {
				continue next
			}
		}
		out = append(out, kv)
	}
	return out
}

// historyGit is the git command for a provenance read in dir (see
// historyGitPrefix). A blame also gets --no-ignore-revs-file: a configured
// blame.ignoreRevsFile (at any level) makes blame skip the listed commits and
// hand their lines to an earlier commit's author, and an empty `-c` value does
// not clear it. TestHistoryGitIsolated fails on a provenance read that
// bypasses this.
func historyGit(dir string, args ...string) *exec.Cmd {
	if len(args) > 0 && args[0] == "blame" {
		args = append([]string{"blame", "--no-ignore-revs-file"}, args[1:]...)
	}
	return historyGitEnv(exec.Command("git", append(historyGitPrefix(dir), args...)...))
}

// isShallowRepository reports whether the object DB behind root is shallow or
// grafted (a `.git/shallow` graft). A shallow fetch anywhere — including a
// `--depth` fetch in a linked worktree of a shared checkout — shallows the whole
// object DB, so `git rev-parse --is-shallow-repository` (which reads the object
// store's shallow state and therefore covers worktrees whose `.git` is a file) is
// the authoritative signal. An error resolving it is treated as NOT shallow: the
// shallow-aware path only ever RELAXES a reject to could-not-check, so failing that
// signal closed keeps the ordinary tamper detection fully armed.
func isShallowRepository(root string) bool {
	out, err := gitShallowOutput(root)
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// ---------------------------------------------------------------------------
// The check
// ---------------------------------------------------------------------------

// evidenceActorRow is one judged row.
type evidenceActorRow struct {
	ID       string // "<stream>/<NN>"
	Status   string // verified | done
	Verified string // the README Verified cell, for the message
	Verdict  actorVerdict
	Reason   string
	Err      error // non-nil => could-not-check for this row
	// GraftHidden => could-not-check because the clone is shallow/grafted and blame
	// for this row bottomed out at the graft boundary, so the backing commit is
	// unreachable rather than absent. Never rendered as unbacked.
	GraftHidden bool
}

// evidenceActorBlameLimit bounds how many blames run at once. `git blame` is
// process-per-file and the corpus is ~130 rows; serial it measures ~2.2s, which
// would roughly double --lint's wall time. Bounded concurrency keeps it well
// inside the noise while staying deterministic (results are indexed, then sorted).
const evidenceActorBlameLimit = 8

// evidenceActorJudge is the testable core: given the policy and the already-read
// rows, it produces one verdict each. Blame is injected so tests can drive it
// without a git repo — but the shipped positive control uses a REAL repo, because
// a check whose only proof of failure runs against a stub has not been shown to
// read git correctly.
func evidenceActorJudge(p evidenceActorPolicy, shallow bool, rows []evidenceActorRow,
	blame func(row int) ([]blameAuthor, bool, error)) []evidenceActorRow {

	out := make([]evidenceActorRow, len(rows))
	copy(out, rows)

	var wg sync.WaitGroup
	sem := make(chan struct{}, evidenceActorBlameLimit)
	for i := range out {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			authors, sawBoundary, err := blame(i)
			if err != nil {
				out[i].Err = err
				return
			}
			if len(authors) == 0 {
				out[i].Err = fmt.Errorf("the Evidence section has no content-bearing lines " +
					"(blank lines and HTML-comment boilerplate only), so there is no authored " +
					"evidence to attribute — checkBriefFiles reports that emptiness as a PROBLEM")
				return
			}
			// An ACCEPT anywhere in the section wins; otherwise the sharpest
			// rejection is reported, impostor outranking a plain reject.
			best, bestReason := actorRejected, ""
			for _, a := range authors {
				v, reason := p.classify(a.Name, a.Email)
				if v == actorVerifier || v == actorHuman {
					best, bestReason = v, reason
					break
				}
				if bestReason == "" || (v == actorImpostor && best != actorImpostor) {
					best, bestReason = v, reason
				}
			}
			out[i].Verdict, out[i].Reason = best, bestReason

			// SHALLOW/GRAFTED could-not-check. A plain reject in a shallow clone
			// whose blame bottomed out at the graft boundary is NOT proof of
			// self-attestation: the accepted actor's backing commit may be
			// unreachable behind the graft. Convert it to could-not-check so the
			// sensor never fails toward "unbacked" on a blind spot. Only actorRejected
			// is relaxed — an impostor is a signal from a PRESENT commit and stays a
			// tamper finding, and clean/human verdicts are already established.
			if shallow && sawBoundary && best == actorRejected {
				out[i].GraftHidden = true
				out[i].Reason = "blame bottomed out at the shallow/grafted boundary commit, so the " +
					"backing commit is unreachable (behind the `.git/shallow` graft) rather than " +
					"absent — authorship cannot be established (could-not-check, not unbacked)"
			}
		}(i)
	}
	wg.Wait()
	return out
}

// evidenceActorNotices is the --lint entry point used by callers (and tests)
// that only need the NOTICE half of evidenceActorGate. It is a thin wrapper —
// see evidenceActorGate's header for why the check now splits into a PROBLEM
// half (post-base closures) and a NOTICE half (the grandfathered backlog).
func evidenceActorNotices(root string, streams []*Stream) []string {
	_, notices := evidenceActorGate(root, streams)
	return notices
}

// evidenceActorGate is the --lint entry point (verify-integrity/04, item 2).
//
// Promotion from NOTICE-only. The check below this comment used to report
// every self-attesting row (an implementer's own identity behind its
// Evidence section) as a NOTICE, unconditionally — see the file header's
// severity note, written when 92 of 141 rows were measured unbacked at
// adoption and a hard gate against that backlog would have redded every
// unrelated PR. That backlog is still real and still gets the NOTICE below,
// unchanged. But a row this branch is CLOSING NOW (a `verified`/`done`
// transition that did not exist at merge-base(HEAD, origin/main)) is not
// backlog — it is a fresh self-attestation the gate can still stop, so it is
// now a PROBLEM naming the actual (rejected) committer identity, exactly the
// merge-base-scoped promotion shape unrunGateChecks (unrun.go) and
// witnessGate (witnessgate.go) already use for the same reason: new closures
// are gated, the standing backlog is grandfathered to a NOTICE so it stays
// visible without reddening main. `closedAtBase` is the one shared helper for
// "did this branch make this closure" — see its own header for why ok=false
// (the base could not be resolved) must grandfather rather than guess.
func evidenceActorGate(root string, streams []*Stream) (problems, notices []string) {
	p := evidenceActorPolicyFromRoster()
	if p.Unavailable != "" {
		return nil, []string{fmt.Sprintf(
			"could-not-check: Evidence-actor (desk-apps/07, F-verify-self-attest) did not run — %s. "+
				"No `verified`/`done` row is reported clean or unbacked by this run.", p.Unavailable)}
	}

	type pending struct {
		row        evidenceActorRow
		rel        string
		start, end int
	}
	var work []pending
	var skipped []string

	for _, s := range streams {
		for _, path := range briefFilePaths(s) {
			_, num, okName := expectedBriefID(path)
			if !okName {
				continue
			}
			var row *Brief
			for i := range s.Briefs {
				if s.Briefs[i].Num == num {
					row = &s.Briefs[i]
					break
				}
			}
			if row == nil || (row.Status != "verified" && row.Status != "done") {
				continue
			}
			id := s.Name + "/" + num

			raw, err := os.ReadFile(path)
			if err != nil {
				skipped = append(skipped, fmt.Sprintf("%s (unreadable: %v)", id, err))
				continue
			}
			// brief-v1 opt-in, the same schema gate every other brief-file check uses.
			if _, ok, perr := parseBriefFile(path); perr != nil || !ok {
				continue
			}
			start, end, ok := evidenceLineRange(string(raw))
			if !ok {
				// checkBriefFiles already makes an empty/absent Evidence section on a
				// verified row a hard PROBLEM; re-reporting it here would double-count
				// somebody else's finding.
				continue
			}
			rel, rerr := filepath.Rel(root, path)
			if rerr != nil {
				skipped = append(skipped, fmt.Sprintf("%s (path not under --root: %v)", id, rerr))
				continue
			}
			work = append(work, pending{
				row:   evidenceActorRow{ID: id, Status: row.Status, Verified: row.Verified},
				rel:   filepath.ToSlash(rel),
				start: start, end: end,
			})
		}
	}

	if len(work) == 0 {
		return nil, nil
	}

	rows := make([]evidenceActorRow, len(work))
	for i := range work {
		rows[i] = work[i].row
	}
	shallow := isShallowRepository(root)
	judged := evidenceActorJudge(p, shallow, rows, func(i int) ([]blameAuthor, bool, error) {
		return blameEvidenceAuthors(root, work[i].rel, work[i].start, work[i].end)
	})

	// Merge-base scoping (verify-integrity/04 item 2, same helper unrunGateChecks
	// and witnessGate use): a rejected row already `verified`/`done` at
	// merge-base(HEAD, origin/main) is backlog and keeps its NOTICE below; a
	// rejected row that is a NEW closure on this branch is promoted to a PROBLEM.
	// !baseOK (the base could not be resolved — e.g. no git, or a checkout with
	// no origin/main to diff against) cannot tell new from backlog, so it
	// grandfathers everything to the NOTICE path, same as unrunGateChecks, and
	// says so once below rather than silently promoting nothing.
	grandfathered, baseOK := closedAtBase(root, streams)

	var flagged, newClosures, impostors, newImpostors, unreadable, graftHidden []string
	clean := 0
	for _, r := range judged {
		switch {
		case r.GraftHidden:
			graftHidden = append(graftHidden, r.ID)
		case r.Err != nil:
			unreadable = append(unreadable, fmt.Sprintf("%s (%v)", r.ID, r.Err))
		case r.Verdict == actorVerifier || r.Verdict == actorHuman:
			clean++
		case r.Verdict == actorImpostor:
			// The tamper/spoof class is strictly more adversarial than a plain
			// unbacked row, so it gets the SAME new-vs-backlog scoping and the
			// stronger disposition: a NEW-closure impostor is a build-blocking
			// PROBLEM (never let a freshly-dressed verifier identity land as a
			// mere NOTICE), while a backlog impostor keeps the NOTICE below, same
			// grandfathering as the default case.
			if baseOK && !grandfathered[r.ID] {
				newImpostors = append(newImpostors, fmt.Sprintf(
					"%s: Evidence commit carries a TAMPER signal — the committer identity is dressed as the "+
						"verifier but backs no accepted verifier actor (%s). This is a NEW closure (not "+
						"present as verified/done at merge-base(HEAD, origin/main)), so it is a PROBLEM, not "+
						"backlog (verify-integrity/04): a human must read the commit (row is %q, Verified cell "+
						"%q), and the row clears only by re-verification whose Evidence the verifier App commits",
					r.ID, r.Reason, r.Status, r.Verified))
			} else {
				// The per-row line carries the cell it contradicts: this class needs a
				// human to read one commit, and the Verified cell is what they are
				// deciding whether to keep believing.
				impostors = append(impostors, fmt.Sprintf("%s (row is %q, Verified cell %q) — %s",
					r.ID, r.Status, r.Verified, r.Reason))
			}
		default:
			if baseOK && !grandfathered[r.ID] {
				newClosures = append(newClosures, fmt.Sprintf(
					"%s: %s Evidence section is not backed by the roster's verifier role — %s. This is a "+
						"NEW closure (not present as verified/done at merge-base(HEAD, origin/main)), so "+
						"it is a PROBLEM, not backlog (verify-integrity/04): re-run the table and land the "+
						"Evidence commit as the verifier App, or route to a named non-implementer runner",
					r.ID, r.Status, r.Reason))
			} else {
				flagged = append(flagged, r.ID)
			}
		}
	}
	sort.Strings(flagged)
	sort.Strings(newClosures)
	sort.Strings(newImpostors)
	sort.Strings(impostors)
	sort.Strings(unreadable)
	sort.Strings(graftHidden)
	problems = append(problems, newImpostors...)
	problems = append(problems, newClosures...)

	// The tamper signals first — one line each. These are not backlog.
	for _, im := range impostors {
		notices = append(notices, fmt.Sprintf(
			"Evidence-actor UNRESOLVED-IDENTITY: %s. This is a different class from an unbacked row and "+
				"needs a human to read the commit, because it has two readings and they prescribe "+
				"opposite actions: a MISCONFIGURED committer (the App's numeric App-id used in the "+
				"noreply address where the bot's USER id belongs — the same defect that leaves "+
				"`.author.login` null on GitHub), or an identity deliberately dressed as the verifier. "+
				"Neither backs the `verified` cell, and the check does not guess which it is "+
				"(desk-apps/07).", im))
	}

	if len(flagged) > 0 {
		pin := p.matchStrengthNote()
		notices = append(notices, fmt.Sprintf(
			"Evidence-actor: %d of %d judged `verified`/`done` rows carry an Evidence section that no "+
				"accepted verifier actor committed — the `verified` claim rests on text the implementing "+
				"identity wrote about itself (F-verify-self-attest). %d row(s) are backed. Matching is %s. "+
				"NOTICE this phase, not a PROBLEM: the backlog predates the verifier-App Evidence cutover "+
				"(desk-apps/04), and arming a hard gate against it would red every unrelated PR. A row "+
				"clears by re-verification whose Evidence the verifier App commits. Rows: %s",
			len(flagged), clean+len(flagged)+len(impostors)+len(newImpostors)+len(newClosures), clean, pin, strings.Join(flagged, ", ")))
	}
	if !baseOK && len(flagged) > 0 {
		notices = append(notices, "Evidence-actor PROBLEM promotion is running degraded: "+
			"origin/main could not be resolved, so no rejected row can be shown to be a closure THIS "+
			"branch made, and every rejected row above is grandfathered to a NOTICE. If this is CI, "+
			"fetch origin/main before the lint step (verify-integrity/04)")
	}

	if len(graftHidden) > 0 {
		notices = append(notices, fmt.Sprintf(
			"could-not-check: Evidence-actor could not establish authorship for %d `verified`/`done` "+
				"row(s) because this clone is SHALLOW or GRAFTED (`.git/shallow`): `git blame` bottoms out "+
				"at the graft boundary, so the backing commit is unreachable rather than absent. These rows "+
				"are counted neither clean nor unbacked — a tamper sensor must not read a truncated history "+
				"as self-attestation. Restore full history (`git fetch --unshallow`) and re-run to judge "+
				"them. Rows: %s", len(graftHidden), strings.Join(graftHidden, ", ")))
	}
	if len(unreadable) > 0 {
		notices = append(notices, fmt.Sprintf(
			"could-not-check: Evidence-actor could not read git blame for %d row(s), which are counted "+
				"neither clean nor unbacked — %s", len(unreadable), strings.Join(unreadable, "; ")))
	}
	if len(skipped) > 0 {
		notices = append(notices, fmt.Sprintf(
			"could-not-check: Evidence-actor skipped %d row(s) before blame — %s",
			len(skipped), strings.Join(skipped, "; ")))
	}

	sort.Strings(problems)
	return problems, notices
}

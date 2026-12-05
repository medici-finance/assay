package main

// Roster / authority configuration — statusgen's half.
//
// Common lexical roster normalization and trust judgments are owned by deskcore/trust.
// This adapter retains mode-specific source selection, permissions, echoing and
// configuration fields; shared behavioral vectors exercise both production adapters.
//
// The full rationale — why a repository/organization variable rather than a file
// in the repo, why the write class must not consult the environment, why an
// unset roster is CLOSED, and what the accepted residual is — lives in the
// deskkit copy's package comment and is not restated here. The short form:
//
//   - P1 unset is CLOSED: an absent or empty roster trusts nobody and blesses
//     nobody, loudly.
//   - P2 the source of truth lies OUTSIDE every ref the tools evaluate.
//   - P3 the effective value is echoed every run, in BOTH directions.
//   - P4 numeric-id pinning survives: the format is `login:id`, and the id is
//     MANDATORY for the blessing authority.
//
// statusgen's class is chosen per MODE (scanClassForMode). `--scan-issues` is the
// acting mode: it creates durable desk work items (placeholder files) that reach
// Next-up, where a worker acts on them, so it is WRITE CLASS and consults the
// config-home file ONLY — an ASSAY_* variable exported in the local environment has
// no effect on it, which is the 2026-08-04 split-by-action-class ruling, pinned by
// TestWriteToolsRefuseEnvRoster.
//
// Every OTHER mode (lint / check / record / report) reads the CI transport when the
// process is actually inside a GitHub Actions job. `statusgen --lint` runs in the
// consumer's CI on every PR and there is no config home on a runner, so without
// that route the human-login map was unreadable and the verifier floor failed on
// briefs the PR never touched (correctness review, finding 1).
//
// RESIDUAL — the place the environment does widen, stated rather than taken
// silently. An earlier draft of this comment claimed "an empty map is strictly
// stricter, so the environment cannot widen a decision through them". The first
// clause is true and the conclusion does not follow: an empty map is stricter, but
// a NON-EMPTY one supplied through the environment is strictly wider than no map,
// because ASSAY_HUMAN_LOGIN_MAP is consulted only to ACCEPT and its gate-clearing
// consumers do not consult Configured(). A steered agent running locally as the user
// can export GITHUB_ACTIONS=true alongside ASSAY_HUMAN_LOGIN_MAP and clear:
//
//	authorizedByVerifiedHuman (registers.go)  — an `authorized-by: human:<name>` key
//	                         whose name is unknown today becomes known.
//	corroborateStamps        (corroborate.go) — a `human:<name>` stamp flips from
//	                         MISSING-CORROBORATION to CORROBORATED, flipping
//	                         `--corroborate`'s exit status (1 only when anyMissing).
//
// TWO gates, both map-widened. `--corroborate` is one of them despite an earlier note
// dismissing it as "not a widening one — a mapping only names a login whose APPROVED
// review must then be found on the PR". The residual review measured that false: the
// actor setting the map also chooses which login the name resolves to, so any account
// already carrying an approval-shaped comment on the PR satisfies the barrier —
// including a shared agent account, which is the identity `human:<name>` exists to
// distinguish from a human. `--corroborate` is not `--scan-issues`, so
// scanClassForMode(false) puts it on the same ClassCI transport as the register gate.
//
// The verifierFloorFailure gate (attribution.go) is a THIRD map-widened gate. It
// clears a `human:<name>` token only when the name was EVER a confirmed human — in the
// CURRENT map here (via HumanLogin) OR in the FORMER-humans map (ASSAY_FORMER_HUMAN_LOGIN_MAP,
// via FormerHumanLogin) — and rejects a name confirmed by neither. So a mapped name
// clears the floor where an unmapped, never-confirmed one fails: the current map
// ACCEPT-widens the floor, exactly as it does the two gates above. (An earlier form,
// #104, cleared the floor on login SHAPE alone and so was NOT map-widened; that
// dropped the forgery rejection — a plausible but never-confirmed name cleared — and
// Ian ruled it too permissive. The floor now consults the map again, tightening back
// toward main, carving out only the leaver case via the former map.) The former map is
// consulted ONLY by the floor: the two identity gates above resolve through the
// current map alone, because a departed human cannot approve today.
//
// That is the whole of it, and the boundary is pinned across all three gates by
// TestCIHumanLoginMapResidualBoundary: the map admits no repo, blesses nobody, makes
// nobody a trusted author, and cannot reach any write/flip/dispatch surface, because
// every tool holding those is write-class and refuses the environment unconditionally.
//
// Because those three gates exist to establish that a HUMAN acted, the LOGIN half of
// each entry is validated the same way ASSAY_BLESS_LOGIN is: a value that renders as a
// bot/App/shared-agent account (scanLooksLikeBot) collapses the whole configuration,
// so `human:<name>` can never be pointed at the shared-agent identity the token exists
// to exclude. This is a strict mirror of the bless rule, not a full identity check —
// a real, non-bot-shaped account that is not a verified human still parses clean,
// exactly as the bless authority does; that residual is inherent to naming an account
// by login and is the reason the id-pinning and corroboration gates exist downstream.
//
// Closing the residual is NOT a matter of narrowing the check: requiring Configured()
// here would re-break the CI case above wherever the adopter sets only this one
// variable, which is the state a single-variable adopter is in today. It is an
// ops question (repo- vs org-level variables), not a
// code question this file can settle.

import (
	trustcore "github.com/medici-finance/assay/deskcore/trust"

	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	scanEnvBlessLogin    = "ASSAY_BLESS_LOGIN"
	scanEnvTrustedLogins = "ASSAY_TRUSTED_LOGINS"
	// scanEnvAssertedHumans mirrors deskkit.EnvAssertedHumans: pinned login:id assertions
	// that a -bot / -app login is a human, consumed by the two keys above only.
	scanEnvAssertedHumans  = trustcore.HumanAssertionsKey
	scanEnvTrustedBotSlugs = "ASSAY_TRUSTED_BOT_SLUGS"
	scanEnvAllowedRepos    = "ASSAY_ALLOWED_REPOS"
	scanEnvHumanLoginMap   = "ASSAY_HUMAN_LOGIN_MAP"
	// scanEnvOSUserLoginMap (ASSAY_OS_USER_LOGIN_MAP) is DESK-only: it maps an OS
	// account name to the roster login the desk tools' scan-override audit identity
	// resolves to (deskkit scanoverride.go's OverrideIdentity). statusgen has no
	// override-audit surface and never consumes it — but the two binaries share one
	// roster.env, and an unknown key in the ASSAY_ namespace REFUSES the whole
	// configuration (parseConfig), so it must be RECOGNISED here or a roster
	// configuring the desk audit identity would collapse every statusgen trust
	// decision. Recognised and otherwise ignored. KEEP IN SYNC with
	// deskkit/rosterconfig.go's EnvOSUserLoginMap.
	scanEnvOSUserLoginMap = "ASSAY_OS_USER_LOGIN_MAP"
	// scanEnvFormerHumanLoginMap carries the FORMER-humans map: name:login entries
	// for humans who WERE confirmed at some past point but have since left the
	// roster. Same format and bot-shape validation as ASSAY_HUMAN_LOGIN_MAP. It is
	// consulted ONLY by the verifier floor (FormerHumanLogin / confirmedHumanEver,
	// attribution.go): the floor clears a `human:<name>` token for a human confirmed
	// NOW (ASSAY_HUMAN_LOGIN_MAP) OR HISTORICALLY (this map), and rejects a name
	// confirmed by neither — the leaver carve-out that lets a departed human's
	// historical Verified stamps keep clearing the model-capability floor without
	// admitting a never-confirmed name. It is DELIBERATELY not consulted by the
	// identity gates (--corroborate, the register human-authorisation key): "only
	// confirmed humans can approve" resolves through the CURRENT map alone, because a
	// departed human cannot approve today. UNSET is the stricter direction (no former
	// human recognised). A consumer that drops a human from ASSAY_HUMAN_LOGIN_MAP
	// moves that entry here to preserve the boards that human historically verified.
	scanEnvFormerHumanLoginMap   = "ASSAY_FORMER_HUMAN_LOGIN_MAP"
	scanEnvRiskPathTriggersExtra = "ASSAY_RISK_PATH_TRIGGERS_EXTRA"
	// scanEnvRepoAliases is the boards' DISPLAY grouping override
	// (ASSAY_REPO_ALIASES). It is a DESK-only roster value: statusgen does not
	// group repos and never consumes it — but the desk tools and statusgen share
	// one roster.env, and an unknown key in the ASSAY_ namespace REFUSES the whole
	// configuration (parseConfig). So it must be RECOGNISED here, or a roster.env
	// that configures the boards' grouping would collapse every statusgen trust
	// decision. Recognised and otherwise ignored, exactly like the desk-only keys
	// deskkit recognises for statusgen. KEEP IN SYNC with
	// deskkit/rosterconfig.go's EnvRepoAliases.
	scanEnvRepoAliases = "ASSAY_REPO_ALIASES"
	// scanEnvReleaseRepo (ASSAY_RELEASE_REPO) and scanEnvWriteguardCallout
	// (ASSAY_WRITEGUARD_CALLOUT) are the other two DESK-only roster values
	// (deskrelease's release home, writeguard's dangerous-command callout).
	// statusgen consumes neither, but must RECOGNISE both for the same reason as
	// scanEnvRepoAliases: a shared roster.env carrying them must not collapse
	// statusgen's configuration. KEEP IN SYNC with deskkit/rosterconfig.go's
	// EnvReleaseRepo / EnvWriteguardCallout.
	scanEnvReleaseRepo       = "ASSAY_RELEASE_REPO"
	scanEnvWriteguardCallout = "ASSAY_WRITEGUARD_CALLOUT"
	scanEnvRosterSchema      = "ASSAY_ROSTER_SCHEMA"

	// scanEnvOutboundCallout, scanEnvOutboundCalloutRequired and
	// scanEnvOutboundCalloutTimeout (ASSAY_OUTBOUND_CALLOUT, _REQUIRED, _TIMEOUT) are the
	// DESK-only keys of the outbound-write check's house callout (desktools-v2/11): an
	// absolute executable path, a `public` requirement, and a bound. statusgen consumes none
	// of them but must RECOGNISE all three for the same reason as scanEnvRepoAliases: a shared
	// roster.env carrying them must not collapse statusgen's configuration. KEEP IN SYNC with
	// deskkit/rosterconfig.go's EnvOutboundCallout / EnvOutboundCalloutRequired /
	// EnvOutboundCalloutTimeout.
	scanEnvOutboundCallout         = "ASSAY_OUTBOUND_CALLOUT"
	scanEnvOutboundCalloutRequired = "ASSAY_OUTBOUND_CALLOUT_REQUIRED"
	scanEnvOutboundCalloutTimeout  = "ASSAY_OUTBOUND_CALLOUT_TIMEOUT"

	// scanEnvHomeRepo names the owner/repo whose issues get the bare
	// `issue-<NN>.md` placeholder filename and whose slug the rendered
	// --verify-issues bodies link into (verifyRepoSlug). A single owner/name
	// slug. Statusgen-specific: the repo roster used to be compiled in
	// (verifyRepoSlug / scanRepos), naming ONE organisation; publishing the
	// tools means the home repo is adopter configuration, read at runtime like
	// every other roster value. Unset is CLOSED for its consumers: --verify-issues
	// renders no absolute blob link and --scan-issues gives no repo the bare
	// filename (both harmless, and --scan-issues scans nothing without
	// ASSAY_SCAN_REPOS anyway).
	scanEnvHomeRepo = "ASSAY_HOME_REPO"
	// scanEnvScanRepos names the owner/repo set --scan-issues reads OPEN issues
	// from, comma/space-separated `owner/name`. It is DELIBERATELY a dedicated
	// variable, not ASSAY_ALLOWED_REPOS: the scan SCOPE and the write-authorisation
	// boundary are different sets on purpose — the intake scanner covers repos the
	// desk is the front door for (e.g. site repos) that are not write targets, and
	// deliberately HOLDS OUT a write-boundary repo whose PRs cannot yet be
	// risk-classed (see the scanRepos comment). Reusing ASSAY_ALLOWED_REPOS would
	// silently change the scan scope. Unset is CLOSED: an empty scan set scans
	// nothing rather than falling back to the write boundary.
	scanEnvScanRepos = "ASSAY_SCAN_REPOS"
	// scanEnvAuthorizedAuthors names the rostered AUTHORIZED-AUTHOR set the
	// scan-transcribe lane (transcribescan.go, issue-flow rulings R-7 clause 1)
	// admits placeholder CREATEs from. It is a comma/space-separated set of
	// login:id identities, the id MANDATORY (recycled-login defense — this set
	// gates whether an issue reaches the dispatch board unattended). It is a
	// DEDICATED value, deliberately NOT ASSAY_TRUSTED_LOGINS: the general trusted
	// set carries shared-agent and other identities that must NOT by themselves
	// board external work through the unattended lane, so R-7 boards over a
	// NARROWER, id-pinned human set. Desk App identities are trusted for boarding
	// too, but they come from ASSAY_TRUSTED_BOT_SLUGS (read the way deskroster
	// does), never from this value.
	//
	// SEEDED, never crashing: the effective authorized set is this value UNIONED
	// with the blessing authority (authorizedAuthorSet). An UNSET value therefore
	// degrades to the seeded default — the bless identity alone — rather
	// than to an empty set or a refusal. Widening is a roster EDIT, never an edit
	// to R-7 or any prose list. A bot-shaped entry is refused: App identities
	// belong in ASSAY_TRUSTED_BOT_SLUGS.
	scanEnvAuthorizedAuthors = "ASSAY_AUTHORIZED_AUTHORS"

	// scanEnvChannelDriftTarget (ASSAY_CHANNEL_DRIFT_TARGET) names the
	// repo-relative path to the accepted-channel-drift register the --lint
	// channel-conformance sweep consults (see channelconformance.go's
	// EnvChannelDriftPath). It is a de-housed WITHHELD-stream path: compiling it
	// in would disclose the withheld stream by name in a public copy of
	// statusgen, so the house supplies it at runtime. statusgen CONSUMES it, but
	// through channelconformance's direct os.Getenv read (the reporting-tool env
	// transport), NOT through this scanConfig struct. It must still be RECOGNISED
	// here so a shared roster.env FILE carrying the key for the in-house sweep
	// does not collapse statusgen's whole trust configuration on the
	// unknown-ASSAY_-key refusal — exactly as the desk-only keys above are
	// recognised. KEEP IN SYNC with deskkit/rosterconfig.go's EnvChannelDriftTarget.
	scanEnvChannelDriftTarget = "ASSAY_CHANNEL_DRIFT_TARGET"

	// scanEnvSweepWithheldStreams (ASSAY_SWEEP_WITHHELD_STREAMS) is a DESK-only
	// roster value: the repo-relative stream paths the desk's S2 disclosure
	// sweep routes away from (deskkit/sweepconfig.go). statusgen never consumes
	// it — but the two readers share one roster.env, and #1333's de-housing
	// REQUIRES the house to set this key for the sweep to route, so it WILL be
	// present in the shared roster.env. It must therefore be RECOGNISED here or a
	// roster.env that arms the desk sweep would collapse statusgen's whole trust
	// configuration on the unknown-ASSAY_-key refusal — exactly as the other
	// desk-only keys above are recognised. KEEP IN SYNC with
	// deskkit/rosterconfig.go's EnvSweepWithheldStreams (sweepconfig.go).
	scanEnvSweepWithheldStreams = "ASSAY_SWEEP_WITHHELD_STREAMS"

	// scanEnvStampTrustedLogins (ASSAY_STAMP_TRUSTED_LOGINS) is a DESK-only roster
	// value: the stamp-authority ALLOWANCE the desk's model-floor actor check honours
	// in addition to the bound dispatcher slugs (deskkit/rosterconfig.go's
	// EnvStampTrustedLogins, #336 — trusted human logins whose standing application of
	// a dispatched-* label counts as attestation). statusgen never consumes it — but
	// the two readers share one roster.env, so it must be RECOGNISED here or a
	// roster.env arming the desk allowance would collapse statusgen's whole trust
	// configuration on the unknown-ASSAY_-key refusal (the ASSAY_REPO_FORGES outage
	// class). Recognised, not applied. KEEP IN SYNC with deskkit/rosterconfig.go's
	// EnvStampTrustedLogins and the coupling vector.
	scanEnvStampTrustedLogins = "ASSAY_STAMP_TRUSTED_LOGINS"

	// scanEnvDeterministicGatePatterns (ASSAY_DETERMINISTIC_GATE_PATTERNS) carries
	// additional house-specific deterministic-gate name substrings that the
	// autonomy report MERGES on top of its generic built-in set (autonomy.go's
	// EnvDeterministicGatePatterns / deterministicGatePatterns — a house's own
	// build- or contract-specific gate name). statusgen CONSUMES it, but through autonomy.go's
	// direct os.Getenv read (the reporting-tool env transport), NOT through this
	// scanConfig struct — exactly as ASSAY_CHANNEL_DRIFT_TARGET is consumed. It
	// must still be RECOGNISED here so a shared roster.env FILE carrying the key
	// for the in-house gate classification does not collapse statusgen's whole
	// trust configuration on the unknown-ASSAY_-key refusal — exactly as the
	// desk-only keys above are recognised. KEEP IN SYNC with
	// deskkit/rosterconfig.go's EnvDeterministicGatePatterns.
	scanEnvDeterministicGatePatterns = "ASSAY_DETERMINISTIC_GATE_PATTERNS"

	// The four keys below are DESK-only roster values that statusgen does not
	// consume, recognised here for the one reason every recognised-not-applied key
	// above is: the desk tools and statusgen read the SAME roster.env, and an
	// unrecognised key in the ASSAY_ namespace REFUSES the WHOLE configuration
	// (parseConfig). "Refuses the whole configuration" means every statusgen gate
	// that reads the roster reports it unconfigured and fails closed — so a roster
	// key that only the desk tools need is, until it is recognised here, a
	// fleet-wide outage of statusgen's trust-gated lanes. Recognising is NOT
	// applying: nothing below is read into scanConfig, and adding one here grants
	// statusgen no behaviour at all.
	//
	// They are held identical to deskkit's set by the shared key list in
	// statusgen/testdata/roster_coupling.json (scanKnownRosterKeys +
	// TestRosterKeySchemaCoupling, and deskkit's twin), so this comment is
	// documentation, not the enforcement.

	// scanEnvRepoForges (ASSAY_REPO_FORGES) binds `owner/name` to the forge that
	// serves it, and is consulted by the desk verbs' ForgeFor
	// (deskkit/forgeresolve.go) BEFORE its origin-remote-host fallback. It chooses
	// which minted credential a WRITE is performed as, so the desk tools cannot
	// operate on a repo whose remote host does not name its forge without it —
	// which makes it a key that WILL be present in any shared roster.env the desk
	// verbs are configured from. statusgen performs no forge-bound write and never
	// consumes it. KEEP IN SYNC with deskkit/rosterconfig.go's EnvRepoForges.
	scanEnvRepoForges = "ASSAY_REPO_FORGES"

	// scanEnvRiskCallout (ASSAY_RISK_CALLOUT) is the adopter-supplied
	// RISK-CLASSIFICATION callout: an absolute path to an executable the desk
	// tools exec as `<path> classify` and union with their pattern classifier
	// (deskkit/riskcallout.go). It is only-widens and fail-closed on the DESK
	// side; statusgen classifies no diffs and never consumes it. KEEP IN SYNC
	// with deskkit/rosterconfig.go's EnvRiskCallout.
	scanEnvRiskCallout = "ASSAY_RISK_CALLOUT"

	// scanEnvWithheldIdentifiers (ASSAY_WITHHELD_IDENTIFIERS) carries the
	// identifiers the desk's public-repo self-containment scan
	// (deskkit/selfcontain.go) refuses to let leave the house. The desk CONSUMES
	// it — environment first, roster second — so a house that configures the scan
	// records it in the SAME shared roster.env this reader parses, and an
	// unrecognised-key refusal here would mean turning that scan's register
	// category on collapses statusgen's whole configuration. statusgen runs no
	// such scan and consumes it in neither form. KEEP IN SYNC with
	// deskkit/rosterconfig.go's EnvWithheldIdentifiers.
	scanEnvWithheldIdentifiers = "ASSAY_WITHHELD_IDENTIFIERS"

	// scanEnvAllowCluster (ASSAY_ALLOW_CLUSTER) is the desk clusterguard's
	// OPERATOR opt-in, read by that command with a direct os.Getenv because it is
	// a per-SHELL export an operator makes deliberately and a session must never
	// inherit. Recognised here — and only recognised — because an operator who
	// records it in the shared roster.env (the natural mistake: every other ASSAY_
	// knob lives there) would otherwise take statusgen's whole trust
	// configuration down. Recognised is emphatically not applied: it grants no
	// opt-in on either side from a file. KEEP IN SYNC with
	// deskkit/rosterconfig.go's EnvAllowCluster.
	scanEnvAllowCluster = "ASSAY_ALLOW_CLUSTER"

	// scanEnvGitLabSessionEmails (ASSAY_GITLAB_SESSION_EMAILS) is the desk's GitLab
	// SESSION / implementer commit-author allowlist, CONSUMED by the desk's
	// commit-identity preflight (deskkit/preflight.go) to distinguish the session
	// identity that authors commits from the role service account used for API
	// writes (#643). statusgen runs no such preflight and consumes it in neither
	// form — but the house records it in the SAME shared roster.env this reader
	// parses, so an unrecognised-key refusal here would mean turning the desk's
	// GitLab two-identity path on collapses statusgen's whole configuration.
	// Recognised, not applied. KEEP IN SYNC with deskkit/rosterconfig.go's
	// EnvGitLabSessionEmails.
	scanEnvGitLabSessionEmails = "ASSAY_GITLAB_SESSION_EMAILS"

	// scanEnvGitLabRoleEmails (ASSAY_GITLAB_ROLE_EMAILS) binds each GitLab desk role to its
	// own commit address (`role=email`, #4978), CONSUMED only by the desk's worktree
	// commit-identity stamper (deskkit's RoleGitLabCommitIdentity). statusgen stamps no
	// worktree and consumes it in no form — but it lives in the SAME shared roster.env, so
	// it is recognised here or binding per-role addresses would collapse statusgen's whole
	// configuration. Recognised, not applied. KEEP IN SYNC with deskkit/rosterconfig.go's
	// EnvGitLabRoleEmails.
	scanEnvGitLabRoleEmails = "ASSAY_GITLAB_ROLE_EMAILS"

	// scanEnvGitLabDisplayNames (ASSAY_GITLAB_DISPLAY_NAMES) is the OFFLINE fallback that
	// lets the Evidence-actor gate accept a GitLab service-account Evidence commit on the
	// `--lint` (offline, network-free) path (#1477). A GitLab account has a username AND a
	// separate DISPLAY name, and every commit GitLab writes through the API carries the
	// DISPLAY name in `author_name` — but the roster binds the account by USERNAME
	// (`verifier=gitlab:<username>:<id>`), the field the commit does NOT carry, so the gate's
	// name-vs-username compare could never succeed and `implemented -> verified` was
	// permanently blocked on GitLab. This map declares the bound account's display name so the
	// offline gate has a value to compare against instead of a display name it cannot derive.
	//
	// It is a MAP `<username>=<display name>`, entries separated by `;` or newline — NOT the
	// comma/space list splitter every other roster value uses, because a GitLab display name
	// routinely contains spaces ("Assay verifier (fleet bot)") and the list splitter would
	// shred it. The value is space-tolerant by design: only the FIRST `=` splits an entry, and
	// everything after it (spaces included) is the display name, kept verbatim (trimmed). The
	// username key is lowercased to match the roster slug. It is CONSUMED here (statusgen's
	// Evidence-actor gate). deskkit RECOGNISES the key — the two readers share one roster.env,
	// so an unknown ASSAY_ key would draw a NOTICE from deskkit on every run — but does not
	// consume it (its GitLab commit-identity paths resolve the username ONLINE via the typed
	// forge, deskevidence's attribution check). KEEP IN SYNC with deskkit's
	// EnvGitLabDisplayNames. An UNSET value is neither an error nor a refusal (the offline
	// fallback is simply unavailable, and the ONLINE resolution remains the preferred path).
	scanEnvGitLabDisplayNames = "ASSAY_GITLAB_DISPLAY_NAMES"

	// scanEnvStreamCap (ASSAY_STREAM_CAP) is the operator-set per-root cap on the
	// number of `status: active` streams (attention-budget/04). statusgen CONSUMES
	// it — the `stream-cap` --lint rule (streamcap.go) reads it through this
	// scanConfig so the value follows the same env-over-roster.env precedence as
	// every other roster key. deskkit does not consume it but must RECOGNISE it:
	// the operator records it in the SAME shared ~/.config/assay/roster.env, so an
	// unrecognised-key refusal on the desk side would take the desk tools down the
	// moment the cap is configured — the ASSAY_REPO_FORGES outage class. A positive
	// integer; ABSENT is neither an error nor a refusal (the rule is inert). KEEP IN
	// SYNC with deskkit/rosterconfig.go's EnvStreamCap.
	scanEnvStreamCap = "ASSAY_STREAM_CAP"

	// scanEnvCriticalStampAuthorities (ASSAY_CRITICAL_STAMP_AUTHORITIES) is the
	// STATUSGEN-only ratified authority set for the drives critical tier's
	// stamped-security arm (drivecritical.go): the authorities whose
	// `critical-security(<authority>)` stamp may lift a brief above every score.
	// Comma/space-separated identifiers of the stamp's own capture class
	// ([0-9A-Za-z_.:-]+); a malformed entry REFUSES the whole configuration (a
	// half-parsed authority set is the configured-but-wrong shape). UNSET is an
	// explicit state, not an empty grant: the arm grants nothing and every stamp
	// present is reported could-not-check. WHICH authority is listed is the human's
	// ratification (statusgen/05 gate-why item 2) — configuration carries the
	// answer, code never names one. deskkit RECOGNISES the key (shared roster.env)
	// but does not consume it. KEEP IN SYNC with deskkit/rosterconfig.go's
	// EnvCriticalStampAuthorities and the coupling vector.
	scanEnvCriticalStampAuthorities = "ASSAY_CRITICAL_STAMP_AUTHORITIES"

	// scanEnvContributorLedger (ASSAY_CONTRIBUTOR_LEDGER) is a DESK-only roster
	// value: the operator-configured path of the contributor-trust ledger,
	// CONSUMED by deskkit's trusttier.go (ResolveTier) through
	// deskkit.ContributorLedgerPath(). statusgen resolves no contributor
	// trust tier and never consumes it — but the two readers share one
	// roster.env, and an unknown key in the ASSAY_ namespace REFUSES the whole
	// configuration (parseConfig). So it must be RECOGNISED here, or a
	// roster.env that configures the ledger for the desk tools would collapse
	// statusgen's whole trust configuration on the unknown-ASSAY_-key refusal.
	// Recognised, not applied. KEEP IN SYNC with deskkit/rosterconfig.go's
	// EnvContributorLedger.
	scanEnvContributorLedger = "ASSAY_CONTRIBUTOR_LEDGER"

	// scanEnvReviewerVendor (ASSAY_REVIEWER_VENDOR) and scanEnvVerifierVendor
	// (ASSAY_VERIFIER_VENDOR) are DESK-only roster values (verify-integrity/10):
	// the model vendors the reviewer role's App and the verifier role run on.
	// cmd/deskcalibrate consumes ASSAY_REVIEWER_VENDOR for its calibration-SPOF
	// vendor check; ASSAY_VERIFIER_VENDOR is a documented policy key no tool
	// enforces yet. statusgen consumes NEITHER — but the two readers share one
	// ~/.config/assay/roster.env, and an unknown ASSAY_ key REFUSES the whole
	// configuration (parseConfig), so both must be RECOGNISED here or a roster
	// carrying them collapses statusgen's whole trust configuration on the
	// unknown-ASSAY_-key refusal. Recognised, not applied. KEEP IN SYNC with
	// deskkit/rosterconfig.go's EnvReviewerVendor / EnvVerifierVendor.
	scanEnvReviewerVendor = "ASSAY_REVIEWER_VENDOR"
	scanEnvVerifierVendor = "ASSAY_VERIFIER_VENDOR"

	// scanEnvRunCredentials (ASSAY_RUN_CREDENTIALS) is a DESK-only roster value
	// (forge-neutral brief 14): the per-repo run-credential binding cmd/deskrun reads to
	// decide who may start a workflow run or clear a deployment gate — a
	// `human:<name>` token (a deliberate refusal state) or the `release-runner`
	// role. statusgen consumes it in no form — but the two readers share one
	// ~/.config/assay/roster.env, and an unknown ASSAY_ key REFUSES the whole
	// configuration, so it must be RECOGNISED here or a roster that binds a run
	// credential collapses statusgen's whole trust configuration. Recognised, not
	// applied. KEEP IN SYNC with deskkit/rosterconfig.go's EnvRunCredentials.
	scanEnvRunCredentials = "ASSAY_RUN_CREDENTIALS"
	// scanEnvClaimStore (ASSAY_CLAIM_STORE), scanEnvClaimDir (ASSAY_CLAIM_DIR) and
	// scanEnvClaimSingleHost (ASSAY_CLAIM_SINGLE_HOST) are DESK-only roster values
	// (the claim-store seam): where a cell keeps its dispatch claims, the file store's
	// directory, and the single-host declaration. They are consumed by the desk
	// tools' claim-store resolver (deskkit/claimstore.go) and never by statusgen —
	// but the two readers share one ~/.config/assay/roster.env, and an unknown ASSAY_
	// key REFUSES the whole configuration (parseConfig), so all three must be
	// RECOGNISED here or a roster that configures a claim store collapses statusgen's
	// whole trust configuration. Recognised, not applied. KEEP IN SYNC with
	// deskkit/rosterconfig.go's EnvClaimStore / EnvClaimDir / EnvClaimSingleHost.
	scanEnvClaimStore      = "ASSAY_CLAIM_STORE"
	scanEnvUsageDir        = "ASSAY_USAGE_DIR" // Recognized; only deskusage consumes it.
	scanEnvClaimDir        = "ASSAY_CLAIM_DIR"
	scanEnvClaimSingleHost = "ASSAY_CLAIM_SINGLE_HOST"

	// scanEnvAutoApproveAreas / scanEnvAutoApproveEjectLine / scanEnvAutoApproveFPYFloor /
	// scanEnvAutoApproveDailyCap (ASSAY_AUTOAPPROVE_*) are DESK-only roster values: the
	// auto-approve lane's opt-in areas and its three numbers, consumed by the desk tools'
	// lane config parser (deskkit/autolane.go) and never by statusgen — but the two readers
	// share one ~/.config/assay/roster.env, and an unknown ASSAY_ key REFUSES the whole
	// configuration (parseConfig), so all four must be RECOGNISED here or a roster that
	// opts an area into the lane collapses statusgen's whole trust configuration.
	// Recognised, not applied. KEEP IN SYNC with deskkit/rosterconfig.go's
	// EnvAutoApproveAreas / EnvAutoApproveEjectLine / EnvAutoApproveFPYFloor /
	// EnvAutoApproveDailyCap.
	scanEnvAutoApproveAreas     = "ASSAY_AUTOAPPROVE_AREAS"
	scanEnvAutoApproveEjectLine = "ASSAY_AUTOAPPROVE_EJECT_LINE"
	scanEnvAutoApproveFPYFloor  = "ASSAY_AUTOAPPROVE_FPY_FLOOR"
	scanEnvAutoApproveDailyCap  = "ASSAY_AUTOAPPROVE_DAILY_CAP"
	// scanEnvAutoApproveSignOffThread (ASSAY_AUTOAPPROVE_SIGNOFF_THREAD) is the lane's fifth,
	// optional key: the one thread its acceptance comment must sit on. Recognised, not
	// applied, for the same reason as the four above. KEEP IN SYNC with deskkit's
	// EnvAutoApproveSignOffThread.
	scanEnvAutoApproveSignOffThread = "ASSAY_AUTOAPPROVE_SIGNOFF_THREAD"
)

// scanKnownRosterKeys is the ASSAY_-namespace roster SCHEMA this binary speaks:
// every key parseConfig recognises. It is a function rather than a literal inside
// parseConfig so a test can read the set without re-deriving it, and so the set
// can be bound to the desk tools' twin (deskkit.KnownRosterKeys) over the shared
// vector file statusgen/testdata/roster_coupling.json.
//
// WHY THE BINDING EXISTS. Both binaries read the SAME ~/.config/assay/roster.env.
// This reader REFUSES the whole configuration on an ASSAY_ key it does not recognise
// (an unapplied key leaves a control surface empty while the configuration reports
// itself correct — see parseConfig); the desk tools' reader records a NOTICE instead
// and does not apply the key (#1261). So a key the desk tools know and this binary
// does not is not a cosmetic difference: it makes a roster that is valid and REQUIRED
// for one tool a total refusal for the other, with no roster edit able to satisfy
// both; the reverse (a key this binary knows and the desk tools do not) costs a
// NOTICE on every desk-tool run. That is exactly what happened when the desk tools grew ASSAY_REPO_FORGES
// and this set did not follow.
//
// RECOGNISED IS NOT APPLIED. Most of these are consumed by only one of the two
// readers; each constant's own comment names who consumes it and why the other
// must not fail closed on it. Adding a key here does NOT make statusgen consume
// it.
//
// Product-namespaced (non-ASSAY_) config keys are NOT listed here: they are
// supplied by build-tagged product hooks (scanProductConfigKeys /
// scanApplyProductConfig / scanProductConfigLines), are absent from the default
// (open-core) build, and sit outside the namespace whose unknown keys refuse. See
// openstub.go for the no-op defaults.
func scanKnownRosterKeys() []string { return trustcore.KnownRosterKeys() }

// scanConfigHomeFile is the local source of truth — outside every ref.
const scanConfigHomeFile = "~/.config/assay/roster.env"

// scanRosterSchemaVersion is the format version this build speaks.
// KEEP IN SYNC with deskkit.rosterSchemaVersion.
const scanRosterSchemaVersion = "1"

// scanToolClass mirrors deskkit.ToolClass. scanClassWrite is the ZERO VALUE, so a
// caller that forgets to choose gets the restrictive class.
type scanToolClass int

const (
	scanClassWrite scanToolClass = iota
	scanClassCI
	scanClassReadOnly
)

func (c scanToolClass) String() string {
	switch c {
	case scanClassCI:
		return "ci"
	case scanClassReadOnly:
		return "read-only"
	default:
		return "write"
	}
}

// scanIdentity is a login with its PERMANENT numeric GitHub id (0 = not pinned).
type scanIdentity struct {
	Login string
	ID    int64
}

// scanConfig is one fully-parsed, validated configuration. A scanConfig with a
// non-empty Problems slice carries NOTHING else: validation failure collapses the
// whole configuration to unconfigured rather than admitting a half-parsed roster.
type scanConfig struct {
	Class  scanToolClass
	Source string

	Bless  scanIdentity
	Humans map[string]int64
	Bots   map[string]int64
	// BotIdents maps a lowercased slug-or-login to its full forge-qualified identity
	// (forge-neutral/07). It is statusgen's mirror of deskkit.Config.BotIdents and is
	// what carries the FORGE of each bot entry; the flat Bots view above keeps only
	// GitHub bot USER ids, the shape the GitHub identity paths read. KEEP IN SYNC with
	// deskkit's BotIdents population.
	BotIdents map[string]scanBotIdentity
	RoleBots  map[string]string
	Logins    map[string]bool

	Repos       map[string]string
	HumanLogins map[string]string
	// FormerHumanLogins is the FORMER-humans map (ASSAY_FORMER_HUMAN_LOGIN_MAP):
	// name -> login for departed humans who were confirmed at some past point. It is
	// consulted ONLY by the verifier floor (FormerHumanLogin), never by the identity
	// gates — see the scanEnvFormerHumanLoginMap doc.
	FormerHumanLogins map[string]string
	RiskExtra         []string

	// HomeRepo and ScanRepos are statusgen-only roster values (the compiled-in
	// owned-repo roster this externalises). deskkit RECOGNISES their keys — the
	// two readers share one roster.env, so an unknown ASSAY_ key would draw a NOTICE
	// from the OTHER reader on every run — but does not consume them.
	HomeRepo  string
	ScanRepos []string

	// AuthorizedAuthors is the rostered AUTHORIZED-AUTHOR set (ASSAY_AUTHORIZED_AUTHORS),
	// the R-7 clause-1 boarding predicate's human half (login -> mandatory numeric
	// id). Statusgen-only; deskkit RECOGNISES the key (shared roster.env) but does
	// not consume it. Read through authorizedAuthorSet(), which SEEDS it with the
	// bless identity so an unset value degrades to {the bless identity}, never to empty.
	AuthorizedAuthors map[string]int64

	// StreamCap is the per-root active-stream cap (ASSAY_STREAM_CAP,
	// attention-budget/04), consumed by the `stream-cap` --lint rule. StreamCapSet
	// records whether the key was present at all: absent, the rule is INERT (a
	// default number is a policy nobody ruled), which "StreamCap == 0" alone cannot
	// express. A present value must be a positive integer or the whole
	// configuration is refused.
	StreamCap    int
	StreamCapSet bool

	// CriticalStampAuthorities is the ratified authority set for the drives
	// critical tier's stamped-security arm (ASSAY_CRITICAL_STAMP_AUTHORITIES,
	// statusgen-only). CriticalStampAuthoritiesSet records whether the key was
	// present at all: absent, the arm grants nothing and reports each stamp
	// could-not-check — which an empty slice alone cannot say.
	CriticalStampAuthorities    []string
	CriticalStampAuthoritiesSet bool

	// GitLabDisplayNames maps a lowercased GitLab account USERNAME to its DISPLAY name
	// (ASSAY_GITLAB_DISPLAY_NAMES, #1477). It is the offline fallback the Evidence-actor gate
	// consults on `--lint`: a GitLab commit carries the account's DISPLAY name in author_name
	// while the roster binds the account by username, so the gate compares this declared
	// display name against the commit's author name when the username itself does not match.
	// deskkit recognises the key but does not consume it. Empty when unset (the fallback is
	// then unavailable; the online resolution remains the preferred path).
	GitLabDisplayNames map[string]string

	// Product holds product-namespaced (non-ASSAY_) config values, populated by
	// the build-tagged scanApplyProductConfig hook. Empty in the default
	// (open-core) build. Not trust-bearing — a value here never collapses the
	// roster (these are not ASSAY_ keys). The product build reads it through its
	// own typed accessors behind a build tag.
	Product map[string]string

	// UnknownKeys are echoed, never applied. KEEP IN SYNC with deskkit.Config.
	UnknownKeys []string

	// AssertedHumans / AssertionUses: the parsed ASSAY_ASSERTED_HUMANS set and which keys
	// each waiver applied to. Dropped: on a REFUSED configuration only, the ASSAY_ keys
	// the refusal discarded. KEEP IN SYNC with deskkit.Config.
	AssertedHumans trustcore.HumanAssertions
	AssertionUses  map[string][]string
	Dropped        []string

	// Notices names single entries not applied without refusing the configuration (a
	// name:login entry whose name contains a space). KEEP IN SYNC with deskkit.Config.
	Notices []string

	Problems []string
}

func (c scanConfig) Configured() bool {
	return len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0
}

// allowedRepo reports whether repo (owner/name) is in the configured repository
// set: an explicit ASSAY_ALLOWED_REPOS entry, or an owner/* pattern entry for its
// owner. Matching is exact-case, and an unconfigured set (a collapsed
// configuration carries no Repos) answers false for every repo. This reader keeps
// a pattern entry as the literal key "owner/*"; scanParseConfig refuses the
// pattern entries deskkit refuses (a policy token, or '*' in the owner half), so
// the two readers agree on which rosters configure a set at all. The shared
// vector testdata/roster_coupling.json holds both to the same answers.
//
// It is deliberately STRICTER than IsAllowedRepo on one shape: a repo argument
// whose name half is "*" or whose owner half contains '*' answers false here,
// where IsAllowedRepo can answer true (it matches "owner/*" against a configured
// owner/* pattern). No real repository has that name, and the difference only
// ever refuses: the span's source-repo= is already held to the owner/name slug
// shape by the attestation parser, and a record whose binding names such a
// source repository is refused here rather than credited. KEEP IN SYNC with
// deskkit's IsAllowedRepo.
func (c scanConfig) allowedRepo(repo string) bool {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || name == "*" || strings.Contains(name, "/") || strings.Contains(owner, "*") {
		return false
	}
	if _, ok := c.Repos[repo]; ok {
		return true
	}
	_, ok = c.Repos[owner+"/*"]
	return ok
}

var (
	scanCfgMu    sync.Mutex
	scanCfgClass scanToolClass
	scanCfgOnce  bool
	scanCfgValue scanConfig
)

// scanReloadConfig discards the cached configuration so the next read re-parses.
func scanReloadConfig() {
	scanCfgMu.Lock()
	defer scanCfgMu.Unlock()
	scanCfgOnce = false
}

// scanInCI reports whether this process is running inside a GitHub Actions job.
// KEEP IN SYNC with deskkit.InCI.
func scanInCI() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("GITHUB_ACTIONS")), "true")
}

// scanClassForMode resolves the roster class from the MODE statusgen was invoked
// in. KEEP IN SYNC with deskkit.ClassForTool.
//
// This is the statusgen half of correctness finding 1: there was no
// setter at all on this side, so scanCfgClass was a package var nothing ever wrote
// and every invocation loaded ClassWrite — file-only. `statusgen --lint` runs in
// the consumer's CI on every PR (.github/workflows/statusgen.yml), where there is
// no config home and never will be, so the human-login map was unreadable and the
// verifier floor failed on briefs the PR never touched.
//
// The split is by what the MODE does, not by where it runs:
//
//	--scan-issues  WRITES placeholder briefs into the work queue from GitHub issue
//	               text. It is the acting mode, it is run locally, and it stays
//	               file-only ALWAYS — including under GITHUB_ACTIONS. This is the
//	               tool whose steering the split-by-action-class ruling is about.
//	everything else  lint / check / record / report. These classify and print; they
//	               grant nothing DIRECTLY, admit nothing to a queue, and write no
//	               authorisation. An EMPTY human-login map makes them stricter, not
//	               looser — but a NON-EMPTY one arriving through the environment IS a
//	               widening (it is consulted only to ACCEPT), clearing the three human
//	               gates enumerated in the RESIDUAL note above. Reporting is not
//	               decision-neutral; do not restate that as "the environment cannot
//	               widen a decision".
func scanClassForMode(scanIssuesMode bool) scanToolClass {
	if scanIssuesMode || !scanInCI() {
		return scanClassWrite
	}
	return scanClassCI
}

// scanSetToolClass declares the invocation's class. It must be called before any
// roster read; the zero value is scanClassWrite, the restrictive default.
func scanSetToolClass(c scanToolClass) {
	scanCfgMu.Lock()
	defer scanCfgMu.Unlock()
	scanCfgClass = c
	scanCfgOnce = false
}

// scanEffectiveConfig returns the process's configuration, loading on first use.
func scanEffectiveConfig() scanConfig {
	scanCfgMu.Lock()
	defer scanCfgMu.Unlock()
	if !scanCfgOnce {
		scanCfgValue = scanLoadConfig(scanCfgClass)
		// Wire the deployment's risk vocabulary into the placeholder gate from the
		// config it already sets (ASSAY_RISK_PATH_TRIGGERS_EXTRA). The shipped
		// open-core default names no product domain; this re-adds the deployment's
		// own risk words so a risk-labelled/-titled placeholder still derives
		// gate: human. Idempotent (rebuilds from the neutral base each load), so an
		// unset config leaves the neutral default in place.
		kw := riskKeywordsFromPathTriggers(scanCfgValue.RiskExtra)
		registerRiskGateVocabulary(kw, kw)
		scanCfgOnce = true
	}
	return scanCfgValue
}

// scanLoadConfig reads and validates the configuration for class. It never
// returns an error: an unreadable, absent or invalid configuration is an
// UNCONFIGURED one with Problems recorded, because every caller has to fail
// closed on that state anyway and an error return invites a caller that logs and
// continues.
func scanLoadConfig(class scanToolClass) scanConfig {
	vals, source, problems := scanReadRawConfig(class)
	cfg := scanParseConfig(class, source, vals)
	if len(problems) > 0 {
		all := append(problems, cfg.Problems...)
		return scanConfig{Class: class, Source: source, Problems: all, Dropped: trustcore.DroppedKeys(vals, all)}
	}
	return cfg
}

// scanRosterReadKeys is every key statusgen's own configuration reads: the
// trust roster, the repository set and the product keys. The CI class takes
// exactly these from the environment, and the container lane's roster copy
// (rostercopy.go) carries exactly these from the file.
func scanRosterReadKeys() []string {
	keys := []string{
		scanEnvBlessLogin, scanEnvTrustedLogins, scanEnvTrustedBotSlugs,
		scanEnvAllowedRepos, scanEnvHumanLoginMap, scanEnvFormerHumanLoginMap,
		scanEnvRiskPathTriggersExtra,
		scanEnvRepoAliases, scanEnvRosterSchema, scanEnvHomeRepo, scanEnvScanRepos,
		scanEnvAuthorizedAuthors, scanEnvStreamCap, scanEnvGitLabDisplayNames,
		scanEnvCriticalStampAuthorities, scanEnvAssertedHumans,
	}
	return append(keys, scanProductConfigKeys()...)
}

func scanReadRawConfig(class scanToolClass) (map[string]string, string, []string) {
	keys := scanRosterReadKeys()
	fromEnv := func() map[string]string {
		m := map[string]string{}
		for _, k := range keys {
			if v := strings.TrimSpace(os.Getenv(k)); v != "" {
				m[k] = v
			}
		}
		return m
	}

	switch class {
	case scanClassCI:
		return fromEnv(), "environment (repository/organization Actions variables)", nil

	case scanClassReadOnly:
		file, path, ferr := scanReadConfigFile()
		m := fromEnv()
		src := "environment"
		if ferr == nil {
			for k, v := range file {
				if _, ok := m[k]; !ok {
					m[k] = v
				}
			}
			src = "environment, then " + path
		} else if !os.IsNotExist(ferr) {
			src = "environment (config file unusable: " + ferr.Error() + ")"
		}
		return m, src, nil

	default: // scanClassWrite
		// NO ENVIRONMENT READ — the whole point of the split.
		file, path, ferr := scanReadConfigFile()
		if ferr != nil {
			if os.IsNotExist(ferr) {
				return nil, "config file " + path + " (absent)", []string{fmt.Sprintf(
					"no roster configured: %s does not exist. Write-class tools read the roster "+
						"ONLY from this file — the environment is deliberately not consulted, so "+
						"exporting %s has no effect. Create it with 0600 permissions.",
					path, scanEnvTrustedLogins)}
			}
			return nil, "config file " + path + " (unusable)", []string{fmt.Sprintf(
				"refusing to load the roster from %s: %v", path, ferr)}
		}
		return file, "config file " + path, nil
	}
}

// scanConfigHomePath is the resolved path of the local config file.
func scanConfigHomePath() string { return scanExpandHome(scanConfigHomeFile) }

func scanExpandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[2:])
		}
	}
	return p
}

func scanReadConfigFile() (map[string]string, string, error) {
	path := scanConfigHomePath()
	if err := scanCheckOwnerPerms(filepath.Dir(path), true); err != nil {
		return nil, path, err
	}
	if err := scanCheckOwnerPerms(path, false); err != nil {
		return nil, path, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, path, err
	}
	return scanParseDotenv(string(data)), path, nil
}

// scanCheckOwnerPerms is the sshd rule: a configuration that decides who is
// trusted must not be writable by anyone but its owner, and must be owned by the
// user running the tool.
//
// The permission enforcement is platform-specific and lives entirely in
// checkFileOwner (rosterowner_{unix,windows}.go): unix checks the group/world-
// writable mode bits AND the owning uid; windows checks the owner SID and DACL,
// because os.FileMode's permission bits are synthetic there (a normal file reads
// 0666) and a shared mode check would fire on every Windows file. This function
// only resolves the path and the directory/file distinction before delegating.
func scanCheckOwnerPerms(path string, isDir bool) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if isDir && !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", path)
	}
	return checkFileOwner(path, fi)
}

func scanParseDotenv(s string) map[string]string { return trustcore.ParseDotenv(s) }

func scanSplitList(raw string) []string { return trustcore.SplitList(raw) }

// scanSplitDisplayNameEntries splits ASSAY_GITLAB_DISPLAY_NAMES into its `<username>=<display
// name>` entries. It splits ONLY on `;` and newline — deliberately NOT on space or comma the
// way scanSplitList does — because a GitLab display name routinely contains spaces ("Assay
// verifier (fleet bot)") and, less often, a comma, and either would shred a display name into
// nonsense entries. Empty entries (a trailing `;`, a blank line) are dropped.
func scanSplitDisplayNameEntries(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ';' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func scanSplitIdentity(entry string) (string, int64, bool) { return trustcore.SplitIdentity(entry) }

// scanLooksLikeBot mirrors deskkit.looksLikeBot.
// The authorisation half of a two-factor mechanism has to be a human act, and a
// blessing IS that authorisation half.
func scanLooksLikeBot(login string) bool { return trustcore.LooksLikeBot(login) }

func scanParseConfig(class scanToolClass, source string, vals map[string]string) scanConfig {
	cfg := scanConfig{
		Class:              class,
		Source:             source,
		Humans:             map[string]int64{},
		Bots:               map[string]int64{},
		BotIdents:          map[string]scanBotIdentity{},
		RoleBots:           map[string]string{},
		Logins:             map[string]bool{},
		Repos:              map[string]string{},
		HumanLogins:        map[string]string{},
		FormerHumanLogins:  map[string]string{},
		AuthorizedAuthors:  map[string]int64{},
		GitLabDisplayNames: map[string]string{},
		AssertionUses:      map[string][]string{},
	}
	var problems []string
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }

	// Key recognition BEFORE any value is applied. A typo inside the ASSAY_
	// namespace REFUSES (it would otherwise leave a control surface empty while the
	// configuration reported itself correct); a key outside it is echoed.
	known := map[string]bool{}
	for _, k := range scanKnownRosterKeys() {
		known[k] = true
	}
	for _, k := range scanProductConfigKeys() {
		known[k] = true
	}
	for k := range vals {
		if known[k] {
			continue
		}
		if strings.HasPrefix(k, "ASSAY_") {
			bad("%s: unknown key in the ASSAY_ namespace. It is not applied, so whatever it was "+
				"meant to configure is EMPTY — and an empty control surface that reports itself "+
				"configured is the failure this refusal exists to prevent", k)
			continue
		}
		cfg.UnknownKeys = append(cfg.UnknownKeys, k)
	}
	sort.Strings(cfg.UnknownKeys)

	if v := strings.TrimSpace(vals[scanEnvRosterSchema]); v != "" && v != scanRosterSchemaVersion {
		bad("%s=%q is not a schema version this build understands (it speaks %q). Refusing: a "+
			"file written for a different format cannot be safely half-applied",
			scanEnvRosterSchema, v, scanRosterSchemaVersion)
	}

	for _, entry := range scanSplitList(vals[scanEnvTrustedBotSlugs]) {
		role := ""
		if r, rest, found := strings.Cut(entry, "="); found {
			role = strings.ToLower(strings.TrimSpace(r))
			entry = rest
		}
		ident, ok := scanSplitBotEntry(entry)
		if !ok {
			bad("%s: cannot parse entry %q — expected [role=]<forge>:slug-or-login[:id] "+
				"(forge is github or gitlab; an entry with no forge is read as github). The id, "+
				"when present, must be a positive number", scanEnvTrustedBotSlugs, entry)
			continue
		}
		cfg.BotIdents[ident.Slug] = ident
		// Per-forge renderings (forgeidentity.go): GitHub keeps <slug>[bot] and
		// app/<slug>; GitLab registers the account's username; an unrecognised forge
		// registers no login. The BARE GitHub App slug is never accepted on any forge
		// (username-squatting fail-close). The bot USER id stays in the flat Bots view
		// for GitHub entries only — a GitLab user id is not a GitHub id and must not
		// enter the shape the GitHub identity paths read.
		for _, login := range ident.acceptedLogins() {
			cfg.Logins[login] = true
		}
		if ident.Forge == forgeGitHub {
			cfg.Bots[ident.Slug] = ident.ID
		}
		if role != "" {
			cfg.RoleBots[role] = ident.Slug
		}
	}

	// Pinned human-name assertions: after the bot slugs (an assertion may not name a login
	// the roster registers for a bot account), before the humans (they consume it).
	// KEEP IN SYNC with deskkit.parseConfig.
	botLogins := map[string]bool{}
	for l := range cfg.Logins {
		botLogins[l] = true
	}
	assertions, aProblems := trustcore.ParseHumanAssertions(vals[scanEnvAssertedHumans], botLogins)
	problems = append(problems, aProblems...)
	cfg.AssertedHumans = assertions

	for _, entry := range scanSplitList(vals[scanEnvTrustedLogins]) {
		login, id, ok := scanSplitIdentity(entry)
		if !ok {
			bad("%s: cannot parse entry %q — expected login[:id] with a positive numeric id",
				scanEnvTrustedLogins, entry)
			continue
		}
		if scanLooksLikeBot(login) {
			if !cfg.AssertedHumans.Waives(login, id) {
				bad("%s lists %q, which renders as a bot/App account. App identities belong in %s%s",
					scanEnvTrustedLogins, login, scanEnvTrustedBotSlugs, trustcore.RefusalHint(login))
				continue
			}
			cfg.AssertionUses[login] = append(cfg.AssertionUses[login], scanEnvTrustedLogins)
		}
		cfg.Humans[login] = id
		cfg.Logins[login] = true
	}

	if raw := strings.TrimSpace(vals[scanEnvBlessLogin]); raw != "" {
		if strings.ContainsAny(raw, ",; \t\n\r") {
			bad("%s=%q contains a separator. It is a SINGLE identity, never a list: blessing the "+
				"first entry (or every entry) of a list would silently grant the authority this "+
				"variable exists to restrict. Refusing, exactly as if it were unset",
				scanEnvBlessLogin, raw)
		} else {
			login, id, ok := scanSplitIdentity(raw)
			_, inBotSet := cfg.Bots[login]
			switch {
			case !ok:
				bad("%s=%q cannot be parsed — expected login:id with a positive numeric id",
					scanEnvBlessLogin, raw)
			case id == 0:
				bad("%s=%q carries no numeric id. The id is MANDATORY for the blessing authority "+
					"(unlike its siblings): a deleted login can be re-registered by an attacker, and "+
					"the blessing authority is the highest-value target for that. Refusing, exactly "+
					"as if it were unset", scanEnvBlessLogin, raw)
			case scanLooksLikeBot(login) && !cfg.AssertedHumans.Waives(login, id):
				bad("%s=%q names a bot/App/shared-agent account. The blessing is the authorisation "+
					"half of the trust gate and has to be a HUMAN act — an App that could bless would "+
					"admit external text into its own queue. Refusing%s", scanEnvBlessLogin, raw, trustcore.RefusalHint(login))
			case inBotSet:
				bad("%s=%q is also listed in %s. A trusted App is a trusted AUTHOR; it must never be "+
					"the blessing authority", scanEnvBlessLogin, raw, scanEnvTrustedBotSlugs)
			default:
				if scanLooksLikeBot(login) {
					cfg.AssertionUses[login] = append(cfg.AssertionUses[login], scanEnvBlessLogin)
				}
				cfg.Bless = scanIdentity{Login: login, ID: id}
				cfg.Humans[login] = id
				cfg.Logins[login] = true
			}
		}
	}
	problems = append(problems, trustcore.UnusedProblems(cfg.AssertedHumans, cfg.AssertionUses,
		scanEnvTrustedLogins, scanEnvBlessLogin)...)

	// The policy tokens are VALIDATED here, exactly as deskkit validates them.
	//
	// They were not, and that was the sharpest finding of the correctness review:
	// one roster file with one typo (`…assay:cii:private`) made
	// every desk tool refuse everything — "unknown policy token" collapses the whole
	// configuration on that side — while statusgen stored the token unparsed and
	// reported configured=true. Two readers, one file, opposite verdicts. The
	// PROPERTY the package comment claims ("validation failure collapses the WHOLE
	// configuration") was simply false in this copy, and the coupling vector could
	// not see it because it carried only the three trust variables.
	//
	// KEEP IN SYNC with deskkit's parseConfig.
	for _, entry := range scanSplitList(vals[scanEnvAllowedRepos]) {
		parts := strings.Split(entry, ":")
		slug := strings.TrimSpace(parts[0])
		if strings.Count(slug, "/") != 1 || strings.HasPrefix(slug, "/") || strings.HasSuffix(slug, "/") {
			bad("%s: %q is not an owner/name repo slug", scanEnvAllowedRepos, entry)
			continue
		}
		// A PATTERN entry (owner/*) gets deskkit's two refusals, worded alike so the
		// shared vector's rejectedRosters bind both readers: an owner half carrying
		// '*', and any trailing ci/visibility token. Without them allowedRepo would
		// turn a roster deskkit refuses whole into a grant for every repo of that
		// owner. A valid pattern keeps the literal key owner/* (read by allowedRepo)
		// with the fail-closed policy below.
		if owner, name, _ := strings.Cut(slug, "/"); name == "*" {
			if strings.Contains(owner, "*") {
				bad("%s: %q — the owner half of a pattern entry may not itself contain '*'",
					scanEnvAllowedRepos, entry)
				continue
			}
			if len(parts) > 1 {
				bad("%s: %q is a pattern entry (owner/*) and may not carry a ci/visibility policy — "+
					"a pattern-matched repo gets fail-closed CI/visibility defaults (CI-required, "+
					"visibility unknown) from the explicit census instead", scanEnvAllowedRepos, entry)
				continue
			}
		}
		// Fail-closed defaults, identical to deskkit: CI required unless stated,
		// visibility UNKNOWN unless stated (unknown risk-classes every PR).
		ci, vis := "ci", "unknown"
		malformed := false
		for _, tok := range parts[1:] {
			switch strings.ToLower(strings.TrimSpace(tok)) {
			case "ci":
				ci = "ci"
			case "no-ci":
				ci = "no-ci"
			case "public":
				vis = "public"
			case "private":
				vis = "private"
			case "internal":
				// Instance-visible, NOT private (principal.go reads only ":private" as
				// private), matching deskkit's VisibilityInternal token for token.
				vis = "internal"
			case "":
			default:
				bad("%s: %q carries unknown policy token %q — expected ci|no-ci and public|private|internal",
					scanEnvAllowedRepos, slug, tok)
				malformed = true
			}
		}
		if malformed {
			continue
		}
		cfg.Repos[slug] = ci + ":" + vis
	}

	// Split by trustcore.SplitNameLoginList, not scanSplitList: a name with a space BETWEEN its
	// words (`Ada Lovelace:ada`) stays ONE entry, refused on its own with a NOTICE (no mapping)
	// instead of shredding into a colon-less word that refused the whole roster plus a fragment
	// mapping nobody wrote. A malformed or bot-shaped entry still refuses the whole roster, and so
	// does a space before the colon (`ada :ada`), which the splitter leaves as two malformed
	// entries. The whitespace check reads the UNTRIMMED name half, so a space the trim would drop
	// can never turn a refused entry into a mapping. Applies to BOTH name:login maps below. KEEP
	// IN SYNC with deskkit.parseConfig.
	var notices []string
	for _, entry := range trustcore.SplitNameLoginList(vals[scanEnvHumanLoginMap]) {
		rawName, login, found := strings.Cut(entry, ":")
		name := strings.ToLower(strings.TrimSpace(rawName))
		login = strings.ToLower(strings.TrimSpace(login))
		if !found || name == "" || login == "" {
			bad("%s: cannot parse entry %q — expected name:login", scanEnvHumanLoginMap, entry)
			continue
		}
		if scanLooksLikeBot(login) {
			bad("%s: entry %q maps to a bot/App/shared-agent login %q. The human-login map "+
				"exists to establish that a HUMAN acted — it clears the verifier floor, the "+
				"register human-authorisation check and --corroborate — so a bot/App value would "+
				"let `human:<name>` resolve to the shared-agent identity the token exists to "+
				"exclude. Refusing", scanEnvHumanLoginMap, entry, login)
			continue
		}
		if trustcore.NameHasWhitespace(rawName) {
			notices = append(notices, trustcore.SpacedNameNotice(scanEnvHumanLoginMap, entry))
			continue
		}
		cfg.HumanLogins[name] = login
	}

	// The FORMER-humans map, parsed and validated EXACTLY like the current map above
	// (name:login, bot-shape rejected). It is consulted only by the verifier floor
	// (FormerHumanLogin) as the "confirmed historically" half of the human-token
	// exemption — never by the identity gates. The bot-shape refusal matters for the
	// same reason it does on the current map: a `human:<name>` must never resolve to a
	// shared-agent identity, even for a departed human. An unset value is neither an
	// error nor a refusal.
	for _, entry := range trustcore.SplitNameLoginList(vals[scanEnvFormerHumanLoginMap]) {
		rawName, login, found := strings.Cut(entry, ":")
		name := strings.ToLower(strings.TrimSpace(rawName))
		login = strings.ToLower(strings.TrimSpace(login))
		if !found || name == "" || login == "" {
			bad("%s: cannot parse entry %q — expected name:login", scanEnvFormerHumanLoginMap, entry)
			continue
		}
		if scanLooksLikeBot(login) {
			bad("%s: entry %q maps to a bot/App/shared-agent login %q. The former-humans map "+
				"clears the verifier floor for a departed human, so a bot/App value would let "+
				"`human:<name>` resolve to the shared-agent identity the token exists to exclude. "+
				"Refusing", scanEnvFormerHumanLoginMap, entry, login)
			continue
		}
		if trustcore.NameHasWhitespace(rawName) {
			notices = append(notices, trustcore.SpacedNameNotice(scanEnvFormerHumanLoginMap, entry))
			continue
		}
		cfg.FormerHumanLogins[name] = login
	}
	cfg.Notices = notices

	// ADDITIVE-ONLY, and an unset value is neither an error nor a refusal.
	cfg.RiskExtra = scanSplitList(vals[scanEnvRiskPathTriggersExtra])
	sort.Strings(cfg.RiskExtra)

	// The owned-repo roster (statusgen-only). A malformed slug REFUSES the whole
	// configuration, exactly as a malformed ASSAY_ALLOWED_REPOS entry does: a
	// half-parsed repo roster is the configured-but-wrong shape this design exists
	// to prevent. An UNSET value is neither an error nor a refusal — its consumers
	// fail safe on empty (verifyRepoSlug renders no absolute link, scanRepos scans
	// nothing).
	validSlug := func(s string) bool {
		return strings.Count(s, "/") == 1 && !strings.HasPrefix(s, "/") && !strings.HasSuffix(s, "/")
	}
	if home := strings.TrimSpace(vals[scanEnvHomeRepo]); home != "" {
		if !validSlug(home) {
			bad("%s: %q is not an owner/name repo slug", scanEnvHomeRepo, home)
		} else {
			cfg.HomeRepo = home
		}
	}
	for _, entry := range scanSplitList(vals[scanEnvScanRepos]) {
		if !validSlug(entry) {
			bad("%s: %q is not an owner/name repo slug", scanEnvScanRepos, entry)
			continue
		}
		cfg.ScanRepos = append(cfg.ScanRepos, entry)
	}

	// The rostered AUTHORIZED-AUTHOR set (R-7 cl.1 boarding predicate). login:id,
	// the id MANDATORY: this set governs which authors reach the dispatch board via
	// the unattended scan-transcribe lane, so an unpinned login (recycling-defensible
	// only by its id) is refused, exactly as the blessing authority is. A bot-shaped
	// entry is refused — App identities are trusted for boarding through
	// ASSAY_TRUSTED_BOT_SLUGS, never here (a bot in the human boarding set would let
	// an App both file and board its own work). An UNSET value is neither an error
	// nor a refusal: authorizedAuthorSet() seeds the effective set with the bless
	// identity, so the lane always boards at least the bless identity and never crashes on an
	// empty roster value.
	for _, entry := range scanSplitList(vals[scanEnvAuthorizedAuthors]) {
		login, id, ok := scanSplitIdentity(entry)
		if !ok {
			bad("%s: cannot parse entry %q — expected login:id with a positive numeric id",
				scanEnvAuthorizedAuthors, entry)
			continue
		}
		if scanLooksLikeBot(login) {
			bad("%s lists %q, which renders as a bot/App account. Desk App identities are trusted "+
				"for boarding through %s, never through the human authorized-author set",
				scanEnvAuthorizedAuthors, login, scanEnvTrustedBotSlugs)
			continue
		}
		if id == 0 {
			bad("%s=%q carries no numeric id. The id is MANDATORY for an authorized author: this "+
				"set decides who reaches the dispatch board unattended, and a deleted login can be "+
				"re-registered by an attacker. Refusing the entry", scanEnvAuthorizedAuthors, entry)
			continue
		}
		cfg.AuthorizedAuthors[login] = id
	}

	// The stamped-security authority set (ASSAY_CRITICAL_STAMP_AUTHORITIES, the
	// drives critical tier). UNSET is an explicit state, not an empty grant: the arm
	// grants nothing. A PRESENT value is a comma/space list of stamp authority
	// identifiers; one malformed entry REFUSES the whole configuration.
	if raw := strings.TrimSpace(vals[scanEnvCriticalStampAuthorities]); raw != "" {
		cfg.CriticalStampAuthoritiesSet = true
		for _, a := range scanSplitList(raw) {
			if !criticalStampAuthorityRe.MatchString(a) {
				bad("%s: %q is not a stamp authority identifier ([0-9A-Za-z_.:-]+, the capture class of critical-security(<authority>))",
					scanEnvCriticalStampAuthorities, a)
				continue
			}
			cfg.CriticalStampAuthorities = append(cfg.CriticalStampAuthorities, a)
		}
		sort.Strings(cfg.CriticalStampAuthorities)
	}

	// The active-stream cap (attention-budget/04). UNSET is neither an error nor a
	// refusal — the stream-cap rule is inert without it. A PRESENT value must be a
	// positive integer; a malformed one REFUSES the whole configuration, exactly as
	// a malformed slug does, rather than silently disabling the cap while the
	// configuration reports itself correct.
	if raw := strings.TrimSpace(vals[scanEnvStreamCap]); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			bad("%s=%q is not a positive integer — it caps the number of active streams in a root, so a "+
				"non-positive or non-numeric value is refused rather than silently disabling the cap", scanEnvStreamCap, raw)
		} else {
			cfg.StreamCap = n
			cfg.StreamCapSet = true
		}
	}

	// The GitLab display-name map (ASSAY_GITLAB_DISPLAY_NAMES, #1477 — the offline fallback
	// for the Evidence-actor gate). Entries are `<username>=<display name>`, separated by `;`
	// or newline (NOT the comma/space list splitter — a GitLab display name contains spaces,
	// and only the first `=` splits so the display name keeps its spaces verbatim). The
	// username is lowercased to match the roster slug; the display name is trimmed but
	// otherwise kept as written. A malformed entry (no `=`, an empty username, or an empty
	// display name) REFUSES the whole configuration, the same fail-closed direction a
	// malformed slug takes — a half-parsed display-name map would silently leave the offline
	// fallback empty while the configuration reported itself correct. An UNSET value is
	// neither an error nor a refusal.
	for _, entry := range scanSplitDisplayNameEntries(vals[scanEnvGitLabDisplayNames]) {
		user, display, found := strings.Cut(entry, "=")
		user = strings.ToLower(strings.TrimSpace(user))
		display = strings.TrimSpace(display)
		if !found || user == "" || display == "" {
			bad("%s: cannot parse entry %q — expected <username>=<display name> "+
				"(entries separated by `;` or newline; the display name may contain spaces)",
				scanEnvGitLabDisplayNames, entry)
			continue
		}
		cfg.GitLabDisplayNames[user] = display
	}

	// Product-namespaced (non-ASSAY_) config, applied by the build-tagged hook.
	// Deliberately NOT run through bad(): product config, not trust config, so a
	// missing or malformed value must not collapse the roster. No-op in the
	// default (open-core) build.
	scanApplyProductConfig(&cfg, vals)

	if len(problems) > 0 {
		// Fail closed: a refused roster loads nothing. Dropped only names what was discarded.
		return scanConfig{Class: class, Source: source, Problems: problems, Dropped: trustcore.DroppedKeys(vals, problems),
			Notices: notices}
	}
	return cfg
}

// ---- the effective-value echo (P3) -------------------------------------------

func (c scanConfig) EffectiveConfigLines() []string {
	ident := func(login string, id int64) string {
		if id == 0 {
			return login
		}
		return login + ":" + strconv.FormatInt(id, 10)
	}
	sortedIdents := func(m map[string]int64) string {
		out := make([]string, 0, len(m))
		for l, id := range m {
			out = append(out, ident(l, id))
		}
		sort.Strings(out)
		return strings.Join(out, ",")
	}
	blessStr := "(unset)"
	if c.Bless.Login != "" {
		blessStr = ident(c.Bless.Login, c.Bless.ID)
	}
	repos := make([]string, 0, len(c.Repos))
	for r, pol := range c.Repos {
		if pol == "" {
			repos = append(repos, r)
			continue
		}
		repos = append(repos, r+":"+pol)
	}
	sort.Strings(repos)
	humanMap := make([]string, 0, len(c.HumanLogins))
	for n, l := range c.HumanLogins {
		humanMap = append(humanMap, n+"="+l)
	}
	sort.Strings(humanMap)
	formerHumanMap := make([]string, 0, len(c.FormerHumanLogins))
	for n, l := range c.FormerHumanLogins {
		formerHumanMap = append(formerHumanMap, n+"="+l)
	}
	sort.Strings(formerHumanMap)
	gitlabDisplayNames := make([]string, 0, len(c.GitLabDisplayNames))
	for u, d := range c.GitLabDisplayNames {
		gitlabDisplayNames = append(gitlabDisplayNames, u+"="+d)
	}
	sort.Strings(gitlabDisplayNames)

	// Role bindings get their own line: the bot-slug line renders slug:id and says
	// nothing about which role each slug is BOUND to, so a dropped `role=` prefix
	// was invisible here as well as at load. KEEP IN SYNC with deskkit.
	roles := make([]string, 0, len(c.RoleBots))
	for r, slug := range c.RoleBots {
		roles = append(roles, r+"="+slug)
	}
	sort.Strings(roles)
	rolesStr := strings.Join(roles, ",")
	if rolesStr == "" {
		rolesStr = "(none bound — every role-gated identity check REFUSES)"
	}

	lines := []string{
		fmt.Sprintf("assay-config: class=%s source=%s configured=%t", c.Class, c.Source, c.Configured()),
		fmt.Sprintf("assay-config: %s=%s", scanEnvBlessLogin, blessStr),
		fmt.Sprintf("assay-config: %s=%s", scanEnvTrustedLogins, sortedIdents(c.Humans)),
		fmt.Sprintf("assay-config: %s=%s", scanEnvTrustedBotSlugs, sortedIdents(c.Bots)),
		fmt.Sprintf("assay-config: role-bindings=%s", rolesStr),
		fmt.Sprintf("assay-config: %s=%s", scanEnvAllowedRepos, strings.Join(repos, ",")),
		fmt.Sprintf("assay-config: %s=%s", scanEnvHumanLoginMap, strings.Join(humanMap, ",")),
		fmt.Sprintf("assay-config: %s=%s", scanEnvFormerHumanLoginMap, strings.Join(formerHumanMap, ",")),
		fmt.Sprintf("assay-config: %s=%s", scanEnvRiskPathTriggersExtra, strings.Join(c.RiskExtra, ",")),
		fmt.Sprintf("assay-config: %s=%s", scanEnvHomeRepo, c.HomeRepo),
		fmt.Sprintf("assay-config: %s=%s", scanEnvScanRepos, strings.Join(c.ScanRepos, ",")),
		fmt.Sprintf("assay-config: %s=%s", scanEnvAuthorizedAuthors, sortedIdents(c.AuthorizedAuthors)),
		fmt.Sprintf("assay-config: %s=%s", scanEnvStreamCap, streamCapEcho(c.StreamCap, c.StreamCapSet)),
		fmt.Sprintf("assay-config: %s=%s", scanEnvCriticalStampAuthorities, criticalStampAuthoritiesEcho(c.CriticalStampAuthorities, c.CriticalStampAuthoritiesSet)),
		fmt.Sprintf("assay-config: %s=%s", scanEnvGitLabDisplayNames, strings.Join(gitlabDisplayNames, ",")),
	}
	if len(c.AssertedHumans) > 0 {
		// Present only when an assertion loaded, as in deskkit: a roster without the key
		// echoes (and digests) exactly as before.
		lines = append(lines, fmt.Sprintf("assay-config: %s=%s", scanEnvAssertedHumans,
			trustcore.EchoAssertions(c.AssertedHumans, c.AssertionUses)))
	}
	// Product config (non-ASSAY_) echoes under its own prefix via the build-tagged
	// hook; empty in the default (open-core) build.
	lines = append(lines, scanProductConfigLines(c)...)
	if len(c.UnknownKeys) > 0 {
		lines = append(lines, fmt.Sprintf("assay-config: unrecognised-keys=%s (IGNORED)",
			strings.Join(c.UnknownKeys, ",")))
	}
	for _, p := range c.Problems {
		lines = append(lines, "assay-config: REFUSED — "+p)
	}
	for _, d := range c.Dropped {
		lines = append(lines, "assay-config: DROPPED "+d)
	}
	for _, n := range c.Notices {
		lines = append(lines, "assay-config: NOTICE — "+n)
	}
	return lines
}

// scanMaskCI reports whether a CI run masks configured values. It is false inside a test binary,
// so a test running on a CI runner sees the values it planted; the masking tests set it. A built
// statusgen always masks in CI (the lint-log test runs the binary).
var scanMaskCI = !testing.Testing()

// scanMaskValues reports whether this run masks configured values in what it prints (#8360).
func scanMaskValues() bool { return scanMaskCI && trustcore.EchoRunsInCI(os.Getenv) }

// scanShownMapped is one side of a human-login map pairing (a mapped login, or the name a login
// maps to) as a CI-reachable message shows it: masked in CI, so a log never pairs a name with
// its login and a crafted record cannot read the map back out (#8360).
func scanShownMapped(v string) string {
	if scanMaskValues() && v != "" {
		return "(" + trustcore.EchoMask + ")"
	}
	return v
}

// scanProblemText joins roster problems for an error or refusal text. It is the ONE place a
// problem list becomes text (a source guard pins that): a problem quotes the offending
// configured entry, so in CI each quoted span is masked like the echo's REFUSED line (#8360).
func scanProblemText(problems []string, sep string) string {
	s := strings.Join(problems, sep)
	if scanMaskValues() {
		s = trustcore.MaskQuotedSpans(s)
	}
	return s
}

// scanShownPath is a local path as a CI-reachable message may show it: in CI the path is
// masked, because a runner's home path is host detail a public log need not carry (#8360).
func scanShownPath(p string) string {
	if scanMaskValues() {
		return "path " + trustcore.EchoMask
	}
	return p
}

// scanEchoEffectiveConfig prints the block once per run. In CI it prints the masked form
// (trustcore.MaskEchoLines): every key and line, no configured value, because a CI log is often
// public and the values are adopter identity data (#8360).
func scanEchoEffectiveConfig(w io.Writer) {
	lines := scanEffectiveConfig().EffectiveConfigLines()
	if scanMaskValues() {
		lines = trustcore.MaskEchoLines(lines)
	}
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
}

// scanRosterUnconfiguredError is the loud refusal --scan-issues emits when no
// usable roster was loaded. It never returns nil for an unconfigured roster:
// "nothing configured ⇒ nothing checked" is the one degradation this design
// exists to prevent.
func scanRosterUnconfiguredError() error {
	c := scanEffectiveConfig()
	if c.Configured() {
		return nil
	}
	detail := scanProblemText(c.Problems, "\n  - ")
	if detail == "" {
		detail = fmt.Sprintf("%s and %s are unset", scanEnvBlessLogin, scanEnvTrustedLogins)
	}
	return fmt.Errorf("the trust roster is NOT CONFIGURED, so nothing is trusted and nothing can be "+
		"blessed (fail closed):\n  - %s\nSource consulted: %s (class %s).\n"+
		"--scan-issues creates durable desk work items from GitHub issues, including issues on "+
		"PUBLIC repos that arbitrary external users can author, so it refuses to run without a "+
		"roster rather than scanning ungated.\n"+
		"Write %s / %s / %s to %s, mode 0600. This tool is WRITE CLASS: it does NOT read the "+
		"environment, so exporting those names has no effect.",
		detail, c.Source, c.Class,
		scanEnvBlessLogin, scanEnvTrustedLogins, scanEnvTrustedBotSlugs, scanConfigHomePath())
}

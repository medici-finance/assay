package deskkit

// Roster / authority configuration.
//
// WHAT MOVED AND WHY. The trust roster, the write-authorisation repo set, the
// human-name→login map and the risk-path additions used to be compiled-in
// constants naming ONE organisation. Publishing the tools means a different
// organisation must be able to name a different human — without losing the
// property the compiled-in form was providing.
//
// THE PROPERTY (P2). The source of truth lies OUTSIDE every ref the tools
// evaluate. Not a file in the work tree, not a CLI flag, not a PR-supplied
// input — nothing a pull request can author. The principle:
//
//	an escape settable by the population it constrains is not a guard. A
//	CODEOWNERS file, a .releasers file, or a list inline in this source tree
//	all live in the diff — the very PR being refused could add its own author
//	to the allowlist in the same commit. A repository Actions variable is read
//	from repository settings, is not part of any ref, and is writable only with
//	repo-admin rights. A PR cannot reach it.
//
// In CI that is a repository/organization Actions variable, surfaced to the
// process as an environment variable by the workflow. On a developer laptop the
// same property is met by a file under the config home, equally outside every
// ref.
//
// THE SPLIT BY ACTION CLASS. A locally-run tool that ACTS —
// posts, flips, dispatches, or writes a work item — must NOT consult the
// environment for the roster: a local env var is one injected sentence away from
// an agent steered by untrusted text. Such tools read the config-home file ONLY.
// A genuinely READ-ONLY tool may read env-first with a config-home fallback.
// ClassWrite is the ZERO VALUE, so the restrictive class is what a caller gets
// by forgetting to choose — the default is the safe one, not the convenient one.
//
// IS A LOCALLY-WRITTEN CONFIG FILE TRUSTED INPUT? Partly, under constraints, with
// the residual stated rather than silently taken:
//   - the loader enforces the sshd rule (below): a group/world-writable file or
//     directory, or one owned by another user, is REFUSED;
//   - no env is consulted on the write path, so the one-sentence route is closed;
//   - the effective value is echoed every run (P3), so a change is visible.
//   - RESIDUAL, recorded: a steered agent running AS the user can still write the
//     file, as it can already write any user-owned file. The compiled-in constant
//     was the only form that made that impossible, and publication requires the
//     move.
//
// FAIL-CLOSED (P1). Unset is CLOSED, not open. An absent or empty roster trusts
// nobody and blesses nobody; it never degrades to "no roster ⇒ no filtering".
// A validation problem on a trust key collapses the WHOLE configuration to
// unconfigured and records a loud reason — a partially-parsed roster is exactly
// the configured-but-empty shape this design exists to prevent. An extension key
// (extKeyNames) is the main exception: its problem is recorded on Config.Ext
// against that one key.
//
// KEEP IN SYNC with statusgen/tree/config.go. statusgen and desk-tools are
// separate Go modules that deliberately share no code (the documented-duplicate
// pattern); shared vectors bind the two READERS so the duplication cannot drift.

import (
	trustcore "github.com/medici-finance/assay/deskcore/trust"

	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The configured control surfaces. These names are FIXED: external checks set
// them by name, so renaming one silently turns those checks into assertions
// about nothing.
const (
	// EnvBlessLogin carries the SINGLE blessing authority as `login:id`. The id
	// is MANDATORY here (unlike its siblings): the blessing authority is the
	// highest-value target for login recycling, so a config author dropping the
	// id must not silently re-open it. A value containing a separator, or one
	// naming a bot/App, is refused outright.
	EnvBlessLogin = "ASSAY_BLESS_LOGIN"
	// EnvTrustedLogins carries trusted HUMAN authors, comma-separated `login[:id]`.
	EnvTrustedLogins = "ASSAY_TRUSTED_LOGINS"
	// EnvAssertedHumans carries pinned `login:id` assertions that a login ending in -bot or
	// -app is a HUMAN (deskcore/trust assert.go owns the grammar and every refusal). It
	// waives ONLY the name-shape check, ONLY on an ASSAY_TRUSTED_LOGINS or ASSAY_BLESS_LOGIN
	// entry carrying the same login AND the same id; a [bot] / app/ rendering is never
	// waivable. The loader is offline and cannot read the forge's bot flag: at load the
	// pinned id is the control. At run time a forge-marked bot still loses wherever the
	// read carries the forge's actor kind (Blessed, via ContentEvent.ForgeBot).
	EnvAssertedHumans = trustcore.HumanAssertionsKey
	// EnvTrustedBotSlugs carries trusted App slugs, comma-separated
	// `[role=]slug[:id]`. The optional `role=` prefix additionally binds a desk
	// role (reviewer / verifier / worker / desk …) to that App, which is what
	// replaces the compiled-in `<slug>[bot]` literals in the tools.
	EnvTrustedBotSlugs = "ASSAY_TRUSTED_BOT_SLUGS"
	// EnvAllowedRepos carries the write-authorisation repo set,
	// comma-separated `owner/name[:ci|:no-ci][:public|:private|:internal]`. An entry may
	// instead be a bare PATTERN `owner/*`, which admits every
	// current and future repo under that owner to IsAllowedRepo with no further
	// entry required; it carries no ci/visibility tokens. See parseConfig's
	// "allowed repos" section and config.go's allowedRepos doc comment.
	EnvAllowedRepos = "ASSAY_ALLOWED_REPOS"
	// EnvHumanLoginMap carries the human-name→login map, comma-separated
	// `name:login`.
	EnvHumanLoginMap = "ASSAY_HUMAN_LOGIN_MAP"
	// EnvOSUserLoginMap carries the OS-ACCOUNT→login map, comma-separated
	// `osuser:login`. Its ONLY consumer is the scan-override audit identity
	// (scanoverride.go's OverrideIdentity): the override row exists to name the
	// accountable ROSTER identity, and the OS account name a process runs under is
	// not a key in ASSAY_HUMAN_LOGIN_MAP (which maps the human's NAME), so a machine
	// account like a per-laptop login rendered as itself instead of the login the
	// house answers for. This key closes that gap explicitly.
	//
	// The login half must name a trusted HUMAN of the same roster (in
	// ASSAY_TRUSTED_LOGINS, never a configured App slug) — an off-roster value
	// printed unmarked would read as resolved when nothing resolved it. An OS
	// account name containing a LIST SEPARATOR (space, comma, semicolon) cannot be
	// expressed here at all and always lands on the marked fallback.
	//
	// It is an EXTENSION key, never a trust one: it labels a forensic audit row and
	// authorises nothing, so a malformed value is recorded against this one key
	// (Config.Ext) and the map reads as EMPTY — the identity falls back to a
	// clearly-marked OS-username form — rather than refusing the whole roster.
	// Unset is a complete configuration: every OS account resolves by the fallback.
	EnvOSUserLoginMap = "ASSAY_OS_USER_LOGIN_MAP"
	// EnvRiskPathTriggersExtra carries ADDITIONAL risk-path triggers,
	// comma-separated. It is ADDITIVE-ONLY: it unions onto the compiled sets and
	// there is no value syntax that drops a compiled entry. The name is
	// deliberately not ASSAY_RISK_PATH_TRIGGERS — a variable reading as "the
	// triggers" invites a replacement implementation, and a narrowing knob on a
	// security gate is a waiver waiting to be set.
	EnvRiskPathTriggersExtra = "ASSAY_RISK_PATH_TRIGGERS_EXTRA"
	// EnvRiskCallout is the adopter-executable RISK-CLASSIFICATION callout
	// (the frozen JSON in/out contract): an
	// absolute path to an executable the desk execs as `<path> classify`, feeding
	// `{"repo":"...","changedFiles":["...",...]}` on stdin and reading
	// `{"riskClassed":true|false,"reason":"..."}` from stdout. Exit 0 = answered.
	//
	// It is the SAME extension-point shape ASSAY_WRITEGUARD_CALLOUT uses (05): the
	// adopter ships an executable, not a pattern list, so the house's real
	// risk-classification triggers stay compiled and reviewed on the adopter's own
	// side of the boundary rather than becoming a config syntax this shared tool
	// has to interpret.
	//
	// TWO rules, both load-bearing:
	//
	//	ONLY-WIDENS   risk classification is the UNION of the pattern classifier and
	//	              the callout: a callout answering "not classed" can never clear
	//	              a pattern hit, and a pattern miss can never suppress a
	//	              callout's "classed". There is no removal syntax anywhere in
	//	              this seam.
	//	FAIL-CLOSED   every way the question can go unanswered — non-zero exit,
	//	              timeout, unparseable/unreadable output, a missing or
	//	              non-executable binary, an empty configured path at invocation
	//	              time — answers classed=true. A risk gate that "could not ask"
	//	              is never treated as clean.
	//
	// Unset is NOT an error and NOT a refusal: pattern-only classification, exactly
	// today's behavior (the same unset-is-complete semantics as
	// ASSAY_RISK_PATH_TRIGGERS_EXTRA).
	//
	// The path must be ABSOLUTE, for the same reason ASSAY_WRITEGUARD_CALLOUT's
	// must be: a relative path resolves against whatever directory the desk tool
	// happened to be spawned in, which is caller-influenced input choosing this
	// gate's own policy source.
	EnvRiskCallout = "ASSAY_RISK_CALLOUT"
	// EnvRepoAliases carries the repo short-label and product grouping overrides,
	// comma-separated `repo=short:product`. It is the ADOPTER half of the repo
	// taxonomy: the generic default (short = last path segment, product = repo
	// owner) is compiled into the resolver (repoalias.go), and the house short
	// names and product buckets that used to be hardwired into the boards'
	// switches live HERE instead. `repo` matches either a full `owner/name` slug
	// or a bare basename (last path segment). An empty short or product keeps the
	// generic default for THAT facet (e.g. `repo=:lambda` overrides only the
	// product). Product grouping is display-only; short labels also form dispatch
	// claim keys (repoalias.go). It is an EXTENSION key: a malformed or duplicate
	// entry does not refuse the roster. It is recorded on Config.Ext, the WHOLE
	// alias map reads as empty (the generic default, as if unset), and only a
	// component that requires assay.roster.ext.repo-aliases goes INACTIVE.
	EnvRepoAliases = "ASSAY_REPO_ALIASES"
	// EnvRepoForges is the SOURCE of "which forge serves this repo?":
	// comma-separated `owner/name=github` or `owner/name=gitlab` entries, consulted by
	// ForgeFor (forgeresolve.go) BEFORE it falls back to mapping the origin remote's host.
	// Unlike ASSAY_REPO_ALIASES (labels and grouping), this key chooses which minted
	// credential a write is performed as, so it is held to a STRICTER grammar than the
	// aliases key:
	//
	//	FULL SLUG ONLY   a bare basename is refused. A grouping override may
	//	                 reasonably collapse two orgs' same-named repos onto one label;
	//	                 collapsing them onto one CUSTODY IDENTITY is exactly the silent
	//	                 widening a forge binding must never do.
	//	NEVER PARTIAL    it is an EXTENSION key: a malformed entry, an unrecognised forge
	//	                 value, or a repo bound twice does not refuse the roster. It is
	//	                 recorded on Config.Ext, EVERY binding is dropped (ForgeFor then
	//	                 behaves as if the key were unset), and only a component that
	//	                 requires assay.roster.ext.repo-forges goes INACTIVE.
	//
	// Unset is neither an error nor a refusal: ForgeFor's remote-host fallback (and,
	// failing that, its Unverifiable refusal) is a complete answer on its own.
	EnvRepoForges = "ASSAY_REPO_FORGES"
	// EnvReleaseRepo names the repo deskrelease cuts release tags in, as a single
	// `owner/name` slug. Unset means the shipped default — the project's own public
	// home — so an adopter who has not configured anything gets byte-identical
	// behaviour to the compiled-in slug this replaces.
	//
	// It does NOT widen anything: deskrelease still passes the resolved slug through
	// IsAllowedRepo, so a configured value outside the write-authorisation set is
	// refused exactly as an out-of-set repo always was. This variable chooses WHICH
	// in-scope repo is the release home; it cannot admit one.
	EnvReleaseRepo = "ASSAY_RELEASE_REPO"
	// EnvWriteguardCallout is the ADOPTER-SUPPLIED dangerous-command callout for
	// writeguard: an absolute path to an executable the guard invokes to ask whether
	// a command is one the adopter refuses. It is the SAME extension-point shape the
	// risk classifier uses — the adopter ships an executable, not a pattern list —
	// because a pattern list in configuration is a policy the shared tool would then
	// have to interpret, and interpreting somebody else's policy is how a guard
	// acquires cases it was never designed for.
	//
	// TWO rules, and both are load-bearing:
	//
	//	ONLY-WIDENS   a callout verdict can only ADD a block. It is consulted AFTER
	//	              the compiled indicators have already answered, so there is no
	//	              value it can return that clears one of them. Unset means the
	//	              compiled generic indicators alone — exactly the shipped
	//	              behaviour, byte for byte.
	//	FAIL-CLOSED   for a write GUARD, failing closed means BLOCK. A callout that
	//	              exits non-zero, times out, cannot be executed, or prints
	//	              anything the guard does not recognise BLOCKS the command. An
	//	              adopter who configures a callout has said "ask this before you
	//	              allow"; a guard that allowed on "I could not ask" would be
	//	              answering a question nobody put to it.
	//
	// The path must be ABSOLUTE. A relative path would resolve against whatever
	// directory the hook happened to be spawned in, which is caller-influenced — the
	// one input a guard's own policy source must not depend on.
	EnvWriteguardCallout = "ASSAY_WRITEGUARD_CALLOUT"
	// EnvOutboundCallout is the DEPLOYMENT-SUPPLIED house callout of the outbound-write check
	// (outboundcallout.go, desktools-v2/11): an ABSOLUTE path to an executable that
	// OutboundCheck asks, after its compiled layers have passed a write, whether the write may
	// leave. The deployment's vocabulary lives in that executable and never in these tools.
	//
	// Unlike ASSAY_WRITEGUARD_CALLOUT, a SET key that is wrong in ANY way is not "unconfigured":
	// a malformed shape here (a relative path, a list) is carried on Config.OutboundCalloutProblem
	// and every outward write refuses, naming it. Only an UNSET key means compiled checks alone.
	EnvOutboundCallout = "ASSAY_OUTBOUND_CALLOUT"
	// EnvOutboundCalloutRequired is `public` or unset. With `public`, a write to a public or
	// unknown-visibility target REFUSES when no callout is configured. It is ALSO read straight
	// from the process environment (tightening only), because a roster that fails validation
	// collapses to unconfigured and would take this key with it.
	EnvOutboundCalloutRequired = "ASSAY_OUTBOUND_CALLOUT_REQUIRED"
	// EnvOutboundCalloutTimeout bounds one outbound-callout invocation: a Go duration from 1s to
	// 60s. Unset means DefaultCalloutTimeout (5s).
	EnvOutboundCalloutTimeout = "ASSAY_OUTBOUND_CALLOUT_TIMEOUT"
	// EnvContributorLedger names the path of the contributor-trust LEDGER: the
	// operator-side record of which external identity holds which trust tier
	// against which repository. It is read exactly like every other roster key —
	// environment over the config-home file, per ToolClass — but the ledger it
	// NAMES is a SEPARATE file the roster.env value merely points at, on the same
	// outside-every-ref discipline as the roster itself (P2): never a file in
	// this repository, and no tool writes it except the structured blessing act.
	//
	// An ABSOLUTE path to ONE file, validated the same way ASSAY_WRITEGUARD_CALLOUT
	// is: a relative path resolves against whatever directory the reading tool
	// happened to be spawned in, which is caller-influenced input choosing a
	// trust-boundary's own data source.
	//
	// FAIL-CLOSED, three-state (trusttier.go's ResolveTier). Unset, or a path that
	// does not exist, is a LEGITIMATE empty — today's bar, every identity resolves
	// `unknown` — and is never an anomaly. A configured path that cannot be read or
	// does not parse is DIFFERENT: an anomaly, announced on stderr, that still
	// resolves `unknown` — a broken ledger can only narrow what automation does,
	// never widen it. The two are distinguished in ResolveTier's returned
	// Provenance and must never be collapsed into one state.
	EnvContributorLedger = "ASSAY_CONTRIBUTOR_LEDGER"
	// EnvRosterSchema optionally pins the FORMAT version of the roster. Absent
	// means version 1, the only format that has ever existed. It exists so a
	// future format change is distinguishable from a stale file: without it, an
	// old file silently parses under new rules and the difference shows up as
	// missing trust rather than as an error.
	EnvRosterSchema = "ASSAY_ROSTER_SCHEMA"

	// EnvAllowCluster is the clusterguard operator opt-in. It is NOT a roster
	// value and is never read from here: cmd/clusterguard reads it with a direct
	// os.Getenv, because it is a per-SHELL export an operator makes deliberately
	// and a desk session must never inherit — the WRITEGUARD_SHARED_OK shape.
	//
	// It is declared and RECOGNISED here for one reason: it lives in the ASSAY_
	// namespace, and an unrecognised ASSAY_ key in roster.env draws a NOTICE (the desk
	// tools stopped refusing the whole configuration on one in #1261; statusgen still
	// does). An operator who records the opt-in in the
	// shared roster.env — a natural mistake, since that is where every other
	// ASSAY_ knob lives — would otherwise get an unknown-key NOTICE on every run.
	// Recognised and ignored is the fail-safe reading. Same
	// treatment as EnvSweepWithheldStreams below. (EnvWithheldIdentifiers used to
	// belong to this list and no longer does: since #490 it is parsed and APPLIED,
	// which is what recognised-and-ignored keys are one bug report away from being.)
	EnvAllowCluster = "ASSAY_ALLOW_CLUSTER"

	// EnvHomeRepo and EnvScanRepos are the roster values statusgen's --scan-issues
	// reads (the home repo and the scan scope). The two readers share one
	// roster.env, and an unknown key in the ASSAY_ namespace is a NOTICE here since
	// #1261 (statusgen still REFUSES the whole configuration), so deskkit RECOGNISES
	// both. EnvHomeRepo is also PARSED into Config.HomeRepo: statusgen names the home
	// repo's placeholder with the bare `issue-N.md`, and the scan-carrier lane reads the
	// same value to know which repository a bare placeholder belongs to (#7023). KEEP
	// IN SYNC with statusgen/tree/config.go.
	EnvHomeRepo  = "ASSAY_HOME_REPO"
	EnvScanRepos = "ASSAY_SCAN_REPOS"

	// EnvAuthorizedAuthors is the STATUSGEN-only rostered authorized-author set
	// (the scan-transcribe lane's R-7 clause-1 boarding predicate). deskkit does
	// not consume it — but the two readers share one roster.env, and an unknown
	// key in the ASSAY_ namespace is a NOTICE here since #1261 (statusgen still REFUSES
	// the whole configuration), so deskkit must RECOGNISE it or a roster.env that arms
	// the scan lane would draw an unknown-key NOTICE from the desk tools on every run.
	// Recognised here and otherwise ignored.
	// KEEP IN SYNC with statusgen/tree/config.go.
	EnvAuthorizedAuthors = "ASSAY_AUTHORIZED_AUTHORS"

	// EnvFormerHumanLoginMap is a STATUSGEN-only roster value: the FORMER-humans map
	// (name:login for departed humans who were confirmed at some past point), which
	// statusgen's verifier floor consults as the "confirmed historically" half of its
	// human-token exemption. deskkit does not consume it — but the two readers share
	// one roster.env, and an unknown key in the ASSAY_ namespace is a NOTICE here since
	// #1261 (statusgen still REFUSES the whole configuration), so deskkit must RECOGNISE
	// it or a roster.env that records departed humans for statusgen would draw an
	// unknown-key NOTICE from the desk tools on every run. Recognised here and otherwise
	// ignored. KEEP IN SYNC
	// with statusgen/tree/config.go.
	EnvFormerHumanLoginMap = "ASSAY_FORMER_HUMAN_LOGIN_MAP"

	// EnvChannelDriftTarget is a STATUSGEN-only roster value (the repo-relative
	// path to statusgen's --lint accepted-channel-drift register — a de-housed
	// withheld-stream path the house supplies at runtime). deskkit does not
	// consume it — but the two readers share one roster.env, and an unknown key
	// in the ASSAY_ namespace is a NOTICE here since #1261 (statusgen still REFUSES the
	// whole configuration), so deskkit must RECOGNISE it or a roster.env that arms
	// statusgen's in-house channel sweep would draw an unknown-key NOTICE from the desk
	// tools on every run. Recognised here and otherwise ignored. KEEP IN SYNC with statusgen/tree/config.go.
	EnvChannelDriftTarget = "ASSAY_CHANNEL_DRIFT_TARGET"

	// EnvDeterministicGatePatterns is a STATUSGEN-only roster value: additional
	// house-specific deterministic-gate name substrings the autonomy report merges
	// on top of its generic built-in set (a house's own build- or contract-specific
	// gate name).
	// deskkit does not consume it — but the two readers share one roster.env, and
	// an unknown key in the ASSAY_ namespace is a NOTICE here since #1261 (statusgen still
	// REFUSES the whole configuration). So deskkit must RECOGNISE it, or a roster.env that
	// configures statusgen's gate classification would draw an unknown-key NOTICE from
	// the desk tools on every run. It is recognised here and otherwise ignored. KEEP IN SYNC with
	// statusgen/tree/config.go.
	EnvDeterministicGatePatterns = "ASSAY_DETERMINISTIC_GATE_PATTERNS"

	// EnvGitLabSessionEmails is the SESSION / implementer commit-author allowlist for
	// a GitLab worktree, comma-separated EXACT emails (#643). It exists because on
	// GitLab the desk runs TWO distinct identities: the SESSION / implementer identity
	// (a real GitLab user, e.g. `qa-bot`) authors the worktree's commits under its own
	// user.name / user.email, while the role SERVICE ACCOUNT (e.g. `assay-worker-bot`)
	// is the analog of the GitHub role App and is used only for minted API writes.
	// The commit-identity preflight (preflight.go) was written for the GitHub model,
	// where the App IS the committer, so it demanded the SERVICE-ACCOUNT noreply shape
	// for the commit email and wrongly blocked the documented session actor whose
	// commit email is an ordinary user address.
	//
	// This key names the session emails the deployment TRUSTS as commit authors on a
	// GitLab worktree. It is consulted ONLY on the GitLab commit-identity path, IN
	// ADDITION to the service-account noreply shape — never on GitHub, where the
	// #638 bot-USER-id guarantee is unchanged.
	//
	// Two rules, both load-bearing:
	//
	//	ADDITIVE-ONLY  a configured session email is an ADDITIONAL accepted commit
	//	               author; it never displaces the service-account shape (a worktree
	//	               that DOES commit as the SA still passes) and never relaxes the
	//	               cross-forge rejection (a GitHub noreply address presented for a
	//	               GitLab entry still FAILS). There is no syntax here that widens
	//	               what a GitHub entry accepts.
	//	FAIL-CLOSED    UNSET is not an error and not a degraded state: it means the
	//	               service-account noreply shape is the ONLY accepted GitLab commit
	//	               email — byte-for-byte today's behaviour. An email that is neither
	//	               a configured session email NOR the service-account shape still
	//	               FAILS. The set is an EXPLICIT allowlist read from the trusted
	//	               roster (~/.config/assay), the same trust anchor every other
	//	               identity fact is read from, so an arbitrary or attacker-supplied
	//	               email cannot enter it.
	EnvGitLabSessionEmails = "ASSAY_GITLAB_SESSION_EMAILS"

	// EnvGitLabRoleEmails (ASSAY_GITLAB_ROLE_EMAILS) binds each GitLab desk role to its OWN
	// commit address — `role=email`, comma-separated (#4978). It exists because a GitLab
	// service-account noreply address embeds a group id and a per-account suffix the roster
	// does not carry, so the address cannot be constructed from the role's
	// ASSAY_TRUSTED_BOT_SLUGS entry, and ASSAY_GITLAB_SESSION_EMAILS is a flat allowlist that
	// says nothing about which address belongs to which role. Before this key the worktree
	// stamper took the allowlist's FIRST address for every role, so a cell that binds one
	// service account per role committed every role's work under one account.
	//
	// It is consumed ONLY by the worktree commit-identity stamper
	// (RoleGitLabCommitIdentity). It widens nothing: every bound address must already be one
	// the commit-identity preflight accepts (the service-account noreply shape, or an entry
	// of ASSAY_GITLAB_SESSION_EMAILS), each role must be bound to a GitLab identity, and no
	// address may be bound to two roles that are different accounts. A value that breaks any of those rules does not
	// refuse the whole roster: it disables this binding, and every GitLab role then REFUSES
	// to stamp (naming the reason) rather than falling back to a shared address. Unset is a
	// complete configuration — the session allowlist is then used only where it names an
	// address unambiguously.
	EnvGitLabRoleEmails = "ASSAY_GITLAB_ROLE_EMAILS"

	// EnvGitLabDisplayNames (ASSAY_GITLAB_DISPLAY_NAMES) is a STATUSGEN-only roster value:
	// the map from a GitLab account USERNAME to its DISPLAY name, consumed by statusgen's
	// Evidence-actor gate as the OFFLINE fallback for a GitLab verifier (#1477). A GitLab
	// commit carries the account's DISPLAY name in author_name while the roster binds the
	// USERNAME, so statusgen's `--lint` (offline, no forge access) needs a declared display
	// name to accept the bound verifier's Evidence commit. deskkit does NOT consume it — the
	// desk side resolves the committing GitLab account to its username ONLINE via the typed
	// forge (deskevidence's attribution check, GetCommit -> gitlabLoginForEmail), so it never
	// needs the declared display name. But the two readers share one ~/.config/assay/roster.env
	// and statusgen REFUSES the whole configuration on an unrecognised ASSAY_ key (the desk
	// tools only NOTICE one, since #1261), so a roster that arms the statusgen offline fallback
	// would draw an unknown-key NOTICE from the desk tools on every run unless
	// this key is RECOGNISED here. Recognised, not applied. KEEP IN SYNC with statusgen's
	// scanEnvGitLabDisplayNames.
	EnvGitLabDisplayNames = "ASSAY_GITLAB_DISPLAY_NAMES"

	// EnvStreamCap (ASSAY_STREAM_CAP) is the STATUSGEN-only per-root cap on the
	// number of active streams (attention-budget/04). statusgen consumes it (the
	// `stream-cap` --lint rule); deskkit does not — but the operator records it in
	// the SAME shared ~/.config/assay/roster.env, so it must be RECOGNISED here or a
	// roster carrying it draws an unknown-key NOTICE from the desk tools on every run
	// (an unknown ASSAY_ key is a NOTICE here since #1261; statusgen still refuses
	// one — the ASSAY_REPO_FORGES outage class). Recognised,
	// not applied. KEEP IN SYNC with statusgen/tree/config.go.
	EnvStreamCap = "ASSAY_STREAM_CAP"

	// EnvCriticalStampAuthorities (ASSAY_CRITICAL_STAMP_AUTHORITIES) is the
	// STATUSGEN-only ratified authority set for the drives critical tier's
	// stamped-security arm. statusgen consumes it; deskkit does not — but it lives
	// in the SAME shared roster.env, so it must be RECOGNISED here or the desk tools
	// print an unknown-key NOTICE on every run for a roster that configures the
	// authority set (an unknown ASSAY_ key is a NOTICE here since #1261; statusgen
	// still refuses one). Recognised, not applied. KEEP IN SYNC with
	// statusgen/tree/config.go.
	EnvCriticalStampAuthorities = "ASSAY_CRITICAL_STAMP_AUTHORITIES"

	// EnvReviewerVendor (ASSAY_REVIEWER_VENDOR) records the model VENDOR the
	// reviewer role's App runs on (verify-integrity/10). It is the reference the
	// reviewer-calibration SPOF is measured against: deskcalibrate refuses a
	// re-review whose vendor equals this value, because a same-vendor re-review of
	// a bot-approved PR measures agreement between two instances of one model, not
	// against an independent judge. deskcalibrate (cmd/deskcalibrate) CONSUMES it
	// directly via os.Getenv; parseConfig here only RECOGNISES it so a roster.env
	// carrying it draws no unknown-key NOTICE from the desk tools (an unknown ASSAY_ key
	// is a NOTICE here since #1261, and still a whole-roster refusal in statusgen, which
	// must recognise it too — the ASSAY_REPO_FORGES outage class). Documented
	// in roster.env, never written by the brief. KEEP IN SYNC with
	// statusgen/tree/config.go and the coupling vector.
	EnvReviewerVendor = "ASSAY_REVIEWER_VENDOR"

	// EnvVerifierVendor (ASSAY_VERIFIER_VENDOR) records the model VENDOR the
	// verifier role runs on (agentic-SDLC plan A9: the verifier role runs on a
	// different vendor from the worker role, and the roster records it). No desk
	// tool ENFORCES the policy today — this brief documents the setting only — so
	// it is RECOGNISED, not applied, on both readers: a roster.env carrying it must
	// neither collapse statusgen's configuration nor draw an unknown-key NOTICE from
	// the desk tools on every run. KEEP IN SYNC with
	// statusgen/tree/config.go and the coupling vector.
	EnvVerifierVendor = "ASSAY_VERIFIER_VENDOR"

	// EnvRunCredentials (ASSAY_RUN_CREDENTIALS) is the per-repo RUN-CREDENTIAL binding
	// (forge-neutral brief 14): who may start a workflow run or clear a deployment gate on a
	// repo, read by cmd/deskrun through ResolveRunCredential (runcredential.go) BEFORE any
	// token is minted. Comma-separated entries, one per repo, full `owner/name` slug only:
	//
	//	owner/name=human:<name>              a DELIBERATE refusal state — dispatching or
	//	                                     approving this repo is a human action today;
	//	                                     deskrun refuses (exit 5) naming the human
	//	owner/name=release-runner[+<shape>]  the dedicated release-runner role's credential
	//	                                     (its own App on GitHub, a pipeline trigger
	//	                                     token on GitLab); <shape> is the gate shape
	//	                                     (environment | manual-job) GitLab needs
	//
	// This key chooses WHICH credential starts a release, so it is a TRUST key, not an
	// extension key (a driver ruling): a bare basename, an unknown value, or a repo bound
	// twice lands in Config.Problems and refuses the WHOLE roster, exactly as a malformed
	// ASSAY_TRUSTED_LOGINS does — no binding survives and every desk tool refuses until it
	// is fixed. Never a partial binding. Unset is complete: no repo is bound and deskrun
	// dispatches nothing.
	EnvRunCredentials = "ASSAY_RUN_CREDENTIALS"

	// EnvVerifierPremergeRepos (ASSAY_VERIFIER_PREMERGE_REPOS) opts a repository IN to
	// pre-merge verifier runs (#7623): a verifier dispatched at an unmerged change head
	// (deskdispatch --target-change/--target-head), whose rows run unmerged code with the
	// verifier's credential. Comma-separated full `owner/name` slugs, each also on
	// ASSAY_ALLOWED_REPOS at admission. DEFAULT OFF: unset, every repository refuses a pre-merge run.
	// It widens what code runs with a credential, so it is a TRUST key: a basename, a
	// pattern or a repeated repository lands in Config.Problems and refuses
	// the WHOLE roster. It is read from the roster file only, never from the checkout
	// under test and never from a CI environment.
	EnvVerifierPremergeRepos = "ASSAY_VERIFIER_PREMERGE_REPOS"
	// EnvStrongModels names the models that count as strong. Like the pre-merge opt-in it is read
	// from the roster file only: a session must not be able to rate its own model.
	EnvStrongModels = trustcore.StrongModelsKey
	// EnvClaimStore (ASSAY_CLAIM_STORE) names where this cell keeps its DISPATCH CLAIMS:
	// `file` or `service` — one value for the cell, or comma-separated
	// `owner/name=<store>` entries for a cell whose repos genuinely differ. It is CONSUMED
	// by the claim-store resolver (claimstore.go's ResolveClaimStore), which reads it
	// directly rather than through parseConfig, and is strictly parsed by
	// parseClaimStoreKeys below: an unknown value — `forge-ref` included — is a refusal
	// that prints the two valid values. UNSET is the one-window legacy resolution to the
	// forge-ref store, under a NOTICE naming the release in which it stops resolving; a VALID
	// value naming a store this build does not ship is the same legacy resolution, under a
	// NOTICE naming that store and the release that ships it (medici-finance/assay#2753).
	// Decides which store holds the fleet's mutual exclusion, so a malformed value is a
	// refusal of the resolution, never a silent default. KEEP IN SYNC with
	// statusgen/tree/config.go and the coupling vector.
	EnvUsageDir   = "ASSAY_USAGE_DIR" // Consumed only by the local usage store.
	EnvClaimStore = "ASSAY_CLAIM_STORE"
	// EnvClaimDir (ASSAY_CLAIM_DIR) is the `file` claim store's directory: ONE absolute
	// path. Unset means `<config home>/dispatch-claims`. Consumed by the claim-store
	// resolver only. KEEP IN SYNC with statusgen's scanEnvClaimDir.
	EnvClaimDir = "ASSAY_CLAIM_DIR"
	// EnvClaimSingleHost (ASSAY_CLAIM_SINGLE_HOST) is the operator's declaration that this
	// cell's repos are dispatched from this host only. The ONLY accepted value is `yes`;
	// anything else set is a refusal. Declared, not verified. Consumed by the claim-store
	// resolver only. KEEP IN SYNC with statusgen's scanEnvClaimSingleHost.
	EnvClaimSingleHost = "ASSAY_CLAIM_SINGLE_HOST"

	// EnvEvidenceBatch (ASSAY_EVIDENCE_BATCH) is `<window>/<cap>` of an Evidence batch, such as
	// 15m/10. Consumed only by cmd/deskevidence.
	EnvEvidenceBatch = "ASSAY_EVIDENCE_BATCH"

	// The AUTO-APPROVE LANE keys (autolane.go). CONSUMED here: parseConfig lands their raw
	// values on cfg.AutoLaneRaw and ParseAutoLaneConfig validates them fail-closed. They are
	// the operator's opt-in for a narrow lane in which the reviewer App may merge a class of
	// PRs with no per-merge human act, so the loader holds them to the strictest reading this
	// file has:
	//
	//	ABSENT IS CLOSED  all four unset is the shipped state and means the lane is CLOSED —
	//	                  there is no default value for any of them that opens it. Any
	//	                  subset set without the rest is a refusal, never a partial lane.
	//	FAIL-CLOSED       a malformed value refuses the LANE (never the roster: the trust
	//	                  surface is untouched by a bad lane key), and a refused lane
	//	                  admits nothing, ejects nothing and merges nothing.
	//	FILE-ONLY         the lane acts, so its keys are read from the config-home file and
	//	                  never from the environment (they are deliberately absent from
	//	                  readRawConfig's environment key list).
	//
	// EnvAutoApproveAreas is comma-separated `<owner>/<repo>:<glob>:<login>` entries — one
	// glob per entry, the login naming the human who opted that area in.
	// EnvAutoApproveEjectLine is the integer score line (a score ABOVE it ejects).
	// EnvAutoApproveFPYFloor is the decimal first-pass-yield floor for the kill signal.
	// EnvAutoApproveDailyCap is the integer per-repo, per-UTC-day lane merge cap.
	// statusgen recognises all four and consumes none. KEEP IN SYNC with
	// statusgen/tree/config.go and the coupling vector.
	EnvAutoApproveAreas     = "ASSAY_AUTOAPPROVE_AREAS"
	EnvAutoApproveEjectLine = "ASSAY_AUTOAPPROVE_EJECT_LINE"
	EnvAutoApproveFPYFloor  = "ASSAY_AUTOAPPROVE_FPY_FLOOR"
	EnvAutoApproveDailyCap  = "ASSAY_AUTOAPPROVE_DAILY_CAP"

	// EnvAutoApproveSignOffThread names the ONE thread (an issue or PR number in the rulings
	// register's repo) the lane's acceptance comment must sit on. It is OPTIONAL in the loader's
	// sense only: it is not one of the four keys whose partial presence refuses the lane, and
	// absent it leaves the lane loaded — but the enactment gate then reads could-not-check, so
	// an unset thread can never enact anything. A value that is set but is not a positive
	// integer refuses the lane. Same FILE-ONLY reading as the four. statusgen recognises it and
	// consumes nothing. KEEP IN SYNC with statusgen's scanEnvAutoApproveSignOffThread and the
	// coupling vector.
	EnvAutoApproveSignOffThread = "ASSAY_AUTOAPPROVE_SIGNOFF_THREAD"

	// EnvStampTrustedLogins (ASSAY_STAMP_TRUSTED_LOGINS) is the STAMP-AUTHORITY ALLOWANCE
	// (#336): the trusted HUMAN logins whose standing application of a dispatched-*
	// label the model-floor's actor check honours IN ADDITION TO the bound dispatcher
	// slugs. Comma-separated `login[:id]`, the same grammar as ASSAY_TRUSTED_LOGINS. It exists because a legitimately dispatched PR whose stamp was
	// applied by a trusted human (an attended, hand-run dispatch) read Indeterminate and was
	// refused a verdict; the human ruling on #336 widened the actor check to those logins —
	// gated behind THIS explicit roster key, never a silent default over the whole
	// trusted-login set.
	//
	// Three rules, all load-bearing:
	//
	//	EXPLICIT ONLY    UNSET is a complete configuration and means the allowance is EMPTY:
	//	                 only the dispatcher slugs vouch. Membership in ASSAY_TRUSTED_LOGINS
	//	                 alone confers NO stamp authority — the widening is always a separate,
	//	                 deliberate roster act.
	//	NEVER CREATES    every entry must ALSO appear in ASSAY_TRUSTED_LOGINS (the allowance
	//	TRUST            widens stamp authority for an already-trusted login; it never makes
	//	                 an untrusted login trusted). An entry that names a login the
	//	                 trusted-human set does not carry — or one that renders as a
	//	                 bot/App account (App identities get authority through a role=
	//	                 binding in ASSAY_TRUSTED_BOT_SLUGS, never here) — refuses the WHOLE
	//	                 configuration like any other roster error.
	//	FAIL-CLOSED      an unconfigured roster vouches for nobody, exactly as before; the
	//	                 reader (IsStampAuthorityLogin) derives the set from the parsed
	//	                 config, and write-class tools read it from the config-home FILE only
	//	                 (the same ClassWrite rule as the rest of the trust surface).
	//
	// CONSUMED here: parseConfig lands it on cfg.StampLogins. statusgen recognises it and
	// consumes nothing. KEEP IN SYNC with statusgen/tree/config.go and the coupling vector.
	EnvStampTrustedLogins = "ASSAY_STAMP_TRUSTED_LOGINS"
)

// autoLaneKeys is the four auto-approve lane keys, in one place, so parseConfig's
// pass-through and the lane's own parser cannot disagree about which keys are the lane's.
func autoLaneKeys() []string {
	return []string{EnvAutoApproveAreas, EnvAutoApproveEjectLine, EnvAutoApproveFPYFloor, EnvAutoApproveDailyCap}
}

// autoLaneRawKeys is every key parseConfig passes through to the lane parser raw: the four
// required keys plus the sign-off thread.
func autoLaneRawKeys() []string {
	return append(autoLaneKeys(), EnvAutoApproveSignOffThread)
}

// knownRosterKeys is the ASSAY_-namespace roster SCHEMA these tools speak: every
// key parseConfig recognises. It is a function rather than a literal inside
// parseConfig so a test can read the set without re-deriving it, and so the set
// can be bound to statusgen's twin (scanKnownRosterKeys) over the shared vector
// file statusgen/testdata/roster_coupling.json.
//
// WHY THE BINDING EXISTS. Both binaries read the SAME ~/.config/assay/roster.env.
// statusgen REFUSES the whole configuration on an ASSAY_ key it does not recognise;
// this reader did too until #1261, and now records a NOTICE instead (see the comment
// in parseConfig). The per-key comments above record why each key was registered:
// the desk tools print a NOTICE for a key they do not recognise, and statusgen
// still refuses the whole configuration on one. So a key deskkit knows and statusgen
// does not still makes a roster that is valid and REQUIRED for one tool a total
// refusal for the other, with no roster edit able to satisfy both; the reverse
// (a statusgen key deskkit does not know) is only a NOTICE on every desk-tool run.
// That is not hypothetical:
// ASSAY_REPO_FORGES is the only way the desk verbs resolve a repo to a forge, and
// while statusgen did not recognise it, a roster carrying it took the whole
// --scan-issues intake lane down.
//
// RECOGNITION IS NOT CONSUMPTION. Listing a key here settles one thing only: it
// draws no unknown-key NOTICE here and no refusal in statusgen. What reads it is a
// separate question with three answers —
// parseConfig below, some other site through a direct os.Getenv, or the OTHER
// binary and not this one at all. Each entry's own comment says which. Adding a
// key here does NOT make deskkit consume it.
//
// Keys OUTSIDE the ASSAY_ namespace are not listed and never refuse: they are
// legitimate co-tenants in the same file and are echoed as UnknownKeys.
func knownRosterKeys() []string { return trustcore.KnownRosterKeys() }

// rosterSchemaVersion is the format version this build speaks.
const rosterSchemaVersion = "1"

// configHomeFile is the local source of truth: a dotenv-style file carrying the
// same variable names the CI transport uses. It lives under the config home,
// which is outside every ref the tools evaluate (P2's local expression).
const configHomeFile = "~/.config/assay/roster.env"

// ToolClass is how the loader learns what its caller is allowed to read from.
type ToolClass int

const (
	// ClassWrite is the ZERO VALUE and the default for every locally-run tool:
	// the roster is read from the config-home file ONLY, never from the
	// environment. All four current locally-run tools (deskpost, issueboard,
	// verifyloop, statusgen --scan-issues) are this class — scan-issues WRITES
	// placeholder files that reach Next-up, and verifyloop renders and dispatches
	// prompts; neither is a read view. Any locally-run tool defaults here.
	ClassWrite ToolClass = iota
	// ClassCI is for a process running inside a CI job, where the environment IS
	// the repository/organization Actions variable transport and no config home
	// exists. The config-home file is not consulted.
	ClassCI
	// ClassReadOnly is env-first with a config-home fallback. It is available to a
	// future genuinely READ-ONLY tool. No current tool uses it, on purpose.
	ClassReadOnly
)

func (c ToolClass) String() string {
	switch c {
	case ClassCI:
		return "ci"
	case ClassReadOnly:
		return "read-only"
	default:
		return "write"
	}
}

// RepoAlias is one repo's short-label and product override, parsed from an
// ASSAY_REPO_ALIASES entry. An empty field keeps the generic default for THAT
// facet (short = last path segment, product = repo owner). See repoalias.go for
// the resolver that unions this over the generic default.
type RepoAlias struct {
	Short   string
	Product string
}

// Identity is a login (in its rendered form, lowercased) with its PERMANENT
// numeric GitHub id. Logins can be recycled — an account is deleted and the
// login re-registered by an attacker — so wherever a surface carries the numeric
// id it must be compared alongside the login. ID 0 means "not pinned".
type Identity struct {
	Login string
	ID    int64
}

// Config is one fully-parsed, validated configuration. A Config with a non-empty
// Problems slice carries NOTHING else: validation failure collapses the whole
// configuration to unconfigured rather than admitting a half-parsed roster.
type Config struct {
	Class  ToolClass
	Source string

	// Bless is the single blessing authority. Zero value = unconfigured.
	Bless Identity
	// Humans maps a lowercased human login to its pinned id (0 = unpinned).
	Humans map[string]int64
	// StampLogins is the STAMP-AUTHORITY ALLOWANCE parsed from
	// ASSAY_STAMP_TRUSTED_LOGINS (#336): the lowercased trusted-human logins whose
	// standing application of a dispatched-* label the model-floor's actor check honours
	// in addition to the bound dispatcher slugs. Every entry is also in Humans — the
	// allowance never creates trust, it widens stamp authority for logins already
	// trusted. Empty when unset, and that is a complete configuration: only the
	// dispatcher slugs vouch. Read through IsStampAuthorityLogin, never directly.
	StampLogins map[string]int64
	// Bots maps a lowercased GitHub App slug to its BOT USER id (0 = unpinned). It
	// carries GITHUB entries only — the github-slug-keyed shape trust.go's GitHub
	// paths read. A GitLab identity lives in BotIdents (and its username in Logins),
	// never here, so a github-slug lookup never resolves a GitLab account by accident.
	Bots map[string]int64
	// BotIdents maps a lowercased slug-or-login to its full forge-qualified identity
	// (forge, inferred flag, id). It is the source of truth for every forge-aware
	// consumer — the commit-identity check, the role commit identity, the
	// forge-agreement gate — while Bots/Logins remain the flat views the pre-existing
	// GitHub trust paths read. See forgeidentity.go.
	BotIdents map[string]BotIdentity
	// RoleBots maps a desk role ("reviewer") to its App slug-or-login.
	RoleBots map[string]string
	// Logins is the set of ACCEPTED rendered login forms, lowercased: each human
	// login verbatim, and each App slug in BOTH GitHub renderings. The BARE slug
	// is deliberately absent — App slugs and usernames live in separate GitHub
	// namespaces, so a plain user account named after a slug could otherwise
	// spoof a desk identity.
	Logins map[string]bool

	Repos       map[string]repoPolicy
	HumanLogins map[string]string
	// OSUserLogins maps a LOWERCASED OS account name to the roster login the
	// scan-override audit identity resolves to (ASSAY_OS_USER_LOGIN_MAP). Empty
	// when unset OR when the value was malformed — an audit-identity label
	// degrades to its clearly-marked fallback, it never refuses the roster and
	// never blocks the audit write. Read through resolveOverrideWho
	// (scanoverride.go), never directly.
	OSUserLogins map[string]string
	RiskExtra    []string

	// RiskCallout is the configured risk-classification callout path
	// (EnvRiskCallout), empty when unset. Empty means pattern classification only
	// — the shipped behavior, byte for byte.
	RiskCallout string

	// RepoAliases are the repo short-label and product overrides parsed from
	// ASSAY_REPO_ALIASES, keyed by full `owner/name` slug OR bare basename. The
	// resolver (repoalias.go) consults this on top of the generic default; an
	// empty facet keeps the default. Product grouping is display-only; short
	// labels also form dispatch claim keys.
	RepoAliases map[string]RepoAlias

	// RepoForges is the configured forge binding parsed from ASSAY_REPO_FORGES, keyed by
	// the LOWERCASED full `owner/name` slug (a bare basename is refused at parse time, so
	// no basename key ever lands here). The value is "github" or "gitlab". ForgeFor
	// (forgeresolve.go) consults this FIRST, before its remote-host fallback. Empty when
	// unset — that is a complete configuration, not a degraded one.
	RepoForges map[string]string

	// RunCredentials is the per-repo run-credential binding parsed from
	// ASSAY_RUN_CREDENTIALS, keyed by the LOWERCASED full `owner/name` slug. Empty when
	// unset or invalid — every repo then reads as unbound. Read through
	// ResolveRunCredential (runcredential.go), never directly.
	RunCredentials map[string]RunCredential

	// PremergeRepos is the pre-merge verifier opt-in parsed from
	// ASSAY_VERIFIER_PREMERGE_REPOS, keyed by the LOWERCASED full `owner/name` slug.
	// Empty when unset or invalid — every repository then refuses a pre-merge run.
	// Read through VerifierPremergeOptedIn (verifierhead.go), never directly.
	PremergeRepos map[string]bool

	// StrongModels are the models a verifier may be called strong for. Empty means none.
	StrongModels trustcore.Models

	// ReleaseRepo is the configured release home (EnvReleaseRepo), empty when
	// unset — the consumer applies its own shipped default, so "unset" and
	// "configured to the default" are the same behaviour rather than two states
	// this struct has to distinguish.
	ReleaseRepo string

	// HomeRepo is the configured home repo (EnvHomeRepo): the ONE owner/name whose
	// issues statusgen's scanner names with the bare `issue-N.md` placeholder. Empty
	// when unset or not an owner/name slug — then no repository owns the bare name,
	// exactly as statusgen gives no repo the bare filename without it.
	HomeRepo string

	// WriteguardCallout is the absolute path of the adopter's writeguard callout
	// (EnvWriteguardCallout), empty when unset. Empty means the compiled generic
	// indicators alone — see the const's ONLY-WIDENS note.
	WriteguardCallout string

	// OutboundCallout is the absolute path of the deployment's outbound-write callout
	// (EnvOutboundCallout), empty when unset OR when the value's shape was wrong (then
	// OutboundCalloutProblem says so and writes REFUSE rather than skip).
	OutboundCallout string
	// OutboundCalloutRequired is true when the roster states REQUIRED=public
	// (EnvOutboundCalloutRequired). The process environment can additionally require it.
	OutboundCalloutRequired bool
	// OutboundCalloutRequiredInvalid is true when the roster's REQUIRED value was set to
	// something other than `public`: it still requires (the strictest reading), and the echo
	// says it is invalid rather than presenting it as `public`.
	OutboundCalloutRequiredInvalid bool
	// OutboundCalloutTimeout is the configured bound, zero when unset (the default applies).
	OutboundCalloutTimeout time.Duration
	// OutboundCalloutProblem is non-empty when one of the three keys was SET and malformed.
	// It never refuses the roster; it makes the outbound check refuse, because a configured
	// callout is never skipped (outboundcallout.go).
	OutboundCalloutProblem string

	// ContributorLedgerPath is the absolute path of the operator-configured
	// contributor-trust ledger (EnvContributorLedger), empty when unset. Empty is
	// a COMPLETE, legitimate configuration — see the const's FAIL-CLOSED note —
	// and is read through trusttier.go's ResolveTier, never directly.
	ContributorLedgerPath string

	// WithheldIdentifiers is the normalised withheld register set parsed from
	// ASSAY_WITHHELD_IDENTIFIERS — the stream slugs and brief ids the public-repo
	// self-containment scan (selfcontain.go) refuses in an outward body. Nil when
	// unset, which is a COMPLETE adopter configuration and not a degraded one: the
	// scan's register category degrades to a NOTICE and every other category runs.
	//
	// Read through deskkit.WithheldIdentifiers(), never off this field directly —
	// that accessor is where the environment override lives. Landing it here at all
	// is #490's fix: the key was recognised by the parser but only ever read from
	// the environment, so a roster-configured value loaded clean and was then never
	// applied.
	WithheldIdentifiers []string

	// GitLabSessionEmails is the normalised SESSION / implementer commit-author
	// allowlist parsed from ASSAY_GITLAB_SESSION_EMAILS (#643): the exact commit
	// emails accepted as a session identity on a GitLab worktree, IN ADDITION to the
	// role service-account noreply shape. Lowercased, trimmed, empties dropped; nil
	// when unset — which is a COMPLETE configuration (the service-account shape is
	// then the only accepted GitLab commit email, byte-for-byte the pre-#643
	// behaviour), not a degraded one. Read through GitLabSessionEmailAllowed(); it is
	// consulted ONLY on the GitLab commit-identity path, never on GitHub.
	GitLabSessionEmails []string

	// GitLabRoleEmails is the parsed ASSAY_GITLAB_ROLE_EMAILS binding (#4978): lowercased
	// role → lowercased commit address. Nil when unset or when the value is invalid; in the
	// invalid case GitLabRoleEmailsProblem names why, and every GitLab role refuses to
	// stamp rather than falling back to a shared address. Read through
	// RoleGitLabCommitIdentity only.
	GitLabRoleEmails        map[string]string
	GitLabRoleEmailsProblem string

	// RepoPatterns is the sorted, de-duplicated set of owner/* PATTERN entries parsed
	// out of ASSAY_ALLOWED_REPOS (extended to configuration: an entry
	// shaped "owner/*" instead of "owner/name"). Each element is the bare owner half
	// ("medici-finance", never "medici-finance/*"). It widens ONLY IsAllowedRepo
	// (config.go) — Repos (above), CIRequired, RepoVisibility and AllowedRepos all stay
	// explicit-only, exactly as they did under the compiled-in org-default this
	// generalises. See config.go's allowedRepos doc comment for the full property.
	RepoPatterns []string

	// ScanRepos is the intake SCAN scope (ASSAY_SCAN_REPOS): the owned-repo set the
	// issue lane READS. It is a distinct set from Repos (the WRITE boundary,
	// ASSAY_ALLOWED_REPOS) on purpose — see EnvScanRepos. issueboard's ownedRepos
	// reads it; statusgen's scanRepos reads the identical key, which is what now
	// keeps the desk's read surface and the scanner's write surface from drifting
	// (ownedrepos_coupling_test.go) — one roster value, not two hand-synced lists.
	ScanRepos []string

	// AutoLaneRaw carries the RAW values of the auto-approve lane keys that were set
	// (EnvAutoApprove*: the four required keys and the sign-off thread), exactly as the source gave them. parseConfig does not validate
	// them — a malformed lane key must close the LANE, not the whole trust roster — and
	// ParseAutoLaneConfig (autolane.go) is the one place they are read and judged. Nil or
	// empty means every lane key is absent: the lane is CLOSED.
	AutoLaneRaw map[string]string

	// UsageDir is the optional local usage store directory, validated by UsageStoreDir.
	UsageDir string

	// EvidenceBatch is the raw value of EnvEvidenceBatch, validated by cmd/deskevidence.
	EvidenceBatch string

	// UnknownKeys are keys present in the source that this version does not
	// recognise, sorted. They are ECHOED, never applied — but only for a key
	// OUTSIDE the ASSAY_ namespace (a legitimate co-tenant in the same file, per
	// knownRosterKeys' doc comment). A key INSIDE the ASSAY_ namespace that this
	// version does not recognise is NOT added here: it is recorded in Notices
	// (unknownAssayKeyNotice) and does not refuse the configuration (#1261).
	// A recognised key's bad VALUE is unaffected: a trust key's still refuses,
	// an EXTENSION key's is recorded per key — see Ext, below.
	UnknownKeys []string

	// AssertedHumans is the parsed ASSAY_ASSERTED_HUMANS set (lowercased login → pinned id),
	// and AssertionUses records, per asserted login, which keys' entries the waiver applied
	// to. Both render in the echo, so every waiver is visible in the run and its digest.
	AssertedHumans trustcore.HumanAssertions
	AssertionUses  map[string][]string

	// Dropped is set only on a REFUSED configuration: one line per ASSAY_ key that carried a
	// value and was not applied, with the reason (trustcore.DroppedKeys). A refused roster
	// still loads nothing; this only names what the refusal discarded.
	Dropped []string

	// Notices names single ENTRIES that were not applied without refusing the configuration —
	// an unrecognised key in the ASSAY_ namespace (unknownAssayKeyNotice, #1261) and an
	// ASSAY_HUMAN_LOGIN_MAP entry whose name half contains a space
	// (trustcore.SpacedNameNotice). Each renders as an `assay-config: NOTICE` line and forces
	// the full echo, so a dropped entry is never silent.
	Notices []string

	// Ext carries the per-key OUTCOME of every extension key this loader
	// validates (rosterconfig.go's TRUST/EXTENSION split, this brief),
	// keyed by its canonical `assay.roster.ext.<name>` catalogue name (see
	// ExtKeyName) — never by the ASSAY_ variable. Unlike Problems, an entry
	// here with Status == ExtInvalid does NOT refuse the configuration: the
	// key's own field stays at its zero/unset value and activation.go is what
	// turns an invalid entry into "the components that require it are
	// INACTIVE" (the component-manifest spec §6.1). A key absent from this map was
	// never inspected at all (present only as a defensive default; every
	// extension key this loader recognises populates an entry, ExtUnset when
	// the ASSAY_ variable was empty or missing).
	Ext map[string]ExtKeyResult

	// Problems are the loud, human-readable reasons the TRUST surface refused
	// (ASSAY_BLESS_LOGIN, ASSAY_TRUSTED_LOGINS, ASSAY_TRUSTED_BOT_SLUGS,
	// ASSAY_ALLOWED_REPOS, ASSAY_HUMAN_LOGIN_MAP — the component-manifest spec §6.2's
	// "trust surface does not change" — and ASSAY_RUN_CREDENTIALS, which chooses the
	// credential a desk write runs as). Extension-key problems never land here: see Ext.
	Problems []string
}

// ExtKeyStatus is one extension key's validation outcome — distinct from the
// trust surface's binary configured/refused. An extension key can be
// legitimately UNSET (a complete, shipped configuration on its own — see each
// Env* extension constant's doc comment: "unset is neither an error nor a
// refusal"), successfully parsed (OK), or present but malformed (INVALID).
// Only INVALID ever deactivates a component that requires the key
// (the component-manifest spec §6.1); OK and UNSET both resolve it.
type ExtKeyStatus string

const (
	ExtUnset   ExtKeyStatus = "unset"
	ExtOK      ExtKeyStatus = "ok"
	ExtInvalid ExtKeyStatus = "invalid"
)

// ExtKeyResult is one extension key's recorded outcome: the status, and — for
// ExtInvalid only — the human-readable reason (the same text that, before
// this brief, would have collapsed the WHOLE configuration via
// Problems).
type ExtKeyResult struct {
	Status ExtKeyStatus
	Reason string
}

// extKeyNames maps each extension ASSAY_ variable this loader validates or
// recognises to its canonical `assay.roster.ext.<name>` manifest key
// (components/KEYS.md) — the name activation.go and a component.yaml's
// `inject` entries use. ASSAY_REPO_FORGES is validated here (see parseConfig)
// but not yet catalogued in components/KEYS.md, whose brief-00 catalogue lists
// only the five keys the docs/adopting-assay.md §2 inventory names at the time
// brief 00 landed; it is included here so a future manifest that injects
// `assay.roster.ext.repo-forges` resolves against a REAL per-key result rather
// than one this loader never populates. ASSAY_CHANNEL_DRIFT_TARGET is
// STATUSGEN-only (recognised, never parsed, here — see its const comment): its
// status can only ever be ExtOK (present) or ExtUnset (absent), never
// ExtInvalid. ASSAY_HOME_REPO is parsed as one owner/name slug (Config.HomeRepo)
// and reads ExtInvalid when it is not one. ASSAY_RUN_CREDENTIALS is deliberately ABSENT: it chooses
// which credential a desk write runs as, so it is a trust key whose problems
// refuse the whole roster (a driver ruling). extcatalogue_test.go pins this
// catalogue to a committed allow-list and fails on any trust key reaching it.
var extKeyNames = map[string]string{
	EnvRiskCallout:        "risk-callout",
	EnvWriteguardCallout:  "writeguard-callout",
	EnvRepoAliases:        "repo-aliases",
	EnvReleaseRepo:        "release-repo",
	EnvScanRepos:          "scan-repos",
	EnvRepoForges:         "repo-forges",
	EnvChannelDriftTarget: "channel-drift-target",
	EnvHomeRepo:           "home-repo",
	// ASSAY_OS_USER_LOGIN_MAP labels a forensic audit row and authorises nothing,
	// so it is an extension key: a malformed value empties the map (the identity
	// falls back to its clearly-marked OS-username form) and is recorded here,
	// never a whole-roster refusal.
	EnvOSUserLoginMap: "os-user-login-map",
	// A void entry in ASSAY_STRONG_MODELS makes one model less strong, so it costs that entry alone.
	EnvStrongModels: "strong-models",
}

// ExtKeyName resolves an ASSAY_-namespace extension variable to the canonical
// `assay.roster.ext.<name>` manifest key. ok is false for a variable this
// loader does not treat as an extension key (a trust key, a co-tenant key
// outside the ASSAY_ namespace, or a name not in the catalogue at all).
func ExtKeyName(env string) (name string, ok bool) {
	name, ok = extKeyNames[env]
	return
}

// extAccumulator collects ONE extension key's validation outcome while
// parseConfig walks its value. Unlike the trust-surface `bad` closure, calling
// bad here never touches `problems` and never aborts the load: it only marks
// this ONE key invalid for Config.Ext (this brief's split). The FIRST
// problem observed is the one kept — a list-shaped key with several malformed
// entries would otherwise carry N near-duplicate reasons for what is, from an
// activation perspective, one invalid key.
type extAccumulator struct {
	invalid bool
	reason  string
}

func (e *extAccumulator) bad(format string, a ...any) {
	if !e.invalid {
		e.invalid = true
		e.reason = fmt.Sprintf(format, a...)
	}
}

// recordExt lands one extension key's outcome onto cfg.Ext, keyed by its
// canonical `assay.roster.ext.<name>`. raw is the value the key held in the
// source (untrimmed is fine — only emptiness after trimming distinguishes
// unset from set).
func recordExt(cfg *Config, env string, raw string, acc extAccumulator) {
	name, ok := ExtKeyName(env)
	if !ok {
		return
	}
	if cfg.Ext == nil {
		cfg.Ext = map[string]ExtKeyResult{}
	}
	switch {
	case acc.invalid:
		cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}
	case strings.TrimSpace(raw) == "":
		cfg.Ext[name] = ExtKeyResult{Status: ExtUnset}
	default:
		cfg.Ext[name] = ExtKeyResult{Status: ExtOK}
	}
}

// Configured reports whether a usable roster was loaded. Unset, empty, or
// refused all answer false, and every trust decision is false in that state.
func (c Config) Configured() bool {
	return len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0
}

var (
	cfgMu    sync.Mutex
	cfgClass ToolClass
	cfgOnce  bool
	cfgValue Config
)

// InCI reports whether this process is running inside a GitHub Actions job.
//
// GITHUB_ACTIONS=true is set by the runner itself and is the documented signal.
// It is forgeable by anything that can already set this process's environment,
// which is why it is NOT sufficient on its own — see ClassForTool.
func InCI() bool { return strings.EqualFold(strings.TrimSpace(os.Getenv("GITHUB_ACTIONS")), "true") }

// ClassForTool resolves the class a tool must load with. It is the ONE place the
// CI transport is selected, and every main calls it rather than choosing a class
// by hand.
//
// WHY THIS EXISTS (a correctness review). SetToolClass had no
// caller anywhere in the tree and statusgen had no setter at all, so every tool was
// ClassWrite and ClassWrite never reads the environment. Actions variables arrive AS
// environment variables — so the repository/organization variables the paired
// consumer PR documents reached no code at all. The configuration route was
// unreachable, and the concrete consequence was a red `statusgen --lint` on every
// consumer PR once the pin bumped.
//
// TWO conditions, and both are load-bearing:
//
//	ciEligible  a per-tool property of what the tool DOES with the roster. It is
//	            false for every tool that ACTS on it — posts, flips, dispatches,
//	            writes a work item — regardless of where it runs. Those tools are
//	            locally run and stay file-only, so the split-by-action-
//	            class ruling is untouched: no acting tool gains an env route here.
//	InCI()      the runner signal.
//
// RESIDUAL, stated rather than taken silently. A steered agent running locally as
// the user can export GITHUB_ACTIONS=true alongside a hostile roster and reach the
// env path — but ONLY for a ci-eligible tool, and the eligible set is deliberately
// limited to report/lint paths. No write authorisation, no flip, no blessing, and
// no queue admission is reachable this way, because every tool holding those is
// ciEligible=false and refuses the environment unconditionally. That is a smaller
// residual than the one the package comment already records for the config file
// itself.
//
// One correction to an earlier draft, which said the eligible paths "grant nothing".
// They grant nothing DIRECTLY, but they are not decision-neutral: the human-login
// map (ASSAY_HUMAN_LOGIN_MAP) is consulted only to ACCEPT, so a non-empty map
// arriving through the environment is strictly wider than no map. In THIS module
// the map has no gate-clearing consumer; in statusgen it clears THREE — the verifier
// floor, the register human-authorisation check, and `--corroborate`'s stamp check
// (whose exit status it flips). Do not restore the phrase "the
// environment cannot widen a decision" to either copy: it is measurably false for a
// non-empty map, and a reader relies on this note.
//
// The parser rejects a bot/App/shared-agent LOGIN in this map (looksLikeBot),
// mirroring the ASSAY_BLESS_LOGIN rule and the statusgen copy so the two readers stay
// byte-identical on the same file. This module has no gate-clearing consumer of the
// map, but the check stays here for that agreement — do not drop it as dead.
func ClassForTool(ciEligible bool) ToolClass {
	if ciEligible && InCI() {
		return ClassCI
	}
	return ClassWrite
}

// SetToolClass declares the calling tool's action class. It must be called
// before any trust decision; not calling it leaves ClassWrite, the restrictive
// default. Changing the class discards any cached configuration.
func SetToolClass(c ToolClass) {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	cfgClass = c
	cfgOnce = false
}

// ReloadConfig discards the cached configuration so the next read re-parses.
func ReloadConfig() {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	cfgOnce = false
}

// EffectiveConfig returns the process's configuration, loading it on first use.
func EffectiveConfig() Config {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	if !cfgOnce {
		cfgValue = LoadConfig(cfgClass)
		cfgOnce = true
	}
	return cfgValue
}

// LoadConfig reads and validates the configuration for class, without touching
// the process cache. It never returns an error: an unreadable, absent or invalid
// configuration is an UNCONFIGURED one with Problems recorded, because every
// caller of this package has to fail closed on that state anyway and an error
// return invites a caller that logs and continues.
func LoadConfig(class ToolClass) Config {
	vals, source, problems := readRawConfig(class)
	cfg := parseConfig(class, source, vals)
	if len(problems) > 0 {
		// A source-level problem (bad permissions, unreadable file) refuses
		// everything: see the fail-closed note in the package comment.
		all := append(problems, cfg.Problems...)
		return Config{Class: class, Source: source, Problems: all, Dropped: trustcore.DroppedKeys(vals, all)}
	}
	return cfg
}

// readRawConfig resolves the raw key→value pairs for class. It returns the
// values, a human-readable source description for the echo, and any source-level
// problems (which refuse the whole configuration).
func readRawConfig(class ToolClass) (map[string]string, string, []string) {
	keys := []string{
		EnvBlessLogin, EnvTrustedLogins, EnvTrustedBotSlugs,
		EnvAllowedRepos, EnvHumanLoginMap, EnvOSUserLoginMap, EnvRiskPathTriggersExtra,
		EnvRiskCallout, EnvRepoAliases, EnvRepoForges, EnvReleaseRepo, EnvWriteguardCallout,
		EnvOutboundCallout, EnvOutboundCalloutRequired, EnvOutboundCalloutTimeout,
		EnvContributorLedger, EnvRosterSchema, EnvStampTrustedLogins,
		EnvClaimStore, EnvClaimDir, EnvClaimSingleHost, EnvUsageDir, EnvAssertedHumans,
	}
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
	case ClassCI:
		// The environment IS the Actions-variable transport here. The config home
		// is not consulted: a CI runner has none, and reading one would make the
		// runner's filesystem a second, unreviewed source of truth.
		return fromEnv(), "environment (repository/organization Actions variables)", nil

	case ClassReadOnly:
		file, path, ferr := readConfigFile()
		m := fromEnv()
		src := "environment"
		if ferr == nil {
			for k, v := range file {
				if _, ok := m[k]; !ok {
					m[k] = v
				}
			}
			src = "environment, then " + path
		}
		// A read-only tool does not refuse on a bad config file: env may have
		// supplied everything. The problem is still surfaced by the echo.
		var probs []string
		if errors.Is(ferr, ErrCellIdentityHome) {
			// Never answered from the environment instead: the marker refusal fails closed.
			return nil, "config file " + path + " (refused)", []string{ferr.Error()}
		}
		if ferr != nil && !os.IsNotExist(ferr) {
			probs = nil // recorded via source, never fatal for a read-only caller
			src = "environment (config file unusable: " + ferr.Error() + ")"
		}
		return m, src, probs

	default: // ClassWrite
		// NO ENVIRONMENT READ. This is the whole point of the split: a write-class
		// tool steered by injected text must not be able to reach the roster
		// through an env var. TestWriteToolsRefuseEnvRoster pins it.
		file, path, ferr := readConfigFile()
		if ferr != nil {
			if errors.Is(ferr, ErrCellIdentityHome) {
				return nil, "config file " + path + " (refused)", []string{ferr.Error()}
			}
			if os.IsNotExist(ferr) {
				return nil, "config file " + path + " (absent)", []string{fmt.Sprintf(
					"no roster configured: %s does not exist. Write-class tools read the roster "+
						"ONLY from this file — the environment is deliberately not consulted, so "+
						"exporting %s has no effect. Create it with 0600 permissions.",
					path, EnvTrustedLogins)}
			}
			return nil, "config file " + path + " (unusable)", []string{fmt.Sprintf(
				"refusing to load the roster from %s: %v", path, ferr)}
		}
		return file, "config file " + path, nil
	}
}

// ConfigHomePath is the resolved path of the local config file.
func ConfigHomePath() string { return expandHome(configHomeFile) }

// readConfigFile parses the config-home file after enforcing the sshd rule on it
// and on its directory.
func readConfigFile() (map[string]string, string, error) {
	path := ConfigHomePath()
	// A peer cell's window: the roster is read only from the cell's own config home, proven
	// first, before any file is opened (cellidentity.go).
	if err := CheckCellIdentityHome(); err != nil {
		return nil, path, err
	}
	if err := checkOwnerPerms(filepath.Dir(path), true); err != nil {
		return nil, path, err
	}
	if err := checkOwnerPerms(path, false); err != nil {
		return nil, path, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, path, err
	}
	return parseDotenv(string(data)), path, nil
}

// checkOwnerPerms is the sshd rule: a configuration that decides who is trusted
// must not be writable by anyone but its owner, and must be owned by the user
// running the tool. A co-located unprivileged process then cannot plant or edit
// the roster without already holding the user's own write access.
//
// A MISSING directory or file is reported as os.ErrNotExist so the caller can
// tell "not configured" from "configured wrongly" — the two need different
// messages, and conflating them is how "unconfigured" starts reading as "fine".
func checkOwnerPerms(path string, isDir bool) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if isDir && !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", path)
	}
	// Permission enforcement is platform-specific and lives entirely in
	// checkFileOwner (rosterowner_{unix,windows}.go): unix checks the group/world-
	// writable mode bits AND the owning uid; windows checks the owner SID and DACL,
	// because os.FileMode's permission bits are synthetic there (a normal file
	// reads 0666) and a shared mode check would fire on every Windows file.
	return checkFileOwner(path, fi)
}

// parseDotenv reads KEY=VALUE lines. A leading "export " is tolerated, "#"
// comment lines are skipped, and surrounding quotes are trimmed — the same shape
// appconfig.go's apps.env already uses.
func parseDotenv(s string) map[string]string { return trustcore.ParseDotenv(s) }

// ---- parsing -----------------------------------------------------------------

// splitList splits a list value on the separators every list-shaped variable
// accepts. ASSAY_BLESS_LOGIN deliberately does NOT go through here.
func splitList(raw string) []string { return trustcore.SplitList(raw) }

// splitIdentity splits `login[:id]`. ok is false when an id is present but not a
// number — a typo'd id must never degrade to login-only trust.
func splitIdentity(entry string) (string, int64, bool) { return trustcore.SplitIdentity(entry) }

// looksLikeBot reports whether a login renders as a GitHub App / bot / shared
// agent account. The argument: "the authorisation half of a two-factor mechanism
// has to be a human act". A blessing IS that authorisation half.
func looksLikeBot(login string) bool { return trustcore.LooksLikeBot(login) }

// unknownAssayKeyNotice is the NOTICE parseConfig records for a key in the ASSAY_ namespace
// this version does not recognise (#1261). It names the key, says it was not applied, and
// lists the recognised trust keys so a misspelling is easy to spot. It is a NOTICE, never a
// refusal: the rest of the roster loads and every recognised key keeps its own validation.
func unknownAssayKeyNotice(k string) string {
	return fmt.Sprintf("%s: unknown key in the ASSAY_ namespace — NOT applied, so whatever it was "+
		"meant to configure keeps its unset behaviour. It does not refuse the rest of the roster. "+
		"If it is a misspelt key, fix the name (recognised keys include %s, %s, %s, %s, %s, %s, "+
		"%s, %s, %s, %s, %s, %s and the optional %s); if a newer release added it, this binary "+
		"is older than the roster",
		k, EnvBlessLogin, EnvTrustedLogins, EnvTrustedBotSlugs, EnvAllowedRepos,
		EnvHumanLoginMap, EnvRiskPathTriggersExtra, EnvRiskCallout, EnvRepoAliases, EnvRepoForges,
		EnvReleaseRepo, EnvWriteguardCallout, EnvContributorLedger, EnvRosterSchema)
}

func parseConfig(class ToolClass, source string, vals map[string]string) Config {
	cfg := Config{
		UsageDir:      vals[EnvUsageDir],
		EvidenceBatch: vals[EnvEvidenceBatch],
		Class:         class,
		Source:        source,
		Humans:        map[string]int64{},
		StampLogins:   map[string]int64{},
		Bots:          map[string]int64{},
		BotIdents:     map[string]BotIdentity{},
		RoleBots:      map[string]string{},
		Logins:        map[string]bool{},
		Repos:         map[string]repoPolicy{},
		HumanLogins:   map[string]string{},
		AssertionUses: map[string][]string{},
	}
	var problems []string
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }

	// --- key recognition, BEFORE any value is applied ---
	//
	// A key this version does not know is one of two very different things, and
	// collapsing them is what made the gap silent:
	//
	//   ASSAY_ALOWED_REPOS=…   a TYPO on a roster key, or a key a NEWER release added.
	//                          It is not applied, so the surface it was meant to
	//                          configure keeps its unset behaviour. That must never be
	//                          silent, so it records a NOTICE naming the key (which
	//                          forces the full echo). It does NOT refuse the rest of the
	//                          roster (#1261): one unrecognised name used to take every
	//                          desk verb down at once. Unset is already a complete,
	//                          fail-closed configuration for every trust surface, so a
	//                          misspelt trust key still leaves trust unconfigured.
	//   PROD_DEPLOY_GUARDED_PATHS=…  a legitimate co-tenant. The two CI guards read
	//                          their own variables directly, and an adopter may keep
	//                          them in this same file. Refusing here would make the
	//                          documented layout unusable, so these are ECHOED.
	//
	// Namespace membership is the discriminator, not a near-miss distance metric: a
	// name inside the owned namespace gets a NOTICE, and a key outside it is out of
	// scope entirely. A RECOGNISED key's value is validated below exactly as before.
	//
	// The SET itself lives in knownRosterKeys() — it is the half that must stay
	// identical to statusgen's, and it is bound to it by the shared key list in
	// statusgen/testdata/roster_coupling.json. Recognition and consumption are
	// separate questions: a key listed there may be consumed below, consumed
	// elsewhere through a direct os.Getenv, or consumed by the other binary
	// entirely. Recognising it here only settles that it does not refuse.
	known := map[string]bool{}
	for _, k := range knownRosterKeys() {
		known[k] = true
	}
	var unknownKeyNotices []string
	for k := range vals {
		if known[k] {
			continue
		}
		if strings.HasPrefix(k, "ASSAY_") {
			unknownKeyNotices = append(unknownKeyNotices, unknownAssayKeyNotice(k))
			continue
		}
		cfg.UnknownKeys = append(cfg.UnknownKeys, k)
	}
	sort.Strings(cfg.UnknownKeys)
	sort.Strings(unknownKeyNotices)

	// --- schema version (optional, but validated when present) ---
	// Without this a future format change is indistinguishable from a stale file
	// (security review item 3). Absent means "the only schema that has ever
	// existed"; any other value refuses rather than guessing which format the file
	// is in.
	if v := strings.TrimSpace(vals[EnvRosterSchema]); v != "" && v != rosterSchemaVersion {
		bad("%s=%q is not a schema version this build understands (it speaks %q). Refusing: a "+
			"file written for a different format cannot be safely half-applied",
			EnvRosterSchema, v, rosterSchemaVersion)
	}

	// --- bot slugs first: the bless-login check needs the configured bot set ---
	for _, entry := range splitList(vals[EnvTrustedBotSlugs]) {
		role := ""
		if r, rest, found := strings.Cut(entry, "="); found {
			role = strings.ToLower(strings.TrimSpace(r))
			entry = rest
		}
		ident, ok := splitBotEntry(entry)
		if !ok {
			bad("%s: cannot parse entry %q — expected [role=]<forge>:slug-or-login[:id] "+
				"(forge is github or gitlab; an entry with no forge is read as github). The id, "+
				"when present, must be a positive number", EnvTrustedBotSlugs, entry)
			continue
		}
		cfg.BotIdents[ident.Slug] = ident
		// Per-forge renderings (forgeidentity.go): GitHub keeps <slug>[bot] and
		// app/<slug>; GitLab registers the account's username. The bare GitHub App slug
		// is never accepted on any forge. The bot USER id is kept in the flat Bots view
		// for GITHUB entries only, the shape trust.go's GitHub paths read.
		for _, login := range ident.AcceptedLogins() {
			cfg.Logins[login] = true
		}
		if ident.Forge == ForgeGitHub {
			cfg.Bots[ident.Slug] = ident.ID
		}
		if role != "" {
			// One slug may carry MORE THAN ONE role= binding
			// (`reviewer=x-act:1,worker=x-act:1`). RoleBots is keyed on the ROLE, so each
			// prefix lands its own role→slug entry and several roles legitimately share one
			// App slug — exactly the two-App tier's shape (measured
			// 2026-09-07: the parser already accepts it, no widening was needed). The App
			// custody side of that same binding — which KEY a role MINTS with — is the
			// separate <ROLE>_APP indirection in appconfig.go (AppBinding); the two layers
			// are independent and must agree (see AppBinding's comment).
			cfg.RoleBots[role] = ident.Slug
		}
	}

	// --- pinned human-name assertions (after the bot slugs: an assertion may not name a
	// login the roster registers for a bot account; before the humans: they consume it) ---
	botLogins := map[string]bool{}
	for l := range cfg.Logins {
		botLogins[l] = true
	}
	assertions, aProblems := trustcore.ParseHumanAssertions(vals[EnvAssertedHumans], botLogins)
	problems = append(problems, aProblems...)
	cfg.AssertedHumans = assertions

	// --- trusted humans ---
	for _, entry := range splitList(vals[EnvTrustedLogins]) {
		login, id, ok := splitIdentity(entry)
		if !ok {
			bad("%s: cannot parse entry %q — expected login[:id] with a positive numeric id",
				EnvTrustedLogins, entry)
			continue
		}
		if looksLikeBot(login) {
			if !cfg.AssertedHumans.Waives(login, id) {
				bad("%s lists %q, which renders as a bot/App account. App identities belong in %s "+
					"(where their rendered forms are derived), not in the human roster%s",
					EnvTrustedLogins, login, EnvTrustedBotSlugs, trustcore.RefusalHint(login))
				continue
			}
			cfg.AssertionUses[login] = append(cfg.AssertionUses[login], EnvTrustedLogins)
		}
		cfg.Humans[login] = id
		cfg.Logins[login] = true
	}

	// --- the stamp-authority allowance (parsed AFTER the trusted humans: membership in
	// that set is a precondition, so the check needs it complete) ---
	// Every entry must be an ALREADY-trusted human login — the allowance widens stamp
	// authority for logins the roster already trusts and never creates trust. A bot-shaped
	// entry is refused for the same reason as in the human roster: an App identity's stamp
	// authority flows through a role= binding (the dispatcher slugs), never through here.
	for _, entry := range splitList(vals[EnvStampTrustedLogins]) {
		login, id, ok := splitIdentity(entry)
		if !ok {
			bad("%s: cannot parse entry %q — expected login[:id] with a positive numeric id, "+
				"the same grammar as %s", EnvStampTrustedLogins, entry, EnvTrustedLogins)
			continue
		}
		if looksLikeBot(login) {
			bad("%s lists %q, which renders as a bot/App account. An App identity's stamp "+
				"authority comes from a dispatcher role= binding in %s, never from this key",
				EnvStampTrustedLogins, login, EnvTrustedBotSlugs)
			continue
		}
		if _, trusted := cfg.Humans[login]; !trusted {
			bad("%s lists %q, which %s does not carry — the allowance widens stamp authority "+
				"for an ALREADY-trusted login and never creates trust. Add the login to %s first, "+
				"or strike it here", EnvStampTrustedLogins, login, EnvTrustedLogins, EnvTrustedLogins)
			continue
		}
		cfg.StampLogins[login] = id
	}

	// --- the single blessing authority ---
	// Three extra rules apply here and NOWHERE else, because this is the single
	// highest-value target in the roster and its siblings' looser rules must not
	// leak onto it: the id is mandatory, the value is a single identity, and it
	// may not name a bot/App/shared-agent account.
	if raw := strings.TrimSpace(vals[EnvBlessLogin]); raw != "" {
		switch {
		case strings.ContainsAny(raw, ",; \t\n\r"):
			bad("%s=%q contains a separator. It is a SINGLE identity, never a list: "+
				"blessing the first entry (or every entry) of a list would silently grant the "+
				"authority this variable exists to restrict. Refusing, exactly as if it were unset",
				EnvBlessLogin, raw)
		default:
			login, id, ok := splitIdentity(raw)
			_, inBotSet := cfg.Bots[login]
			switch {
			case !ok:
				bad("%s=%q cannot be parsed — expected login:id with a positive numeric id", EnvBlessLogin, raw)
			case id == 0:
				bad("%s=%q carries no numeric id. The id is MANDATORY for the blessing authority "+
					"(unlike its siblings): a deleted login can be re-registered by an attacker, and the "+
					"blessing authority is the highest-value target for that. Refusing, exactly as if it "+
					"were unset", EnvBlessLogin, raw)
			case looksLikeBot(login) && !cfg.AssertedHumans.Waives(login, id):
				bad("%s=%q names a bot/App/shared-agent account. The blessing is the authorisation "+
					"half of the trust gate and has to be a HUMAN act — an App that could bless would "+
					"admit external text into its own queue. Refusing%s", EnvBlessLogin, raw, trustcore.RefusalHint(login))
			case inBotSet:
				bad("%s=%q is also listed in %s. A trusted App is a trusted AUTHOR; it must never be "+
					"the blessing authority", EnvBlessLogin, raw, EnvTrustedBotSlugs)
			default:
				if looksLikeBot(login) {
					cfg.AssertionUses[login] = append(cfg.AssertionUses[login], EnvBlessLogin)
				}
				cfg.Bless = Identity{Login: login, ID: id}
				// The blessing authority is trusted in its own right.
				cfg.Humans[login] = id
				cfg.Logins[login] = true
			}
		}
	}
	problems = append(problems, trustcore.UnusedProblems(cfg.AssertedHumans, cfg.AssertionUses,
		EnvTrustedLogins, EnvBlessLogin)...)

	// --- allowed repos, the WRITE boundary ---
	//
	// Two shapes share this list: an EXPLICIT "owner/name[:ci|:no-ci][:public|:private|:internal]"
	// entry, and a PATTERN "owner/*" entry. Both pass the identical
	// slash-shape check below (exactly one "/", no leading/trailing slash) — a pattern
	// is distinguished by its name half being the literal "*", checked AFTER that shape
	// check so a malformed slug gets the same "not an owner/name repo slug" refusal
	// either way.
	seenPattern := map[string]bool{}
	for _, entry := range splitList(vals[EnvAllowedRepos]) {
		parts := strings.Split(entry, ":")
		slug := strings.TrimSpace(parts[0])
		if strings.Count(slug, "/") != 1 || strings.HasPrefix(slug, "/") || strings.HasSuffix(slug, "/") {
			bad("%s: %q is not an owner/name repo slug", EnvAllowedRepos, entry)
			continue
		}
		owner, name, _ := strings.Cut(slug, "/")
		if name == "*" {
			// PATTERN entry: admits every repo under owner to IsAllowedRepo alone (see
			// config.go's allowedRepos doc comment). It carries no ci/visibility policy
			// — those apply to ONE repo's actual workflows/visibility, which a pattern
			// does not name — so any trailing token here is refused rather than
			// silently ignored.
			if strings.Contains(owner, "*") {
				bad("%s: %q — the owner half of a pattern entry may not itself contain '*'",
					EnvAllowedRepos, entry)
				continue
			}
			if len(parts) > 1 {
				bad("%s: %q is a pattern entry (owner/*) and may not carry a ci/visibility policy — "+
					"a pattern-matched repo gets fail-closed CI/visibility defaults (CI-required, "+
					"visibility unknown) from the explicit census instead", EnvAllowedRepos, entry)
				continue
			}
			if !seenPattern[owner] {
				seenPattern[owner] = true
				cfg.RepoPatterns = append(cfg.RepoPatterns, owner)
			}
			continue
		}
		// Fail-closed defaults: CI required unless the adopter states otherwise,
		// and visibility UNKNOWN unless stated (unknown risk-classes every PR).
		pol := repoPolicy{CIRequired: true, Visibility: VisibilityUnknown}
		malformed := false
		for _, tok := range parts[1:] {
			switch strings.ToLower(strings.TrimSpace(tok)) {
			case "ci":
				pol.CIRequired = true
			case "no-ci":
				pol.CIRequired = false
			case "public":
				pol.Visibility = VisibilityPublic
			case "private":
				pol.Visibility = VisibilityPrivate
			case "internal":
				// Instance-visible, NOT private: every "is it private?" consumer answers
				// no, so this names the forge's value without relaxing any control.
				pol.Visibility = VisibilityInternal
			case "":
			default:
				bad("%s: %q carries unknown policy token %q — expected ci|no-ci and public|private|internal",
					EnvAllowedRepos, slug, tok)
				malformed = true
			}
		}
		if malformed {
			continue
		}
		cfg.Repos[slug] = pol
	}
	sort.Strings(cfg.RepoPatterns)

	// --- intake scan scope (ASSAY_SCAN_REPOS), an EXTENSION key (this brief) ---
	// A DEDICATED set, not the write boundary above. A malformed slug no longer
	// refuses the whole configuration: it is recorded on cfg.Ext as ExtInvalid
	// (deactivating only a component that requires assay.roster.ext.scan-repos)
	// and the read surface stays empty for THAT entry, exactly as the unset case
	// already reads — ScanScopeError() already treats an empty scope as its own
	// could-not-check, so this does not silently widen anything.
	var scanReposIssue extAccumulator
	for _, entry := range splitList(vals[EnvScanRepos]) {
		if strings.Count(entry, "/") != 1 || strings.HasPrefix(entry, "/") || strings.HasSuffix(entry, "/") {
			scanReposIssue.bad("%s: %q is not an owner/name repo slug", EnvScanRepos, entry)
			continue
		}
		cfg.ScanRepos = append(cfg.ScanRepos, entry)
	}
	if scanReposIssue.invalid {
		cfg.ScanRepos = nil
	}
	recordExt(&cfg, EnvScanRepos, vals[EnvScanRepos], scanReposIssue)

	// --- human-name → login map ---
	// Split by trustcore.SplitNameLoginList, not splitList: a name with a space BETWEEN its words
	// (`Ada Lovelace:ada`) stays ONE entry, refused on its own with a NOTICE (it yields no mapping)
	// instead of shredding into a colon-less word that refused the whole roster plus a fragment
	// mapping nobody wrote. A malformed or bot-shaped entry still refuses the whole roster, and so
	// does a space before the colon (`ada :ada`), which the splitter leaves as two malformed
	// entries. The whitespace check reads the UNTRIMMED name half, so a space the trim would drop
	// can never turn a refused entry into a mapping. KEEP IN SYNC with statusgen's scanParseConfig.
	// The unknown-ASSAY_-key NOTICEs recorded at key recognition lead the list.
	notices := append([]string(nil), unknownKeyNotices...)
	for _, entry := range trustcore.SplitNameLoginList(vals[EnvHumanLoginMap]) {
		rawName, login, found := strings.Cut(entry, ":")
		name := strings.ToLower(strings.TrimSpace(rawName))
		login = strings.ToLower(strings.TrimSpace(login))
		if !found || name == "" || login == "" {
			bad("%s: cannot parse entry %q — expected name:login", EnvHumanLoginMap, entry)
			continue
		}
		if looksLikeBot(login) {
			bad("%s: entry %q maps to a bot/App/shared-agent login %q. The human-login map "+
				"exists to establish that a HUMAN acted — it clears the verifier floor, the "+
				"register human-authorisation check and --corroborate — so a bot/App value would "+
				"let `human:<name>` resolve to the shared-agent identity the token exists to "+
				"exclude. Refusing", EnvHumanLoginMap, entry, login)
			continue
		}
		if trustcore.NameHasWhitespace(rawName) {
			notices = append(notices, trustcore.SpacedNameNotice(EnvHumanLoginMap, entry))
			continue
		}
		cfg.HumanLogins[name] = login
	}
	cfg.Notices = notices

	// --- OS-account → login map (ASSAY_OS_USER_LOGIN_MAP), an EXTENSION key ---
	// Feeds ONLY the scan-override audit identity. A MALFORMED entry does not refuse
	// the configuration: it is recorded on cfg.Ext as ExtInvalid and the whole map
	// resets to empty — never a PARTIAL map of only the entries that happened to
	// parse — because a half-applied attribution table is worse than none: the rows
	// it did resolve would read as authoritative while the dropped ones silently
	// fell back. Empty is exactly the unset behaviour (resolveOverrideWho's
	// clearly-marked OS-username fallback), and the audit write is never blocked
	// either way.
	//
	// The login half must name a TRUSTED HUMAN of this same roster — in cfg.Humans
	// and not in cfg.Bots, both of which parseConfig has already filled above. That
	// single membership rule subsumes every shape check: a bot/App login (affixed
	// or not — looksLikeBot cannot see an affix-less configured App slug), a typo'd
	// or off-roster login, and a value carrying ':' or '/' (which could imitate the
	// marked fallback or forge the session half of the row) are all refused by it.
	// The audit row exists to name the accountable roster identity; printing an
	// UNVALIDATED value as if it were resolved is the failure this rule closes.
	cfg.OSUserLogins = map[string]string{}
	var osUserMapIssue extAccumulator
	for _, entry := range splitList(vals[EnvOSUserLoginMap]) {
		osuser, login, found := strings.Cut(entry, ":")
		osuser = strings.ToLower(strings.TrimSpace(osuser))
		login = strings.ToLower(strings.TrimSpace(login))
		if !found || osuser == "" || login == "" {
			osUserMapIssue.bad("%s: cannot parse entry %q — expected osuser:login", EnvOSUserLoginMap, entry)
			continue
		}
		if _, dup := cfg.OSUserLogins[osuser]; dup {
			osUserMapIssue.bad("%s: OS account %q is mapped more than once — an ambiguous attribution "+
				"must not resolve by parse order", EnvOSUserLoginMap, osuser)
			continue
		}
		_, inHumans := cfg.Humans[login]
		_, inBots := cfg.Bots[login]
		if !inHumans || inBots {
			osUserMapIssue.bad("%s: entry %q maps to %q, which is not a trusted-human login in this "+
				"roster (%s) or is a configured App slug (%s). The override audit row names the "+
				"accountable HUMAN roster identity — an off-roster value printed unmarked would read "+
				"as resolved when nothing resolved it. Refusing the entry",
				EnvOSUserLoginMap, entry, login, EnvTrustedLogins, EnvTrustedBotSlugs)
			continue
		}
		cfg.OSUserLogins[osuser] = login
	}
	if osUserMapIssue.invalid {
		cfg.OSUserLogins = map[string]string{}
	}
	recordExt(&cfg, EnvOSUserLoginMap, vals[EnvOSUserLoginMap], osUserMapIssue)

	// --- risk-path triggers, ADDITIVE ONLY ---
	// Unset is NOT an error and NOT a refusal: the compiled set is a complete
	// configuration on its own, and there is no value syntax that drops a
	// compiled entry.
	cfg.RiskExtra = splitList(vals[EnvRiskPathTriggersExtra])
	sort.Strings(cfg.RiskExtra)

	// --- risk-classification callout (ASSAY_RISK_CALLOUT), an EXTENSION key
	// (this brief), Q1-ruled contract ---
	// An ABSOLUTE path to ONE executable. Only SHAPE is validated here; everything
	// about the callout that can change between load and use — exists, is
	// executable, is not group/world-writable, answers within the timeout,
	// answers in the JSON contract shape — is checked at INVOCATION time by the
	// classifier itself (riskcallout.go), because every one of those means
	// classed=true rather than "unconfigured". A malformed SHAPE here no longer
	// refuses the whole configuration: it is recorded on cfg.Ext as ExtInvalid
	// and cfg.RiskCallout stays empty (pattern classification alone — the
	// ONLY-WIDENS rule means a missing callout can never suppress a pattern hit,
	// so this is safe to leave "unconfigured" rather than fail-closed-everything).
	var riskCalloutIssue extAccumulator
	if raw := strings.TrimSpace(vals[EnvRiskCallout]); raw != "" {
		switch {
		case strings.ContainsAny(raw, ",;\t\n\r"):
			riskCalloutIssue.bad("%s=%q contains a separator. It names ONE executable, never a list", EnvRiskCallout, raw)
		case !filepath.IsAbs(raw):
			riskCalloutIssue.bad("%s=%q is not an absolute path. A relative callout path resolves against the "+
				"directory the desk tool happened to be spawned in — caller-influenced input "+
				"choosing this gate's own policy source. Refusing, exactly as if it were unset",
				EnvRiskCallout, raw)
		default:
			cfg.RiskCallout = raw
		}
	}
	recordExt(&cfg, EnvRiskCallout, vals[EnvRiskCallout], riskCalloutIssue)

	// --- repo aliases, the label and grouping override, an EXTENSION key
	// (this brief) ---
	// The generic default (short = last path segment, product = repo owner) lives
	// in the resolver (repoalias.go). This is the ADOPTER override — the house
	// short names and product buckets that used to be compiled into the boards'
	// switches. Unset is neither error nor refusal (the generic default is a
	// complete configuration on its own). A MALFORMED entry no longer refuses the
	// whole configuration (the component-manifest spec §6.2 — this is the exact "a
	// repo-alias typo must not [take everything down]" case this brief's `why`
	// names): it is recorded on cfg.Ext as ExtInvalid, cfg.RepoAliases resets to
	// empty (the generic default applies, exactly as if it were unset — never a
	// PARTIAL map of only the entries that happened to parse), and only a
	// component that requires assay.roster.ext.repo-aliases goes INACTIVE.
	cfg.RepoAliases = map[string]RepoAlias{}
	var repoAliasesIssue extAccumulator
	for _, entry := range splitList(vals[EnvRepoAliases]) {
		key, spec, hasEq := strings.Cut(entry, "=")
		key = strings.TrimSpace(key)
		if !hasEq || key == "" {
			repoAliasesIssue.bad("%s: cannot parse entry %q — expected repo=short:product (repo is a full "+
				"owner/name slug or a bare basename)", EnvRepoAliases, entry)
			continue
		}
		short, prod, hasColon := strings.Cut(spec, ":")
		if !hasColon {
			repoAliasesIssue.bad("%s: entry %q has no ':' separating short label from product — expected "+
				"repo=short:product; write repo=short: or repo=:product to keep one facet generic",
				EnvRepoAliases, entry)
			continue
		}
		short = strings.TrimSpace(short)
		prod = strings.TrimSpace(prod)
		if short == "" && prod == "" {
			repoAliasesIssue.bad("%s: entry %q sets neither a short label nor a product — it configures nothing. "+
				"Drop it, or fill in a facet (an empty facet keeps the generic default)",
				EnvRepoAliases, entry)
			continue
		}
		if _, dup := cfg.RepoAliases[key]; dup {
			repoAliasesIssue.bad("%s: repo %q is aliased more than once — one alias per repo", EnvRepoAliases, key)
			continue
		}
		cfg.RepoAliases[key] = RepoAlias{Short: short, Product: prod}
	}
	if repoAliasesIssue.invalid {
		cfg.RepoAliases = map[string]RepoAlias{}
	}
	recordExt(&cfg, EnvRepoAliases, vals[EnvRepoAliases], repoAliasesIssue)

	// --- repo forge binding (ASSAY_REPO_FORGES), an EXTENSION key
	// (this brief) — the SOURCE ForgeFor (forgeresolve.go) reads before its
	// remote-host fallback. This key decides which minted credential a write is
	// performed as, so a malformed OR ambiguous entry is recorded on cfg.Ext as
	// ExtInvalid — deactivating only a component that requires
	// assay.roster.ext.repo-forges — and cfg.RepoForges resets to empty rather
	// than carrying a partial, half-trusted binding: ForgeFor's remote-host
	// fallback (and, failing that, its Unverifiable refusal) is exactly the
	// "unset" behaviour, never a silent widening of WHICH forge a write targets.
	cfg.RepoForges = map[string]string{}
	var repoForgesIssue extAccumulator
	for _, entry := range splitList(vals[EnvRepoForges]) {
		key, val, hasEq := strings.Cut(entry, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.ToLower(strings.TrimSpace(val))
		if !hasEq || key == "" || val == "" {
			repoForgesIssue.bad("%s: cannot parse entry %q — expected owner/name=github or owner/name=gitlab",
				EnvRepoForges, entry)
			continue
		}
		if strings.Count(key, "/") != 1 || strings.HasPrefix(key, "/") || strings.HasSuffix(key, "/") {
			repoForgesIssue.bad("%s: entry %q's repo %q is not a full owner/name slug — unlike %s, a bare basename is "+
				"NOT accepted here: this key chooses a WRITE identity, and collapsing two orgs' "+
				"same-named repos onto one forge is exactly the silent widening it must refuse",
				EnvRepoForges, entry, key, EnvRepoAliases)
			continue
		}
		if val != string(ForgeGitHub) && val != string(ForgeGitLab) {
			repoForgesIssue.bad("%s: entry %q names forge %q, which is neither %q nor %q",
				EnvRepoForges, entry, val, ForgeGitHub, ForgeGitLab)
			continue
		}
		if _, dup := cfg.RepoForges[key]; dup {
			repoForgesIssue.bad("%s: repo %q is bound to a forge more than once", EnvRepoForges, entry)
			continue
		}
		cfg.RepoForges[key] = val
	}
	if repoForgesIssue.invalid {
		cfg.RepoForges = map[string]string{}
	}
	recordExt(&cfg, EnvRepoForges, vals[EnvRepoForges], repoForgesIssue)

	// --- run-credential binding (ASSAY_RUN_CREDENTIALS), a TRUST key — parsed by
	// parseRunCredentials (runcredential.go). It decides which credential a desk write runs as,
	// so a malformed value refuses the whole roster via bad, never just this one feature (a
	// driver ruling reclassified it from the extension catalogue). ---
	cfg.RunCredentials = parseRunCredentials(vals[EnvRunCredentials], bad)
	// --- pre-merge verifier opt-in (ASSAY_VERIFIER_PREMERGE_REPOS), a TRUST key (#7623).
	cfg.PremergeRepos = parsePremergeRepos(vals[EnvVerifierPremergeRepos], bad)

	var strongIssue extAccumulator
	strong, void := trustcore.StrongModels(vals[EnvStrongModels])
	for _, why := range void {
		strongIssue.bad("%s", why)
	}
	cfg.StrongModels = strong
	recordExt(&cfg, EnvStrongModels, vals[EnvStrongModels], strongIssue)

	// --- auto-approve lane keys (ASSAY_AUTOAPPROVE_*) — passed through RAW. ---
	// Deliberately NOT validated here: a malformed lane key must close the lane and nothing
	// else, so it is ParseAutoLaneConfig (autolane.go) that judges these values, and every
	// judgement it can reach fails closed. Copying only the keys that were SET keeps "absent"
	// distinguishable from "set to an empty string" for that parser.
	for _, k := range autoLaneRawKeys() {
		if v, ok := vals[k]; ok {
			if cfg.AutoLaneRaw == nil {
				cfg.AutoLaneRaw = map[string]string{}
			}
			cfg.AutoLaneRaw[k] = v
		}
	}

	// --- release home (ASSAY_RELEASE_REPO), an EXTENSION key (this brief) ---
	// A SINGLE slug, never a list: a release tool that took the first entry of a
	// list would pick its target by parse order. Unset is neither an error nor a
	// refusal — the consumer applies its shipped default. A MALFORMED value no
	// longer refuses the whole configuration (the component-manifest spec §6.2): it is
	// recorded on cfg.Ext as ExtInvalid, deactivating only the component(s) that
	// require assay.roster.ext.release-repo (activation.go); cfg.ReleaseRepo
	// stays empty, so ConfiguredReleaseRepo() falls back to the caller's shipped
	// default exactly as it does for the unset case, and every trust-gated verb
	// this key knows nothing about keeps running.
	var releaseRepoIssue extAccumulator
	if raw := strings.TrimSpace(vals[EnvReleaseRepo]); raw != "" {
		switch {
		case strings.ContainsAny(raw, ",; \t\n\r"):
			releaseRepoIssue.bad("%s=%q contains a separator. It names ONE repo, never a list — cutting a release "+
				"in whichever entry happened to parse first is not a decision anyone made. "+
				"Refusing, exactly as if it were unset", EnvReleaseRepo, raw)
		case strings.Count(raw, "/") != 1 || strings.HasPrefix(raw, "/") || strings.HasSuffix(raw, "/"):
			releaseRepoIssue.bad("%s: %q is not an owner/name repo slug", EnvReleaseRepo, raw)
		case strings.Contains(raw, "*"):
			releaseRepoIssue.bad("%s=%q is a pattern. A release is cut in ONE repo; a pattern names a set, and "+
				"there is no rule here for choosing a member of it", EnvReleaseRepo, raw)
		default:
			cfg.ReleaseRepo = raw
		}
	}
	recordExt(&cfg, EnvReleaseRepo, vals[EnvReleaseRepo], releaseRepoIssue)

	// --- writeguard callout (ASSAY_WRITEGUARD_CALLOUT), an EXTENSION key
	// (this brief) ---
	// An ABSOLUTE path to ONE executable. The absoluteness rule is the load-bearing
	// half: a relative path resolves against whatever directory the guard's process
	// was spawned in, and a guard whose policy source moves with the caller's cwd is
	// selecting its own policy from caller-influenced input.
	//
	// Everything else about the callout — that the file exists, is executable, is
	// not group-writable, exits 0, answers in time, answers in the vocabulary — is
	// checked at INVOCATION (callout.go), because each of those can change between
	// load and use and each of them means BLOCK rather than "unconfigured". A
	// malformed SHAPE here no longer refuses the whole configuration: it is
	// recorded on cfg.Ext as ExtInvalid and cfg.WriteguardCallout stays empty —
	// the guard's ONLY-WIDENS rule means an absent callout can only ever REMOVE a
	// block the compiled indicators would not otherwise raise, never clear one,
	// so leaving it "unconfigured" here is safe.
	var writeguardCalloutIssue extAccumulator
	if raw := strings.TrimSpace(vals[EnvWriteguardCallout]); raw != "" {
		switch {
		case strings.ContainsAny(raw, ",;\t\n\r"):
			writeguardCalloutIssue.bad("%s=%q contains a separator. It names ONE executable, never a list", EnvWriteguardCallout, raw)
		case !filepath.IsAbs(raw):
			writeguardCalloutIssue.bad("%s=%q is not an absolute path. A relative callout path resolves against the "+
				"directory the guard happened to be spawned in — caller-influenced input choosing "+
				"the guard's own policy source. Refusing, exactly as if it were unset",
				EnvWriteguardCallout, raw)
		default:
			cfg.WriteguardCallout = raw
		}
	}
	recordExt(&cfg, EnvWriteguardCallout, vals[EnvWriteguardCallout], writeguardCalloutIssue)

	// --- outbound-write house callout (ASSAY_OUTBOUND_CALLOUT[_REQUIRED|_TIMEOUT]) ---
	// (desktools-v2/11). Unlike the writeguard callout above, a malformed SET value is NOT
	// reduced to "unconfigured": the outbound check's rule is that a configured callout is
	// never skipped, so the first problem is carried on cfg.OutboundCalloutProblem and the
	// outbound check refuses on it. The roster itself still loads.
	parseOutboundCalloutKeys(&cfg, vals)

	// --- contributor-trust ledger path (ASSAY_CONTRIBUTOR_LEDGER) ---
	// An ABSOLUTE path to ONE file, validated exactly like ASSAY_WRITEGUARD_CALLOUT
	// above. Everything about the ledger that can change between load and use —
	// whether the file exists, is readable, and parses — is checked at READ time
	// (trusttier.go's ResolveTier / loadLedgerFile), never here: each of
	// those means a DIFFERENT fail-closed state (absent vs. unreadable) that this
	// load-time step cannot yet distinguish.
	if raw := strings.TrimSpace(vals[EnvContributorLedger]); raw != "" {
		switch {
		case strings.ContainsAny(raw, ",;\t\n\r"):
			bad("%s=%q contains a separator. It names ONE ledger file, never a list",
				EnvContributorLedger, raw)
		case !filepath.IsAbs(raw):
			bad("%s=%q is not an absolute path. A relative ledger path resolves against the "+
				"directory the reading tool happened to be spawned in — caller-influenced input "+
				"choosing a trust-boundary's own data source. Refusing, exactly as if it were unset",
				EnvContributorLedger, raw)
		default:
			cfg.ContributorLedgerPath = raw
		}
	}

	// --- withheld register identifiers (selfcontain.go) ---
	//
	// A plain list value with nothing to validate: an identifier is whatever this
	// deployment's register calls a stream, so there is no shape to refuse and an
	// empty result is the legitimate unset state. It is normalised HERE, at load,
	// through the same splitter the environment arm uses, so the two sources cannot
	// disagree about case or spacing.
	cfg.WithheldIdentifiers = splitWithheldIdentifiers(vals[EnvWithheldIdentifiers])

	// --- GitLab session / implementer commit-author allowlist (#643) ---
	//
	// A plain list of exact commit emails, normalised through the same splitter as the
	// accessor so the two sources cannot disagree about case or spacing. There is no
	// shape to refuse — an ordinary user address is whatever this deployment's session
	// actor commits under — and an empty result is the legitimate unset state (the
	// service-account noreply shape is then the only accepted GitLab commit email).
	cfg.GitLabSessionEmails = splitGitLabSessionEmails(vals[EnvGitLabSessionEmails])

	// --- GitLab per-role commit address (#4978) ---
	//
	// Parsed after the bot slugs (role bindings) and the session allowlist, because every
	// entry is validated against both. A bad value disables only this binding (see
	// EnvGitLabRoleEmails): the stamper then refuses every GitLab role, so nothing is
	// stamped from a half-applied map and nothing else in the roster is dropped.
	cfg.GitLabRoleEmails, cfg.GitLabRoleEmailsProblem = parseGitLabRoleEmails(vals[EnvGitLabRoleEmails], cfg)

	// --- statusgen-only extension key deskkit recognises but does not parse ---
	// ASSAY_CHANNEL_DRIFT_TARGET has no shape this reader validates (see its const
	// comment) — presence is all cfg.Ext can report, so a component that ever
	// injects assay.roster.ext.channel-drift-target sees OK when the operator set
	// something and UNSET when they did not, never INVALID.
	recordExt(&cfg, EnvChannelDriftTarget, vals[EnvChannelDriftTarget], extAccumulator{})

	// --- home repo (ASSAY_HOME_REPO), an EXTENSION key ---
	// One owner/name slug, the same shape statusgen accepts. A malformed value
	// leaves HomeRepo empty (no repository owns the bare placeholder name) and is
	// recorded INVALID; it never refuses the roster.
	var homeRepoIssue extAccumulator
	if raw := strings.TrimSpace(vals[EnvHomeRepo]); raw != "" {
		if owner, name := splitRepo(raw); owner == "" || name == "" {
			homeRepoIssue.bad("%s: %q is not an owner/name repo slug", EnvHomeRepo, raw)
		} else {
			cfg.HomeRepo = raw
		}
	}
	recordExt(&cfg, EnvHomeRepo, vals[EnvHomeRepo], homeRepoIssue)

	if len(problems) > 0 {
		// Fail closed, P1: a refused roster loads NOTHING, however well-formed its other keys
		// are. Dropped only names what the refusal discarded, so the echo can say why a
		// configured key reads empty.
		return Config{Class: class, Source: source, Problems: problems, Dropped: trustcore.DroppedKeys(vals, problems),
			Notices: notices}
	}
	return cfg
}

// ---- the claim-store keys (claimstore.go) -------------------------------------

// claimStoreKeys is the strictly parsed ASSAY_CLAIM_STORE / ASSAY_CLAIM_DIR /
// ASSAY_CLAIM_SINGLE_HOST. At most one of single and perRepo is set.
type claimStoreKeys struct {
	single     string            // the cell-wide store, "" when unset or per-repo
	perRepo    map[string]string // lowercased owner/name → store
	dir        string            // ASSAY_CLAIM_DIR, "" when unset
	singleHost bool              // ASSAY_CLAIM_SINGLE_HOST=yes
}

// validClaimStoreValue reports whether v is one of the two valid store values, and — when it
// is not — the refusal text, which always prints both valid values.
func validClaimStoreValue(v string) error {
	switch v {
	case ClaimStoreFile, ClaimStoreService:
		return nil
	case ClaimStoreForgeRef:
		return fmt.Errorf("%s=%s is refused: the %s store cannot be selected — it is only what an UNSET %s "+
			"resolves to until release %s. Valid values are %s and %s",
			EnvClaimStore, v, ClaimStoreForgeRef, EnvClaimStore, ClaimStoreLegacyRemovalRelease,
			ClaimStoreFile, ClaimStoreService)
	default:
		return fmt.Errorf("%s=%q is not a claim store. Valid values are %s and %s",
			EnvClaimStore, v, ClaimStoreFile, ClaimStoreService)
	}
}

// parseClaimStoreKeys strictly parses the three claim-store keys out of raw roster values.
// Any malformed key is an error; nothing is defaulted around it.
func parseClaimStoreKeys(vals map[string]string) (claimStoreKeys, error) {
	var k claimStoreKeys

	if raw := strings.TrimSpace(vals[EnvClaimStore]); raw != "" {
		if !strings.Contains(raw, "=") {
			if strings.ContainsAny(raw, ",; \t\n\r") {
				return k, fmt.Errorf("%s=%q names more than one store; a cell-wide value is ONE of %s or %s, "+
					"and a per-repo value is owner/name=<store> entries", EnvClaimStore, raw, ClaimStoreFile, ClaimStoreService)
			}
			if err := validClaimStoreValue(raw); err != nil {
				return k, err
			}
			k.single = raw
		} else {
			k.perRepo = map[string]string{}
			for _, entry := range splitList(raw) {
				repo, v, hasEq := strings.Cut(entry, "=")
				repo = strings.ToLower(strings.TrimSpace(repo))
				v = strings.TrimSpace(v)
				if !hasEq {
					return claimStoreKeys{}, fmt.Errorf("%s: entry %q mixes a cell-wide value into the per-repo form — "+
						"use owner/name=<store> for every entry, or one bare value for the cell", EnvClaimStore, entry)
				}
				if strings.Count(repo, "/") != 1 || strings.HasPrefix(repo, "/") || strings.HasSuffix(repo, "/") ||
					strings.Contains(repo, "*") {
					return claimStoreKeys{}, fmt.Errorf("%s: entry %q's repo %q is not a full owner/name slug",
						EnvClaimStore, entry, repo)
				}
				if err := validClaimStoreValue(v); err != nil {
					return claimStoreKeys{}, err
				}
				if _, dup := k.perRepo[repo]; dup {
					return claimStoreKeys{}, fmt.Errorf("%s: repo %q is given a store more than once", EnvClaimStore, repo)
				}
				k.perRepo[repo] = v
			}
		}
	}

	if raw := strings.TrimSpace(vals[EnvClaimDir]); raw != "" {
		switch {
		case strings.ContainsAny(raw, ",;\t\n\r"):
			return claimStoreKeys{}, fmt.Errorf("%s=%q contains a separator — it names ONE directory", EnvClaimDir, raw)
		case !filepath.IsAbs(raw):
			return claimStoreKeys{}, fmt.Errorf("%s=%q is not an absolute path — a relative claims directory would "+
				"move with whatever directory the tool was started in", EnvClaimDir, raw)
		}
		k.dir = filepath.Clean(raw)
	}

	if raw := strings.TrimSpace(vals[EnvClaimSingleHost]); raw != "" {
		if raw != "yes" {
			return claimStoreKeys{}, fmt.Errorf("%s=%q is not accepted — the only value is yes (the declaration that "+
				"this cell's repos are dispatched from this host only); leave it unset otherwise", EnvClaimSingleHost, raw)
		}
		k.singleHost = true
	}
	return k, nil
}

// storeFor returns the store configured for repo: set=false when ASSAY_CLAIM_STORE is unset
// altogether. A per-repo key that does not name repo is an error, not "unset": the key IS set,
// so silence about one repo must not mean the legacy store for it.
func (k claimStoreKeys) storeFor(repo string) (value string, set bool, err error) {
	if k.single != "" {
		return k.single, true, nil
	}
	if len(k.perRepo) == 0 {
		return "", false, nil
	}
	if v, ok := k.perRepo[strings.ToLower(strings.TrimSpace(repo))]; ok {
		return v, true, nil
	}
	return "", true, fmt.Errorf("%s is set per repo but names no store for %s — add %s=%s or %s=%s",
		EnvClaimStore, repo, repo, ClaimStoreFile, repo, ClaimStoreService)
}

// ---- the effective-value echo (P3) -------------------------------------------

// EffectiveConfigLines renders every configured control surface this brief
// converts, one line each, in a stable order. It is the P3 visibility surface:
// because the value lives in repository settings (or a config-home file) rather
// than in a diff, the RUN is where a change becomes visible — in BOTH directions.
// A widened roster and a NARROWED trigger list must be equally apparent, so every
// line renders its full sorted set rather than a count or a digest. (The default
// one-line echo is a digest OF this block — configecho.go — and the block itself
// prints whenever that digest differs from the last recorded one.)
//
// Logins and paths only — never a token, never a PEM path, never a secret-shaped
// value (deskpost's bodycheck continues to assert that separately).
func (c Config) EffectiveConfigLines() []string {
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
	repos := make([]string, 0, len(c.Repos)+len(c.RepoPatterns))
	for r, p := range c.Repos {
		ci := "no-ci"
		if p.CIRequired {
			ci = "ci"
		}
		repos = append(repos, r+":"+ci+":"+p.Visibility.String())
	}
	// PATTERN entries get the same treatment as explicit ones: a widened
	// IsAllowedRepo scope must be as visible in the echo as an explicit repo is,
	// never silently absent because it carries no ci/visibility policy of its own.
	for _, owner := range c.RepoPatterns {
		repos = append(repos, owner+"/*")
	}
	sort.Strings(repos)
	humanMap := make([]string, 0, len(c.HumanLogins))
	for n, l := range c.HumanLogins {
		humanMap = append(humanMap, n+"="+l)
	}
	sort.Strings(humanMap)
	// The OS-account→login map renders the same way. It decides WHO an override
	// audit row names, so a misattributing edit must be visible in the run echo,
	// not only in the rows it already mislabelled.
	osUserMap := make([]string, 0, len(c.OSUserLogins))
	for u, l := range c.OSUserLogins {
		osUserMap = append(osUserMap, u+"="+l)
	}
	sort.Strings(osUserMap)
	// REPO ALIASES render one `repo=short:product` token per configured repo,
	// sorted. Like every other line here the FULL set is shown, not a count: a
	// grouping override lives in repository settings, so the run is the only place
	// a change to it becomes visible.
	aliases := make([]string, 0, len(c.RepoAliases))
	for repo, a := range c.RepoAliases {
		aliases = append(aliases, repo+"="+a.Short+":"+a.Product)
	}
	sort.Strings(aliases)
	// REPO FORGES render one `repo=forge` token per configured binding, sorted — the
	// forge-selection identity decision, so (like the role bindings below) it must be the
	// most visible thing here, never inferred from a diff.
	forges := make([]string, 0, len(c.RepoForges))
	for repo, kind := range c.RepoForges {
		forges = append(forges, repo+"="+kind)
	}
	sort.Strings(forges)
	// The release home and the writeguard callout both render their UNSET state as a
	// named default rather than as a blank. A blank reads as "nobody filled this in";
	// what these two actually mean when unset is a complete, shipped behaviour, and
	// the difference matters most for the callout — an empty line beside a guard is
	// the one place a reader must not have to guess whether the check is running.
	releaseStr := c.ReleaseRepo
	if releaseStr == "" {
		releaseStr = "(unset — the consumer's shipped default)"
	}
	calloutStr := c.WriteguardCallout
	if calloutStr == "" {
		calloutStr = "(unset — compiled generic indicators only)"
	}
	ledgerStr := c.ContributorLedgerPath
	if ledgerStr == "" {
		ledgerStr = "(unset — every identity not in the roster resolves unknown)"
	}
	// ROLE BINDINGS get their own line. The bot-slug line above renders slug:id and
	// says nothing about which role each slug is BOUND to, so a dropped `role=`
	// prefix — the typo that silently unbinds a desk role — was invisible in the P3
	// echo as well as at load. It is the one narrowing that costs a whole identity
	// check, so it must be the most visible thing here, not the least.
	roles := make([]string, 0, len(c.RoleBots))
	for r, slug := range c.RoleBots {
		roles = append(roles, r+"="+slug)
	}
	sort.Strings(roles)
	rolesStr := strings.Join(roles, ",")
	if rolesStr == "" {
		rolesStr = "(none bound — every role-gated identity check REFUSES)"
	}
	// The REPO SET gets the same treatment, and for the same reason (#489). An empty
	// set rendered as a bare `ASSAY_ALLOWED_REPOS=` reads as a field nobody filled in,
	// when what it actually means is that every repo is out of scope for every tool.
	//
	// It is what makes the two states DISTINGUISHABLE at all on the write path. A write
	// verb refuses at exit 5 with "repo X is not in the fixed desk repo set" whether the
	// roster is absent or merely scope-less — same code, same sentence, two different
	// conditions, one of which is "there is no set" rather than "X is not in it".
	// Re-derived by running deskpost against both states: the refusal lines are byte
	// identical and only this echo differs.
	//
	// Fixing that at each of the ~13 IsAllowedRepo call sites would mean rewording every
	// write tool's refusal on a PR that must not disturb them; saying it once, here, is
	// the cheap half — every one of those tools already echoes this on every run.
	reposStr := strings.Join(repos, ",")
	if reposStr == "" {
		reposStr = "(EMPTY — no repo is in scope: reads are COULD-NOT-CHECK, writes REFUSE)"
	}
	// The risk-classification callout renders its UNSET state as a named default
	// rather than a blank, matching ASSAY_WRITEGUARD_CALLOUT's echo: a blank reads
	// as "nobody filled this in", when unset actually means a complete, shipped
	// behavior (pattern classification alone). When it IS configured, the raw
	// value is echoed VERBATIM — including a path that does not exist or is not
	// executable — because a fail-closed callout that cannot be consulted must be
	// loud about WHICH path it could not consult (Verify row 3).
	riskCalloutStr := c.RiskCallout
	if riskCalloutStr == "" {
		riskCalloutStr = "(unset — pattern classification only)"
	}

	lines := []string{
		fmt.Sprintf("assay-config: class=%s source=%s configured=%t", c.Class, c.Source, c.Configured()),
		fmt.Sprintf("assay-config: %s=%s", EnvBlessLogin, blessStr),
		fmt.Sprintf("assay-config: %s=%s", EnvTrustedLogins, sortedIdents(c.Humans)),
		// The stamp-authority allowance WIDENS the model-floor's actor check, so it
		// renders its full sorted set here (never a count) — a widening on an identity
		// gate must be as visible in the run as the role bindings below (#336).
		fmt.Sprintf("assay-config: %s=%s", EnvStampTrustedLogins, sortedIdents(c.StampLogins)),
		fmt.Sprintf("assay-config: %s=%s", EnvTrustedBotSlugs, c.sortedBotIdents()),
		fmt.Sprintf("assay-config: role-bindings=%s", rolesStr),
		fmt.Sprintf("assay-config: %s=%s", EnvAllowedRepos, reposStr),
		fmt.Sprintf("assay-config: %s=%s", EnvScanRepos, strings.Join(c.ScanRepos, ",")),
		fmt.Sprintf("assay-config: %s=%s", EnvHumanLoginMap, strings.Join(humanMap, ",")),
		fmt.Sprintf("assay-config: %s=%s", EnvOSUserLoginMap, strings.Join(osUserMap, ",")),
		fmt.Sprintf("assay-config: %s=%s", EnvRiskPathTriggersExtra, strings.Join(c.RiskExtra, ",")),
		fmt.Sprintf("assay-config: %s=%s", EnvRiskCallout, riskCalloutStr),
		fmt.Sprintf("assay-config: %s=%s", EnvRepoAliases, strings.Join(aliases, ",")),
		fmt.Sprintf("assay-config: %s=%s", EnvRepoForges, strings.Join(forges, ",")),
		fmt.Sprintf("assay-config: %s=%s", EnvReleaseRepo, releaseStr),
		fmt.Sprintf("assay-config: %s=%s", EnvWriteguardCallout, calloutStr),
		fmt.Sprintf("assay-config: %s=%s", EnvOutboundCallout, outboundCalloutEcho(c)),
		fmt.Sprintf("assay-config: %s=%s", EnvOutboundCalloutRequired, outboundRequiredEcho(c)),
		fmt.Sprintf("assay-config: %s=%s", EnvOutboundCalloutTimeout, outboundTimeoutEcho(c)),
		fmt.Sprintf("assay-config: %s=%s", EnvContributorLedger, ledgerStr),
		// The GitLab session / implementer commit-author allowlist WIDENS the
		// commit-identity check, so it renders its full sorted set here (never a
		// count) — a widening on an identity gate must be as visible in the run as
		// the role bindings above (#643).
		fmt.Sprintf("assay-config: %s=%s", EnvGitLabSessionEmails, strings.Join(c.GitLabSessionEmails, ",")),
		// The per-role commit address chooses which identity a worktree is stamped with,
		// so it renders in full, and an invalid value says why (#4978).
		fmt.Sprintf("assay-config: %s=%s", EnvGitLabRoleEmails, c.gitLabRoleEmailsEcho()),
	}
	if len(c.AssertedHumans) > 0 {
		// Every human-name assertion and the keys it waived the name check for. A waiver is
		// an identity decision, so it renders in full like the role bindings. The line is
		// present only when an assertion loaded: a roster without the key echoes (and
		// digests) exactly as before, and a refused value is named in its REFUSED and
		// DROPPED lines instead.
		lines = append(lines, fmt.Sprintf("assay-config: %s=%s", EnvAssertedHumans,
			trustcore.EchoAssertions(c.AssertedHumans, c.AssertionUses)))
	}
	if len(c.UnknownKeys) > 0 {
		// Not a refusal on its own (a non-ASSAY_ key may legitimately share the file
		// with the guards' own variables), but it must never be silent: an admin whose
		// file is not the configuration in force has to be able to SEE that.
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

// RiskCalloutPath returns the configured risk-classification callout path, or ""
// when none is configured. "" is the SHIPPED state, not a failure: it means
// pattern classification alone. Every failure that happens once a callout IS
// configured means classed=true — see riskcallout.go.
func RiskCalloutPath() string { return EffectiveConfig().RiskCallout }

// EchoEffectiveConfig (configecho.go) writes the P3 echo: a one-line digest of the
// block above by default, the full block in CI, on a change, on a refusal or an
// unrecognised key, and on ASSAY_CONFIG_ECHO=full.

// ---- the configured knobs, as consumers read them ----------------------------

// ConfiguredReleaseRepo returns the configured release home, or "" when unset. The
// caller supplies its own shipped default for "" — deskkit does not carry one,
// because the default belongs to the tool that cuts the release and a default here
// would be a second place for it to drift from.
func ConfiguredReleaseRepo() string { return EffectiveConfig().ReleaseRepo }

// WriteguardCalloutPath returns the adopter's configured writeguard callout, or ""
// when none is configured. "" is the SHIPPED state, not a failure: it means the
// compiled generic indicators alone. Every failure that happens once a callout IS
// configured means BLOCK — see Callout.Run and the const's FAIL-CLOSED note.
func WriteguardCalloutPath() string { return EffectiveConfig().WriteguardCallout }

// ContributorLedgerPath returns the operator-configured contributor-trust ledger
// path, or "" when none is configured. "" is a COMPLETE, legitimate state — see
// the const's FAIL-CLOSED note — not a failure. Read through trusttier.go's
// ResolveTier; callers should not read this directly.
func ContributorLedgerPath() string { return EffectiveConfig().ContributorLedgerPath }

// RosterUnconfiguredError is the loud refusal every trust-gated caller emits when
// no usable roster was loaded. It never returns nil for an unconfigured roster:
// "nothing configured ⇒ nothing checked" is the one degradation this whole design
// exists to prevent.
func RosterUnconfiguredError() error {
	c := EffectiveConfig()
	if c.Configured() {
		return nil
	}
	detail := problemText(c.Problems, "\n  - ")
	if detail == "" {
		detail = fmt.Sprintf("%s and %s are unset", EnvBlessLogin, EnvTrustedLogins)
	}
	return fmt.Errorf("the trust roster is NOT CONFIGURED, so nothing is trusted and nothing can be "+
		"blessed (fail closed):\n  - %s\nSource consulted: %s (class %s).\n"+
		"CI: set the repository or organization Actions variables %s / %s / %s.\n"+
		"Locally: write them to %s, mode 0600 — write-class tools do NOT read the environment.",
		detail, c.Source, c.Class,
		EnvBlessLogin, EnvTrustedLogins, EnvTrustedBotSlugs, ConfigHomePath())
}

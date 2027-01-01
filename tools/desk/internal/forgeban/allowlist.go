package forgeban

// allowlist.go — the two in-tree registers the ban is read against. Both are ordinary Go
// source: growing either is a reviewable diff in a file whose header says what growing it
// means, which is the only property that makes an allowlist a control rather than a hole.
//
// THE TWO REGISTERS ARE NOT THE SAME THING.
//
//	AllowedInvocations is a PERMIT. Each entry says "this call site invokes a forge CLI and
//	is knowingly still doing so". The target is EMPTY. Every entry carries a TODO naming
//	what has to happen first, because none of them is a case of "we prefer the CLI here".
//
//	UnresolvedArgv is a REGISTER, not a permit. Each entry is an exec site whose argv[0] is
//	not a compile-time constant, so the checker cannot see what it launches. That is a
//	could-not-check, and it is recorded as one: none of these launches a forge CLI on any
//	path the checker can reach, but the checker cannot PROVE it, and a checker that quietly
//	rounded "I could not look" up to "clean" would be exactly the false-clean this ban
//	exists to prevent. Its value is that a new indirection cannot appear silently — a
//	`gh` hidden behind a variable lands here and has to be argued for in a diff.
//
// WHY AllowedInvocations IS NOT EMPTY AT LANDING, stated once rather than repeated per row.
// Nearly every entry below is one of two shapes:
//
//	(identity) The tool reaches the forge under the caller's AMBIENT CLI credential, by
//	documented design — deskclose, deskdigest and deskfile each carry a comment saying the
//	tool gates WHETHER and WHAT, never WHO, and that it mints no token on any path. Both
//	Forge backends REFUSE to construct a client without an explicitly minted token
//	(forge_github.go restClient, forge_gitlab.go client) — deliberately, so that no desk
//	write can silently run as whatever identity happens to be active. Routing these tools
//	through the seam therefore changes WHO performs the write, which is a token-custody
//	decision, not a transport change. It is not those tools' briefs to make.
//
//	deskflip and deskreply were listed under this heading and are NOT here any more: both
//	already MINTED an App installation token and already refused an ambient fallback, so
//	their identity question was answered before the migration and the eight rows they held
//	(deskflip's six reads and its two writes, deskreply's one helper) came off the register
//	with the transport swap. The ceiling below came down by the same eight.
//
//	deskroster's two READ rows (ghViewPR, ghListOpenPRs) are also gone. They were held under
//	the (no-op) heading — one blocked on a title field GetPullRequest lacked, the other on a
//	missing list op — but both blockers are now stale: GetPullRequest gained Title (landed
//	with deskpr edit's consumer) and ListOpenChanges landed (with deskboard's fetchOpenPRs),
//	so the roster's display reads route onto EXISTING enumerated ops with no speculative
//	addition (spec §6). They are display annotations under the session's own minted token, not
//	a write, so no token-custody question gated them. The ceiling came down by the same two.
//
//	(no-op) The operation has no enumerated Forge method, and spec §6's freeze rule forbids
//	adding one without converting its consuming callsite in the same change. PR listing,
//	branch→PR resolution and issue listing are each a real op set with a real GitLab mapping
//	question behind it, and each needs its own brief rather than a speculative method added
//	here. LABELS are no longer in that list — ApplyLabels landed with its two consuming call
//	sites — so the rows below that cited "the label brief" now cite whatever is actually left
//	blocking them. REPO-HARDENING READS are no longer in that list either — the forge-gitlab guard-read-custody brief
//	gave them their own enumerated op (RepoHardeningRead, op 40) and moved
//	`cmd/repohardenguard` onto it under a dedicated read-only `auditor` identity, so this
//	register carries no repohardenguard row any more; the ceiling came down by one more.
//
//	deskdispatch's stepStamp row is gone too (#1154). Its label WRITES were already mapped to
//	ApplyLabels; what held the row was the re-stamp's read of the label HISTORY, which
//	ListLabelEvents now serves on both backends, and identity, which ResolveForge answers by
//	reading the lane's own dispatcher credential (the desk App for a worker dispatch, the
//	reviewer App for a review dispatch). The step now reads the present labels and their
//	history and writes the stamp through the resolved Forge, the same seam its queue-label
//	step already used, so a GitLab-served project is stamped by one code path. The ceiling
//	came down by one more.
//
// A migration that does not answer its row's blocker is not a migration; it is the ban being
// satisfied by moving the identity question somewhere less visible.

// Allowance is one register row. Key is a Finding.Key() — `<file>::<enclosing decl>::<bin>`,
// with `<unresolved>` for an unresolved argv[0]. It is deliberately the WHOLE key as one
// string rather than three fields: a struct whose field held the bare literal "gh" would be
// flagged by this package's own layer 2, and a checker that has to exempt its own allowlist
// file is one edit away from exempting anything else in it.
type Allowance struct {
	Key    string
	Reason string
}

// allowedInvocationCeiling locks in the ban's current strength. It is a RATCHET: the test
// fails when the permit list is longer (a new forge-CLI call site landed) AND when it is
// shorter (a call site was migrated but the gain was not locked in). Lowering it is the
// second half of every migration; raising it is a decision a reviewer sees as a diff.
//
// 7 = the five pre-existing permits plus two reviewed widenings, each its own row below:
// internal/deskkit/preflight.go::ambientLoginProbe::gh (the ambient-identity preflight,
// #1528) and cmd/deskapps/identity.go::runGH::gh (deskapps init's pre-token identity read,
// the driver-ruled exception on #1260). No other permit is authorized by that raise.
//
// 6 = desktools-v2/03 (#2025, under the ruling on #1911) migrated cmd/deskmerge's reads — the
// PR-state read onto GetPullRequest and the R-5 sign-off read onto ListCommentsTyped — through
// a token minted for the repository's installation, and DELETED its runGH reach-around in the same change, so its
// permit came off and the ceiling went down with it.
//
// 7 = cmd/deskinbox/merge.go::driverLogin::gh, the driver's own login for `deskinbox merge`. No other
// permit is authorized by that raise.
const allowedInvocationCeiling = 7

// AllowedInvocations permits a resolved forge-CLI invocation at a named call site. TARGET: 0.
var AllowedInvocations = []Allowance{
	{
		Key: "cmd/deskadvisory/advisory.go::ghToken::gh",
		Reason: "TODO(forge-surface): `gh auth token` READS the ambient CLI credential — it is not a forge " +
			"operation at all but the identity layer, which inventory delta D2 keeps deliberately outside the " +
			"interface. Retiring it means giving deskadvisory a minted token of its own; there is no Forge " +
			"method it could move to.",
	},
	{
		Key: "cmd/deskapps/identity.go::runGH::gh",
		Reason: "Exception granted by the driver's ruling on #1260 " +
			"(https://github.com/medici-finance/assay/pull/1260#issuecomment-5737886839): deskapps init's " +
			"manifest-flow installer runs before any App token can exist, so the design §8 identity-mismatch " +
			"check (`ghIdentity`) reads the signed-in `gh auth` login via `gh api user` — the ONE verb this " +
			"row permits, read-only, never a write and never a token mint of its own. The ruling's own three " +
			"options were (A) rewrite the check off the manifest-conversion response, (B) register the call " +
			"and raise the ceiling, (C) park until re-scoped; the driver picked (B), so this row is the " +
			"decision, not a placeholder for one. TODO(forge-surface): retires only if a future brief " +
			"re-sources the identity-mismatch check from the manifest-conversion response instead (the " +
			"declined option A) — until then this permit stands as the ruling-authorized exception. " +
			"`ghOwnedOrgs`, the other `gh` shell-out this file held, was dead code (zero call sites) and " +
			"was removed rather than registered — see the identity.go file header.",
	},
	{
		Key: "cmd/deskdigest/exec.go::runGH::gh",
		Reason: "TODO(forge-surface): identity, the same documented ambient-credential contract as deskclose. " +
			"Its read verbs also include `issue list`, which has no enumerated op. Left in place by " +
			"desktools-v2/03: the tool's reads and its post share ONE ambient posting identity by design (it " +
			"never mints), so moving only the reads onto a minted App token needs an App role for a tool run " +
			"outside any desk loop — a custody decision the read-path ruling on #1911 does not make.",
	},
	{
		Key: "cmd/deskdisposition/exec.go::gh::gh",
		Reason: "TODO(forge-surface): mixed, and now WRITE-ONLY — `sweep`'s `pr list` came off this row when it " +
			"migrated onto the enumerated ListOpenChanges (#1123), which is what made the verb answer on a " +
			"GitLab project at all. What is left is `set`: `pr comment` maps to PostComment and the label " +
			"verbs now map to ApplyLabels, but `label list` still has no enumerated op and the verb mints no " +
			"token, so routing its writes through the seam is a token-custody decision.",
	},
	{
		Key: "cmd/deskinbox/merge.go::driverLogin::gh",
		Reason: "TODO(forge-surface): `gh auth token` READS the driver's own stored login, for the one program that merges under his " +
			"name and only at his word. A minted App token is exactly what must not be able to do that, so there " +
			"is no Forge method this could move to. The merge itself stays inside that command for the same " +
			"reason: as an enumerated op it would hand every desk tool the ability to merge. Retires if this " +
			"command is removed or gets the driver's login in another way.",
	},
	{
		Key: "cmd/deskpushguard/main.go::fetchPR::gh",
		Reason: "TODO(forge-surface): `api graphql` resolves a PR from a BRANCH NAME, by the query of `pr view <branch>`, " +
			"which says \"no pull requests found\" when GitHub refuses it. " +
			"No enumerated op does that — every read on the interface is keyed by number. Needs a typed " +
			"branch→change lookup, with its GitLab source-branch mapping, in its own brief.",
	},
	{
		Key: "internal/deskkit/preflight.go::ambientLoginProbe::gh",
		Reason: "TODO(forge-surface): identity — this is the AMBIENT-identity preflight check. It reads " +
			"`gh api user` to learn WHICH login a tool fall-through would silently act as, which is the exact " +
			"opposite of routing through the interface: both Forge backends refuse to construct a client without " +
			"an explicitly minted App token, so the enumerated seam can NEVER observe the ambient credential this " +
			"check exists to catch. When `gh api user` answers \"not logged in\", the same func also runs `gh auth " +
			"token` — a LOCAL read of a stored credential (an OS-keyring login behind an empty config dir), no " +
			"network call — and only tests the answer for being empty, so a credential still reachable behind " +
			"\"not logged in\" is could-not-check rather than clean. There is no Forge method either call could " +
			"move to — the whole point is to read the identity the interface deliberately excludes (inventory " +
			"delta D2). Retiring it would mean deleting the check, not migrating it.",
	},
}

// unresolvedRegister records every exec site whose argv[0] the checker cannot resolve. It is
// a LEDGER of blind spots, not a permit — see the file header.
var UnresolvedArgv = []Allowance{
	{
		Key:    "cmd/cellctl/upgrade.go::shEnv::<unresolved>",
		Reason: "the local programs that `cellctl upgrade` drives: git, and the statusgen and upgrade-assay of the release that it checked by hash and signature. What it reads or writes on a forge goes through the Forge interface.",
	},
	{
		Key:    "cmd/cellctl/upgrade_do.go::upgrade.cellctl::<unresolved>",
		Reason: "`cellctl` itself, by its full path, of the old or the new release: the upgrade closes and starts the desks with it.",
	},
	{
		Key:    "cmd/cellctl/upgrade_do.go::upgrade.rootLine::<unresolved>",
		Reason: "the installed, root-owned deskinstall, asked with --help whether it knows --assets.",
	},
	{
		Key:    "cmd/cellctl/upgrade_do.go::upgrade.asRoot::<unresolved>",
		Reason: "sudo or, for root, deskinstall or /bin/sh with the fixed text asRootScript, which starts the deskinstall of the release that main pins. None speaks to a forge with a token.",
	},
	{
		Key:    "cmd/cellctl/upgrade_look.go::releaseOf::<unresolved>",
		Reason: "one of our own programs with --version.",
	},
	{
		Key:    "cmd/cellctl/upgrade_look.go::upgrade.look::<unresolved>",
		Reason: "the `cellctl` of the release that was checked by hash and signature; it does the rest of the upgrade.",
	},
	{
		Key:    "cmd/cellctl/upgrade_look.go::upgrade.stage::<unresolved>",
		Reason: "deskinstall --stage, which fetches the public files of a release and checks them.",
	},
	{
		Key:    "cmd/cellctl/upgrade_look.go::gitIs::<unresolved>",
		Reason: "a git by its path, with `version`.",
	},
	{
		Key:    "cmd/deskinstall/stage.go::pinnedInstall.release::<unresolved>",
		Reason: "the installed deskinstall with --version.",
	},
	{
		Key: "internal/cellcontainer/authority_runtime.go::AuthorityRuntime.command::<unresolved>",
		Reason: "the existing closed local-authority container adapter runs the trusted operator's " +
			"explicit absolute DockerBinary with an empty CLI configuration, explicit local engine, " +
			"original caller context and finite protocol I/O. The scanner cannot certify the selected " +
			"executable as Docker or forge-free: retain could-not-check, not a forge permit. This row " +
			"registers only that existing exec site; resolved forge calls and other unresolved sites " +
			"retain their independent refusals.",
	},
	{
		Key:    "internal/confinement/command.go::Scope.Command::<unresolved>",
		Reason: "LookPath resolves a local payload before constructing the platform sandbox arguments. The lookup starts no process and does not certify the payload.",
	},
	{
		Key: "cmd/desktrain/hold.go::held::<unresolved>",
		Reason: "the reader of the standing orders (internal/orders/check), which the workflow builds from the same checkout and names " +
			"with --orders-check. It is no forge CLI: it reads this one repository through deskkit's read-only CI backend.",
	},
	{Key: "cmd/cellctl/comms_repin.go::probeCodex::<unresolved>", Reason: "The Codex executable resolved from PATH is hashed and queried with --version to pin the contained reader. It is a local harness version probe, not a forge CLI; no inference or authentication command is invoked."},
	{
		Key: "cmd/cellctl/hotfix.go::hotfixRunTimeout::<unresolved>",
		Reason: "the local hotfix overlay's build runner (cellctl hotfix install): git and the Go toolchain " +
			"for the compiled-in public repository, plus the staged binary's --version, each run as the " +
			"invoking user with an environment set from scratch. argv[0] is a parameter because the callers " +
			"name three different local programs; none is a forge CLI and no credential is in that " +
			"environment. It registers the blind spot and grants no forge permit.",
	},
	{
		Key: "cmd/deskevidence/statusgen.go::installedCommand::<unresolved>",
		Reason: "installedCommand starts statusgen, for a fixed set of closure audits (statusgenAudit), and " +
			"deskread, for the reads right after one (forgeReads). InstalledTool verifies the installed path " +
			"before launch. Only an explicitly permitted audit can receive a verifier credential. Neither is " +
			"a forge CLI.",
	},
	{
		Key: "cmd/deskrebaseline/facts.go::gitOutput::<unresolved>",
		Reason: "gitOutput reads local history using /usr/bin/git verified by SystemGit. Its environment " +
			"disables lazy fetching and all transport protocols. This local Git command needs no forge CLI permit.",
	},
	{
		Key: "internal/deskkit/hotfixself.go::pinnedVersionReal::<unresolved>",
		Reason: "the hotfix startup check runs the pinned desk binary with --version after checking its " +
			"ownership and manifest digest. The probe receives only the fixed desk PATH. A subsequent " +
			"fallback uses DeskChildEnv after removing the fallback, overlay and bin directory variables. " +
			"Neither step invokes a forge CLI.",
	},
	{
		Key: "internal/deskkit/hotfixexec_windows.go::hotfixExecFallback::<unresolved>",
		Reason: "Windows has no exec: the hotfix overlay is unsupported there, and this keeps the package " +
			"building by running the pinned fallback binary as a child. argv[0] is the pinned desk binary " +
			"path, not a forge CLI. It registers the blind spot and grants no forge permit.",
	},
	{
		Key: "internal/deskkit/layaadvisor.go::LayaAdvisor.Predict::<unresolved>",
		Reason: "runs an explicitly approved operator-selected local inference executable, never wired into " +
			"default routing; receives a JSON assessment and an offline-only environment without inherited " +
			"forge credentials. Intended as a local model process, not a forge CLI. The configurable argv[0] " +
			"cannot be proven by this scanner: retain could-not-check until an owner-approved executable " +
			"and network-denying/read-only sandbox are available. This row registers the blind spot, grants " +
			"no forge permit or runtime activation, and leaves the owner gate in place.",
	},
	{
		Key: "loopadmin/process/run.go::runObserved::<unresolved>",
		Reason: "the shared process-tree runner for cadence and interactive host harnesses and the " +
			"explicit cellctl scratch run command. Harness callers supply registered claude, codex, or " +
			"Cursor launch argv; scratch run accepts the operator-selected task executable directly, " +
			"which can include a shell or a forge CLI. This dynamic task surface cannot be certified " +
			"forge-free by this scanner: retain could-not-check, not a forge permit. The runner does not " +
			"mint credentials or build forge commands; callers remain responsible for authorized argv " +
			"and environments. Observation callbacks add ownership recording, not executable admission. " +
			"Tests supply compiled local fixtures. The ledger declares this blind spot and leaves the " +
			"forge assertion and credential boundaries intact.",
	},
	{
		Key: "loopadmin/experiments/pirunner/bridge.go::startBridge::<unresolved>",
		Reason: "the pirunner experiment's Node bridge child, built only under the pirunner build tag. " +
			"argv[0] is the Node runtime the caller resolved with exec.LookPath(\"node\") and argv[1] is the " +
			"module's own compiled bridge script (node/dist/bridge.js); no shell is involved. The child's " +
			"environment is replaced with PATH, KUBECONFIG=/dev/null and fixed switches, so no parent " +
			"credential reaches it, and the bridge makes no network or forge call. It is a local runtime, " +
			"not a forge CLI. This row registers the blind spot and grants no forge permit.",
	},
	// cmd/cellctl — the cell launcher (the Go port of the bash script now kept only as a test
	// oracle, tools/cellctl/testdata/cellctl-shell-oracle.sh). It reaches NO forge at all: its one
	// credential path goes through deskkit.RoleTokenForRepo, and its own brief asserts at the
	// source level that the package carries no signing primitive, no certificate package, no
	// bearer-assertion format and no TLS-toolkit shell-out. What it DOES launch is the local
	// surface a launcher has to: the operator's harness, a terminal multiplexer, the two cockpit
	// CLIs it probes by name, and the cell's own operator-owned binaries. None of those is a forge
	// CLI, and none of the argv[0]s is a compile-time constant because the NAME is the thing being
	// selected at run time.
	{
		Key: "cmd/cellctl/cockpit.go::onPath::<unresolved>",
		Reason: "exec.LookPath of a cockpit/harness name held in a variable (tmux, herdr, orca, claude, " +
			"codex); presence probe, launches nothing.",
	},
	{
		Key: "cmd/cellctl/cockpit.go::runBounded::<unresolved>",
		Reason: "the bounded probe runner. It launches whatever its caller names — in this package only " +
			"`orca repo list`, the desktop-app reachability probe — optionally behind timeout/gtimeout. " +
			"Two sites, because the bound is enforced natively when neither of those is installed.",
	},
	{
		Key: "cmd/cellctl/cockpit.go::helpText::<unresolved>",
		Reason: "runs `<cockpit CLI> --help` to probe which verbs and flags the INSTALLED build advertises " +
			"(herdr and orca ship often and their spellings move); reads help text, acts on nothing else.",
	},
	{
		Key: "cmd/cellctl/container.go::Cell.containerRun::<unresolved>",
		Reason: "runs the operator-registered container launcher named by CELL_CONTAINER_LAUNCHER, which " +
			"cell.env must give as an absolute executable path. Executable argv, never eval; the launcher " +
			"is trusted host code that owns its own runtime custody.",
	},
	{
		Key: "cmd/cellctl/peer.go::Cell.peerEffectiveGitConfig::<unresolved>",
		Reason: "runs `git config --list --show-scope --show-origin -z` with the real git found on PATH " +
			"past the peer cell's own git wrapper, under the composed window environment, outside any " +
			"repository and inside CELL_REPO and each CELL_ROOTS checkout, to read which config files, " +
			"credential helpers and credential-bearing keys the window's git would load (#5877). It " +
			"reads local config only; it is not a forge CLI and reaches no network.",
	},
	{
		Key: "cmd/cellctl/cursor.go::cursorHeadlessPreflight::<unresolved>",
		Reason: "runs the Cursor agent executable with --help under a five-second deadline to verify " +
			"its documented noninteractive permission flags. Production passes agent; tests pass a " +
			"compiled local fixture. It launches no model session and is not a forge CLI.",
	},
	{
		Key: "cmd/cellctl/lifecycle.go::interimLifecycle.Restart::<unresolved>",
		Reason: "`cellctl cycle` re-executes cellctl itself (os.Executable()) as `up <cell> --role <role> " +
			"--no-attach --json` to reopen a role window the way up does. argv[0] is this binary's own " +
			"path, not a forge CLI; the child inherits the caller's environment and mints nothing beyond " +
			"what `up` does. It registers the blind spot and grants no forge permit.",
	},
	{
		Key: "cmd/cellctl/cycle.go::deskinstallCursor::<unresolved>",
		Reason: "`cellctl cycle`'s Cursor placement sync runs the cell's own desk-tools deskinstall " +
			"(<DESK_TOOLS_BIN>/deskinstall, as liveClaims reaches desksupervise) with --harness cursor " +
			"--release v<pin> and its --check. argv[0] is that operator-installed desk binary, not a forge " +
			"CLI. It registers the blind spot and grants no forge permit.",
	},
	{
		Key: "cmd/cellctl/deskd.go::cmdDeskd::<unresolved>",
		Reason: "runs the cell's OWN deskd binary at <cell>/bin/deskd (a read daemon, not a forge CLI). " +
			"Attended-only, and the credentials it is handed come from deskkit.RoleTokenForRepo.",
	},
	{
		Key: "cmd/cellctl/env.go::scrubbedHarnessPath::<unresolved>",
		Reason: "exec.LookPath of the harness name (claude|codex) to pin its directory into a scrubbed " +
			"cell's composed PATH; presence probe, launches nothing.",
	},
	{
		Key:    "cmd/cellctl/check.go::Cell.checkScrubbed::<unresolved>",
		Reason: "The platform sandbox runs the local Claude version check inside the cell home. The launcher path depends on the operating system.",
	},
	{
		Key:    "cmd/cellctl/confinement.go::Cell.checkIsolation::<unresolved>",
		Reason: "The platform sandbox runs /usr/bin/true to check local isolation before launching a session. No forge is contacted.",
	},
	{
		Key: "cmd/cellctl/check.go::Cell.codexProbeCtx::<unresolved>",
		Reason: "runs the local Codex harness (argv[0] is `codex`) for `cellctl check`'s Codex rows on a " +
			"house or k8s cell, in the checker's own environment; a harness probe, not a forge CLI.",
	},
	{
		Key: "cmd/cellctl/check.go::codexCmdOn::<unresolved>",
		Reason: "runs the local Codex harness (argv[0] is its path resolved on a scrubbed cell's " +
			"composed PATH by lookPathIn) for `cellctl check`'s Codex rows; a harness probe, " +
			"not a forge CLI.",
	},
	{
		Key: "cmd/cellctl/check.go::lookPathIn::<unresolved>",
		Reason: "exec.LookPath of the harness name (codex) joined onto each absolute entry of a scrubbed " +
			"cell's composed PATH, to resolve the binary `check` runs; presence probe, launches nothing.",
	},
	{
		Key: "cmd/cellctl/lifecycle.go::Cell.liveClaims::<unresolved>",
		Reason: "runs the cell's own desksupervise binary from its pinned desk-tools bin directory " +
			"(`desksupervise status --json --repo <repo> [--root <path>]`) to read the dispatch claims " +
			"this cell's sessions hold, so drain can measure idle. A claims read, not a forge CLI; " +
			"argv[0] is a path joined at run time from the cell's environment.",
	},
	{
		Key: "cmd/cellctl/role_surface.go::liveCockpit.exec::<unresolved>",
		Reason: "the per-role surface runner: launches the cockpit CLI named by its caller (tmux, herdr " +
			"or orca) to list a role's window, tab or terminal and to close exactly that one surface. " +
			"argv is composed by the caller, run through exec.Command with no shell, and is never a " +
			"forge CLI.",
	},
	{
		Key: "cmd/cellctl/launch.go::runForeground::<unresolved>",
		Reason: "the hand-over site: replaces this process, as far as the caller can tell, with the harness " +
			"or with tmux attach. argv is composed by the verb that calls it and is never a forge CLI.",
	},
	{
		Key: "cmd/cellctl/smoke.go::cmdSmoke::<unresolved>",
		Reason: "runs the harness once, read-only and tool-free, to prove a scrubbed cell answers READY. " +
			"argv[0] is the selected harness (claude|codex).",
	},
	{
		Key: "cmd/clusterguard/shim.go::passThrough::<unresolved>",
		Reason: "the cluster-CLI shim's ONE pass-through site. argv[0] is the path clusterguard itself " +
			"resolved from PATH for the CLI name it was invoked as, and the shimmed set is a compiled-in " +
			"five (kubectl, flux, helm, talosctl, k9s) — no forge CLI is in it, and no caller can widen it. " +
			"It is reachable only past the operator opt-in, and never through a shell.",
	},
	{
		Key: "cmd/deskkube/main.go::passThrough::<unresolved>",
		Reason: "the desk kubectl verb's ONE pass-through site. argv[0] is the absolute kubectl path from " +
			"the operator's private deskkube.env, the argv has passed the compiled-in verb policy and the " +
			"per-verb flag policy that refuses the kubeconfig, context, endpoint and TLS flags, and the " +
			"child's environment pins KUBECONFIG to the checked file. No forge CLI is reachable, and never through a shell.",
	},
	{
		Key:    "cmd/deskadvisory/advisory.go::runChecks::<unresolved>",
		Reason: "exec.LookPath of a tool name held in a variable; presence probe, launches nothing.",
	},
	{
		Key: "internal/deskkit/preflight.go::instrumentProbe::<unresolved>",
		Reason: "exec.LookPath of a pinned instrument name extracted from a Verify row, so its bytes can be " +
			"hashed against the pin file; presence-and-digest probe, launches nothing.",
	},
	{
		Key:    "cmd/deskboard/board.go::execGateScores::<unresolved>",
		Reason: "runs the resolved statusgen binary path; the binary is resolved by deskboard's own resolver.",
	},
	{
		Key:    "cmd/deskboard/dispatch.go::nextUpForRoot::<unresolved>",
		Reason: "runs the resolved statusgen binary path.",
	},
	{
		Key:    "cmd/deskboard/nextup.go::resolveStatusgen::<unresolved>",
		Reason: "exec.LookPath for statusgen; presence probe, launches nothing.",
	},
	{
		Key:    "cmd/deskboard/nextup.go::statusgenVersionOf::<unresolved>",
		Reason: "runs the resolved statusgen binary with --version.",
	},
	{
		Key:    "cmd/deskboard/nextup.go::gateScoresForRoot::<unresolved>",
		Reason: "runs the resolved statusgen binary with --gate-scores.",
	},
	{
		Key: "cmd/deskinbox/flow.go::runReaderFn::<unresolved>",
		Reason: "the flow model's reader seam: runs the statusgen or deskboard binary resolveFlowBin resolved " +
			"(`statusgen --bottleneck/--intake-debt/--net-flow --json`, `deskboard throughput --json`). argv[0] is " +
			"a variable because the oracle's ASSAY_STATUSGEN / ASSAY_DESKBOARD overrides may re-point it at a " +
			"specific build; resolveFlowBin REFUSES any override (and any PATH resolution) whose base name, with a " +
			"trailing .exe stripped, is not statusgen / deskboard respectively, so this site cannot be aimed at a " +
			"forge CLI by an environment variable. Read-only readers; never a forge write.",
	},
	{
		Key:    "cmd/deskpreflight/main.go::realOutput::<unresolved>",
		Reason: "the preflight probe seam; the argv comes from deskkit's preflight probe table, not from a caller.",
	},
	{
		Key: "cmd/muhar/selection.go::coverSelector.Prepare::<unresolved>",
		Reason: "runs the Go test binaries muhar -select just built with `go test -c -cover -o` into its own " +
			"temp dir (two sites: `-test.list`, then one `-test.run ^Name$ -test.coverprofile` per test). " +
			"argv[0] is that freshly built path, never a forge CLI; the build itself is a constant `go`.",
	},
	{
		Key: "cmd/muhar/direct.go::directMode.runTest::<unresolved>",
		Reason: "runs the test binary that muhar's internal direct build mode just wrote with `go test -c -o` " +
			"into its own temp dir, in the suite's package directory, with the suite's own test flags. argv[0] is " +
			"that freshly built path, never a forge CLI; the build itself is a constant `go`.",
	},
	{
		Key: "cmd/verifyloop/plan.go::baseQueueRows::<unresolved>",
		Reason: "the canonical queue base read (two sites: exec.LookPath, then exec.Command): runs the statusgen " +
			"binary named by STATUSGEN_BIN, else the one on PATH, as `statusgen --gate-scores --root <root>`. " +
			"Fixed argv after the binary, read-only, JSON on stdout; never a forge CLI and never a write.",
	},
	{
		Key: "cmd/verifyloop/durable.go::landingCommand::<unresolved>",
		Reason: "the Evidence landing's one process builder, under the verifier Git environment: newGitDurable's " +
			"run passes git argvs (remote get-url, add, commit, pull --rebase, rev-parse), and the pre-push " +
			"hook passes the checkout's own hooks/pre-push path. Never a forge CLI; the push is in-process.",
	},
	{
		Key:    "internal/acp/client.go::Spawn::<unresolved>",
		Reason: "spawns the configured agent-protocol server command; not a forge path.",
	},
	{
		Key: "askassay/probe.go::execRead::<unresolved>",
		Reason: "the ask-pane's ONE subprocess site, reachable only past GuardReadOnly — a closed default-deny " +
			"allow-list of binaries, verbs and HTTP methods. It CAN launch `gh` (two registry questions read " +
			"issue counts through it), which is worth stating plainly: the stream brief describes this as a " +
			"vestigial binary-present probe that could simply be dropped, and the tree does not agree — dropping " +
			"`gh` from readOnlyBinaries would remove two answers, not a dead check. Retiring it needs the answers " +
			"re-sourced through the interface first, which is a brief of its own.",
	},
	{
		Key:    "internal/deskkit/callout.go::Callout.Run::<unresolved>",
		Reason: "runs an operator-configured callout binary by path; not a forge path.",
	},
	{
		Key:    "internal/deskkit/preflight.go::coldMintProbe::<unresolved>",
		Reason: "runs the resolved desktoken binary; the identity layer, deliberately outside the interface (D2).",
	},
	{
		Key: "internal/deskkit/preflight.go::ambientLoginProbe::<unresolved>",
		Reason: "runs the `gh` path resolved one line earlier by exec.LookPath (the AllowedInvocations row for " +
			"this func covers the forge-CLI permit); argv[0] is the resolved variable, so it lands here as a " +
			"blind-spot ledger row. It launches `gh api user` to read the ambient identity and, after a " +
			"\"not logged in\" answer, `gh auth token` to see whether a stored credential is still readable " +
			"(the answer is only tested for being empty) — the D2 identity layer, deliberately outside the " +
			"interface — never a write.",
	},
	{
		Key: "cmd/scanloop/lane.go::RealExec::<unresolved>",
		Reason: "starts deskscanbody from this tool's own install folder (OwnProgram with that one name), which " +
			"judges text before it is made public; never a forge CLI. Every other launch there is a literal.",
	},
	{
		Key: "cmd/fanoutloop/admissionpreview.go::liveOccupancy::<unresolved>",
		Reason: "starts `deskclaim-ref list` from this tool's own install folder (OwnProgram with that one name) " +
			"to count live dispatch claims; never a forge CLI.",
	},
	{
		Key: "cmd/deskrebaseline/native.go::recordCheckChange::<unresolved>",
		Reason: "runs `statusgen check-change` at the path of the installed statusgen (InstalledTool with that " +
			"one name); not a forge CLI.",
	},
	{
		Key:    "internal/deskkit/riskcallout.go::runRiskCallout::<unresolved>",
		Reason: "runs the configured risk-classifier binary by path; not a forge path.",
	},
	{
		Key: "internal/deskkit/untrustscan.go::runSemgrep::<unresolved>",
		Reason: "runs the Semgrep engine by resolved path (opts.SemgrepPath or `semgrep` on PATH) over a temp " +
			"copy of the sample with metrics and the version check disabled; not a forge CLI. argv[0] is a variable " +
			"so the checker cannot prove the binary, hence a ledger row, not a permit — Semgrep is a static-analysis " +
			"engine, never a forge surface.",
	},
	{
		Key: "cmd/desksupervise/live.go::showClaim::<unresolved>",
		Reason: "the SINGLE exec site (readLiveClaims' enumeration and reconcile.go's live claim reader " +
			"both route through it) that runs the target repo's own tools/dispatch-claim.sh `show` verb " +
			"(the SAME consumer-repo claim script cmd/deskdispatch/dispatch.go's stepClaim shells to, " +
			"resolved at runtime under --root/--claim-root, never a compile-time literal) to read one " +
			"dispatch claim's state/owner/branch. Not a forge CLI: it is a script this tree does not " +
			"ship, external to every consumer repo it runs against.",
	},
	{
		Key: "internal/deskkit/migrate.go::runStatusgenRegen::<unresolved>",
		Reason: "runs the resolved statusgen binary path for a statusgen-regen migration op; the binary " +
			"is resolved by resolveStatusgenBinary (STATUSGEN_BIN or `statusgen` on PATH — the installed, " +
			"sha256-verified pinned release), never a forge CLI. Mirrors deskboard's execGateScores row.",
	},
	{
		Key:    "internal/deskkit/migrate.go::resolveStatusgenBinary::<unresolved>",
		Reason: "exec.LookPath of the STATUSGEN_BIN env value for a presence probe; launches nothing, and the bare `statusgen` fallback in the same func is a compile-time literal. Not a forge path. Mirrors deskboard's nextup.go::resolveStatusgen row.",
	},
}

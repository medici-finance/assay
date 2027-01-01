package deskkit

// roletoken.go — the two identity facts a desk verb needs before it touches the forge:
// WHICH App role this session acts as, and the installation TOKEN that role authenticates
// with.
//
// WHY THEY LIVE TOGETHER, AND HERE. Both were previously per-command: the loop-to-role
// table was private to the boot verb, and each write verb carried its own copy of "shell
// out to the token minter, read the file it names". A read verb that needed the same
// token therefore had no way to ask for one, and the read path fell through to whatever
// account the ambient `gh` keyring happened to hold. Under a config home that is not the
// operator's own that account cannot authenticate, so every private repo came back 401 —
// the board went blind to exactly the queue it exists to surface. Worse than the 401: an
// unusable keyring account has been observed to make GraphQL reads return a bogus
// rate-limit error, and some GraphQL reads return an empty list rather than an error at
// all. A false-empty read is an absence that looks like an answer, which is the one shape
// this codebase treats as unacceptable.
//
// FAIL CLOSED, AND NEVER PRINT THE TOKEN. Every failure below is a typed refusal that
// names the role and the token PATH. The token VALUE is never placed in an error, a log
// line, or an audit record — only the path is.

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/credential"
)

// loopTokenRoles maps a desk LOOP name (what a session presents in $DESK_LOOP, and what a
// human arms a STOP.<name> flag on) to the APP role whose installation token that session
// mints and acts under.
//
// The two vocabularies are genuinely different — a loop is a WINDOW, a role is an App
// IDENTITY — and keeping them separate is why a session names its role once rather than
// spelling both halves at every call site and eventually spelling them apart.
var loopTokenRoles = map[string]string{
	"the-desk":    "desk",
	"worker-desk": "worker",
	"review-desk": "reviewer",
	"verify-desk": "verifier",
	"intake-desk": "issue-loop",
}

// LoopTokenRoles returns a COPY of the loop-to-App-role table, so a caller that ranges
// over it cannot mutate the shared one.
func LoopTokenRoles() map[string]string {
	out := make(map[string]string, len(loopTokenRoles))
	for k, v := range loopTokenRoles {
		out[k] = v
	}
	return out
}

// TokenRoleForLoop returns the App role a loop acts under. ok=false means the loop has no
// App identity — which is a refusal at every call site, never a default role.
//
// The loop is resolved through the loop-name registry (CanonicalLoopName) FIRST, so a
// window still presenting a retired spelling (`pr-review-desk`, `batch-fanout`) mints the
// same App role as its canonical name. An unknown name stays ok=false.
func TokenRoleForLoop(loop string) (role string, ok bool) {
	canonical, known := CanonicalLoopName(loop)
	if !known {
		return "", false
	}
	r, ok := loopTokenRoles[canonical]
	return r, ok
}

// LoopsWithTokenRole lists the loop names that have an App role, sorted, for a message
// that has to tell the reader what to export.
func LoopsWithTokenRole() []string {
	out := make([]string, 0, len(loopTokenRoles))
	for loop := range loopTokenRoles {
		if IsKnownLoopName(loop) {
			out = append(out, loop)
		}
	}
	sort.Strings(out)
	return out
}

// RequireLoopIdentity is the check every OUTWARD verb makes before it writes anything:
// this session must present a loop identity in $DESK_LOOP.
//
// WHAT IT PROTECTS. The kill switch's per-loop halt is `STOP.<loop>`, matched against
// $DESK_LOOP. With the variable unset there is nothing to match, so a STOP.<name> flag a
// human is holding never fires and the stop silently fails — the session keeps writing
// while the operator believes it has been halted. The boot verb has checked this since it
// was written; an outward verb run OUTSIDE a booted window did not, which is the gap.
//
// It cannot EXPORT the variable — a child process has no reach into its caller's shell —
// so the refusal carries the exact line to run. An UNRECOGNISED name is could-not-check
// (exit 6), never "some other loop": a name nothing recognises tells you nothing about
// whether a stop is held, and reading it as an answer is how a silent failure gets
// reported as clean. That is the same three-state rule the kill switch itself applies.
func RequireLoopIdentity(verb string) error {
	raw := strings.TrimSpace(os.Getenv(loopEnv))
	if raw == "" {
		return Refused(fmt.Sprintf(
			"%s: $%s is unset, so a STOP.<loop> flag a human is holding would never match this session "+
				"and the stop would silently fail. Run `export %s=<loop>` in THIS shell — one of: %s — "+
				"then re-run %s. (%s is a child process; it cannot export into your shell.)",
			verb, loopEnv, loopEnv, strings.Join(KnownLoopNames(), ", "), verb, verb))
	}
	if _, known := LoopFlagNames(raw); !known {
		return Unverifiable(fmt.Sprintf(
			"%s: $%s=%q is not a loop name the kill switch recognises, so whether a stop flag is held for "+
				"this session CANNOT be established — that is could-not-check, never 'no stop held'. "+
				"Known loop names: %s.",
			verb, loopEnv, raw, strings.Join(KnownLoopNames(), ", ")), nil)
	}
	return nil
}

// SessionTokenRole resolves the App role THIS session acts as, from the loop identity it
// presents. It fails closed at each step and never guesses a role: acting under the wrong
// App identity is the failure it exists to prevent, and a guessed one would be
// indistinguishable from a correct one in the audit trail.
func SessionTokenRole(verb string) (role, loop string, err error) {
	if err := RequireLoopIdentity(verb); err != nil {
		return "", "", err
	}
	names, _ := LoopFlagNames(strings.TrimSpace(os.Getenv(loopEnv)))
	loop = names[0]
	role, ok := TokenRoleForLoop(loop)
	if !ok {
		return "", loop, Unverifiable(fmt.Sprintf(
			"%s: loop %q has no App role, so which identity this session should act under cannot be "+
				"established. Loops that carry an App role: %s.",
			verb, loop, strings.Join(LoopsWithTokenRole(), ", ")), nil)
	}
	return role, loop, nil
}

// RequireLoopRole is the credential half of role separation (#6069): a desk window takes
// only the credential of the App role its own loop acts under, read from the same
// loopTokenRoles table every other caller uses.
//
// It answers in three states:
//
//   - nil when role is not any loop's App role (a by-name identity such as cell-issues,
//     release-runner, auditor or intake-loop), when $DESK_LOOP is unset (an operator's shell
//     or a scrubbed cold-mint probe, not a desk window), or when the loop acts as role;
//   - Refused (exit 5) when the loop acts as a DIFFERENT role;
//   - Unverifiable (exit 6) when $DESK_LOOP names no known loop or a loop with no App role.
//
// loop and loopRole name the window's canonical loop and its role whenever they resolved.
// This is a client-side guard against a window borrowing another role by mistake. It is not
// a boundary: a session controls its own environment. Separation comes from one config home
// per role window, holding only the role keys the tools run in that window act as (a
// worker-desk or verify-desk window also holds desk, which deskdispatch stamps as, and
// claims as except for a verifier dispatch from verify-desk, which claims as verifier; the
// per-window table is in the desk-shell reference, §Role separation), and a
// separate OS user per role is what makes that split a boundary.
func RequireLoopRole(verb, role string) (loop, loopRole string, err error) {
	if !loopBoundRole(role) || strings.TrimSpace(os.Getenv(loopEnv)) == "" {
		return "", "", nil
	}
	loopRole, loop, err = SessionTokenRole(verb)
	if err != nil {
		return loop, "", err
	}
	if loopRole != role {
		return loop, loopRole, Refused(fmt.Sprintf(
			"%s: this window's loop %q acts as the %q role, so it does not take the %q credential (#6069). "+
				"Run this from the %s window, whose own config home holds that credential. A deliberate "+
				"cross-role use passes --cross-role \"<reason>\", which the audit log records.",
			verb, loop, loopRole, role, strings.Join(loopsActingAs(role), " or ")))
	}
	return loop, loopRole, nil
}

// CrossRoleReason is the override a verb whose posting identity is FIXED by design passes to
// desktoken: deskreply posts as worker (except on the verifier's own PR from the verifier's
// own loop, which needs no override: #9515), deskevidence always as verifier. It returns ""
// when RequireLoopRole would admit the mint anyway, so the override is recorded only when it
// is actually used.
func CrossRoleReason(verb, role string) string {
	loop, loopRole, err := RequireLoopRole(verb, role)
	if err == nil || ExitCodeOf(err) != ExitRefused {
		return ""
	}
	return crossRoleText(verb, role, loop, loopRole)
}

// CrossRoleReasonFor is CrossRoleReason for a command PRINTED for another shell to run: the
// reader's loop is named, not read from this process. deskdispatch prints claim commands that
// run under the dispatching window's loop, or under the loop a dispatched agent runs as. It
// returns "" when that loop takes role anyway, and when loop is empty or unknown (the printed
// command then meets desktoken's own check, which fails closed).
func CrossRoleReasonFor(loop, verb, role string) string {
	if !loopBoundRole(role) {
		return ""
	}
	names, ok := LoopFlagNames(strings.TrimSpace(loop))
	if !ok {
		return ""
	}
	loopRole, ok := TokenRoleForLoop(names[0])
	if !ok || loopRole == role {
		return ""
	}
	return crossRoleText(verb, role, names[0], loopRole)
}

func crossRoleText(verb, role, loop, loopRole string) string {
	return fmt.Sprintf("%s posts as the %s App by design; loop %s acts as %s", verb, role, loop, loopRole)
}

// loopBoundRole reports whether some loop acts under role.
func loopBoundRole(role string) bool {
	return len(loopsActingAs(role)) > 0
}

// loopsActingAs lists the loops whose App role is role, sorted.
func loopsActingAs(role string) []string {
	var out []string
	for loop, r := range loopTokenRoles {
		if r == role {
			out = append(out, loop)
		}
	}
	sort.Strings(out)
	return out
}

// tokenMinter is the seam the token lookup runs through. Production runs the credential
// provider IN PROCESS (providerMint, credentialprovider.go) — no child process, no PATH
// lookup, so a host with no `desktoken` binary on PATH mints exactly as one with it; a test
// replaces it so no real App credential is needed. It returns the PATH of the cached token
// file — the provider hands back a path and the caller reads it, never a token in an error.
var tokenMinter = func(role, owner string) (path string, stderr string, err error) {
	return providerMint(role, owner)
}

// SetRoleTokenMinter installs fn as the process's token minter and returns a function that
// restores the previous one. It is the TEST seam for the lookup below, exported for the same
// reason SetGitHubCustodyMinter is: the binaries that own the hot call paths
// (cmd/deskboard, cmd/deskflip) live in other packages, and the assertion those packages
// need — "how many times did this process actually fork the minter" — cannot be made from
// outside without a way to supply a minter that does not.
//
// It grants no capability that is not already granted: SetGitHubCustodyMinter replaces the
// whole custody step, of which this is one part. Production installs nothing and gets the
// in-process provider.
func SetRoleTokenMinter(fn func(role, owner string) (path, stderr string, err error)) (restore func()) {
	prev := tokenMinter
	if fn != nil {
		tokenMinter = fn
	}
	return func() { tokenMinter = prev }
}

// --- The per-process memo ---------------------------------------------------------------
//
// WHY A MEMO AT ALL. Every desk verb's forge reads authenticate as a minted App
// installation token, and until this memo existed the lookup below forked the `desktoken`
// binary on EVERY call — once per repository per read, with no layer above it caching
// anything (the resolver seam in forgeresolve.go reads custody at call time by design).
// Measured on one operating desk host: 140 desktoken invocations per `deskboard actions
// --delta` tick over 10 repositories, 99.7% of which reported "reused cached" (#1036).
// The memo makes one verb invocation mint at most once per account. (The lookup no longer
// forks at all — it runs the credential provider in process — but each mint is still a
// guard check, a cache probe and possibly a network round trip, so the memo stays.)
//
// WHAT IT IS NOT. It is not an on-disk cache: nothing here is written to a file, nothing is
// shared between processes, and a new invocation starts empty. The on-disk reuse window
// already exists — it is desktoken's own 50-minute token cache — and a second one in front
// of it would be two caches of one fact.

// roleTokenMemoMaxAge bounds how long ONE PROCESS may reuse a token it already obtained.
//
// 45 minutes is DERIVED, not chosen. The provider reuses its on-disk cache for 50 minutes
// (credential.ReuseWindow), and GitHub's installation tokens live about 60. A memo
// that outlived the minter's own reuse window would hand back a token the minter would
// have replaced — the one way a memo could make a verb FAIL where it previously succeeded.
// This constant must stay strictly under credential.ReuseWindow; each names the other
// so the two cannot drift apart silently.
const roleTokenMemoMaxAge = 45 * time.Minute

// roleOwnerKey is the memo key. It is the PAIR, always. A GitHub App installation token
// resolves only the repositories of ITS installation, so a memo keyed on the role alone
// would hand one account's token to another account's read — which does not surface as a
// 401 but as "could not resolve to a repository" several calls downstream, reading like a
// missing repo rather than a wrong identity. That is the failure RoleTokenForOwner's own
// doc comment already names, and the reason the key is not narrowed.
type roleOwnerKey struct{ role, owner string }

type roleTokenMemoEntry struct {
	token string
	path  string
	at    time.Time
	// expires is the token's own expiry as the provider reports it for the cache file (the
	// recorded mint expiry, or the conservative mtime + reuse-window bound for a legacy
	// cache). Zero means unknown, and only the age bound applies.
	expires time.Time
}

// roleTokenExpirySkew is how far ahead of a token's reported expiry the memo stops handing
// it out, so a verb never starts a forge call with a token about to die mid-request.
const roleTokenExpirySkew = 5 * time.Minute

// roleTokenMinLife is the life a token must have left to be handed out, set for the span of one
// lookup by a caller whose work is long (RequireRoleTokenLife). Zero applies no such bound.
// Guarded by roleTokenMu.
var roleTokenMinLife time.Duration

// RequireRoleTokenLife makes GitHub App token lookups hand out only a token with at least d
// left, until the returned function restores the previous bound: a memo entry or cached token
// with less is replaced by a fresh mint of the SAME role on the SAME account. It only narrows
// reuse; a mint that fails still refuses, and a GitLab credential is unaffected.
func RequireRoleTokenLife(d time.Duration) (restore func()) {
	roleTokenMu.Lock()
	defer roleTokenMu.Unlock()
	prev := roleTokenMinLife
	roleTokenMinLife = d
	return func() {
		roleTokenMu.Lock()
		defer roleTokenMu.Unlock()
		roleTokenMinLife = prev
	}
}

func requiredRoleTokenLife() time.Duration {
	roleTokenMu.Lock()
	defer roleTokenMu.Unlock()
	return roleTokenMinLife
}

// roleTokenNow is the clock the age guard reads. A package var so a test can age an entry
// without sleeping for 45 minutes.
var roleTokenNow = time.Now

var (
	roleTokenMu    sync.Mutex
	roleTokenMemo  = map[roleOwnerKey]roleTokenMemoEntry{}
	roleTokenMints int
)

// RoleTokenMints reports how many times THIS PROCESS actually ran the token minter — memo
// hits are not counted. It exists because that is the assertion a caller's own test needs
// and there is otherwise no way to make it: counting calls INTO RoleTokenForOwner counts
// memo hits, and counting audit rows measures a different tool's behaviour. It carries no
// identity and never appears in any output.
func RoleTokenMints() int {
	roleTokenMu.Lock()
	defer roleTokenMu.Unlock()
	return roleTokenMints
}

// resetRoleTokenMemo drops every entry and zeroes the counter. Test-only: unexported
// precisely so no binary can clear a memo mid-run and re-fork what it already holds.
func resetRoleTokenMemo() {
	roleTokenMu.Lock()
	defer roleTokenMu.Unlock()
	roleTokenMemo = map[roleOwnerKey]roleTokenMemoEntry{}
	roleTokenMints = 0
}

// lookupRoleTokenMemo returns a live entry for k, or ok=false when there is none or the one
// there has aged past roleTokenMemoMaxAge. An aged entry is DELETED on the way out rather
// than left to be re-tested on every later call.
func lookupRoleTokenMemo(k roleOwnerKey) (roleTokenMemoEntry, bool) {
	roleTokenMu.Lock()
	defer roleTokenMu.Unlock()
	e, ok := roleTokenMemo[k]
	if !ok {
		return roleTokenMemoEntry{}, false
	}
	now := roleTokenNow()
	if roleTokenMinLife > 0 && (e.expires.IsZero() || e.expires.Sub(now) < roleTokenMinLife) {
		delete(roleTokenMemo, k)
		return roleTokenMemoEntry{}, false
	}
	if now.Sub(e.at) >= roleTokenMemoMaxAge || (!e.expires.IsZero() && !now.Before(e.expires.Add(-roleTokenExpirySkew))) {
		delete(roleTokenMemo, k)
		return roleTokenMemoEntry{}, false
	}
	return e, true
}

// storeRoleTokenMemo records a SUCCESSFUL lookup. Failures are never stored — see
// RoleTokenForOwner.
func storeRoleTokenMemo(k roleOwnerKey, e roleTokenMemoEntry) {
	roleTokenMu.Lock()
	defer roleTokenMu.Unlock()
	roleTokenMemo[k] = e
}

// mintRoleToken runs the minter and counts the mint. The lock is NOT held across the call:
// a mint is a network round trip, and holding a package mutex across it would serialise
// every concurrent forge read in the verb behind the slowest mint.
func mintRoleToken(role, owner string) (path, stderr string, err error) {
	roleTokenMu.Lock()
	roleTokenMints++
	roleTokenMu.Unlock()
	return tokenMinter(role, owner)
}

// OwnerOf returns the account half of an "owner/name" slug. A bare owner is returned
// unchanged, so a caller that only knows the account (an owner-scoped search) can ask for
// its token without inventing a repository name.
func OwnerOf(repo string) string {
	if i := strings.IndexByte(repo, '/'); i >= 0 {
		return repo[:i]
	}
	return repo
}

// RoleTokenForOwner returns the role's App installation token for one ACCOUNT, plus the
// path of the file it was read from.
//
// PER-OWNER, NOT PER-REPO. A GitHub App is installed per account, and an installation
// token resolves only the repositories of ITS installation. A token minted for one owner
// used against another owner's repo does not 401 — it fails with "could not resolve to a
// repository", which reads like a missing repo rather than a wrong identity. So the owner
// is the unit, and the memo below is keyed on it (with the role) rather than on either half.
//
// MEMOISED PER PROCESS. The first lookup for a (role, owner) pair runs the minter; every
// later one in the same process returns the same token and path without a mint, for up to
// roleTokenMemoMaxAge and never past the token's own reported expiry less
// roleTokenExpirySkew. A FAILURE is never memoised — a transient mint failure must not pin
// a refusal for the life of a long-running verb — so every refusal below is reached by
// running the minter, exactly as it was before the memo existed.
func RoleTokenForOwner(role, owner string) (token, path string, err error) {
	role = strings.TrimSpace(role)
	owner = strings.TrimSpace(owner)
	if role == "" {
		return "", "", Unverifiable("no App role named for the token lookup — a token cannot be minted "+
			"for an identity this process cannot name", nil)
	}
	if owner == "" {
		return "", "", Unverifiable(fmt.Sprintf(
			"no account named for the %s App token lookup — an installation token is per account, so "+
				"there is nothing to mint against", role), nil)
	}
	key := roleOwnerKey{role: role, owner: owner}
	if e, ok := lookupRoleTokenMemo(key); ok {
		return e.token, e.path, nil
	}
	path, stderr, err := mintRoleToken(role, owner)
	if err != nil {
		detail := minterErrorDetail(stderr)
		if detail == "" {
			detail = err.Error()
		}
		return "", path, Unverifiable(fmt.Sprintf(
			"cannot mint the %s App installation token for %s (%s)", role, owner, detail), err)
	}
	if path == "" {
		return "", "", Unverifiable(fmt.Sprintf(
			"the token minter returned no path for the %s App installation token on %s", role, owner), nil)
	}
	b, rerr := os.ReadFile(path)
	if rerr != nil {
		return "", path, Unverifiable(fmt.Sprintf(
			"cannot read the %s App installation token at %s", role, path), rerr)
	}
	token = strings.TrimSpace(string(b))
	if token == "" {
		return "", path, Unverifiable(fmt.Sprintf(
			"the %s App installation token at %s is empty", role, path), nil)
	}
	entry := roleTokenMemoEntry{token: token, path: path, at: roleTokenNow()}
	if exp, _, eerr := credential.CacheExpiry(path); eerr == nil {
		entry.expires = exp
	}
	storeRoleTokenMemo(key, entry)
	NoteGitHubTokenFile(token, path)
	return token, path, nil
}

// minterErrorDetail extracts the one line of the minter's stderr worth quoting as
// the failure detail. The minter now emits the P3 effective-config echo (the
// "assay-config: ..." lines) on stderr BEFORE any error, so a naive firstLine
// would quote the echo header instead of the actual refusal. This skips the echo
// lines and returns the first real line, falling back to firstLine when there is
// nothing but echo (or nothing at all).
func minterErrorDetail(stderr string) string {
	for _, ln := range strings.Split(stderr, "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "assay-config:") {
			continue
		}
		return t
	}
	return firstLine(stderr)
}

// RoleTokenForRepo is RoleTokenForOwner keyed by a repository slug, for the callers that
// hold one.
func RoleTokenForRepo(role, repo string) (token, path string, err error) {
	return RoleTokenForOwner(role, OwnerOf(repo))
}

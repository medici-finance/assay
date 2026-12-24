package cred

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const loopEnv = "DESK_LOOP"

// loopRoles are the loops that carry an App role, sorted by loop.
var loopRoles = [][2]string{{"intake-desk", "issue-loop"}, {"review-desk", "reviewer"}, {"the-desk", "desk"},
	{"verify-desk", "verifier"}, {"worker-desk", "worker"}}

// RoleForLoop names the App role a loop acts as; retired loop names resolve.
func RoleForLoop(loop string) (string, bool) {
	name, ok := kit.CanonicalLoopName(loop)
	for _, lr := range loopRoles {
		if ok && lr[0] == name {
			return lr[1], true
		}
	}
	return "", false
}

// RoleLoops names every loop that has an App role.
func RoleLoops() (loops []string) {
	for _, lr := range loopRoles {
		loops = append(loops, lr[0])
	}
	return loops
}

// SessionRole names the role and loop this session acts as.
func SessionRole(verb string) (role, loop string, err error) {
	if err := kit.RequireLoopIdentity(verb); err != nil {
		return "", "", err
	}
	names, _ := kit.LoopFlagNames(strings.TrimSpace(os.Getenv(loopEnv)))
	loop = names[0]
	role, ok := RoleForLoop(loop)
	if !ok {
		return "", loop, kit.Unverifiable(fmt.Sprintf("%s: loop %q has no App role, so which identity this session should act under cannot be "+
			"established. Loops that carry an App role: %s.", verb, loop, strings.Join(RoleLoops(), ", ")), nil)
	}
	return role, loop, nil
}

func loopsActingAs(role string) (loops []string) {
	for _, lr := range loopRoles {
		if lr[1] == role {
			loops = append(loops, lr[0])
		}
	}
	return loops
}

// RequireLoopRole refuses a role that another loop than this session's acts as.
func RequireLoopRole(verb, role string) (loop, loopRole string, err error) {
	owners := loopsActingAs(role)
	if len(owners) == 0 || strings.TrimSpace(os.Getenv(loopEnv)) == "" {
		return "", "", nil
	}
	loopRole, loop, err = SessionRole(verb)
	if err == nil && loopRole != role {
		err = kit.Refused(fmt.Sprintf("%s: this window's loop %q acts as the %q role, so it does not take the %q credential (#6069). "+
			"Run this from the %s window, whose own config home holds that credential. A deliberate "+
			"cross-role use passes --cross-role \"<reason>\", which the audit log records.", verb, loop, loopRole, role, strings.Join(owners, " or ")))
	}
	return loop, loopRole, err
}

// CrossRoleReason is the recorded reason a fixed-identity verb gives for acting
// as a role other than the loop's; empty when it does not.
func CrossRoleReason(loop, verb, role string) string {
	names, ok := kit.LoopFlagNames(strings.TrimSpace(loop))
	if !ok || len(loopsActingAs(role)) == 0 {
		return ""
	}
	own, ok := RoleForLoop(names[0])
	if !ok || own == role {
		return ""
	}
	return crossRoleText(verb, role, names[0], own)
}

func crossRoleText(verb, role, loop, own string) string {
	return fmt.Sprintf("%s posts as the %s App by design; loop %s acts as %s", verb, role, loop, own)
}

// CrossRoleOverride is the audit text for a role taken outside its loop.
func CrossRoleOverride(loop, own, role, reason string) string {
	return fmt.Sprintf("cross-role override: loop=%s acts-as=%s role=%s reason=%q", loop, own, role, reason)
}

// WriteVerbOverride admits the two verbs that always post as one role.
func WriteVerbOverride(verb, role string) (override string, err error) {
	loop, own, err := RequireLoopRole(verb, role)
	fixed := verb == "deskreply" && role == "worker" || verb == "deskevidence" && role == "verifier"
	if err == nil || !fixed || kit.ExitCodeOf(err) != kit.ExitRefused {
		return "", err
	}
	return CrossRoleOverride(loop, own, role, crossRoleText(verb, role, loop, own)), nil
}

const (
	memoAge    = 45 * time.Minute
	expirySkew = 5 * time.Minute
)

type memoToken struct {
	token, path string
	at, expires time.Time
}

var (
	memoMu  sync.Mutex
	memo    = map[[2]string]memoToken{}
	minLife time.Duration
	// Client carries the mint requests a verb makes for itself.
	Client = &http.Client{Transport: counted{}, Timeout: 30 * time.Second}
)

// RequireTokenLife asks later mints for a token that lasts at least d.
func RequireTokenLife(d time.Duration) (restore func()) {
	memoMu.Lock()
	defer memoMu.Unlock()
	prev := minLife
	minLife = d
	return func() { memoMu.Lock(); minLife = prev; memoMu.Unlock() }
}

func remembered(key [2]string) (memoToken, time.Duration) {
	memoMu.Lock()
	defer memoMu.Unlock()
	e, now := memo[key], time.Now()
	short := minLife > 0 && (e.expires.IsZero() || e.expires.Sub(now) < minLife)
	if short || now.Sub(e.at) >= memoAge || !e.expires.IsZero() && !now.Before(e.expires.Add(-expirySkew)) {
		delete(memo, key)
		return memoToken{}, minLife
	}
	return e, minLife
}

// RoleToken gives a role's App token for the account that owns repo, minting at
// most once per account and process while it stays fresh.
func RoleToken(role, repo string) (token, path string, err error) {
	role = strings.TrimSpace(role)
	owner, _, _ := strings.Cut(repo, "/")
	owner = strings.TrimSpace(owner)
	fail := func(cause error, format string, args ...any) (string, string, error) {
		return "", path, kit.Unverifiable(fmt.Sprintf(format, args...), cause)
	}
	if role == "" {
		return fail(nil, "no App role named for the token lookup — a token cannot be minted for an identity this process cannot name")
	}
	if owner == "" {
		return fail(nil, "no account named for the %s App token lookup — an installation token is per account, so "+
			"there is nothing to mint against", role)
	}
	key := [2]string{role, owner}
	e, life := remembered(key)
	if e.token != "" {
		return e.token, e.path, nil
	}
	path, err = mintForVerb(role, owner, life)
	if err != nil {
		return fail(err, "cannot mint the %s App installation token for %s (%s)", role, owner, err)
	}
	if token, err = mintedToken(role, owner, path); err != nil {
		return "", path, err
	}
	e = memoToken{token: token, path: path, at: time.Now()}
	e.expires, _, _ = CacheExpiry(path)
	memoMu.Lock()
	memo[key] = e
	memoMu.Unlock()
	return token, path, nil
}

// mintedToken reads what a minter left at path.
func mintedToken(role, owner, path string) (token string, err error) {
	fail := func(cause error, format string, args ...any) (string, error) {
		return "", kit.Unverifiable(fmt.Sprintf(format, args...), cause)
	}
	if path == "" {
		return fail(nil, "the token minter returned no path for the %s App installation token on %s", role, owner)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fail(err, "cannot read the %s App installation token at %s", role, path)
	}
	if token = strings.TrimSpace(string(raw)); token == "" {
		return fail(nil, "the %s App installation token at %s is empty", role, path)
	}
	return token, nil
}

// mintForVerb audits as desktoken does, whichever verb asked.
func mintForVerb(role, owner string, life time.Duration) (string, error) {
	if err := kit.Guard(); err != nil {
		return "", err
	}
	digest := kit.ArgsDigest([]string{role, "--repo", owner})
	audit := func(verb string, err error, detail string) {
		_ = kit.Log(kit.Entry{Tool: "desktoken", Verb: verb, ArgsDigest: digest, Result: kit.ResultForError(err), Detail: detail})
	}
	m, err := RoleMint(role)
	if err != nil {
		audit("mint", err, err.Error())
		return "", err
	}
	m.Owner, m.MinRemaining = owner, life
	row := func() {}
	c, err := GitHub(m, Client, func(verb string, err error, detail string) { row = func() { audit(verb, err, detail) } })
	if !c.Reused { // a reuse changed nothing
		row()
	}
	return c.Path, err
}

type counted struct{}

func (counted) RoundTrip(r *http.Request) (*http.Response, error) {
	kit.CountForgeCall()
	return http.DefaultTransport.RoundTrip(r)
}

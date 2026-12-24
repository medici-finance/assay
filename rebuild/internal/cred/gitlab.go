package cred

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	rotateWait = 60 * time.Second
	selfCheck  = "/user"
)

// GitLabFile is the name of a role's GitLab token file.
func GitLabFile(role string) string { return "gitlab-" + role + ".token" }

// GitLab checks a role's token file and, with rotate, swaps the token for a new
// one at the forge. base is the REST v4 base.
func GitLab(role, base string, rotate bool, c *http.Client, audit Audit) (Credential, error) {
	verb := "custody-read"
	if rotate {
		verb = "rotate"
	}
	if err := wired(verb, c, audit); err != nil {
		return Credential{}, err
	}
	if err := kit.Guard(); err != nil {
		return Credential{}, err
	}
	cred, detail, err := gitlabToken(role, strings.TrimSpace(base), rotate, c)
	if err != nil {
		audit(verb, err, err.Error())
		return Credential{}, err
	}
	audit(verb, nil, detail)
	return cred, nil
}

func gitlabToken(role, base string, rotate bool, c *http.Client) (none Credential, detail string, err error) {
	unverifiable := func(format string, args ...any) (Credential, string, error) {
		return Credential{}, "", kit.Unverifiable(fmt.Sprintf(format, args...), nil)
	}
	name := GitLabFile(role)
	if !KnownRole(role) {
		return none, "", unknownRole(role)
	}
	if role == "release-runner" && rotate {
		return none, "", kit.Refused("the GitLab release-runner credential is a pipeline trigger token, which has no " +
			"self-rotate endpoint — rotate it in the project's CI/CD settings, re-provision " + name +
			" (0600), and use --no-rotate to verify custody")
	}
	path, found := findCache(name)
	if !found {
		return unverifiable("gitlab token file not found: no %s on the App-credential search path. Searched: %s. "+
			"Provision the role's initial PAT (0600) into one of those directories via a group owner "+
			"(the walkthrough records which: %s), or set %s to that directory.",
			name, strings.Join(configDirs(), ", "), provisioningDoc, kit.EnvConfigHome)
	}
	target, fi, err := Lstat(path, true)
	var link *LinkError
	if errors.As(err, &link) {
		return unverifiable("%s", err)
	} else if err != nil {
		return none, "", kit.Unverifiable("cannot stat gitlab token file at "+path, err)
	}
	if b := filepath.Base(target); target != path && strings.HasPrefix(b, "gitlab-") && strings.HasSuffix(b, ".token") && b != name {
		return unverifiable("gitlab custody for role %s at %s links to %s, another role's custody file — refusing to read "+
			"or rotate one role's PAT under another role's name. Point the link at this role's own provisioned token file.", role, path, b)
	}
	if !fi.Mode().IsRegular() {
		return unverifiable("gitlab custody at %s is not a regular file (mode %s); token custody requires a 0600 regular "+
			"file — re-provision the role's PAT there via a group owner", target, fi.Mode())
	}
	if err := OwnerOnly(target, fi); err != nil {
		return unverifiable("%s", err)
	}
	if !rotate {
		_, err := readCustody(target)
		return Credential{Path: path}, fmt.Sprintf("read gitlab %s custody path (--no-rotate: no rotation performed)", role), err
	}
	unlock, err := rotateLock(role, path)
	if err != nil {
		return none, "", err
	}
	defer unlock()
	current, err := readCustody(target)
	if err != nil {
		return none, "", err
	}
	if base == "" {
		return unverifiable("GITLAB_API_BASE is not set — refusing to transmit the role's PAT to a default target. Set it to " +
			"your deployment's REST v4 base (self-hosted: https://gitlab.example.com/api/v4; gitlab.com SaaS: " +
			"https://gitlab.com/api/v4) and re-run.")
	}
	fmt.Fprintf(os.Stderr, "gitlab: rotating role %s token via %s\n", role, base)
	fresh, err := rotateToken(c, base, current)
	if err != nil {
		return none, "", kit.Unverifiable("rotate gitlab token for role "+role, err)
	}
	if err := saveCustody(path, fresh.Token); err != nil {
		return unverifiable("LOCKOUT: rotation succeeded but persisting the new token to %s failed (%v). The previous token "+
			"is now invalid and the new one could not be saved. Recover by re-issuing the role's PAT via a "+
			"group owner (Group > Settings > Access Tokens) and writing it 0600 to %s. The new token value is NOT printed.", path, err, path)
	}
	status, err := checkSelf(c, base, fresh.Token)
	if err != nil {
		return none, "", kit.Unverifiable(fmt.Sprintf("post-rotation self-check for role %s could not be completed: the rotated token is persisted "+
			"at %s but its acceptance by the forge is unverified, so that path is NOT returned as good. "+
			"Re-run the mint once the forge is reachable.", role, path), err)
	}
	if status != 200 {
		prev := ""
		switch old, err := checkSelf(c, base, current); {
		case err != nil:
			prev = "could not be checked (" + err.Error() + ")"
		case old == 200:
			prev = "still ACCEPTED (HTTP 200)"
		default:
			prev = fmt.Sprintf("rejected (HTTP %d)", old)
		}
		return unverifiable("post-rotation self-check FAILED for role %s: GET %s with the NEW token answered HTTP %d; "+
			"the PREVIOUS token was %s. The rotation endpoint reported success and the new token is "+
			"persisted at %s, but the forge did not accept it on a live read, so that path is NOT "+
			"returned as good. If the previous token was still accepted this is the forge propagating "+
			"the rotation — re-run the mint once and it rotates from the persisted value. If NEITHER "+
			"token is accepted the role is locked out: a group owner must re-issue the role's PAT "+
			"(Group > Settings > Access Tokens) and write it 0600 to %s.", role, selfCheck, status, prev, path, path)
	}
	expires := fresh.ExpiresAt
	if expires == "" {
		expires = "per group policy"
	}
	return Credential{Path: path},
		fmt.Sprintf("rotated gitlab %s token in place (expires %s; self-check GET %s %d)", role, expires, selfCheck, status), nil
}

func rotateLock(role, tokenPath string) (func(), error) {
	path := tokenPath + ".lock"
	refuse := func(format string, args ...any) error { return kit.Unverifiable(fmt.Sprintf(format, args...), nil) }
	return lockFile(path, rotateWait, 50*time.Millisecond, func(err error) error {
		return refuse("cannot open the per-role gitlab rotation lock at %s (%v) — REFUSING to rotate unserialised. "+
			"Two overlapping rotations for role %s invalidate each other's token and can leave %s holding "+
			"a dead value with no live successor. Make the directory writable by this user and re-run.", path, err, role, tokenPath)
	}, func(err error) error {
		return refuse("cannot acquire the per-role gitlab rotation lock at %s (%v) — REFUSING to rotate unserialised "+
			"for role %s. A rotation that is not serialised can invalidate a peer's token and leave %s holding a dead value.", path, err, role, tokenPath)
	}, func() error {
		return refuse("another gitlab rotation for role %s has held %s for >%s — REFUSING to start a second, "+
			"overlapping rotation: the two would invalidate each other's token and could leave %s "+
			"holding a dead value with no live successor. Re-run once the other mint finishes, and "+
			"issue mints for one role SEQUENTIALLY rather than in parallel. (The lock is released by "+
			"the OS when its holder exits, so a leftover lock file is never itself the cause — do not "+
			"delete it.) If the role's PAT is ALREADY dead (desk verbs failing 401 invalid_token), "+
			"self-rotation cannot recover it: a group owner must re-issue the role's PAT "+
			"(Group > Settings > Access Tokens) and write it 0600 to %s.", role, path, rotateWait, tokenPath, tokenPath)
	})
}

func gitlabSend(c *http.Client, method, url, token string) (int, []byte, error) {
	cp := *c
	cp.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return Send(&cp, method, url, map[string]string{"PRIVATE-TOKEN": token, "Accept": "application/json"}, nil)
}

func rotateToken(c *http.Client, base, current string) (*Token, error) {
	status, raw, err := gitlabSend(c, "POST", strings.TrimRight(base, "/")+"/personal_access_tokens/self/rotate", current)
	switch {
	case err != nil && status == 0:
		return nil, sendError("rotate", "POST rotate", err)
	case err != nil:
		return nil, fmt.Errorf("read rotate response: %w", err)
	case status != 200 && status != 201:
		return nil, fmt.Errorf("rotate HTTP %d: %s", status, strings.TrimSpace(string(raw)))
	}
	var tok Token
	if err := json.Unmarshal(raw, &tok); err != nil {
		return nil, fmt.Errorf("parse rotate response: %w", err)
	}
	if tok.Token == "" {
		return nil, errors.New("rotation response carried no token")
	}
	return &tok, nil
}

func checkSelf(c *http.Client, base, token string) (int, error) {
	status, _, err := gitlabSend(c, "GET", strings.TrimRight(base, "/")+selfCheck, token)
	if err != nil && status == 0 {
		return 0, sendError("self-check", "GET "+selfCheck, err)
	}
	return status, nil
}

// sendError names the request whose URL could not be built, or the one that failed.
func sendError(request, call string, err error) error {
	if rest, ok := strings.CutPrefix(err.Error(), "create request: "); ok {
		return fmt.Errorf("create %s request: %s", request, rest)
	}
	return fmt.Errorf("%s: %w", call, err)
}

// saveCustody writes through a symlink, never over it.
func saveCustody(path, token string) error {
	target, linked := path, false
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		if target, err = filepath.EvalSymlinks(path); err != nil {
			return fmt.Errorf("resolve custody symlink %s: %w", path, err)
		}
		linked = true
	}
	if err := replacePrivate(target, token); err != nil {
		return err
	}
	got, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read-back %s: %w", path, err)
	}
	if string(got) != token {
		return errors.New("read-back mismatch: persisted token does not match the rotated value")
	}
	if fi, err := os.Lstat(path); linked && (err != nil || fi.Mode()&os.ModeSymlink == 0) {
		return fmt.Errorf("custody symlink at %s did not survive the rotation (it is now a regular file); "+
			"the rotated token must be written THROUGH the link, never over it", path)
	}
	return nil
}

func readCustody(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", kit.Unverifiable("cannot read gitlab token file at "+path, err)
	}
	tok := strings.TrimSpace(string(raw))
	if tok == "" {
		return "", kit.Unverifiable("gitlab token file at "+path+" is empty — re-provision the role's PAT (0600) via a group owner", nil)
	}
	return tok, nil
}

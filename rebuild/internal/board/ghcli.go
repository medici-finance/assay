package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Every call of gh goes through here: where a verifier is at work, only a credential made for that run may be used.

const (
	loginRefused = "stored-login-refused" // stands where a token would, so gh finds no other
	runTokenEnv  = "ASSAY_VERIFYRUN_READ_CREDENTIAL"
)

var (
	dotcomTokens     = []string{"GH_TOKEN", "GITHUB_TOKEN"}
	enterpriseTokens = []string{"GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"}
)

// insideRow is whether this process is a Verify row started by an admitted run, which leaves these settings behind.
func insideRow() bool {
	return configPairs("grep.patternType", "default", "grep.extendedRegexp", "false")
}

// configPairs is whether the first settings handed down in GIT_CONFIG_KEY_n and _VALUE_n are these.
func configPairs(kv ...string) bool {
	for i, want := range kv {
		if got, set := os.LookupEnv(fmt.Sprintf("GIT_CONFIG_%s_%d", []string{"KEY", "VALUE"}[i%2], i/2)); !set || got != want {
			return false
		}
	}
	return true
}

// alteredGit is why some reads refuse to answer: the environment changes how git finds or reads a repository.
func alteredGit() string {
	altered := slices.ContainsFunc([]string{"GIT_CEILING_DIRECTORIES", "GIT_DISCOVERY_ACROSS_FILESYSTEM", "GIT_CONFIG_PARAMETERS", "GIT_SHALLOW_FILE"},
		func(name string) bool { _, set := os.LookupEnv(name); return set })
	count, set := os.LookupEnv("GIT_CONFIG_COUNT")
	if set && count != "0" && !(count == "2" && insideRow()) && !(count == "1" && configPairs("core.quotePath", "false")) {
		altered = true
	}
	if altered {
		return "native discovery/config/shallow environment profile"
	}
	return ""
}

// unsetGit asks for the variables to be unset that make git's answers doubtful.
func unsetGit() string {
	var names []string
	for _, name := range strings.Fields("GIT_CEILING_DIRECTORIES GIT_DISCOVERY_ACROSS_FILESYSTEM GIT_CONFIG_COUNT GIT_CONFIG_PARAMETERS " +
		"GIT_SHALLOW_FILE GIT_REPLACE_REF_BASE GIT_GRAFT_FILE GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES") {
		if _, set := os.LookupEnv(name); set {
			names = append(names, name)
		}
	}
	return ": " + strings.Join(names, ", ") + " is set in the environment, which selects a native Git profile the library does not qualify; " +
		"unset it (with any GIT_CONFIG_KEY_<n>/GIT_CONFIG_VALUE_<n> it carries) and re-run"
}

// ownRun is the credential of the admitted run this process itself carries out.
var ownRun *runCredential

// runTokenOnly is whether the forge may be read with nothing but an admitted run's credential.
func runTokenOnly() bool { return ownRun != nil || insideRow() }

// runToken is the read-only credential of the admitted run this process is, or is a row of.
func runToken() (secret string, err error) {
	const reads = " the forge is read only with the verifier's run-scoped read-only credential, and "
	if ownRun != nil {
		if _, secret, err = ownRun.get(); err != nil {
			err = errors.New("inside an admitted verifyrun" + reads + "it is unavailable: " + err.Error())
		}
		return secret, err
	}
	const only = "inside an admitted Verify row" + reads
	path := os.Getenv(runTokenEnv)
	if path == "" {
		return "", errors.New(only + "the run handed this row none")
	}
	if secret, err = readRunToken(path); err != nil {
		return "", errors.New(only + "it is unavailable: " + err.Error())
	}
	return secret, nil
}

func readRunToken(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("the run credential path is not absolute")
	}
	info, err := os.Lstat(path)
	switch {
	case err != nil:
		return "", fmt.Errorf("the run credential file is unreadable: %v", err)
	case !info.Mode().IsRegular():
		return "", errors.New("the run credential file is not a regular file")
	case runtime.GOOS != "windows" && info.Mode().Perm() != 0o600:
		return "", fmt.Errorf("the run credential file has mode %04o, not 0600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("the run credential file is unreadable: %v", err)
	}
	secret := strings.TrimSpace(string(raw))
	if secret == "" || strings.ContainsAny(secret, " \t\r\n") {
		return "", errors.New("the run credential file holds no single credential")
	}
	grant, err := os.ReadFile(path + ".perms")
	if err != nil {
		return "", errors.New("the run credential has no recorded grant, so its scope is unknown")
	}
	var perms map[string]string
	if err := json.Unmarshal(grant, &perms); err != nil || len(perms) == 0 {
		return "", errors.New("the run credential's recorded grant is unreadable, so its scope is unknown")
	}
	for k, p := range perms {
		if p != "read" {
			return "", fmt.Errorf("the run credential's grant is wider than read-only (%s=%s)", k, p)
		}
	}
	return secret, nil
}

// loginRefusal says where the person's own stored gh login may not be used, or is "".
func loginRefusal() string {
	if insideRow() {
		return "inside an admitted Verify row"
	}
	if strings.Contains(strings.ToLower(os.Getenv("DESK_LOOP")), "verify") {
		return "where verifier admission is required"
	}
	at, err := exec.Command("git", "-C", ".", "rev-parse", "--path-format=absolute", "--git-path", "assay-verifier-attestation.json").Output()
	if err == nil && exists(strings.TrimSpace(string(at))) {
		return "where verifier admission is required"
	}
	return ""
}

func anySet(names []string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return strings.TrimSpace(os.Getenv(n)) != "" })
}

func envWithout(env []string, names ...string) []string {
	return slices.DeleteFunc(env, func(kv string) bool {
		key, _, _ := strings.Cut(kv, "=")
		return in(strings.ToUpper(key), names...)
	})
}

// ghWith is a gh command that uses exactly this token.
func ghWith(token string, args ...string) *exec.Cmd {
	cmd := exec.Command("gh", args...)
	drop := append(slices.Concat(dotcomTokens, enterpriseTokens), "CELLCTL_GH_AMBIENT", "GH_HOST", "GH_REPO")
	cmd.Env = append(envWithout(cmd.Environ(), drop...), "GH_TOKEN="+token, "GH_HOST=github.com", "GH_ENTERPRISE_TOKEN="+loginRefused)
	return cmd
}

func gh(args ...string) *exec.Cmd {
	cmd := exec.Command("gh", args...)
	if runTokenOnly() {
		token, err := runToken()
		if err == nil {
			return ghWith(token, args...)
		}
		cmd.Err = fmt.Errorf("could-not-check: %w", err)
		return cmd
	}
	why := loginRefusal()
	if why == "" {
		return cmd
	}
	dotcom, enterprise := anySet(dotcomTokens), anySet(enterpriseTokens)
	if !dotcom && !enterprise {
		cmd.Err = fmt.Errorf("could-not-check: no forge token variable is set and the stored forge login is not used %s", why)
		return cmd
	}
	cmd.Env = envWithout(os.Environ(), "CELLCTL_GH_AMBIENT")
	if !dotcom {
		cmd.Env = append(cmd.Env, "GH_TOKEN="+loginRefused)
	}
	if !enterprise {
		cmd.Env = append(cmd.Env, "GH_ENTERPRISE_TOKEN="+loginRefused)
	}
	return cmd
}

// ghQuota runs gh, and in CI once more after the wait when the quota it draws on is used up. What failed is told without its secrets.
func ghQuota(resource string, args ...string) ([]byte, error) {
	run := func() ([]byte, string, error) {
		cmd := gh(args...)
		out, err := cmd.Output()
		if err == nil {
			return out, "", nil
		}
		return nil, ghDetail(cmd, err), err
	}
	out, detail, err := run()
	if err == nil {
		return out, nil
	}
	bad := func(note string) ([]byte, error) { return nil, fmt.Errorf("%w: %s%s", err, detail, note) }
	if os.Getenv("GITHUB_ACTIONS") != "true" || !strings.Contains(strings.ToLower(detail), "rate limit") || !in(os.Getenv("GH_HOST"), "", "github.com") {
		return bad("")
	}
	raw, probeErr := gh("api", "rate_limit").Output()
	var limits struct {
		Resources map[string]struct {
			Remaining *int
			Reset     int64
		}
	}
	if probeErr != nil {
		return bad(" (quota reset could not be read)")
	}
	if json.Unmarshal(raw, &limits) != nil {
		return bad(" (quota response could not be parsed)")
	}
	quota := limits.Resources[resource]
	if quota.Remaining == nil || *quota.Remaining != 0 || quota.Reset <= 0 {
		return bad(fmt.Sprintf(" (no exhausted %s quota observed)", resource))
	}
	head := http.Header{"X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {strconv.FormatInt(quota.Reset, 10)}}
	if !waitForQuota(quotaWait(http.StatusForbidden, head, time.Now())) {
		return bad(" (CI wait budget exhausted)")
	}
	if out, detail, err = run(); err != nil {
		return bad("")
	}
	return out, nil
}

func ghDetail(cmd *exec.Cmd, err error) string {
	env := cmd.Env
	if env == nil {
		env = os.Environ()
	}
	said := stderrOf(err)
	for _, kv := range env {
		key, value, _ := strings.Cut(kv, "=")
		secret := strings.Contains(key, "TOKEN") || strings.Contains(key, "SECRET") || strings.Contains(key, "PASSWORD")
		if value != "" && secret && (cmd.Env != nil || in(key, slices.Concat(dotcomTokens, enterpriseTokens)...)) {
			said = strings.ReplaceAll(said, value, "[redacted]")
		}
	}
	if said = strings.TrimSpace(said); len(said) > 4096 {
		said = said[:4096] + " [truncated]"
	}
	if said == "" {
		return "forge read failed without provider diagnostics"
	}
	return said
}

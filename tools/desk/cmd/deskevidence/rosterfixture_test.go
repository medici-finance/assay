package main

// Test-fixture roster installer.
//
// The trust roster and the allowed-repo set are no longer compiled in — they are
// adopter configuration read from a file under the config home (see
// deskkit/rosterconfig.go). A test binary therefore has to INSTALL a roster before
// any trust or write-authorisation decision, or every one of them correctly answers
// "unconfigured, refuse".
//
// This installs, into a private HOME, THE VALUES THAT WILL ACTUALLY BE SET — so every
// pre-existing behavioural assertion in this package keeps asserting the same verdict
// it always did. That equivalence is deliberate evidence, not convenience: if the
// conversion changed a verdict, these suites go red.
//
// The allowed-repo set is the pre-conversion compiled set of NINE, plus the FOUR that
// #456 added (platform and one slides repo per product). It is written that way
// on purpose, and a correctness review is why: the fixture previously
// carried a THIRD set — neither what the tree compiled in nor what the consumer would
// set — because it had picked up platform while the consumer's documented value
// had dropped the private-review-channel entry (#505). A fixture that
// is not the production value proves the
// conversion preserved behaviour that nothing will ever run.
//
// #456 MERGED and reached this branch through the merge of
// origin/main, so those four are a landed fact rather than the forward bet an earlier
// revision of this comment described. The map it added is the one this PR deletes, and
// the same THIRTEEN entries are carried here AND in the consumer's documented
// ASSAY_ALLOWED_REPOS (set-equal at 13, verified by extracting both and diffing).

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/tools/desk/internal/cachetest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
	"github.com/medici-finance/assay/tools/desk/internal/testbin"
)

const fixtureRoster = `ASSAY_HOME_REPO=example-org/tracker
# Test-fixture roster. It reproduces the values this tree used to compile in, so
# every pre-existing behavioural test asserts the SAME verdicts it always did —
# that equivalence is the point.
# Test files may carry these literals; non-test source may not (Verify row 2).
ASSAY_BLESS_LOGIN=ada:2001
ASSAY_TRUSTED_LOGINS=ada:2001,shared-agent:2002
ASSAY_TRUSTED_BOT_SLUGS=desk=assay-desk-app:300000001,intake-loop=assay-intake-loop-app:300000002,issue-loop=assay-issue-loop-app:300000003,reviewer=assay-reviewer-app:300000004,verifier=assay-verifier-app:300000005,worker=assay-worker-app:300000006
ASSAY_ALLOWED_REPOS=example-org/tracker:ci:private,example-org/agents:ci:private,example-org/examples:no-ci:private,example-org/console:ci:private,medici-finance/assay:ci:private,example-org/example-k8s:ci:public,example-org/example-reconciler:ci:private,example-org/org-slides:no-ci:private,example-org/proposals:no-ci:public,example-org/platform:ci:private,example-org/demo-slides:no-ci:private,example-org/assay-slides:no-ci:private,example-org/example-reconciler-slides:no-ci:private
ASSAY_HUMAN_LOGIN_MAP=alex:ada
`

// plantFixtureRoster writes the fixture roster under home. A test that relocates
// HOME for its own reasons relocates the CONFIG HOME with it, so it must call this
// or every trust decision in that test correctly answers "unconfigured".
func plantFixtureRoster(t *testing.T, home string) {
	t.Helper()
	dir := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("planting the fixture roster: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(fixtureRoster), 0o600); err != nil {
		t.Fatalf("planting the fixture roster: %v", err)
	}
	deskkit.ReloadConfig()
	t.Cleanup(deskkit.ReloadConfig)
}

func installFixtureRoster() (cleanup func(), err error) {
	home, err := os.MkdirTemp("", "assay-roster-home-")
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(fixtureRoster), 0o600); err != nil {
		return nil, err
	}
	// No test reaches the operator's cache directory either (see package cachetest).
	restoreCache := cachetest.Isolate(home)
	prev, had := os.LookupEnv("HOME")
	if err := os.Setenv("HOME", home); err != nil {
		return nil, err
	}
	deskkit.ReloadConfig()
	return func() {
		if had {
			_ = os.Setenv("HOME", prev)
		} else {
			_ = os.Unsetenv("HOME")
		}
		restoreCache()
		os.RemoveAll(home)
		deskkit.ReloadConfig()
	}, nil
}

func TestMain(m *testing.M) {
	if strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") == "deskread" {
		os.Exit(standInDeskread(os.Args[1:]))
	}
	resolveAuditTool = exec.LookPath
	auditChildEnv = func() []string {
		env := auditEnvironment()
		for _, k := range []string{"TRANSITION_ARGV_LOG", "APPROVAL_CHILD_LOG", "STORED_LOGIN_LOG"} {
			if v, ok := os.LookupEnv(k); ok {
				env = append(env, k+"="+v)
			}
		}
		return env
	}
	clearAmbientGitEnv()
	if err := pinFixtureGoCaches(); err != nil {
		panic(err)
	}
	cleanup, err := installFixtureRoster()
	if err != nil {
		panic("cannot install the test-fixture roster: " + err.Error())
	}
	code := testbin.Run(func() int { return gitquiet.Run(m) })
	cleanup()
	os.Exit(code)
}

// clearAmbientGitEnv removes every inherited GIT_* variable, so a caller's
// GIT_EDITOR or GIT_DIR cannot select a different reader or repository and the
// suite's result does not depend on who runs it. gitquiet.Run sets its own
// GIT_TEMPLATE_DIR afterwards; a test that needs a variable sets it with t.Setenv.
func clearAmbientGitEnv() {
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(strings.ToUpper(key), "GIT_") {
			_ = os.Unsetenv(key)
		}
	}
}

// Resolve Go's original defaults before the roster fixture replaces HOME.
// Otherwise the real statusgen child build searches an empty fixture module
// cache instead of the caller's prepared dependencies (#3327, #3343).
func pinFixtureGoCaches() error {
	out, err := goquiet.Cmd(exec.Command("go", "env", "-json", "GOMODCACHE", "GOCACHE", "GOPATH")).Output()
	if err != nil {
		return fmt.Errorf("resolve Go fixture paths: %w", err)
	}
	var paths map[string]string
	if err := json.Unmarshal(out, &paths); err != nil {
		return fmt.Errorf("decode Go fixture paths: %w", err)
	}
	for _, key := range []string{"GOMODCACHE", "GOCACHE", "GOPATH"} {
		if paths[key] == "" {
			return fmt.Errorf("empty Go fixture path %s", key)
		}
		if err := os.Setenv(key, paths[key]); err != nil {
			return err
		}
	}
	return nil
}

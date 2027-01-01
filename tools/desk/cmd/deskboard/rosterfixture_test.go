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
// on purpose, and an earlier correctness review is why: the fixture previously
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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/cachequiet"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
)

const fixtureRoster = `# Test-fixture roster. It reproduces the values this tree used to compile in, so
# every pre-existing behavioural test asserts the SAME verdicts it always did —
# that equivalence is the point (a golden property).
# Test files may carry these literals; non-test source may not (Verify row 2).
ASSAY_BLESS_LOGIN=ada:2001
ASSAY_TRUSTED_LOGINS=ada:2001,shared-agent:2002
ASSAY_TRUSTED_BOT_SLUGS=desk=assay-desk-app:300000001,intake-loop=assay-intake-loop-app:300000002,issue-loop=assay-issue-loop-app:300000003,reviewer=assay-reviewer-app:300000004,verifier=assay-verifier-app:300000005,worker=assay-worker-app:300000006
ASSAY_ALLOWED_REPOS=example-org/tracker:ci:private,example-org/agents:ci:private,example-org/examples:no-ci:private,example-org/console:ci:private,medici-finance/assay:ci:private,example-org/example-k8s:ci:public,example-org/example-reconciler:ci:private,example-org/org-slides:no-ci:private,example-org/proposals:no-ci:public,example-org/platform:ci:private,example-org/demo-slides:no-ci:private,example-org/assay-slides:no-ci:private,example-org/example-reconciler-slides:no-ci:private
ASSAY_HUMAN_LOGIN_MAP=alex:ada
# Repo grouping overrides (ASSAY_REPO_ALIASES). These are the DISPLAY short names
# and product buckets this tree used to compile into shortRepo()/product(); moving
# them here keeps every board rendering + grouping assertion at the SAME verdict
# while the shipped resolver carries only the generic default. Test files may carry
# these house labels; non-test source may not (the resolver has no house literal).
ASSAY_REPO_ALIASES=tracker=:tracker,agents=:tracker,examples=:demo,console=:assay,assay=:demo,example-k8s=lambda:lambda,example-reconciler=recon:example-reconciler,org-slides=:demo,proposals=props:demo,platform=:demo,demo-slides=:demo,assay-slides=:assay,example-reconciler-slides=:example-reconciler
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

// plantFixtureForges re-plants the fixture roster under a fresh HOME with every allowed repo's
// forge named (ASSAY_REPO_FORGES=<repo>=github), so a verb that resolves a forge KIND reads it
// from the roster and never falls through to the origin remote of whatever checkout runs the
// suite (#9152). Call it after installFakeGH, which relocates HOME itself.
func plantFixtureForges(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	plantFixtureRoster(t, home)
	forges := make([]string, 0, len(deskkit.AllowedRepos()))
	for _, r := range deskkit.AllowedRepos() {
		forges = append(forges, r+"=github")
	}
	roster := fixtureRoster + "ASSAY_REPO_FORGES=" + strings.Join(forges, ",") + "\n"
	if err := os.WriteFile(filepath.Join(home, ".config", "assay", "roster.env"), []byte(roster), 0o600); err != nil {
		t.Fatalf("planting the fixture forges: %v", err)
	}
	deskkit.ReloadConfig()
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
		os.RemoveAll(home)
		deskkit.ReloadConfig()
	}, nil
}

func TestMain(m *testing.M) {
	// A run started from a desk session inherits its cell: clear the storage variables so no
	// test reads that cell's cache policy or scratch root.
	cachequiet.Isolate()
	_ = os.Unsetenv("ASSAY_SCRATCH_ROOT")
	cleanup, err := installFixtureRoster()
	if err != nil {
		panic("cannot install the test-fixture roster: " + err.Error())
	}
	code := gitquiet.Run(m)
	cleanup()
	os.Exit(code)
}

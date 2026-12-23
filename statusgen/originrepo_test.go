package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const originRepoFixture = "example-org/one"

// originForms maps an origin address to the repository a github.com reader gets from it.
func originForms() map[string]string {
	const repo = originRepoFixture
	user := "git" + "@"
	return map[string]string{
		"https://github.com/" + repo + ".git":       repo,
		"https://github.com:443/" + repo:            repo,
		"https://one:***@github.com/" + repo:        repo,
		user + "github.com:" + repo + ".git":        repo,
		"ssh://" + user + "github.com:22/" + repo:   repo,
		"https://other.example/" + repo + ".git":    "",
		"https://github.com:8443/" + repo + ".git":  "",
		user + "other.example:" + repo + ".git":     "",
		"ssh://" + user + "other.example/" + repo:   "",
		"./dir/" + user + "github.com:" + repo:      "",
		"https://one:***@other.example/" + repo:     "",
		"https://github.com/group/" + repo + ".git": "",
	}
}

func originRoot(t *testing.T, origin string) string {
	t.Helper()
	root := t.TempDir()
	runGit(t, root, "init", "-q")
	runGit(t, root, "remote", "add", "origin", origin)
	return root
}

// noPullRead fails the test if a pull request's files are asked for.
func noPullRead(t *testing.T) {
	t.Helper()
	files := corroborateFilesFn
	t.Cleanup(func() { corroborateFilesFn = files })
	corroborateFilesFn = func(string, int) ([]ghPRFile, error) {
		t.Error("a pull request was read")
		return nil, io.EOF
	}
}

// regression: #9630
func TestRepoFromOriginFullAddress(t *testing.T) {
	scanWithRoster(t, witnessVisibilityRoster())
	for origin, want := range originForms() {
		stubRemoteOriginURL(t, origin, nil)
		root := originRoot(t, origin)
		if got := repoFromOriginAt(root); got != want {
			t.Errorf("repoFromOriginAt with origin %q = %q, want %q", origin, got, want)
		}
		t.Chdir(root)
		if got := repoFromOrigin(); got != want {
			t.Errorf("repoFromOrigin with origin %q = %q, want %q", origin, got, want)
		}
	}
}

// regression: #9630
func TestRepoFromOriginGitLab(t *testing.T) {
	r := witnessVisibilityRoster()
	r[scanEnvTrustedBotSlugs] = "reviewer=gitlab:assay-reviewer:300000004"
	scanWithRoster(t, r)
	t.Setenv("GITLAB_API_BASE", "https://gitlab.example/api/v4")
	for origin, want := range map[string]string{
		"https://gitlab.example/group/sub/one.git": "group/sub/one",
		"https://gitlab.example/group/../one.git":  "",
		"https://github.com/group/one.git":         "",
	} {
		if got := repoFromOriginAt(originRoot(t, origin)); got != want {
			t.Errorf("repoFromOriginAt with origin %q = %q, want %q", origin, got, want)
		}
	}
	noPullRead(t)
	// A pull request is read on github.com, so this forge's project is not one.
	stderr := captureStderr(t, func() {
		if code := runDecisionGate(originRoot(t, "https://gitlab.example/group/one.git"), "1", ""); code != 1 {
			t.Errorf("--decision-gate --pr = %d, want 1", code)
		}
	})
	if !strings.Contains(stderr, "plain https or ssh address on github.com") {
		t.Errorf("message lacks the hint:\n%s", stderr)
	}
}

// regression: #9630
func TestGateCallersFullAddress(t *testing.T) {
	seam := repoFromOriginAtFn
	root := rrSetup(t, rrBoundForge()) // rrSetup fixes the repository; read the real one
	repoFromOriginAtFn = seam
	runGit(t, root, "init", "-q")
	runGit(t, root, "remote", "add", "origin", "https://other.example/"+rlRepo+".git")
	t.Chdir(root)
	noPullRead(t)
	for name, tc := range map[string]struct {
		run  func() int
		want int
	}{
		"ruling-record": {func() int { return runCorroborateRecord(root, rlFile, rrBriefRel) }, 2},
		"decision-gate": {func() int { return runDecisionGate(root, "1", "") }, 1},
		"corroborate":   {func() int { return runCorroborate("1") }, 1},
	} {
		t.Run(name, func(t *testing.T) {
			var code int
			stderr := captureStderr(t, func() { code = tc.run() })
			if code != tc.want || !strings.Contains(stderr, "plain https or ssh address on github.com") {
				t.Errorf("exit = %d, want %d with the hint:\n%s", code, tc.want, stderr)
			}
		})
	}
}

// regression: #9630
func TestGitLabAPIShownOrigin(t *testing.T) {
	for _, k := range []string{"CI_API_V4_URL", "CI_PROJECT_ID"} {
		t.Setenv(k, "")
	}
	for origin, want := range map[string]string{
		"https://one:***@gitlab.example": `"https://gitlab.example"`,
		"https://one:***@/group/proj":    "an address in a form this check does not read",
		"https://one:***@bad host/group": "an address in a form this check does not read",
	} {
		stubRemoteOriginURL(t, origin, nil)
		_, err := resolveGitLabAPI(t.TempDir())
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "***") {
			t.Errorf("origin %q: error = %v, want it to show %s only", origin, err, want)
		}
	}
}

// regression: #9630
func TestWitnessPushAddress(t *testing.T) {
	scanWithRoster(t, witnessVisibilityRoster())
	const plain = "https://github.com/" + originRepoFixture + ".git"
	for name, tc := range map[string]struct {
		config [][]string
		want   string
	}{
		"plain":         {nil, originRepoFixture},
		"pushurl same":  {[][]string{{"remote.origin.pushurl", plain}}, originRepoFixture},
		"pushurl other": {[][]string{{"remote.origin.pushurl", "https://other.example/" + originRepoFixture + ".git"}}, ""},
		"pushurl path":  {[][]string{{"remote.origin.pushurl", "/some/local/path"}}, ""},
		"pushInsteadOf": {[][]string{{"url.https://other.example/.pushInsteadOf", "https://github.com/"}}, ""},
		"two addresses": {[][]string{{"remote.origin.pushurl", plain}, {"remote.origin.pushurl", "https://github.com/example-org/pub.git"}}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			root := originRoot(t, plain)
			for _, kv := range tc.config {
				runGit(t, root, "config", "--add", kv[0], kv[1])
			}
			if got := witnessAnnotationRepo(originRepoFixture, witnessOriginRepo(root)); got != tc.want {
				t.Errorf("annotation repo = %q, want %q", got, tc.want)
			}
		})
	}
}

// regression: #9630
func TestTrackingRepoFullAddress(t *testing.T) {
	for origin, want := range originForms() {
		got, err := attestationTrackingRepo(originRoot(t, origin))
		if got != want || (err == nil) != (want != "") {
			t.Errorf("origin %q: repo = %q, error %v, want %q", origin, got, err, want)
		}
	}
	root := originRoot(t, "https://github.com/"+originRepoFixture+".git")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "remote.origin.url")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/example-org/pub.git")
	if got, err := attestationTrackingRepo(root); err == nil {
		t.Errorf("with environment configuration: repo = %q, want an error", got)
	}
}

// regression: #9630
func TestApprovalFullAddress(t *testing.T) {
	root, _ := vfFixture(t, vfDefaults())
	runGit(t, root, "remote", "add", "origin", "https://github.com:8443/"+rlRepo+".git")
	if repo, _, why := approvalAuthority(vfBrief(root)); repo != "" || !strings.Contains(why, "plain https or ssh address on github.com") {
		t.Errorf("approvalAuthority = %q, %q; want no repository and the hint", repo, why)
	}
	user := "git" + "@"
	for _, origin := range []string{"https://github.com/", "https://one:***@github.com:443/", user + "github.com:", "ssh://" + user + "github.com:22/"} {
		runGit(t, root, "remote", "set-url", "origin", origin+rlRepo+".git")
		if repo, _, why := approvalAuthority(vfBrief(root)); repo != rlRepo {
			t.Errorf("approvalAuthority with origin %s = %q, %q; want %s", origin, repo, why, rlRepo)
		}
	}
	runGit(t, root, "remote", "set-url", "origin", "https://github.com:8443/"+adoptRepo+".git")
	if _, err := coordinatorHistory(root); err == nil || err.Error() != "cannot determine GitHub repository" {
		t.Errorf("coordinatorHistory error = %v, want the repository undetermined", err)
	}
}

// regression: #9630
func TestApprovalPlainAuthority(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root, _ := vfFixture(t, vfDefaults())
	runGit(t, root, "remote", "add", "origin", "https://github.com/"+rlRepo+".git")
	const at = "@"
	for _, prefix := range []string{"ssh://" + "other.example%2F" + at, "ssh://" + "one" + at + "other.example" + at} {
		runGit(t, root, "remote", "set-url", "origin", prefix+"github.com/"+rlRepo+".git")
		if repo, _, why := approvalAuthority(vfBrief(root)); repo != "" || !strings.Contains(why, "origin URL form is unsupported") {
			t.Errorf("approvalAuthority with origin %s = %q, %q; want no repository", prefix, repo, why)
		}
		runGit(t, root, "remote", "set-url", "origin", prefix+"github.com/"+adoptRepo+".git")
		if _, err := coordinatorHistory(root); err == nil || err.Error() != "cannot determine GitHub repository" {
			t.Errorf("coordinatorHistory with origin %s: error = %v, want the repository undetermined", prefix, err)
		}
	}
}

// regression: #9630
func TestDoraTargetFullAddress(t *testing.T) {
	t.Setenv("GITHUB_REPOSITORY", "")
	for origin, want := range originForms() {
		if got := doraTargetRepo(originRoot(t, origin)); got != want {
			t.Errorf("doraTargetRepo with origin %q = %q, want %q", origin, got, want)
		}
	}
}

// TestScanFixHint: the note says what was read, what was expected and a command that, once
// run, makes the same root publish.
//
// regression: #9630
func TestScanFixHint(t *testing.T) {
	const target = "example-org/agents"
	user := "git" + "@"
	for name, tc := range map[string]struct {
		origin, second, read string
	}{
		"alias":  {user + "work-alias:" + target + ".git", "", `"work-alias:` + target + `.git"`},
		"port":   {"https://one:***@github.com:8443/" + target, "", `"https://github.com:8443/` + target + `"`},
		"path":   {"/some/local/path", "", "a local path"},
		"two":    {"https://github.com/" + target, "https://github.com/" + target, "2 addresses"},
		"absent": {"", "", "no origin remote"},
	} {
		t.Run(name, func(t *testing.T) {
			scanWithRoster(t, rosterWith(nil))
			root, dir := pubGitRoot(t, tc.origin)
			if tc.second != "" {
				runGit(t, root, "remote", "set-url", "--add", "origin", tc.second)
			}
			pubPlaceholder(t, dir, "example-org/tracker", 1)
			log := pubLog(t, pubRepair("example-org/tracker#1", pubOpenedA, 1, "reproduced last Tuesday"))
			scan := func() (res scanPublishResult, stderr string) {
				stderr = captureStderr(t, func() {
					var err error
					if res, err = publishHandoffs(root, scanPublishOpts{Judgments: log, Target: target}, false, io.Discard); err != nil {
						t.Error(err)
					}
				})
				return res, stderr
			}
			_, stderr := scan()
			if want := "read as " + tc.read + ", expected " + target + " on github.com"; !strings.Contains(stderr, want) || strings.Contains(stderr, "***") {
				t.Fatalf("note lacks %q:\n%s", want, stderr)
			}
			m := regexp.MustCompile(`run in that checkout: git (.+)`).FindStringSubmatch(stderr)
			if m == nil {
				t.Fatalf("note names no command:\n%s", stderr)
			}
			runGit(t, root, strings.Fields(m[1])...)
			if res, stderr := scan(); res.Published != 1 {
				t.Errorf("after the command: %+v, want 1 published\n%s", res, stderr)
			}
		})
	}
}

// TestOriginReadersListed holds the package to one reader: a file that takes an address apart
// or launches its own read is listed here with the reason it is not a comparison.
func TestOriginReadersListed(t *testing.T) {
	listed := map[string]int{
		"forge.go":             4, // the owner of the launch and of remoteHost; classifies a forge
		"claimdecay.go":        1, // names the repository a listing is read from, on that same host
		"claimdecay_github.go": 1, // derives the endpoint from the host
		"claimdecay_gitlab.go": 3, // derives the endpoint and project; owns remoteProjectPath
		"containercredit.go":   1, // launches under historyGit, compares through originRepoOn
	}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no sources: %v", err)
	}
	re := regexp.MustCompile(`(?m)^[^/\n]*(?:\bremoteHost\(|\bremoteProjectPath\(|"get-url")`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(re.FindAll(b, -1)); n != listed[f] {
			t.Errorf("%s takes an origin address apart %d time(s), %d listed: compare through originRepoOn or forgeOriginRepo", f, n, listed[f])
		}
	}
}

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// runHumanNameCI runs the verb as the verify-gate close step does: inside Actions, with the
// roster in the environment and no config home.
func runHumanNameCI(t *testing.T, loginMap string, args ...string) (string, string, int) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv(scanEnvBlessLogin, "ada:100001")
	t.Setenv(scanEnvTrustedLogins, "ada:100001")
	t.Setenv(scanEnvHumanLoginMap, loginMap)
	t.Cleanup(func() { scanSetToolClass(scanClassWrite); scanReloadConfig() })
	var out, errb bytes.Buffer
	code := runHumanName(args, &out, &errb)
	return out.String(), errb.String(), code
}

// TestHumanNameVerb pins the verb to the canonical reader's answers, including the rows where
// the verify-gate close step's own shell parser stamped a different name: a spaced name, a
// capitalised name, and two names for one login.
// regression: #8602
func TestHumanNameVerb(t *testing.T) {
	for _, tc := range []struct {
		desc, loginMap, login, want string
		code                        int
	}{
		{"mapped", "alex:ada", "ada", "alex\n", humanNameExitMapped},
		{"login matched in any case", "alex:ada", "ADA", "alex\n", humanNameExitMapped},
		{"name lower-cased as the reader stores it", "Bob:bobgh", "bobgh", "bob\n", humanNameExitMapped},
		{"spaced name gives no mapping", "Ada Lovelace:ada", "ada", "", humanNameExitUnmapped},
		{"spaced name leaves the rest applied", "Ada Lovelace:ada,carol:cgh", "cgh", "carol\n", humanNameExitMapped},
		{"two names, lexically first", "zed:ada,amy:ada", "ada", "amy\n", humanNameExitMapped},
		{"two names, order does not matter", "amy:ada,zed:ada", "ada", "amy\n", humanNameExitMapped},
		{"semicolon separator", "alex:ada;bo:bob2", "bob2", "bo\n", humanNameExitMapped},
		{"newline separator", "alex:ada\nbo:bob2", "bob2", "bo\n", humanNameExitMapped},
		{"login cut at the first colon", "x:y:carol", "carol", "", humanNameExitUnmapped},
		{"unmapped closer", "alex:ada", "someone", "", humanNameExitUnmapped},
		{"empty map", "", "ada", "", humanNameExitUnmapped},
		{"malformed roster is could-not-check", "justaword", "ada", "", humanNameExitCouldNotCheck},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			got, stderr, code := runHumanNameCI(t, tc.loginMap, "--login", tc.login)
			if got != tc.want || code != tc.code {
				t.Fatalf("map %q login %q: stdout %q exit %d, want %q exit %d (stderr %q)",
					tc.loginMap, tc.login, got, code, tc.want, tc.code, stderr)
			}
			if code != humanNameExitMapped && strings.Contains(stderr, tc.login) && tc.login != "" {
				t.Fatalf("stderr echoes the login %q into a CI log: %q", tc.login, stderr)
			}
		})
	}
}

func TestHumanNameUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"--login", " "}, {"--login", "ada", "extra"}} {
		got, _, code := runHumanNameCI(t, "alex:ada", args...)
		if code != humanNameExitUsage || got != "" {
			t.Fatalf("args %q: stdout %q exit %d, want usage exit %d", args, got, code, humanNameExitUsage)
		}
	}
}

// mapShellReadRe matches a shell expansion of either name:login map: `$ASSAY_HUMAN_LOGIN_MAP`
// or `${ASSAY_HUMAN_LOGIN_MAP...}`. The env mapping `${{ vars.ASSAY_HUMAN_LOGIN_MAP }}` is not
// one, and neither is a comment naming the variable.
var mapShellReadRe = regexp.MustCompile(`\$\{?ASSAY_(?:FORMER_)?HUMAN_LOGIN_MAP\b`)

// workflowMapReads returns the lines of a workflow file that read a name:login map in shell.
func workflowMapReads(text string) []string {
	var hits []string
	for i, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if mapShellReadRe.MatchString(line) {
			hits = append(hits, strings.TrimSpace(line)+" (line "+strconv.Itoa(i+1)+")")
		}
	}
	return hits
}

// TestHumanNameWorkflowGuard closes the class: no workflow, live or staged, parses a
// name:login map in its own shell, and the verify-gate close step resolves the sign-off name
// through `statusgen human-name`.
// regression: #8602
func TestHumanNameWorkflowGuard(t *testing.T) {
	var files []string
	for _, dir := range []string{"../.github/workflows", "../ci/staged-workflows"} {
		m, err := filepath.Glob(filepath.Join(dir, "*.yml"))
		if err != nil || len(m) == 0 {
			t.Fatalf("could-not-check: no workflow files under %s (%v)", dir, err)
		}
		files = append(files, m...)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("could-not-check: %v", err)
		}
		if hits := workflowMapReads(string(raw)); len(hits) > 0 {
			t.Errorf("%s parses a name:login map in shell; resolve names with `statusgen human-name` instead:\n  %s",
				f, strings.Join(hits, "\n  "))
		}
	}
	const call = `"${RUNNER_TEMP}/statusgen" human-name --login "$CLOSER"`
	for _, f := range []string{"../.github/workflows/verify-gate-close.yml", "../ci/staged-workflows/verify-gate-close.yml"} {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("could-not-check: %v", err)
		}
		if !strings.Contains(string(raw), call) {
			t.Errorf("%s no longer resolves the sign-off name with %s", f, call)
		}
	}
}

// TestHumanNameGuardPlant is the guard's positive control: the shell loop this change removed
// is flagged, and the env mapping every workflow carries is not.
func TestHumanNameGuardPlant(t *testing.T) {
	planted := `          ASSAY_HUMAN_LOGIN_MAP: ${{ vars.ASSAY_HUMAN_LOGIN_MAP }}
            # ASSAY_HUMAN_LOGIN_MAP is read by statusgen
            for entry in $(printf '%s' "${ASSAY_HUMAN_LOGIN_MAP:-}" | tr ',;' '  '); do
            echo "$ASSAY_FORMER_HUMAN_LOGIN_MAP"
`
	hits := workflowMapReads(planted)
	if len(hits) != 2 || !strings.Contains(hits[0], "line 3") || !strings.Contains(hits[1], "line 4") {
		t.Fatalf("guard flagged %q, want exactly the two shell reads on lines 3 and 4", hits)
	}
}

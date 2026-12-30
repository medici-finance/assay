package wiring

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// boardCall is one start of statusgen in a job's shell, by its path, a variable or the board helper.
// Calls in retry bodies count like any other.
var boardCall = regexp.MustCompile(`(?m)^ *(?:"(?:\$\{RUNNER_TEMP\}/bin/statusgen(?:-base)?|\$statusgen)"|board) +((?:"\$\{mode\[@\]\}" +)?(?:--|reconcile\b|regen\b)[^\n]*)`)

// The helper starts statusgen for a step that also pushes, without the token that can.
const boardHelper = `board() { env -u BOARD_PUSH_TOKEN "${RUNNER_TEMP}/bin/statusgen" --root . "$@" --forge --ci-workflow-token; }`

// forgeCallProblems says where a job starts statusgen without what an answer from the forge needs.
func forgeCallProblems(wf workflow) (problems []string, count int) {
	for name, job := range wf.Jobs {
		for _, step := range job.Steps {
			env := map[string]string{}
			for _, source := range []map[string]string{wf.Env, job.Env, step.Env} {
				for k, v := range source {
					env[k] = v
				}
			}
			report := func(s string) { problems = append(problems, name+"/"+step.Name+": "+s) }
			helper := strings.Contains(step.Run, boardHelper)
			for _, call := range boardCall.FindAllStringSubmatch(step.Run, -1) {
				line, args := call[0], call[1]
				if strings.HasPrefix(args, "regen --readmes") {
					continue // needs no forge
				}
				count++
				byHelper := strings.HasPrefix(strings.TrimSpace(line), "board ")
				if byHelper && !helper {
					report("the board helper is not the known one")
				}
				if (!byHelper || !helper) && !strings.Contains(args, "--ci-workflow-token") {
					report("missing --ci-workflow-token: " + args)
				}
				if env["DESKREAD_CI_WORKFLOW_TOKEN"] != "${{ github.token }}" {
					report("deskread does not get the job's own token")
				}
				for _, k := range []string{"ASSAY_HUMAN_LOGIN_MAP", "ASSAY_TRUSTED_BOT_SLUGS", "ASSAY_BLESS_LOGIN", "ASSAY_STRONG_MODELS"} {
					if env[k] != "${{ vars."+k+" }}" {
						report("missing " + k)
					}
				}
				for k, v := range env {
					if strings.Contains(v, "steps.app-token.outputs.token") && (!byHelper || k != "BOARD_PUSH_TOKEN") {
						report("statusgen starts with the token that can write")
					}
				}
			}
		}
	}
	return problems, count
}

// Two jobs start the lint of what they land through landing.sh, and with it what this holds.
const landingHelper = `landing_statusgen() { env -u BOARD_PUSH_TOKEN "${RUNNER_TEMP}/bin/statusgen" "$@"; }`

func TestLandingCalls(t *testing.T) {
	text := getFile(t, "landing.sh")
	if !strings.Contains(text, landingHelper) || strings.Count(text, "/bin/statusgen") != 1 {
		t.Error("landing.sh starts statusgen in another way than without the token that can write")
	}
	if n := strings.Count(text, "--forge --ci-workflow-token"); n != 1 || strings.Count(text, "--root . --lint ") != 1 {
		t.Errorf("%d calls read the forge as the job, want the lint alone", n)
	}
	wf := getFile(t, "../ci/staged-workflows/assay-statusgen.yml")
	if n := strings.Count(wf, `landing_judge "$base" || exit 1`); n != 4 {
		t.Errorf("%d times a job judges what it lands or could not even commit, want 2 in each of 2 jobs", n)
	}
}

// The lint of a pull request compares with the first parent of its merge ref, never with the base
// the event names: that one stays where main was.
// regression: #9756
func TestPullRequestLintBase(t *testing.T) {
	n := 0
	for _, st := range stagedWorkflow(t).Jobs["lint"].Steps {
		if strings.Contains(st.Run, " --lint ") {
			n++
			if !strings.Contains(st.Run, " --lint --base HEAD^1 ") {
				t.Errorf("%s: it compares with another base:\n%s", st.Name, st.Run)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d steps lint a pull request, want 1", n)
	}
}

// Every start of statusgen in a board job can read the forge, knows who is who and holds no token
// that can write.
func TestForgeCalls(t *testing.T) {
	for file, want := range map[string]int{"assay-statusgen.yml": 8, "verify-gate-close.yml": 3, "verify-gate-open.yml": 1} {
		t.Run(file, func(t *testing.T) {
			p := filepath.Join("../ci/staged-workflows", file)
			problems, count := forgeCallProblems(parseWorkflow(t, []byte(getFile(t, p)), p))
			if count != want {
				t.Errorf("found %d calls, want %d", count, want)
			}
			for _, p := range problems {
				t.Error(p)
			}
		})
	}
}

// Each mutation of a planted caller is named.
func TestForgeCallsPlant(t *testing.T) {
	const good = `
env:
  ASSAY_HUMAN_LOGIN_MAP: ${{ vars.ASSAY_HUMAN_LOGIN_MAP }}
  ASSAY_TRUSTED_BOT_SLUGS: ${{ vars.ASSAY_TRUSTED_BOT_SLUGS }}
  ASSAY_BLESS_LOGIN: ${{ vars.ASSAY_BLESS_LOGIN }}
  ASSAY_STRONG_MODELS: ${{ vars.ASSAY_STRONG_MODELS }}
jobs:
  planted:
    steps:
      - name: caller
        env:
          DESKREAD_CI_WORKFLOW_TOKEN: ${{ github.token }}
          BOARD_PUSH_TOKEN: ${{ steps.app-token.outputs.token }}
        run: |
          ` + boardHelper + `
          while : ; do
            board --write-and-record
          done
`
	const direct = `"${RUNNER_TEMP}/bin/statusgen" --root . --write-and-record --forge --ci-workflow-token`
	for _, tc := range []struct{ name, before, after, want string }{
		{"positive", "", "", ""},
		{"map", "${{ vars.ASSAY_HUMAN_LOGIN_MAP }}", "", "missing ASSAY_HUMAN_LOGIN_MAP"},
		{"apps", "${{ vars.ASSAY_TRUSTED_BOT_SLUGS }}", "", "missing ASSAY_TRUSTED_BOT_SLUGS"},
		{"person", "${{ vars.ASSAY_BLESS_LOGIN }}", "", "missing ASSAY_BLESS_LOGIN"},
		{"models", "${{ vars.ASSAY_STRONG_MODELS }}", "", "missing ASSAY_STRONG_MODELS"},
		{"token", "${{ github.token }}", appTokenExpr, "not get the job's own token"},
		{"helper keeps the token", "env -u BOARD_PUSH_TOKEN ", "", "not the known one"},
		{"direct call beside the push token", "board --write-and-record", direct, "starts with the token that can write"},
		{"direct call without the transport", "board --write-and-record", strings.TrimSuffix(direct, " --ci-workflow-token"), "missing --ci-workflow-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := good
			if tc.before != "" {
				raw = strings.Replace(raw, tc.before, tc.after, 1)
			}
			problems, count := forgeCallProblems(parseWorkflow(t, []byte(raw), "plant"))
			got := strings.Join(problems, "\n")
			if count != 1 || (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
				t.Fatalf("%d calls, want %q, got %q", count, tc.want, got)
			}
		})
	}
}

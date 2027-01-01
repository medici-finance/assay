package wiring

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const gitlabRoster = `ASSAY_BLESS_LOGIN=pat:9
ASSAY_TRUSTED_LOGINS=pat:9
ASSAY_TRUSTED_BOT_SLUGS=worker=gitlab:app-worker:3,board-writer=gitlab:app-board:8
ASSAY_ALLOWED_REPOS=acme/app:ci:private
ASSAY_REPO_FORGES=acme/app=gitlab
ASSAY_GITLAB_ROLE_EMAILS=worker=worker@forge.test,board-writer=board@forge.test
`

// TestGitLabJobRecordsAMerge runs the board job that init writes, from the record of what was merged
// to the push, with the real statusgen and a bare origin. The job reads no forge: the merge commit has
// the description of the merge request in it, and that names the brief.
func TestGitLabJobRecordsAMerge(t *testing.T) {
	tool := buildTool(t)
	ci := initGitlabCI(t)
	_, script, ok := strings.Cut(gitlabRegenScript(t, ci), "before=")
	if !ok {
		t.Fatal("the board job records nothing")
	}
	script = "set -euo pipefail\npushcred_push() { [ -z \"$REFUSED_PUSH\" ] && git push -q \"$@\"; }\npushcred_classify() { echo other; }\n" +
		"pushcred_fail() { echo \"$2: $1\"; }\nboard_remote=\"$ORIGIN\"\nbefore=" + script

	// Each case starts from a merge with this message, after what the case does to the merged tree.
	merged := "Merge branch 'feat/one' into 'main'\n\nThe store\n\nIt has a [skip-status-regen] in its text.\n\nBrief: alpha/01\n\nSee merge request acme/app!4"

	// The job skips its own commit, and never a merge whose description quotes the marker.
	rule := regexp.MustCompile(`"push" && \$(CI_COMMIT_\w+) =~ /\\\[skip-status-regen\\\]/`).FindStringSubmatch(ci)
	if rule == nil {
		t.Fatal("the board job does not skip its own commit")
	}
	title, _, _ := strings.Cut(merged, "\n")
	if read := map[string]string{"CI_COMMIT_TITLE": title, "CI_COMMIT_MESSAGE": merged}[rule[1]]; read == "" || strings.Contains(read, "[skip-status-regen]") {
		t.Errorf("a merge whose description has the marker does not start the board job, which reads $%s", rule[1])
	}

	board := "statusgen: chore(status): regenerate [skip-status-regen]"
	recorded := "app-board: chore(board): record what was merged|" + board
	spaced := strings.NewReplacer("ASSAY_TRUSTED_BOT_SLUGS=worker=gitlab:app-worker:3,", "export ASSAY_TRUSTED_BOT_SLUGS='worker=gitlab:app-worker:3, ",
		"app-board:8", "app-board:8'", "worker=worker@forge.test,board-writer=board@forge.test", `"board-writer=board@forge.test worker=worker@forge.test"`).Replace(gitlabRoster)
	const roles = "ASSAY_TRUSTED_BOT_SLUGS=worker=gitlab:app-worker:3,board-writer=gitlab:app-board:8"
	single := strings.Replace(gitlabRoster, roles, "ASSAY_TRUSTED_BOT_SLUGS='board-writer=gitlab:app-board:8,worker=gitlab:app-worker:3'", 1)
	alike := strings.Replace(gitlabRoster, roles, "ASSAY_TRUSTED_BOT_SLUGS=old-board-writer=gitlab:app-old:5,board-writer=gitlab:app-board:8", 1)
	part := "delivery: [{in: \"app#4\", covers: partial}]\n"
	// These merges go on record, and the brief stays open: they are a part of it, or may be.
	open := []string{"a part, merged without a number", "a part by its title"}
	for name, c := range map[string]struct {
		message, roster, stop string
		code                  int
		commits, says         string
	}{
		"a merge that names a brief":                   {merged, gitlabRoster, "", 0, recorded, "wrote 1 row"},
		"a merge that names none":                      {"Merge branch 'feat/one' into 'main'", gitlabRoster, "", 0, board, ""},
		"a roster without board-writer":                {merged, strings.ReplaceAll(gitlabRoster, "board-writer=", "desk="), "", 0, board, "run deskreconcile"},
		"no roster":                                    {merged, "", "", 0, board, "run deskreconcile"},
		"a record that the lint stops":                 {merged, gitlabRoster, "lint", 1, board, "did not land"},
		"a roster with spaces":                         {merged, spaced, "", 0, recorded, "wrote 1 row"},
		"a roster in single quotes":                    {merged, single, "", 0, recorded, "wrote 1 row"},
		"a role with a longer name":                    {merged, alike, "", 0, recorded, "wrote 1 row"},
		"a declared part":                              {merged, gitlabRoster, "part", 0, board, ""},
		"a part, and a line like GitLab's in its text": {strings.Replace(merged, "\n\nBrief:", "\n\nSee merge request acme/app!9\n\nBrief:", 1), gitlabRoster, "part", 0, board, ""},
		"a part, merged without a number":              {strings.TrimSuffix(merged, "\n\nSee merge request acme/app!4"), gitlabRoster, "part", 0, recorded, "alpha/01"},
		"another one is the part":                      {strings.Replace(merged, "app!4", "app!5", 1), gitlabRoster, "part", 0, recorded, "wrote 1 row"},
		"a part by its title":                          {strings.Replace(merged, "The store", "The store (partial)", 1), gitlabRoster, "", 0, recorded, "alpha/01"},
		"a push that is refused":                       {merged, gitlabRoster, "push", 1, "", "statusgen board regen: other"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			work, origin, home, bin := filepath.Join(dir, "work"), filepath.Join(dir, "origin.git"), filepath.Join(dir, "home"), filepath.Join(dir, "bin")
			for _, d := range []string{work, filepath.Join(home, ".config/assay"), bin} {
				if err := os.MkdirAll(d, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			env := append(scrubbedEnv(), "HOME="+home, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "GIT_CONFIG_NOSYSTEM=1",
				"GITHUB_ACTIONS=", "ORIGIN="+origin, "REFUSED_PUSH="+map[string]string{"push": "yes"}[c.stop], "CI_PROJECT_PATH=acme/app", "CI_DEFAULT_BRANCH=main")
			run := func(who, command string, args ...string) (string, error) {
				cmd := exec.Command(command, args...)
				cmd.Dir = work
				cmd.Env = append(env[:len(env):len(env)], "GIT_COMMITTER_NAME="+who, "GIT_COMMITTER_EMAIL="+who+"@forge.test", "GIT_AUTHOR_NAME="+who, "GIT_AUTHOR_EMAIL="+who+"@forge.test")
				if who == "" {
					cmd.Env = env
				}
				out, err := cmd.CombinedOutput()
				return strings.TrimSpace(string(out)), err
			}
			must := func(who, command string, args ...string) string {
				t.Helper()
				out, err := run(who, command, args...)
				if err != nil {
					t.Fatalf("%s %v: %v\n%s", command, args, err, out)
				}
				return out
			}
			if c.roster != "" {
				putFile(t, filepath.Join(home, ".config/assay/roster.env"), c.roster)
			}
			// statusgen itself, or one that stops at the lint of what is to land.
			gate := ""
			if c.stop == "lint" {
				gate = "case \" $* \" in *\" --landing \"*) echo 'LINT: FAIL'; exit 1 ;; esac\n"
			}
			putFile(t, filepath.Join(bin, "statusgen"), "#!/bin/sh\n"+gate+"exec '"+tool+"' \"$@\"\n")
			if err := os.Chmod(filepath.Join(bin, "statusgen"), 0o755); err != nil {
				t.Fatal(err)
			}

			must("", "git", "init", "-q", "--bare", "-b", "main", origin)
			must("", "git", "init", "-q", "-b", "main")
			must("", "git", "remote", "add", "origin", "http://ci-token@inside.test/acme/app.git") // as a runner may clone
			must("", tool, "init", "--forge", "gitlab")
			alpha := filepath.Join(work, "docs/streams/alpha")
			if err := os.MkdirAll(filepath.Join(alpha, "records"), 0o755); err != nil {
				t.Fatal(err)
			}
			putFile(t, filepath.Join(work, "docs/spec.md"), "# Spec\n")
			putFile(t, filepath.Join(work, "docs/streams/graph-repos.yaml"), "schema: graph-repos-v1\ncell: acme\nrepos:\n  app: {cell: acme, repo: acme/app}\n")
			putFile(t, filepath.Join(alpha, "README.md"), "---\nstream: alpha\nstatus: active\npriority: P1\nboard: generated\n---\n\n# Alpha\n\n<!-- statusgen:briefs:begin -->\n<!-- statusgen:briefs:end -->\n")
			putFile(t, filepath.Join(alpha, "records/.gitkeep"), "")
			putFile(t, filepath.Join(alpha, "brief-01-one.md"), jobBrief("01", "model", "no", map[string]string{"part": part}[c.stop]))
			must("", tool, "regen", "--readmes", "--root", ".")
			must("pat", "git", "add", "-A")
			must("pat", "git", "commit", "-qm", "a board")
			must("worker", "git", "checkout", "-qb", "feat/one")
			putFile(t, filepath.Join(work, "app.py"), "print(1)\n")
			must("worker", "git", "add", "app.py")
			must("worker", "git", "commit", "-qm", "the store")
			must("worker", "git", "checkout", "-q", "main")
			must("pat", "git", "merge", "-q", "--no-ff", "-m", c.message, "feat/one")
			merge := must("", "git", "rev-parse", "HEAD")
			must("", "git", "push", "-q", origin, "main")

			out, err := run("", "bash", "-c", script)
			if (err != nil) != (c.code != 0) || !strings.Contains(out, c.says) {
				t.Errorf("%v\n%s", err, out)
			}
			if number := regexp.MustCompile(`See merge request acme/app!([0-9])$`).FindStringSubmatch(c.message); number != nil && strings.Contains(c.commits, "record") {
				if record := must("", "git", "--git-dir", origin, "grep", "-h", "-A9", "\"delivery\"", "main", "--", "docs/streams/alpha/records"); !regexp.MustCompile(`"pr": *` + number[1] + `\b`).MatchString(record) {
					t.Errorf("the record does not name merge request %s:\n%s", number[1], record)
				}
			}
			landed := must("", "git", "--git-dir", origin, "log", "--reverse", "--format=%an: %s", merge+"..main")
			if got := strings.ReplaceAll(landed, "\n", "|"); got != c.commits {
				t.Errorf("main gained %q\n%s", got, out)
			}
			if c.commits == "" {
				return
			}
			for file, row := range map[string]string{"STATUS.md": "| alpha | 01 | implemented |", "docs/streams/alpha/README.md": "implemented"} {
				text := must("", "git", "--git-dir", origin, "show", "main:"+file)
				if want := strings.Contains(c.commits, "record") && !slices.Contains(open, name); strings.Contains(text, row) != want {
					t.Errorf("%s says implemented: %v\n%s", file, !want, text)
				}
			}

			// The next push finds nothing new.
			if c.code == 0 {
				if out, err := run("", "bash", "-c", script); err != nil || must("", "git", "--git-dir", origin, "rev-parse", "main") != must("", "git", "rev-parse", "HEAD") || strings.Contains(out, "wrote 1") {
					t.Errorf("a second run: %v\n%s", err, out)
				}
			}
		})
	}
}

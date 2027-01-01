package scaffold

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
	"gopkg.in/yaml.v3"
)

// repo is a new git repository, with an origin remote unless it is "".
func repo(t *testing.T, name, origin string) string {
	dir := filepath.Join(t.TempDir(), name)
	for _, args := range [][]string{{"init", "-q", dir}, {"-C", dir, "remote", "add", "origin", origin}} {
		if args[0] == "-C" && origin == "" {
			continue
		}
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	return dir
}

func written(t *testing.T, dir string) map[string]string {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func start(dir, forge string, dry bool) (int, string, string) {
	var out, errs bytes.Buffer
	code := Init{Root: dir, Forge: forge, DryRun: dry, Version: "v1", Out: &out, Err: &errs}.Run()
	return code, out.String(), errs.String()
}

func TestWhichJobFile(t *testing.T) {
	const github, gitlab = ".github/workflows/assay-statusgen.yml", ".gitlab-ci.yml"
	for _, c := range []struct{ origin, forge, want string }{
		{"", "", github},
		{"https://github.com/o/n.git", "", github},
		{"git" + "@gitlab.example.com:o/n.git", "", gitlab},
		{"https://git.example.org/o/n", "", ""},
		{"https://git.example.org/o/n", "gitlab", gitlab},
		{"/srv/git/n", "", ""},
	} {
		dir := repo(t, "My_Repo", c.origin)
		code, _, _ := start(dir, c.forge, false)
		got := written(t, dir)
		for _, f := range []string{github, gitlab} {
			if _, ok := got[f]; ok != (f == c.want) {
				t.Errorf("%+v: %s written is %v", c, f, ok)
			}
		}
		if code != 0 || got["docs/streams/my-repo/README.md"] == "" || got[".assay-versions"] == "" {
			t.Errorf("%+v: exit %d", c, code)
		}
		for p, s := range got {
			if strings.Contains(s, "{{s") || strings.Contains(s, "{{>") {
				t.Errorf("%s keeps a placeholder", p)
			}
			if strings.HasSuffix(p, ".yml") && yaml.Unmarshal([]byte(s), new(map[string]any)) != nil {
				t.Errorf("%s is not YAML", p)
			}
		}
	}
}

func TestTheNewBoardLoads(t *testing.T) {
	dir := repo(t, "findings", "") // a register's name is not free for a stream
	start(dir, "", false)
	x, err := tree.Load(context.Background(), tree.Options{Root: dir, Env: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range x.Gaps {
		if g.Blocks {
			t.Errorf("%s: %s", g.Path, g.Why)
		}
	}
	if x.ByID["findings-stream/01"] == nil {
		t.Error("the first brief is not on the board")
	}
}

func TestNothingIsOverwritten(t *testing.T) {
	dir := repo(t, "n", "")
	if code, _, _ := start(dir, "", true); code != 0 || len(written(t, dir)) != 0 {
		t.Fatal("a dry run wrote something")
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "x")
	if err := os.Symlink(outside, filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Skip(err)
	}
	start(dir, "", false)
	if _, err := os.Stat(outside); err == nil {
		t.Error("a file was written through a link")
	}
	if err := os.Remove(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	start(dir, "", false)
	before := written(t, dir)
	code, _, _ := start(dir, "", false)
	after := written(t, dir)
	if code != 0 || before["CLAUDE.md"] != "mine" || len(before) != len(after) {
		t.Error("a second run changed something")
	}
}

func TestAnIgnoredBoardIsRefused(t *testing.T) {
	dir := repo(t, "n", "")
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("STATUS.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := start(dir, "", false); code != 1 || len(written(t, dir)) != 1 || !strings.Contains(errs, ".gitignore:1") {
		t.Errorf("exit %d: %s", code, errs)
	}
}

// Outside git nothing is ignored. When git fails for another reason, nobody knows.
func TestWhatGitIgnoresMayBeUnknown(t *testing.T) {
	if _, err := Ignored(t.TempDir()); !errors.Is(err, ErrNoRepo) {
		t.Errorf("in no repository: %v", err)
	}
	dir := repo(t, "n", "")
	if out, err := Ignored(dir); err != nil || len(out) > 0 {
		t.Errorf("nothing is ignored: %q %v", out, err)
	}
	for _, name := range []string{"index", "HEAD"} {
		if err := os.WriteFile(filepath.Join(dir, ".git", name), []byte("broken"), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := Ignored(dir); err == nil || errors.Is(err, ErrNoRepo) {
			t.Errorf("git cannot read its %s: %q %v", name, out, err)
		}
	}
}

func TestAnchorsAreRefreshed(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		dir := repo(t, "n", "https://gitlab.com/o/n")
		start(dir, "", false)
		p := filepath.Join(dir, ".gitlab-ci.yml")
		raw, _ := os.ReadFile(p)
		good := strings.ReplaceAll(string(raw), "\n", eol)
		if len(Stale(good, "v1")) != 0 {
			t.Fatal("a fresh file is called stale")
		}
		old := strings.Replace(good, "pushcred_push() {", "pushcred_push() { :;", 1)
		if old == good || len(Stale(old, "v1")) != 1 {
			t.Fatal("an old script is not noticed")
		}
		for _, dry := range []bool{true, false} {
			if err := os.WriteFile(p, []byte(old), 0o644); err != nil {
				t.Fatal(err)
			}
			code := Refresh(dir, dry, new(bytes.Buffer), new(bytes.Buffer))
			got, _ := os.ReadFile(p)
			if want := map[bool]string{true: old, false: good}[dry]; code != 0 || string(got) != want {
				t.Errorf("dry %v: exit %d, right file %v", dry, code, string(got) == want)
			}
		}
	}
	if len(Stale("statusgen-regen:\n  script: []\n", "v1")) != 1 {
		t.Error("a job file from before the anchors is not noticed")
	}
}

// TestTheGateReadsTheForge runs the step that installs deskread: only the pinned bytes get in, and
// they land beside statusgen, for it starts no other one.
func TestTheGateReadsTheForge(t *testing.T) {
	raw, err := files.ReadFile("files/github.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		On struct {
			Change struct{ Types []string } `yaml:"pull_request"`
		}
		Jobs map[string]struct {
			Steps []struct {
				Name, Run string
				Env       map[string]string
			}
		}
	}
	if err := yaml.Unmarshal(bytes.ReplaceAll(raw, []byte("{{>boardadd}}"), nil), &wf); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"opened", "synchronize", "reopened", "ready_for_review", "edited"} {
		if !slices.Contains(wf.On.Change.Types, kind) {
			t.Errorf("no run on %s, so a check stays green from an earlier text", kind)
		}
	}
	step, last := "", wf.Jobs["decision-gate"].Steps
	for _, s := range last {
		if strings.HasPrefix(s.Name, "Install pinned deskread") {
			step = s.Run
		}
	}
	if s := last[len(last)-1]; s.Env["DESKREAD_CI_WORKFLOW_TOKEN"] == "" || !strings.Contains(s.Run, "--ci-workflow-token") {
		t.Errorf("the gate reads the forge with no token: %+v", s)
	}
	dir := t.TempDir()
	sh := func(script string) (string, error) {
		cmd := exec.Command("bash", "-c", script)
		cmd.Dir, cmd.Env = dir, append(os.Environ(), "PATH="+dir+"/bin:"+os.Getenv("PATH"), "RUNNER_TEMP="+dir)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := sh(`set -e; mkdir bin assay-bin in; echo reads > in/deskread; tar -C in -czf a.tar.gz .
printf '#!/bin/sh\nfor o; do :; done; cp a.tar.gz "$o"\n' > bin/gh; chmod +x bin/*`); err != nil {
		t.Fatal(out)
	}
	step = strings.ReplaceAll(step, "/tmp/", dir+"/")
	const pin = `echo "desk-tools-$(uname -s | tr A-Z a-z)-$(uname -m | sed 's/^x86_64$/amd64/; s/^aarch64$/arm64/').tar.gz v1 `
	for _, c := range []struct {
		pin string
		ok  bool
	}{{":", false}, {pin + `$(printf x | shasum -a 256 | cut -c1-64)" > .assay-versions`, false}, {pin + `$(shasum -a 256 a.tar.gz | cut -c1-64)" > .assay-versions`, true}} {
		out, err := sh("set -e; touch .assay-versions; " + c.pin + "\n" + step)
		if _, no := os.Stat(filepath.Join(dir, "assay-bin", "deskread")); (err == nil) != c.ok || (no == nil) != c.ok {
			t.Errorf("%s: %v\n%s", c.pin, err, out)
		}
	}
}

// A tool that starts another one takes it only from a folder nobody else can write, and on a hosted
// runner /usr/local/bin is not one.
func TestToolsLieInAFolderOfTheJob(t *testing.T) {
	for name, want := range map[string]int{"github.tmpl": 5, "gitlab.tmpl": 1} {
		body, n := text(name), 0
		for _, l := range strings.Split(body, "\n") {
			if l = strings.TrimSpace(l); strings.Contains(l, "install -m 0755 ") {
				if n++; strings.Contains(l, "sudo") || !strings.Contains(l, ` "$bin/`) && !strings.Contains(l, ` "${RUNNER_TEMP}/assay-bin/`) {
					t.Errorf("%s: %s", name, l)
				}
			}
		}
		if n != want || strings.Contains(strings.ReplaceAll(body, "can write /usr/local/bin.", ""), "/usr/local/bin") {
			t.Errorf("%s: %d installs", name, n)
		}
	}
}

// A job on a GitLab of your own may clone from any address, and statusgen knows only the forge of its
// roster. Without the name it takes the project's own deliveries for another repository's.
func TestGitLabJobsNameTheProject(t *testing.T) {
	named := 0
	for l := range strings.Lines(text("gitlab.tmpl")) {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "#") || strings.HasPrefix(l, "echo ") || !strings.Contains(l, "statusgen --") && !strings.Contains(l, "statusgen reconcile ") {
			continue
		}
		// Only the lint job runs for a merge request. The other jobs have no such variable.
		want := `--repo "${CI_PROJECT_PATH}"`
		if strings.Contains(l, "CI_MERGE_REQUEST_TARGET_BRANCH_NAME") {
			want = `--repo "${CI_MERGE_REQUEST_PROJECT_PATH}"`
		}
		if named++; !strings.Contains(l, want) {
			t.Error(l)
		}
	}
	if named != 4 {
		t.Errorf("%d runs of statusgen", named)
	}
}

// Without a base, one old problem on the main branch stops every change.
func TestAChangeIsJudgedAgainstItsBase(t *testing.T) {
	for name, want := range map[string]string{
		"github.tmpl": "        run: statusgen --lint --base HEAD^1\n",
		"gitlab.tmpl": "    - statusgen --lint --repo \"${CI_MERGE_REQUEST_PROJECT_PATH}\" --base \"refs/remotes/origin/${CI_MERGE_REQUEST_TARGET_BRANCH_NAME}\"\n",
	} {
		body := text(name)
		if job, _, _ := strings.Cut(body[strings.Index(body, "lint:\n"):], "regen:\n"); !strings.Contains(job, want) || !strings.Contains(job, "fetch-depth: 0") && !strings.Contains(job, `GIT_DEPTH: "0"`) {
			t.Errorf("%s: the lint job has no base, or not its history", name)
		}
	}
}

// A board is only as good as what is on record: without this job nothing records a merge. It has to
// come before the tables are written, or they show the state of an hour ago.
// regression: #2372
func TestTheScheduledJobRecordsWhatMerged(t *testing.T) {
	var wf struct {
		On struct {
			Schedule []struct{ Cron string }
		}
		Jobs map[string]struct {
			If          string
			Permissions map[string]string
			Steps       []struct {
				Name, If, Run string
				Env           map[string]string
			}
		}
	}
	if err := yaml.Unmarshal(bytes.ReplaceAll([]byte(text("github.tmpl")), []byte("{{>boardadd}}"), nil), &wf); err != nil {
		t.Fatal(err)
	}
	const scheduled = "github.event_name == 'schedule'"
	const reconcile = `statusgen reconcile --apply --signed --root . --repo "$GITHUB_REPOSITORY" --ci-workflow-token`
	job := wf.Jobs["regen"]
	if len(wf.On.Schedule) != 1 || wf.On.Schedule[0].Cron == "" || !strings.Contains(job.If, scheduled) {
		t.Fatalf("no schedule starts the job: %v, %q", wf.On.Schedule, job.If)
	}
	if p := job.Permissions; len(p) != 3 || p["contents"] != "write" || p["pull-requests"] != "read" || p["issues"] != "read" {
		t.Errorf("permissions: %v", p)
	}
	want := []string{"assay-bin/deskread", "git config user.email", "statusgen reconcile --apply ", "statusgen --root .", "statusgen regen --readmes", "git push"}
	var order []string
	for _, s := range job.Steps {
		for _, part := range want {
			if strings.Contains(s.Run, part) {
				order = append(order, part)
			}
		}
		if strings.Contains(s.Run, "statusgen reconcile") {
			// The whole step: a comment, a missing flag or "|| true" would record less and stay green.
			if s.If != scheduled || s.Env["DESKREAD_CI_WORKFLOW_TOKEN"] == "" || s.Run != reconcile {
				t.Errorf("the reconcile does not run as it should: %+v", s)
			}
		}
	}
	if !slices.Equal(order, want) {
		t.Errorf("steps in the order %q", order)
	}
}

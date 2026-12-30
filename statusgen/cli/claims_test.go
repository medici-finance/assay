package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"

	"github.com/medici-finance/assay/statusgen/tree"
)

// asRole asks for the queue the way a desk session does, with a git that must not reach the network.
func (r repo) asRole(deskgit string, env ...string) (out string, raw bool) {
	r.Helper()
	if runtime.GOOS == "windows" {
		r.Skip("the stand-ins are shell scripts")
	}
	bin := r.TempDir()
	git, err := exec.LookPath("git")
	if err != nil {
		r.Fatal(err)
	}
	marker := filepath.Join(bin, "raw")
	for name, body := range map[string]string{
		"git":     "case \"$*\" in *ls-remote*|*fetch*) touch '" + marker + "'; exit 0;; esac\nexec '" + git + "' \"$@\"",
		"deskgit": deskgit,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
			r.Fatal(err)
		}
	}
	old := os.Getenv("PATH")
	path := bin + string(os.PathListSeparator) + old
	if err := os.Setenv("PATH", path); err != nil {
		r.Fatal(err)
	}
	defer func() {
		if err := os.Setenv("PATH", old); err != nil {
			r.Fatal(err)
		}
	}()
	var o, e bytes.Buffer
	c := &Call{Version: "v9", Ctx: context.Background(), In: strings.NewReader(""), Out: &o, Err: &e, Now: *r.now,
		Env: append([]string{"PATH=" + path, "HOME=" + os.Getenv("HOME")}, env...)}
	ask := []string{"--next-up", "--root", r.dir}
	if c.env("DESK_LOOP") == "" { // a session with a role needs no flag
		ask = append(ask, "--role-claims")
	}
	if code := c.Do(ask); code != Yes {
		r.Fatalf("exit %d: %s", code, e.String())
	}
	_, err = os.Stat(marker)
	return o.String(), err == nil
}

// TestRoleClaims: a role that cannot read the claims does not know them. Raw git would answer, with
// whatever credential lies around, and half an answer would read as "nobody works on this".
func TestRoleClaims(t *testing.T) {
	r := newRepo(t)
	const good = `{"schema":1,"repo":"acme/app","complete":true,"heads":["refs/heads/feat/alpha-01"]}`
	if out, raw := r.asRole("echo '" + good + "'"); raw || !strings.Contains(out, `"claimsKnown":true`) || strings.Contains(out, `"alpha/01"`) {
		t.Errorf("a claimed brief is offered: raw git %v\n%s", raw, out)
	}
	for _, bad := range []string{
		"echo unreadable-role-custody >&2; exit 5",
		"echo '" + strings.Replace(good, `"complete":true`, `"complete":false`, 1) + "'",
		"echo '" + strings.Replace(good, `"complete":true,`, "", 1) + "'",
		"echo '" + strings.Replace(good, "acme/app", "acme/other", 1) + "'",
		"echo '" + strings.Replace(good, `"schema":1`, `"schema":99`, 1) + "'",
		`echo '{"schema":1,"repo":"acme/app","complete":true,"heads":null}'`,
		`echo '{"schema":1,"repo":"acme/app","complete":true,"heads":["refs/heads/x","refs/heads/x"]}'`,
		`echo '{"schema":1,"repo":"acme/app","complete":true,"heads":["refs/tags/v1"]}'`,
		`echo '{"schema":1,"repo":"acme/app","complete":true,"heads":["refs/heads/x"],"tips":{"refs/heads/y":"1"}}'`,
		"echo '{'",
	} {
		if out, raw := r.asRole(bad); raw || !strings.Contains(out, `"claimsKnown":false`) {
			t.Errorf("%s: raw git %v\n%s", bad, raw, out)
		}
	}
}

// TestDriveFloor: a drive may have six briefs under way; more of it is counted, not offered.
func TestDriveFloor(t *testing.T) {
	r := newRepo(t)
	readme, err := os.ReadFile(filepath.Join(r.dir, "docs/streams/alpha/README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"beta", "gamma"} {
		r.write("docs/streams/"+s+"/README.md", strings.ReplaceAll(string(readme), "alpha", s))
		for i := range 6 {
			n := fmt.Sprintf("%02d", i+1)
			r.write("docs/streams/"+s+"/brief-"+n+"-x.md", strings.ReplaceAll(brief(n, "depends: []\n"), "alpha", s))
		}
	}
	ask := func(complete bool, heads ...string) (string, int) {
		for i := range heads {
			heads[i] = `"refs/heads/feat/` + heads[i] + `"`
		}
		out, _ := r.asRole(fmt.Sprintf(`echo '{"schema":1,"repo":"acme/app","complete":%v,"heads":[%s]}'`, complete, strings.Join(heads, ",")))
		return out, strings.Count(out, `"driveSlug":"go"`)
	}
	if out, _ := ask(true); strings.Contains(out, "drive") {
		t.Errorf("no drive is in force, and the queue speaks of one: %s", out)
	}
	r.write("docs/roadmap/drives/go.yaml", "slug: go\nstate: active\ndeclared-by: ann\nintensity: push\nstarts: "+
		r.now.AddDate(0, 0, -1).Format("2006-01-02")+"\nexpires: "+r.now.AddDate(0, 0, 5).Format("2006-01-02")+"\nitems:\n  - stream: beta\n  - stream: gamma\n")
	for _, c := range []struct {
		complete bool
		heads    []string
		offered  int
		want     string
	}{
		{true, nil, 6, `"driveWorkerCap":6,"heldByDriveWorkerCap":2}`},
		{true, []string{"beta-01", "gamma-01", "gamma-02"}, 3, `"driveInFlight":3,"heldByDriveWorkerCap":2}`},
		{true, []string{"beta-01", "beta-02", "beta-03", "beta-04", "beta-05", "beta-06"}, 0, `"driveInFlight":6,"heldByDriveWorkerCap":4}`},
		{false, nil, 0, `"driveWorkerUnknown":"`},
	} {
		if out, n := ask(c.complete, c.heads...); n != c.offered || !strings.Contains(out, c.want) || !strings.Contains(out, `"brief":"alpha/01"`) {
			t.Errorf("%d under way, known %v: %d of the drive offered, want %d with %s\n%s", len(c.heads), c.complete, n, c.offered, c.want, out)
		}
	}
}

// TestClaimBridge asks the real deskgit, built from its own module, over a local repository.
func TestClaimBridge(t *testing.T) {
	r := newRepo(t)
	if runtime.GOOS == "windows" {
		t.Skip("the stand-ins are shell scripts")
	}
	helper := filepath.Join(t.TempDir(), "deskgit.test")
	build := exec.Command("go", "test", "-c", "-o", helper, "./cmd/deskgit")
	build.Dir = "../../tools/desk"
	build.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "HOME="+homeAtStart)
	if out, err := goquiet.Cmd(build).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	r.git("branch", "feat/alpha-01")
	r.git("config", "remote.origin.url", "https://github.com/example-org/tracker.git")
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, "example-org"), 0o700); err != nil {
		t.Fatal(err)
	}
	r.git("clone", "-q", "--bare", r.dir, filepath.Join(project, "example-org/tracker.git"))
	home := os.Getenv("HOME")
	token := filepath.Join(home, "role.token")
	for p, body := range map[string]string{
		token: "bridge-role-fixture",
		filepath.Join(home, ".config/assay/roster.env"): "ASSAY_REPOS=example-org/tracker\nASSAY_REPO_FORGES=example-org/tracker=github\nASSAY_TRUSTED_BOT_SLUGS=worker=github:example-worker\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	call := "exec '" + helper + "' -test.run '^TestHeadsBridge$' -- \"$@\""
	env := func(loop, custody string) []string {
		return []string{"DESK_LOOP=" + loop, "ASSAY_HEADS_TEST=1", "ASSAY_HEADS_ROOT=" + r.dir, "ASSAY_HEADS_PROJECT=" + project, "ASSAY_HEADS_CUSTODY=" + custody}
	}
	if out, raw := r.asRole(call, env("worker-desk", token)...); raw || !strings.Contains(out, `"claimsKnown":true`) {
		t.Errorf("raw git %v\n%s", raw, out)
	}
	for _, e := range [][]string{env("", token), env("unsupported", token), env("worker-desk", filepath.Join(home, "none"))} {
		if out, raw := r.asRole(call, e...); raw || !strings.Contains(out, `"claimsKnown":false`) {
			t.Errorf("%v: raw git %v\n%s", e[0], raw, out)
		}
	}
}

var homeAtStart = os.Getenv("HOME")

// buildInto builds statusgen into bin. Go gets the home that this process started with: in one of a
// test it would load every module again, into files that the end of the test cannot remove.
func buildInto(t *testing.T, bin string) {
	t.Helper()
	cmd := exec.Command("go", "build", "-o", filepath.Join(bin, "statusgen"), "..")
	cmd.Env = append(os.Environ(), "HOME="+homeAtStart)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// TestTheQueueSaysWhatWasNotRead: without the merged pull requests no delivery is proven, and an empty
// queue must not look like no work. A call that did not ask for them says nothing of them.
func TestTheQueueSaysWhatWasNotRead(t *testing.T) {
	r := newRepo(t)
	for name, c := range map[string]struct {
		ask  []string
		want string
	}{
		"read":      {[]string{"--forge-snapshot", r.said(&tree.Forge{At: clock})}, ""},
		"no answer": {[]string{"--forge-snapshot", r.said(&tree.Forge{At: clock, Missing: map[string]string{"prs": "no answer in 60s"}})}, "no answer in 60s"},
		"nothing":   {[]string{"--forge-snapshot", r.said(&tree.Forge{At: clock, Missing: map[string]string{"all": "refused"}})}, "refused"},
		"not asked": {[]string{"--forge=false"}, ""},
	} {
		var got struct {
			Why *string `json:"mergesReason"`
		}
		code, out, errs := r.run(append([]string{"queue", "--role-claims"}, c.ask...)...)
		if err := json.Unmarshal([]byte(out), &got); err != nil || code != Yes || (got.Why != nil) != (c.want != "") || c.want != "" && *got.Why != c.want {
			t.Errorf("%s: %d %v %s%s", name, code, err, out, errs)
		}
	}
}

// TestClaimsMoveNobodysTurn: a call that reads the claims and nothing else of the forge says of each
// brief whose turn it is as one that reads nothing.
func TestClaimsMoveNobodysTurn(t *testing.T) {
	r, _ := deliveredRepo(t)
	r.passed()
	r.write("docs/streams/alpha/brief-01-one.md", strings.Replace(brief("01", "depends: []\ndesign: DR-one\nruling: \"https://github.com/acme/app/issues/4#issuecomment-5\"\n"),
		"gate: model\n", "gate: human\ngate-why: \"it may hurt\"\n", 1))
	r.write("docs/streams/decisions/DR-one.md", "---\nid: DR-one\ndate: \"2029-01-02\"\ntitle: One\nconsequence: minor\ndecided-by: \"human:ada https://github.com/acme/app/issues/4#issuecomment-5\"\nalternatives: [\"none\"]\naccepted: [\"it stays\"]\n---\n\nText.\n")
	r.commit(worker, "a person decides")
	_, alone, _ := r.run("decisions", "--forge=false")
	code, out, errs := r.run("queue", "--forge=false", "--role-claims", "--decisions")
	var both struct {
		Decisions []decision `json:"decisions"`
	}
	if err := json.Unmarshal([]byte(out), &both); err != nil || code != Yes || len(both.Decisions) != 2 {
		t.Fatalf("%d %v %s%s", code, err, out, errs)
	}
	for i, line := range strings.Split(strings.TrimSpace(alone), "\n") {
		var d decision
		if err := json.Unmarshal([]byte(line), &d); err != nil || !reflect.DeepEqual(both.Decisions[i], d) {
			t.Errorf("%v: with the claims\n%+v\nwithout\n%+v", err, both.Decisions[i], d)
		}
	}
}

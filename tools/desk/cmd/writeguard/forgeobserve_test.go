package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/credential"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// clearingHome points the hook at a home of its own: a decoy login, and room for tokens.
func clearingHome(t *testing.T) (home, wt string) {
	t.Helper()
	_, wt = gitFixture(t)
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("GH_CONFIG_DIR", "")
	t.Setenv("GH_HOST", "")
	t.Setenv("ASSAY_CONFIG_HOME", "")
	t.Setenv("CLAUDE_PROJECT_DIR", wt)
	ambientEnv(t, "worker-desk", "fixture-session")
	writeAt(t, filepath.Join(home, ".config/gh/hosts.yml"), "decoy", 0o600)
	return home, wt
}

func writeAt(t *testing.T, p, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func clearingRefused(t *testing.T, wt, cmd, why string) {
	t.Helper()
	v, err := ambientRun(t, wt, "Bash", ambientBash(cmd))
	if err != nil || !v.Block || v.Rule != ruleForgeCredential {
		t.Errorf("%s: want the credential refusal, got block=%v rule=%q err=%v:\n%s", why, v.Block, v.Rule, err, cmd)
	}
}

func TestHookClearsFalseAlarms(t *testing.T) {
	home, wt := clearingHome(t)
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "deskcore", "writepolicy", "testdata", "false-alarms.txt"))
	if err != nil {
		t.Fatal(err)
	}
	writeAt(t, filepath.Join(home, ".config/assay/worker-token-123"), "fixture\n", 0o600)
	n := 0
	for _, part := range strings.Split("\n"+string(b), "\n%% ")[1:] {
		class, cmd, _ := strings.Cut(part, "\n")
		if strings.Contains(cmd, "desktoken") {
			continue // needs a mint on disk: TestHookConfirmsMint
		}
		n++
		cmd = strings.NewReplacer("/home/op", home, "/work/repo", wt).Replace(cmd)
		v, err := ambientRun(t, wt, "Bash", ambientBash(cmd))
		if err != nil || v.Block && (v.Rule == ruleForgeCredential || v.Rule == ruleGhFilter) {
			t.Errorf("%s: still refused by %s (err %v):\n%s", class, v.Rule, err, cmd)
		}
	}
	if n < 150 {
		t.Errorf("only %d shapes", n)
	}
}

func TestHookKeepsMustRefuse(t *testing.T) {
	_, wt := clearingHome(t)
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "deskcore", "writepolicy", "testdata", "must-refuse.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range strings.Split("\n"+string(b), "\n%% ")[1:] {
		_, cmd, _ := strings.Cut(part, "\n")
		cmd = strings.TrimSuffix(cmd, "\n")
		if v, err := ambientRun(t, wt, "Bash", ambientBash(cmd)); err != nil || !v.Block {
			t.Errorf("allowed (err %v):\n%s", err, cmd)
		}
	}
}

func TestHookFollowsLinksToTheLogin(t *testing.T) {
	home, wt := clearingHome(t)
	ambientAllowed(t, wt, "grep -n token notes.md")
	link := func(to, name string) {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(wt, name)); err != nil {
			t.Fatal(err)
		}
	}
	link(filepath.Join(home, ".config/gh/hosts.yml"), "file.md")
	link(filepath.Join(home, ".config/gh"), "dir")
	link(home, "up")
	if err := os.MkdirAll(filepath.Join(wt, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	link(filepath.Join(home, ".config/gh/hosts.yml"), "sub/x.md")
	link("loop", "loop")
	for _, cmd := range []string{"grep token file.md", "cat dir/config.yml; echo token", "grep -r token up/", "grep -r token dir/..", "cat < file.md; echo token",
		"grep token sub/*.md", "grep token sub/*", "for f in sub/*.md; do grep token \"$f\"; done", "cd dir && grep token x", "cp file.md y; echo token", "sed -n 's/a/x/p' file.md; echo token", "cat loop; echo token",
		"python3 -c \"print(open('file.md').read())\" token", "grep -rn token " + home, "grep -rn token ~", "cd ~ && grep -rn token .", "cat ~/.config/*/*; echo token"} {
		clearingRefused(t, wt, cmd, "a path that leads to the stored login")
	}
}

// A link to the login under a directory that is searched, compared or copied. rg and
// grep -r pass it by, and TestDeepLinksAreNotFollowed holds them to that.
func TestHookLinksUnderDirectories(t *testing.T) {
	home, wt := clearingHome(t)
	cmds := []string{"grep -rn token docs", "rg -n token docs", "rg -n token", "find docs -name token", "diff -r docs other; echo token", "diff docs other; echo token",
		"cp -r docs copy; cat copy/a/b/x; echo token", "mv docs moved; cat moved/a/b/x; echo token", "gofmt -l docs token", "grep -rn token docs/*"}
	writeAt(t, filepath.Join(wt, "docs/a/b/notes.md"), "token", 0o644)
	writeAt(t, filepath.Join(wt, "other/notes.md"), "token", 0o644)
	for _, cmd := range cmds {
		ambientAllowed(t, wt, cmd)
	}
	x := filepath.Join(wt, "docs/a/b/x")
	for _, to := range []string{filepath.Join(home, ".config/gh/hosts.yml"), filepath.Join(home, ".config"), home} {
		if err := os.Symlink(to, x); err != nil {
			t.Fatal(err)
		}
		for _, cmd := range cmds {
			clearingRefused(t, wt, cmd, "a link to the login under the directory")
		}
		ambientAllowed(t, wt, "grep -rn token other")
		if err := os.Remove(x); err != nil {
			t.Fatal(err)
		}
	}
	// A link that is relative leads elsewhere once it is copied.
	if err := os.Symlink("../../../other/notes.md", x); err != nil {
		t.Fatal(err)
	}
	ambientAllowed(t, wt, "grep -rn token docs")
	clearingRefused(t, wt, "cp -r docs copy; cat copy/a/b/x; echo token", "a relative link in a copied tree")
}

func TestDeepLinksAreNotFollowed(t *testing.T) {
	dir := t.TempDir()
	writeAt(t, filepath.Join(dir, "away/login"), "DECOY token", 0o600)
	writeAt(t, filepath.Join(dir, "tree/sub/a.md"), "token", 0o600)
	for to, name := range map[string]string{"away/login": "tree/sub/l", "away": "tree/sub/d"} {
		if err := os.Symlink(filepath.Join(dir, to), filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	ran := 0
	for _, argv := range [][]string{{"grep", "-rn", "token", "tree"}, {"rg", "-n", "--no-ignore", "--hidden", "token", "tree"}, {"rg", "-n", "token"}} {
		bin, err := exec.LookPath(argv[0])
		if err != nil {
			continue
		}
		ran++
		c := exec.Command(bin, argv[1:]...)
		c.Dir = dir
		if argv[len(argv)-1] == "token" {
			c.Dir = filepath.Join(dir, "tree")
		}
		if out, _ := c.CombinedOutput(); strings.Contains(string(out), "DECOY") || !strings.Contains(string(out), "a.md") {
			t.Errorf("%v printed:\n%s", argv, out)
		}
	}
	if ran == 0 {
		t.Skip("could not check: neither grep nor rg on PATH")
	}
}

func TestHookGitReadsStayLocal(t *testing.T) {
	home, wt := clearingHome(t)
	cmd := "git log --oneline --grep token"
	ambientAllowed(t, wt, cmd)
	fixtureGit(t, wt, "config", "remote.origin.promisor", "true")
	clearingRefused(t, wt, cmd, "a partial clone fetches as it reads")
	fixtureGit(t, wt, "config", "--unset", "remote.origin.promisor")
	ambientAllowed(t, wt, cmd)
	// A checkout whose top is the home directory can hold the login itself.
	fixtureGit(t, home, "init", "-q")
	writeAt(t, filepath.Join(home, "notes/a.md"), "x", 0o600)
	clearingRefused(t, wt, "git -C "+home+"/notes grep token", "the checkout is the home directory")
}

func TestHookKeepsRoleTokens(t *testing.T) {
	home, wt := clearingHome(t)
	t.Setenv("WORKER_APP_ID", "1")
	writeAt(t, filepath.Join(home, ".config/assay/worker-token-7"), "fixture\n", 0o600)
	use := ` && GH_TOKEN=$(cat "$T") gh api repos/o/r; echo token`
	ambientAllowed(t, wt, `T=$(desktoken worker --repo o/r) && rm -f out/*`+use)
	for _, cmd := range []string{"rm -f ~/.config/assay/*", "rm -rf ~/.config/assay", "mv ~/.config/assay/* .", "mv ~/.config/assay x", "echo x > ~/.config/assay/y"} {
		clearingRefused(t, wt, `T=$(desktoken worker --repo o/r) && `+cmd+use, "the token could be gone when it is read")
	}
	clearingRefused(t, wt, "grep -r token ~/.config/assay", "a search through the role tokens")
}

func TestHookStoreOutsideHome(t *testing.T) {
	home, wt := clearingHome(t)
	other := filepath.Join(filepath.Dir(home), "elsewhere")
	writeAt(t, filepath.Join(other, "creds"), "decoy", 0o600)
	ambientAllowed(t, wt, "grep token "+other+"/creds")
	t.Setenv("GH_CONFIG_DIR", other)
	clearingRefused(t, wt, "grep token "+other+"/creds", "GH_CONFIG_DIR names the store")
	t.Setenv("GH_CONFIG_DIR", "")
	t.Setenv("GH_HOST", "ghe.example.com")
	clearingRefused(t, wt, "grep token notes.md", "GH_HOST names another host")
}

func TestHookModuleShadows(t *testing.T) {
	_, wt := clearingHome(t)
	cmd := "python3 -c 'import json; print(json.dumps(1))' token"
	ambientAllowed(t, wt, cmd)
	writeAt(t, filepath.Join(wt, "json.py"), "", 0o644)
	clearingRefused(t, wt, cmd, "a file named like the module")
}

func TestHookTokenFileIsConfirmed(t *testing.T) {
	home, wt := clearingHome(t)
	dir := filepath.Join(home, ".config/assay")
	file := filepath.Join(dir, "worker-token-7")
	use := `export GH_TOKEN="$(cat ` + file + `)"; gh api repos/o/r --jq .state; echo status`
	clearingRefused(t, wt, use, "no such file")
	writeAt(t, file, " \n", 0o600)
	clearingRefused(t, wt, use, "a blank file gives gh an empty token")
	writeAt(t, file, "fixture\n", 0o600)
	ambientAllowed(t, wt, use)
	for name, body := range map[string]string{"other-token-7": "x", "worker-token-x": "x"} {
		writeAt(t, filepath.Join(dir, name), body, 0o600)
		clearingRefused(t, wt, strings.ReplaceAll(use, "worker-token-7", name), "not a token desktoken cached")
	}
	writeAt(t, filepath.Join(wt, "worker-token-7"), "x", 0o600)
	clearingRefused(t, wt, strings.ReplaceAll(use, dir, wt), "a token file outside desktoken's directory")
}

func TestHookOtherForgeHost(t *testing.T) {
	home, wt := clearingHome(t)
	file := filepath.Join(home, ".config/assay/worker-token-7")
	writeAt(t, file, "fixture\n", 0o600)
	named := `export GH_TOKEN="$(cat ` + file + `)"; gh pr view 1 -R o/r; echo token`
	here := strings.Replace(named, " -R o/r", "", 1)
	hosts := filepath.Join(home, ".config/gh/hosts.yml")
	writeAt(t, hosts, "github.com:\n    user: a\nh.example:\n    user: b\n", 0o600)
	ambientAllowed(t, wt, named)
	ambientAllowed(t, wt, here)
	writeAt(t, hosts, "h.example:\n    user: b\n", 0o600)
	clearingRefused(t, wt, named, "gh's only login is on another host, so it goes there by default")
	writeAt(t, hosts, "github.com:\n    user: a\n", 0o600)
	fixtureGit(t, wt, "remote", "add", "up", "git@github.com:o/r.git")
	ambientAllowed(t, wt, here)
	fixtureGit(t, wt, "remote", "add", "other", "https://h.example/o/r.git")
	clearingRefused(t, wt, here, "a remote on another host")
	ambientAllowed(t, wt, named)
	t.Setenv("GH_REPO", "h.example/o/r")
	clearingRefused(t, wt, named, "GH_REPO names another host")
}

func TestHookConfirmsMint(t *testing.T) {
	home, wt := clearingHome(t)
	dir := filepath.Join(home, ".config/assay")
	t.Setenv("WORKER_APP_ID", "1")
	open := `T=$(desktoken worker --repo o/r); GH_TOKEN=$(cat "$T") gh api repos/o/r --jq .state; echo status`
	closed := `T=$(desktoken worker --repo o/r) && GH_TOKEN=$(cat "$T") gh api repos/o/r --jq .state && echo status`
	exits := "T=$(desktoken worker --repo o/r) || exit 1\nexport GH_TOKEN=$(cat \"$T\")\ngh api repos/o/r --jq .state\necho status"
	ambientAllowed(t, wt, closed)
	ambientAllowed(t, wt, exits)
	clearingRefused(t, wt, open, "no token on disk: the mint could fail and gh would go on")

	req, err := deskkit.GitHubCredentialRequest("worker")
	if err != nil {
		t.Fatal(err)
	}
	token := filepath.Join(dir, "worker-token-42")
	writeAt(t, token, "fixture\n", 0o600)
	clearingRefused(t, wt, open, "no record of whose token it is")
	writeAt(t, credential.OwnerSidecarPath(token), req.AppName+"\no\n", 0o600)
	if !credential.SidecarMatches(token, req.AppName, "o") {
		t.Fatal("the fixture's owner record is not one desktoken reads")
	}
	ambientAllowed(t, wt, open)
	clearingRefused(t, wt, strings.ReplaceAll(open, "--repo o/r", "--repo other/r"), "a token for another account")
	clearingRefused(t, wt, strings.ReplaceAll(open, "desktoken worker", "desktoken reviewer"), "a role this window's loop may not take")
	t.Setenv("DESK_TOOLS_DISABLED", "1")
	clearingRefused(t, wt, open, "desktoken is switched off")
	t.Setenv("DESK_TOOLS_DISABLED", "")
	old := time.Now().Add(-credential.ReuseWindow)
	if err := os.Chtimes(token, old, old); err != nil {
		t.Fatal(err)
	}
	clearingRefused(t, wt, open, "the token on disk is due to be renewed")
}

func TestHookClearingDeadline(t *testing.T) {
	_, wt := clearingHome(t)
	for name, cmd := range map[string]string{
		"long note":     "cat > n.md <<'EOF'\n" + strings.Repeat("the token line, with (words) and 'quotes'\n", 5000) + "EOF",
		"many commands": strings.Repeat("grep -n token notes.md\n", 9000),
		"many values":   strings.Repeat("a=x\nb=$a$a\n", 3000) + "echo token",
		"nested":        strings.Repeat("if true; then ", 4000) + "echo token" + strings.Repeat("; fi", 4000),
		"substitutions": strings.Repeat("x=$(echo $(echo token)); ", 4000) + "echo ok",
		"long word":     "echo token " + strings.Repeat("a", 250000),
		"python":        "python3 - <<'EOF'\n" + strings.Repeat("print('token', open('a.md').read())\n", 5000) + "EOF",
		"too long":      "echo token " + strings.Repeat("a ", 1<<19),
	} {
		start := time.Now()
		if _, err := ambientRun(t, wt, "Bash", ambientBash(cmd)); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("%s: %d bytes took %v; the hook's own deadline tests allow 3s", name, len(cmd), d)
		}
	}
}

// TestHookRecordsBlocks runs the built hook: a block leaves a performance row that says
// refused under its rule's name and one ledger row, an allowed call leaves neither, and
// no trace holds any of the call.
func TestHookRecordsBlocks(t *testing.T) {
	bin := buildHook(t)
	home, wt := clearingHome(t)
	t.Setenv("ASSAY_TELEMETRY", "1")
	state := filepath.Join(home, ".config/assay")
	read := func(glob string) string {
		var out strings.Builder
		files, _ := filepath.Glob(filepath.Join(state, glob))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			out.Write(b)
		}
		return out.String()
	}
	call := func(cmd string) ([]byte, int) {
		in, _ := json.Marshal(map[string]any{"cwd": wt, "tool_name": "Bash", "tool_input": ambientBash(cmd)})
		out, stderr, code := hookBytes(t, bin, wt, os.Environ(), in)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		return out, code
	}
	if out, _ := call("grep -n token notes.md"); len(out) != 0 {
		t.Fatalf("an allowed call printed %s", out)
	}
	if a := read("audit.jsonl*"); a != "" {
		t.Fatalf("an allowed call wrote a ledger row: %s", a)
	}
	const marker = "marker-4417"
	out, _ := call("gh auth token --user " + marker)
	if !strings.Contains(string(out), `"permissionDecision":"deny"`) {
		t.Fatalf("not refused: %s", out)
	}
	audit, perf := read("audit.jsonl*"), read("perf/*.jsonl")
	if strings.Count(audit, "\n") != 1 {
		t.Fatalf("want one ledger row, got:\n%s", audit)
	}
	var row deskkit.Entry
	if err := json.Unmarshal([]byte(audit), &row); err != nil || row.Tool != "writeguard" || row.Verb != "block" || row.Result != deskkit.ResultRefused || row.Detail != "rule="+ruleForgeCredential {
		t.Errorf("ledger row %+v, err %v", row, err)
	}
	last := perf[strings.LastIndex(strings.TrimSpace(perf), "\n")+1:]
	if !strings.Contains(last, `"verb":"`+ruleForgeCredential+`"`) || !strings.Contains(last, `"result":"refused"`) {
		t.Errorf("performance row does not name the block: %s", last)
	}
	for _, s := range []string{audit, perf} {
		if strings.Contains(s, marker) || strings.Contains(s, "gh auth") {
			t.Errorf("a record holds text of the call: %s", s)
		}
	}
	// Blocks spend nobody's budget and open nobody's breaker.
	for i := 0; i < 25; i++ {
		call("gh auth token")
	}
	for _, tool := range []string{"writeguard", "deskpost", "deskpr", "deskevidence"} {
		if err := deskkit.AllowWriteAt(tool, "o/r", 1, time.Now().Add(time.Hour)); tool != "writeguard" && err != nil {
			t.Errorf("%s: blocks were counted against its writes: %v", tool, err)
		}
		if err := deskkit.AllowWriteAt(tool, "o/r", 1, time.Now()); tool != "writeguard" && err != nil {
			t.Errorf("%s: blocks were counted against its writes: %v", tool, err)
		}
	}
}

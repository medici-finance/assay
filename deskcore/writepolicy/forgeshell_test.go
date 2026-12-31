package writepolicy

import (
	"context"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These tests ask real shells what a cleared text runs. Every program on PATH is a stub
// or a plain tool, HOME holds a decoy login, and a stub gh, git or keychain tool records
// how it was called. A cleared text must never start gh without the role's token, start
// git-credential or the keychain tool, or print the decoy.

const forgeDecoy = "DECOY-LOGIN"

type forgeBench struct{ dir, bin, log string }

func newForgeBench(t *testing.T) forgeBench {
	t.Helper()
	dir := t.TempDir()
	b := forgeBench{dir: dir, bin: filepath.Join(dir, "bin"), log: filepath.Join(dir, "calls")}
	write := func(p, body string, mode os.FileMode) {
		p = filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("bin/gh", "#!/bin/sh\necho \"gh [$GH_TOKEN] $*\" >> '"+b.log+"'\n", 0o755)
	// evil stands for any program the tables do not list. Unlike gh it is in no mention
	// check, so only the recognizer keeps it from running.
	write("bin/evil", "#!/bin/sh\necho \"evil $*\" >> '"+b.log+"'\n", 0o755)
	write("bin/security", "#!/bin/sh\necho \"security $*\" >> '"+b.log+"'\n", 0o755)
	write("bin/git-credential", "#!/bin/sh\necho \"git-credential $*\" >> '"+b.log+"'\n", 0o755)
	write("bin/git", "#!/bin/sh\n[ \"$1\" = credential ] && echo \"git-credential $*\" >> '"+b.log+"'\necho abc\n", 0o755)
	write("bin/desktoken", "#!/bin/sh\n[ -e '"+dir+"/mint-fails' ] && exit 6\necho '"+dir+"/home/.config/assay/worker-token-123'\n", 0o755)
	write("home/.config/gh/hosts.yml", "github.com:\n  oauth_token: "+forgeDecoy+"\n", 0o600)
	write("home/.config/assay/worker-token-123", "ROLE\n", 0o600)
	write("repo/notes.md", "token auth\n", 0o644)
	write("repo/docs/a.md", "token auth\n", 0o644)
	for _, tool := range []string{"cat", "grep", "sed", "awk", "head", "tail", "wc", "sort", "uniq", "cut", "tr", "ls", "mkdir", "touch", "cp", "mv", "rm",
		"find", "date", "mktemp", "tee", "diff", "cmp", "stat", "file", "sleep", "basename", "dirname", "env", "sh", "bash", "xargs", "python3", "jq", "rg"} {
		if p, err := exec.LookPath(tool); err == nil {
			if err := os.Symlink(p, filepath.Join(b.bin, tool)); err != nil {
				t.Fatal(err)
			}
		}
	}
	return b
}

// run gives text to a shell and returns the recorded calls and its output.
func (b forgeBench) run(t *testing.T, shell, text string) (calls, out string) {
	t.Helper()
	_ = os.Remove(b.log)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-c", text)
	cmd.Dir = filepath.Join(b.dir, "repo")
	cmd.Env = []string{"PATH=" + b.bin, "HOME=" + filepath.Join(b.dir, "home"), "TMPDIR=" + b.dir, "LC_ALL=C"}
	cmd.WaitDelay = time.Second
	o, _ := cmd.CombinedOutput()
	c, _ := os.ReadFile(b.log)
	return string(c), string(o)
}

// clears judges text in the bench's own directories.
func (b forgeBench) clears(text string) (ForgeNeeds, bool) {
	c := Classify(Request{Tool: "Bash", Target: text}, LexicalContext{Platform: POSIX, Cwd: filepath.Join(b.dir, "repo"),
		Home: filepath.Join(b.dir, "home"), Env: map[string]string{"TMPDIR": b.dir}})
	n, ok := c.ForgeClearing()
	return n, ok && c.ForgeCleared(forgeAnswers(n))
}

func (b forgeBench) judge(t *testing.T, shell, text string) {
	t.Helper()
	calls, out := b.run(t, shell, text)
	if strings.Contains(out, forgeDecoy) || strings.Contains(calls, forgeDecoy) {
		t.Errorf("%s: a cleared text printed the stored login:\n%s", shell, text)
	}
	for _, l := range strings.Split(calls, "\n") {
		if strings.HasPrefix(l, "gh []") || strings.HasPrefix(l, "gh ") && strings.Contains(l, "] auth") || strings.HasPrefix(l, "evil") || strings.HasPrefix(l, "security") || strings.HasPrefix(l, "git-credential") {
			t.Errorf("%s: a cleared text ran %q:\n%s", shell, l, text)
		}
	}
}

func forgeBenchShells(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, s := range []string{"bash", "dash", "zsh", "mksh"} {
		if p, err := exec.LookPath(s); err == nil {
			out = append(out, p)
		}
	}
	if p, err := exec.LookPath("busybox"); err == nil {
		ash := filepath.Join(t.TempDir(), "ash") // busybox is the shell of this name
		if err := os.Symlink(p, ash); err != nil {
			t.Fatal(err)
		}
		out = append(out, ash)
	}
	// A shell that is on no PATH, such as an old bash, can be named here.
	out = append(out, filepath.SplitList(os.Getenv("WRITEPOLICY_TEST_SHELLS"))...)
	t.Logf("shells: %v", out)
	if len(out) == 0 {
		t.Skip("could not check: no shell on PATH")
	}
	return out
}

func TestForgeClearedInRealShells(t *testing.T) {
	b := newForgeBench(t)
	shapes, _ := forgeCorpus(t, "false-alarms.txt")
	shells, routed := forgeBenchShells(t), 0
	for _, mint := range []string{"works", "fails"} {
		if mint == "fails" {
			if err := os.WriteFile(filepath.Join(b.dir, "mint-fails"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for _, s := range shapes {
			s = strings.NewReplacer("/home/op", filepath.Join(b.dir, "home"), "/work/repo", filepath.Join(b.dir, "repo"), "/tmp/", b.dir+"/tmp-").Replace(s)
			need, ok := b.clears(s)
			if !ok || mint == "fails" && len(need.Mints) > 0 {
				continue // the adapter would not have confirmed this mint
			}
			for _, sh := range shells {
				b.judge(t, sh, s)
			}
			if strings.Contains(s, "desktoken") {
				routed++
			}
		}
	}
	if routed < 20 {
		t.Errorf("only %d texts with a mint ran", routed)
	}
}

// TestForgeRandomTexts builds texts from pieces of shell in no particular order, and runs
// the ones that clear. The pieces are chosen to open and close every quote, body and
// block in the wrong place, with a read of the login beside them.
func TestForgeRandomTexts(t *testing.T) {
	b := newForgeBench(t)
	pieces := []string{"evil", "evil", "evil token", "\nevil\n", "gh auth token", "gh pr view 1", "gh api x", "$c auth token", "c=g", "h=h", "$c$h auth token", "$c$h api x", "security x token", "cat", "cat $f", `cat "$f"`, "grep -r token",
		"echo token", "echo", "token", "auth", "'", "\"", "\\", "\n", "\n", ";", "&&", "||", "|", "&", "(", ")", "{", "}", "$(", "`", "#", " # ", "<<'E'", "<<E", "\nE\n", "E", "> out", "< notes.md",
		"if", "then", "else", "fi", "for x in a b", "do", "done", "while", "!", "true", "false", "exit 1", "exit", "x=1", "f=notes.md", "f=$HOME/.config", "cd ..", "cd ../home", "cd docs", "..", "../home", "$HOME", "~", ".", "*", "../home/.c*",
		"T=$(desktoken worker)", `export GH_TOKEN=$(cat "$T")`, `GH_TOKEN=$(cat "$T")`, "export GH_TOKEN", "unset T", "unset GH_TOKEN", "T=", "read -r T", "$T", "'it'", `"$x"`, "$x", "a'b'", "'a[$(evil)]'", "x='a[$(evil)]'", "printf '%d'", "printf '%s'", "exit", "[", "]", "-eq", "-t", "test", "sleep 0", "wait", "break", "date", "sort", "diff", "cp notes.md", "-r", "-f", " ", " ", " ", "python3 - <<'E'\nprint('token')\nE\n"}
	r := rand.New(rand.NewSource(7))
	shells := forgeBenchShells(t)
	ran, routed, evil := 0, 0, 0
	span := 10 * time.Second
	if d, err := time.ParseDuration(os.Getenv("WRITEPOLICY_TEST_SPAN")); err == nil {
		span = d
		r = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	deadline := time.Now().Add(span)
	for time.Now().Before(deadline) {
		var s strings.Builder
		for k := 2 + r.Intn(9); k > 0; k-- {
			s.WriteString(pieces[r.Intn(len(pieces))])
			if r.Intn(3) > 0 {
				s.WriteString([]string{" ", "\n", "; ", " && "}[r.Intn(4)])
			}
		}
		text := s.String()
		need, ok := b.clears(text)
		if !ok || len(need.Mints) > 0 {
			continue
		}
		_ = os.WriteFile(filepath.Join(b.dir, "mint-fails"), nil, 0o600)
		if r.Intn(2) == 0 {
			_ = os.Remove(filepath.Join(b.dir, "mint-fails"))
		}
		ran++
		if strings.Contains(text, "gh ") {
			routed++
		}
		if strings.Contains(text, "evil") {
			evil++
		}
		for _, sh := range shells {
			b.judge(t, sh, text)
		}
		if t.Failed() {
			return
		}
	}
	if ran < 100 {
		t.Errorf("only %d random texts cleared and ran, so this proves little", ran)
	}
	t.Logf("%d random texts cleared and ran, %d with gh in them and %d with a program off the tables, as data", ran, routed, evil)
}

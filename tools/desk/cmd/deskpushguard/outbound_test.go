package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// outbound_test.go — the hook half of the push path (desktools-v2/10): a push by ANY route
// meets the same outbound-write check deskpr's pre-push scan runs.

const obPGWithheld = "example-withheld-slug"

// newOutboundPushFixture clones a bare origin and commits one file on branch "mine" whose
// added line is line; it returns the clone and the pushed sha.
func newOutboundPushFixture(t *testing.T, line string) (dir, sha string) {
	t.Helper()
	remoteDir := t.TempDir()
	runGitT(t, remoteDir, "init", "--bare", "-b", "main")
	seed := t.TempDir()
	runGitT(t, seed, "init", "-b", "main")
	runGitT(t, seed, "config", "user.email", "seed@test")
	runGitT(t, seed, "config", "user.name", "seed")
	runGitT(t, seed, "remote", "add", "origin", remoteDir)
	commitEmpty(t, seed, "chore: initial commit on main")
	runGitT(t, seed, "push", "origin", "main")

	dir = t.TempDir()
	runGitT(t, dir, "clone", remoteDir, ".")
	runGitT(t, dir, "config", "user.email", "w@test")
	runGitT(t, dir, "config", "user.name", "w")
	runGitT(t, dir, "checkout", "-b", "mine")
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("intro\n"+line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitT(t, dir, "add", "notes.txt")
	runGitT(t, dir, "commit", "-m", "docs: add notes")
	return dir, runGitT(t, dir, "rev-parse", "HEAD")
}

func runOutboundPush(t *testing.T, dir, sha, target string) (int, string) {
	t.Helper()
	withFakeGH(t)
	t.Setenv("FAKEGH_STATE", "NONE")
	defer chdir(t, dir)()
	stdin := stdinString("refs/heads/mine " + sha + " refs/heads/mine 0000000000000000000000000000000000000000\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/" + target + ".git"}, stdin, &stderr)
	return rc, stderr.String()
}

func TestRun_OutboundRefusesPersonalDataOnAddedLine(t *testing.T) {
	addr := "someone.real" + "@" + "corp-mail.dev"
	dir, sha := newOutboundPushFixture(t, "ping "+addr+" for access")

	rc, out := runOutboundPush(t, dir, sha, "example-org/tracker")
	if rc != deskkit.ExitRefused || !strings.Contains(out, deskkit.RulePIIEmail) {
		t.Fatalf("rc=%d, want %d naming %s — personal data is refused on every target\n%s",
			rc, deskkit.ExitRefused, deskkit.RulePIIEmail, out)
	}
	if !strings.Contains(out, "notes.txt:2") {
		t.Errorf("refusal does not point at the added line (notes.txt:2):\n%s", out)
	}

	// The audited override takes a personal-data refusal through.
	t.Setenv(EnvScanOverride, "the address is a published support alias, not a person")
	rc, out = runOutboundPush(t, dir, sha, "example-org/tracker")
	if rc != deskkit.ExitOK || !strings.Contains(out, "scan-override RECORDED") {
		t.Fatalf("override: rc=%d, want 0 with a recorded override\n%s", rc, out)
	}
}

func TestRun_OutboundWithheldIdentifierPublicOnlyAndNotOverridable(t *testing.T) {
	t.Setenv(deskkit.EnvWithheldIdentifiers, obPGWithheld)
	dir, sha := newOutboundPushFixture(t, "mirrors the "+obPGWithheld+" stream")

	if rc, out := runOutboundPush(t, dir, sha, "example-org/tracker"); rc != deskkit.ExitOK {
		t.Fatalf("private target: rc=%d, want 0 — the public layers do not run there\n%s", rc, out)
	}
	rc, out := runOutboundPush(t, dir, sha, "example-org/example-k8s")
	if rc != deskkit.ExitRefused || !strings.Contains(out, deskkit.RuleWithheldIdentifier) {
		t.Fatalf("public target: rc=%d, want %d naming %s\n%s", rc, deskkit.ExitRefused, deskkit.RuleWithheldIdentifier, out)
	}
	t.Setenv(EnvScanOverride, "the operator believes this one is fine")
	if rc, out := runOutboundPush(t, dir, sha, "example-org/example-k8s"); rc != deskkit.ExitRefused {
		t.Fatalf("override took a withheld identifier through: rc=%d\n%s", rc, out)
	}
}

// outboundBesideFolder is newOutboundPushFixture on a main with the folders b, zz and zz/deep. With a filter the
// clone lacks folders or files of its main, and nothing in it is damaged: mine starts one commit after that main.
func outboundBesideFolder(t *testing.T, line, filter string) (dir, sha string) {
	t.Helper()
	at := t.TempDir()
	put := func(p, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(at, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(at, p), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		runGitT(t, at, "add", ".")
		runGitT(t, at, "commit", "-m", "docs: change "+filepath.Dir(p))
	}
	as := func() {
		runGitT(t, at, "config", "user.email", "w@test")
		runGitT(t, at, "config", "user.name", "w")
	}
	runGitT(t, at, "init", "-b", "main")
	runGitT(t, at, "config", "uploadpack.allowFilter", "true")
	as()
	put("b/1", "b\n")
	put("zz/1", "one\n")
	put("zz/deep/1", "deep\n")
	source := "file://" + at
	first := runGitT(t, at, "rev-parse", "HEAD")
	if filter != "" {
		put("zz/1", "two\n")
	}
	args := []string{"clone", "-q", "--no-local"}
	if filter != "" {
		args = append(args, "--filter="+filter)
	}
	at = t.TempDir()
	runGitT(t, at, append(args, source, ".")...)
	as()
	runGitT(t, at, "checkout", "-q", "-b", "mine")
	runGitT(t, at, "update-ref", "refs/remotes/origin/main", first)
	put("y/1", "y\n") // a folder that the push does change
	put("notes.txt", "intro\n"+line+"\n")
	return at, runGitT(t, at, "rev-parse", "HEAD")
}

// dropObject takes the object that rev names out of the checkout.
func dropObject(t *testing.T, dir, rev string) {
	t.Helper()
	id := runGitT(t, dir, "rev-parse", rev)
	packs, err := filepath.Glob(filepath.Join(dir, ".git", "objects", "pack", "*.pack"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range packs { // git unpacks only what it does not have
		aside := filepath.Join(t.TempDir(), "pack")
		if err := os.Rename(p, aside); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(aside)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("git", "unpack-objects", "-q")
		cmd.Dir, cmd.Stdin = dir, bytes.NewReader(raw)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	if err := os.Remove(filepath.Join(dir, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Fatal(err)
	}
}

// A push that cannot be read to the end is refused for what the readable part holds: a pushed line cannot be
// taken back. Without a finding it is could-not-check, never a pass.
func TestRun_OutboundChecksWhatCanBeRead(t *testing.T) {
	t.Setenv(deskkit.EnvWithheldIdentifiers, obPGWithheld)
	address, withheld := "ping someone.real"+"@"+"corp-mail.dev", "mirrors the "+obPGWithheld+" stream"
	for name, tc := range map[string]struct{ line, filter, gone string }{
		"address, intact":                       {address, "", ""},
		"address, a later folder missing":       {address, "", "HEAD:zz"},
		"address, an earlier folder missing":    {address, "", "HEAD:b"},
		"address, a pushed folder missing":      {address, "", "HEAD:y"},
		"address, clone with a filter":          {address, "tree:1", ""},
		"address, clone without older files":    {address, "blob:none", ""},
		"withheld name, intact":                 {withheld, "", ""},
		"withheld name, a later folder missing": {withheld, "", "HEAD:zz"},
		"withheld name, clone with a filter":    {withheld, "tree:1", ""},
		"nothing to find, intact":               {"plain", "", ""},
		"nothing to find, a folder missing":     {"plain", "", "HEAD:zz"},
		"nothing to find, clone with a filter":  {"plain", "tree:1", ""},
		"nothing to find, clone without files":  {"plain", "blob:none", ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir, sha := outboundBesideFolder(t, tc.line, tc.filter)
			if tc.gone != "" {
				dropObject(t, dir, tc.gone)
			}
			want := deskkit.ExitRefused
			if tc.line == "plain" {
				want = deskkit.ExitOK
			}
			rc, out := runOutboundPush(t, dir, sha, "example-org/example-k8s")
			if rc != want || want == deskkit.ExitRefused && !strings.Contains(out, "notes.txt:2") {
				t.Errorf("rc=%d, want %d\n%s", rc, want, out)
			}
			unread := tc.filter != "" || tc.gone == "HEAD:y" // a folder that is the same on both sides is not needed
			if said := strings.Contains(out, "outbound check: cannot "); said != unread {
				t.Errorf("says that it could not read everything: %v, want %v\n%s", said, unread, out)
			}
		})
	}
}

// gitFile is a file, a link or a submodule for commitFiles.
type gitFile struct{ mode, text string }

// commitFiles commits these files alone on parent. It writes the trees itself, because git add refuses some names.
func commitFiles(t *testing.T, dir, parent string, files map[string]gitFile) string {
	t.Helper()
	git := func(in string, args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Stdin = dir, strings.NewReader(in)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	var tree func(files map[string]gitFile) string
	tree = func(files map[string]gitFile) string {
		in, folders := "", map[string]map[string]gitFile{}
		for p, f := range files {
			if folder, rest, ok := strings.Cut(p, "/"); ok {
				if folders[folder] == nil {
					folders[folder] = map[string]gitFile{}
				}
				folders[folder][rest] = f
			} else if f.mode == "160000" {
				in += f.mode + " commit " + parent + "\t" + p + "\x00"
			} else {
				in += f.mode + " blob " + git(f.text, "hash-object", "-w", "--stdin") + "\t" + p + "\x00"
			}
		}
		for p, in2 := range folders {
			in += "040000 tree " + tree(in2) + "\t" + p + "\x00"
		}
		return git(in, "mktree", "-z", "--missing")
	}
	return git("", "commit-tree", tree(files), "-p", parent, "-m", "docs: change files")
}

// The check covers every path that a push brings and every file's added lines, whatever the kind of the change and
// whatever the name of the file.
func TestRun_OutboundChecksEveryPath(t *testing.T) {
	t.Setenv(deskkit.EnvWithheldIdentifiers, obPGWithheld)
	type files = map[string]gitFile
	const text, long = "100644", "one\ntwo\nthree\nfour\nfive\nsix\n"
	type kind struct {
		before, after func(name, line string) files // name holds the finding in the first group, line in the second
		inName, plain bool                          // plain: exit 0 with the finding too
	}
	cases := map[string]kind{
		"renamed":                    {func(_, _ string) files { return files{"a.txt": {text, long}} }, func(n, _ string) files { return files{n: {text, long}} }, true, false},
		"renamed into a folder":      {func(_, _ string) files { return files{"a.txt": {text, long}} }, func(n, _ string) files { return files{n + "/a.txt": {text, long}} }, true, false},
		"renamed and edited":         {func(_, _ string) files { return files{"a.txt": {text, long}} }, func(n, _ string) files { return files{n: {text, long + "seven\n"}} }, true, false},
		"renamed, other mode":        {func(_, _ string) files { return files{"a.txt": {text, long}} }, func(n, _ string) files { return files{n: {"100755", long}} }, true, false},
		"added":                      {nil, func(n, _ string) files { return files{n: {text, long}} }, true, false},
		"added empty":                {nil, func(n, _ string) files { return files{n: {text, ""}} }, true, false},
		"added binary":               {nil, func(n, _ string) files { return files{n: {text, "\x00\x01"}} }, true, false},
		"added link":                 {nil, func(n, _ string) files { return files{n: {"120000", "elsewhere"}} }, true, false},
		"added submodule":            {nil, func(n, _ string) files { return files{n: {"160000", ""}} }, true, false},
		"added, tab in the name":     {nil, func(n, _ string) files { return files{"x\t" + n: {text, ""}} }, true, false},
		"added, two-line name":       {nil, func(n, _ string) files { return files{"x\n" + n: {text, long}} }, true, false},
		"other mode":                 {func(n, _ string) files { return files{n: {text, long}} }, func(n, _ string) files { return files{n: {"100755", long}} }, true, false},
		"edited, name not pushed":    {func(n, _ string) files { return files{n: {text, long}} }, func(n, _ string) files { return files{n: {text, long + "seven\n"}} }, true, true},
		"deleted":                    {func(n, _ string) files { return files{n: {text, long}} }, func(_, _ string) files { return files{"b": {text, "b\n"}} }, true, true},
		"line in a former submodule": {func(_, _ string) files { return files{"s": {"160000", ""}} }, func(_, l string) files { return files{"s": {text, l + "\n"}} }, false, false},
		"line in a former link":      {func(_, _ string) files { return files{"s": {"120000", "elsewhere"}} }, func(_, l string) files { return files{"s": {text, l + "\n"}} }, false, false},
		"target of a link":           {nil, func(_, l string) files { return files{"s": {"120000", l}} }, false, false},
		"line in a renamed file":     {func(_, _ string) files { return files{"a.txt": {text, long}} }, func(_, l string) files { return files{"b.txt": {text, long + l + "\n"}} }, false, false},
	}
	two := func(_, _ string) files { return files{"a.txt": {text, long}, "b.txt": {text, long}} }
	cases["one of two, other mode"] = kind{two, func(n, _ string) files { return files{n: {"100755", long}} }, true, false}
	cases["one of two, in a folder"] = kind{two, func(n, _ string) files { return files{"f/" + n: {text, long}} }, true, false}
	utf16 := func(s string) string { return "\xff\xfe" + strings.Join(strings.Split(s, ""), "\x00") + "\x00" }
	filler := strings.Repeat("filler\n", 1200) // more than the 8000 bytes that tell whether a file is binary
	for name, was := range map[string]gitFile{"UTF-16": {text, utf16(long)}, "with a NUL": {text, long + "\x00"}, "binary, other mode": {"100755", "\x00\x01"}} {
		cases["line in a text, before "+name] = kind{func(_, _ string) files { return files{"a.txt": was} }, func(_, l string) files { return files{"a.txt": {text, long + l + "\n"}} }, false, false}
	}
	cases["line in a text, paired with a binary file"] = kind{func(_, _ string) files { return files{"a.bin": {text, long + long + "\x00\n"}} }, func(_, l string) files { return files{"a.txt": {text, long + long + l + "\n"}} }, false, false}
	cases["line in a text, NUL far behind"] = kind{func(_, _ string) files { return files{"a.txt": {text, filler}} }, func(_, l string) files { return files{"a.txt": {text, filler + l + "\n\x00\n"}} }, false, false}
	cases["line in a text, before NUL far behind"] = kind{func(_, _ string) files { return files{"a.txt": {text, filler + "\x00"}} }, func(_, l string) files { return files{"a.txt": {text, filler + l + "\n"}} }, false, false}
	cases["line in a file that is binary now"] = kind{func(_, _ string) files { return files{"a.txt": {text, long}} }, func(_, l string) files { return files{"a.txt": {text, long + "\x00" + l + "\n"}} }, false, true}
	for _, odd := range []string{"a b", "x\ty", "x\ny", "x\ry", "x\x01y", "x\x7fy", "x\xffy", "git~1", ".GIT", "..", `x\y`, `"x"`, "-", "ü", "x\u202ey", "x\n+++ ", "x\n@@ -1 +1 @@\n x", "x\ndiff --git a b", "d\te/f"} {
		cases["line in "+strconv.Quote(odd)] = kind{nil, func(_, l string) files { return files{odd: {text, "one\n" + l + "\n"}} }, false, false}
		cases["new line in "+strconv.Quote(odd)] = kind{func(_, _ string) files { return files{odd: {text, long}} }, func(_, l string) files { return files{odd: {text, long + l + "\n"}} }, false, false}
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			for _, finding := range []string{"someone.real" + "@" + "corp-mail.dev", obPGWithheld, "nothing"} {
				dir, _ := newOutboundPushFixture(t, "plain")
				main := runGitT(t, dir, "rev-parse", "refs/remotes/origin/main")
				if tc.before != nil {
					main = commitFiles(t, dir, main, tc.before(finding, "mirrors "+finding))
					runGitT(t, dir, "update-ref", "refs/remotes/origin/main", main)
				}
				rc, out := runOutboundPush(t, dir, commitFiles(t, dir, main, tc.after(finding, "mirrors "+finding)), "example-org/example-k8s")
				want := deskkit.ExitRefused
				if finding == "nothing" || tc.plain {
					want = deskkit.ExitOK
				}
				if rc != want || strings.Contains(out, "outbound check: cannot ") {
					t.Errorf("%s: rc=%d, want %d\n%s", finding, rc, want, out)
				}
				if tc.inName && want == deskkit.ExitRefused && !strings.Contains(out, " at path"+map[bool]string{true: " of a mode change"}[name == "other mode"]+":") {
					t.Errorf("the path is not what it refuses\n%s", out)
				}
				if strings.ContainsAny(out, "\t\r\x01\x7f\u202e") {
					t.Errorf("a name is printed raw: %q", out)
				}
			}
		})
	}
}

func TestRun_OutboundUnreadableBaseIsCouldNotCheck(t *testing.T) {
	dir, sha := newOutboundPushFixture(t, "plain text")
	runGitT(t, dir, "update-ref", "-d", "refs/remotes/origin/main")
	rc, out := runOutboundPush(t, dir, sha, "example-org/tracker")
	if rc != deskkit.ExitOK {
		t.Fatalf("rc=%d, want 0 (client-side fail-open)\n%s", rc, out)
	}
	if !strings.Contains(out, "COULD-NOT-CHECK") || !strings.Contains(out, "outbound-write check could not read") {
		t.Fatalf("an unreadable range was not announced as could-not-check:\n%s", out)
	}
}

// A pre-push refusal names the variable the hook reads, never the flag `git push` does not
// take — and a non-overridable one names neither.
//
// regression: #6059
func TestRun_OutboundHintNamesEnv(t *testing.T) {
	addr := "someone.real" + "@" + "corp-mail.dev"
	dir, sha := newOutboundPushFixture(t, "ping "+addr+" for access")
	rc, out := runOutboundPush(t, dir, sha, "example-org/tracker")
	if rc != deskkit.ExitRefused || !strings.Contains(out, "re-run the push with "+EnvScanOverride+"=") ||
		strings.Contains(out, deskkit.ScanOverrideFlag) {
		t.Fatalf("rc=%d: the refusal must name %s and never --%s\n%s", rc, EnvScanOverride, deskkit.ScanOverrideFlag, out)
	}

	t.Setenv(EnvScanOverride, "too short")
	rc, out = runOutboundPush(t, dir, sha, "example-org/tracker")
	if rc != deskkit.ExitRefused || !strings.Contains(out, "refused: "+EnvScanOverride+" reason is") ||
		strings.Contains(out, deskkit.ScanOverrideFlag) {
		t.Fatalf("rc=%d: a malformed reason must refuse naming %s only\n%s", rc, EnvScanOverride, out)
	}

	t.Setenv(EnvScanOverride, "")
	t.Setenv(deskkit.EnvWithheldIdentifiers, obPGWithheld)
	dir, sha = newOutboundPushFixture(t, "mirrors the "+obPGWithheld+" stream")
	rc, out = runOutboundPush(t, dir, sha, "example-org/example-k8s")
	if rc != deskkit.ExitRefused || !strings.Contains(out, deskkit.RuleWithheldIdentifier) {
		t.Fatalf("rc=%d, want a %s refusal\n%s", rc, deskkit.RuleWithheldIdentifier, out)
	}
	for _, ad := range []string{EnvScanOverride, deskkit.ScanOverrideFlag, "re-run"} {
		if strings.Contains(out, ad) {
			t.Fatalf("a non-overridable refusal advertises %q\n%s", ad, out)
		}
	}
}

// The hook reads every new commit of a push to a public target: a line that a later commit
// removes is refused there, and the refusal says that the later commit does not help.
//
// regression: #5186
func TestRun_OutboundReadsEveryCommitOnPublicTarget(t *testing.T) {
	t.Setenv(deskkit.EnvWithheldIdentifiers, obPGWithheld)
	dir, _ := newOutboundPushFixture(t, "mirrors the "+obPGWithheld+" stream")
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("intro\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitT(t, dir, "commit", "-a", "-m", "docs: shorten notes")
	sha := runGitT(t, dir, "rev-parse", "HEAD")
	rc, out := runOutboundPush(t, dir, sha, "example-org/example-k8s")
	if rc != deskkit.ExitRefused || !strings.Contains(out, "notes.txt:2") || !strings.Contains(out, "later commit is not enough") {
		t.Errorf("public target: rc=%d, want %d for notes.txt:2\n%s", rc, deskkit.ExitRefused, out)
	}
	if rc, out := runOutboundPush(t, dir, sha, "example-org/tracker"); rc != deskkit.ExitOK {
		t.Errorf("private target: rc=%d, want 0\n%s", rc, out)
	}
}

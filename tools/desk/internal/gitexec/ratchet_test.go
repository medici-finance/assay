package gitexec

// ratchet_test.go — the CI enforcement of scripts/count-git-exec.sh (the git-exec
// ratchet), of the go-git CVE floor and of the go-git update directories in
// .github/dependabot.yml. It lives in go test, not in a workflow step, so every
// build-test run of tools/desk enforces all three gates.

import (
	"archive/tar"
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// deskRoot is tools/desk, relative to this package directory.
const deskRoot = "../.."

// baseRef is the PR base the ratchet re-measures against. Spelled in full: a bare
// origin/main resolves to a stray local branch of that name where one exists.
const baseRef = "refs/remotes/origin/main"

var countLine = regexp.MustCompile(`git-exec sites: (\d+) \(direct spawns: (\d+), seam call sites: (\d+)\)`)

// needSh returns the sh the counter runs under. On Linux and macOS a missing sh fails:
// the gate must not read as green because its interpreter is absent. The Windows leg
// skips; the Linux legs of the same run enforce the gate.
func needSh(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("could-not-check: the POSIX counter is enforced on the Linux legs, not Windows")
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatalf("could-not-check: no sh on PATH to run the git-exec counter: %v", err)
	}
	return sh
}

// runCounter runs the counter script at script (cwd-independent: it cds to its own
// tools/desk) and returns its combined output and exit code.
func runCounter(t *testing.T, sh, script string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(sh, append([]string{script}, args...)...)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(out), ee.ExitCode()
	}
	t.Fatalf("could not run %s: %v", script, err)
	return "", -1
}

func parseCount(t *testing.T, out string) int {
	t.Helper()
	m := countLine.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("counter printed no count line: %q", out)
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// TestRatchetHoldsOnTree is the gate itself: the real counter on this tree, against the
// checked-in pin. Growth above the pin fails the build.
func TestRatchetHoldsOnTree(t *testing.T) {
	sh := needSh(t)
	out, code := runCounter(t, sh, filepath.Join(deskRoot, "scripts", "count-git-exec.sh"))
	if code != 0 {
		t.Fatalf("git-exec ratchet is red (exit %d):\n%s", code, out)
	}
	parseCount(t, out)
	t.Logf("%s", strings.TrimSpace(out))
}

// TestRatchetNotAboveBase re-measures the PR's base tree with THIS tree's counter, so
// base and head are counted by identical patterns, and fails if the head count exceeds
// the base count. A pin raised in the same change cannot admit a new site past it.
func TestRatchetNotAboveBase(t *testing.T) {
	sh := needSh(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skipf("could-not-check: no git binary to read the base tree: %v", err)
	}
	repoRoot, err := filepath.Abs(filepath.Join(deskRoot, "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	gitOutput := func(args ...string) (string, error) {
		cmd := exec.Command(git, append([]string{"-C", repoRoot}, args...)...)
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	if _, err := gitOutput("rev-parse", "--verify", "--quiet", baseRef+"^{commit}"); err != nil {
		t.Skipf("could-not-check: %s does not resolve here (shallow or detached checkout)", baseRef)
	}
	mb, err := gitOutput("merge-base", "HEAD", baseRef)
	if err != nil || mb == "" {
		t.Skipf("could-not-check: no merge base between HEAD and %s: %v", baseRef, err)
	}

	base := t.TempDir()
	baseDesk := filepath.Join(base, "tools", "desk")
	if err := os.MkdirAll(filepath.Join(baseDesk, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	extractGoFiles(t, git, repoRoot, mb, base, "tools/desk/cmd", "tools/desk/internal")
	script, err := os.ReadFile(filepath.Join(deskRoot, "scripts", "count-git-exec.sh"))
	if err != nil {
		t.Fatal(err)
	}
	baseScript := filepath.Join(baseDesk, "scripts", "count-git-exec.sh")
	if err := os.WriteFile(baseScript, script, 0o644); err != nil {
		t.Fatal(err)
	}

	baseOut, code := runCounter(t, sh, baseScript, "--count")
	if code != 0 {
		t.Fatalf("re-measuring the base tree failed (exit %d): %s", code, baseOut)
	}
	headOut, code := runCounter(t, sh, filepath.Join(deskRoot, "scripts", "count-git-exec.sh"), "--count")
	if code != 0 {
		t.Fatalf("measuring the head tree failed (exit %d): %s", code, headOut)
	}
	baseN, headN := parseCount(t, baseOut), parseCount(t, headOut)
	if headN > baseN {
		t.Fatalf("git-exec sites grew against the PR base %.12s: head %d > base %d (+%d)\nbase: %s\nhead: %s",
			mb, headN, baseN, headN-baseN, strings.TrimSpace(baseOut), strings.TrimSpace(headOut))
	}
	t.Logf("base %.12s: %d, head: %d", mb, baseN, headN)
}

// extractGoFiles writes the non-test-relevant .go files under paths at rev into dst,
// read from git archive's tar stream (no tar binary needed).
func extractGoFiles(t *testing.T, git, repoRoot, rev, dst string, paths ...string) {
	t.Helper()
	cmd := exec.Command(git, append([]string{"-C", repoRoot, "archive", "--format=tar", rev, "--"}, paths...)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(stdout)
	files := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("reading the base archive: %v", err)
		}
		if hdr.Typeflag != tar.TypeReg || !strings.HasSuffix(hdr.Name, ".go") {
			continue
		}
		clean := filepath.Clean(filepath.FromSlash(hdr.Name))
		if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
			t.Fatalf("unsafe path in the base archive: %q", hdr.Name)
		}
		p := filepath.Join(dst, clean)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(f, tr); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
		files++
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("git archive %.12s failed: %v: %s", rev, err, stderr.String())
	}
	if files == 0 {
		t.Fatalf("the base archive at %.12s held no .go files under %v", rev, paths)
	}
}

// fixture is a miniature tools/desk: the real counter script, a pin, and Go files.
type fixture struct {
	t      *testing.T
	sh     string
	root   string
	script string
}

func newFixture(t *testing.T, pin string) *fixture {
	t.Helper()
	sh := needSh(t)
	root := t.TempDir()
	body, err := os.ReadFile(filepath.Join(deskRoot, "scripts", "count-git-exec.sh"))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, sh: sh, root: root, script: filepath.Join(root, "scripts", "count-git-exec.sh")}
	f.write("scripts/count-git-exec.sh", string(body))
	if pin != "" {
		f.write("scripts/git-exec-pin.txt", pin)
	}
	// Two counted sites: one direct spawn, one seam call.
	f.write("cmd/tool/main.go", "package main\n\nimport \"os/exec\"\n\nfunc a() { _ = exec.Command(\"git\", \"status\") }\n")
	f.write("internal/lib/lib.go", "package lib\n\nfunc b() { runGit(\"status\") }\n")
	return f
}

func (f *fixture) write(rel, body string) {
	f.t.Helper()
	p := filepath.Join(f.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) run(args ...string) (int, string, int) {
	f.t.Helper()
	out, code := runCounter(f.t, f.sh, f.script, args...)
	n := -1
	if m := countLine.FindStringSubmatch(out); m != nil {
		n, _ = strconv.Atoi(m[1])
	}
	return n, out, code
}

func TestRatchetGreenAtPin(t *testing.T) {
	f := newFixture(t, "# pin\n2\n")
	if n, out, code := f.run(); n != 2 || code != 0 {
		t.Fatalf("at the pin: want count 2 exit 0, got %d exit %d: %s", n, code, out)
	}
}

// TestRatchetRedOnGrowth is the brief's mutation row: one new site above the pin is red.
// regression: F-git-exec-ratchet
func TestRatchetRedOnGrowth(t *testing.T) {
	for name, src := range map[string]string{
		"direct":  "package x\n\nimport \"os/exec\"\n\nfunc c() { _ = exec.Command(\"git\", \"log\") }\n",
		"context": "package x\n\nimport (\n\t\"context\"\n\t\"os/exec\"\n)\n\nfunc c(ctx context.Context) { _ = exec.CommandContext(ctx, \"git\", \"log\") }\n",
		"seam":    "package x\n\nfunc c() { gitOut(\"log\") }\n",
		// deskkit's verifier read seam: a caller of the exported wrapper, and
		// callers of the two helpers behind it, are each one site.
		"verifier seam exported": "package x\n\nimport \"example.invalid/deskkit\"\n\nfunc c(root string) { _, _ = deskkit.VerifierGitPath(root, \"x\") }\n",
		"verifier seam":          "package deskkit\n\nfunc c(root string) { _, _ = verifierGit(root, \"rev-parse\", \"HEAD\") }\n",
		"runner with a stdin":    "package main\n\nfunc c() { _, _, _ = runGitStdin(\".\", \"x\", \"rev-list\", \"--stdin\") }\n",
		"verifier seam bytes":    "package deskkit\n\nfunc c(root string) { _, _ = verifierGitBytes(root, \"ls-files\") }\n",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "2\n")
			f.write("cmd/deskboard/stray.go", src)
			n, out, code := f.run()
			if n != 3 || code != 1 || !strings.Contains(out, "FAIL: git-exec sites grew: 3 > pinned 2") {
				t.Fatalf("one site above the pin: want count 3 exit 1 FAIL, got %d exit %d: %s", n, code, out)
			}
		})
	}
}

// TestRatchetExemptsGitexecOnly: the exclusion was unanchored and never matched grep's
// relative paths, so the audited home's own spawn was counted.
// regression: F-gitexec-exempt-unanchored
func TestRatchetExemptsGitexecOnly(t *testing.T) {
	f := newFixture(t, "2\n")
	// The audited home: neither its spawn nor a seam-named call inside it is counted.
	f.write("internal/gitexec/gitexec.go", "package gitexec\n\nimport \"os/exec\"\n\nfunc r() { _ = exec.Command(\"git\", \"merge\"); execGit() }\n")
	if n, out, code := f.run(); n != 2 || code != 0 {
		t.Fatalf("internal/gitexec must be exempt: want count 2 exit 0, got %d exit %d: %s", n, code, out)
	}
	// Only the top-level home is exempt: a nested package of the same name is counted.
	f.write("cmd/other/internal/gitexec/x.go", "package gitexec\n\nimport \"os/exec\"\n\nfunc r() { _ = exec.Command(\"git\", \"log\") }\n")
	if n, out, code := f.run(); n != 3 || code != 1 {
		t.Fatalf("a nested gitexec package is not the audited home: want count 3 exit 1, got %d exit %d: %s", n, code, out)
	}
}

func TestRatchetSkipsTestFiles(t *testing.T) {
	f := newFixture(t, "2\n")
	f.write("cmd/tool/main_test.go", "package main\n\nimport \"os/exec\"\n\nfunc t2() { _ = exec.Command(\"git\", \"init\"); runGit() }\n")
	if n, out, code := f.run(); n != 2 || code != 0 {
		t.Fatalf("_test.go files are not counted: want count 2 exit 0, got %d exit %d: %s", n, code, out)
	}
}

// TestRatchetTestExclusionIsPathOnly: the *_test.go exclusion matches the PATH field of
// grep's path:line:content output only. A production line whose content carries the text
// `_test.go:` (here, a trailing comment) is still counted, in both the direct and the seam
// count.
// regression: F-test-exclusion-content-spoof
func TestRatchetTestExclusionIsPathOnly(t *testing.T) {
	f := newFixture(t, "4\n")
	f.write("cmd/tool/spoof.go", "package main\n\nimport \"os/exec\"\n\nfunc s() {\n\t_ = exec.Command(\"git\", \"status\") // see x_test.go: 12\n\trunGit() // see y_test.go: 3\n}\n")
	if n, out, code := f.run(); n != 4 || code != 0 {
		t.Fatalf("a non-test file whose content mentions _test.go: is counted: want count 4 exit 0, got %d exit %d: %s", n, code, out)
	}
}

func TestRatchetNoteBelowPin(t *testing.T) {
	f := newFixture(t, "5\r\n") // a CRLF pin still parses
	n, out, code := f.run()
	if n != 2 || code != 0 || !strings.Contains(out, "NOTE: git-exec sites fell below the pin: 2 < 5") {
		t.Fatalf("below the pin: want count 2 exit 0 with a NOTE, got %d exit %d: %s", n, code, out)
	}
}

// TestRatchetPinFailsClosed: a missing or garbled pin fails closed, never reads as a pass.
// regression: F-git-exec-ratchet
func TestRatchetPinFailsClosed(t *testing.T) {
	for name, pin := range map[string]string{
		"missing": "",
		"garbled": "2x\n",
		"empty":   "# only a comment\n",
		"two":     "2\n3\n",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, pin)
			if pin == "" {
				// newFixture wrote no pin file at all.
				if _, err := os.Stat(filepath.Join(f.root, "scripts", "git-exec-pin.txt")); !os.IsNotExist(err) {
					t.Fatalf("fixture unexpectedly has a pin file: %v", err)
				}
			}
			if _, out, code := f.run(); code != 2 || !strings.Contains(out, "could-not-check") {
				t.Fatalf("pin %q: want exit 2 could-not-check, got exit %d: %s", pin, code, out)
			}
		})
	}
}

func TestRatchetCountModeNeedsNoPin(t *testing.T) {
	f := newFixture(t, "")
	if n, out, code := f.run("--count"); n != 2 || code != 0 {
		t.Fatalf("--count: want count 2 exit 0 without a pin, got %d exit %d: %s", n, code, out)
	}
	if _, out, code := f.run("--bogus"); code != 2 {
		t.Fatalf("unknown argument: want exit 2, got %d: %s", code, out)
	}
}

// goGitFloor is the highest "fixed" version the Go vulnerability database lists for
// github.com/go-git/go-git/v5 (https://vuln.go.dev/index/modules.json), so a pin at or
// above it carries the fix for every advisory published there. As of 2026-11-02 the
// newest fixes are GO-2026-6213 (worktree operations may follow symlinks) and
// GO-2026-6214 (path traversal via crafted reference names), both fixed in v5.19.2.
// The advisories fixed between the previous floor (v5.17.1) and this one are
// GO-2026-5105 (credential leak via cross-host redirect, v5.18.0), GO-2026-5074
// (inconsistent interpretation of crafted objects, v5.19.0), GO-2026-5336 (crafted
// repositories may modify .git directories), GO-2026-5496 (SSH transport quote
// escaping) and GO-2026-5693 (malformed object data panics), the last three fixed in
// v5.19.1. Older ones (GO-2025-3367/3368, GO-2026-4473, GO-2026-4909/4910) are fixed by
// v5.17.1 or earlier. Dependabot moves the go.mod pin, never this constant: a new
// advisory raises the floor by hand, re-read from the same database index.
var goGitFloor = [3]int{5, 19, 2}

var goGitRequire = regexp.MustCompile(`^\s*(?:require\s+)?github\.com/go-git/go-git/v5\s+v(\d+)\.(\d+)\.(\d+)(\S*)`)

// goGitFloorHeld reads a go.mod body and reports the go-git/v5 version it requires and
// whether that version is at or above the floor. A replace of go-git, or no go-git
// requirement at all, is an error: the floor cannot be read from this file then.
func goGitFloorHeld(gomod string) (string, bool, error) {
	var found string
	held := false
	sc := bufio.NewScanner(strings.NewReader(gomod))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		trimmed := strings.TrimSpace(line)
		if strings.Contains(trimmed, "github.com/go-git/go-git/v5") && strings.Contains(trimmed, "=>") {
			return "", false, fmt.Errorf("go-git is replaced (%q); the pinned version is not what builds", trimmed)
		}
		m := goGitRequire.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if found != "" {
			return "", false, fmt.Errorf("go-git/v5 required twice")
		}
		var v [3]int
		for i := range v {
			v[i], _ = strconv.Atoi(m[i+1])
		}
		found = fmt.Sprintf("v%d.%d.%d%s", v[0], v[1], v[2], m[4])
		held = v[0] > goGitFloor[0] ||
			(v[0] == goGitFloor[0] && (v[1] > goGitFloor[1] || (v[1] == goGitFloor[1] && v[2] >= goGitFloor[2])))
		// Semver orders a prerelease below its release, so v5.19.2-rc1 (or a
		// pseudo-version based on it) does not carry the floor release's fixes. A
		// prerelease of a LATER release (v5.19.3-0.2026...) is still above v5.19.2.
		if v == goGitFloor && strings.HasPrefix(m[4], "-") {
			held = false
		}
	}
	if found == "" {
		return "", false, fmt.Errorf("no github.com/go-git/go-git/v5 requirement")
	}
	return found, held, nil
}

// treeRoot is the repository root, relative to this package directory.
const treeRoot = deskRoot + "/../.."

var goGitFamilyRequire = regexp.MustCompile(`(?m)^\s*(?:require\s+)?github\.com/go-git/\S+\s+v\S+`)

// goGitModules returns the directory, relative to root and slash-separated, of every
// module under root whose go.mod requires a github.com/go-git/* module. It skips what the
// go tool ignores (testdata, vendor, names starting "." or "_") and nested checkouts.
func goGitModules(t *testing.T, root string) []string {
	t.Helper()
	var dirs []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p == root {
				return nil
			}
			if name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if name != "go.mod" {
			return nil
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if !goGitFamilyRequire.Match(body) {
			return nil
		}
		rel, err := filepath.Rel(root, filepath.Dir(p))
		if err != nil {
			return err
		}
		dirs = append(dirs, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("could-not-check: walking %s: %v", root, err)
	}
	return dirs
}

// treeGoGitModules is goGitModules over this repository. gitcore and tools/desk are
// known to require go-git, so a discovery that misses either proves nothing.
func treeGoGitModules(t *testing.T) []string {
	t.Helper()
	dirs := goGitModules(t, treeRoot)
	for _, known := range []string{"gitcore", "tools/desk"} {
		if !slices.Contains(dirs, known) {
			t.Fatalf("could-not-check: module discovery missed %s; found %v", known, dirs)
		}
	}
	return dirs
}

// unlistedGoGit returns, as dependabot directories, each module that the go-git update
// entry of a dependabot config does not list. Entries are compared literally, so a glob
// reads as unlisted. A config with no gomod entry grouping go-git is an error.
func unlistedGoGit(config []byte, modules []string) ([]string, error) {
	var cfg struct {
		Updates []struct {
			Ecosystem   string   `yaml:"package-ecosystem"`
			Directory   string   `yaml:"directory"`
			Directories []string `yaml:"directories"`
			Groups      map[string]struct {
				Patterns []string `yaml:"patterns"`
			} `yaml:"groups"`
		} `yaml:"updates"`
	}
	if err := yaml.Unmarshal(config, &cfg); err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	grouped := false
	for _, u := range cfg.Updates {
		for _, g := range u.Groups {
			if u.Ecosystem != "gomod" || !slices.Contains(g.Patterns, "github.com/go-git/*") {
				continue
			}
			grouped = true
			listed[u.Directory] = true
			for _, d := range u.Directories {
				listed[d] = true
			}
		}
	}
	if !grouped {
		return nil, errors.New("no gomod update entry groups github.com/go-git/*")
	}
	var missing []string
	for _, m := range modules {
		if dir := path.Join("/", m); !listed[dir] {
			missing = append(missing, dir)
		}
	}
	return missing, nil
}

// TestGoGitModulesListed: every module that requires go-git is a directory of the
// dependabot go-git update, so one update moves them all.
// regression: #9592
func TestGoGitModulesListed(t *testing.T) {
	config, err := os.ReadFile(filepath.Join(treeRoot, ".github", "dependabot.yml"))
	if err != nil {
		t.Fatalf("could-not-check: %v", err)
	}
	missing, err := unlistedGoGit(config, treeGoGitModules(t))
	if err != nil {
		t.Fatalf(".github/dependabot.yml: %v", err)
	}
	if len(missing) > 0 {
		t.Fatalf(".github/dependabot.yml: the go-git update omits %v; add each under directories", missing)
	}
}

// TestGoGitUnlistedFlagged is the positive control: a planted module that requires go-git
// and is not listed must be reported.
// regression: #9592
func TestGoGitUnlistedFlagged(t *testing.T) {
	root := t.TempDir()
	for rel, body := range map[string]string{
		"listed/go.mod":            "module a\n\nrequire github.com/go-git/go-git/v5 v5.19.4\n",
		"planted/deep/go.mod":      "module b\n\nrequire (\n\tgithub.com/go-git/go-billy/v5 v5.9.2 // indirect\n)\n",
		"comment/go.mod":           "module c\n\n// github.com/go-git/go-git/v5 v5.19.4\n",
		"listed/testdata/x/go.mod": "module d\n\nrequire github.com/go-git/go-git/v5 v5.19.4\n",
		"nested/.git":              "gitdir: elsewhere\n",
		"nested/go.mod":            "module e\n\nrequire github.com/go-git/go-git/v5 v5.19.4\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	modules := goGitModules(t, root)
	if want := []string{"listed", "planted/deep"}; !slices.Equal(modules, want) {
		t.Fatalf("discovery = %v, want %v", modules, want)
	}
	const config = "updates:\n  - package-ecosystem: gomod\n    directories: [/listed]\n" +
		"    groups:\n      go-git:\n        patterns: [\"github.com/go-git/*\"]\n" +
		"  - package-ecosystem: gomod\n    directory: /planted/deep\n"
	missing, err := unlistedGoGit([]byte(config), modules)
	if want := []string{"/planted/deep"}; err != nil || !slices.Equal(missing, want) {
		t.Fatalf("missing = %v err %v; want %v (a listing outside the go-git group does not count)", missing, err, want)
	}
	if _, err := unlistedGoGit([]byte("updates: []\n"), modules); err == nil {
		t.Fatal("a config with no go-git group must be an error, not a pass")
	}
}

// TestGoGitCVEFloor asserts every module that requires go-git pins it at or above the CVE
// floor.
func TestGoGitCVEFloor(t *testing.T) {
	for _, dir := range treeGoGitModules(t) {
		mod := filepath.Join(treeRoot, filepath.FromSlash(dir), "go.mod")
		body, err := os.ReadFile(mod)
		if err != nil {
			t.Fatalf("could-not-check: %v", err)
		}
		if !strings.Contains(string(body), "github.com/go-git/go-git/") {
			continue // a go-git family library without go-git itself
		}
		v, held, err := goGitFloorHeld(string(body))
		if err != nil {
			t.Fatalf("%s: %v", mod, err)
		}
		if !held {
			t.Fatalf("%s: go-git %s is below the CVE floor v%d.%d.%d", mod, v, goGitFloor[0], goGitFloor[1], goGitFloor[2])
		}
		t.Logf("%s: go-git %s", mod, v)
	}
}

// TestGoGitFloorRefusesBelow: the floor check refuses a pin below v5.19.2 (including a
// prerelease or pseudo-version of v5.19.2 itself) and a replace.
// regression: F-go-git-cve-floor
func TestGoGitFloorRefusesBelow(t *testing.T) {
	cases := []struct {
		gomod   string
		held    bool
		wantErr bool
	}{
		{"require (\n\tgithub.com/go-git/go-git/v5 v5.12.0\n)\n", false, false},
		{"require (\n\tgithub.com/go-git/go-git/v5 v5.4.2 // indirect\n)\n", false, false},
		{"require github.com/go-git/go-git/v5 v5.13.0\n", false, false},
		{"require github.com/go-git/go-git/v5 v5.17.0\n", false, false},
		{"require github.com/go-git/go-git/v5 v5.17.1\n", false, false},
		{"require github.com/go-git/go-git/v5 v5.18.0\n", false, false},
		{"require github.com/go-git/go-git/v5 v5.19.0\n", false, false},
		{"require github.com/go-git/go-git/v5 v5.19.1\n", false, false},
		{"require github.com/go-git/go-git/v5 v5.19.2\n", true, false},
		{"require github.com/go-git/go-git/v5 v5.19.2-rc1\n", false, false},
		{"require github.com/go-git/go-git/v5 v5.19.2-0.20260801000000-abcdef123456\n", false, false},
		{"require github.com/go-git/go-git/v5 v5.19.3-0.20260901000000-abcdef123456\n", true, false},
		{"require github.com/go-git/go-git/v5 v5.20.0\n", true, false},
		{"require (\n\tgithub.com/go-git/go-git/v5 v5.19.3\n)\n", true, false},
		{"require (\n\tgithub.com/go-git/go-git/v5 v5.19.3\n)\nreplace github.com/go-git/go-git/v5 => ../fork\n", false, true},
		{"require (\n\tgithub.com/go-git/go-billy/v5 v5.9.2\n)\n", false, true},
	}
	for _, c := range cases {
		_, held, err := goGitFloorHeld(c.gomod)
		if (err != nil) != c.wantErr || held != c.held {
			t.Errorf("goGitFloorHeld(%q) = held %v err %v; want held %v err %v", c.gomod, held, err, c.held, c.wantErr)
		}
	}
}

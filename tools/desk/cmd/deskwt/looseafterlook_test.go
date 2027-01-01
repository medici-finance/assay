package main

// The loose-file check after the tracked-clean gate: it takes over what the gate saw, and must
// come to what it comes to without.

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// settle gives the tracked files of rt times well before the index's, as a worktree has a while
// after it was made.
func settle(t *testing.T, rt string) {
	t.Helper()
	then := time.Now().Add(-time.Hour)
	for p := range strings.SplitSeq(mustGit(t, rt, "ls-files", "-z"), "\x00") {
		if fi, err := os.Lstat(filepath.Join(rt, p)); p != "" && err == nil && fi.Mode().IsRegular() {
			if err := os.Chtimes(filepath.Join(rt, p), then, then); err != nil {
				t.Fatal(err)
			}
		}
	}
	mustGit(t, rt, "update-index", "-q", "--refresh")
}

func lookAt(t *testing.T, rt string) *judgedTree {
	t.Helper()
	repo, err := gitcore.Open(rt)
	if err != nil {
		t.Fatal(err)
	}
	look, err := repo.LookTracked()
	if err != nil {
		t.Fatal(err)
	}
	return &judgedTree{look, repo}
}

// sameAfterLook compares the check after a look with the check that takes the whole inventory. It
// returns the look.
func sameAfterLook(t *testing.T, work, rt string) gitcore.TrackedLook {
	t.Helper()
	seen := lookAt(t, rt)
	look := seen.look
	common := resolvePath(filepath.Join(work, ".git"))
	if got, want := looseHold(common, rt, seen), looseHold(common, rt, nil); look.Changed == "" && got != want {
		t.Fatalf("after %+v the hold is %q, without it %q", look, got, want)
	}
	return look
}

func TestLooseFilesAfterALookSayTheSame(t *testing.T) {
	strict := runtime.GOOS == "linux" || runtime.GOOS == "darwin"
	bare := func(t *testing.T, rt string) { mustGit(t, rt, "init", "-q", "--bare", "store.git") }
	var many []string
	for i := range looseNamesAsked + 5 {
		many = append(many, fmt.Sprintf("many%03d", i))
	}
	cases := slices.Clone(looseCases)
	for _, c := range []struct {
		name  string
		plant func(*testing.T, string)
		want  string
	}{
		{"repository beside tracked files", func(t *testing.T, rt string) { mustGit(t, filepath.Join(rt, "docs"), "init", "-q") }, "docs/.git"},
		{"link file beside tracked files", put("docs/.git"), "docs/.git"},
		{"repository deep in a directory git ignores", put("build/deep/er/.git"), "build/"},
		{"bare repository", bare, "store.git/"},
		{"more names than git is asked about one by one", put(many...), "many000"},
		{"names that could be patterns or options", put("*", ":(top)x", "-z", "[a]", "docs/?"), "*"},
		{"name that could be a pattern for another", put(":(top)x"), ":(top)x"},
		{"empty directory", func(t *testing.T, rt string) { _ = os.MkdirAll(filepath.Join(rt, "empty", "er"), 0o755) }, ""},
		{"repository in an empty directory", func(t *testing.T, rt string) {
			_ = os.MkdirAll(filepath.Join(rt, "empty", "er", ".git"), 0o755)
		}, "empty/er/.git"},
		{"another ignore file takes it back", all(put("build/kept"), func(t *testing.T, rt string) {
			writeFile(t, filepath.Join(rt, "docs", ".gitignore"), "*\n!*.log\n")
			put("docs/a.log", "docs/b")(t, rt)
		}), "docs/a.log"},
		{"own configuration names a filter", func(t *testing.T, rt string) {
			mustGit(t, rt, "config", "extensions.worktreeConfig", "true")
			mustGit(t, rt, "config", "--worktree", "filter.x.clean", "false")
		}, "filter.x.clean"},
		{"own configuration names a filter, and a note", func(t *testing.T, rt string) {
			mustGit(t, rt, "config", "extensions.worktreeConfig", "true")
			mustGit(t, rt, "config", "--worktree", "filter.x.clean", "false")
			put("notes.md")(t, rt)
		}, "filter.x.clean"},
		{"the user's ignore file is a directory", func(t *testing.T, rt string) {
			mustGit(t, rt, "config", "core.excludesFile", t.TempDir())
		}, "could-not-check"},
		{"the user's ignore file is a directory, and modules", all(put("node_modules/p/x.js"), func(t *testing.T, rt string) {
			mustGit(t, rt, "config", "core.excludesFile", t.TempDir())
		}), "could-not-check"},
		{"the repository's own ignore file is a directory", func(t *testing.T, rt string) {
			exclude := filepath.Join(mustGit(t, rt, "rev-parse", "--path-format=absolute", "--git-common-dir"), "info", "exclude")
			_ = os.Remove(exclude)
			if err := os.MkdirAll(exclude, 0o755); err != nil {
				t.Fatal(err)
			}
		}, "could-not-check"},
		{"staged at a marked path, and the index notes HEAD's trees", func(t *testing.T, rt string) {
			writeFile(t, filepath.Join(rt, "docs", "guide"), "edited\n")
			mustGit(t, rt, "add", "docs")
			mustGit(t, rt, "update-index", "--skip-worktree", "docs/guide")
			settle(t, rt)
			gittest.PlantStaleTreeNotes(t, rt)
		}, "docs/guide"},
		{"second name of a tracked file", func(t *testing.T, rt string) {
			_ = os.Link(filepath.Join(rt, "docs", "guide"), filepath.Join(rt, "docs", "GUIDE")) // where case counts
		}, ""},
	} {
		cases = append(cases, struct {
			name  string
			plant func(t *testing.T, rt string)
			want  string
		}(c))
	}
	exact := 0
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if runtime.GOOS == "windows" && strings.Contains(c.name, "could be") {
				t.Skip("no such names")
			}
			work := looseRepo(t)
			put("docs/guide", "docs/deep/er")(t, work)
			mustGit(t, work, "add", "docs")
			mustGit(t, work, "commit", "-q", "-m", "docs")
			rt := resolvePath(addWorktree(t, "after"))
			mustGit(t, rt, "reset", "-q", "--hard", "main")
			settle(t, rt)
			c.plant(t, rt)
			if sameAfterLook(t, work, rt).Exact {
				exact++
			}
			if got := holdOf(rt); (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
				t.Fatalf("hold = %q, want one naming %q", got, c.want)
			}
		})
	}
	if strict && exact < len(cases)*3/4 {
		t.Errorf("only %d of %d looks were exact", exact, len(cases))
	}
}

// Random files, folders, ignore rules and repositories beside the tracked ones.
func TestLooseFilesAfterALookRandom(t *testing.T) {
	work := looseRepo(t)
	put("docs/plan", "docs/deep/er", "src/a", "src/b/c")(t, work)
	mustGit(t, work, "add", "docs", "src")
	mustGit(t, work, "commit", "-q", "-m", "files")
	rt := resolvePath(addWorktree(t, "random"))
	mustGit(t, rt, "reset", "-q", "--hard", "main")
	settle(t, rt)
	names := []string{"docs", "src", "b", "deep", "build", "node_modules", "p", "__pycache__", "m.pyc", ".env", "x.log", "new", "DOCS", "plan"}
	holds, exact := map[string]bool{}, 0
	for seed := range 60 {
		r := rand.New(rand.NewPCG(uint64(seed), 4))
		for range 1 + r.IntN(5) {
			p := names[r.IntN(len(names))]
			for r.IntN(3) > 0 && strings.Count(p, "/") < 4 {
				p += "/" + names[r.IntN(len(names))]
			}
			full := filepath.Join(rt, filepath.FromSlash(p))
			_ = os.MkdirAll(filepath.Dir(full), 0o755)
			switch r.IntN(8) {
			case 0:
				_ = os.MkdirAll(full, 0o755)
			case 1:
				_ = os.MkdirAll(filepath.Join(full, ".git"), 0o755)
			case 2:
				_ = exec.Command("git", "init", "-q", full).Run()
			case 3:
				rules := []string{"*\n", "!*.log\n", "b/\n", "/new\n", "*\n!p/\n"}
				if _, err := os.Lstat(filepath.Join(full, ".gitignore")); err != nil && os.MkdirAll(full, 0o755) == nil {
					_ = os.WriteFile(filepath.Join(full, ".gitignore"), []byte(rules[r.IntN(len(rules))]), 0o644)
				}
			default:
				if _, err := os.Lstat(full); err != nil {
					_ = os.WriteFile(full, []byte("x\n"), 0o644)
				}
			}
		}
		if sameAfterLook(t, work, rt).Exact {
			exact++
		}
		holds[holdOf(rt)] = true
		mustGit(t, rt, "clean", "-q", "-ffdx")
	}
	t.Logf("%d exact looks, %d different answers", exact, len(holds))
	if len(holds) < 30 || (runtime.GOOS == "linux" || runtime.GOOS == "darwin") && exact < 50 {
		t.Error("the trees do not reach what this test is for")
	}
}

// What a dry run starts git for, by tree: nothing for one with a change, and one question for any
// other, about the files beside the tracked ones or about none. The check before a delete asks git
// about the whole tree.
func TestPruneAsksGitOnlyForWhatTheLookLeavesOpen(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("here no look is exact")
	}
	work := looseRepo(t)
	trees := map[string]string{}
	for _, name := range []string{"q-plain", "q-dirty", "q-modules", "q-note"} {
		trees[name] = resolvePath(addWorktree(t, name))
		settle(t, trees[name])
	}
	advanceMain(t, work, "past")
	writeFile(t, filepath.Join(trees["q-dirty"], "README.md"), "edited\n")
	put("node_modules/p/x.js")(t, trees["q-modules"])
	put("notes.md")(t, trees["q-note"])
	asked := map[string][]string{}
	orig := execCommand
	execCommand = func(name string, args ...string) *exec.Cmd {
		for _, verb := range []string{"status", "ls-files"} {
			if slices.Contains(args, verb) {
				asked[verb] = append(asked[verb], strings.Join(args, " "))
			}
		}
		return orig(name, args...)
	}
	t.Cleanup(func() { execCommand = orig })
	if rc, stderr := runCapErr(t, []string{"prune", "--dry-run"}); rc != deskkit.ExitOK || !strings.Contains(stderr, "would remove 2 ") || !strings.Contains(stderr, "notes.md") {
		t.Fatalf("rc=%d:\n%s", rc, stderr)
	}
	// The note is asked about by name, and as it is neither ignored nor tracked, the names of the
	// tracked files are needed once, to tell it from another spelling of one.
	slices.Sort(asked["status"])
	if len(asked["status"]) != 3 || len(asked["ls-files"]) != 1 || !strings.HasSuffix(asked["status"][0], " -- .git") ||
		!strings.HasSuffix(asked["status"][1], " -- node_modules") || !strings.HasSuffix(asked["status"][2], " -- notes.md") {
		t.Fatalf("a dry run asked git %q", asked)
	}
	clear(asked)
	if rc, stderr := runCapErr(t, []string{"prune"}); rc != deskkit.ExitOK || !strings.Contains(stderr, "pruned 2 ") && !strings.Contains(stderr, "removed 2 ") {
		t.Fatalf("rc=%d:\n%s", rc, stderr)
	}
	whole := 0
	for _, args := range asked["status"] {
		if !strings.Contains(args, " -- ") {
			whole++
		}
	}
	if whole != 2 {
		t.Fatalf("before 2 removals git was asked for a whole inventory %d times: %q", whole, asked)
	}
}

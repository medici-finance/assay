//go:build unix

package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitlabtest"
)

const laterBrief = "docs/streams/two/brief-02.md" // of somebody else, merged while the request waits

var release = regexp.MustCompile(`release v[\d.]+|the only one`)

func (w *upgradeWorld) of(file string) string {
	b, _ := os.ReadFile(file)
	return string(b)
}

// whole is all that an upgrade changes and the way back puts back.
func (w *upgradeWorld) whole() string {
	main := slices.DeleteFunc(strings.Split(w.sh(w.dir+"/origin.git", "git", "ls-tree", "-r", "main"), "\n"), func(l string) bool { return strings.HasSuffix(l, laterBrief) })
	out := strings.Join(main, "\n") + "\n" + w.read("config/roster.env") + w.read("cells/acme/cell.env") + strings.TrimSpace(w.read("plugin"))
	for _, dir := range []string{toolsDir, filepath.Join(w.dir, "old"), filepath.Join(w.dir, "more")} {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			at, _ := os.Readlink(filepath.Join(dir, e.Name()))
			out += "\n" + filepath.Join(dir, e.Name()) + " " + at + " " + release.FindString(w.of(filepath.Join(dir, e.Name())))
		}
	}
	return out
}

// manyTools is a world with the tools of root and two more folders with old programs on the PATH.
func manyTools(t *testing.T) *upgradeWorld {
	w := newUpgradeWorld(t, "gitlab")
	w.installed("v1.0.0")
	for _, dir := range []string{"old", "more"} {
		for _, name := range []string{"cellctl", "deskboot", "statusgen", "deskinstall"} {
			w.write(dir+"/"+name, w.read("opt/desk-tools/bin/"+name))
		}
	}
	t.Setenv("PATH", filepath.Join(w.dir, "old")+":"+filepath.Join(w.dir, "more")+":"+os.Getenv("PATH"))
	return w
}

// again keeps the world as it is now. What it gives back puts it there again, for the next test in it.
func (w *upgradeWorld) again() func(t *testing.T) {
	w.t.Helper()
	type kept struct {
		at, to string // where a link leads
		mode   fs.FileMode
		data   []byte
	}
	var files []kept
	top := realPath(w.dir)
	if err := filepath.WalkDir(top, func(p string, e fs.DirEntry, err error) error {
		if err != nil || p == top {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		f := kept{at: p, mode: info.Mode()}
		switch {
		case f.mode.IsRegular():
			f.data, err = os.ReadFile(p)
		case f.mode&fs.ModeSymlink != 0:
			f.to, err = os.Readlink(p)
		case !f.mode.IsDir():
			err = fmt.Errorf("%s is no file, folder or link", p)
		}
		files = append(files, f)
		return err
	}); err != nil {
		w.t.Fatal(err)
	}
	was, env, name, changes := *w, os.Environ(), named, map[int]gitlabtest.Change{}
	for n, c := range w.gl.Changes {
		changes[n] = *c
	}
	return func(t *testing.T) {
		t.Helper()
		entries, err := os.ReadDir(top)
		for _, e := range entries {
			err = errors.Join(err, os.RemoveAll(filepath.Join(top, e.Name())))
		}
		for _, f := range files {
			switch {
			case f.mode.IsDir():
				err = errors.Join(err, os.Mkdir(f.at, 0o755), os.Chmod(f.at, f.mode.Perm()))
			case f.to != "":
				err = errors.Join(err, os.Symlink(f.to, f.at))
			default:
				err = errors.Join(err, os.WriteFile(f.at, f.data, f.mode.Perm()))
			}
		}
		os.Clearenv()
		for _, kv := range env {
			k, v, _ := strings.Cut(kv, "=")
			err = errors.Join(err, os.Setenv(k, v))
		}
		if err != nil {
			t.Fatal(err)
		}
		*w, named = was, name
		w.t, w.fatal = t, t.Fatal
		clear(w.gl.Changes)
		for n, c := range changes {
			w.gl.Changes[n] = &c
		}
		t.Cleanup(func() {
			w.own()
			w.t, w.fatal = was.t, was.fatal
		})
	}
}

// beside runs a test in a process of its own, at the same time as the others that do so: the worlds of one
// process share its environment and its screen. There it is false, and the test goes on.
func beside(t *testing.T) bool {
	t.Helper()
	const mark = "CELLCTL_TEST_BESIDE"
	if os.Getenv(mark) == t.Name() {
		return false
	}
	t.Parallel()
	run := ""
	for _, part := range strings.Split(t.Name(), "/") {
		run += "/^" + regexp.QuoteMeta(part) + "$"
	}
	asked := flag.Lookup("test.run").Value.String()
	if parts := strings.Split(asked, "/"); !strings.Contains(asked, "|") && len(parts) > strings.Count(run, "/") {
		run += "/" + strings.Join(parts[strings.Count(run, "/"):], "/")
	}
	args := []string{"-test.v", "-test.count=1", "-test.run=" + run[1:], "-test.skip=" + flag.Lookup("test.skip").Value.String()}
	if end, ok := t.Deadline(); ok {
		args = append(args, "-test.timeout="+time.Until(end).String())
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, args...)
	cmd.Env = append(os.Environ(), mark+"="+t.Name())
	out, err := cmd.CombinedOutput()
	switch {
	case err == nil && strings.Contains(string(out), "--- SKIP: "+t.Name()+" ("):
		t.Skipf("%s", out)
	case err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()+" ("):
		t.Errorf("%v\n%s", err, out)
	}
	return true
}

// breaks runs the command and ends it at the nth moment before or after a change of the state file.
func (w *upgradeWorld) breaks(n int, answers string, back bool) (broken bool, err error) {
	defer func() {
		saving = func() {}
		if r := recover(); r != nil {
			if broken = r == "broken off"; !broken {
				panic(r)
			}
		}
	}()
	begun, branches := false, filepath.Join(w.dir, "origin.git/refs/heads/assay-upgrade-*")
	saving = func() {
		state := w.read("cells/acme/upgrade/state.json")
		if pushed, _ := filepath.Glob(branches); state != "" { // nothing packs the refs of a world
			for _, at := range pushed {
				if !strings.Contains(state, strings.TrimSpace(w.of(at))) {
					w.t.Errorf("a branch is pushed and not noted: %s\n%s", at, state)
				}
			}
		}
		left, _ := filepath.Glob(filepath.Join(w.dir, "cells/acme/upgrade/*"))
		if begun = begun || state != ""; begun && state == "" && slices.ContainsFunc(left, func(p string) bool { return filepath.Base(p) != "last.json" }) {
			w.t.Errorf("the state is gone before the rest: %q", left)
		}
		if n--; n == 0 {
			panic("broken off")
		}
	}
	return false, w.types(answers, back)
}

// ended: the upgrade left no request open, and nothing of its own but what the way back needs.
func (w *upgradeWorld) ended(back bool) {
	w.t.Helper()
	for n, c := range w.gl.Changes {
		if c.State == "opened" {
			w.t.Errorf("request %d is still open:\n%s", n, w.said)
		}
	}
	var left []string
	entries, _ := os.ReadDir(filepath.Join(w.dir, "cells/acme/upgrade"))
	for _, e := range entries {
		if e.Name() != "last.json" || back {
			left = append(left, e.Name())
		}
	}
	if len(left) > 0 {
		w.t.Errorf("left behind: %q", left)
	}
	if !exists(filepath.Join(w.dir, "running")) {
		w.t.Errorf("the desks do not run:\n%s", w.said)
	}
}

// Wherever the run is broken off, before or after it saves where it is, the same command goes on from
// there, and --back goes back from there.
func TestUpgradeBrokenOffAtEachSave(t *testing.T) {
	// The person may merge right then; the command says so and is typed again.
	until := func(t *testing.T, w *upgradeWorld, back bool) {
		t.Helper()
		for again := 0; ; again++ {
			err := w.types("y\n", back)
			if err == nil {
				return
			} else if again == 1 || !strings.Contains(err.Error(), "ype ") {
				t.Fatalf("%v\n%s", err, w.said)
			}
		}
	}
	for _, c := range []struct {
		name        string
		first, then bool // with --back
		moves       bool // main gets another brief while the request waits
	}{{"forward and on", false, false, false}, {"forward then back", false, true, false}, {"back and on", true, true, false}, {"back and on without --back", true, false, false},
		{"forward and on with a new main", false, false, true}, {"forward then back with a new main", false, true, true}} {
		t.Run(c.name, func(t *testing.T) {
			if beside(t) {
				return
			}
			w := manyTools(t)
			before := w.whole()
			if c.first {
				until(t, w, false)
			}
			after := w.whole()
			begin := w.again()
			for n, broken := 1, true; broken; n++ {
				if !t.Run(fmt.Sprint(n), func(t *testing.T) {
					begin(t)
					if c.moves {
						w.onRequest = func() {
							w.write("app/"+laterBrief, "text\n")
							w.commit("Another brief")
						}
					}
					var err error
					if broken, err = w.breaks(n, "y\n", c.first); !broken && err != nil {
						t.Fatalf("%v\n%s", err, w.said)
					}
					if !broken {
						if n < 9 {
							t.Errorf("only %d moments", n-1)
						}
						return
					}
					w.declines = c.then // nobody merges what is on its way back
					begun := exists(filepath.Join(w.dir, "cells/acme/upgrade/state.json"))
					ended := exists(filepath.Join(w.dir, "cells/acme/upgrade/last.json")) == !c.first && !begun
					if c.then && !begun && !exists(filepath.Join(w.dir, "cells/acme/upgrade/last.json")) { // it is back, or it never began
						if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), "no upgrade to take back") {
							t.Errorf("%v\n%s", err, w.said)
						}
					} else if c.first && !c.then && !begun { // forward is all there is then
						if ended == (w.whole() != before) {
							t.Errorf("the state is gone, and the cell is\n%s", w.whole())
						}
						return
					} else {
						said := w.said
						if until(t, w, c.then); ended { // it was all said before the end
							w.said += said
						}
					}
					if back := c.first || c.then; back && w.whole() != before {
						t.Errorf("not as before:\n%s\nbut\n%s", before, w.whole())
					} else if !back {
						if c := w.gl.Changes[2]; c != nil && c.State == "merged" { // the first was merged as it was before that brief
							delete(w.gl.Changes, 2)
						}
						if w.upgraded(); after == w.whole() {
							t.Error("nothing is new")
						}
						if c.moves && !strings.Contains(w.main("docs/streams/two/records/brief-02/import.jsonl"), "approval") {
							t.Error("the brief that came later has no records")
						}
					}
					w.ended(c.first || c.then)
				}) {
					return
				}
			}
		})
	}
}

// A program that cannot be moved ends the run in the middle of a folder. Mended, the same command goes on.
func TestUpgradeOldProgramsInParts(t *testing.T) {
	if beside(t) {
		return
	}
	for _, dir := range []string{"old", "more"} { // the first folder and the second
		for _, name := range []string{"cellctl", "deskboot", "statusgen"} { // its first program, the one that marks such a folder, and its last
			t.Run(dir+" "+name, func(t *testing.T) {
				w := manyTools(t)
				before := w.whole()
				stuck := func(p string, back bool) {
					t.Helper()
					if err := errors.Join(os.RemoveAll(filepath.Join(w.dir, p)), os.MkdirAll(filepath.Join(w.dir, p, "x"), 0o755)); err != nil {
						t.Fatal(err)
					}
					if err := w.types("y\n", back); err == nil {
						t.Fatalf("it did not stop:\n%s", w.said)
					}
					if err := os.RemoveAll(filepath.Join(w.dir, p)); err != nil {
						t.Fatal(err)
					}
				}
				if err := w.types("y\n", false); err != nil {
					t.Fatal(err, "\n", w.said)
				}
				w.upgraded()
				after := w.whole()
				stuck(dir+"/"+name, true)
				if err := w.types("", true); err != nil {
					t.Fatal(err, "\n", w.said)
				}
				if got := w.whole(); got != before {
					t.Errorf("not as before:\n%s\nbut\n%s", before, got)
				}
				w.ended(true)

				// Forwards the same: one program stands aside already and has no link yet.
				w.write("fail", "cellctl up")
				if err := w.types("y\n", false); err == nil {
					t.Fatal("it did not stop")
				}
				if err := os.Remove(filepath.Join(w.dir, dir, name)); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", strings.Replace(os.Getenv("PATH"), filepath.Join(w.dir, "more")+":", "", 1)) // typed in another window
				if err := w.types("", false); err != nil {
					t.Fatal(err, "\n", w.said)
				}
				if got := w.whole(); got != after {
					t.Errorf("not as after the first upgrade:\n%s\nbut\n%s", after, got)
				}
				w.ended(false)
			})
		}
	}
}

// The way back takes out what was merged, not what came to the branch after that.
func TestUpgradeKeepsWhatWasMerged(t *testing.T) {
	u := upgrade{}
	u.st.Pushed = []pushed{{Head: "h1", Main: "m1", Commit: "c1"}, {Head: "h2", Main: "m2", Commit: "c2"}}
	for _, head := range []string{"h1", "h2", "of somebody"} {
		u.keep(&deskkit.PullRequest{HeadSHA: head})
	}
	if want := [][2]string{{"m1", "c1"}, {"m2", "c2"}, {"m2", "c2"}}; !slices.Equal(u.st.Changes, want) {
		t.Errorf("%q", u.st.Changes)
	}
}

// What stands aside from an earlier upgrade stays: those programs may be nowhere else.
func TestUpgradeKeepsWhatStoodAsideBefore(t *testing.T) {
	w := manyTools(t)
	w.write("old/"+oldDir+"/cellctl", "the only one")
	before := w.whole()
	for _, back := range []bool{false, true} {
		if err := w.types("y\n", back); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		if got := w.read("old/" + oldDir + "/cellctl"); got != "the only one" {
			t.Errorf("it is now %q", got)
		}
		if exists(filepath.Join(w.dir, "old", oldDir+"2")) == back {
			t.Errorf("back=%t: the folder for this one is wrong", back)
		}
	}
	if got := w.whole(); got != before {
		t.Errorf("not as before:\n%s\nbut\n%s", before, got)
	}
}

func (f *personForge) CreateDraftChange(repo deskkit.ForgeRepo, in deskkit.DraftChangeInput) (*deskkit.PullRef, error) {
	ref, err := f.Forge.CreateDraftChange(repo, in)
	if f.w.silent == "create" {
		return nil, errNoAnswer
	}
	return ref, err
}

func (f *personForge) MarkReadyForReview(id string) error {
	if f.w.silent == "ready" {
		return errNoAnswer
	}
	return f.Forge.MarkReadyForReview(id)
}

func (f *personForge) OpenChangeForBranch(repo deskkit.ForgeRepo, branch string) (*deskkit.PullRequest, error) {
	if f.w.silent != "" && f.w.silent != "ready" && len(f.w.gl.Changes) > 0 {
		return nil, errNoAnswer
	}
	return f.Forge.OpenChangeForBranch(repo, branch)
}

var errNoAnswer = errors.New("no answer from the forge")

// A request that was opened is found again, also when the run never heard its number.
func TestUpgradeBackFindsTheRequest(t *testing.T) {
	if beside(t) {
		return
	}
	for name, plant := range map[string]string{"no number": "create", "not ready": "ready"} {
		for _, back := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s back %t", name, back), func(t *testing.T) {
				w := manyTools(t)
				before := w.whole()
				w.silent = plant
				if err := w.types("y\n", false); err == nil || !strings.Contains(err.Error(), "no answer") || len(w.gl.Changes) != 1 {
					t.Fatalf("%v, %d requests", err, len(w.gl.Changes))
				}
				if !back {
					w.silent = ""
					if err := w.types("", false); err != nil {
						t.Fatal(err, "\n", w.said)
					}
					w.upgraded()
					w.ended(false)
					return
				}
				w.silent = "all"
				if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), "Nothing was changed. Type the same command again.") || strings.Contains(w.said, "withdrawn") || !exists(filepath.Join(w.dir, "cells/acme/upgrade/state.json")) {
					t.Fatalf("%v\n%s", err, w.said)
				}
				w.silent = ""
				if err := w.types("y\n", true); err != nil || !strings.Contains(w.said, "Closed ") || !strings.Contains(w.said, "The upgrade is withdrawn.") {
					t.Fatalf("%v\n%s", err, w.said)
				}
				if got := w.whole(); got != before {
					t.Errorf("not as before:\n%s\nbut\n%s", before, got)
				}
				w.ended(true)
			})
		}
	}
}

// The wrappers of a cell are no old programs, whichever cell it is and however the PATH comes to them.
func TestUpgradeLeavesTheWrappersOfCells(t *testing.T) {
	if beside(t) {
		return
	}
	for name, at := range map[string]string{"this cell": "cells/acme/shim", "another cell": "cells/other/shim", "a cell elsewhere": "elsewhere/one/shim", "its gh": "cells/other/shim-gh"} {
		for _, link := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s link %t", name, link), func(t *testing.T) {
				w := manyTools(t)
				w.other()
				w.write("elsewhere/one/cell.env", "CELL_KIND=house\n")
				for _, p := range []string{"cellctl", "deskboot", "statusgen"} {
					w.write(at+"/"+p, strings.ReplaceAll(w.read("opt/desk-tools/bin/"+p), "#!/bin/sh\n", "#!/bin/sh\n# the wrapper\n"))
				}
				on := filepath.Join(w.dir, at)
				if link {
					if err := os.Symlink(on, filepath.Join(w.dir, "way")); err != nil {
						t.Fatal(err)
					}
					on = filepath.Join(w.dir, "way")
				}
				t.Setenv("PATH", on+":"+os.Getenv("PATH"))
				if name == "another cell" { // the setting names no tools, so the PATH does
					w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), "DESK_TOOLS_BIN=", "DESK_TOOLS_BIN="+w.dir+"/nowhere\nOTHER=", 1))
				}
				w.write("fail", "cellctl up") // it makes this cell's anew
				if err := w.types("y\n", false); err == nil {
					t.Fatal("it did not stop")
				} else if !strings.Contains(err.Error(), "planted") && !strings.Contains(err.Error(), "`cellctl upgrade`") {
					t.Fatal(err)
				}
				for _, p := range []string{"cellctl", "deskboot", "statusgen"} {
					if got := w.read(at + "/" + p); name != "this cell" && !strings.Contains(got, "# the wrapper\n") || isLink(filepath.Join(w.dir, at, p)) {
						t.Errorf("%s is now a link or\n%s", p, got)
					}
				}
				if exists(filepath.Join(w.dir, at, oldDir)) {
					t.Error("wrappers were set aside")
				}
				w.edit(func(st *upgradeState) {
					if len(st.Moved) != 2 || strings.HasPrefix(st.Old, filepath.Join(w.dir, "cells")) || strings.Contains(st.Old, "way") {
						t.Errorf("moved %q, old %q", st.Moved, st.Old)
					}
				})
			})
		}
	}
}

// The setting and the PATH may name root's tools by another way than /opt.
func TestUpgradeKnowsRootsToolsBehindALink(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.installed("v1.0.0")
	on := realPath(toolsDir)
	if on == toolsDir {
		t.Fatal("no link leads there")
	}
	w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), "DESK_TOOLS_BIN=", "DESK_TOOLS_BIN="+on+"\nOTHER=", 1))
	t.Setenv("PATH", on+":"+os.Getenv("PATH"))
	before := w.whole()
	for _, back := range []bool{false, true} {
		if err := w.types("y\n", back); err != nil {
			t.Fatal(err, "\n", w.said)
		}
		if strings.Contains(w.said, "another cell") {
			t.Errorf("said:\n%s", w.said)
		}
		if isLink(filepath.Join(toolsDir, "cellctl")) || exists(filepath.Join(toolsDir, oldDir)) {
			t.Errorf("back=%t: root's own tools were set aside", back)
		}
	}
	if got := w.whole(); got != before {
		t.Errorf("not as before:\n%s\nbut\n%s", before, got)
	}
}

// A project's own plugin sync writes into the Claude folder of a cell with other desks too.
func TestUpgradeNamesTheFolderOfTheSync(t *testing.T) {
	for _, syncs := range []bool{false, true} {
		w := newUpgradeWorld(t, "gitlab")
		w.write("cells/acme/cell.env", w.read("cells/acme/cell.env")+"CELL_HARNESS=codex\n")
		if syncs {
			w.write("app/tools/plugin-sync.sh", "exit 0\n")
			w.commit("The sync")
		}
		_ = w.types("n\n", false)
		list, _, asked := strings.Cut(strings.ReplaceAll(w.said, realPath(w.dir), w.dir), "Go on?")
		if !asked || strings.Contains(list, "\n  "+w.dir+"/.claude\n") != syncs {
			t.Errorf("sync %t:\n%s", syncs, w.said)
		}
	}
}

// What another cell calls its own stays, and the project's plugin sync is told of this cell alone where it
// would write into another one's checkouts. All that is written to is on the screen before the question.
func TestUpgradeLeavesOtherCells(t *testing.T) {
	if beside(t) {
		return
	}
	for at, harness := range map[string]string{"cells/other": "claude", "cells/more": "codex", "far/cells/other": "claude", "far/cells/more": "codex"} {
		t.Run(at, func(t *testing.T) {
			w := manyTools(t)
			w.args = []string{"acme"}
			w.write(at+"/cell.env", "CELL_KIND=house\nCELL_HARNESS="+harness+"\nDESK_TOOLS_BIN="+w.dir+"/old\n")
			w.write("app/tools/plugin-sync.sh", "exit 0\n")
			w.commit("The sync")
			theirs := w.of(filepath.Join(w.dir, "old/cellctl"))
			w.write("fail", "deskinstall --pinned")
			if err := w.types("y\n", false); err == nil {
				t.Fatal("it did not stop")
			}
			root := filepath.Join(w.dir, "cells")
			if harness == "codex" {
				root = filepath.Join(root, "acme/upgrade/cells")
				if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 || w.of(filepath.Join(root, "acme/cell.env")) != w.read("cells/acme/cell.env") {
					t.Errorf("the sync finds %v, %v", entries, err)
				}
			}
			if !strings.Contains(w.read("log"), " --cells-root "+root+" ") {
				t.Errorf("not %s in\n%s", root, w.read("log"))
			}
			list, _, _ := strings.Cut(strings.ReplaceAll(w.said, realPath(w.dir), w.dir), "Go on?")
			for _, dir := range []string{"opt/desk-tools, as root", "cells/acme", "app", "config", ".cache/assay", "more", ".claude"} {
				if !strings.Contains(list, "\n  "+filepath.Join(w.dir, dir)+"\n") && !strings.Contains(list, "\n  "+filepath.Join(w.dir, dir)+", ") {
					t.Errorf("%s is not in the list:\n%s", dir, list)
				}
			}
			if strings.Contains(list, w.dir+"/old") || strings.Contains(list, w.dir+"/"+at) {
				t.Errorf("a folder of the other cell is in the list:\n%s", list)
			}
			if err := w.types("", false); err != nil {
				t.Fatal(err, "\n", w.said)
			}
			if w.of(filepath.Join(w.dir, "old/cellctl")) != theirs || exists(filepath.Join(w.dir, "old", oldDir)) || !isLink(filepath.Join(w.dir, "more/cellctl")) {
				t.Error("the wrong folder has links now")
			}
			if !strings.Contains(w.said, "Your shell finds the cellctl in "+w.dir+"/old first.") {
				t.Errorf("said:\n%s", w.said)
			}
			w.ended(false)
		})
	}
}

// A launch makes the wrappers as files. Links in their place go, and what they lead to stays as it is.
func TestShimsReplaceLinks(t *testing.T) {
	dir, tools, theirs := t.TempDir(), t.TempDir(), t.TempDir()
	c := &Cell{Name: "acme", Kind: "house", Dir: dir, Home: filepath.Join(dir, "home"), Env: envWith(map[string]string{"DESK_TOOLS_BIN": tools})}
	program := func(p string) {
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte("#!/bin/sh\necho a program\n"), 0o755)); err != nil {
			t.Fatal(err)
		}
	}
	links := map[string]string{"shim/cellctl": filepath.Join(tools, "cellctl"), "shim/deskboot": filepath.Join(theirs, "gone"), "shim-gh/gh": filepath.Join(theirs, "gh")}
	for _, p := range []string{filepath.Join(tools, "cellctl"), filepath.Join(tools, "deskboot"), filepath.Join(tools, "statusgen"), filepath.Join(theirs, "gh")} {
		program(p)
	}
	for link, to := range links {
		if err := errors.Join(os.MkdirAll(filepath.Dir(filepath.Join(dir, link)), 0o755), os.Symlink(to, filepath.Join(dir, link))); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		c.genShims()
		for _, p := range []string{"shim/cellctl", "shim/deskboot", "shim/statusgen", "shim-gh/gh"} {
			fi, err := os.Lstat(filepath.Join(dir, p))
			body, _ := os.ReadFile(filepath.Join(dir, p))
			if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o755 || !strings.Contains(string(body), "acme") {
				t.Errorf("%s: %v %v\n%s", p, fi, err, body)
			}
		}
	}
	for _, p := range []string{filepath.Join(tools, "cellctl"), filepath.Join(theirs, "gh")} {
		if b, _ := os.ReadFile(p); string(b) != "#!/bin/sh\necho a program\n" {
			t.Errorf("%s was written over:\n%s", p, b)
		}
	}
	if exists(filepath.Join(theirs, "gone")) {
		t.Error("something was written where a link led to nothing")
	}
}

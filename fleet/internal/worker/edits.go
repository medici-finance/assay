package worker

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// edits is what a change does to the files.
type edits struct {
	changed   []string // with those that are gone, and both names of one that moved
	added     []string
	leavesOut string // it takes packages out of what "./..." means to go, or nobody can say; "" when it does not
}

func (w *worker) edits(ctx context.Context, from, to string) (e edits, err error) {
	out, err := w.git(ctx, nil, "diff", "--name-status", "--no-renames", "-z", from, to)
	if err != nil {
		return e, err
	}
	// Kind and name by turns, each ended by a zero: without -z git writes some names in quotes, and nobody would find that file.
	f := strings.Split(out, "\x00")
	for i := 0; i+1 < len(f); i += 2 {
		if len(f[i]) != 1 {
			return e, fmt.Errorf("git diff: %q is no kind of change", tail(f[i], 100))
		}
		e.changed = append(e.changed, f[i+1])
		if f[i] == "A" {
			e.added = append(e.added, f[i+1])
		}
	}
	if slices.ContainsFunc(e.changed, func(p string) bool { return path.Base(p) == "go.mod" || path.Base(p) == "go.work" }) {
		e.leavesOut, err = w.leftOut(ctx, from, to, e.changed)
	}
	return e, err
}

// leftOut: what "./..." means to go decides which tests a check runs, and a line in go.mod or a new go.mod changes that. So go is asked,
// before the change and with it, in every directory that had a go.mod or go.work and for which one that the change touches counts. No
// module is loaded for it, so it needs no network. Where go gives no answer, the owner is told.
func (w *worker) leftOut(ctx context.Context, from, to string, changed []string) (string, error) {
	if err := w.gitAll(ctx, []string{"checkout", "-q", "--detach", from}); err != nil {
		return "", err
	}
	out, err := w.rawGit(ctx, nil, "ls-files", "-z", "--", ":(glob)**/go.mod", ":(glob)**/go.work")
	if err != nil {
		return "", err
	}
	var asked []string
	for _, p := range strings.Split(out, "\x00") {
		if d := path.Dir(p); p != "" && !slices.Contains(asked, d) && slices.ContainsFunc(changed, func(c string) bool { return counts(c, d) }) {
			asked = append(asked, d)
		}
	}
	was, mute, err := w.packages(ctx, asked)
	if err != nil {
		return "", err
	}
	if err := w.gitAll(ctx, []string{"checkout", "-q", "--detach", to}); err != nil {
		return "", err
	}
	is, muteNow, err := w.packages(ctx, asked)
	if err != nil {
		return "", err
	}
	var gone, unknown []string
	for _, d := range asked {
		lost := slices.DeleteFunc(was[d], func(p string) bool {
			files, _ := filepath.Glob(filepath.Join(w.repo, p, "*.go"))
			return slices.Contains(is[d], p) || len(files) == 0
		})
		switch {
		case slices.Contains(mute, d) && w.hasGo(d), slices.Contains(muteNow, d) && len(lost) > 0:
			if d == "." {
				d = "the top directory"
			}
			unknown = append(unknown, d)
		default:
			gone = append(gone, lost...)
		}
	}
	slices.Sort(gone)
	var why []string
	if gone = slices.Compact(gone); len(gone) > 0 {
		why = append(why, "The change takes packages out of what the checks test with \"./...\": "+short(gone, 4)+".")
	}
	if len(unknown) > 0 {
		why = append(why, "The change touches go.mod or go.work, and go does not say which packages \"./...\" means in "+short(unknown, 4)+", so nobody knows whether the checks still test all of them.")
	}
	return strings.Join(why, " "), nil
}

// counts: the go.mod or go.work at p has a part in what "./..." means in dir. A go.mod cuts its directory out of the module above it, and a
// go.work holds for everything below it.
func counts(p, dir string) bool {
	in := func(d, top string) bool { return top == "." || d == top || strings.HasPrefix(d, top+"/") }
	switch path.Base(p) {
	case "go.mod":
		return in(path.Dir(p), dir)
	case "go.work":
		return in(path.Dir(p), dir) || in(dir, path.Dir(p))
	}
	return false
}

// packages gives the directories that "./..." means in each of dirs, and those of dirs where go cannot say it. One that is no longer there
// has none.
func (w *worker) packages(ctx context.Context, dirs []string) (all map[string][]string, mute []string, err error) {
	all = map[string][]string{}
	end := time.Now().Add(time.Minute)
	// The files stay as they are: with -mod=mod go could edit a go.mod, and it refuses that where there is a go.work.
	env := append(w.childEnv(), "GOFLAGS=-mod=readonly", "GOPROXY=off")
	for _, d := range dirs {
		full := filepath.Join(w.repo, d)
		if st, err := os.Stat(full); err != nil || !st.IsDir() {
			continue
		}
		res, err := w.procs.run(ctx, command{dir: full, env: env, timeout: max(time.Until(end), time.Millisecond), apart: true,
			argv: []string{"go", "list", "-e", "-find", "-f", "{{.Dir}}", "./..."}})
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if err != nil || res.exit != 0 || res.timedOut || !res.complete {
			mute = append(mute, d)
			continue
		}
		for _, p := range strings.Split(string(res.stdout), "\n") {
			if p = strings.TrimSpace(p); p != "" { // empty where dir is in no module at all
				p, _ = filepath.Rel(w.repo, p)
				all[d] = append(all[d], p)
			}
		}
	}
	return all, mute, nil
}

// hasGo: there is Go in dir or below it.
func (w *worker) hasGo(dir string) (found bool) {
	_ = filepath.WalkDir(filepath.Join(w.repo, dir), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && path.Ext(p) == ".go" {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

package worker

import (
	"context"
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
	leavesOut string // it takes packages out of what "./..." means to go; "" when it does not
}

func (w *worker) edits(ctx context.Context, from, to string) (e edits, err error) {
	out, err := w.git(ctx, nil, "-c", "core.quotePath=false", "diff", "--name-status", "--no-renames", from, to)
	if err != nil {
		return e, err
	}
	for _, l := range strings.Split(out, "\n") {
		kind, p, ok := strings.Cut(l, "\t")
		if !ok {
			continue
		}
		e.changed = append(e.changed, p)
		if kind == "A" {
			e.added = append(e.added, p)
		}
	}
	if slices.ContainsFunc(e.changed, func(p string) bool { return path.Base(p) == "go.mod" || path.Base(p) == "go.work" }) {
		e.leavesOut, err = w.leftOut(ctx, from, to)
	}
	return e, err
}

// leftOut: what "./..." means to go decides which tests a check runs, and a line in go.mod or a new go.mod changes that. So go is asked,
// before the change and with it. What it cannot say is not held against the change: then the checks could not use it either.
func (w *worker) leftOut(ctx context.Context, from, to string) (string, error) {
	list := func(commit string) (dirs []string, err error) {
		if err := w.gitAll(ctx, []string{"checkout", "-q", "--detach", commit}); err != nil {
			return nil, err
		}
		env := append(w.childEnv(), "GOFLAGS=-mod=mod", "GOPROXY=off")
		res, err := w.procs.run(ctx, command{dir: w.repo, env: env, timeout: time.Minute, apart: true, argv: []string{"go", "list", "-e", "-f", "{{.Dir}}", "./..."}})
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil || res.exit != 0 {
			return nil, nil
		}
		for _, d := range strings.Fields(string(res.stdout)) {
			d, _ = filepath.Rel(w.repo, d)
			dirs = append(dirs, d)
		}
		return dirs, nil
	}
	was, err := list(from)
	if err != nil {
		return "", err
	}
	is, err := list(to)
	if err != nil || len(is) == 0 {
		return "", err
	}
	out := slices.DeleteFunc(was, func(d string) bool {
		files, _ := filepath.Glob(filepath.Join(w.repo, d, "*.go"))
		return slices.Contains(is, d) || len(files) == 0
	})
	if len(out) == 0 {
		return "", nil
	}
	return "The change takes packages out of what the checks test with \"./...\": " + short(out, 4) + ".", nil
}

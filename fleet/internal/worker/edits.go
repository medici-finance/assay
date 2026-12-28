package worker

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"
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
	var why []string
	for _, p := range e.changed {
		if path.Base(p) != "go.mod" {
			continue
		}
		text := func(commit string) string { s, _ := w.git(ctx, nil, "show", commit+":"+p); return s } // "" where it is not there
		is := text(to)
		if slices.Contains(e.added, p) { // a module inside another: ./... of the outer one stops before it
			if was, err := w.git(ctx, nil, "ls-tree", "-r", "--name-only", from, "--", ":(literal)"+path.Dir(p)+"/"); err != nil {
				return e, err
			} else if path.Dir(p) != "." && goFile.MatchString(was) {
				why = append(why, p+" is new and makes "+path.Dir(p)+" a module of its own")
			}
			continue
		}
		was := ignored(text(from))
		for _, d := range ignored(is) {
			if !slices.Contains(was, d) {
				why = append(why, p+" now has \"ignore "+d+"\"")
			}
		}
	}
	if len(why) > 0 {
		e.leavesOut = "The change takes packages out of what the checks test with \"./...\": " + strings.Join(why[:min(len(why), 4)], ", ") + "."
	}
	return e, nil
}

var (
	goFile  = regexp.MustCompile(`(?m)\.go$`)
	comment = regexp.MustCompile(`//.*`)
)

// ignored are the directories that a go.mod names in its ignore lines.
func ignored(mod string) (dirs []string) {
	block := false
	for line := range strings.Lines(mod) {
		f := strings.Fields(comment.ReplaceAllString(line, ""))
		switch {
		case len(f) == 0:
		case f[0] == ")":
			block = false
		case block:
			dirs = append(dirs, f[0])
		case f[0] == "ignore" && len(f) > 1 && f[1] == "(":
			block = true
		case f[0] == "ignore" && len(f) > 1:
			dirs = append(dirs, f[1])
		}
	}
	return dirs
}

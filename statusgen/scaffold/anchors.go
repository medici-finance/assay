package scaffold

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// anchors are the scripts a GitLab job file carries inside itself, so a file written by an
// earlier release keeps running that release's copy until somebody refreshes it.
var anchors = []string{"statusgen-pushcred", "statusgen-boardadd"}

const refreshCommand = "statusgen migrate gitlab-anchors --root ."

// span is the lines of a top-level YAML key and everything indented under it.
func span(lines []string, name string) (from, to int) {
	from = slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "."+name+":") })
	if from < 0 {
		return -1, -1
	}
	to = from + 1
	for i, l := range lines[to:] {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if !strings.HasPrefix(l, " ") {
			break
		}
		to = from + i + 2
	}
	return from, to
}

func split(body string) []string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			lines[i] = ""
		}
	}
	return lines
}

// current is this release's copy of an anchor.
func current(name string) []string {
	lines := split(expand(text(ci["gitlab"][1])))
	from, to := span(lines, name)
	return lines[from:to]
}

func staleAnchors(body string) (out []string) {
	lines := split(body)
	for _, name := range anchors {
		if from, to := span(lines, name); from >= 0 && !slices.Equal(lines[from:to], current(name)) {
			out = append(out, "."+name)
		}
	}
	return out
}

// Stale says what is out of date in a repository's GitLab job file, for lint.
func Stale(body, version string) (out []string) {
	for _, name := range staleAnchors(body) {
		out = append(out, fmt.Sprintf("%s: the embedded %s anchor differs from this statusgen's (%s) copy, so the pipeline runs the board-push script the file holds, not this release's. Refresh it with `%s` and commit the file.", gitlabFile, name, version, refreshCommand))
	}
	lines := split(body)
	has := func(name string) bool { from, _ := span(lines, name); return from >= 0 }
	if slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "statusgen-regen:") }) && !slices.ContainsFunc(anchors, has) {
		out = append(out, gitlabFile+": its statusgen-regen job pushes the board with a script of its own, which no refresh reaches. Move the file aside, run `statusgen init --forge gitlab`, re-apply your own edits, and commit it.")
	}
	return out
}

func (n Init) stale() {
	body, err := os.ReadFile(filepath.Join(n.Root, gitlabFile))
	if err != nil {
		say(n.Out, "  note     %s: could not read it to compare its embedded anchors: %v\n", gitlabFile, err)
		return
	}
	for _, name := range staleAnchors(string(body)) {
		say(n.Out, "  STALE    %s: its embedded %s anchor differs from this statusgen's (%s) copy.\n"+
			"           init never overwrites the file, so the pipeline runs the script the file\n"+
			"           holds, not this release's, and its board-push fixes do not reach it.\n"+
			"           Refresh it with `%s`.\n", gitlabFile, name, n.Version, refreshCommand)
	}
}

// Refused is Refresh's answer when it would not touch the file.
const Refused = 5

// Refresh brings the anchors of a GitLab job file up to this release and leaves the rest of the
// file alone.
func Refresh(root string, dry bool, out, errs io.Writer) int {
	mode, verb := "apply", "refreshed"
	if dry {
		mode, verb = "dry-run", "WOULD refresh"
	}
	say(out, "statusgen migrate gitlab-anchors (%s) — root %s\n", mode, root)
	p := filepath.Join(root, gitlabFile)
	fi, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		say(out, "  no .gitlab-ci.yml — nothing to refresh\n")
		return 0
	}
	if err == nil && !fi.Mode().IsRegular() {
		err = fmt.Errorf("refusing %s: it is not a regular file, and gitlab-anchors reads and writes only a regular file", p)
	}
	var raw []byte
	if err == nil {
		raw, err = os.ReadFile(p)
	}
	if err != nil {
		say(errs, "statusgen migrate: %v\n", err)
		return Refused
	}
	lines, changed := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n"), false
	for _, name := range anchors {
		from, to := span(lines, name)
		switch {
		case from < 0:
			say(out, "  .%s: not in the file — left alone\n", name)
		case slices.Equal(split(strings.Join(lines[from:to], "\n")), current(name)):
			say(out, "  .%s: current\n", name)
		default:
			say(out, "  .%s: %s (lines %d-%d)\n", name, verb, from+1, to)
			lines, changed = slices.Replace(lines, from, to, current(name)...), true
		}
	}
	if !changed {
		say(out, "  nothing to change\n")
	}
	if !changed || dry {
		return 0
	}
	body := strings.Join(lines, "\n")
	if strings.Contains(string(raw), "\r\n") {
		body = strings.ReplaceAll(body, "\n", "\r\n")
	}
	if err := os.WriteFile(p, []byte(body), fi.Mode().Perm()); err != nil {
		say(errs, "statusgen migrate: %v\n", err)
		return Refused
	}
	say(out, "  wrote .gitlab-ci.yml — commit it so the pipeline runs the refreshed anchors\n")
	return 0
}

package board

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var (
	//go:embed scripts/pushcred.sh
	pushcredScript string
	//go:embed scripts/boardadd.sh
	boardaddScript string

	// anchors are the scripts a GitLab pipeline file holds a copy of, each under a YAML anchor.
	anchors = []struct{ name, script string }{{"statusgen-pushcred", pushcredScript}, {"statusgen-boardadd", boardaddScript}}
)

const (
	pipelineFile  = ".gitlab-ci.yml"
	refreshAnchor = "statusgen migrate gitlab-anchors --root ."
	regenJob      = "statusgen-regen:"
)

// anchorText is the block a pipeline file should hold.
func anchorText(name, script string) string {
	return "." + name + ": &" + name + "\n  - |\n" + strings.TrimSuffix(indented(script, "    "), "\n")
}

// indented sets a script in a YAML literal block, its blank lines left empty.
func indented(script, by string) string {
	lines := strings.Split(strings.TrimRight(script, "\n"), "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			lines[i] = by + line
		}
	}
	return blockText(lines) + "\n"
}

// blockText joins lines, taking a line of spaces for an empty one.
func blockText(lines []string) string {
	out := slices.Clone(lines)
	for i, l := range out {
		if strings.TrimSpace(l) == "" {
			out[i] = ""
		}
	}
	return strings.Join(out, "\n")
}

// anchorSpan finds a top-level block: its head and the indented lines after it, less blank ones at the end.
func anchorSpan(lines []string, name string) (start, end int, ok bool) {
	start = slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "."+name+":") })
	if start < 0 {
		return 0, 0, false
	}
	end = start + 1
	for i := end; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		if !strings.HasPrefix(lines[i], " ") {
			break
		}
		end = i + 1
	}
	return start, end, true
}

// staleAnchors names the copies that differ from this build's; held is whether there is any copy at all.
func staleAnchors(lines []string) (stale []string, held bool) {
	for _, a := range anchors {
		start, end, ok := anchorSpan(lines, a.name)
		if held = held || ok; ok && blockText(lines[start:end]) != anchorText(a.name, a.script) {
			stale = append(stale, "."+a.name)
		}
	}
	return stale, held
}

func gitlabAnchors(v *View) (r report) {
	raw, err := v.read(v.path(pipelineFile))
	if err != nil {
		return r
	}
	lines := strings.Split(normalizeLF(raw), "\n")
	stale, held := staleAnchors(lines)
	for _, name := range stale {
		r.note(".gitlab-ci.yml: the embedded %s anchor differs from this statusgen's (%s) copy, so the pipeline runs the board-push script the file holds, not this release's (a pin bump does not refresh it; #5004). Refresh it with `%s` and commit the file.", name, Version, refreshAnchor)
	}
	if !held && slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, regenJob) }) {
		r.note(".gitlab-ci.yml: it carries the %s job but neither the .statusgen-pushcred nor the .statusgen-boardadd anchor, so it was scaffolded before the anchors existed and its board push is inline in the job; `%s` has nothing to refresh there and later board-push fixes do not reach it (#5004). Move it aside, run `statusgen init --forge gitlab` to write a current one, re-apply your own edits, and commit the file.", strings.TrimSuffix(regenJob, ":"), refreshAnchor)
	}
	return r
}

// migrateAnchors replaces each stale copy in the pipeline file and nothing else.
func migrateAnchors(root string, dryRun bool, stdout, stderr io.Writer) int {
	fmt.Fprintf(stdout, "statusgen migrate gitlab-anchors (%s) — root %s\n", applyOrDry(dryRun), root)
	path := filepath.Join(root, pipelineFile)
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		fmt.Fprintln(stdout, "  no .gitlab-ci.yml — nothing to refresh")
		return 0
	}
	failed := func(err error) int {
		fmt.Fprintf(stderr, "statusgen migrate: %v\n", err)
		return migrateRefused
	}
	// Neither read nor written through a link, which could lead out of the tree.
	if _, err := regularFile(path); err != nil {
		return failed(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return failed(err)
	}
	crlf := strings.Contains(string(raw), "\r\n")
	lines := strings.Split(normalizeLF(raw), "\n")
	changed := false
	for _, a := range anchors {
		start, end, ok := anchorSpan(lines, a.name)
		want := anchorText(a.name, a.script)
		switch {
		case !ok:
			fmt.Fprintf(stdout, "  .%s: not in the file — left alone\n", a.name)
			continue
		case blockText(lines[start:end]) == want:
			fmt.Fprintf(stdout, "  .%s: current\n", a.name)
			continue
		}
		verb := "refreshed"
		if dryRun {
			verb = "WOULD refresh"
		}
		fmt.Fprintf(stdout, "  .%s: %s (lines %d-%d)\n", a.name, verb, start+1, end)
		lines = slices.Concat(lines[:start], strings.Split(want, "\n"), lines[end:])
		changed = true
	}
	if !changed {
		fmt.Fprintln(stdout, "  nothing to change")
	}
	if !changed || dryRun {
		return 0
	}
	text := strings.Join(lines, "\n")
	if crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	info, err := regularFile(path)
	if err != nil {
		return failed(err)
	}
	if err := os.WriteFile(path, []byte(text), info.Mode().Perm()); err != nil {
		return failed(err)
	}
	fmt.Fprintln(stdout, "  wrote .gitlab-ci.yml — commit it so the pipeline runs the refreshed anchors")
	return 0
}

func regularFile(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil || info.Mode().IsRegular() {
		return info, err
	}
	kind := "a special file"
	if info.Mode()&os.ModeSymlink != 0 {
		kind = "a symbolic link"
	} else if info.IsDir() {
		kind = "a directory"
	}
	return nil, fmt.Errorf("refusing %s: it is not a regular file (%s), and gitlab-anchors reads and writes only a regular file", path, kind)
}

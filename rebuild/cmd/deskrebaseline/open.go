package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func (b brief) slashed() string { return filepath.ToSlash(b.rel) }

// openChange commits the one changed line on its own branch and hands it to deskpr.
func openChange(root string, b brief, r row, f facts, verdict, reason string) (int, error) {
	if err := onCleanBase(root, b.path); err != nil {
		return 0, err
	}
	command, expect, changed := newRow(root, r, f, verdict)
	if !changed {
		return 0, kit.Refusedf("%s classified safe but no concrete row edit could be computed — refusing rather than committing a no-op", verdict)
	}
	content, before, after, ok := replaceRow(b.content, r, command, expect)
	if !ok {
		return 0, kit.Refusedf("could not locate row %d's line to rewrite in %s", r.number, b.path)
	}
	if _, ok := inRepo(root, "checkout", "-b", b.branch(r)); !ok {
		return 0, kit.Refusedf("could not create branch %s (does it already exist?)", b.branch(r))
	}
	if err := os.WriteFile(b.path, []byte(content), 0o644); err != nil {
		return 0, kit.Unverifiable("could not write re-baselined brief", err)
	}
	if _, ok := inRepo(root, "add", "--", b.rel); !ok {
		return 0, kit.Unverifiable("could not stage "+b.rel, nil)
	}
	stream, number := b.id()
	message := fmt.Sprintf("chore(verify): re-baseline %s/%s row %d (%s)", stream, number, r.number, verdict)
	if _, ok := inRepo(root, "commit", "-m", message, "--", b.rel); !ok {
		return 0, kit.Unverifiable("commit failed", nil)
	}
	body, err := os.CreateTemp("", "rebaseline-body.*.md")
	if err != nil {
		return 0, kit.Unverifiable("could not mint PR body file: "+err.Error(), nil)
	}
	defer os.Remove(body.Name())
	_, err = body.WriteString(changeBody(b, r, f, verdict, reason, before, after))
	if err = errors.Join(err, body.Close()); err != nil {
		return 0, kit.Unverifiable(err.Error(), nil)
	}
	title := fmt.Sprintf("re-baseline %s/%s Verify row %d (%s)", stream, number, r.number, verdict)
	cmd := exec.Command("deskpr", "create", "--title", title, "--body-file", body.Name(), "--base", "main")
	cmd.Dir, cmd.Stdout, cmd.Stderr = root, os.Stdout, os.Stderr
	err = cmd.Run()
	if ended := (*exec.ExitError)(nil); err != nil && !errors.As(err, &ended) {
		return 0, kit.Unverifiable(fmt.Sprintf("deskpr create could not run: %v (is it on PATH?)", err), nil)
	}
	return kit.ExitStatusOf(err), nil
}

// onCleanBase looks again, after the row ran, that nothing but the one line can reach the branch.
func onCleanBase(root, path string) error {
	at, err := canonical(root)
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("cannot resolve --root %s: %v — refusing to write", root, err), nil)
	}
	file, err := canonical(path)
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("cannot resolve brief path %s: %v — refusing to write", path, err), nil)
	}
	if rel, err := filepath.Rel(at, file); err != nil || rel == "." || !filepath.IsLocal(rel) {
		return kit.Refusedf("brief %s resolves outside --root %s — --open writes only inside the checkout it was pointed at; "+
			"refusing (re-run with --root set to the brief's own checkout)", file, at)
	}
	head, okHead := inRepo(root, "rev-parse", "--verify", "HEAD")
	base, okBase := inRepo(root, "rev-parse", "--verify", baseRef)
	if !okHead || !okBase || head == "" || base == "" {
		return kit.Unverifiable(fmt.Sprintf("cannot resolve HEAD and %s in %s — the re-baseline base is unverifiable; refusing", baseRef, at), nil)
	}
	if head != base {
		return kit.Refusedf("HEAD %s is not the fetched base %s (%s) — the one-row branch would carry other commits; "+
			"refusing (fetch, then check out %s detached, and re-run)", head, baseRef, base, baseRef)
	}
	status, ok := inRepo(root, "status", "--porcelain", "--untracked-files=normal")
	if !ok {
		return kit.Unverifiable("cannot read git status in "+at+" — refusing", nil)
	}
	if status != "" {
		return kit.Refusedf("%s has staged, modified or untracked files — they would ride along in the one-row commit; refusing (clean the checkout and re-run)", at)
	}
	return nil
}

func newRow(root string, r row, f facts, verdict string) (command, expect string, changed bool) {
	command, expect = r.command, r.expect
	switch verdict {
	case safeRename:
		command, expect = f.renamed(command), f.renamed(expect)
	case safeIdiom:
		command, _ = f.idiom.rewrite(command)
	case safeCount:
		// The count goes into a commit, so the row must give it a second time.
		ran, exit, output := runRow(root, r.command)
		if !ran || largerCount(r, exit, output) != f.count {
			return "", "", false
		}
		expect = recount(expect, f.count)
	}
	return command, expect, command != r.command || expect != r.expect
}

func replaceRow(content string, r row, command, expect string) (updated, before, after string, ok bool) {
	lines := strings.Split(content, "\n")
	start, end, ok := briefdoc.SectionBounds(lines, "Verify", true)
	if !ok {
		return "", "", "", false
	}
	escape := func(s string) string { return strings.ReplaceAll(s, "|", `\|`) }
	for i := start; i < end; i++ {
		if !inTable(lines[i]) || strings.TrimSpace(cellsOf(lines[i])[0]) != strconv.Itoa(r.number) {
			continue
		}
		line := lines[i]
		if command != r.command {
			line = strings.Replace(line, escape(r.command), escape(command), 1)
		}
		if expect != "" && expect != r.expect {
			line = strings.Replace(line, r.expect, expect, 1)
		}
		before, after = strings.TrimSpace(lines[i]), strings.TrimSpace(line)
		changed := line != lines[i]
		lines[i] = line
		return strings.Join(lines, "\n"), before, after, changed
	}
	return "", "", "", false
}

var authoredRe = regexp.MustCompile(`(?m)^authored:\s*"?([0-9]{4}-[0-9]{2}-[0-9]{2})`)

func changeBody(b brief, r row, f facts, verdict, reason, before, after string) string {
	stream, number := b.id()
	authored := "unknown"
	if m := authoredRe.FindStringSubmatch(b.content); m != nil {
		authored = m[1]
	}
	var s strings.Builder
	fmt.Fprintf(&s, "One-row re-baseline of a provably-intact-but-stale Verify row.\n\n")
	fmt.Fprintf(&s, "- Brief: %s/%s, Verify row %d\n- Original Evidence date: %s\n- Classification: `%s` — %s\n\n", stream, number, r.number, authored, verdict, reason)
	fmt.Fprintf(&s, "## Row change\n\nOld:\n\n    %s\n\nNew:\n\n    %s\n\n## Intactness evidence\n\n", before, after)
	if f.path != "" && f.movedTo != "" {
		fmt.Fprintf(&s, "- Pinned path `%s` moved by a single rename hop to `%s` (git rename detection).\n", f.path, f.movedTo)
	}
	if verdict == safeIdiom {
		fmt.Fprintf(&s, "- Row pins tool idiom `%s`, retired by ruling %s; the rewritten row passes its Expect.\n", f.idiom.Idiom, f.idiom.Ruling)
	}
	if verdict == safeCount {
		fmt.Fprintf(&s, "- Count Expect grew to %d; %s.\n", f.count, f.growth)
	}
	fmt.Fprintf(&s, "\nThe verb classified this row against a narrow safe set and refuses anything it cannot prove intact; "+
		"a reviewer and a human still gate this PR.\n\nBrief: %s/%s\n", stream, number)
	return s.String()
}

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const baseRef = "refs/remotes/origin/main"

// row is one Verify row. expect is the Expect cell without the code span around it.
type row struct {
	number                           int
	class, command, expect, cellText string
	runnable                         bool
}

type brief struct {
	path, rel, content string
	risk               string // why no row of it may move, or ""
	rows               []row
}

func (b brief) row(number int) (row, bool) {
	for _, r := range b.rows {
		if r.number == number {
			return r, true
		}
	}
	return row{}, false
}

var briefNumberRe = regexp.MustCompile(`brief-(\d+)-`)

// id is the stream and number that the brief's path gives.
func (b brief) id() (stream, number string) {
	stream, number = filepath.Base(filepath.Dir(b.path)), "0"
	if m := briefNumberRe.FindStringSubmatch(filepath.Base(b.path)); m != nil {
		number = m[1]
	}
	return stream, number
}

func (b brief) branch(r row) string {
	stream, number := b.id()
	return fmt.Sprintf("rebaseline/%s-%s-row-%d", stream, number, r.number)
}

func canonical(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// loadBrief reads a brief whose text is exactly what the fetched main holds, in a checkout that stands on it.
func loadBrief(repo, dir, name string) (b brief, err error) {
	if b.path, err = findBrief(repo, dir, name); err != nil {
		return b, err
	}
	root, err := canonical(dir)
	if err != nil {
		return b, err
	}
	if b.path, err = canonical(b.path); err != nil {
		return b, err
	}
	b.rel, err = filepath.Rel(root, b.path)
	if err != nil || !filepath.IsLocal(b.rel) || b.rel == "." {
		return b, fmt.Errorf("brief resolves outside --root")
	}
	if info, err := os.Lstat(b.path); err != nil || !info.Mode().IsRegular() {
		return b, fmt.Errorf("expected a regular brief in --root")
	}
	checkout, err := git.Open(root)
	if err != nil {
		return b, err
	}
	base, found, err := checkout.DirectRef(baseRef)
	if err != nil || !found {
		return b, fmt.Errorf("cannot establish fetched base %s", baseRef)
	}
	if head, err := checkout.HeadID(); err != nil || head != base {
		return b, fmt.Errorf("expected HEAD at %s", baseRef)
	}
	slashed := filepath.ToSlash(b.rel)
	if status, ok := gitOutput(root, "--literal-pathspecs", "status", "--porcelain", "--untracked-files=all", "--", slashed); !ok || status != "" {
		return b, fmt.Errorf("expected a clean, tracked brief at %s", b.rel)
	}
	raw, err := os.ReadFile(b.path)
	if err != nil {
		return b, fmt.Errorf("owning brief %q resolved to %s but could not be read: %w", name, b.path, err)
	}
	b.content, err = checkout.RegularFileAt(base, slashed, int64(len(raw)))
	if err != nil || b.content != string(raw) {
		return b, fmt.Errorf("brief %s must match its tracked contents at %s", b.rel, baseRef)
	}
	b.rows = verifyRows(b.content)
	risk, readable := change.DeclaredRisk(b.content)
	if b.risk = risk; !readable {
		b.risk = "brief " + b.path + " has no parseable frontmatter fence — its gate/risk declaration cannot be read (unverifiable, fail closed)"
	}
	return b, nil
}

func findBrief(repo, root, name string) (string, error) {
	if info, err := os.Stat(name); err == nil && !info.IsDir() {
		return name, nil
	}
	separator := "/"
	if strings.Contains(name, ":") {
		separator = ":"
	}
	parts := strings.Split(strings.TrimSpace(name), separator)
	stream, number := "", ""
	if n := len(parts); n >= 2 {
		stream, number = strings.TrimSpace(parts[n-2]), strings.TrimSpace(parts[n-1])
	}
	if stream == "" || number == "" || strings.Trim(number, "0123456789") != "" {
		return "", fmt.Errorf("brief %q is neither an existing file nor a resolvable <stream>/<NN> id", name)
	}
	for _, dir := range []string{root, kit.RootFor(repo)} {
		if dir == "" {
			continue
		}
		if found, _ := filepath.Glob(filepath.Join(dir, "docs", "streams", stream, "brief-"+number+"-*.md")); len(found) > 0 {
			return found[0], nil
		}
	}
	return "", fmt.Errorf("brief %s/%s does not resolve under any configured stream root for %s", stream, number, repo)
}

var separatorRe = regexp.MustCompile(`^\s*\|?[\s:|-]+\|?\s*$`)

func inTable(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "|") }

// tableRow is one line of a table, with the columns its header names.
type tableRow struct {
	line  int
	cells []string
	cols  map[string]int
}

func cellsOf(line string) []string {
	cells := briefdoc.PipeCells(strings.TrimPrefix(strings.TrimSpace(line), "|"))
	if n := len(cells); n > 1 && cells[n-1] == "" {
		cells = cells[:n-1]
	}
	return cells
}

func columns(header string) map[string]int {
	cols := map[string]int{}
	for i, c := range cellsOf(header) {
		if name := strings.ToLower(strings.TrimSpace(c)); name != "" {
			cols[name] = i
		}
	}
	return cols
}

func (t tableRow) has(name string) bool { _, ok := t.cols[name]; return ok }

func (t tableRow) cell(name string) string {
	if i, ok := t.cols[name]; ok && i < len(t.cells) {
		return strings.TrimSpace(t.cells[i])
	}
	return ""
}

func unspan(s string) string {
	if len(s) >= 2 && strings.HasPrefix(s, "`") && strings.HasSuffix(s, "`") {
		return strings.TrimSpace(strings.Trim(s, "`"))
	}
	return s
}

func liftCommand(cell string) string {
	return strings.ReplaceAll(briefdoc.VerifyCommand(cell), `\|`, "|")
}

// verifyRows reads the first table of the Verify section that has a # and a Command column.
func verifyRows(content string) (rows []row) {
	lines := strings.Split(briefdoc.Section(content, "Verify", true), "\n")
	for i, header := range lines {
		t := tableRow{cols: columns(header)}
		if !inTable(header) || !t.has("#") || !t.has("command") {
			continue
		}
		for _, line := range lines[i+2:] {
			if !inTable(line) {
				break
			}
			if separatorRe.MatchString(line) {
				continue
			}
			t.cells = cellsOf(line)
			number, err := strconv.Atoi(t.cell("#"))
			if err != nil {
				continue
			}
			r := row{number: number, class: t.cell("class"), cellText: t.cell("expect"), command: liftCommand(t.cell("command"))}
			if r.class == "" {
				r.class = "check"
			}
			r.expect = unspan(r.cellText)
			_, why := briefdoc.ProseLedCommandWhy(t.cell("command"))
			r.runnable = why == "" && strings.TrimSpace(r.command) != "" && !briefdoc.ShellCommentOnly(r.command) && !briefdoc.ShellNoOp(r.command)
			rows = append(rows, r)
		}
		return rows
	}
	return nil
}

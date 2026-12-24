package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/board"
	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

var (
	digitsRe = regexp.MustCompile(`[0-9]+`)
	fullIDRe = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
)

// plainCount reads a number written the way a program prints one: no sign, no leading zero.
func plainCount(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0 && strconv.Itoa(n) == s
}

func recount(cell string, n int) string { return digitsRe.ReplaceAllString(cell, strconv.Itoa(n)) }

// largerCount is the count a run gave when the row pins one smaller number, nothing else is numeric, and only that number is
// wrong; otherwise 0.
func largerCount(r row, exit int, output string) int {
	line := board.ReadRowExpect(r.cellText).Line(exit)
	pinned, ok := plainCount(line)
	if !ok {
		return 0
	}
	for _, cell := range []string{r.expect, r.cellText} {
		if n := digitsRe.FindAllString(cell, -1); len(n) != 1 || n[0] != line {
			return 0
		}
	}
	now, ok := plainCount(board.LastLine(output))
	if !ok || now <= pinned || board.ReadRowExpect(recount(r.cellText, now)).Judge(true, exit, output) != board.RowPass {
		return 0
	}
	return now
}

// onlyGrew proves that since the commit that recorded the row's pass every file it counts has only gained lines, and says so.
// It gives "" when any step of the proof is missing.
func onlyGrew(root string, b brief, r row) string {
	is := func(want string, args ...string) bool {
		out, ok := inRepo(root, args...)
		return ok && out == want
	}
	if !is("", "status", "--porcelain", "--", b.slashed()) || !is("false", "rev-parse", "--is-shallow-repository") {
		return ""
	}
	raw, err := os.ReadFile(b.path)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(raw), "\n")
	rowLine, passLine := rowLine(lines, r.number), passLine(lines, r)
	if rowLine < 0 || passLine < 0 {
		return ""
	}
	written, recorded := blame(root, b.slashed(), rowLine), blame(root, b.slashed(), passLine)
	if written == "" || recorded == "" {
		return ""
	}
	if _, ok := inRepo(root, "merge-base", "--is-ancestor", written, recorded); !ok {
		return ""
	}
	targets := pathsIn(r.command)
	for _, t := range targets {
		_, then := inRepo(root, "cat-file", "-e", recorded+":"+t)
		_, now := inRepo(root, "cat-file", "-e", "HEAD:"+t)
		if !exists(root, t) || !then || !now {
			return ""
		}
	}
	on := func(args ...string) []string { return append(append(args, "--"), targets...) }
	if len(targets) == 0 || !is("", on("status", "--porcelain", "--untracked-files=all", "--ignored")...) {
		return ""
	}
	changes, ok := inRepo(root, on("diff", "--raw", "--no-abbrev", "-M", "--no-ext-diff", recorded, "HEAD")...)
	if !ok || !inPlace(changes) {
		return ""
	}
	stat, ok := inRepo(root, on("diff", "--numstat", "-M", "--no-ext-diff", "--no-textconv", recorded, "HEAD")...)
	added := addedOnly(stat)
	if !ok || added < 1 {
		return ""
	}
	return fmt.Sprintf("Evidence commit %s..HEAD: %d target(s), +%d -0 lines, no rename, delete, mode or binary change", recorded[:12], len(targets), added)
}

// numbered lists the rows with this number in every table between two lines that has all the columns.
func numbered(lines []string, start, end, number int, need ...string) (out []tableRow) {
	for i := start; i < end; i++ {
		if !inTable(lines[i]) {
			continue
		}
		t, complete, header := tableRow{cols: columns(lines[i])}, true, i
		for _, n := range need {
			complete = complete && t.has(n)
		}
		for i++; i < end && inTable(lines[i]); i++ {
			t.line, t.cells = i, cellsOf(lines[i])
			if complete && i > header+1 && !separatorRe.MatchString(lines[i]) && t.cell("#") == strconv.Itoa(number) {
				out = append(out, t)
			}
		}
	}
	return out
}

func rowLine(lines []string, number int) int {
	start, end, ok := briefdoc.SectionBounds(lines, "Verify", true)
	if ok {
		if rows := numbered(lines, start, end, number, "#", "command"); len(rows) > 0 {
			return rows[0].line
		}
	}
	return -1
}

// passLine is the row's last Evidence line, if it records a pass of the command that the row has now.
func passLine(lines []string, r row) int {
	start, end, ok := briefdoc.SectionBounds(lines, "Evidence", false)
	if !ok {
		return -1
	}
	rows := numbered(lines, start, end, r.number, "#", "command", "result")
	if len(rows) == 0 {
		return -1
	}
	last := rows[len(rows)-1]
	result := strings.Fields(strings.ToLower(unspan(last.cell("result"))))
	if len(result) == 0 || result[0] != "pass" || liftCommand(last.cell("command")) != r.command {
		return -1
	}
	return last.line
}

// blame is the commit that wrote a line, or "". The edge of a shallow history proves nothing.
func blame(root, rel string, line int) string {
	n := strconv.Itoa(line + 1)
	out, ok := inRepo(root, "blame", "--porcelain", "--root", "-L", n+","+n, "HEAD", "--", rel)
	header, _, _ := strings.Cut(out, "\n\t")
	f := strings.Fields(header)
	if !ok || len(f) < 3 || !fullIDRe.MatchString(f[0]) || strings.Trim(f[0], "0") == "" || strings.Contains(header+"\n", "\nboundary\n") {
		return ""
	}
	return f[0]
}

// inPlace accepts a raw diff of added files and of changes that keep the file's mode.
func inPlace(raw string) bool {
	for line := range strings.SplitSeq(raw, "\n") {
		if line == "" {
			continue
		}
		meta, _, found := strings.Cut(line, "\t")
		f := strings.Fields(strings.TrimPrefix(meta, ":"))
		if !found || len(f) != 5 || f[4] != "A" && (f[4] != "M" || f[0] != f[1]) {
			return false
		}
	}
	return true
}

// addedOnly sums the added lines of a numstat, or is 0 when a line was deleted, a file is binary or an entry is odd.
func addedOnly(numstat string) (total int) {
	for line := range strings.SplitSeq(numstat, "\n") {
		if line == "" {
			continue
		}
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 {
			return 0
		}
		added, err := strconv.Atoi(f[0])
		deleted, err2 := strconv.Atoi(f[1])
		if err != nil || err2 != nil || added < 0 || deleted != 0 {
			return 0
		}
		total += added
	}
	return total
}

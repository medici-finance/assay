package legacy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// whole reports whether cmd stands in the line byte for byte, once `\|` is undone, and is all
// of its code span or cell rather than a piece of one.
func whole(line, cmd string) bool {
	line = unescape(line)
	for from := 0; ; {
		i := strings.Index(line[from:], cmd)
		if i < 0 {
			return false
		}
		i += from
		before, after := strings.TrimRight(line[:i], " \t"), strings.TrimLeft(line[i+len(cmd):], " \t")
		before = strings.TrimRight(strings.TrimSuffix(before, "cmd:"), " \t")
		if strings.HasSuffix(before, "`") && strings.HasPrefix(after, "`") ||
			(before == "" || strings.HasSuffix(before, "|")) && (after == "" || strings.HasPrefix(after, "|")) {
			return true
		}
		from = i + 1
	}
}

// hidden reports a comment that a reader of the page does not see, so no command holds it.
func hidden(line string) bool { return mask([]string{line})[0] != line }

// TestCommandBytes reads every Verify and Evidence row of the repository STATUSGEN_CORPUS names.
func TestCommandBytes(t *testing.T) {
	root := os.Getenv("STATUSGEN_CORPUS")
	if root == "" {
		t.Skip("STATUSGEN_CORPUS names no repository")
	}
	verify, evidence, off, bound := 0, 0, 0, 0
	for _, dir := range []string{"streams", "archive"} {
		files, _ := filepath.Glob(filepath.Join(root, "docs", dir, "*", "*.md"))
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
			bad := func(line, cmd string) {
				off++
				if hidden(line) {
					t.Logf("%s: a comment outside a code span takes %q out of its row", f[len(root):], cmd)
					return
				}
				t.Errorf("%s: %q is not in\n%s", f[len(root):], cmd, line)
			}
			var rows []verifyRow
			if from, to, ok := section(lines, isVerify); ok {
				rows, _, _ = readChecks(mask(lines[from:to]))
				for _, r := range rows {
					verify++
					if r.command != "" && !whole(lines[from+r.line], r.command) {
						bad(lines[from+r.line], r.command)
					}
				}
			}
			if from, to, ok := section(lines, isEvidence); ok {
				ev := readEvidence(mask(lines[from:to]), rows)
				for _, tb := range ev.tables {
					c := tb.col("command")
					for _, r := range tb.rows {
						if c < 0 || len(r.cells) > len(tb.head) {
							continue // no command is read from a row whose cells cannot be placed
						}
						evidence++
						if cmd := evidenceCommand(r.at(c)); cmd != "" && !whole(lines[from+r.line], cmd) {
							bad(lines[from+r.line], cmd)
						}
					}
				}
				for _, e := range ev.entries {
					for _, x := range e.settle() {
						if x.Hash != "" {
							bound++
						}
					}
				}
			}
		}
	}
	if verify+evidence == 0 {
		t.Error("no row was read")
	}
	t.Logf("%d Verify rows, %d Evidence rows, %d commands changed, %d results bound", verify, evidence, off, bound)
}

func TestCommandKeepsItsBytes(t *testing.T) {
	for row, want := range map[string]string{
		"| 1 | `grep -E \"a|b\" x` | exit 0 |":             `grep -E "a|b" x`,
		"| 1 | `grep -E \"a\\|b\" x \\| wc -l` | exit 0 |": `grep -E "a|b" x | wc -l`,
		"| 1 | `a |  b ||c` | exit 0 |":                    `a |  b ||c`,
		"| 1 | `awk '/<!-- a -->/,/<!-- b -->/' x` | ok |": `awk '/<!-- a -->/,/<!-- b -->/' x`,
		"| 1 | cmd a|b c | exit 0 |":                       "",
	} {
		rows, _, _ := readChecks(mask([]string{"| # | Command | Expect |", "|---|---|---|", row}))
		if len(rows) != 1 || rows[0].Run != want {
			t.Errorf("%s: %+v, want %q", row, rows, want)
		}
	}
	if got := mask([]string{"a `<!-- b --> c"})[0]; got != "a ` c" {
		t.Errorf("a comment after a lone backtick is still a comment: %q", got)
	}
}

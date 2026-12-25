package legacy

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// lost lists the words of a row, outside the columns with a closed vocabulary, that the check no longer has.
func lost(t table, r row, c fact.Check) (out []string) {
	have := map[string]int{}
	count(have, strings.Join([]string{c.Run, c.Target, c.Text}, " "), 1)
	for _, x := range c.Expect {
		count(have, x.Kind+" "+x.Value, 1)
	}
	cmd := r.at(t.col("command"))
	for _, s := range spans(cmd) {
		if strings.HasPrefix(s.text, "cmd:") && c.Run != "" {
			have["cmd"]++ // the marker says which span is the command
			break
		}
	}
	for i, h := range t.head {
		if !slices.Contains([]string{"#", "class", "env", "shell"}, h) {
			count(have, unescape(r.at(i)), -1)
		}
	}
	for w, n := range have {
		if n < 0 {
			out = append(out, w)
		}
	}
	return out
}

func TestNoWordIsLost(t *testing.T) {
	const script = "containers/x/drill.sh"
	for cell, run := range map[string]string{
		"set the store key to `file` and dispatch":                 "",
		"Pick the register's first `wrong-culprit` row: re-run it": "",
		"`tool` on a tree with a record":                           "",
		"the wall time of `--lint` on a large tree":                "",
		"read `tools/x.sh:19-25` again":                            "",
		"count the `<section class=\"slide\"` lines in a page":     "",
		"add `HTMLURL string` to a type and run the lint":          "",
		"`" + script + "` (planned)":                               script,
		"read `" + script + "` and say what it does":               "",
		"`make`":                             "make",
		"neighbour: `go test ./a \\| wc -l`": "go test ./a | wc -l",
		"with no token: `tool --check a` on a clean tree, then stop": "tool --check a",
		"`cmd: tool` in a scratch copy":                              "tool",
		"mutation: `T=1 go test ./...` with the guard removed":       "T=1 go test ./...",
	} {
		for expect, typed := range map[string]int{
			"refused before any worktree": 0,
			"exit 0":                      1,
			"exit 0; prints `ok` and the note is loud": 2,
			"`3` or more":                                1,
			"output contains `a \\| b` and `c`":          2,
			"exit 0, no output, and exit 0 again":        2,
			"exit code 1 (the refusal), stderr says why": 1,
		} {
			rows, ts, _ := readChecks([]string{"| # | Command | Expect |", "|---|---|---|", "| 1 | " + cell + " | " + expect + " |"})
			c := rows[0].Check
			if c.Run != run {
				t.Errorf("%s: run %q, want %q", cell, c.Run, run)
			}
			if len(c.Expect) != typed {
				t.Errorf("%s: %v", expect, c.Expect)
			}
			if w := lost(ts[0], ts[0].rows[0], c); len(w) > 0 {
				t.Errorf("%s | %s: lost %q in %+v", cell, expect, w, c)
			}
		}
	}
}

// TestCorpusKeepsWords does the same to every Verify row of the repository STATUSGEN_CORPUS names.
func TestCorpusKeepsWords(t *testing.T) {
	root := os.Getenv("STATUSGEN_CORPUS")
	if root == "" {
		t.Skip("STATUSGEN_CORPUS names no repository")
	}
	n := 0
	for _, dir := range []string{"streams", "archive"} {
		files, _ := filepath.Glob(filepath.Join(root, "docs", dir, "*", "*.md"))
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
			from, to, ok := section(lines, isVerify)
			if !ok {
				continue
			}
			checks, ts, _ := readChecks(mask(lines[from:to]))
			at := map[int]verifyRow{}
			for _, c := range checks {
				at[c.line] = c
			}
			for _, x := range ts {
				for _, r := range x.rows {
					if v, ok := at[r.line]; ok {
						n++
						c := v.Check
						if v.echo != nil {
							c.Text += " echo rc exit " + v.echo.label // dropped with the exit code it only shows
						}
						if w := lost(x, r, c); len(w) > 0 {
							t.Errorf("%s: row %s lost %q", f[len(root):], c.ID, w)
						}
					}
				}
			}
		}
	}
	t.Logf("%d rows", n)
}

func TestSameRow(t *testing.T) {
	const was = "| 1 | `go test ./a \\| wc -l` | exit 0 | check:ci +flow |"
	for is, want := range map[string][2]bool{
		"| 1 | `cmd: go test ./a \\| wc -l` | exit 0 | check:ci +flow |": {true, false},
		"| 1 | `check:ci +flow` | `go test ./a \\| wc -l` | exit 0 |":    {true, false},
		"| 1 |  `go test ./a \\| wc -l`|exit 0 | |":                      {true, false},
		"| 1 | `go test ./a \\| wc -l` | exit 0 | check:ci |":            {false, false},
		"| 1 | `go test ./a \\| wc -l` | exit 0 | gate:human |":          {false, false},
		"| 1 | `go test ./a \\| wc -l` | exit 1 | check:ci +flow |":      {false, false},
		"| 1 | exit 0 | `go test ./a \\| wc -l` | check:ci +flow |":      {false, false},
		"| 1 | `go test ./a \\| wc -l` | | check:ci +flow |":             {false, false},
		"| 1 | `go test ./a \\| wc -l` | exit 0 | check the log |":       {false, false},
		"| 2 | `go test ./a \\| wc -l` | exit 0 | check:ci +flow |":      {false, false},
		"": {false, false},
	} {
		if same, stated := SameRow(was, is); same != want[0] || same && stated != want[1] {
			t.Errorf("%s: %v %v", is, same, stated)
		}
	}
	if same, stated := SameRow("| 1 | `x` | exit 0 |", "| 1 | `x` | exit 0 | gate:human |"); !same || !stated {
		t.Errorf("a class that is new: %v %v", same, stated)
	}
}

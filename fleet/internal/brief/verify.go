package brief

import (
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// Row is one Verify row as written, plus what decides whether a plain check worker can run it.
// Check.Command is what to execute: `bash -o pipefail -c <Command>` at the repository root.
type Row struct {
	api.Check
	Raw     string // the command as written in the table, `\|` still escaped
	Classed bool   // the table has a Class column; without one every row is class "check"
	Shell   string // sh, cmd, pwsh, or the unknown word as written
	Env     string // tree, host, service, cluster, "" when not stated, or the unknown word
	NotCmd  string // why Raw is a prose mention and must never be run
}

const (
	classCI      = "check:ci"
	classCheck   = "check"
	classCluster = "check:cluster"
	classModel   = "gate:model"
	classHuman   = "gate:human"
)

// heading reads a markdown ATX heading: its level (0 when the line is not one) and text.
func heading(line string) (int, string) {
	t := strings.TrimSpace(line)
	rest := strings.TrimLeft(t, "#")
	n := len(t) - len(rest)
	if n < 1 || n > 6 || (rest != "" && strings.TrimLeftFunc(rest, unicode.IsSpace) == rest) {
		return 0, ""
	}
	return n, strings.TrimSpace(rest)
}

// section returns the lines under the first level-2 heading that match accepts.
func section(body string, match func(title string) bool) string {
	lines := strings.Split(body, "\n")
	start := -1
	for i, l := range lines {
		n, t := heading(l)
		if n != 2 {
			continue
		}
		if start >= 0 {
			return strings.Join(lines[start:i], "\n")
		}
		if match(t) {
			start = i + 1
		}
	}
	if start < 0 {
		return ""
	}
	return strings.Join(lines[start:], "\n")
}

func verifySection(body string) string {
	return section(body, func(t string) bool { return strings.HasPrefix(t, "Verify") })
}

func evidenceSection(body string) string {
	return section(body, func(t string) bool { return t == "Evidence" })
}

// splitRow splits a table row on unescaped pipes. `\|` stays as written.
func splitRow(line string) []string {
	s := strings.TrimSpace(line)
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == '|':
			cur.WriteString(`\|`)
			i++
		case s[i] == '|':
			cells = append(cells, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(s[i])
		}
	}
	return append(cells, cur.String())
}

var separatorRow = regexp.MustCompile(`^[\s:|-]+$`)

// bare strips the emphasis and code marks around a short cell.
func bare(cell string) string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(cell), "`*_"))
}

// verifyRows compiles every table with a Command column in a Verify section. Columns are found by name.
// A row that names neither a command nor an expectation is not a row.
func verifyRows(section string) []Row {
	var rows []Row
	var col map[string]int // nil outside a table
	for _, line := range strings.Split(section, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			col = nil
			continue
		}
		if separatorRow.MatchString(strings.Trim(line, "|")) {
			continue
		}
		cells := splitRow(line)
		if strings.TrimSpace(cells[0]) == "" {
			cells = cells[1:]
		}
		if n := len(cells); n > 0 && strings.TrimSpace(cells[n-1]) == "" {
			cells = cells[:n-1]
		}
		if _, ok := col["command"]; !ok {
			col = map[string]int{}
			for i, c := range cells {
				col[strings.ToLower(strings.TrimSpace(c))] = i
			}
			continue
		}
		if col["command"] >= len(cells) {
			continue
		}
		get := func(name string) string {
			if i, ok := col[name]; ok && i < len(cells) {
				return strings.TrimSpace(cells[i])
			}
			return ""
		}
		raw, notCmd := liftCommand(cells[col["command"]])
		expect := get("expect")
		if raw == "" && expect == "" {
			continue
		}
		r := Row{Raw: raw, NotCmd: notCmd, Shell: "sh", Check: api.Check{
			ID: bare(get("#")), Class: classCheck, Command: strings.ReplaceAll(raw, `\|`, "|"), Expect: expect,
		}}
		if r.ID == "" {
			r.ID = strconv.Itoa(len(rows) + 1)
		}
		// The Class cell is a class, then "+obligation" words that do not change who runs the row.
		_, r.Classed = col["class"]
		if f := strings.Fields(strings.ToLower(bare(get("class")))); len(f) > 0 && !strings.HasPrefix(f[0], "+") {
			r.Class = f[0]
		}
		if s := strings.ToLower(bare(get("shell"))); s != "" {
			r.Shell = s
		}
		r.Env, _, _ = strings.Cut(strings.ToLower(bare(get("env"))), ":")
		rows = append(rows, r)
	}
	return rows
}

// cannotRun says why a plain check worker cannot settle this row, "" when it can. kind groups the reasons.
func (r Row) cannotRun() (kind, why string) {
	switch r.Class {
	case classModel, classHuman, classCluster:
		return "row class " + r.Class, "row " + r.ID + " is " + r.Class
	case classCI, classCheck:
	default:
		return "row class unknown", "row " + r.ID + " has unknown class " + strconv.Quote(r.Class)
	}
	switch r.Env {
	case "", "tree":
	case "host", "service", "cluster":
		return "row env " + r.Env, "row " + r.ID + " runs on a " + r.Env
	default:
		return "row env unknown", "row " + r.ID + " has unknown env " + strconv.Quote(r.Env)
	}
	if r.Shell != "sh" {
		return "row shell " + r.Shell, "row " + r.ID + " needs shell " + r.Shell
	}
	if r.NotCmd != "" {
		return "row is not a command", "row " + r.ID + ": " + r.NotCmd
	}
	if strings.TrimSpace(r.Command) == "" {
		return "row is not a command", "row " + r.ID + " has no command"
	}
	if p := placeholder(r.Raw); p != "" {
		return "row has a placeholder", "row " + r.ID + " still holds the placeholder " + p
	}
	if parseExpect(r.Expect).unreadable {
		return "row expect unreadable", "row " + r.ID + " expects output text that is not quoted, so no run can settle it"
	}
	return "", ""
}

// ---- Which text in a Command cell is the command ----
//
// The first `cmd: ...` code span that a reader of the rendered page can see, else the first code span, else the
// whole cell. The command is what the author wrote; nothing here guesses a better one. Some cells mention a file
// or a name before the command; running that mention would prove nothing, so such a row is refused.

type span struct {
	text     string
	spaceLed bool
	cleanEnd bool
}

func liftCommand(cell string) (cmd, notCmd string) {
	marked := markedCommand(cell)
	cmd = marked
	if cmd == "" {
		cmd = firstSpan(cell)
	}
	c := strings.TrimSpace(cmd)
	switch {
	case strings.HasPrefix(c, "#"):
		return cmd, "it is only a shell comment"
	case shellNoOp(c):
		return cmd, "it is a shell no-op"
	case marked != "":
		return cmd, ""
	}
	return cmd, proseMention(cell)
}

// firstSpan is the content of the first code span, or the trimmed cell when there is none.
func firstSpan(cell string) string {
	s := strings.TrimSpace(cell)
	i := strings.IndexByte(s, '`')
	if i < 0 {
		return s
	}
	n := ticks(s, i)
	rest := s[i+n:]
	if end := strings.Index(rest, s[i:i+n]); end >= 0 {
		rest = rest[:end]
	}
	return strings.TrimSpace(rest)
}

func ticks(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == '`' {
		n++
	}
	return n
}

// plainSpans returns every closed code span by firstSpan's simple rule, and the text outside them.
func plainSpans(cell string) (spans []string, outside string) {
	s := cell
	for {
		i := strings.IndexByte(s, '`')
		if i < 0 {
			return spans, strings.TrimSpace(outside + s)
		}
		n := ticks(s, i)
		end := strings.Index(s[i+n:], s[i:i+n])
		if end < 0 {
			return spans, strings.TrimSpace(outside + s)
		}
		outside += s[:i]
		spans = append(spans, strings.TrimSpace(s[i+n:i+n+end]))
		s = s[i+n+end+n:]
	}
}

var charRef = regexp.MustCompile(`^&(#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{1,31});`)

func isSpace(b byte) bool { return b == ' ' || b == '\t' }

// renderedSpans follows the CommonMark rules. ok is false when the prose holds anything that could hide text from
// a reader (HTML, links, math, character references) or a span is glued to the word before it.
func renderedSpans(cell string) (spans []span, ok bool) {
	ok = true
	for i := 0; i < len(cell); {
		switch c := cell[i]; {
		case c == '\\' && i+1 < len(cell) && strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", cell[i+1]) >= 0:
			ok = ok && cell[i+1] != '$'
			i += 2
		case c == '<' || c == '[' || c == '$' || c == '&' && charRef.MatchString(cell[i:]):
			ok = false
			i++
		case c == '`':
			n := ticks(cell, i)
			end := -1
			for j := i + n; j < len(cell); {
				m := ticks(cell, j)
				if m == n {
					end = j
					break
				}
				j += max(m, 1)
			}
			if end < 0 {
				i += n // literal backticks
				continue
			}
			j := i
			for j > 0 && cell[j-1] == '(' {
				j--
			}
			ok = ok && (j == 0 || isSpace(cell[j-1]))
			k := end + n
			spans = append(spans, span{
				text:     strings.TrimSpace(cell[i+n : end]),
				spaceLed: i == 0 || isSpace(cell[i-1]),
				cleanEnd: k == len(cell) || isSpace(cell[k]) || strings.IndexByte(".,;:!?)", cell[k]) >= 0,
			})
			i = k
		default:
			i++
		}
	}
	return spans, ok
}

func markedCommand(cell string) string {
	spans, ok := renderedSpans(cell)
	if !ok {
		return ""
	}
	first := ""
	for _, s := range spans {
		c, isMarked := strings.CutPrefix(s.text, "cmd:")
		c = strings.TrimSpace(c)
		if !isMarked || c == "" {
			continue
		}
		if !s.spaceLed || !s.cleanEnd {
			return "" // one badly placed marker voids the cell
		}
		if first == "" {
			first = c
		}
	}
	return first
}

func shellNoOp(c string) bool {
	f := strings.Fields(c)
	if len(f) == 0 {
		return false
	}
	return strings.HasPrefix(c, "::") || strings.EqualFold(strings.TrimPrefix(f[0], "@"), "rem") ||
		f[0] == ":" && !strings.ContainsAny(c, ";&|\n")
}

var (
	codeName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*(\(\))?$`)
	bareWord = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	docExts  = words(".go .md .yaml .yml .json .jsonl .toml .txt .mod .sum .ts .tsx .js .html .css .csv .lock .xml .proto .rs .tf .svg .png .pdf")
	runExts  = words(".sh .bash .py .ps1 .exe .rb .pl")
)

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

func hasAnyPrefix(s string, ps ...string) bool {
	for _, p := range ps {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// proseMention says why the first code span of an unmarked cell is a mention, not a command. A cell that is one
// span and nothing else, and a span of several words, are always taken as commands.
func proseMention(cell string) string {
	spans, outside := plainSpans(cell)
	if len(spans) == 0 || len(spans) == 1 && outside == "" {
		return ""
	}
	s := spans[0]
	if s == "" || strings.ContainsAny(s, " \t") {
		return ""
	}
	ext := strings.ToLower(path.Ext(s))
	switch {
	case s == "cmd:":
		return "it only mentions the cmd: marker"
	case strings.HasPrefix(s, ".") && !hasAnyPrefix(s, "./", "../") && s != ".":
		return "it starts with a file extension or dotfile name"
	case docExts[ext]:
		return "it starts with the file name " + s
	case strings.Contains(s, "/") && !runExts[ext] && !hasAnyPrefix(s, "./", "../", "/", "~", "$"):
		return "it starts with the path or reference " + s
	case codeName.MatchString(s) && (strings.ToLower(s) != s || strings.HasSuffix(s, "()")):
		return "it starts with the code name " + s
	case bareWord.MatchString(s):
		for _, later := range spans[1:] {
			if strings.ContainsAny(later, " \t") {
				return "it starts with the lone word " + s
			}
		}
	}
	return ""
}

var metavar = regexp.MustCompile(`<[^<>()$\n]{1,60}>`)

// placeholder finds text a person would have to fill in (`<sha>`, `...`) outside quotes.
func placeholder(cmd string) string {
	b := []byte(cmd)
	for i := 0; i < len(b); i++ {
		q := b[i]
		if q != '\'' && q != '"' {
			continue
		}
		j := i + 1
		for j < len(b) && b[j] != q {
			if q == '"' && b[j] == '\\' && j+1 < len(b) {
				j++
			}
			j++
		}
		for k := i; k < min(j+1, len(b)); k++ {
			b[k] = ' '
		}
		i = j
	}
	s := string(b)
	for _, m := range metavar.FindAllStringIndex(s, -1) {
		heredoc := m[0] > 0 && s[m[0]-1] == '<'
		if !heredoc && !isSpace(s[m[1]-2]) { // "< in > out" is two redirections
			return s[m[0]:m[1]]
		}
	}
	if strings.Contains(s, "…") {
		return "…"
	}
	for i := 0; i+3 <= len(s); i++ {
		if s[i:i+3] == "..." && (i == 0 || s[i-1] != '/') { // ./... is a Go package pattern
			return "..."
		}
	}
	return ""
}

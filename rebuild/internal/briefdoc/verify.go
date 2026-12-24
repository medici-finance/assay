package briefdoc

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// PipeCells splits a table line at unescaped pipes; `\|` stays escaped.
func PipeCells(line string) []string {
	s := strings.TrimSpace(line)
	var cells []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '|' {
			i++
		} else if s[i] == '|' {
			cells = append(cells, s[start:i])
			start = i + 1
		}
	}
	return append(cells, s[start:])
}

// SplitRowEscaped is PipeCells without the one blank cell outside each edge pipe.
func SplitRowEscaped(line string) []string {
	cells := PipeCells(line)
	if strings.TrimSpace(cells[0]) == "" {
		cells = cells[1:]
	}
	if n := len(cells); n > 0 && strings.TrimSpace(cells[n-1]) == "" {
		cells = cells[:n-1]
	}
	return cells
}

func run(s string) int { return len(s) - len(strings.TrimLeft(s, "`")) }

// cutSpan cuts s at its first backtick span. found is false when none opens; closed is false when
// the run that opens it never recurs, and then text is everything after the run.
func cutSpan(s string) (before, text, after string, found, closed bool) {
	before, tail, found := strings.Cut(s, "`")
	if !found {
		return s, "", "", false, false
	}
	n := run(tail) + 1
	text, after, closed = strings.Cut(s[len(before)+n:], strings.Repeat("`", n))
	return before, text, after, true, closed
}

// CodeSpan is the cell's first code span, or the whole cell when it has none.
func CodeSpan(cell string) string {
	before, text, _, found, _ := cutSpan(cell)
	if !found {
		text = before
	}
	return strings.TrimSpace(text)
}

func CodeSpans(cell string) []string {
	var out []string
	for {
		_, text, after, _, closed := cutSpan(cell)
		if !closed {
			return out
		}
		out = append(out, strings.TrimSpace(text))
		cell = after
	}
}

func proseOutsideSpans(cell string) string {
	prose := ""
	for {
		before, _, after, _, closed := cutSpan(cell)
		if !closed {
			return strings.TrimSpace(prose + cell)
		}
		prose += before
		cell = after
	}
}

// CommandMarker names a row's command explicitly: `cmd: go test ./...`.
const CommandMarker = "cmd:"

// RenderedSpan is a code span as a markdown renderer pairs it.
type RenderedSpan struct {
	Text     string
	SpaceLed bool
	CleanEnd bool
}

var charRefRe = regexp.MustCompile(`^&(#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{1,31});`)

const asciiPunct = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

func blank(b byte) bool { return b == ' ' || b == '\t' }

// RenderedCodeSpans pairs backtick runs of equal length. plain is false when the cell holds anything
// (HTML, links, math, character references, a stray backtick) that could show a reader other text.
func RenderedCodeSpans(cell string) (spans []RenderedSpan, plain bool) {
	plain = true
	for i := 0; i < len(cell); {
		switch c := cell[i]; {
		case c == '\\' && i+1 < len(cell) && strings.IndexByte(asciiPunct, cell[i+1]) >= 0:
			plain = plain && cell[i+1] != '$' && cell[i+1] != '`'
			i += 2
		case c == '<' || c == '[' || c == '$' || c == '&' && charRefRe.MatchString(cell[i:]):
			plain = false
			i++
		case c == '`':
			n := run(cell[i:])
			end := i + n
			for end < len(cell) {
				m := run(cell[end:])
				if m == n {
					break
				}
				end += max(m, 1)
			}
			if end >= len(cell) {
				plain = false
				i += n
				continue
			}
			lead := strings.TrimRight(cell[:i], "(")
			plain = plain && (lead == "" || blank(lead[len(lead)-1]))
			next := end + n
			spans = append(spans, RenderedSpan{
				Text:     strings.TrimSpace(cell[i+n : end]),
				SpaceLed: i == 0 || blank(cell[i-1]),
				CleanEnd: next == len(cell) || strings.IndexByte(" \t.,;:!?)", cell[next]) >= 0,
			})
			i = next
		default:
			i++
		}
	}
	return spans, plain
}

func markerContent(span string) (string, bool) {
	c, ok := strings.CutPrefix(span, CommandMarker)
	c = strings.TrimSpace(c)
	return c, ok && c != ""
}

// MarkedCommands lists the cell's `cmd:` spans, or nothing when one of them is not cleanly set apart.
func MarkedCommands(cell string) []string {
	spans, plain := RenderedCodeSpans(cell)
	var out []string
	for _, sp := range spans {
		if c, ok := markerContent(sp.Text); ok {
			if !plain || !sp.SpaceLed || !sp.CleanEnd {
				return nil
			}
			out = append(out, c)
		}
	}
	return out
}

// OnlyCommandMarkerAdded reports an amendment that did nothing but mark an existing span as the command.
func OnlyCommandMarkerAdded(prior, amended, command string) bool {
	if command == "" || RawMarkerPresent(prior) || VerifyCommand(amended) != command ||
		len(MarkedCommands(amended)) != 1 || MarkerOverridesCommandSpan(amended) != "" {
		return false
	}
	const prefix = CommandMarker + " "
	before, plain := RenderedCodeSpans(prior)
	after, visible := RenderedCodeSpans(amended)
	if !plain || !visible || len(before) < 2 || len(before) != len(after) {
		return false
	}
	edits := 0
	for i, span := range before {
		if span == after[i] {
			continue
		}
		if !span.SpaceLed || !span.CleanEnd || span.Text != command || after[i].Text != prefix+span.Text {
			return false
		}
		edits++
	}
	return edits == 1 && strings.Replace(amended, "`"+prefix, "`", 1) == prior
}

func RawMarkerPresent(cell string) bool {
	for _, sp := range CodeSpans(cell) {
		if _, ok := markerContent(sp); ok {
			return true
		}
	}
	return false
}

// MarkerOverridesCommandSpan is the command-looking first span that a later marker replaces.
func MarkerOverridesCommandSpan(cell string) string {
	if len(MarkedCommands(cell)) == 0 {
		return ""
	}
	spans, _ := RenderedCodeSpans(cell)
	if _, ok := markerContent(spans[0].Text); ok || !strings.ContainsAny(spans[0].Text, " \t") {
		return ""
	}
	return spans[0].Text
}

var plainCommandMarkup = regexp.MustCompile(`(?i)<(?:[!?]|/?[a-z][^<>]*>)|&(?:[a-z][a-z0-9]*|#[0-9]+|#x[0-9a-f]+);|\](?:\(|\[)`)

// VerifyCommand is the one command a Verify cell names, or "" when it is not certain.
func VerifyCommand(cell string) string {
	if !strings.Contains(cell, "`") {
		if plainCommandMarkup.MatchString(cell) {
			return ""
		}
		return strings.TrimSpace(cell)
	}
	if m := MarkedCommands(cell); len(m) > 0 {
		return m[0]
	}
	spans, plain := RenderedCodeSpans(cell)
	if !plain || RawMarkerPresent(cell) || len(spans) == 0 || !spans[0].SpaceLed || !spans[0].CleanEnd {
		return ""
	}
	first := spans[0].Text
	if !ShellCommentOnly(first) && !ShellNoOp(first) && ProseLedMention(cell) == "" {
		for _, sp := range spans[1:] {
			if !ShellCommentOnly(sp.Text) && (strings.ContainsAny(sp.Text, " \t") || !nonExecExtensions[filepath.Ext(sp.Text)]) {
				return ""
			}
		}
	}
	return first
}

func extensions(list string) map[string]bool {
	m := map[string]bool{}
	for e := range strings.FieldsSeq(list) {
		m["."+e] = true
	}
	return m
}

var (
	nonExecExtensions = extensions("go md yaml yml json jsonl toml txt mod sum ts tsx js html css csv lock xml proto rs tf svg png pdf")
	scriptExtensions  = extensions("sh bash py ps1 exe rb pl")
	codeIdentRe       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*(\(\))?$`)
	bareWordRe        = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	separatorRow      = regexp.MustCompile(`^[\s:|-]+$`)
)

const (
	ShellCommentDetail    = "(a command starting `#` is ignored by the shell: it exits 0 with no output and measures nothing)"
	ShellCommentWhy       = "a shell comment " + ShellCommentDetail
	ShellCommentMarkedWhy = "a `cmd:`-marked shell comment " + ShellCommentDetail
	ShellNoOpDetail       = "(`:` exits 0 whatever its arguments, and a cmd.exe `REM` / `::` remark is that shell's comment: it runs nothing and measures nothing)"
	ShellNoOpWhy          = "a shell no-op " + ShellNoOpDetail
	ShellNoOpMarkedWhy    = "a `cmd:`-marked shell no-op " + ShellNoOpDetail
)

func ShellCommentOnly(cmd string) bool { return strings.HasPrefix(strings.TrimSpace(cmd), "#") }

func ShellNoOp(cmd string) bool {
	f := strings.Fields(cmd)
	if len(f) == 0 {
		return false
	}
	return strings.HasPrefix(f[0], "::") || strings.EqualFold(strings.TrimPrefix(f[0], "@"), "rem") ||
		f[0] == ":" && !strings.ContainsAny(strings.TrimSpace(cmd), ";&|\n")
}

// ProseLedCommandWhy says why the span a runner would lift from the cell is not a command.
func ProseLedCommandWhy(cell string) (span, why string) {
	marked := MarkedCommands(cell)
	lifted, comment, noop := "", ShellCommentWhy, ShellNoOpWhy
	if len(marked) > 0 {
		lifted, comment, noop = marked[0], ShellCommentMarkedWhy, ShellNoOpMarkedWhy
	} else {
		lifted = VerifyCommand(cell)
	}
	switch {
	case ShellCommentOnly(lifted):
		return lifted, comment
	case ShellNoOp(lifted):
		return lifted, noop
	case len(marked) == 0:
		if w := ProseLedMention(cell); w != "" {
			return CodeSpans(cell)[0], w
		}
	}
	return "", ""
}

// ProseLedRemedy is the fix for one ProseLedCommandWhy reason.
func ProseLedRemedy(why string) string {
	switch {
	case strings.HasSuffix(why, ShellNoOpDetail):
		return "Replace the no-op with the command that performs the check"
	case strings.HasSuffix(why, ShellCommentMarkedWhy):
		return "Replace the cmd:-marked comment with the command that performs the check"
	case strings.HasSuffix(why, ShellCommentWhy):
		return "Mark the real command with a cmd: code span where one exists; otherwise keep the row a manual procedure with its evidence, never a command that merely exits 0"
	}
	return "Mark the command with a cmd: code span"
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// ProseLedMention names what a one-word first span is when it reads as a mention, not a command.
func ProseLedMention(cell string) string {
	spans := CodeSpans(cell)
	if len(spans) == 0 || len(spans) == 1 && proseOutsideSpans(cell) == "" || spans[0] == "" || strings.ContainsAny(spans[0], " \t") {
		return ""
	}
	first := spans[0]
	ext := strings.ToLower(filepath.Ext(first))
	switch {
	case first == CommandMarker:
		return "a bare mention of the `cmd:` marker (a marker needs a command after it)"
	case first[0] == '.' && first != "." && !hasAnyPrefix(first, "./", "../"):
		return "a file extension or dotfile name"
	case nonExecExtensions[ext]:
		return "a " + ext + " file name"
	case strings.Contains(first, "/") && !scriptExtensions[ext] && !hasAnyPrefix(first, "./", "../", "/", "~", "$"):
		return "a path or `owner/repo` / `stream/NN` reference"
	case codeIdentRe.MatchString(first) && (strings.ToLower(first) != first || strings.HasSuffix(first, "()")):
		return "a code identifier"
	case bareWordRe.MatchString(first):
		for _, sp := range spans[1:] {
			if strings.ContainsAny(sp, " \t") {
				return "a lone word mentioned ahead of the command span"
			}
		}
	}
	return ""
}

func NormalizeRowID(cell string) string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(cell), "`*_"))
}

// SplitRowClassCell reads "static +regression" as an execution class and its obligations.
func SplitRowClassCell(raw string) (execCell string, obligations []string) {
	for i, f := range strings.Fields(strings.ToLower(NormalizeRowID(raw))) {
		if name, plus := strings.CutPrefix(f, "+"); i == 0 && !plus {
			execCell = f
		} else {
			obligations = append(obligations, name)
		}
	}
	return execCell, obligations
}

// RowCells is one raw Verify row.
type RowCells struct {
	Num, Class, Command, Expect string
	Classed                     bool // the table has a Class column
	Shell, Env                  string
	EnvCol                      bool
}

// VerifyTable visits every row under a header that has a Command column.
func VerifyTable(section string, fn func(RowCells)) {
	var col map[string]int
	for raw := range strings.SplitSeq(section, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "|") {
			col = nil
			continue
		}
		if separatorRow.MatchString(strings.Trim(line, "|")) {
			continue
		}
		cells := SplitRowEscaped(line)
		_, header := col["command"]
		if !header {
			if col == nil {
				col = map[string]int{}
			}
			for j, c := range cells {
				col[strings.ToLower(strings.TrimSpace(c))] = j
			}
			continue
		}
		if col["command"] >= len(cells) {
			continue
		}
		cell := func(name string) string {
			if i, ok := col[name]; ok && i < len(cells) {
				return strings.TrimSpace(cells[i])
			}
			return ""
		}
		_, classed := col["class"]
		_, env := col["env"]
		fn(RowCells{Num: cell("#"), Class: cell("class"), Command: cells[col["command"]], Expect: cell("expect"),
			Classed: classed, Shell: cell("shell"), Env: cell("env"), EnvCol: env})
	}
}

// VerificationRow is one Verify row as every consumer reads it.
type VerificationRow struct {
	ID                            string
	Numbered                      bool
	Command, CommandCell, Expect  string
	ClassCell, ShellCell, EnvCell string
	Classed, EnvCol               bool
	ExecClass                     string
	Obligations                   []string
	ProseLed                      string
}

func CompileVerification(section string) []VerificationRow {
	var rows []VerificationRow
	VerifyTable(section, func(r RowCells) {
		cmd := VerifyCommand(r.Command)
		if cmd == "" && r.Expect == "" {
			return
		}
		row := VerificationRow{ID: NormalizeRowID(r.Num), Numbered: true, Command: cmd, CommandCell: strings.TrimSpace(r.Command),
			Expect: r.Expect, ClassCell: r.Class, ShellCell: r.Shell, EnvCell: r.Env, Classed: r.Classed, EnvCol: r.EnvCol}
		if row.ID == "" {
			row.ID, row.Numbered = strconv.Itoa(len(rows)+1), false
		}
		if r.Classed {
			row.ExecClass, row.Obligations = SplitRowClassCell(r.Class)
		}
		if first, why := ProseLedCommandWhy(r.Command); why != "" {
			what := "first span "
			if why == ShellCommentMarkedWhy || why == ShellNoOpMarkedWhy {
				what = "marked command "
			}
			row.ProseLed = what + strings.ReplaceAll(first, "|", "\\|") + " is " + why
		}
		rows = append(rows, row)
	})
	return rows
}

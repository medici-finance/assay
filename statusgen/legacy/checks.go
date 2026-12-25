package legacy

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
)

// verifyRow is a check with the cell text an Evidence row is compared to.
type verifyRow struct {
	fact.Check
	command string // the command, or the question itself when nothing is runnable
	cell    string // the Command cell as written; "" when the row is damaged
	line    int
	exit    bool // the whole check is one command that must exit 0
	echo    *echo
}

// echo is what a check printed of its command's exit code, where the script itself always
// exits 0: an old pass says something only when it shows that code.
type echo struct{ label, code string } // code is empty when any but 0 passes

// oneNumber settles a cell that asks for a number and for at least another one. One command has
// one output, so the second is about something else and stays text; of several commands nobody
// can say which printed what.
func oneNumber(run string, expect []fact.Expect) []fact.Expect {
	least := func(x fact.Expect) bool { return x.Kind == "stdout" && x.Op == ">=" }
	if !slices.ContainsFunc(expect, least) || !slices.ContainsFunc(expect, func(x fact.Expect) bool { return x.Kind == "stdout" && x.Op == "==" }) {
		return expect
	}
	_, label, shows := needs.Shown(run)
	if shows && label == "" || needs.Single(run) && !slices.Contains(expect, fact.Expect{Kind: "stdout", Op: "=="}) {
		return slices.DeleteFunc(expect, least)
	}
	return nil
}

// echoed drops the last echo of an exit code from a check that is judged by one, so that the
// command itself decides. Where a matcher reads the echoed line the script stays as it is.
func (v *verifyRow) echoed() {
	bare, label, ok := needs.Shown(v.Run)
	if !ok || v.Class == "model" || v.Class == "human" {
		return
	}
	i := slices.IndexFunc(v.Expect, func(x fact.Expect) bool { return x.Kind == "exit" && x.Op != "unknown" })
	switch n := len(v.Expect); {
	case i < 0 && n == 1 && label == "" && v.Expect[0].Kind == "stdout" && v.Expect[0].Op == "==" && isNumber(v.Expect[0].Value):
		v.Expect[0].Kind, i = "exit", 0 // the one thing it prints for the reader is the code
	case i < 0, slices.ContainsFunc(v.Expect, func(x fact.Expect) bool { return x.Kind != "exit" && x.Op != "excludes" && codeRe.MatchString(x.Value) }):
		return
	}
	v.Run, v.echo = bare, &echo{label: label}
	if v.Expect[i].Op == "==" {
		v.echo.code = v.Expect[i].Value
	}
}

var codeRe = regexp.MustCompile(`(?i)^(?:(?:exit|rc|status|code)\W*)?\d{1,3}$`)

// shown reports that a row recorded the code its check asks for.
func (e *echo) shown(output, text string) bool {
	if e.code != "" && output != "" {
		sum := sha256.Sum256([]byte(e.label + e.code + "\n"))
		if h := strings.TrimPrefix(output, "sha256:"); strings.HasPrefix(hex.EncodeToString(sum[:]), h) {
			return true
		}
	}
	for _, m := range printedRe.FindAllStringSubmatch(text, -1) {
		if n := m[1] + m[2]; n == e.code || e.code == "" && strings.Trim(n, "0") != "" {
			return true
		}
	}
	return false
}

// printedRe finds an exit code in what somebody wrote down of a run.
var printedRe = regexp.MustCompile("(?i)\\b(?:exit(?:s|ed)?|rc|code|status|prints?|printed|output|echo(?:es|ed)?)[\\s=:`\"*]*(\\d{1,3})\\b|^[\\s`*]*(\\d{1,3})(?:[\\s`*]*$|[`*,;])")

var classes = map[string]string{
	"": "host", "check": "host", "check:ci": "ci", "check:cluster": "cluster",
	"gate:model": "model", "gate:human": "human",
}

// Obligations are the tags a check may have, besides the shell it is written for.
func Obligations() []string {
	return []string{"mutation", "flow", "dereference", "neighbour", "risk-bearing"}
}

// checkColumns have a field of their own; any other column is text for a person.
var checkColumns = []string{"#", "command", "expect", "class", "env", "shell"}

// readChecks turns every Command/Expect table of a Verify section into checks.
func readChecks(lines []string) (out []verifyRow, tables []table, prob []string) {
	seen := map[string]bool{}
	for i := 0; i < len(lines); i++ {
		t, ok := readTable(lines, i)
		if !ok {
			continue
		}
		i = t.to - 1
		cmd := t.col("command")
		if cmd < 0 || t.col("expect") < 0 {
			continue
		}
		tables = append(tables, t)
		for n, r := range t.rows {
			id := strings.Trim(r.at(t.col("#")), "`*_ ")
			if id == "" {
				id = strconv.Itoa(n + 1)
			}
			if seen[id] {
				prob = append(prob, Hidden+": row "+id+" appears twice in the Verify section, and only the first is a check; give the second a number of its own")
				continue
			}
			seen[id] = true
			v := verifyRow{line: r.line}
			v.ID = id
			if len(r.cells) > len(t.head) {
				// A bare pipe cut a cell in two: a piece of a command must never run or bind.
				prob = append(prob, "verify-width: row "+id+" has more cells than its header")
				v.Class, v.Target = "host", strings.TrimSpace(lines[r.line])
				out = append(out, v)
				continue
			}
			classCell := strings.ToLower(strings.Trim(r.at(t.col("class")), "`*_ "))
			bad := v.setClass(classCell, strings.Trim(r.at(t.col("env")), "`*_ "))
			if bad != "" {
				prob = append(prob, "verify-class: row "+id+" has the unknown class word "+strconv.Quote(bad))
			}
			v.cell = unescape(r.at(cmd))
			if forHuman(v.cell) {
				v.Class = "human"
			}
			judged := v.Class == "model" || v.Class == "human"
			run, rest := command(r.at(cmd), judged)
			expect, left := matchers(r.at(t.col("expect")))
			if run != "" {
				expect = oneNumber(unescape(run), expect)
				v.Run, v.command = unescape(run), unescape(run)
				v.Text = join(rest, wording(r.at(t.col("expect")), left, expect))
			} else {
				// Nothing to run: what is judged is the question, so it is hashed.
				v.Target, v.command = unescape(r.at(cmd)), unescape(r.at(cmd))
				v.Text = wording(r.at(t.col("expect")), left, expect)
			}
			v.Expect = expect
			for i, h := range t.head {
				if !slices.Contains(checkColumns, h) {
					v.Text = join(v.Text, unescape(r.at(i)))
				}
			}
			v.exit = !judged && run != "" && rest == "" && len(expect) == 1 && expect[0] == fact.Expect{Kind: "exit", Op: "==", Value: "0"} &&
				onlyExit(r.at(t.col("expect")))
			if v.echoed(); v.Run != "" && len(v.Expect) == 1 && v.Expect[0] == (fact.Expect{Kind: "exit", Op: "==", Value: "0"}) && needs.Hides(v.Run) {
				prob = append(prob, "verify-always-passes: the command of row "+id+" exits 0 whatever happens, and the check asks for nothing else")
				v.Expect, v.Text = nil, join(rest, unescape(r.at(t.col("expect"))))
			}
			if risky(r.at(cmd)+" "+r.at(t.col("expect"))) && !slices.Contains(v.Tags, "risk-bearing") {
				v.Tags = append(v.Tags, "risk-bearing")
			}
			if sh := strings.Trim(r.at(t.col("shell")), "`*_ "); sh != "" && sh != "sh" {
				v.Tags = append(v.Tags, "shell:"+sh)
			}
			out = append(out, v)
		}
	}
	return out, tables, prob
}

var checkIDRe = regexp.MustCompile(`^(?i)#?r?[0-9]+[a-z]?$`)

// unplaced names what stands in a Verify section like a check and is in none of its check tables.
// A map beside them, such as failure modes and what catches each, is no check.
func unplaced(lines []string, tables []table) (out []string) {
	for i := 0; i < len(lines); i++ {
		if n := slices.IndexFunc(tables, func(t table) bool { return t.from == i }); n >= 0 {
			i = tables[n].to - 1
			continue
		}
		if t, ok := readTable(lines, i); ok {
			if t.col("command", "expect", "expected", "#") >= 0 || len(t.head) > 0 && checkIDRe.MatchString(t.head[0]) {
				out = append(out, "the table with the header "+strconv.Quote(strings.TrimSpace(lines[i])))
			}
			i = t.to - 1
			continue
		}
		first, _, piped := strings.Cut(lines[i], "|")
		if isTableLine(lines[i]) || piped && checkIDRe.MatchString(strings.Trim(first, "`*_ \t")) {
			out = append(out, "the row "+strconv.Quote(strings.TrimSpace(lines[i])))
		}
	}
	return out
}

// Unseen lists what may keep checks of a brief from being seen at all.
func Unseen(body string) (out []string) {
	for _, p := range read(Input{Body: strings.ReplaceAll(body, "\r\n", "\n")}).prob {
		if why, ok := strings.CutPrefix(p, Hidden+": "); ok {
			out = append(out, why)
		}
	}
	return out
}

// wording is what a person must still read of an Expect cell: what no matcher covers, and the
// whole cell when a matcher took words that it does not repeat.
func wording(cell, left string, expect []fact.Expect) string {
	have := map[string]int{}
	for _, x := range expect {
		count(have, x.Kind+" "+x.Value, 1)
	}
	count(have, left, 1)
	count(have, unescape(cell), -1)
	for _, n := range have {
		if n < 0 {
			return unescape(cell)
		}
	}
	return left
}

// onlyExit reports a cell with no words but those that say a command exits 0.
func onlyExit(cell string) bool {
	zero := false
	for w := range strings.FieldsFuncSeq(strings.ToLower(cell), func(r rune) bool { return strings.ContainsRune(" \t`*_()=:.,;", r) }) {
		switch w {
		case "0":
			zero = true
		case "exit", "exits", "exited", "code", "status", "rc":
		default:
			return false
		}
	}
	return zero
}

func count(have map[string]int, s string, by int) {
	for w := range strings.FieldsFuncSeq(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		have[w] += by
	}
}

func join(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), "\n")
}

// setClass reads `<class> +tag +tag`; it returns a class it does not know. An unknown
// tag stays among the tags, where a rule finds it.
func (v *verifyRow) setClass(cell, env string) (bad string) {
	words := strings.Fields(cell)
	class := ""
	if len(words) > 0 && !strings.HasPrefix(words[0], "+") {
		class, words = words[0], words[1:]
	}
	known := false
	if v.Class, known = classes[class]; !known {
		v.Class, bad = class, class
	}
	if kind, _, named := strings.Cut(strings.ToLower(env), ":"); named && v.Class == "host" && (kind == "service" || kind == "cluster") {
		v.Class = kind
	}
	v.Env = env
	for _, w := range words {
		v.Tags = append(v.Tags, strings.TrimPrefix(w, "+"))
	}
	return bad
}

var (
	notCommands = map[string]bool{
		".go": true, ".md": true, ".yaml": true, ".yml": true, ".json": true, ".jsonl": true, ".toml": true,
		".txt": true, ".mod": true, ".sum": true, ".ts": true, ".tsx": true, ".js": true, ".html": true,
		".css": true, ".csv": true, ".lock": true, ".xml": true, ".proto": true, ".rs": true, ".tf": true,
		".svg": true, ".png": true, ".pdf": true,
	}
	identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*(\(\))?$`)
)

var humanRe = regexp.MustCompile(`(?i)(?:^|[(,] ?)gate: ?human\b|\(human[,)]`)

// forHuman reports a cell whose opening label, not its text, reserves the check for a person.
func forHuman(cell string) bool {
	label, bold := strings.CutPrefix(cell, "**")
	end := "**"
	if !bold {
		if end = ")"; !strings.HasPrefix(cell, "(") {
			end = " "
		}
	}
	if i := strings.Index(label, end); i >= 0 {
		label = label[:i+len(end)]
	}
	return humanRe.MatchString(label)
}

// risky reports one of the words that say a check acts on something real.
func risky(s string) bool {
	s = strings.ToLower(s)
	for _, w := range []string{"risk-bearing", "live", "mutating", "end-to-end"} {
		for from := 0; ; {
			i := strings.Index(s[from:], w)
			if i < 0 {
				break
			}
			i += from
			from = i + len(w)
			if (i == 0 || !wordByte(s[i-1])) && (from == len(s) || !wordByte(s[from])) {
				return true
			}
		}
	}
	return false
}

func wordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// command lifts the one command a cell names, and the words around it. A cell
// that names several, or only mentions one in prose, has no command.
func command(cell string, judged bool) (run, rest string) {
	run, rest = lift(cell, judged)
	if run != briefdoc.VerifyCommand(cell) { // the desk tools, or a reader of the page, would take another
		return "", ""
	}
	return run, rest
}

func lift(cell string, judged bool) (run, rest string) {
	ss := spans(cell)
	if len(ss) == 0 {
		if judged || strings.ContainsAny(cell, "`<") || !plainCommand(cell) {
			return "", ""
		}
		return cell, ""
	}
	pick := -1
	for i, s := range ss {
		if c, ok := strings.CutPrefix(s.text, "cmd:"); ok && strings.TrimSpace(c) != "" {
			pick, ss[i].text = i, strings.TrimSpace(c)
			break
		}
	}
	if pick < 0 {
		if s := ss[0]; mention(s.text, len(ss) == 1 && strings.TrimSpace(cell[:s.from]+cell[s.to:]) == "") {
			return "", ""
		}
		for _, s := range ss[1:] {
			if !strings.HasPrefix(s.text, "#") && (strings.ContainsAny(s.text, " \t") || !notCommands[path.Ext(s.text)]) {
				return "", ""
			}
		}
		pick = 0
	}
	s := ss[pick]
	before, after := strings.TrimSpace(cell[:s.from]), strings.TrimSpace(cell[s.to:])
	marked := strings.HasPrefix(strings.TrimLeft(cell[s.from:], "` "), "cmd:")
	if inert(s.text) || before+after != "" && !marked && quotes(s.text, before) {
		return "", ""
	}
	if before != "" && after != "" {
		return s.text, before + " [command] " + after
	}
	return s.text, before + after
}

// quotes reports a span that a sentence only names. One word is a command there when it opens
// the cell and is the path of a script; more words are one unless the first cannot be a program.
func quotes(s, before string) bool {
	if strings.ContainsAny(s, " \t") {
		w := strings.Fields(s)[0]
		return w[0] == '<' || w[0] == '-' || strings.ToUpper(w[:1]) == w[:1] && identRe.MatchString(w) && w[0] != '_'
	}
	return before != "" || !strings.Contains(s, "/") || !slices.Contains([]string{".sh", ".bash", ".ps1", ".py"}, path.Ext(s))
}

// inert is a comment or a no-op: it exits 0 and measures nothing.
func inert(c string) bool {
	return c == "" || c[0] == '#' || strings.HasPrefix(c, "::") || (c == ":" || strings.HasPrefix(c, ": ")) && !strings.ContainsAny(c, ";&|")
}

// mention reports a first span that names a thing rather than runs one.
func mention(s string, alone bool) bool {
	if alone || strings.ContainsAny(s, " \t") {
		return false
	}
	ext := strings.ToLower(path.Ext(s))
	return s == "cmd:" || notCommands[ext] || s[0] == '.' && !strings.HasPrefix(s, "./") && !strings.HasPrefix(s, "../") ||
		strings.Contains(s, "/") && ext == "" && !strings.ContainsAny(s[:1], "./~$") ||
		identRe.MatchString(s) && (strings.ToLower(s) != s || strings.HasSuffix(s, "()"))
}

// plainCommand accepts an unquoted cell only when it is shaped like a shell line.
func plainCommand(cell string) bool {
	w := strings.Fields(cell)
	if len(w) == 0 || strings.ToLower(w[0]) != w[0] {
		return false
	}
	return strings.ContainsAny(cell, "|&=$") || strings.Contains(w[0], "/") || len(w) > 1 && strings.HasPrefix(w[len(w)-1], "-") ||
		slices.ContainsFunc(w[1:], func(s string) bool { return strings.HasPrefix(s, "-") && len(s) > 1 || strings.HasPrefix(s, "./") })
}

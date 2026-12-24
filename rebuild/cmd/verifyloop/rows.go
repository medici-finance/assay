package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

var ruleLine = regexp.MustCompile(`^\s*\|?\s*-{2,}`)

// table gives the rows under the first header that has all the named columns. Each row reads a cell by its column.
func table(lines []string, columns ...string) (rows []func(column string) string) {
	piped := func(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "|") }
	cells := func(line string) []string {
		out := briefdoc.PipeCells(strings.TrimPrefix(strings.TrimSpace(line), "|"))
		if n := len(out) - 1; n > 0 && out[n] == "" {
			out = out[:n]
		}
		return out
	}
header:
	for i, line := range lines {
		if !piped(line) {
			continue
		}
		index := map[string]int{}
		for j, c := range cells(line) {
			index[strings.ToLower(strings.TrimSpace(c))] = j
		}
		for _, c := range columns {
			if _, ok := index[c]; !ok {
				continue header
			}
		}
		for _, line := range lines[i+1:] {
			if !piped(line) {
				break
			}
			row := cells(line)
			if ruleLine.MatchString(line) {
				row = nil
			}
			rows = append(rows, func(column string) string {
				if j, ok := index[column]; ok && j < len(row) {
					return strings.TrimSpace(row[j])
				}
				return ""
			})
		}
		return rows
	}
	return nil
}

// verifyRow is one row of a Verify table. first is the line right under the header, which only a table without a rule has.
type verifyRow struct {
	id      string
	number  int
	numeric bool
	class   string
	cell    string
	first   bool
}

func verifyRows(section string) (rows []verifyRow) {
	for i, cell := range table(strings.Split(section, "\n"), "#", "command") {
		r := verifyRow{id: cell("#"), class: cell("class"), cell: cell("command"), first: i == 0}
		n, err := strconv.Atoi(r.id)
		if r.number, r.numeric = n, err == nil; r.id == "" {
			continue
		}
		if r.class == "" {
			r.class = "check"
		}
		rows = append(rows, r)
	}
	return rows
}

func below(rows []verifyRow) []verifyRow {
	if len(rows) > 0 && rows[0].first {
		return rows[1:]
	}
	return rows
}

func (r verifyRow) byRunner() bool { return r.numeric && (r.class == "check" || r.class == "check:ci") }

func (r verifyRow) command() string {
	return strings.ReplaceAll(briefdoc.VerifyCommand(r.cell), `\|`, "|")
}

const (
	markedComment = "the `cmd:`-marked command is only a shell comment, so it runs nothing; replace it with the command that performs the check"
	plainComment  = "the Verify command is a shell comment (an inline heading such as `## Coverage` lifts as one), so it runs nothing; " +
		"mark the real command with a `cmd:` code span, or keep the row a manual procedure with its evidence"
	noOp = "the Verify command is a shell no-op (`:` or a cmd.exe REM / `::` remark), so it exits 0 having checked nothing; " +
		"replace the no-op with the command that performs the check"
	noCommand = "the Verify command cell needs a visible, unambiguous command"
)

// refused says why the row's command may not run: it would check nothing, or it is no command at all.
func (r verifyRow) refused() string {
	marked, lifted := len(briefdoc.MarkedCommands(r.cell)) > 0, briefdoc.VerifyCommand(r.cell)
	prose := ""
	if !marked {
		prose = briefdoc.ProseLedMention(r.cell)
	}
	command := r.command()
	switch {
	case marked && briefdoc.ShellCommentOnly(lifted):
		return markedComment
	case briefdoc.ShellCommentOnly(lifted):
		return plainComment
	case briefdoc.ShellNoOp(lifted):
		return noOp
	case prose != "":
		return "the first code span is " + prose + ", not a command; mark the command with a `cmd:` code span"
	case strings.TrimSpace(command) == "":
		return noCommand
	case briefdoc.ShellCommentOnly(command):
		return plainComment
	case briefdoc.ShellNoOp(command):
		return noOp
	}
	return ""
}

// plainSection is what stands under exactly "## Verify".
func plainSection(brief string) string {
	var out []string
	in := false
	for line := range strings.SplitSeq(brief, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case !in:
			in = t == "## Verify"
		case strings.HasPrefix(t, "## "):
			return strings.Join(out, "\n")
		default:
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// planRows are the rows as the plan sees them, by any identity.
func planRows(brief string) []verifyRow {
	return below(verifyRows(briefdoc.Section(brief, "Verify", true)))
}

func rowIDs(rows []verifyRow) (ids []outcome.RowID) {
	for _, r := range rows {
		ids = append(ids, outcome.RowID(r.id))
	}
	return ids
}

// lanes tell by the words of a command where it can only run. A phrase of words only counts between word boundaries.
var lanes = []struct {
	lane    string
	words   bool
	phrases []string
}{
	{"cluster", false, []string{"kubectl", "live cluster", "against the cluster", "external cluster"}},
	{"online", false, []string{"online lane", "online verify lane", "pod verify lane", "pod/online verify lane", "console-external-verify",
		"external-verify", "external hand-off", "hand-off to the online", "hand-off to the pod", "offline→pod", "offline->pod",
		"crane ", "from the registry", "registry digest", "registry manifest"}},
	{"live-session", false, []string{"live session", "live-session"}},
	{"online", true, []string{"docker pull", "docker push", "docker login"}},
}

func (r verifyRow) lane() string {
	cell := strings.ToLower(r.cell)
	for _, l := range lanes {
		for _, p := range l.phrases {
			if strings.Contains(cell, p) && (!l.words || hasWords(cell, p)) {
				return l.lane
			}
		}
	}
	return ""
}

func hasWords(s, phrase string) bool {
	word := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	for from := 0; ; {
		i := strings.Index(s[from:], phrase)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(phrase)
		before, _ := utf8.DecodeLastRuneInString(s[:start])
		after, _ := utf8.DecodeRuneInString(s[end:])
		if (start == 0 || !word(before)) && (end == len(s) || !word(after)) {
			return true
		}
		from = start + 1
	}
}

var windows = []string{"shadow window", "shadow clock", "dated capture trees", "observation window", "accrual window", "window accrues",
	"window has accrued", "window has elapsed", "window elapses", "window elapsed", "window not yet elapsed", "accrual period", "observation period"}

const awaitsWindow = "longitudinal: Verify exit criteria depend on an observation/accrual window (derived from the brief's Verify rows) — " +
	"add an explicit `blocked-until:` marker to state the date/condition"

func (r verifyRow) windowed() bool {
	cell := strings.ToLower(r.cell)
	for _, w := range windows {
		if strings.Contains(cell, w) {
			return true
		}
	}
	return false
}

func (r verifyRow) online(lane string) string { return fmt.Sprintf("%s: online lane (%s)", r.id, lane) }

// held tells which rows cannot run offline now. When none can, lane and window say what the whole brief waits for.
func held(rows []verifyRow) (deferred, lane string, window bool) {
	var notes []string
	for _, r := range rows {
		l, w := r.lane(), r.windowed()
		if l != "" {
			notes = append(notes, r.online(l))
		} else if w {
			notes = append(notes, r.id+": longitudinal window")
		}
		if lane == "" {
			lane = l
		}
		window = window || w
	}
	if len(notes) < len(rows) {
		return strings.Join(notes, "; "), "", false
	}
	return "", lane, window
}

// onlineResidual names the rows that Evidence without a decision could not check, when all of them are online rows.
func onlineResidual(evidence string, rows []verifyRow) string {
	online := map[string]string{}
	for _, r := range rows {
		if l := r.lane(); l != "" {
			online[briefdoc.NormalizeRowID(r.id)] = r.online(l)
		}
	}
	if len(online) == 0 {
		return ""
	}
	var notes []string
	offline, seen := false, map[string]bool{}
	briefdoc.WalkVerdictLines(evidence, func(line string, _ []briefdoc.Verdict) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") || !strings.Contains(strings.ToLower(line), "could-not-check") {
			return
		}
		id := ""
		for _, c := range briefdoc.SplitRowEscaped(line) {
			if c = strings.TrimSpace(c); c != "" {
				id = briefdoc.NormalizeRowID(c)
				break
			}
		}
		if note, ok := online[id]; !ok {
			offline = true
		} else if !seen[id] {
			seen[id] = true
			notes = append(notes, note)
		}
	})
	if offline {
		return ""
	}
	return strings.Join(notes, "; ")
}

package evidence

import (
	"slices"
	"strings"
	"time"
	"unicode"
)

// visible drops the comments of a text and says which line of it each line left began on.
func visible(s string) (lines []string, from []int) {
	var out strings.Builder
	at, line := 0, 0
	from = []int{0}
	for _, m := range append(comment.FindAllStringIndex(s, -1), []int{len(s), len(s)}) {
		out.WriteString(s[at:m[0]])
		for range strings.Count(s[at:m[0]], "\n") {
			line++
			from = append(from, line)
		}
		line += strings.Count(s[m[0]:m[1]], "\n")
		at = m[1]
	}
	return strings.Split(out.String(), "\n"), from
}

func visibleSection(content []byte) (lines []string, from []int) {
	all := strings.Split(string(content), "\n")
	start, end, ok := section(all)
	if !ok {
		return nil, nil
	}
	lines, from = visible(strings.Join(all[start:end], "\n"))
	for i := range from {
		from[i] += start
	}
	return lines, from
}

// CheckAttribution refuses an execution row that content adds to base without a date and a runner of its own.
func CheckAttribution(content, base []byte) error {
	type landed struct{ header, line string }
	known := map[landed]int{}
	header := ""
	old, _ := visibleSection(base)
	for i := 0; i < len(old); i++ {
		if !strings.HasPrefix(strings.TrimSpace(old[i]), "|") {
			header = ""
		} else if i+1 < len(old) && isSeparator(old[i+1]) {
			header = strings.TrimSpace(old[i])
			i++
		} else {
			known[landed{header, old[i]}]++
		}
	}
	date, runner, columns := -1, -1, 0
	execution, fenced := false, false
	header = ""
	lines, from := visibleSection(content)
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fenced, execution = !fenced, false
			continue
		}
		if fenced {
			continue
		}
		if !strings.HasPrefix(line, "|") {
			execution = false
			continue
		}
		if isSeparator(line) {
			continue
		}
		row := texts(lines[i])
		if i+1 < len(lines) && isSeparator(lines[i+1]) {
			date, runner, columns, header = -1, -1, len(row), line
			for j, c := range row {
				switch strings.ToLower(c) {
				case "date":
					date = j
				case "runner":
					runner = j
				}
			}
			execution = slices.ContainsFunc(row, ofExecution)
			i++
			continue
		}
		if was := (landed{header, lines[i]}); known[was] > 0 {
			known[was]--
			continue
		}
		if !execution {
			continue
		}
		paired := date >= 0 && runner == date+1
		if paired && len(row) != columns {
			return refuse("added Evidence execution row at line %d of the landed brief (a fragment is read merged into it) has %d cells under a "+
				"header of %d — a different count (an unescaped | inside a cell, so write \\| for a literal pipe, or an extra or a missing cell) "+
				"shifts the columns, so Date and Runner cannot be read where the header puts them — nothing was written", from[i]+1, len(row), columns)
		}
		if paired {
			_, err := time.Parse("2006-01-02", row[date])
			paired = err == nil && namesRunner(row[runner])
		}
		if !paired {
			return refuse("added Evidence execution row at line %d of the landed brief (a fragment is read merged into it) needs separate Date "+
				"(YYYY-MM-DD) and Runner cells, including blocked/unrun and supplemental observations; recover attribution from this run's records "+
				"or rerun, never infer it from the landing actor — nothing was written", from[i]+1)
		}
	}
	return nil
}

// ofExecution reports a column that only a row about something that ran has.
func ofExecution(name string) bool {
	name = strings.ToLower(strings.TrimSpace(strings.Trim(withoutInvisible(name), "`*_ ")))
	if slices.Contains([]string{"cmd", "check", "checks", "actual"}, name) {
		return true
	}
	return slices.ContainsFunc([]string{"command", "exit", "output", "observed", "result", "outcome", "acceptance result"},
		func(prefix string) bool { return strings.HasPrefix(name, prefix) })
}

func withoutInvisible(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.In(r, unicode.Cf, unicode.Mn, unicode.Me) || strings.ContainsRune("\u3164\u115F\u1160\uFFA0\u2800", r) {
			return -1
		}
		return r
	}, s)
}

func namesRunner(cell string) bool {
	if slices.Contains([]string{"", "—", "-", "–"}, strings.Trim(withoutInvisible(cell), "`*_")) {
		return false
	}
	name := strings.TrimSpace(strings.Trim(cell, "`*_"))
	placeholders := []string{"unknown-runner", "unknown", "n/a", "na", "tbd", "todo", "none", "?", "??"}
	return !slices.Contains(placeholders, strings.ToLower(name)) && !strings.Contains(name, "<runner>")
}

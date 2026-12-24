package scan

import (
	"regexp"
	"strconv"
	"strings"
)

type DiffSide string

const (
	DiffAdded   DiffSide = "added"
	DiffRemoved DiffSide = "removed"
	DiffContext DiffSide = "context"
)

// DiffLineRef says where one line of a stripped diff stands in its file. FileLine is 0 when unknown.
type DiffLineRef struct {
	Path     string
	Side     DiffSide
	FileLine int
	newFile  bool // the hunk header of a file the diff adds
}

// maxPlacedLine bounds the padding a hostile hunk header could ask for.
const maxPlacedLine = 200000

var reHunkHeader = regexp.MustCompile(`^@@ -[0-9]+(?:,[0-9]+)? \+[0-9]+(?:,[0-9]+)? @@`)

// DiffLineIndex drops the file headers and the leading +, - and space of a git diff, and says what each line left is.
func DiffLineIndex(diff string) (stripped string, refs []DiffLineRef) {
	var kept []string
	var header, git, added, noBase bool
	var oldPath, newPath string
	var oldLine, newLine int
	ref := func(side DiffSide, path, other string, lines ...*int) DiffLineRef {
		r := DiffLineRef{Path: first(path, other), Side: side}
		if n := *lines[0]; n >= 1 && n <= maxPlacedLine {
			r.FileLine = n
		}
		for _, n := range lines {
			if *n > 0 {
				*n++
			}
		}
		return r
	}
	side := func(line, marker, prefix string) string {
		p := strings.TrimPrefix(line, marker)
		if p == "/dev/null" {
			return ""
		}
		return strings.TrimPrefix(p, prefix)
	}
	for line := range strings.SplitSeq(diff, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			header, git, added, noBase = true, true, false, false
			oldPath, newPath, oldLine, newLine = "", "", 0, 0
			continue
		}
		header = header && !strings.HasPrefix(line, "@@ ")
		if header {
			switch {
			case strings.HasPrefix(line, "new file mode "):
				added = true
			case strings.HasPrefix(line, "--- "):
				noBase, oldPath = line == "--- /dev/null", side(line, "--- ", "a/")
			case strings.HasPrefix(line, "+++ "):
				newPath = side(line, "+++ ", "b/")
			}
			continue
		}
		var r DiffLineRef
		switch {
		case !git:
		case strings.HasPrefix(line, "@@ "):
			r.Path, oldLine, newLine = newPath, 0, 0
			if m := reHunkHeader.FindString(line); m != "" {
				line, oldLine, newLine = m, hunkStart(m, " -"), hunkStart(m, " +")
				r.newFile = added && noBase && newPath != ""
			}
			added = false
		case strings.HasPrefix(line, "+"):
			r, line = ref(DiffAdded, newPath, oldPath, &newLine), line[1:]
		case strings.HasPrefix(line, "-"):
			r, line = ref(DiffRemoved, oldPath, newPath, &oldLine), line[1:]
		case strings.HasPrefix(line, " "):
			r, line = ref(DiffContext, newPath, oldPath, &newLine, &oldLine), line[1:]
		default:
			r.Path = first(newPath, oldPath)
		}
		kept, refs = append(kept, line), append(refs, r)
	}
	return strings.Join(kept, "\n"), refs
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func hunkStart(header, sign string) int {
	_, rest, ok := strings.Cut(header, sign)
	if !ok {
		return 0
	}
	if end := strings.IndexAny(rest, ", "); end >= 0 {
		rest = rest[:end]
	}
	n, err := strconv.Atoi(rest)
	if err != nil {
		return 0
	}
	return n
}

// FileAdditions is what a diff adds to one file. Each added line stands on its own line number.
type FileAdditions struct {
	Path string
	New  bool
	Text string
}

func AddedLinesByFile(diff string) (out []FileAdditions) {
	var cur FileAdditions
	var lines, overflow []string
	open, hunk, next := false, false, 0
	flush := func() {
		cur.Text = strings.Join(append(lines, overflow...), "\n")
		if cur.Path != "" && (cur.New || strings.TrimSpace(cur.Text) != "") {
			out = append(out, cur)
		}
		cur, lines, overflow, hunk = FileAdditions{}, nil, nil, false
	}
	for line := range strings.SplitSeq(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
			open = true
		case !open:
		case !hunk && line == "+++ /dev/null":
			cur.Path = ""
		case !hunk && strings.HasPrefix(line, "+++ "):
			cur.Path = strings.TrimPrefix(line[4:], "b/")
		case !hunk && (strings.HasPrefix(line, "new file mode") || strings.HasPrefix(line, "rename to ")):
			cur.New = true
		case strings.HasPrefix(line, "@@"):
			hunk, next = true, hunkStart(line, " +")
		case hunk && strings.HasPrefix(line, "+") && cur.Path != "":
			if next >= 1 && next <= maxPlacedLine && len(lines) < next {
				lines = append(append(lines, make([]string, next-1-len(lines))...), line[1:])
			} else {
				overflow = append(overflow, line[1:])
			}
			next++
		case hunk && strings.HasPrefix(line, " "):
			next++
		}
	}
	flush()
	return out
}

// previousLine returns the line of the file that stands just above the scanned text's line at an offset.
type previousLine func(raw string, at int) string

// atLine counts lines as it goes: the offsets it is asked about only grow.
func atLine(above func(line int, raw string) string) previousLine {
	line, cursor := 0, 0
	return func(raw string, at int) string {
		line += strings.Count(raw[cursor:at], "\n")
		cursor = at
		return above(line, raw)
	}
}

func previousInDiff(refs []DiffLineRef) previousLine {
	return atLine(func(i int, raw string) string {
		if i <= 0 || i >= len(refs) || refs[i].Path == "" || refs[i].Side == "" || refs[i].FileLine < 2 {
			return ""
		}
		at := refs[i]
		for j := i - 1; j >= 0; j-- {
			above := refs[j]
			if above.Path == at.Path && above.FileLine >= 1 && above.Side == DiffRemoved && at.Side != DiffRemoved {
				continue
			}
			if above.Path == at.Path && above.Side != "" && above.FileLine >= 1 && above.FileLine+1 == at.FileLine &&
				(at.Side == DiffRemoved) == (above.Side == DiffRemoved) {
				return strings.Split(raw, "\n")[j]
			}
			break
		}
		return ""
	})
}

func previousInFile(source string) previousLine {
	var file, added []string
	return atLine(func(i int, raw string) string {
		if source == "" {
			return ""
		}
		if file == nil {
			file, added = strings.Split(source, "\n"), strings.Split(raw, "\n")
		}
		if i > 0 && i < len(file) && i < len(added) && file[i] == added[i] {
			return file[i-1]
		}
		return ""
	})
}

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/loop"
)

// row is a brief on the board.
type row struct {
	stream, num, title string
	status             string // from the stream's own board, "" when that does not say
	next               string
	brief              brief
}

func (r row) id() string { return r.stream + "/" + r.num }

// brief is what the plan needs of a brief's file. path is "" when there is none.
type brief struct {
	path, effort, execTier, gate string
	scopes                       loop.Scoped
}

var (
	open      = []string{"todo", "in-progress"}
	delivered = []string{"implemented", "verified"}
)

func in(status string, set []string) bool {
	return slices.Contains(set, strings.ToLower(strings.TrimSpace(status)))
}

// section is a table of STATUS.md that work is taken from.
type section struct {
	name     string
	heading  func(line string) (heading, wanted bool)
	statuses []string // those its rows may still have on their own board
	stale    string
}

func headed(line, title string) (heading, wanted bool) {
	return strings.HasPrefix(line, "## "), strings.EqualFold(line, title)
}

var (
	nextUp = section{"Next-up", func(line string) (bool, bool) { return headed(line, "## Next up") }, open,
		"not todo/in-progress (the Next-up table lagged"}
	awaitingRework = section{"Awaiting-implementer-rework", func(line string) (bool, bool) {
		if name, ok := strings.CutPrefix(line, "### "); ok {
			return true, strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), "awaiting implementer rework")
		}
		return strings.HasPrefix(line, "## "), false
	}, delivered, "no longer awaiting implementer rework (the rework section lagged"}
)

func note(format string, a ...any) { fmt.Fprintf(os.Stderr, "fanoutloop: "+format+"\n", a...) }

// mainFile reads a file at origin/main, or else from the working tree.
func (q *queue) mainFile(rel, stale string) (string, error) {
	show := exec.Command("git", "-C", q.root, "show", "refs/remotes/origin/main:"+rel)
	show.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat")
	if out, err := show.Output(); err == nil {
		return string(out), nil
	}
	b, err := os.ReadFile(filepath.Join(q.root, filepath.FromSlash(rel)))
	if err != nil {
		return "", err
	}
	note("NOTE: could not read %s from refs/remotes/origin/main under %s — falling back to the working-tree %s, which may be stale (#1674)",
		rel, q.root, stale)
	return string(b), nil
}

var briefCell = regexp.MustCompile(`^\s*(\S+)\s*(?:—|-)\s*(.*)$`)

// rows reads a section of the board. A row whose own board has moved on is dropped with a note.
func (q *queue) rows(s section) (rows []row, err error) {
	status, err := q.mainFile("STATUS.md", "STATUS.md")
	if err != nil {
		return nil, err
	}
	live := q.liveStatus()
	for _, cells := range table(status, s.heading) {
		r := row{stream: cells["stream"]}
		if r.stream == "" || cells["brief"] == "" {
			continue
		}
		if s.name == nextUp.name {
			m := briefCell.FindStringSubmatch(cells["brief"])
			if m == nil {
				continue
			}
			r.num, r.title = m[1], strings.TrimSpace(m[2])
		} else {
			r.num, r.status, r.next = strings.Fields(cells["brief"])[0], cells["status"], cells["next act"]
		}
		if now, ok := live(r); ok {
			if !in(now, s.statuses) {
				note("NOTE: dropping %s from %s — its own README Status cell reads %q, %s the row's live status, #1028)", r.id(), s.name, now, s.stale)
				continue
			}
			r.status = now
		}
		r.brief = readBrief(q.root, r.stream, r.num)
		rows = append(rows, r)
	}
	return rows, nil
}

// liveStatus looks rows up on the boards of their streams, and reads each board once.
func (q *queue) liveStatus() func(row) (string, bool) {
	boards := map[string][]map[string]string{}
	return func(r row) (string, bool) {
		rows, seen := boards[r.stream]
		if !seen {
			if board, err := q.mainFile("docs/streams/"+r.stream+"/README.md", "file"); err == nil {
				rows = table(board, func(line string) (bool, bool) { return headed(line, "## Briefs") })
			}
			boards[r.stream] = rows
		}
		for _, cells := range rows {
			if strings.EqualFold(cells["#"], r.num) {
				return cells["status"], true
			}
		}
		return "", false
	}
}

var tableRule = regexp.MustCompile(`^\s*\|?\s*-{2,}`)

// table reads the rows below the wanted headings, by the names of their columns in lower case.
func table(text string, heading func(line string) (heading, wanted bool)) (rows []map[string]string) {
	var columns []string
	inside := false
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if is, wanted := heading(line); is {
			inside, columns = wanted, nil
			continue
		}
		if !inside || !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if columns == nil {
			for _, c := range cells {
				columns = append(columns, strings.ToLower(strings.TrimSpace(c)))
			}
			continue
		}
		if tableRule.MatchString(line) {
			continue
		}
		row := map[string]string{}
		for i, name := range columns {
			row[name] = ""
			if i < len(cells) {
				row[name] = strings.TrimSpace(cells[i])
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func briefFiles(root, stream, num string) []string {
	found, _ := filepath.Glob(filepath.Join(root, "docs", "streams", stream, "brief-"+num+"-*.md"))
	return found
}

func parseBrief(raw []byte) (briefdoc.Fields, error) {
	front, _, err := briefdoc.Split(string(raw))
	if err != nil {
		return briefdoc.Fields{}, err
	}
	return briefdoc.ParseFields(front)
}

// readBrief takes a brief it cannot parse for one with the strictest demands.
func readBrief(root, stream, num string) (b brief) {
	files := briefFiles(root, stream, num)
	if len(files) == 0 {
		return b
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		return b
	}
	if b.path, err = filepath.Rel(root, files[0]); err != nil {
		b.path = files[0]
	}
	b.scopes = loop.ScopesOf("", string(raw))
	f, err := parseBrief(raw)
	if err != nil {
		b.gate, b.execTier = "human", "strong"
		return b
	}
	b.effort, b.execTier, b.gate = f.Values["effort"], f.Values["exec-tier"], f.Values["gate"]
	return b
}

var leadingDate = regexp.MustCompile(`^\s*(\d{4}-\d{2}-\d{2})`)

// soleBrief reads a row's brief, if it has exactly one.
func (q *queue) soleBrief(r row) (briefdoc.Fields, bool) {
	files := briefFiles(q.root, r.stream, r.num)
	if len(files) != 1 {
		return briefdoc.Fields{}, false
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		return briefdoc.Fields{}, false
	}
	f, err := parseBrief(raw)
	return f, err == nil
}

package handoff

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// A patch is one file's unified diff. It applies exactly or not at all: no fuzz and no offsets.
type patch struct {
	oldPath, newPath string // "" for /dev/null
	hunks            []hunk
}

type hunk struct {
	oldStart, oldCount, newStart, newCount int
	lines                                  []string
	oldNoEOL                               bool
}

var hunkRe = regexp.MustCompile(`^@@ -([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@`)

func patchPath(header string) (string, error) {
	p, _, _ := strings.Cut(header[len("--- "):], "\t")
	switch {
	case p == "/dev/null":
		return "", nil
	case strings.HasPrefix(p, "a/") || strings.HasPrefix(p, "b/"):
		return p[2:], nil
	}
	return "", fmt.Errorf("path %q has no a/ or b/ prefix", p)
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func parsePatch(raw []byte) (*patch, error) {
	if len(raw) == 0 {
		return nil, errors.New("empty patch")
	}
	text, ended := strings.CutSuffix(string(raw), "\n")
	if !ended {
		return nil, errors.New("patch does not end with a newline")
	}
	lines, i := strings.Split(text, "\n"), 0
	for ; i < len(lines) && !strings.HasPrefix(lines[i], "--- "); i++ {
		if !hasAnyPrefix(lines[i], "diff --git ", "index ", "new file mode ", "deleted file mode ") {
			return nil, fmt.Errorf("line %d: unexpected %q before the file header", i+1, lines[i])
		}
	}
	if i+1 >= len(lines) || !strings.HasPrefix(lines[i+1], "+++ ") {
		return nil, errors.New("no ---/+++ file header")
	}
	p := &patch{}
	var err error
	if p.oldPath, err = patchPath(lines[i]); err == nil {
		p.newPath, err = patchPath(lines[i+1])
	}
	if err != nil {
		return nil, err
	}
	for i += 2; i < len(lines); {
		m := hunkRe.FindStringSubmatch(lines[i])
		if m == nil && hasAnyPrefix(lines[i], "--- ", "diff --git ") {
			return nil, fmt.Errorf("line %d: the patch touches more than one file", i+1)
		}
		if m == nil {
			return nil, fmt.Errorf("line %d: expected a hunk header, got %q", i+1, lines[i])
		}
		n := [4]int{0, 1, 0, 1}
		for j, s := range m[1:] {
			if s != "" {
				n[j], _ = strconv.Atoi(s)
			}
		}
		h := hunk{oldStart: n[0], oldCount: n[1], newStart: n[2], newCount: n[3]}
		olds, news := 0, 0
		for i++; i < len(lines) && (olds < h.oldCount || news < h.newCount || strings.HasPrefix(lines[i], `\`)); i++ {
			l := lines[i]
			switch {
			case strings.HasPrefix(l, `\`): // "\ No newline at end of file"
				if len(h.lines) == 0 {
					return nil, fmt.Errorf("line %d: no-newline marker before any hunk line", i+1)
				}
				h.oldNoEOL = h.oldNoEOL || h.lines[len(h.lines)-1][0] != '+'
				continue
			case !hasAnyPrefix(l, " ", "-", "+"):
				return nil, fmt.Errorf("line %d: hunk line %q has no ' ', '-' or '+' prefix", i+1, l)
			}
			if l[0] != '+' {
				olds++
			}
			if l[0] != '-' {
				news++
			}
			h.lines = append(h.lines, l)
		}
		if olds != h.oldCount || news != h.newCount {
			return nil, fmt.Errorf("hunk @@ -%d,%d +%d,%d @@ has %d old and %d new lines", h.oldStart, h.oldCount, h.newStart, h.newCount, olds, news)
		}
		p.hunks = append(p.hunks, h)
	}
	if len(p.hunks) == 0 {
		return nil, errors.New("patch has no hunks")
	}
	return p, nil
}

// apply checks the patch against a file, and gives the 0-based old lines it deletes and those it inserts before.
func (p *patch) apply(old []byte) (deleted, inserted []int, err error) {
	fail := func(format string, a ...any) ([]int, []int, error) { return nil, nil, fmt.Errorf(format, a...) }
	if p.oldPath == "" || p.newPath == "" {
		return fail("a patch that creates or deletes the brief is not an amendment")
	}
	if p.oldPath != p.newPath {
		return fail("a patch that renames %s to %s is not an amendment", p.oldPath, p.newPath)
	}
	lines, ended := splitLines(old), strings.HasSuffix(string(old), "\n")
	at := 0
	for n, h := range p.hunks {
		pos := h.oldStart - 1
		if h.oldCount == 0 {
			pos = h.oldStart
		}
		if pos < at || pos > len(lines) {
			return fail("hunk %d starts at old line %d, outside the remaining file", n+1, h.oldStart)
		}
		at = pos
		for _, l := range h.lines {
			if l[0] == '+' {
				inserted = append(inserted, at)
				continue
			}
			if at >= len(lines) || lines[at] != l[1:] {
				return fail("hunk %d: old line %d does not match the patch", n+1, at+1)
			}
			if l[0] == '-' {
				deleted = append(deleted, at)
			}
			at++
		}
		last := at == len(lines)
		if h.oldNoEOL && (!last || ended) {
			return fail("hunk %d: the patch says the old file has no final newline, but it does", n+1)
		}
		if last && h.oldCount > 0 && !h.oldNoEOL && !ended {
			return fail("hunk %d: the old file has no final newline, but the patch does not say so", n+1)
		}
	}
	return deleted, inserted, nil
}

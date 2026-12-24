// Package workref reads the ways a text names a piece of work: the trailer lines of a pull request, and brief and
// milestone references.
package workref

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type TrailerKind string

const (
	TrailerBrief          TrailerKind = "brief"
	TrailerIssue          TrailerKind = "issue"
	TrailerAuthors        TrailerKind = "authors"
	TrailerCrossRepoBrief TrailerKind = "cross-repo-brief"
)

// Trailer is one link line. An issue line that closes the issue has Resolves, and Repo when it names one.
type Trailer struct {
	Kind     TrailerKind
	Value    string
	Line     int
	Resolves bool
	Repo     string
}

// IssueLink is the line that writes an issue trailer again.
func (t Trailer) IssueLink() string {
	if t.Resolves {
		return "Fixes: " + t.Repo + "#" + t.Value
	}
	return "Issue: #" + t.Value
}

type trailerLine struct {
	kind    TrailerKind
	keyword string
	re      *regexp.Regexp
}

var trailerLines = []trailerLine{
	{TrailerIssue, "Issue", regexp.MustCompile(`^[ \t]*(?:Fixes|Closes|Resolves):[ \t]*([A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+)?#([0-9]+)[ \t]*$`)},
	{TrailerBrief, "Brief", regexp.MustCompile(`^[ \t]*Brief:[ \t]*(\S.*?)[ \t]*$`)},
	{TrailerIssue, "Issue", regexp.MustCompile(`^[ \t]*Issue:[ \t]*#?[ \t]*([0-9]+)[ \t]*$`)},
	{TrailerAuthors, "Authors", regexp.MustCompile(`^[ \t]*Authors:[ \t]*(\S.*?)[ \t]*$`)},
	{TrailerCrossRepoBrief, "Cross-repo-brief", regexp.MustCompile(`^[ \t]*Cross-repo-brief:[ \t]*(\S.*?)[ \t]*$`)},
}

func (k TrailerKind) keyword() string {
	return trailerLines[slices.IndexFunc(trailerLines, func(l trailerLine) bool { return l.kind == k })].keyword
}

const oneLink = "exactly one link per PR body"

// DuplicateError is the same kind of trailer twice.
type DuplicateError struct {
	Kind            TrailerKind
	FirstLine, Line int
}

func (e *DuplicateError) Error() string {
	return fmt.Sprintf("duplicate %s: trailer (first at line %d, again at line %d) — "+oneLink, e.Kind, e.FirstLine, e.Line)
}

// BothError is a brief and an issue in one body.
type BothError struct{ BriefLine, IssueLine int }

func (e *BothError) Error() string {
	return fmt.Sprintf("both Brief: (line %d) and Issue: (line %d) trailers present — "+oneLink, e.BriefLine, e.IssueLine)
}

// MixedError is an Authors or Cross-repo-brief trailer beside any other.
type MixedError struct{ Trailers []Trailer }

func (e *MixedError) Error() string {
	var parts []string
	for _, t := range e.Trailers {
		parts = append(parts, fmt.Sprintf("%s: (line %d)", t.Kind.keyword(), t.Line))
	}
	return strings.Join(parts, " and ") + " trailers present — " + oneLink +
		" (a PR authors briefs, delivers one brief, or does issue-only work)"
}

func (e *MixedError) Has(kind TrailerKind) bool {
	return slices.ContainsFunc(e.Trailers, func(t Trailer) bool { return t.Kind == kind })
}

type Line struct {
	Number int
	Text   string
}

// OutsideFences gives the lines of a Markdown text that are not in a fenced code block.
func OutsideFences(body string) (out []Line) {
	var fence string
	for i, raw := range strings.Split(body, "\n") {
		t := strings.TrimSpace(raw)
		run := ""
		if t != "" && (t[0] == '`' || t[0] == '~') {
			run = t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
		}
		rest := t[len(run):]
		switch {
		case fence != "":
			if strings.HasPrefix(run, fence) && strings.TrimSpace(rest) == "" {
				fence = ""
			}
		case len(run) >= 3 && (run[0] == '~' || !strings.Contains(rest, "`")):
			fence = run
		default:
			out = append(out, Line{i + 1, strings.TrimRight(raw, "\r")})
		}
	}
	return out
}

// ScanTrailers finds every trailer, however many there are.
func ScanTrailers(body string) (out []Trailer) {
	for _, line := range OutsideFences(body) {
		for i, l := range trailerLines {
			m := l.re.FindStringSubmatch(line.Text)
			if m == nil {
				continue
			}
			t := Trailer{Kind: l.kind, Value: strings.TrimSpace(m[1]), Line: line.Number}
			if i == 0 {
				t.Resolves, t.Repo, t.Value = true, m[1], m[2]
			}
			out = append(out, t)
			break
		}
	}
	return out
}

// ParseTrailers is ScanTrailers for a body that must carry at most one link.
func ParseTrailers(body string) ([]Trailer, error) {
	ts := ScanTrailers(body)
	first := map[TrailerKind]int{}
	for _, t := range ts {
		if at := first[t.Kind]; at != 0 {
			return nil, &DuplicateError{t.Kind, at, t.Line}
		}
		first[t.Kind] = t.Line
	}
	if len(ts) > 1 && first[TrailerAuthors]+first[TrailerCrossRepoBrief] != 0 {
		return nil, &MixedError{ts}
	}
	if first[TrailerBrief] != 0 && first[TrailerIssue] != 0 {
		return nil, &BothError{first[TrailerBrief], first[TrailerIssue]}
	}
	return ts, nil
}

var crossRepo = regexp.MustCompile(`^([a-z][a-z0-9_-]{0,31}):([^:/\s]+)/([0-9]+)$`)

// SplitCrossRepoBrief reads <repo alias>:<stream>/<number>.
func SplitCrossRepoBrief(v string) (alias, stream, number string, ok bool) {
	m := crossRepo.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return "", "", "", false
	}
	return m[1], m[2], m[3], true
}

// SplitBrief reads a brief trailer's value: the last two parts of a colon form, or <stream>/<number>.
func SplitBrief(v string) (stream, number string, ok bool) {
	v = strings.TrimSpace(v)
	parts := strings.Split(v, ":")
	if len(parts) == 1 {
		if parts = strings.Split(v, "/"); len(parts) != 2 {
			return "", "", false
		}
	}
	stream, number = parts[len(parts)-2], parts[len(parts)-1]
	if stream == "" || !digits(number) {
		return "", "", false
	}
	return stream, number, true
}

// CanonicalBriefID is <stream>/<number> in lower case, or "" for anything that names no brief.
func CanonicalBriefID(v string) string {
	stream, number, ok := SplitBrief(v)
	if !ok {
		return ""
	}
	return strings.ToLower(stream + "/" + number)
}

// SplitAuthors reads the briefs an Authors trailer names.
func SplitAuthors(v string) (ids []string, err error) {
	for _, f := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		id := CanonicalBriefID(f)
		if id == "" {
			return nil, fmt.Errorf("`Authors:` entry %q does not name a brief as <stream>/<NN> or <stream>:<NN>", f)
		}
		if slices.Contains(ids, id) {
			return nil, fmt.Errorf("`Authors:` names %s twice", id)
		}
		ids = append(ids, id)
	}
	if ids == nil {
		return nil, errors.New("`Authors:` trailer names no brief")
	}
	return ids, nil
}

// DeliveredBrief is the brief a body delivers, or "" when it carries any other link or none.
func DeliveredBrief(body string) string {
	ts, err := ParseTrailers(body)
	if err != nil || len(ts) != 1 || ts[0].Kind != TrailerBrief {
		return ""
	}
	stream, number, ok := SplitBrief(ts[0].Value)
	if !ok {
		return ""
	}
	return stream + "/" + number
}

func digits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

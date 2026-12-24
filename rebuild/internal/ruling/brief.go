// Package ruling reads the decision a brief asks of a human, and tells how to answer it.
package ruling

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// White space here is what the shell helper this replaces took for it: no Unicode spaces.
const space = " \t\n\v\f\r"

func trim(s string) string { return strings.Trim(s, space) }

func blank(s string) bool { return trim(s) == "" }

var briefRef = regexp.MustCompile(`^(?:(?:([a-z0-9][a-z0-9-]*):)?([a-z0-9][a-z0-9-]*):)?([a-z0-9][a-z0-9-]*)([:/])(b-)?([0-9]{2,4}[a-z]?)(?:@([0-9]+))?$`)

// Ref names a brief. Cell and Repo may be empty.
type Ref struct{ Cell, Repo, Stream, Number string }

func ParseRef(s string) (r Ref, ok bool) {
	m := briefRef.FindStringSubmatch(s)
	if m == nil {
		return r, false
	}
	r = Ref{m[1], m[2], m[3], m[6]}
	prefixed, revision := m[5] != "", m[7]
	if m[4] == "/" && prefixed && r.Repo != "" && r.Cell == "" {
		return r, false
	}
	if revision != "" {
		n, err := strconv.ParseUint(revision, 10, 64)
		return r, prefixed && err == nil && n > 0
	}
	return r, true
}

func (r Ref) same(o Ref) bool {
	agree := func(a, b string) bool { return a == "" || b == "" || a == b }
	return r.Stream == o.Stream && r.Number == o.Number && agree(r.Cell, o.Cell) && agree(r.Repo, o.Repo)
}

func (r Ref) subject() string {
	return strings.Join(slices.DeleteFunc([]string{r.Cell, r.Repo, r.Stream, "b-" + r.Number}, func(p string) bool { return p == "" }), ":")
}

var (
	slashID = regexp.MustCompile(`^([A-Za-z0-9_-]+)/([0-9]+[A-Za-z]?)$`)
	colonID = regexp.MustCompile(`^assay:[A-Za-z0-9_-]+:([A-Za-z0-9_-]+):([0-9]+[A-Za-z]?)$`)
)

// NormalID makes the two spellings of a brief's id one.
func NormalID(id string) string {
	for _, re := range []*regexp.Regexp{slashID, colonID} {
		if m := re.FindStringSubmatch(id); m != nil {
			return m[1] + ":" + m[2]
		}
	}
	return id
}

// OtherSpelling is the slash form of a qualified id, or "".
func OtherSpelling(id string) string {
	if m := colonID.FindStringSubmatch(id); m != nil {
		return m[1] + "/" + m[2]
	}
	return ""
}

// Front is a brief's frontmatter, line by line.
type Front []string

func Lines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

func Frontmatter(lines []string) (f Front) {
	if len(lines) == 0 || lines[0] != "---" {
		return nil
	}
	for _, l := range lines[1:] {
		if rest, ok := strings.CutPrefix(l, "---"); ok && blank(rest) {
			break
		}
		f = append(f, l)
	}
	return f
}

// Scalar is a field's text with its continuation lines folded in. The last of repeated keys wins.
func (f Front) Scalar(key string) (out string) {
	in := false
	for _, l := range f {
		if in && l != "" && strings.Contains(space, l[:1]) && !blank(l) {
			l = strings.TrimLeft(l, space)
			if out != "" {
				l = out + " " + l
			}
			out = l
			continue
		}
		in = false
		if v, ok := strings.CutPrefix(l, key+":"); ok {
			in, out = true, uncomment(strings.TrimLeft(v, space))
			if slices.Contains([]string{">-", ">", "|", "|-"}, out) {
				out = ""
			}
		}
	}
	if out != "" && strings.Contains(`"'`, out[:1]) {
		out = out[1:]
	}
	if out != "" && strings.Contains(`"'`, out[len(out)-1:]) {
		out = out[:len(out)-1]
	}
	return out
}

func uncomment(v string) string {
	for i := 1; i < len(v); i++ {
		if v[i] == '#' && strings.Contains(space, v[i-1:i]) {
			return v[:1] + strings.TrimRight(v[1:i], space)
		}
	}
	return v
}

// Version is the brief's version, or 0 without a positive one.
func (f Front) Version() uint64 {
	var data struct{ Version any }
	if yaml.Unmarshal([]byte(strings.Join(f, "\n")), &data) != nil {
		return 0
	}
	n, _ := data.Version.(int)
	return uint64(max(n, 0))
}

// Block is the brief's "## Human decision" section without the blank lines around it.
func Block(lines []string) string {
	var blk []string
	in := false
	for _, l := range lines {
		if strings.HasPrefix(l, "## Human decision") {
			in = true
		} else if in && strings.HasPrefix(l, "## ") {
			break
		} else if in {
			blk = append(blk, l)
		}
	}
	for len(blk) > 0 && strings.Trim(blk[0], " \t") == "" {
		blk = blk[1:]
	}
	for len(blk) > 0 && blank(blk[len(blk)-1]) {
		blk = blk[:len(blk)-1]
	}
	return strings.Join(blk, "\n")
}

var (
	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	specMarker  = regexp.MustCompile(`(?i)^[ \t\n\v\f\r]*decision-trigger:[ \t\n\v\f\r]*spec([^[:alnum:]_-]|$)`)
	datedReply  = regexp.MustCompile(`Default if no answer:.*after[ \t\n\v\f\r]+[0-9]{4}-[0-9]{2}-[0-9]{2}`)
)

// Placeholder reports a section that holds only comments or the marker line for the spec stage.
func Placeholder(block string) bool {
	tail := block
	if at := htmlComment.FindAllStringIndex(block, -1); at != nil {
		tail = block[at[len(at)-1][1]:]
	}
	if strings.Contains(tail, "<!--") {
		return false // an unclosed comment is somebody's text
	}
	text := htmlComment.ReplaceAllString(block, "")
	var rest []string
	for l := range strings.SplitSeq(text, "\n") {
		if !blank(l) {
			rest = append(rest, l)
		}
	}
	return len(rest) == 0 || len(rest) == 1 && !strings.Contains(rest[0], "Default if no answer:") && specMarker.MatchString(rest[0])
}

// HasDefault reports whether the author said what happens without an answer.
func HasDefault(block string) bool {
	return slices.ContainsFunc(strings.Split(block, "\n"), datedReply.MatchString) ||
		strings.Contains(block, "Default if no answer: none — blocks until answered")
}

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// Synthesized is the decision text for a brief whose author wrote none.
func (f Front) Synthesized() string {
	return "## Context\n\n" +
		or(f.Scalar("gate-why"), "(the brief records no gate-why — the risk rationale below is all the automation could derive; ask the dispatcher for a proper Human decision section if this is not enough to decide on)") + "\n\n" +
		f.Scalar("why") + "\n\n" +
		"Risk answers: " + or(f.Scalar("risk"), "(not recorded)") + ". Effort: " + or(f.Scalar("effort"), "?") + ".\n\n" +
		"## Options\n\n" +
		"1. **Approve as briefed** — the work proceeds and lands exactly as described above; your approval is the human gate it is waiting on.\n" +
		"2. **Approve with changes** — state the changes as a comment on this issue; the work is re-dispatched with them folded in before it lands.\n" +
		"3. **Hold / reject** — state why as a comment; the item is parked and cannot advance past its human gate.\n\n" +
		"Default if no answer: none — the gate blocks until answered."
}

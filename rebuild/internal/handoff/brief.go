package handoff

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/workref"
)

var (
	briefPath   = regexp.MustCompile(`^docs/streams/([a-z0-9][a-z0-9-]*)/brief-([0-9]{2,4}[a-z]?)-[^/]*\.md$`)
	readmePath  = regexp.MustCompile(`^docs/streams/([a-z0-9][a-z0-9-]*)/README\.md$`)
	localBrief  = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)/([0-9]{2,4}[a-z]?)$`)
	briefNumber = regexp.MustCompile(`^[0-9]{2,4}[a-z]?$`)
	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
)

const months = "(january|february|march|april|may|june|july|august|september|october|november|december)"

var date = regexp.MustCompile(`\b[0-9]{4}-[0-9]{2}-[0-9]{2}\b|(?i:\b([0-9]{1,2} ` + months + ` [0-9]{4}|` + months + ` [0-9]{1,2},? [0-9]{4})\b)`)

type brief struct {
	id                           string
	in                           workref.Identity
	file                         string // its locator
	path                         string
	raw                          []byte
	lifecycle                    string
	evidence                     bool // its Evidence section says something
	depends, unblocks, consumers []string
	keys                         map[string]any // its frontmatter; nil when that cannot be read
}

func (b *brief) delivered() bool {
	return b.evidence && (b.lifecycle == "implemented" || b.lifecycle == "verified" || b.lifecycle == "done")
}

func (b *brief) unfinished() bool {
	return b.lifecycle == "todo" || b.lifecycle == "in-progress" || b.lifecycle == "blocked"
}

func readBrief(id workref.Identity, file, path string, raw []byte) *brief {
	b := &brief{id: name(id), in: id, file: file, path: path, raw: raw, lifecycle: "unknown"}
	text := lines(raw)
	var front []byte
	if body := bodyOf(text); body > 0 {
		front = []byte(strings.Join(text[1:body-1], "\n"))
	}
	var fm struct {
		Depends   []string `yaml:"depends"`
		Unblocks  []string `yaml:"unblocks"`
		Consumers []string `yaml:"consumers"`
	}
	if yaml.Unmarshal(front, &fm) == nil {
		b.depends, b.unblocks, b.consumers = briefs(fm.Depends, id), briefs(fm.Unblocks, id), fm.Consumers
	}
	if yaml.Unmarshal(front, &b.keys) != nil {
		b.keys = nil
	} else if b.keys == nil {
		b.keys = map[string]any{}
	}
	from, to := evidence(text)
	b.evidence = from < to && strings.TrimSpace(htmlComment.ReplaceAllString(strings.Join(text[from+1:to], "\n"), "")) != ""
	return b
}

// briefs completes references from a brief's frontmatter; one that is no brief is passed over.
func briefs(refs []string, from workref.Identity) (out []string) {
	for _, r := range refs {
		if m := localBrief.FindStringSubmatch(r); m != nil {
			out = append(out, name(workref.Identity{Cell: from.Cell, Repo: from.Repo, Stream: m[1], Number: m[2]}))
		} else if id, err := qualified(r, &from); err == nil {
			out = append(out, name(id))
		}
	}
	slices.Sort(out)
	return out
}

func lines(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}

// bodyOf is the index of the first line after the frontmatter, 0 without one.
func bodyOf(text []string) int {
	if len(text) > 0 && text[0] == "---" {
		if i := slices.Index(text[1:], "---"); i >= 0 {
			return i + 2
		}
	}
	return 0
}

// section ends the section whose heading is at line i.
func section(text []string, i int) int {
	end := i + 1
	for end < len(text) && !strings.HasPrefix(text[end], "## ") {
		end++
	}
	for end > i+1 && strings.TrimSpace(text[end-1]) == "" {
		end--
	}
	return end
}

func evidence(text []string) (from, to int) {
	for i, l := range text {
		if strings.TrimSpace(l) == "## Evidence" {
			return i, section(text, i)
		}
	}
	return 0, 0
}

type region struct {
	kind, anchor string
	from, to     int
}

// regions are the parts of a brief that no amendment may rewrite: its evidence and its dated accounts.
func (b *brief) regions(text []string) (found []region) {
	body := bodyOf(text)
	if b.evidence {
		from, to := evidence(text)
		found = append(found, region{"evidence", "evidence", from, to})
	}
	for i := body; i < len(text); i++ {
		if l := text[i]; strings.HasPrefix(l, "## ") && strings.TrimSpace(l) != "## Evidence" && date.MatchString(l) {
			found = append(found, region{"source-account", slug(l[3:]), i, section(text, i)})
		}
	}
	for i, l := range text {
		dated := i > 0 && i < body-1 && date.MatchString(l)
		covered := slices.ContainsFunc(found, func(r region) bool { return i >= r.from && i < r.to })
		if (dated || strings.Contains(l, "freshness-checked")) && !covered {
			found = append(found, region{"source-account", "line-" + sha256Hex([]byte(l))[:12], i, i + 1})
		}
	}
	slices.SortFunc(found, func(a, b region) int { return a.from - b.from })
	return found
}

func (b *brief) history() (out []History) {
	text := lines(b.raw)
	times := map[string]int{}
	for _, r := range b.regions(text) {
		if times[r.anchor]++; times[r.anchor] > 1 {
			r.anchor = fmt.Sprintf("%s-%d", r.anchor, times[r.anchor])
		}
		out = append(out, History{Kind: r.kind, Subject: b.id, Locator: b.file + "#" + r.anchor,
			Digest: digest([]byte(strings.Join(text[r.from:r.to], "\n")))})
	}
	return out
}

func slug(s string) string {
	out := strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}), "-")
	if out == "" {
		return "section"
	}
	return out
}

// lifecycles reads the state of each brief from the tables of a stream's README.
func lifecycles(raw []byte) map[string]string {
	out, status := map[string]string{}, -1
	for _, line := range lines(raw) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			status = -1
			continue
		}
		cells := strings.Split(strings.TrimSuffix(line[1:], "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if status < 0 {
			for i, c := range cells {
				if strings.EqualFold(c, "status") {
					status = i
				}
			}
			continue
		}
		if len(cells) <= status || !briefNumber.MatchString(cells[0]) {
			continue
		}
		switch v := strings.ToLower(strings.Trim(cells[status], "*_` ")); v {
		case "todo", "in-progress", "implemented", "verified", "done", "blocked", "withdrawn":
			out[cells[0]] = v
		default:
			out[cells[0]] = "unknown"
		}
	}
	return out
}

// blob is the id git gives a file's content.
func blob(raw []byte) string {
	sum := sha1.Sum(fmt.Appendf(nil, "blob %d\x00%s", len(raw), raw))
	return hex.EncodeToString(sum[:])
}

func escape(p string) string {
	var b strings.Builder
	for _, r := range p {
		if strings.ContainsRune("%@#\ufeff\x7f", r) || r < 0x20 || unicode.IsSpace(r) {
			for _, c := range []byte(string(r)) {
				fmt.Fprintf(&b, "%%%02X", c)
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// mentions finds a term as a whole word, whatever its case.
func mentions(text, term string) bool {
	word := func(c byte) bool {
		return c == '-' || c == '_' || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c >= 0x80
	}
	text, term = strings.ToLower(text), strings.ToLower(term)
	for i := 0; ; {
		j := strings.Index(text[i:], term)
		if j < 0 {
			return false
		}
		from, to := i+j, i+j+len(term)
		if (from == 0 || !word(text[from-1])) && (to == len(text) || !word(text[to])) {
			return true
		}
		i = from + 1
	}
}

package handoff

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

const month = `(january|february|march|april|may|june|july|august|september|october|november|december)`

var (
	briefPathRe  = regexp.MustCompile(`^docs/streams/([a-z0-9][a-z0-9-]*)/brief-([0-9]{2,4}[a-z]?)-[^/]*\.md$`)
	readmePathRe = regexp.MustCompile(`^docs/streams/([a-z0-9][a-z0-9-]*)/README\.md$`)
	shortRefRe   = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)/([0-9]{2,4}[a-z]?)$`)
	numberRe     = regexp.MustCompile(`^[0-9]{2,4}[a-z]?$`)
	isoDateRe    = regexp.MustCompile(`\b[0-9]{4}-[0-9]{2}-[0-9]{2}\b`)
	longDateRe   = regexp.MustCompile(`(?i)\b([0-9]{1,2} ` + month + ` [0-9]{4}|` + month + ` [0-9]{1,2},? [0-9]{4})\b`)
	commentRe    = regexp.MustCompile(`(?s)<!--.*?-->`)
	nonSlugRe    = regexp.MustCompile(`[^a-z0-9]+`)
)

// A brief as this resolver reads it. References are full identities.
type brief struct {
	id, path           string
	src                *source
	raw                []byte
	depends, unblocks  []string
	consumers          []string
	lifecycle          string
	protected          []region
	evidence           bool
	readable           bool // the frontmatter is a YAML mapping
	outcome, outcomeAt any
}

// delivered work is history: it is never patched, and new obligations go to other briefs.
func (b *brief) delivered() bool {
	return b.evidence && slices.Contains([]string{"implemented", "verified", "done"}, b.lifecycle)
}

func (b *brief) unfinished() bool {
	return slices.Contains([]string{"todo", "in-progress", "blocked"}, b.lifecycle)
}

func (b *brief) locator(anchor string) string {
	l := b.src.locator(b.path)
	if anchor != "" {
		l += "#" + anchor
	}
	return l
}

func (s *source) locator(p string) string { return s.ID + ":" + escapePath(p) }

func parseBrief(src *source, path string, m []string) *brief {
	b := &brief{id: src.Cell + ":" + src.Repo + ":" + m[1] + ":" + m[2], src: src, path: path, raw: src.files[path], lifecycle: "unknown"}
	lines := splitLines(b.raw)
	body := bodyStart(lines)
	front := ""
	if body > 0 {
		front = strings.Join(lines[1:body-1], "\n")
	}
	var fm struct {
		Depends   []string `yaml:"depends"`
		Unblocks  []string `yaml:"unblocks"`
		Consumers []string `yaml:"consumers"`
	}
	if yaml.Unmarshal([]byte(front), &fm) == nil {
		b.depends, b.unblocks, b.consumers = src.resolve(fm.Depends), src.resolve(fm.Unblocks), fm.Consumers
	}
	var keys map[string]any
	if yaml.Unmarshal([]byte(front), &keys) == nil {
		b.readable, b.outcome, b.outcomeAt = true, keys["outcome"], keys["outcome-revision"]
	}
	b.protected = protectedRegions(lines, body)
	b.evidence = slices.ContainsFunc(b.protected, func(r region) bool { return r.kind == "evidence" })
	return b
}

// resolve drops what is no brief reference.
func (s *source) resolve(refs []string) (ids []string) {
	for _, r := range refs {
		if m := shortRefRe.FindStringSubmatch(r); m != nil {
			r = m[1] + ":" + m[2]
		}
		if id, _, err := fullID(r, &workref.Context{Cell: s.Cell, Repo: s.Repo}); err == nil {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// readmeLifecycles reads every table of a stream README that has a Status column.
func readmeLifecycles(raw []byte) map[string]string {
	out, status := map[string]string{}, -1
	for _, line := range splitLines(raw) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			status = -1
			continue
		}
		cells := strings.Split(strings.TrimSuffix(line[1:], "|"), "|")
		for i, c := range cells {
			cells[i] = strings.TrimSpace(c)
		}
		if status < 0 {
			for i, c := range cells {
				if strings.EqualFold(c, "status") {
					status = i
				}
			}
			continue
		}
		if len(cells) <= status || !numberRe.MatchString(cells[0]) {
			continue
		}
		state := strings.ToLower(strings.Trim(cells[status], "*_` "))
		if !slices.Contains([]string{"todo", "in-progress", "implemented", "verified", "done", "blocked", "withdrawn"}, state) {
			state = "unknown"
		}
		out[cells[0]] = state
	}
	return out
}

func splitLines(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}

// bodyStart is the line after the frontmatter, or 0 when there is none.
func bodyStart(lines []string) int {
	if len(lines) == 0 || lines[0] != "---" {
		return 0
	}
	if end := slices.Index(lines[1:], "---"); end >= 0 {
		return end + 2
	}
	return 0
}

// A region is history no patch may touch: populated Evidence, a dated section, a dated or freshness-checked line.
type region struct {
	kind, anchor string
	start, end   int
	text         string
}

func protectedRegions(lines []string, body int) (out []region) {
	add := func(kind, anchor string, start, end int) {
		out = append(out, region{kind, anchor, start, end, strings.Join(lines[start:end], "\n")})
	}
	const evidence = "## Evidence"
	if i := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == evidence }); i >= 0 {
		end := sectionEnd(lines, i)
		if strings.TrimSpace(commentRe.ReplaceAllString(strings.Join(lines[i+1:end], "\n"), "")) != "" {
			add("evidence", "evidence", i, end)
		}
	}
	for i := body; i < len(lines); i++ {
		if title, ok := strings.CutPrefix(lines[i], "## "); ok && strings.TrimSpace(lines[i]) != evidence && hasDate(lines[i]) {
			anchor := strings.Trim(nonSlugRe.ReplaceAllString(strings.ToLower(title), "-"), "-")
			if anchor == "" {
				anchor = "section"
			}
			add("source-account", anchor, i, sectionEnd(lines, i))
		}
	}
	for i, l := range lines {
		front := i > 0 && i < body-1
		if (front && hasDate(l) || strings.Contains(l, "freshness-checked")) &&
			!slices.ContainsFunc(out, func(r region) bool { return i >= r.start && i < r.end }) {
			add("source-account", "line-"+kit.Sha256Hex([]byte(l))[:12], i, i+1)
		}
	}
	slices.SortFunc(out, func(a, b region) int { return a.start - b.start })
	return out
}

// sectionEnd is the line after the last non-blank line of the section that starts at i.
func sectionEnd(lines []string, i int) int {
	end := i + 1
	for end < len(lines) && !strings.HasPrefix(lines[end], "## ") {
		end++
	}
	for end > i+1 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return end
}

func hasDate(s string) bool { return isoDateRe.MatchString(s) || longDateRe.MatchString(s) }

// blobID is the git object id of a file's content.
func blobID(raw []byte) string {
	sum := sha1.Sum(append([]byte("blob "+strconv.Itoa(len(raw))+"\x00"), raw...))
	return hex.EncodeToString(sum[:])
}

// escapePath keeps a path clear of what separates the parts of a locator.
func escapePath(p string) string {
	var b strings.Builder
	for _, r := range p {
		if strings.ContainsRune("%@#\ufeff\x7f", r) || unicode.IsSpace(r) || r < 0x20 {
			for _, c := range []byte(string(r)) {
				fmt.Fprintf(&b, "%%%02X", c)
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// hasTerm finds a term as a whole word. Both are lower case.
func hasTerm(text, term string) bool {
	word := func(at int) bool {
		if at < 0 || at >= len(text) {
			return false
		}
		c := text[at]
		return c == '-' || c == '_' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= 0x80
	}
	for i := 0; ; i++ {
		j := strings.Index(text[i:], term)
		if j < 0 {
			return false
		}
		if i += j; !word(i-1) && !word(i+len(term)) {
			return true
		}
	}
}

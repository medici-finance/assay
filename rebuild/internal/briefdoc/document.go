// Package briefdoc reads the parts of a brief or stream file: frontmatter, sections, declared
// files, Verify rows and verdict lines. It touches no disk.
package briefdoc

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Split separates YAML frontmatter from the body.
func Split(content string) (front, body string, err error) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return "", "", errors.New("no frontmatter: first line must be ---")
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return strings.Join(lines[1:i], "\n"), strings.Join(lines[i+1:], "\n"), nil
		}
	}
	return "", "", errors.New("unterminated frontmatter")
}

// Frontmatter is Split's first half, or "" when there is none.
func Frontmatter(content string) string {
	front, _, _ := Split(content)
	return front
}

// DesignGateCutover is the authored date from which the design gate applies.
const DesignGateCutover = "2026-09-05"

func SchemaVersions() []string { return []string{"brief-v1", "brief-v2", "brief-v3"} }

func RiskKeys() []string { return []string{"regulatory", "customer", "irreversible", "sensitive-data"} }

type Risk struct{ Regulatory, Customer, Irreversible, SensitiveData bool }

func (r *Risk) answers() map[string]*bool {
	return map[string]*bool{"regulatory": &r.Regulatory, "customer": &r.Customer,
		"irreversible": &r.Irreversible, "sensitive-data": &r.SensitiveData}
}

// Fields are the scalar frontmatter values the policy readers use.
type Fields struct {
	Values map[string]string
	Risk   Risk
}

func keyLetters(k string) string {
	return strings.Trim(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
			return r
		}
		return -1
	}, k), "-")
}

func isRiskKey(k string) bool {
	k = keyLetters(k)
	for _, r := range RiskKeys() {
		if strings.EqualFold(k, r) {
			return true
		}
	}
	return false
}

// invisible reports a key a reader could mistake for another: hidden, blank or combining runes.
func invisible(k string) bool {
	if r, _ := utf8.DecodeRuneInString(k); unicode.Is(unicode.M, r) {
		return true
	}
	return strings.IndexFunc(k, func(r rune) bool {
		return unicode.Is(unicode.Cf, r) || !unicode.IsGraphic(r) || r == '\u2800' || r != ' ' && unicode.Is(unicode.Zs, r) ||
			unicode.In(r, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
	}) >= 0
}

// findKey returns the first mapping key at any depth that bad accepts.
func findKey(v any, bad func(string) bool) (string, bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if bad(k) {
				return k, true
			}
			if found, ok := findKey(child, bad); ok {
				return found, true
			}
		}
	case map[any]any:
		for k, child := range x {
			if s, ok := k.(string); ok && bad(s) {
				return s, true
			}
			if found, ok := findKey(child, bad); ok {
				return found, true
			}
		}
	case []any:
		for _, child := range x {
			if found, ok := findKey(child, bad); ok {
				return found, true
			}
		}
	}
	return "", false
}

// A line reader is the regexp an older reader used for one key. The parsed mapping must agree with
// every one of them, so a value two readers would see differently is refused.
type lineReader struct {
	key          string
	re           *regexp.Regexp
	keepsComment bool
}

var lineReaders = func() (out []lineReader) {
	for _, d := range []struct {
		keys, gap string
		keeps     bool
	}{
		{"gate exec-tier effort deliverable_repo homed-in", `\s*`, false},
		{"exec-tier effort decision-issue brief", `[ \t]*`, false},
		{"implementer blocked-until verify-lane in-repair", `\s*`, true},
	} {
		for _, k := range strings.Fields(d.keys) {
			out = append(out, lineReader{k, regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(k) + `:` + d.gap + `(.*)$`), d.keeps})
		}
	}
	return out
}()

func (r lineReader) value(v string, keepComment bool) string {
	if i := strings.Index(v, " #"); i >= 0 && !keepComment {
		v = v[:i]
	}
	v = strings.Trim(strings.TrimSpace(v), `"'`)
	if r.key == "gate" || r.key == "exec-tier" {
		v = strings.ToLower(v)
	}
	return v
}

func topMapping(block string) []*yaml.Node {
	var doc yaml.Node
	if yaml.Unmarshal([]byte(block), &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil
	}
	return doc.Content[0].Content
}

func backstop(block string, f Fields) error {
	answers := f.Risk.answers()
	for _, k := range RiskKeys() {
		if !*answers[k] && regexp.MustCompile(`(?i)`+regexp.QuoteMeta(k)+`\s*:\s*yes`).MatchString(block) {
			return fmt.Errorf("frontmatter text answers %s yes outside the risk mapping", k)
		}
	}
	keyLine := map[string]int{}
	top := topMapping(block)
	for i := 0; i+1 < len(top); i += 2 {
		keyLine[top[i].Value] = top[i].Line
	}
	for _, r := range lineReaders {
		loc := r.re.FindStringSubmatchIndex(block)
		if !r.keepsComment || loc == nil {
			continue
		}
		text := block[loc[2]:loc[3]]
		if line, ok := keyLine[r.key]; ok && r.value(text, false) == f.Values[r.key] && line == strings.Count(block[:loc[0]], "\n")+1 {
			f.Values[r.key] = r.value(text, true)
		}
	}
	for _, r := range lineReaders {
		got := ""
		if m := r.re.FindStringSubmatch(block); m != nil {
			got = r.value(m[1], r.keepsComment)
		}
		if got != f.Values[r.key] {
			return fmt.Errorf("frontmatter line reads %s differently from the parsed mapping", r.key)
		}
	}
	return nil
}

// ParseMapping decodes exactly one YAML document with no invisible keys.
func ParseMapping(block string) (map[string]any, error) {
	var values map[string]any
	dec := yaml.NewDecoder(strings.NewReader(block))
	if err := dec.Decode(&values); errors.Is(err, io.EOF) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil {
		return nil, errors.New("frontmatter holds more than one YAML document")
	} else if !errors.Is(err, io.EOF) {
		return nil, err
	}
	if found, ok := findKey(values, invisible); ok {
		return nil, fmt.Errorf("frontmatter key %q contains an invisible character", found)
	}
	return values, nil
}

var (
	textMarkers = map[string]bool{"blocked-until": true, "in-repair": true}
	scalarKeys  = map[string]bool{"gate": true, "effort": true, "exec-tier": true, "implementer": true,
		"verify-lane": true, "in-repair": true, "blocked-until": true}
	policyValues = []struct{ key, a, b string }{{"gate", "model", "human"}, {"exec-tier", "any", "strong"}}
)

// ParseFields reads the policy fields, refusing any spelling two readers could take differently.
func ParseFields(block string) (Fields, error) {
	f := Fields{Values: map[string]string{}}
	values, err := ParseMapping(block)
	if err != nil {
		return f, err
	}
	for k, v := range values {
		for _, p := range policyValues {
			if k != p.key && strings.EqualFold(keyLetters(k), p.key) {
				return f, fmt.Errorf("frontmatter key %q reads as a policy key but is not spelled as one", k)
			}
		}
		if isRiskKey(k) {
			return f, fmt.Errorf("risk answer %s must be under the risk mapping", k)
		}
		if k == "risk" {
			continue
		}
		if found, ok := findKey(v, isRiskKey); ok {
			return f, fmt.Errorf("risk answer %s under %s must be under the top-level risk mapping", found, k)
		}
		switch x := v.(type) {
		case string:
			f.Values[k] = x
		case int, bool, float64:
			f.Values[k] = fmt.Sprint(x)
		case time.Time:
			if src, ok := sourceScalar(block, k); ok && textMarkers[k] {
				f.Values[k] = src
			} else if scalarKeys[k] {
				return f, fmt.Errorf("%s must be text, not a date", k)
			}
		default:
			if scalarKeys[k] {
				return f, fmt.Errorf("%s must be a scalar", k)
			}
		}
	}
	for _, p := range policyValues {
		if _, present := values[p.key]; present {
			v := strings.ToLower(strings.TrimSpace(f.Values[p.key]))
			if v != p.a && v != p.b {
				return f, fmt.Errorf("unsupported %s value", p.key)
			}
			f.Values[p.key] = v
		}
	}
	if raw, ok := values["risk"]; ok {
		risk, ok := raw.(map[string]any)
		if !ok {
			return f, errors.New("risk must be a mapping")
		}
		answers := f.Risk.answers()
		for k := range risk {
			if answers[k] == nil {
				return f, fmt.Errorf("unknown risk answer %s", k)
			}
		}
		for k, v := range risk {
			s, _ := v.(string)
			switch strings.ToLower(strings.TrimSpace(s)) {
			case "yes":
				*answers[k] = true
			case "no":
			default:
				return f, fmt.Errorf("risk %s must be yes or no", k)
			}
		}
	}
	return f, backstop(block, f)
}

func sourceScalar(block, key string) (string, bool) {
	top := topMapping(block)
	for i := 0; i+1 < len(top); i += 2 {
		if top[i].Value == key && top[i+1].Kind == yaml.ScalarNode {
			return top[i+1].Value, true
		}
	}
	return "", false
}

// Heading returns a markdown heading's level and text, or 0.
func Heading(line string) (int, string) {
	t := strings.TrimSpace(line)
	rest := strings.TrimLeft(t, "#")
	n := len(t) - len(rest)
	r, _ := utf8.DecodeRuneInString(rest)
	if n < 1 || n > 6 || rest != "" && !unicode.IsSpace(r) {
		return 0, ""
	}
	return n, strings.TrimSpace(rest)
}

func IsSection(line string) bool { n, _ := Heading(line); return n == 2 }

func IsVerify(line string) bool {
	n, t := Heading(line)
	return n == 2 && (strings.HasPrefix(t, "Verify") || strings.EqualFold(t, "Verify"))
}

// SectionBounds finds the lines inside the first level-2 section with this title.
func SectionBounds(lines []string, title string, prefix bool) (start, end int, ok bool) {
	for i, line := range lines {
		n, t := Heading(line)
		if n != 2 || !(t == title || prefix && strings.HasPrefix(t, title) || title == "Verify" && IsVerify(line)) {
			continue
		}
		for end = i + 1; end < len(lines) && !IsSection(lines[end]); end++ {
		}
		return i + 1, end, true
	}
	return 0, 0, false
}

func Section(body, title string, prefix bool) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	a, b, _ := SectionBounds(lines, title, prefix)
	return strings.Join(lines[a:b], "\n")
}

var comments = regexp.MustCompile(`(?s)<!--.*?(?:-->|$)`)

// HasContent reports whether anything is left once HTML comments are removed.
func HasContent(section string) bool {
	return strings.TrimSpace(comments.ReplaceAllString(section, "")) != ""
}

// ReservedRegisterNames are directories under docs/streams that are registers, not streams.
var ReservedRegisterNames = map[string]bool{"intake": true, "findings": true, "requirements": true,
	"decisions": true, "deploys": true, "verify-outcomes": true, "witnesses": true}

// RegisterDeclaration is how a README under docs/streams says it is a register.
var RegisterDeclaration = regexp.MustCompile(`(?i)register,\s+not\s+a\s+stream`)

// WithoutSection leaves out every level-2 section with this title.
func WithoutSection(content, title string) string {
	body, nl := strings.CutSuffix(content, "\n") // so that a last section does not take the final newline
	lines := strings.Split(body, "\n")
	for start, end, ok := SectionBounds(lines, title, false); ok; start, end, ok = SectionBounds(lines, title, false) {
		lines = slices.Delete(lines, start-1, end)
	}
	if body = strings.Join(lines, "\n"); nl {
		body += "\n"
	}
	return body
}

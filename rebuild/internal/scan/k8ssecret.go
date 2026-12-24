package scan

import (
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

var (
	reSecretKind  = regexp.MustCompile(`(?m)^[+-]?\s*"?kind"?\s*:\s*["']?Secret["']?\s*,?\s*(#.*)?$`)
	reSecretData  = regexp.MustCompile(`(?m)^[+-]?(\s*)"?(data|stringData)"?\s*:\s*\{?\s*$`)
	reSecretEntry = regexp.MustCompile(`^[+-]?(\s*)"?([A-Za-z0-9_.\-]+)"?\s*:[ \t]*(.*)$`)
	reSecretDecl  = regexp.MustCompile(`(?:^|[^A-Za-z0-9_])"?kind"?\s*:\s*["']?Secret(?:[^A-Za-z0-9_]|$)`)
	reHunkRange   = regexp.MustCompile(`^@@ -([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@`)
	reKindName    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)
	reFenceOpen   = regexp.MustCompile("^( {0,3})(`{3,}|~{3,})(.*)$")
)

const noNewline = `\ No newline at end of file`

// plaintextSecretLine is the first line, from 1, that shows a plain value of a Kubernetes Secret, or 0. A data map is
// passed over only when every way of reading the text as YAML proves it belongs to an object of another kind.
func plaintextSecretLine(s string, refs []DiffLineRef) int {
	if !reSecretKind.MatchString(s) {
		return 0
	}
	lines := strings.Split(s, "\n")
	var readings [][]*reading // of the text as a whole, then of the files a diff adds
	for i, line := range lines {
		m := reSecretData.FindStringSubmatch(strings.TrimRight(line, " \t\r"))
		if m == nil {
			continue
		}
		if readings == nil {
			readings = append(readings, readText(lines))
			if len(refs) != 0 {
				readings = append(readings, readAddedFiles(lines, refs))
			}
		}
		if slices.ContainsFunc(readings, func(rs []*reading) bool { return ownedByOtherKind(rs, i, m[2]) }) {
			continue
		}
		if at := plainEntry(lines, i, len(m[1])); at > 0 {
			return at
		}
	}
	return 0
}

func isBlank(line string) bool { return strings.TrimSpace(strings.TrimLeft(line, "+- ")) == "" }

func plainEntry(lines []string, at, indent int) int {
	seen := false
	for j := at + 1; j < len(lines); j++ {
		body := strings.TrimRight(lines[j], " \t\r")
		if isBlank(body) {
			continue
		}
		e := reSecretEntry.FindStringSubmatch(body)
		if e == nil || len(e[1]) <= indent {
			break
		}
		seen = true
		val := strings.TrimSpace(e[3])
		block := slices.Contains([]string{"", "|", "|-", "|+", ">", ">-", ">+"}, val)
		if !strings.Contains(val, "ENC[AES256_GCM") && !isPlaceholder(val) && !(block && blockEncrypted(lines[j+1:], len(e[1]))) {
			return j + 1
		}
	}
	if !seen {
		return at + 1
	}
	return 0
}

func blockEncrypted(lines []string, keyIndent int) bool {
	encrypted := false
	for _, line := range lines {
		body := strings.TrimRight(line, " \t\r")
		if isBlank(body) {
			continue
		}
		indent := len(body) - len(strings.TrimLeft(strings.TrimLeft(body, "+-"), " \t"))
		if body[0] == '+' || body[0] == '-' {
			indent--
		}
		if indent <= keyIndent {
			break
		}
		if m := rePEMBegin.FindStringSubmatch(body); strings.Contains(body, "ENC[AES256_GCM") ||
			m != nil && encryptedArmor[strings.TrimSpace(m[1])] {
			encrypted = true
		} else if !encrypted {
			return false
		}
	}
	return encrypted
}

// reading is one way to take the text as YAML: each chunk is a stretch of lines parsed on its own.
type reading struct {
	chunks []*chunk
	valid  bool
}

type chunk struct {
	start, end int
	parsed     bool // it is YAML
	usable     bool // and it uses no anchor, alias or merge
	keys       map[int][]yamlKey
}

type yamlKey struct {
	name       string
	otherKind  bool // inside an object proven not to be a Secret
	secretKind bool // this is a kind: Secret line
}

func readText(lines []string) (out []*reading) {
	if foreignText(lines) {
		return nil
	}
	if slices.ContainsFunc(lines, reHunkRange.MatchString) {
		out = append(out, readDiff(lines))
	} else if r := readFences(lines); len(r.chunks) > 0 {
		out = append(out, r)
	}
	if c := parseChunk(lines, 0); c.parsed {
		out = append(out, &reading{chunks: []*chunk{c}, valid: true})
	}
	for _, r := range out {
		r.valid = r.valid && r.secretsSeen(lines)
	}
	return out
}

func ownedByOtherKind(readings []*reading, line int, name string) bool {
	for _, r := range readings {
		if !r.valid || !r.proves(line, func(keys []yamlKey) bool {
			named := slices.DeleteFunc(slices.Clone(keys), func(k yamlKey) bool { return k.name != name })
			return len(named) > 0 && !slices.ContainsFunc(named, func(k yamlKey) bool { return !k.otherKind })
		}) {
			return false
		}
	}
	return len(readings) > 0
}

func (r *reading) proves(line int, test func([]yamlKey) bool) bool {
	covered := false
	for _, c := range r.chunks {
		if line < c.start || line >= c.end {
			continue
		}
		covered = true
		if !c.usable || !test(c.keys[line]) {
			return false
		}
	}
	return covered
}

// secretsSeen reports whether the parser saw every kind: Secret that the text shows.
func (r *reading) secretsSeen(lines []string) bool {
	for i, line := range lines {
		if reSecretDecl.MatchString(line) && !r.proves(i, func(keys []yamlKey) bool {
			return slices.ContainsFunc(keys, func(k yamlKey) bool { return k.secretKind })
		}) {
			return false
		}
	}
	return true
}

// readAddedFiles reads each file that a diff adds in one whole piece.
func readAddedFiles(lines []string, refs []DiffLineRef) []*reading {
	if len(lines) != len(refs) || foreignText(lines) {
		return nil
	}
	r := &reading{valid: true}
	for h, ref := range refs {
		m := reHunkRange.FindStringSubmatch(lines[h])
		if !ref.newFile || ref.Path == "" || ref.Side != "" || m == nil || m[0] != lines[h] || m[1] != "0" || m[2] != "0" || m[3] != "1" {
			continue
		}
		start, n := h+1, hunkCount(m[4])
		if n < 1 || n > len(lines)-start {
			continue
		}
		whole := true
		for i, at := range refs[start : start+n] {
			whole = whole && at.Path == ref.Path && at.Side == DiffAdded && at.FileLine == i+1
		}
		next := start + n
		if next < len(lines) && lines[next] == noNewline && refs[next].Side == "" {
			next++
		}
		last := next == len(lines) || next == len(lines)-1 && lines[next] == ""
		if !whole || !last && (refs[next].Side != "" || refs[next].Path == ref.Path || !reHunkRange.MatchString(lines[next])) {
			continue
		}
		body := lines[start : start+n]
		alone := parseChunk(body, 0)
		if alone.usable && (&reading{chunks: []*chunk{alone}}).secretsSeen(body) {
			r.chunks = append(r.chunks, parseChunk(body, start))
		}
	}
	return []*reading{r}
}

func readDiff(lines []string) *reading {
	r := &reading{valid: true}
	accounted := make([]bool, len(lines))
	for h, line := range lines {
		m := reHunkRange.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		old, removed, added := atoi(m[1]), hunkCount(m[2]), hunkCount(m[4])
		if old < 0 || removed < 0 || added < 0 {
			continue
		}
		start, newFile := h+1, old == 0 && removed == 0
		end := start + removed + added
		whole := end <= len(lines) && end >= start
		if !whole {
			end = len(lines)
		}
		c := &chunk{start: start, end: end}
		if newFile && whole {
			body := slices.Clone(lines[start:end])
			if !slices.ContainsFunc(body, func(b string) bool { return !strings.HasPrefix(b, "+") }) {
				for i := range body {
					body[i] = body[i][1:]
				}
			}
			c = parseChunk(body, start)
		}
		for i := h; i < end; i++ {
			accounted[i] = true
		}
		r.chunks = append(r.chunks, c)
	}
	for i, line := range lines {
		if t := strings.TrimSpace(line); !accounted[i] && t != "" && t != noNewline {
			r.valid = false
		}
	}
	return r
}

func hunkCount(s string) int {
	if s == "" {
		return 1
	}
	return atoi(s)
}

// foreignText holds line breaks or bytes that a YAML parser and this scanner would read differently.
func foreignText(lines []string) bool {
	return slices.ContainsFunc(lines, func(line string) bool {
		return strings.ContainsAny(strings.TrimSuffix(line, "\r"), "\r\u0085\u2028\u2029\x00") || !utf8.ValidString(line)
	})
}

func leadingSpaces(s string, most int) int {
	n := 0
	for n < most && n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func readFences(lines []string) *reading {
	r := &reading{valid: true}
	for i := 0; i < len(lines); i++ {
		m := reFenceOpen.FindStringSubmatch(strings.TrimRight(lines[i], "\r"))
		if m == nil || m[2][0] == '`' && strings.Contains(m[3], "`") {
			continue
		}
		var body []string
		start := i + 1
		for i++; i < len(lines) && !closesFence(lines[i], m[2]); i++ {
			body = append(body, lines[i][leadingSpaces(lines[i], len(m[1])):])
		}
		r.chunks = append(r.chunks, parseChunk(body, start))
	}
	return r
}

func closesFence(line, fence string) bool {
	t := strings.TrimRight(line, " \t\r")
	t = t[leadingSpaces(t, 3):]
	return len(t) >= len(fence) && strings.Trim(t, fence[:1]) == ""
}

type yamlScope int

const (
	scopeNone yamlScope = iota
	scopeOtherKind
	scopeSecret // or not provably anything else
)

func parseChunk(lines []string, start int) *chunk {
	c := &chunk{start: start, end: start + len(lines), usable: true, keys: map[int][]yamlKey{}}
	dec := yaml.NewDecoder(strings.NewReader(strings.Join(lines, "\n")))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if err == io.EOF {
			c.parsed = true
			return c
		}
		if err != nil {
			c.usable = false
			return c
		}
		c.index(&doc, scopeNone)
	}
}

func isString(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!str" }

func (c *chunk) index(n *yaml.Node, scope yamlScope) {
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		c.usable = false
		return
	}
	if n.Kind != yaml.MappingNode {
		for _, child := range n.Content {
			c.index(child, scope)
		}
		return
	}
	kinds, unsure, secret, own := 0, false, false, ""
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Anchor != "" || k.Tag == "!!merge" || k.Value == "<<" {
			c.usable = false
		}
		switch {
		case !isString(k):
			unsure = true
		case k.Value != "kind":
			unsure = unsure || strings.EqualFold(k.Value, "kind")
		default:
			kinds++
			if !isString(v) {
				unsure = true
			} else if own = v.Value; own == "Secret" {
				secret = true
			}
		}
	}
	proven := kinds == 1 && !unsure && own != "Secret" && reKindName.MatchString(own)
	other := scope != scopeSecret && !unsure && (proven || kinds == 0 && scope == scopeOtherKind)
	inner := scope
	switch {
	case scope == scopeSecret || secret || unsure || kinds > 0 && !proven || proven && own != "List" && strings.HasSuffix(own, "List"):
		inner = scopeSecret
	case own == "List":
		inner = scopeNone
	case kinds > 0:
		inner = scopeOtherKind
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind == yaml.ScalarNode {
			at := c.start + k.Line - 1
			c.keys[at] = append(c.keys[at], yamlKey{k.Value, other, k.Value == "kind" && v.Kind == yaml.ScalarNode && v.Value == "Secret"})
		} else {
			c.index(k, inner)
		}
		c.index(v, inner)
	}
}

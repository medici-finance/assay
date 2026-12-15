package deskkit

import (
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// k8sOwnerIndex answers ONE question for the decrypted-k8s-secret rule (k8sLine): does a
// YAML parse PROVE that the data/stringData mapping on a given line belongs to an object
// that is not a Secret? Only a yes narrows the rule. Every other answer — the text does
// not parse, the line sits in a diff hunk that is not a whole new file, the owner has no
// kind or more than one, the owner carries a key that might decode as another kind (a
// tagged key, or one differing from `kind` only in case), a Secret, a typed list or a
// kind the parse cannot read encloses it, the chunk uses an anchor, alias or merge key,
// the text holds a line break the parser and a split on LF count differently, or the text
// is not valid UTF-8 or holds a NUL — is could-not-check, and the mapping is read exactly
// as it was before ownership was considered.
//
// Why it exists. The rule arms on a `kind: Secret` ANYWHERE in the text, and deskpr hands
// it a whole multi-file branch diff as one string, so one correctly sops-encrypted Secret
// beside any ConfigMap refused on the ConfigMap's plaintext `data:` with no way through
// but an audited override.
//
// Why a parse, not line segmentation. An earlier draft split the text at `---`, fence and
// hunk-header lines and compared key columns. Inside one YAML document those lines can be
// block-scalar, quoted-scalar or flow-collection content, and in a List the next item's
// `kind:` sits at exactly the column of the previous item's `data:`; both admitted
// decrypted Secret values the pre-fix rule refused. Ownership here is read from the parsed
// node tree, nothing else: the key's own mapping when it declares a kind, else the nearest
// enclosing mapping that does — the object of the document the key sits in (#7893).
//
// A text is read in every way it could be meant, and each applicable READING must prove
// the owner independently:
//
//   - a DIFF reading, when any line is a unified-diff hunk header. Each header covers the
//     lines its range counts. Only a new-file hunk (`@@ -0,0 +1,N @@`) is parsed, as the
//     whole file it is — with its `+` markers removed when every line still carries one
//     (a diff quoted in a body), as-is on deskpr's own stripDiffMetaLines surface. A
//     modification or deletion hunk is a fragment of a file and never proves an owner;
//     its reach is taken as old+new count, an over-estimate, so it can only cover more.
//     Every covering hunk must prove the owner, and a line no hunk covers (other than a
//     blank or git's no-newline note) makes the whole diff reading unprovable.
//   - a WHOLE-TEXT reading, when the entire text parses as a YAML stream (`---` and `...`
//     separators are the parser's, not a regex's).
//   - a FENCE reading of markdown code fences, paired the way CommonMark pairs them
//     (indent of at most three, same character, closer at least as long), each block
//     parsed on its own. Used only when the text is not a diff.
//
// Three conditions bind the parse itself. A chunk carrying any anchor, alias or `<<` merge
// key is could-not-check as a whole: one parsed node can then belong to several mappings
// (a ConfigMap item anchored and merged into a Secret item, a data value aliased as a
// Secret's data), so the textual parent of a key proves nothing about its owner. And a
// text holding any character the parser counts as a line break while a split on LF does
// not (k8sForeignBreak) gets no reading at all: the parser's line numbers would no longer
// name the lines k8sLine reads, and a proof taken on one line would be applied to another.
// Nor does a text that is not valid UTF-8 or holds a NUL (k8sForeignEncoding): a UTF-16
// byte-order mark makes the parser decode, and file keys for, a text the scanner never
// reads.
//
// Ownership itself is read the way the Kubernetes decoders read it, not only the way the
// YAML parser does. A key that is tagged (`!!binary` of the word decodes to `kind`) or
// that differs from `kind` only in case (the typed JSON decoder matches field names
// case-insensitively, last key winning) leaves its mapping unproven. So does an item of a
// typed list (`SecretList` and the like), which the typed decoder reads as the list's
// element type whatever kind the item declares; a bare `List` decodes each item by its
// own kind, so its items are still provable.
//
// One more condition binds every reading: every line that declares a Secret kind must
// be, in that same reading, the `kind` key of a parsed Secret mapping. A chunk boundary
// that falls inside an open scalar or flow collection leaves the chunk unparseable, so
// a Secret split across chunks to borrow another chunk's `kind:` switches the narrowing
// off for the whole text instead of passing its data.
//
// The cost of erring this way, stated rather than hidden: a mapping in a modification
// hunk always refuses beside a Secret elsewhere; so does any mapping in a chunk that uses
// anchors or merge keys, any item of a typed list, the data of any object that carries a
// non-string key, and a `data:` line the parser holds no key for (text inside a block
// scalar); so does a ConfigMap whose new-file hunk lies inside the over-estimated reach
// of a modification hunk just above it; and editing an EXISTING Secret (its `kind:` line
// in a modification hunk) beside a new ConfigMap keeps the pre-fix refusal for the whole
// diff. Those last two costs bind only an unindexed text. On the indexed branch-diff
// path (ScanDiffSecrets with DiffLineIndex refs) indexedK8sFiles lifts them for a
// COMPLETE new file: a new ConfigMap beside an edit of an existing Secret, or beside a
// modification hunk that reaches into it, passes once the new file's own YAML proves its
// owner. The data in the modification hunk itself is never proven by that path, so a
// plaintext value written into the existing Secret still refuses.
type k8sOwnerIndex struct {
	readings []*k8sReading
}

// k8sReading is one way of reading the text: a set of chunks, each parsed on its own.
type k8sReading struct {
	chunks []*k8sChunk
	valid  bool
}

// k8sChunk is a run of lines [start,end) parsed as one YAML stream. parsed is true when
// the stream is valid YAML. ok is true only when it is also free of anchors, aliases and
// merge keys; it is false for a chunk that was never a candidate (a modification hunk).
type k8sChunk struct {
	start, end int
	parsed     bool
	ok         bool
	aliased    bool
	keys       map[int][]k8sKeyRec // absolute 0-based line -> scalar keys starting on it
}

// k8sKeyRec is one scalar mapping key as the parser saw it.
type k8sKeyRec struct {
	name string
	// otherOwner: the key's object is provably not a Secret. That object is the key's
	// own mapping when it carries a `kind`, else the nearest enclosing mapping that does
	// (k8sScope): exactly one `kind`, a plain identifier that is not Secret, no complex
	// or tagged key that could add another, and no enclosing mapping is a Secret, a typed
	// list or carries a kind the parse cannot read as a plain name. An item of a bare List
	// inherits nothing from the List and must declare its own kind.
	otherOwner bool
	// secretKind: the key is `kind` and its value is the string Secret.
	secretKind bool
}

var (
	reK8sHunkRange = regexp.MustCompile(`^@@ -([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@`)
	reK8sKindName  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)
	// reK8sSecretDecl is looser than reK8sSecretKind on purpose: any spelling that
	// declares a Secret kind on a line (flow style, a doubled marker) must be accounted
	// for by a parse before any mapping is narrowed.
	reK8sSecretDecl = regexp.MustCompile(`(?:^|[^A-Za-z0-9_])"?kind"?\s*:\s*["']?Secret(?:[^A-Za-z0-9_]|$)`)
	reK8sFenceOpen  = regexp.MustCompile("^( {0,3})(`{3,}|~{3,})(.*)$")
)

func newK8sOwnerIndex(lines []string) *k8sOwnerIndex {
	idx := &k8sOwnerIndex{}
	if k8sForeignBreak(lines) || k8sForeignEncoding(lines) {
		return idx // no reading: every mapping is read as before ownership was considered
	}
	diff := false
	for _, ln := range lines {
		if reK8sHunkRange.MatchString(ln) {
			diff = true
			break
		}
	}
	if diff {
		idx.readings = append(idx.readings, k8sDiffReading(lines))
	} else if r := k8sFenceReading(lines); r != nil {
		idx.readings = append(idx.readings, r)
	}
	// A text that is not YAML at all (a diff, a markdown body) has no whole-text reading.
	// One that IS YAML always has one, even when the parse cannot prove anything (an
	// anchor, alias or merge key): that reading then fails, and with it the narrowing.
	if c := parseK8sChunk(lines, 0, len(lines)); c.parsed {
		idx.readings = append(idx.readings, &k8sReading{chunks: []*k8sChunk{c}, valid: true})
	}
	for _, r := range idx.readings {
		if r.valid {
			r.valid = r.secretsAccounted(lines)
		}
	}
	return idx
}

// ownedByOtherKind reports whether every applicable reading proves that the `name` key
// (data or stringData) starting on line i belongs to a non-Secret object.
func (idx *k8sOwnerIndex) ownedByOtherKind(i int, name string) bool {
	if len(idx.readings) == 0 {
		return false
	}
	for _, r := range idx.readings {
		ok := r.valid && r.proves(i, func(recs []k8sKeyRec) bool {
			found := false
			for _, k := range recs {
				if k.name != name {
					continue
				}
				if !k.otherOwner {
					return false
				}
				found = true
			}
			return found
		})
		if !ok {
			return false
		}
	}
	return true
}

// proves applies test to the keys on line i in every chunk covering it. No covering
// chunk, or one that did not parse, is could-not-check.
func (r *k8sReading) proves(i int, test func([]k8sKeyRec) bool) bool {
	covered := false
	for _, c := range r.chunks {
		if i < c.start || i >= c.end {
			continue
		}
		covered = true
		if !c.ok || !test(c.keys[i]) {
			return false
		}
	}
	return covered
}

// secretsAccounted reports whether every Secret-kind declaration line is, in this
// reading, the kind key of a parsed Secret mapping.
func (r *k8sReading) secretsAccounted(lines []string) bool {
	for i, ln := range lines {
		if !reK8sSecretDecl.MatchString(ln) {
			continue
		}
		if !r.proves(i, func(recs []k8sKeyRec) bool {
			for _, k := range recs {
				if k.secretKind {
					return true
				}
			}
			return false
		}) {
			return false
		}
	}
	return true
}

// indexedK8sFiles supplies an independent ownership proof only for complete
// new files in a Git-indexed diff (#8916). A Secret reference in another
// file's edit cannot be part of this YAML stream. It still arms the scan,
// including for data in fragments whose kind is outside the diff.
// Never infer file boundaries from unindexed prose or from a range alone.
func indexedK8sFiles(lines []string, refs []DiffLineRef) *k8sOwnerIndex {
	idx := &k8sOwnerIndex{}
	if len(lines) != len(refs) || k8sForeignBreak(lines) || k8sForeignEncoding(lines) {
		return idx
	}
	r := &k8sReading{valid: true}
	for h, ref := range refs {
		if !ref.newFile || ref.Path == "" || ref.Side != "" {
			continue
		}
		m := reK8sHunkRange.FindStringSubmatch(lines[h])
		if m == nil || m[0] != lines[h] || m[1] != "0" || m[2] != "0" || m[3] != "1" {
			continue
		}
		n, err := hunkCount(m[4])
		start := h + 1
		if err != nil || n < 1 || n > len(lines)-start {
			continue
		}
		end := start + n
		if !completeAddition(refs[start:end], ref.Path) {
			continue
		}
		next := end
		if next < len(lines) && lines[next] == `\ No newline at end of file` && refs[next].Side == "" {
			next++
		}
		// The next record must end the diff or start a different file.
		if next < len(lines) && (next != len(lines)-1 || lines[next] != "") &&
			(refs[next].Side != "" || refs[next].Path == ref.Path || !reK8sHunkRange.MatchString(lines[next])) {
			continue
		}
		// Parse the actual file bytes, with no second diff-marker stripping.
		body := lines[start:end]
		c := parseK8sChunk(body, 0, n)
		single := k8sReading{chunks: []*k8sChunk{c}}
		if !c.ok || !single.secretsAccounted(body) {
			continue
		}
		c.start, c.end = start, end
		c.keys = shiftK8sKeys(c.keys, start)
		r.chunks = append(r.chunks, c)
	}
	idx.readings = append(idx.readings, r)
	return idx
}

func completeAddition(refs []DiffLineRef, path string) bool {
	for i, ref := range refs {
		if ref.Path != path || ref.Side != DiffSideAdded || ref.FileLine != i+1 {
			return false
		}
	}
	return true
}

// k8sDiffReading reads a unified diff hunk by hunk (see k8sOwnerIndex).
func k8sDiffReading(lines []string) *k8sReading {
	r := &k8sReading{valid: true}
	accounted := make([]bool, len(lines))
	for h, ln := range lines {
		m := reK8sHunkRange.FindStringSubmatch(strings.TrimRight(ln, "\r"))
		if m == nil {
			continue
		}
		oldStart, e1 := strconv.Atoi(m[1])
		oldN, e2 := hunkCount(m[2])
		newN, e3 := hunkCount(m[4])
		if e1 != nil || e2 != nil || e3 != nil {
			continue // left unaccounted: the reading becomes unprovable below
		}
		accounted[h] = true
		newFile := oldStart == 0 && oldN == 0
		reach := oldN + newN
		if newFile {
			reach = newN
		}
		end := h + 1 + reach
		truncated := end > len(lines) || end < h+1
		if truncated {
			end = len(lines)
		}
		c := &k8sChunk{start: h + 1, end: end}
		if newFile && !truncated {
			body := append([]string(nil), lines[h+1:end]...)
			marked := len(body) > 0
			for _, b := range body {
				if !strings.HasPrefix(b, "+") {
					marked = false
					break
				}
			}
			if marked {
				for j := range body {
					body[j] = body[j][1:]
				}
			}
			c = parseK8sChunk(body, 0, len(body))
			c.start, c.end = h+1, end
			c.keys = shiftK8sKeys(c.keys, h+1)
		}
		for j := h + 1; j < end; j++ {
			accounted[j] = true
		}
		r.chunks = append(r.chunks, c)
	}
	for i, ln := range lines {
		if accounted[i] {
			continue
		}
		if t := strings.TrimSpace(ln); t != "" && t != `\ No newline at end of file` {
			r.valid = false
			break
		}
	}
	return r
}

// k8sForeignBreak reports whether the text holds a character the YAML parser counts as a
// line break that strings.Split(s, "\n") does not: NEL (U+0085), LINE SEPARATOR
// (U+2028), PARAGRAPH SEPARATOR (U+2029), or a CR that does not end its line (CRLF is one
// break to both). TestK8sForeignBreakCoversYAML derives the parser's break set and pins
// that this function covers every member of it.
func k8sForeignBreak(lines []string) bool {
	for _, ln := range lines {
		if strings.ContainsAny(strings.TrimSuffix(ln, "\r"), "\r\u0085\u2028\u2029") {
			return true
		}
	}
	return false
}

// k8sForeignEncoding reports whether the parser could decode the text as something other
// than the UTF-8 bytes k8sLine matches against. yaml.v3 picks its input encoding from a
// leading byte-order mark: `FF FE` or `FE FF` switches it to UTF-16, and the keys it then
// files describe a decoded text that no line of the LF split holds. Neither mark is valid
// UTF-8, so any text that is not valid UTF-8 gets no reading. A NUL gets none either: the
// parser in use refuses one as unprintable, so this is a second wall for a parser that
// someday accepts it, not a verdict-changing check today. TestK8sParseAlignment pins
// the property itself — every key a reading files is text on the line it is filed under —
// across every two-byte prefix ahead of a mapping in three encodings.
func k8sForeignEncoding(lines []string) bool {
	for _, ln := range lines {
		if !utf8.ValidString(ln) || strings.IndexByte(ln, 0) >= 0 {
			return true
		}
	}
	return false
}

func hunkCount(s string) (int, error) {
	if s == "" {
		return 1, nil
	}
	return strconv.Atoi(s)
}

func shiftK8sKeys(keys map[int][]k8sKeyRec, by int) map[int][]k8sKeyRec {
	out := make(map[int][]k8sKeyRec, len(keys))
	for k, v := range keys {
		out[k+by] = v
	}
	return out
}

// k8sFenceReading pairs markdown code fences the CommonMark way and parses each block.
// It returns nil when the text has no fenced block.
func k8sFenceReading(lines []string) *k8sReading {
	r := &k8sReading{valid: true}
	for i := 0; i < len(lines); i++ {
		m := reK8sFenceOpen.FindStringSubmatch(strings.TrimRight(lines[i], "\r"))
		if m == nil || (m[2][0] == '`' && strings.Contains(m[3], "`")) {
			continue
		}
		indent, fence := len(m[1]), m[2]
		j := i + 1
		for j < len(lines) && !isK8sFenceClose(lines[j], fence) {
			j++
		}
		body := make([]string, 0, j-i-1)
		for _, b := range lines[i+1 : j] {
			n := 0
			for n < indent && n < len(b) && b[n] == ' ' {
				n++
			}
			body = append(body, b[n:])
		}
		c := parseK8sChunk(body, 0, len(body))
		c.start, c.end = i+1, j
		c.keys = shiftK8sKeys(c.keys, i+1)
		r.chunks = append(r.chunks, c)
		i = j
	}
	if len(r.chunks) == 0 {
		return nil
	}
	return r
}

func isK8sFenceClose(line, fence string) bool {
	t := strings.TrimRight(line, " \t\r")
	n := 0
	for n < 3 && n < len(t) && t[n] == ' ' {
		n++
	}
	t = t[n:]
	return len(t) >= len(fence) && strings.Trim(t, fence[:1]) == ""
}

// parseK8sChunk parses lines[start:end] as one YAML stream and indexes every scalar
// mapping key by absolute line. A stream that uses an anchor, an alias or a merge key
// parses but is not ok: nothing in it is proven.
func parseK8sChunk(lines []string, start, end int) *k8sChunk {
	c := &k8sChunk{start: start, end: end, keys: map[int][]k8sKeyRec{}}
	dec := yaml.NewDecoder(strings.NewReader(strings.Join(lines[start:end], "\n")))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if err == io.EOF {
			break
		}
		if err != nil {
			c.keys = map[int][]k8sKeyRec{}
			return c // ok stays false: could-not-check
		}
		c.index(&doc, start, k8sScopeNone)
	}
	c.parsed = true
	if c.aliased {
		c.keys = map[int][]k8sKeyRec{}
		return c
	}
	c.ok = true
	return c
}

// k8sScope is what the enclosing objects of a node prove about its document's kind.
type k8sScope int

const (
	// k8sScopeNone: no enclosing mapping declares a kind (a document root, or an item of
	// a bare List, which is decoded by its own kind). Nothing is proven.
	k8sScopeNone k8sScope = iota
	// k8sScopeOther: the nearest enclosing kind is a plain identifier that is not Secret,
	// and nothing between it and the document root is a Secret or unreadable.
	k8sScopeOther
	// k8sScopeSecret: a Secret, a typed list, or a kind the parse cannot read encloses
	// the node. Sticky: nothing beneath it is ever proven.
	k8sScopeSecret
)

// index files every scalar key of n. A key is otherOwner when the object it belongs to
// is provably not a Secret, and the object is its DOCUMENT's: the nearest enclosing
// mapping that declares a kind (#7893). A `data:` nested under a custom resource's spec
// is that resource's setting, judged against the resource's kind, never against a Secret
// in another document. Before #7893 only the key's immediate parent mapping could prove
// it, so a nested settings block beside any Secret in the same text was read as Secret
// data.
func (c *k8sChunk) index(n *yaml.Node, base int, scope k8sScope) {
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		c.aliased = true
		return
	}
	switch n.Kind {
	case yaml.DocumentNode, yaml.SequenceNode:
		for _, ch := range n.Content {
			c.index(ch, base, scope)
		}
	case yaml.MappingNode:
		kinds, unsure, isSecret, own := 0, false, false, ""
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Anchor != "" || k.Tag == "!!merge" || k.Value == "<<" {
				c.aliased = true // the mapping's keys can come from, or reach, another node
			}
			if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
				// A complex key could carry another kind, and so could a tagged one: the
				// Kubernetes decoder resolves a `!!binary` key to the string it encodes.
				unsure = true
				continue
			}
			if k.Value != "kind" {
				if strings.EqualFold(k.Value, "kind") {
					unsure = true // the typed JSON decoder matches field names case-insensitively
				}
				continue
			}
			kinds++
			if v.Kind != yaml.ScalarNode || v.Tag != "!!str" {
				unsure = true
				continue
			}
			own = v.Value
			if own == "Secret" {
				isSecret = true
			}
		}
		proven := kinds == 1 && !unsure && own != "Secret" && reK8sKindName.MatchString(own)
		// A typed list (SecretList, ConfigMapList, …) decodes every item as its element
		// type whatever kind the item declares, so nothing under it is proven. A bare List
		// is the exception: its items are decoded each by its own kind, so an item has to
		// prove itself and inherits nothing from the List.
		typedList := proven && own != "List" && strings.HasSuffix(own, "List")
		// The mapping's own keys belong to the mapping's object: proven by its own kind
		// when it declares one, else by the kind of the document it sits in. Any key that
		// might decode as another kind (unsure) leaves the mapping unproven either way.
		other := false
		switch {
		case scope == k8sScopeSecret || unsure:
		case kinds > 0:
			other = proven
		default:
			other = scope == k8sScopeOther
		}
		// What the mapping encloses: unproven under a Secret, a typed list, or a kind the
		// parse cannot read as a plain name; reset for the items of a bare List; otherwise
		// the mapping's own kind, or the document's when it declares none.
		inner := scope
		switch {
		case scope == k8sScopeSecret || isSecret || unsure || typedList || (kinds > 0 && !proven):
			inner = k8sScopeSecret
		case own == "List":
			inner = k8sScopeNone
		case kinds > 0:
			inner = k8sScopeOther
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Kind == yaml.ScalarNode {
				line := base + k.Line - 1
				c.keys[line] = append(c.keys[line], k8sKeyRec{
					name:       k.Value,
					otherOwner: other,
					secretKind: k.Value == "kind" && v.Kind == yaml.ScalarNode && v.Value == "Secret",
				})
			} else {
				c.index(k, base, inner)
			}
			c.index(v, base, inner)
		}
	}
}

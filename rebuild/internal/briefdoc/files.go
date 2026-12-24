package briefdoc

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Refusal is a declaration this package will not guess about; Line is where it stopped.
type Refusal struct {
	Msg  string
	Line int
}

func (r *Refusal) Error() string { return r.Msg }

func refuse(msg string) error { return &Refusal{Msg: "refused: " + msg} }

// MaxScopePaths bounds one brief's declaration.
const MaxScopePaths = 4096

// DeclaredPath is one path a brief's Context files: field names.
type DeclaredPath struct {
	Path    string
	Line    int
	Planned bool
}

var (
	plannedPathRe  = regexp.MustCompile(`(?i)\((?:planned|new|future(?: [^)]*)?)\)`)
	contextFieldRe = regexp.MustCompile(`^(out-of-repo files|[a-z0-9-]+)(?: \([^)]*\))?:`)
	filesFieldRe   = regexp.MustCompile("(?i)^files?[*_`]*(?:\\s*\\([^)]*\\))?[*_`]*\\s*:")
	outsideFilesRe = regexp.MustCompile(`(?i)^files[*_]*(?:\s*\([^)]*\))?[*_]*\s*:`)
	annotationRe   = regexp.MustCompile(`^[A-Z][a-z]+$`)
	siblingNameRe  = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	filesTagRe     = regexp.MustCompile("^`?\\[([a-z][a-z0-9_-]{0,31})\\]`?(?:\\s|$)")
)

func trimSpaceLeft(s string) string { return strings.TrimLeftFunc(s, unicode.IsSpace) }

// filesReader walks a brief once, line by line. Anything that could make a human reader and this
// one disagree about which paths are declared is refused rather than guessed.
type filesReader struct {
	inContext, seenContext bool
	inBlock, found         bool // inside the files: block; a files: field was seen
	afterBlank             bool // the block ended at a blank line, so a loose continuation is ambiguous
	fence                  string
	bulletIndent           int  // indent of the last bullet, -1 after a bare line
	described              bool // that bullet carried a description, so deeper lines may wrap it
	listClosed, annotated  bool
	out                    []DeclaredPath
	seen                   map[string]bool
}

// DeclaredFileLocations returns the declared paths in order with their lines.
func DeclaredFileLocations(content string) ([]DeclaredPath, error) {
	r := &filesReader{bulletIndent: -1, seen: map[string]bool{}}
	n := 0
	for raw := range strings.SplitSeq(content, "\n") {
		n++
		had := len(r.out)
		if err := r.line(raw); err != nil {
			if refusal, ok := err.(*Refusal); ok {
				refusal.Line = n
			}
			return nil, err
		}
		for i := had; i < len(r.out); i++ {
			r.out[i].Line = n
		}
	}
	switch {
	case r.fence != "":
		return nil, &Refusal{"refused: unclosed Markdown fence; declared scope cannot be established", n}
	case r.found && len(r.out) == 0:
		return nil, &Refusal{"refused: empty Context files: declaration", n}
	}
	return r.out, nil
}

func (r *filesReader) line(raw string) error {
	line := strings.TrimSpace(raw)
	columnZero := raw == trimSpaceLeft(raw)
	unindented := strings.TrimLeft(raw, " ")
	fenceAtColumn := len(raw)-len(unindented) <= 3 && isFence(unindented)
	marker := markerText(line)
	if r.fence != "" {
		switch {
		case fenceAtColumn && strings.HasPrefix(line, r.fence) && strings.TrimSpace(strings.TrimLeft(line, r.fence[:1])) == "":
			r.fence = ""
		case strings.HasPrefix(line, "## "):
			return refuse("section heading inside fenced region; block containment is ambiguous")
		case filesFieldRe.MatchString(marker) || broadFilesMarker(marker):
			return refuse("files marker inside fenced region; block containment is ambiguous")
		}
		return nil
	}
	if isFence(line) {
		run := fenceRun(line)
		switch {
		case r.inContext && !columnZero:
			return refuse("indented Context fence may belong to a container")
		case r.inContext && (r.inBlock || r.afterBlank):
			return refuse("fence inside or following files: declaration")
		case fenceAtColumn && !(line[0] == '`' && strings.ContainsRune(line[len(run):], '`')):
			r.fence = run
		case r.inContext:
			return refuse("ambiguous Markdown fence in Context; declared scope cannot be established")
		}
		return nil
	}
	if r.inContext && (r.inBlock || r.afterBlank || strings.HasPrefix(line, "files:")) &&
		(strings.Contains(line, "<!--") || r.afterBlank && strings.HasPrefix(line, "<")) &&
		(!columnZero || !knownField(line)) {
		return refuse("HTML may hide a section boundary in declared files scope")
	}
	if strings.HasPrefix(line, "## ") {
		if r.inContext && !columnZero {
			return refuse("indented section heading in Context cannot end declared scope")
		}
		r.inContext = line == "## Context"
		if r.inContext && r.seenContext {
			return refuse("duplicate Context section")
		}
		r.seenContext = r.seenContext || r.inContext
		r.inBlock, r.afterBlank = false, false
		return nil
	}
	isMarker := outsideFilesRe.MatchString(strings.TrimLeft(line, "*_")) ||
		r.inContext && (filesFieldRe.MatchString(marker) || broadFilesMarker(marker))
	if isMarker && (!r.inContext || !columnZero) {
		return refuse("files: field must be at column zero in Context")
	}
	if !r.inContext {
		return nil
	}
	otherField := columnZero && contextFieldRe.MatchString(line)
	first := strings.HasPrefix(line, "files:")
	switch {
	case isMarker && !first:
		return refuse("unsupported Context files: field marker")
	case first:
		if r.found {
			return refuse("duplicate Context files: declaration")
		}
		r.inBlock, r.found = true, true
		if line = strings.TrimSpace(strings.TrimPrefix(line, "files:")); line == "" {
			return nil
		}
	case !r.inBlock:
		if !r.afterBlank {
			return nil
		}
		switch {
		case columnZero && knownField(line):
			r.afterBlank = false
		case otherField:
			return refuse("unknown Context field after files: declaration")
		case line != "" && (!columnZero || listPrefix(line) != 0 || line[0] == '`' || line[0] == '>'):
			return refuse("ambiguous files: list continuation after blank line")
		}
		return nil
	case line == "" || columnZero && knownField(line):
		r.inBlock, r.afterBlank = false, line == ""
		return nil
	case otherField:
		return refuse("unknown Context field inside files: declaration")
	}
	return r.entry(raw, line, columnZero)
}

func (r *filesReader) entry(raw, line string, columnZero bool) error {
	if r.annotated {
		return refuse("prose line inside Context files: list; only one sentence may follow the list, as its last line")
	}
	indent := len(raw) - len(trimSpaceLeft(raw))
	wrap := r.described && indent > r.bulletIndent && listPrefix(line) == 0 && !strings.HasPrefix(line, ">")
	paths, desc, err := declarationLine(line)
	if err != nil {
		if wrap {
			return nil
		}
		if columnZero && r.listClosed && r.isAnnotation(line) {
			r.annotated = true
			return nil
		}
		return err
	}
	if strings.HasPrefix(strings.TrimSpace(raw), "- ") {
		r.bulletIndent, r.described = indent, desc
	} else if !wrap {
		r.bulletIndent, r.described = -1, false
	}
	r.listClosed = r.bulletIndent >= 0 || strings.HasSuffix(line, ".")
	for _, decl := range paths {
		expanded, err := ExpandDeclaration(decl.Path)
		if err != nil {
			return err
		}
		for _, p := range expanded {
			if !r.seen[p] {
				r.seen[p] = true
				r.out = append(r.out, DeclaredPath{Path: p, Planned: decl.Planned})
			}
			if len(r.out) > MaxScopePaths {
				return refuse("Context files: exceeds declaration limit")
			}
		}
	}
	return nil
}

func knownField(line string) bool {
	m := contextFieldRe.FindStringSubmatch(line)
	return m != nil && slices.Contains([]string{"facts", "layering", "design-fit", "single-point-of-failure",
		"risk-answers", "layout", "out-of-repo files"}, m[1])
}

// markerText strips every quote, bullet and emphasis mark a line could hide a field name behind.
func markerText(line string) string {
	for {
		before := line
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, ">"); ok {
			line = rest
		} else if n := listPrefix(line); n != 0 {
			line = line[n:]
		} else {
			line = strings.TrimLeft(line, "*_`")
		}
		if line == before {
			return strings.ToLower(line)
		}
	}
}

func broadFilesMarker(line string) bool {
	tail, ok := strings.CutPrefix(line, "files")
	return ok && (tail == "" || strings.ContainsAny(tail[:1], ":*_`(") || tail != trimSpaceLeft(tail))
}

// listPrefix is the length of a bullet or ordered-list mark, or 0.
func listPrefix(line string) int {
	if line == "" {
		return 0
	}
	i := 1
	if !strings.ContainsRune("-*+", rune(line[0])) {
		for i = 0; i < len(line) && line[i] >= '0' && line[i] <= '9'; i++ {
		}
		if i == 0 || i == len(line) || line[i] != '.' && line[i] != ')' {
			return 0
		}
		i++
	}
	if i == len(line) || line[i:] != trimSpaceLeft(line[i:]) {
		return i
	}
	return 0
}

// isAnnotation accepts one plain sentence after the list that names nothing undeclared.
func (r *filesReader) isAnnotation(line string) bool {
	if strings.IndexFunc(line, func(c rune) bool { return c < 0x20 || c > 0x7e }) >= 0 || listPrefix(line) != 0 ||
		strings.ContainsAny(line, "`*_{}[]<>|\\,;+():\"#?!=$&@%~") || strings.Contains(line, "..") || !strings.HasSuffix(line, ".") {
		return false
	}
	words := strings.Fields(strings.TrimSuffix(line, "."))
	if len(words) < 4 || !annotationRe.MatchString(words[0]) {
		return false
	}
	if slices.ContainsFunc(r.out, func(d DeclaredPath) bool { return !strings.Contains(d.Path, "/") || strings.HasSuffix(d.Path, ".") }) {
		return false
	}
	for _, w := range words {
		named := strings.TrimSuffix(w, "/")
		if strings.ContainsAny(w, "/.") && !slices.ContainsFunc(r.out, func(d DeclaredPath) bool {
			return named != "" && (d.Path == named || strings.HasPrefix(d.Path, named+"/"))
		}) {
			return false
		}
	}
	return true
}

// declarationLine reads the paths on one line; described means prose follows them.
func declarationLine(line string) (paths []DeclaredPath, described bool, err error) {
	line, _, described = strings.Cut(line, " — ")
	line = strings.TrimSpace(strings.TrimPrefix(line, "- "))
	fail := func(msg string) ([]DeclaredPath, bool, error) { return nil, false, refuse(msg) }
	for line != "" {
		line = strings.TrimSpace(line)
		if line == "their tests," {
			break
		}
		if strings.HasPrefix(line, "**") {
			_, rest, ok := strings.Cut(line[2:], "**")
			if !ok {
				return fail("unclosed Context files: action annotation")
			}
			line = strings.TrimSpace(rest)
			continue
		}
		var d DeclaredPath
		if rest, ok := strings.CutPrefix(line, "NEW "); ok {
			if rest = strings.TrimSpace(rest); strings.HasPrefix(rest, "`") {
				line, d.Planned = rest, true
			}
		}
		if strings.HasPrefix(line, "`") {
			quoted, rest, ok := strings.Cut(line[1:], "`")
			if !ok {
				return fail("unclosed Context files: path quote")
			}
			d.Path, line = TrimScopeAnnotation(quoted), rest
			d.Planned = d.Planned || plannedPathRe.MatchString(quoted[len(d.Path):])
		} else {
			i, braces := 0, 0
			for ; i < len(line); i++ {
				c := line[i]
				if c == '{' {
					braces++
				} else if c == '}' {
					braces--
				} else if c == ' ' || c == '\t' || braces == 0 && strings.IndexByte(",;+(", c) >= 0 {
					break
				}
			}
			d.Path, line = line[:i], line[i:]
		}
		if d.Path == "" {
			return fail("empty Context files: path")
		}
		line = strings.TrimSpace(line)
		for {
			for strings.HasPrefix(line, "(") {
				i := strings.IndexByte(line, ')')
				if i < 0 {
					return fail("unclosed Context files: annotation")
				}
				d.Planned = d.Planned || plannedPathRe.MatchString(line[:i+1])
				line = strings.TrimSpace(line[i+1:])
			}
			rest, ok := strings.CutPrefix(line, "and tests")
			if !ok || rest != "" && rest != "." && !strings.ContainsAny(rest[:1], " ,(") {
				break
			}
			line = strings.TrimSpace(rest)
		}
		paths = append(paths, d)
		switch {
		case strings.HasPrefix(line, ":"):
			return paths, true, nil
		case line == "" || line == "." || line == "their tests,":
			return paths, described, nil
		case strings.IndexByte(",;+", line[0]) >= 0:
			line = strings.TrimSpace(line[1:])
		case strings.HasPrefix(line, "and "):
			line = strings.TrimSpace(line[4:])
		default:
			return fail("unsupported Context files: declaration tail " + line)
		}
	}
	return paths, described, nil
}

// TrimScopeAnnotation drops trailing " (note)" groups from a quoted path.
func TrimScopeAnnotation(p string) string {
	for strings.HasSuffix(p, ")") {
		open := strings.LastIndexByte(p, '(')
		if open <= 0 {
			return p
		}
		r, _ := utf8.DecodeLastRuneInString(p[:open])
		inner, head := p[open+1:len(p)-1], strings.TrimRightFunc(p[:open], unicode.IsSpace)
		if !unicode.IsSpace(r) || strings.TrimSpace(inner) == "" || strings.ContainsRune(inner, ')') || head == "" {
			return p
		}
		p = head
	}
	return p
}

// ExpandDeclaration expands {a,b} choices and refuses anything but plain repository paths,
// `dir/**` and one `../sibling/` prefix.
func ExpandDeclaration(decl string) ([]string, error) {
	bad := refuse("unsupported Context files: path " + fmt.Sprintf("%q", decl))
	if len(decl) == 0 || len(decl) > 4096 || strings.ContainsAny(decl, "\\:<>") || strings.Contains(decl, "...") ||
		strings.Contains(decl, "…") || strings.IndexFunc(decl, spaceOrControl) >= 0 {
		return nil, bad
	}
	outside, sibling := strings.CutPrefix(decl, "../")
	if strings.Contains(decl, "**") {
		dir, recursive := strings.CutSuffix(decl, "/**")
		_, rel, _ := strings.Cut(strings.TrimPrefix(dir, "../"), "/")
		if !recursive || dir == "" || strings.ContainsAny(dir, "*?[") || sibling && rel == "" {
			return nil, bad
		}
	}
	if sibling {
		if name, _, ok := strings.Cut(outside, "/"); !ok || !siblingName(name) {
			return nil, bad
		}
	}
	pending := []string{decl}
	var out []string
	for len(pending) > 0 {
		p := pending[0]
		pending = pending[1:]
		if i := strings.IndexByte(p, '{'); i >= 0 {
			group, tail, closed := strings.Cut(p[i+1:], "}")
			choices := strings.Split(group, ",")
			if !closed || len(choices) < 2 || strings.Contains(group, "{") || slices.Contains(choices, "") {
				return nil, bad
			}
			for _, choice := range choices {
				pending = append(pending, p[:i]+choice+tail)
			}
			if len(pending)+len(out) > 256 {
				return nil, bad
			}
			continue
		}
		p = strings.TrimSuffix(p, "/")
		check, ok := p, true
		if sibling {
			_, check, ok = SiblingDeclaration(p)
		}
		_, globErr := path.Match(p, "")
		if !ok || !CanonicalRepoPath(check) || strings.ContainsAny(p, "{},`\"'") || globErr != nil {
			return nil, bad
		}
		out = append(out, p)
	}
	return out, nil
}

func spaceOrControl(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }

// CanonicalRepoPath reports a clean repository-relative path outside .git.
func CanonicalRepoPath(p string) bool {
	if p == "" || len(p) > 4096 || p == "." || p[0] == '/' || path.Clean(p) != p || strings.ContainsAny(p, "\\:") ||
		strings.IndexFunc(p, spaceOrControl) >= 0 {
		return false
	}
	parts := strings.Split(p, "/")
	return !slices.Contains(parts, "..") && !slices.Contains(parts, ".git")
}

func siblingName(name string) bool {
	return siblingNameRe.MatchString(name) && name != "." && name != ".." && name != ".git"
}

// SiblingDeclaration splits ../<sibling>/<path>.
func SiblingDeclaration(decl string) (sibling, rel string, ok bool) {
	rest, up := strings.CutPrefix(decl, "../")
	sibling, rel, found := strings.Cut(rest, "/")
	if !up || !found || !siblingName(sibling) || !CanonicalRepoPath(rel) || path.Clean(decl) != decl {
		return "", "", false
	}
	return sibling, rel, true
}

// BriefFilesTags returns the [tag] marks on the first files: field's entries. It is deliberately
// looser than DeclaredFileLocations: any section counts.
func BriefFilesTags(text string) (tags []string) {
	lines := strings.Split(text, "\n")
	if strings.TrimSpace(lines[0]) == "---" {
		if i := slices.IndexFunc(lines[1:], func(l string) bool { return strings.TrimSpace(l) == "---" }); i >= 0 {
			lines = lines[i+2:]
		}
	}
	take := func(entry string) {
		if m := filesTagRe.FindStringSubmatch(strings.TrimSpace(entry)); m != nil {
			tags = append(tags, m[1])
		}
	}
	fence := ""
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if f := fenceRun(t); f != "" {
			if fence == "" {
				fence = f
			} else if f[0] == fence[0] && len(f) >= len(fence) && strings.TrimSpace(t[len(f):]) == "" {
				fence = ""
			}
			continue
		}
		rest, ok := strings.CutPrefix(t, "files:")
		if fence != "" || !ok {
			continue
		}
		if strings.TrimSpace(rest) != "" {
			take(rest)
			return tags
		}
		for _, next := range lines[i+1:] {
			item := strings.TrimSpace(next)
			if entry, ok := strings.CutPrefix(item, "- "); ok {
				take(entry)
			} else if item == "" || !strings.HasPrefix(next, " ") && !strings.HasPrefix(next, "\t") {
				break
			}
		}
		return tags
	}
	return nil
}

// fenceRun is a code fence's run of marks, or "".
func fenceRun(t string) string {
	if !isFence(t) {
		return ""
	}
	return t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
}

package tree

import (
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
)

// tickExts are the file kinds that a backticked path is taken to name.
var tickExts = []string{".md", ".yaml", ".yml", ".go", ".ts", ".sh"}

// ExamplesFile marks a directory of examples kept word for word.
const ExamplesFile = ".statusgen-fixtures"

// docPaths lists CLAUDE.md and every markdown file under docs/ and spec/. A directory under docs/streams/
// that holds an ExamplesFile is a corpus of examples and opts out. A register page that
// is rendered from entries is output, not something anybody wrote.
func (l *loader) docPaths() []string {
	t := l.t
	opted := func(p string) bool {
		for d := path.Dir(p); strings.HasPrefix(d, streamsDir+"/"); d = path.Dir(d) {
			if t.Paths[d+"/"+ExamplesFile] != Absent {
				return true
			}
		}
		return false
	}
	var out []string
	for p, k := range t.Paths {
		rendered := p == streamsDir+"/FINDINGS.md" && t.Paths[streamsDir+"/findings"] == Dir && len(t.Reg.Findings) > 0 ||
			p == streamsDir+"/INTAKE.md" && t.Paths[streamsDir+"/intake"] == Dir && len(t.Reg.Intake) > 0
		if (k == File || k == Exec) && !rendered && (p == "CLAUDE.md" || (strings.HasPrefix(p, "docs/") || strings.HasPrefix(p, "spec/")) && strings.HasSuffix(p, ".md") && !opted(p)) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// readDocs reads every document once and resolves what it points at.
func (l *loader) readDocs() {
	paths := l.docPaths()
	l.src.fetch(paths)
	l.t.Docs = make([]*Doc, len(paths))
	each(len(paths), func(i int) {
		d := &Doc{Path: paths[i]}
		l.t.Docs[i] = d
		raw, err := l.src.read(d.Path)
		if err != nil {
			l.gap(d.Path, err, false)
			return
		}
		if !strings.HasPrefix(d.Path, "spec/") { // of a specification only the header counts
			d.scan(string(raw))
		}
		if d.State, err = l.docState(d.Path, raw); err != nil && !l.gapped(d.Path) {
			l.gap(d.Path, err, false)
		}
		head := func(label string) string {
			return legacy.DocHeader(strings.ReplaceAll(string(raw), "\r\n", "\n"), label)
		}
		d.Lost = (d.State == "approved" || d.State == "routed") && !strings.HasPrefix(d.Path, archiveDir+"/") && head("**Status:**") != "" && head("**Routes-to:**") == ""
		for j := range d.Links {
			d.Links[j].OK = l.resolve(d.Path, &d.Links[j])
		}
	})
}

// sizes counts the words of files that need not be documents.
func (l *loader) sizes(files []string) {
	l.t.Sizes = map[string]int{}
	for _, p := range files {
		if k := l.t.Paths[p]; k != File && k != Exec {
			continue
		}
		raw, err := l.src.read(p)
		if err != nil {
			l.gap(p, err, false)
			continue
		}
		l.t.Sizes[p] = len(strings.Fields(string(raw)))
	}
}

// docState reads frontmatter only where a status line is in it: most pages have none.
func (l *loader) docState(p string, raw []byte) (string, error) {
	m := map[string]any(nil)
	if f, ok := l.files[p]; ok {
		m = f.Meta
	} else if fm, _, err := split(string(raw)); err == nil && strings.Contains("\n"+fm, "\nstatus:") {
		f, _, err := parseFront(raw)
		if err != nil {
			return "", err
		}
		m = f.m
	}
	if s := metaText(m, "status"); s != "" {
		return strings.ToLower(strings.TrimSpace(s)), nil
	}
	return legacy.DocState(strings.ReplaceAll(string(raw), "\r\n", "\n")), nil
}

// notProse are the frontmatter lists that hold commands, patterns and quotes, where the shape of
// a link means something else.
var notProse = []string{"checks", "holds"}

// scan finds the markdown links outside code, and the backticked paths of the files that promise
// to keep them right.
func (d *Doc) scan(raw string) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	ticks := d.Path == "CLAUDE.md" || strings.HasPrefix(d.Path, streamsDir+"/")
	links := strings.Contains(raw, "](")
	var plain strings.Builder // raw without code, line for line
	fence, record, seen := "", "", map[string]bool{}
	n, key, last := 0, "", 1 // the last line of the frontmatter
	if front, _, err := split(raw); err == nil {
		last += 1 + strings.Count(front, "\n")
	}
	for l := range strings.SplitSeq(raw, "\n") {
		n++
		d.Words += countWords(l)
		if n > 1 && n <= last {
			if l != "" && !strings.ContainsRune(" \t-#", rune(l[0])) {
				key, _, _ = strings.Cut(l, ":")
			}
			if slices.Contains(notProse, key) {
				plain.WriteByte('\n')
				continue
			}
		}
		t := strings.TrimSpace(l)
		if h := recordHeading(t); h != "" && !seen[h] {
			record, seen[h] = h, true
		} else if strings.HasPrefix(t, "## ") {
			record = ""
		}
		if ticks && record == "" && strings.IndexByte(l, '`') >= 0 {
			d.ticks(l, n)
		}
		if links {
			switch {
			case fence != "":
				if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]+" \t") == "" {
					fence = ""
				}
			case strings.HasPrefix(t, "```"), strings.HasPrefix(t, "~~~"):
				fence = t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
			default:
				uncode(&plain, l)
			}
			plain.WriteByte('\n')
		}
	}
	if links {
		d.links(plain.String())
	}
	slices.SortStableFunc(d.Links, func(a, b Link) int { return a.Line - b.Line })
}

func countWords(s string) (n int) {
	in := false
	for i := 0; i < len(s); i++ {
		space := s[i] == ' ' || s[i] == '\t' || s[i] == '\r'
		if !space && !in {
			n++
		}
		in = !space
	}
	return n
}

// recordHeading names the sections that report the past: a path there may be gone since.
func recordHeading(t string) string {
	const proof = "## Proof it can fail"
	if t == "## Evidence" {
		return t
	}
	if t == proof || strings.HasPrefix(t, proof+" ") {
		return proof
	}
	return ""
}

// uncode writes l without its inline code spans. A span ends at a run of as many backticks as
// opened it; a run nothing closes is plain text.
func uncode(b *strings.Builder, l string) {
	for {
		i := strings.IndexByte(l, '`')
		if i < 0 {
			b.WriteString(l)
			return
		}
		b.WriteString(l[:i])
		run := l[i : len(l)-len(strings.TrimLeft(l[i:], "`"))]
		l = l[i+len(run):]
		for at := 0; ; {
			j := strings.IndexByte(l[at:], '`')
			if j < 0 {
				b.WriteString(run)
				break
			}
			end := len(l) - len(strings.TrimLeft(l[at+j:], "`"))
			if end-at-j == len(run) {
				l = l[end:]
				break
			}
			at = end
		}
	}
}

func pathByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '/' || c == '-'
}

// ticks collects `dir/file.ext` spans. A bare file name is too vague to check, and a path marked
// (planned), (new) or (future ...) says itself that it is not there yet.
func (d *Doc) ticks(l string, line int) {
	for i := strings.IndexByte(l, '`'); i >= 0 && i < len(l); {
		j := i + 1
		for j < len(l) && pathByte(l[j]) {
			j++
		}
		if j == len(l) || l[j] != '`' || !slices.Contains(tickExts, path.Ext(l[i+1:j])) || l[i+1] == '.' && path.Ext(l[i+1:j]) == l[i+1:j] {
			next := strings.IndexByte(l[i+1:], '`')
			if next < 0 {
				return
			}
			i += 1 + next
			continue
		}
		p, rest := l[i+1:j], l[j+1:]
		if !skipTarget(p) && !strings.HasPrefix(p, "../") && strings.Contains(p, "/") && !planned(rest) {
			d.Links = append(d.Links, Link{Line: line, Target: p, Tick: true})
		}
		next := strings.IndexByte(rest, '`')
		if next < 0 {
			return
		}
		i = j + 1 + next
	}
}

func planned(rest string) bool {
	rest, ok := strings.CutPrefix(rest, " (")
	word, _, closed := strings.Cut(rest, ")")
	return ok && closed && (word == "planned" || word == "new" || strings.HasPrefix(word, "future"))
}

// links collects [text](target) from text whose code is already gone.
func (d *Doc) links(s string) {
	from, line, counted := 0, 1, 0
	for {
		j := strings.Index(s[from:], "](")
		if j < 0 {
			return
		}
		j += from
		start := max(from, strings.LastIndexByte(s[from:j], ']')+from+1)
		open := strings.IndexByte(s[start:j], '[')
		end := strings.IndexByte(s[j+2:], ')')
		if open < 0 || end <= 0 {
			from = j + 2
			if end < 0 {
				return
			}
			continue
		}
		open, end = open+start, end+j+2
		target := strings.TrimSpace(s[j+2 : end])
		line += strings.Count(s[counted:open], "\n")
		counted = open
		if !skipTarget(target) {
			d.Links = append(d.Links, Link{Line: line, Target: target, Text: s[open+1 : j]})
		}
		from = end + 1
	}
}

// skipTarget drops what no file check can answer: addresses, anchors, site paths and patterns.
func skipTarget(t string) bool {
	return t == "" || strings.HasPrefix(t, "http") || t[0] == '#' || t[0] == '/' || strings.ContainsAny(t, "<>* ")
}

// resolve says whether a link's target is there. Outside the repository is not ours to say, and
// Pass. Unknown is a file that may have gone since, where history cannot say so.
func (l *loader) resolve(doc string, k *Link) fact.Result {
	target := k.Target
	if i := strings.IndexByte(target, '#'); i > 0 {
		target = target[:i]
	}
	at := []string{path.Join(path.Dir(doc), target)}
	if !k.Tick && (at[0] == ".." || strings.HasPrefix(at[0], "../")) {
		return fact.Pass
	}
	if k.Tick {
		at = append(at, path.Clean(target))
		for d := path.Dir(doc); d != "."; d = path.Dir(d) { // a whole example repository inside this one
			if l.t.Paths[d+"/.assay-versions"] != Absent || l.t.Paths[d+"/STATUS.md"] != Absent {
				at = append(at, path.Join(d, target))
				break
			}
		}
	}
	if slices.ContainsFunc(at, l.there) {
		return fact.Pass
	}
	return l.wasThere(doc, at)
}

// wasThere: a brief is history, so it may name a file that is gone since. A name that never was a
// file is still wrong, and so is a link to a page of the board, which must follow that page.
func (l *loader) wasThere(doc string, at []string) fact.Result {
	board := func(p string) bool {
		return strings.HasPrefix(p, streamsDir+"/") || strings.HasPrefix(p, archiveDir+"/")
	}
	g := l.t.Git
	if at = slices.DeleteFunc(at, board); !board(doc) || len(at) == 0 {
		return fact.Fail
	}
	switch {
	case slices.ContainsFunc(at, func(p string) bool { return g.Touched[p] != nil }):
		return fact.Pass
	case g.Err != nil || g.Shallow:
		return fact.Unknown
	}
	return fact.Fail
}

// there also looks where a stream goes when it is archived: links to it stay good.
func (l *loader) there(p string) bool {
	if l.src.exists(p) {
		return true
	}
	s, ok := strings.CutPrefix(p, streamsDir+"/")
	return ok && l.src.exists(archiveDir+"/"+s)
}

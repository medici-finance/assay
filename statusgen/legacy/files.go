package legacy

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	inputsRe     = regexp.MustCompile(`^inputs:\s*(.*)$`)
	filesLabelRe = regexp.MustCompile(`^[*_]*files[*_]*:[*_]*\s*(.*)$`)
	labelRe      = regexp.MustCompile("^[*_]*[A-Za-z][A-Za-z0-9 /'-]*(?:\\([^)]*\\)?[^:`]*)?[*_]*:|^facts\\b")
	linkRe       = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	pathRe       = regexp.MustCompile(`^(?:\.\./)*[A-Za-z0-9_.@+-]+(?:/[A-Za-z0-9_.@+-]+)*/?$`)
	lineRefRe    = regexp.MustCompile(`:\d+(?:-\d+)?$`)
	rootFiles    = map[string]bool{"Makefile": true, "Dockerfile": true, "LICENSE": true, "NOTICE": true, "CODEOWNERS": true}
	glossRe      = regexp.MustCompile(`\s+\([^()]*\)$`)
	joiners      = map[string]bool{"and": true, "plus": true, "+": true, "&": true, "/": true, "new": true, "planned": true,
		"add": true, "edit": true, "amend": true, "create": true, "update": true, "extend": true, "delete": true, "remove": true}
)

// Files reads the `files:` label of a brief's Context section. paths holds only what is
// plainly a path in the list itself. Everything else that might have been one is in prob.
func Files(body string) (paths, prob []string) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	from, to, ok := section(lines, func(h string) bool { return len(h) >= 7 && strings.EqualFold(h[:7], "context") })
	if !ok {
		return nil, nil
	}
	units, short := fileUnits(mask(lines[from:to]), filesLabelRe)
	f := files{seen: map[string]bool{}}
	for _, u := range units {
		f.unit(linkRe.ReplaceAllString(u, "$1"))
	}
	if short != "" {
		f.refuse("files-cut-short", short)
	}
	return f.paths, f.prob
}

// Inputs reads the `inputs:` label of the same section: every entry as it is written, for a rule to
// judge. It is nil without the label, and empty when the label has nothing after it.
func Inputs(body string) []string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	from, to, ok := section(lines, func(h string) bool { return len(h) >= 7 && strings.EqualFold(h[:7], "context") })
	if !ok {
		return nil
	}
	lines = mask(lines[from:to])
	if !slices.ContainsFunc(lines, inputsRe.MatchString) {
		return nil
	}
	out := []string{}
	units, _ := fileUnits(lines, inputsRe)
	for _, u := range units {
		u, _, _ = strings.Cut(u, "—")
		for _, p := range strings.FieldsFunc(u, func(r rune) bool { return strings.ContainsRune(",; \t", r) }) {
			if n := len(p); n > 2 && p[0] == '`' && p[n-1] == '`' {
				p = p[1 : n-1]
			}
			if p = strings.TrimPrefix(p, "./"); !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// fileUnits returns the inline value or each bullet, with its indented continuation lines.
// short is the line that ended the list without being a label or a break.
func fileUnits(lines []string, label *regexp.Regexp) (units []string, short string) {
	at, open := -1, false // open: the line before ended in a comma, so the list goes on
	for i, l := range lines {
		if m := label.FindStringSubmatch(l); m != nil {
			if at = i + 1; m[1] != "" {
				units = append(units, m[1])
			}
			open = strings.HasSuffix(m[1], ",")
			break
		}
	}
	if at < 0 {
		return nil, ""
	}
	for ; at < len(lines) && len(units) == 0 && strings.TrimSpace(lines[at]) == ""; at++ {
	}
	inline := len(units) > 0
	for ; at < len(lines); at++ {
		l, t := lines[at], strings.TrimSpace(lines[at])
		bullet := strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ")
		switch {
		case t == "":
			return units, ""
		case bullet && !inline:
			units = append(units, t[2:])
		case len(units) > 0 && !bullet && (l != t || open) && !labelRe.MatchString(l) || l != t && len(units) > 0:
			units[len(units)-1] += " " + strings.TrimPrefix(t, "- ")
		case labelRe.MatchString(l) || bullet || heading1(l):
			return units, ""
		default:
			return units, t
		}
		open = strings.HasSuffix(t, ",")
	}
	return units, ""
}

func heading1(l string) bool { n, _ := heading(l); return n > 0 }

type files struct {
	paths, prob []string
	seen        map[string]bool
}

func (f *files) refuse(class, text string) {
	if r := []rune(text); len(r) > 80 {
		text = string(r[:80])
	}
	f.prob = append(f.prob, class+": "+text)
}

// unit reads one list value. The list ends at a dash that starts a remark; what a remark or
// a parenthesis names is not declared.
func (f *files) unit(s string) {
	if strings.Count(s, "`")%2 != 0 {
		f.refuse("files-unclosed", s)
		return
	}
	depth, remark, nested := 0, false, false
	var words []string
	for i := 0; i < len(s); {
		switch rest := s[i:]; {
		case s[i] == '`':
			n := strings.IndexByte(rest[1:], '`')
			tok := strings.TrimSpace(rest[1 : 1+n])
			i += n + 2
			if depth > 0 || remark {
				if t := lineRefRe.ReplaceAllString(tok, ""); pathRe.MatchString(t) && strings.Contains(t, "/") {
					f.refuse("files-mention", tok)
				}
				continue
			}
			f.token(tok, true, &nested)
		case s[i] == '(':
			depth++
			i++
		case s[i] == ')':
			depth = max(depth-1, 0)
			i++
		case depth > 0 || remark:
			i++
		case strings.HasPrefix(rest, "— ") || strings.HasPrefix(rest, "– ") || strings.HasPrefix(rest, "- ") && i > 0:
			remark = true
		case strings.ContainsRune(" \t,;", rune(s[i])):
			i++
		default:
			n, brace := 0, 0
			for ; n < len(rest) && (brace > 0 || !strings.ContainsRune(" \t,;`(", rune(rest[n]))); n++ {
				switch rest[n] {
				case '{':
					brace++
				case '}':
					brace--
				}
			}
			if w := strings.Trim(rest[:n], "*_"); w != "" && !f.token(strings.TrimRight(w, ".:"), false, &nested) {
				words = append(words, w)
			}
			i += n
		}
	}
	if len(words) > 0 && !strings.EqualFold(strings.Trim(words[0], ".:"), "none") {
		f.refuse("files-word", strings.Join(words, " "))
	}
}

// token takes one candidate. It is false only for a bare word that is not shaped like a path.
func (f *files) token(tok string, quoted bool, nested *bool) bool {
	tok = strings.TrimSuffix(lineRefRe.ReplaceAllString(glossRe.ReplaceAllString(tok, ""), ""), ",")
	if a, rest, ok := strings.Cut(tok, "{"); ok && !strings.Contains(a, "}") {
		if list, z, ok := strings.Cut(rest, "}"); ok && strings.Contains(list, ",") && !strings.ContainsAny(list+z, "{} ") {
			for _, x := range strings.Split(list, ",") {
				f.token(a+x+z, true, nested)
			}
			return true
		}
	}
	slash, ext := strings.Contains(tok, "/"), path.Ext(tok)
	switch {
	case tok == "" || joiners[strings.ToLower(tok)]:
	case strings.ContainsAny(tok, "*{}<>$…"):
		f.refuse("files-pattern", tok)
	case tok[0] == '~' || tok[0] == '/' || strings.Contains(tok, "://"):
		f.refuse("files-outside", tok)
	case !pathRe.MatchString(tok):
		if !quoted {
			return false
		}
		f.refuse("files-word", tok)
	case slash && len(ext) < 2 && tok[0] != '.' && strings.Count(tok, "/") == 1 && !strings.HasSuffix(tok, "/"):
		f.refuse("files-two-words", tok) // a directory, a repository or a brief id
	case slash && (quoted || len(ext) > 1 || strings.HasSuffix(tok, "/") || strings.Count(tok, "/") > 1):
		*nested = true
		f.add(tok)
	case !slash && *nested && (len(ext) > 1 || rootFiles[tok]):
		f.refuse("files-no-directory", tok) // a sibling of the path before it, or a file at the root
	case !slash && (len(ext) > 1 || rootFiles[tok]):
		f.add(tok)
	case !quoted:
		return false
	default:
		f.refuse("files-word", tok)
	}
	return true
}

func (f *files) add(p string) {
	if !f.seen[p] {
		f.seen[p] = true
		f.paths = append(f.paths, p)
	}
}

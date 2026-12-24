package loop

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// Scope is a path prefix a brief may write below, in this repository or in the checkout beside it named Repo.
type Scope struct{ Repo, Prefix string }

func (s Scope) String() string {
	if s.Repo != "" {
		return "../" + s.Repo + "/" + s.Prefix
	}
	return s.Prefix
}

// Scoped is an item and where it writes. Known is false when its brief does not say.
type Scoped struct {
	ID     string
	Scopes []Scope
	Known  bool
}

// ScopesOf reads the write scopes from a brief: its write-scopes field, or else the files: list of its context.
func ScopesOf(id, brief string) Scoped {
	front, body := splitFront(brief)
	entries, declared := frontList(front, "write-scopes")
	if !declared {
		entries = contextFiles(body)
	}
	out := Scoped{ID: id}
	for _, e := range entries {
		if s, ok := scopeOf(e); ok && !slices.Contains(out.Scopes, s) {
			out.Scopes = append(out.Scopes, s)
		}
	}
	out.Known = declared || len(out.Scopes) > 0
	return out
}

func splitFront(content string) (front, body []string) {
	lines := strings.Split(content, "\n")
	fence := func(line string) bool { return strings.TrimSpace(line) == "---" }
	if fence(lines[0]) {
		if end := slices.IndexFunc(lines[1:], fence); end >= 0 {
			return lines[1 : 1+end], lines[2+end:]
		}
	}
	return nil, lines
}

// FrontList reads a list from a brief's frontmatter without a YAML parser, so that one bad field does not hide it.
func FrontList(brief, key string) (items []string, found bool) {
	front, _ := splitFront(brief)
	return frontList(front, key)
}

func frontList(front []string, key string) (items []string, found bool) {
	for i, line := range front {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), key+":")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if inner, ok := strings.CutPrefix(rest, "["); ok {
			for p := range strings.SplitSeq(strings.TrimSuffix(inner, "]"), ",") {
				if v := strings.TrimSpace(strings.Trim(strings.TrimSpace(p), `"'`)); v != "" {
					items = append(items, v)
				}
			}
			return items, true
		}
		if rest != "" {
			return []string{strings.Trim(rest, `"'`)}, true
		}
		for _, line := range front[i+1:] {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if line != "-" && !strings.HasPrefix(line, "- ") {
				break
			}
			if v := strings.Trim(strings.TrimSpace(line[1:]), `"'`); v != "" {
				items = append(items, v)
			}
		}
		return items, true
	}
	return nil, false
}

var (
	quoted     = regexp.MustCompile("`([^`]+)`")
	annotation = regexp.MustCompile(`\([^()]*\)`)
)

func contextFiles(body []string) (entries []string) {
	at := slices.IndexFunc(body, func(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "files:") })
	if at < 0 {
		return nil
	}
	if rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body[at]), "files:")); rest != "" {
		for _, m := range quoted.FindAllStringSubmatch(rest, -1) {
			entries = append(entries, m[1])
		}
		if entries == nil {
			entries = strings.FieldsFunc(rest, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
		}
		return entries
	}
	for _, line := range body[at+1:] {
		text := strings.TrimSpace(line)
		switch {
		case text == "-" || strings.HasPrefix(text, "- "):
			entries = append(entries, pathsIn(strings.TrimSpace(text[1:]))...)
		case text == "" || !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t"):
			return entries
		}
	}
	return entries
}

// pathsIn finds the quoted paths a list entry starts with, up to the first words that are not a joint or a note in brackets.
func pathsIn(entry string) (paths []string) {
	head, _, _ := strings.Cut(entry, " — ")
	last := 0
	for _, m := range quoted.FindAllStringSubmatchIndex(head, -1) {
		joint := strings.TrimSpace(annotation.ReplaceAllString(head[last:m[0]], " "))
		if paths != nil && !slices.Contains([]string{"", ",", ";", "+", "and", ", and", "; and"}, joint) {
			break
		}
		paths, last = append(paths, head[m[2]:m[3]]), m[1]
	}
	if paths != nil {
		return paths
	}
	if m := quoted.FindStringSubmatch(entry); m != nil {
		return []string{m[1]}
	}
	first, _, _ := strings.Cut(strings.ReplaceAll(entry, "\t", " "), " ")
	return []string{first}
}

func scopeOf(entry string) (s Scope, ok bool) {
	path := strings.TrimSpace(strings.Trim(strings.TrimSpace(entry), "`'\""))
	path = strings.TrimPrefix(briefdoc.TrimScopeAnnotation(path), "./")
	if rest, beside := strings.CutPrefix(path, "../"); beside {
		s.Repo, path, _ = strings.Cut(rest, "/")
	}
	if glob := strings.IndexAny(path, "*?[]{}"); glob >= 0 {
		path = path[:strings.LastIndexByte(path[:glob], '/')+1]
	}
	path = strings.TrimPrefix(path, "/")
	s.Prefix = strings.TrimRight(path, "/")
	if s.Prefix == "" {
		return s, false
	}
	if strings.HasSuffix(path, "/") {
		s.Prefix += "/"
	}
	return s, true
}

func (s Scope) parts() []string {
	return strings.FieldsFunc(s.Prefix, func(r rune) bool { return r == '/' })
}

// overlap names the wider of each two scopes where one lies in the other.
func overlap(a, b []Scope) (out []string) {
	for _, x := range a {
		for _, y := range b {
			px, py := x.parts(), y.parts()
			n := min(len(px), len(py))
			if x.Repo != y.Repo || !slices.Equal(px[:n], py[:n]) {
				continue
			}
			if len(px) > n {
				out = append(out, y.String())
			} else {
				out = append(out, x.String())
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// OverlapWarnings are the lines about candidates that write where an item in flight writes.
func OverlapWarnings(candidates, inFlight []Scoped) (out []string) {
	for _, c := range candidates {
		if !c.Known {
			out = append(out, c.ID+": scopes: could-not-derive")
			continue
		}
		for _, f := range inFlight {
			if f.ID == c.ID || !f.Known {
				continue
			}
			for _, at := range overlap(c.Scopes, f.Scopes) {
				out = append(out, "WRITE-OVERLAP: "+c.ID+" ~ "+f.ID+" on "+at)
			}
		}
	}
	return out
}

const claimBranches = "refs/heads/dispatch/"

// InFlight are the briefs below root that a claim branch of the checkout is held for.
func InFlight(root string) (out []Scoped) {
	list := exec.Command("git", "-C", root, "for-each-ref", "--format=%(refname)", claimBranches)
	list.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat")
	refs, err := list.Output()
	if err != nil {
		return nil
	}
	var keys []string
	for ref := range strings.FieldsSeq(string(refs)) {
		if key := strings.TrimPrefix(ref, claimBranches); !strings.Contains(key, "/") {
			keys = append(keys, key)
		}
	}
	briefs, _ := filepath.Glob(filepath.Join(root, "docs", "streams", "*", "brief-*.md"))
	for _, path := range briefs {
		stream, number := filepath.Base(filepath.Dir(path)), fileNumber(filepath.Base(path))
		held := func(key string) bool { return strings.HasSuffix("--"+key, "--"+stream+"--"+number) }
		if number == "" || !slices.ContainsFunc(keys, held) {
			continue
		}
		if raw, err := os.ReadFile(path); err == nil {
			out = append(out, ScopesOf(stream+"/"+number, string(raw)))
		}
	}
	return out
}

// fileNumber is the NN or issue-N in brief-<number>-<slug>.md.
func fileNumber(name string) string {
	name = strings.TrimSuffix(strings.TrimPrefix(name, "brief-"), ".md")
	prefix := ""
	if rest, ok := strings.CutPrefix(name, "issue-"); ok {
		prefix, name = "issue-", rest
	}
	number, _, _ := strings.Cut(name, "-")
	return prefix + number
}

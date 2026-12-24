package author

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/tree"
)

// shared are files that one writer edits after the parts have landed, never a part itself.
var shared = []struct{ glob, why string }{
	{ruleBook, "two parts would both take the next free rule number"},
	{"docs/streams/**/README.md", "the brief table is one ordered list of rows"},
	{"STATUS.md", "it is generated and has one writer"},
	{"go.work", "the list of modules is one list"},
	{"**/go.mod", "requirements are one list that no part has tested as a whole"},
	{"**/go.sum", "it follows from go.mod"},
	{".assay-versions", "the set of pins is tested as a whole"},
	{".github/workflows/**", "which paths CI watches is a statement about the whole repository"},
}

// ParseShard reads name=glob[,glob].
func ParseShard(s string) (tree.Shard, error) {
	name, globs, _ := strings.Cut(s, "=")
	files := strings.FieldsFunc(globs, func(r rune) bool { return r == ',' || r == ' ' })
	if name = strings.TrimSpace(name); name == "" || len(files) == 0 {
		return tree.Shard{}, fmt.Errorf("want name=glob[,glob], got %q", s)
	}
	return tree.Shard{Name: name, Files: files}, nil
}

// ShardCheck says whether the parts of a brief can be built at the same time. It approves only what
// it could look at: a pair of files it cannot compare is an open question, not a yes.
func ShardCheck(t *tree.Tree, name string, parts []tree.Shard) tree.Plan {
	var p tree.Plan
	if len(parts) == 0 {
		p.Say("SPLIT: none-declared — %s goes to one worker", name)
		return p
	}
	bad := map[string]bool{}
	collide := func(class, format string, a ...any) {
		if l := "COLLISION [" + class + "] " + fmt.Sprintf(format, a...); !bad[l] {
			bad[l] = true
			p.Say("%s", l)
		}
	}
	if len(parts) == 1 {
		collide("plan-shape", "one part is no split: declare a second one, or none")
	}
	owner, names := map[string]string{}, map[string]bool{}
	for _, s := range parts {
		if s.Name == "" || names[s.Name] || len(s.Files) == 0 {
			collide("plan-shape", "part %q needs a name of its own and its files", s.Name)
		}
		names[s.Name] = true
		n := 0
		for _, g := range s.Files {
			hit := false
			for f, kind := range t.Paths {
				if kind == tree.Dir || vendored(f) || !Match(g, f) {
					continue
				}
				hit = true
				if o, taken := owner[f]; !taken {
					owner[f], n = s.Name, n+1
				} else if o != s.Name {
					collide("path-overlap", "%s belongs to %s and to %s", f, min(o, s.Name), max(o, s.Name))
				}
			}
			if !hit {
				collide("dead-glob", "%q of part %s matches no file", g, s.Name)
			}
		}
		p.Say("shard %-16s %d file(s)", s.Name, n)
	}
	files := slices.Sorted(maps.Keys(owner))
	for _, f := range files {
		for _, s := range shared {
			if Match(s.glob, f) {
				collide("shared-surface", "%s in part %s: %s", f, owner[f], s.why)
			}
		}
	}
	pairs, gaps := couple(t, files, owner, collide)
	for _, why := range slices.Sorted(maps.Keys(gaps)) {
		p.Say("COVERAGE-GAP %d pair(s): %s; e.g. %s", gaps[why].n, why, gaps[why].first)
	}
	p.Say("compared %d pair(s) of Go files across the parts", pairs)
	switch {
	case len(bad) > 0:
		p.Exit = Found
		p.Say("SPLIT: REFUSED (checked-failed) — %s goes to one worker", name)
	case t.Paths == nil || len(gaps) > 0:
		p.Exit = CouldNot
		p.Say("SPLIT: REFUSED (could-not-check) — %s goes to one worker, because an unproven split is not an approved one", name)
	default:
		p.Say("SPLIT: approved (checked-clean) — %s can go to %d workers at once", name, len(parts))
	}
	return p
}

func vendored(f string) bool {
	return slices.ContainsFunc(strings.Split(f, "/"), func(d string) bool { return d == "node_modules" || d == "vendor" })
}

// Match is path.Match by segment, where ** stands for any number of directories.
func Match(glob, name string) bool {
	glob = strings.TrimPrefix(glob, "./")
	if strings.HasSuffix(glob, "/") {
		glob += "**"
	}
	return match(strings.Split(glob, "/"), strings.Split(name, "/"))
}

func match(glob, name []string) bool {
	switch {
	case len(glob) == 0:
		return len(name) == 0
	case glob[0] == "**":
		return len(glob) == 1 || match(glob[1:], name) || len(name) > 0 && match(glob, name[1:])
	case len(name) == 0:
		return false
	}
	ok, err := path.Match(glob[0], name[0])
	return err == nil && ok && match(glob[1:], name[1:])
}

type gap struct {
	n     int
	first string
}

// couple compares files of different parts. Without a build only two files of one Go package can be
// compared: by the names one declares and the other uses.
func couple(t *tree.Tree, files []string, owner map[string]string, collide func(class, format string, a ...any)) (pairs int, gaps map[string]gap) {
	gaps = map[string]gap{}
	miss := func(why, a, b string) {
		g := gaps[why]
		if g.n++; g.n == 1 {
			g.first = a + " ~ " + b
		}
		gaps[why] = g
	}
	read := map[string]*symbols{}
	of := func(f string) *symbols {
		if read[f] == nil {
			raw, err := t.Read(f)
			read[f] = parseSymbols(f, raw, err)
		}
		return read[f]
	}
	for i, a := range files {
		for _, b := range files[i+1:] {
			switch {
			case owner[a] == owner[b]:
				continue
			case !strings.HasSuffix(a, ".go") || !strings.HasSuffix(b, ".go"):
				miss("not both are Go files", a, b)
				continue
			case path.Dir(a) != path.Dir(b):
				miss("they are in different packages", a, b)
				continue
			}
			x, y := of(a), of(b)
			if x.err != nil || y.err != nil {
				miss("one of them does not parse", a, b)
				continue
			}
			pairs++
			for _, s := range x.uses(y) {
				collide("symbol-coupling", "%s (part %s) uses %s from %s (part %s)", a, owner[a], s, b, owner[b])
			}
			for _, s := range y.uses(x) {
				collide("symbol-coupling", "%s (part %s) uses %s from %s (part %s)", b, owner[b], s, a, owner[a])
			}
		}
	}
	return pairs, gaps
}

type symbols struct {
	declares, mentions map[string]bool
	err                error
}

func (s *symbols) uses(o *symbols) (out []string) {
	for n := range o.declares {
		if s.mentions[n] && n != "_" && n != "init" {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

func parseSymbols(name string, raw []byte, err error) *symbols {
	s := &symbols{declares: map[string]bool{}, mentions: map[string]bool{}, err: err}
	if err != nil {
		return s
	}
	f, err := parser.ParseFile(token.NewFileSet(), name, raw, parser.SkipObjectResolution)
	if s.err = err; err != nil {
		return s
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			s.declares[d.Name.Name] = true
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch v := spec.(type) {
				case *ast.TypeSpec:
					s.declares[v.Name.Name] = true
				case *ast.ValueSpec:
					for _, n := range v.Names {
						s.declares[n.Name] = true
					}
				}
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id != f.Name {
			s.mentions[id.Name] = true
		}
		return true
	})
	return s
}

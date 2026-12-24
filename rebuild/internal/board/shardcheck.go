package board

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
)

// sharedSurfaces are files that two people cannot edit at once, however far apart their lines are.
var sharedSurfaces = []struct{ pattern, class, why string }{
	{"docs/brief-rules.md", "numbering-space", "rule numbers are a single ascending space; two parallel authors both take the next free number and neither diff shows the other's. This file carries 25 and 26 twice for exactly that reason."},
	{"docs/streams/**/README.md", "row-table", "the brief table is one ordered row space; two shards flipping adjacent rows conflict textually and two shards adding rows collide on ordering."},
	{"STATUS.md", "generated", "single-writer generated artifact — main's CI writes it; a shard that edits it is editing the output, not the source."},
	{"go.work", "module-graph", "the module set is one list; adding a module in two shards yields a file that is textually merged and semantically wrong."},
	{"**/go.mod", "module-graph", "require/replace blocks are an ordered set with a checksum partner (go.sum); parallel edits produce a tree that neither shard tested."},
	{"**/go.sum", "module-graph", "derived from go.mod; a shard cannot own it independently of whoever owns go.mod."},
	{".assay-versions", "pin-set", "one pin per tool, read by every consumer; two shards repinning different tools still produce one file whose combined state nobody built against."},
	{".github/workflows/**", "ci-path-set", "a workflow's paths: globs are a whole-repo claim about what CI reads; a shard that adds a reader without the sibling shard's paths entry ships a check that never fires."},
}

type shardFlag []Shard

func (f *shardFlag) String() string { return "" }

func (f *shardFlag) Set(s string) error {
	name, globs, _ := strings.Cut(s, "=")
	if strings.TrimSpace(name) == "" || strings.TrimSpace(globs) == "" {
		return fmt.Errorf("want name=glob[,glob], got %q", s)
	}
	shard := Shard{Name: strings.TrimSpace(name)}
	for g := range strings.SplitSeq(globs, ",") {
		if g = strings.TrimSpace(g); g != "" {
			shard.Files = append(shard.Files, g)
		}
	}
	*f = append(*f, shard)
	return nil
}

// ShardCheck is `statusgen shardcheck`: whether a brief may be split between workers as it declares.
func ShardCheck(args []string, stdout, stderr io.Writer) int {
	flags := verbFlags("shardcheck", stderr)
	brief := flags.String("brief", "", "brief file whose parallel-streams: split to check")
	root := flags.String("root", ".", "repository root the shard globs are resolved against")
	var shards shardFlag
	flags.Var(&shards, "shard", "check an ad-hoc shard instead of a brief's: name=glob[,glob] (repeatable)")
	if flags.Parse(args) != nil {
		return 2
	}
	v, subject := NewView(*root, LoadConfig(false), Options{}), "the ad-hoc plan"
	switch {
	case len(shards) > 0 && *brief != "":
		fmt.Fprintln(stderr, "statusgen shardcheck: --brief and --shard are alternatives; pass one")
		return 2
	case len(shards) > 0:
	case *brief == "":
		fmt.Fprintln(stderr, "statusgen shardcheck: --brief <path> or --shard name=glob is required")
		return 2
	default:
		bf, err := v.brief(*brief)
		if err != nil {
			fmt.Fprintf(stderr, "could-not-check: %v\n", err)
			return 2
		}
		if bf == nil {
			fmt.Fprintf(stderr, "could-not-check: %s is not a schema: brief-v1 file — a split can only be declared in brief-v1 frontmatter\n", *brief)
			return 2
		}
		if len(bf.Shards) == 0 {
			fmt.Fprintf(stdout, "SPLIT: none-declared — %s dispatches to ONE worker (unchanged behaviour)\n", bf.Brief)
			return 0
		}
		shards, subject = bf.Shards, bf.Brief
	}
	p := &shardPlan{v: v, root: *root, shards: shards, files: map[string][]string{}, owner: map[string]string{}, symbols: map[string]goSymbols{}}
	if err := p.check(); err != nil {
		fmt.Fprintf(stdout, "SPLIT: REFUSED (could-not-check) — %v\n", err)
		return 2
	}
	for _, s := range shards {
		fmt.Fprintf(stdout, "shard %-16s %d file(s)\n", s.Name, len(p.files[s.Name]))
	}
	for _, c := range p.collisions {
		fmt.Fprintln(stdout, "COLLISION "+c)
	}
	for _, g := range p.gaps {
		fmt.Fprintln(stdout, "COVERAGE-GAP "+g)
	}
	fmt.Fprintf(stdout, "coupling analysis covered %d cross-shard pair(s); %d gap class(es)\n", p.pairs, len(p.gaps))
	switch {
	case len(p.collisions) > 0:
		fmt.Fprintf(stdout, "SPLIT: REFUSED (checked-failed) — dispatch %s to ONE worker, serially\n", subject)
		return 1
	case len(p.gaps) > 0:
		fmt.Fprintf(stdout, "SPLIT: REFUSED (could-not-check) — dispatch %s to ONE worker, serially; an unproven split is not an approved one\n", subject)
		return 2
	}
	fmt.Fprintf(stdout, "SPLIT: approved (checked-clean) — %s may dispatch %d concurrent shards\n", subject, len(shards))
	return 0
}

type shardPlan struct {
	v          *View
	root       string
	shards     []Shard
	files      map[string][]string // of each shard
	owner      map[string]string   // the first shard that claims a file
	symbols    map[string]goSymbols
	collisions []string
	gaps       []string
	pairs      int
}

func (p *shardPlan) hit(class, format string, a ...any) {
	p.collisions = append(p.collisions, "["+class+"] "+fmt.Sprintf(format, a...))
}

func (p *shardPlan) check() error {
	for _, f := range shardShape(p.shards) {
		p.hit("plan-shape", "%s", f)
	}
	if len(p.shards) < 2 {
		return nil
	}
	all, err := p.v.repoFiles()
	if err != nil {
		return err
	}
	for _, s := range p.shards {
		var matched []string
		for _, g := range s.Files {
			before := len(matched)
			for _, f := range all {
				if f != "." && deepGlob(g, f) {
					matched = append(matched, f)
				}
			}
			if len(matched) == before {
				p.hit("dead-glob", "shard %q glob %q matches no file under %s — the shard would run with a scope it cannot fill", s.Name, g, p.root)
			}
		}
		slices.Sort(matched)
		p.files[s.Name] = slices.Compact(matched)
	}
	last := map[string]string{} // the coupling check goes by the last shard that claims a file
	for _, s := range p.shards {
		for _, f := range p.files[s.Name] {
			last[f] = s.Name
			if first, taken := p.owner[f]; !taken {
				p.owner[f] = s.Name
			} else if first != s.Name {
				p.hit("path-overlap", "%s is claimed by shards %q and %q — the globs are not disjoint, so the split has no isolation to offer", f, first, s.Name)
			}
		}
	}
	for _, s := range p.shards {
		for _, f := range p.files[s.Name] {
			for _, shared := range sharedSurfaces {
				if deepGlob(shared.pattern, f) {
					p.hit("shared-surface", "shard %q claims %s, a %s surface (%s) — this file is edited by the coordinating worker after the shards land, never inside a shard", s.Name, f, shared.class, shared.why)
				}
			}
		}
	}
	p.owner = last
	p.coupling()
	return nil
}

// deepGlob is globMatch with ** for any number of directories, and a trailing slash for everything below.
func deepGlob(pattern, name string) bool {
	pattern = strings.TrimPrefix(pattern, "./")
	if strings.HasSuffix(pattern, "/") {
		pattern += "**"
	}
	return globParts(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func globParts(pattern, name []string) bool {
	switch {
	case len(pattern) == 0:
		return len(name) == 0
	case pattern[0] == "**":
		if len(pattern) == 1 {
			return true
		}
		for i := range len(name) + 1 {
			if globParts(pattern[1:], name[i:]) {
				return true
			}
		}
		return false
	}
	return len(name) > 0 && globMatch(pattern[0], name[0]) && globParts(pattern[1:], name[1:])
}

type goSymbols struct {
	declares, mentions map[string]bool
	unread             string
}

// coupling looks for a name one shard declares and another uses. Pairs it cannot look into are counted, not passed over.
func (p *shardPlan) coupling() {
	count, examples := map[string]int{}, map[string][]string{}
	names := slices.Sorted(maps.Keys(p.owner))
	for i, a := range names {
		for _, b := range names[i+1:] {
			if p.owner[a] == p.owner[b] {
				continue
			}
			var gap string
			if !strings.HasSuffix(a, ".go") || !strings.HasSuffix(b, ".go") {
				gap = "non-Go file pair (no coupling analysis exists for this file type)"
			} else if path.Dir(a) != path.Dir(b) {
				gap = "Go pair across package directories (only same-package references are resolvable without a build)"
			} else if why := either(p.read(a).unread, p.read(b).unread); why != "" {
				gap = "Go file that would not parse: " + why
			}
			if gap == "" {
				p.pairs++
				p.uses(a, b)
				p.uses(b, a)
				continue
			}
			if count[gap]++; count[gap] <= 3 {
				examples[gap] = append(examples[gap], a+" ~ "+b)
			}
		}
	}
	for _, gap := range slices.Sorted(maps.Keys(count)) {
		p.gaps = append(p.gaps, fmt.Sprintf("%d cross-shard pair(s) unanalysed — %s; e.g. %s", count[gap], gap, strings.Join(examples[gap], ", ")))
	}
}

// uses reports the names that file from declares and file to mentions.
func (p *shardPlan) uses(from, to string) {
	for _, name := range slices.Sorted(maps.Keys(p.read(from).declares)) {
		if p.read(to).mentions[name] {
			p.hit("symbol-coupling", "%s (shard %q) declares %s, which %s (shard %q) references — a change to that declaration in one shard breaks the other with NO textual conflict, and both shards stay green in isolation",
				from, p.owner[from], name, to, p.owner[to])
		}
	}
}

func (p *shardPlan) read(rel string) goSymbols {
	s, done := p.symbols[rel]
	if done {
		return s
	}
	s = goSymbols{declares: map[string]bool{}, mentions: map[string]bool{}}
	src, err := p.v.read(p.v.path(rel))
	var file *ast.File
	if err == nil {
		file, err = parser.ParseFile(token.NewFileSet(), rel, src, parser.SkipObjectResolution)
	}
	if err != nil {
		s.unread = err.Error()
		p.symbols[rel] = s
		return s
	}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			s.declares[d.Name.Name] = true
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					s.declares[spec.Name.Name] = true
				case *ast.ValueSpec:
					for _, n := range spec.Names {
						s.declares[n.Name] = true
					}
				}
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id != file.Name {
			s.mentions[id.Name] = true
		}
		return true
	})
	p.symbols[rel] = s
	return s
}

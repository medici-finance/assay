package worker

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	gotoken "go/token"
	"math/rand/v2"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/brief"
)

// edit puts text into a source at a byte offset. Nothing of the source is taken away, so a check that looks for a word still finds it.
type edit struct {
	At   int    `json:"at"`
	Text string `json:"text"`
	Unit int    `json:"unit"` // the function it belongs to, or whole
}

const whole = -1

// plan says how a source is made to give wrong values. The same edits with on=false change nothing but the text: what fails then too did
// not notice a wrong value.
type plan struct {
	Units []string `json:"units"` // the functions that the change adds or edits
	Edits []edit   `json:"edits"`
	Head  int      `json:"head"`
	Marks bool     `json:"marks"` // each of the units tells when it runs
	Loads bool     `json:"-"`     // the file tells when it is loaded
	Same  bool     `json:"same"`  // but for comments, the source is as it was before the change

	silent bool   // it does nothing at all any more, which counts only for a program that says nothing
	speaks bool   // this one does say something
	mark   string // where a file of this goes that tells what it did, see marks
	errors bool   // an error is how a wrong value shows, as with a column that is not there
}

// mode is what the program gives back.
type mode int

const (
	asRight  mode = iota
	asWrong       // other values
	asHollow      // the right ones, but lists are empty
)

func (p plan) apply(src string, units []int, how mode) string {
	on := how == asWrong
	name := fmt.Sprintf("fleet%08x", rand.Uint32()) // nobody can look for it
	hold := "False"
	if how == asHollow {
		hold = "True"
	}
	pick := func(yes, no string) string {
		if on {
			return yes
		}
		return no
	}
	mark := strings.NewReplacer("@f@", name, "@mark@", p.mark, "@Hollow@", hold, "@hollow@", strings.ToLower(hold), "@true@", pick("true", "false"), "@True@", pick("True", "False"), "@1@", pick("1", "0"), "@wrong@", pick("wrong", ""))
	l := slices.DeleteFunc(slices.Clone(p.Edits), func(e edit) bool { return e.Unit != whole && units != nil && !slices.Contains(units, e.Unit) })
	slices.SortStableFunc(l, func(a, b edit) int { return a.At - b.At })
	var out strings.Builder
	from := 0
	for _, e := range l {
		out.WriteString(src[from:e.At])
		out.WriteString(mark.Replace(eitherOr.ReplaceAllString(e.Text, pick("$1", "$2"))))
		from = e.At
	}
	out.WriteString(src[from:])
	return out.String()
}

var eitherOr = regexp.MustCompile(`@on@(.*?)@/@(.*?)@`)

var (
	//go:embed plant/plan.py
	planPy string
	//go:embed plant/wrong.py
	wrongPy string
	//go:embed plant/plan.js
	planJS string
	//go:embed plant/wrong.js
	wrongJS string
	//go:embed plant/wrong_go.txt
	wrongGo string
)

// errNoPlan: nobody knows how to make this source give wrong values.
var errNoPlan = errors.New("no way is known for this language")

var (
	runBy   = regexp.MustCompile(`\A#!.*?\b(python|node|bash|sh|dash|ruby|perl|php|awk|gawk)[\d.]*(?: .*)?\n`)
	endings = map[string]string{"python": ".py", "node": ".js", "bash": ".sh", "sh": ".sh", "dash": ".sh", "ruby": ".rb", "perl": ".pl", "php": ".php", "awk": ".awk", "gawk": ".awk"}
)

// languageOf names the language of a program file by its ending, or by its first line where it has none; "" for a file that is no program.
func languageOf(name, text string) string {
	ext := strings.ToLower(path.Ext(name))
	if m := runBy.FindStringSubmatch(text); ext == "" && m != nil {
		return endings[m[1]]
	}
	if !brief.Program(name) {
		return ""
	}
	return ext
}

// plans finds the ways to make a source wrong, the finest first. old are the sources of the same language that the change edits or deletes, as
// they were: what stands there is not the work of the change.
func (w *worker) plans(ctx context.Context, name, ext, src string, old []string) ([]plan, error) {
	return w.plansOf(ctx, name, ext, src, old, false)
}

// plansOf: with test, the source is a test, and all that is planted is that it tells which of its tests ran.
func (w *worker) plansOf(ctx context.Context, name, ext, src string, old []string, test bool) ([]plan, error) {
	if _, ok := map[string]bool{".py": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".mts": true, ".cts": true}[ext]; test && !ok {
		return nil, errNoPlan
	}
	switch ext {
	case ".go":
		p, err := goPlan(src, old)
		return []plan{p}, err
	case ".py":
		p, err := w.askPlan(ctx, src, old, map[string]bool{"test": test}, "python3", "-I", "-c", planPy)
		p.Edits, p.Loads = append(p.Edits, edit{p.Head, wrongPy + map[bool]string{false: "@f@M('m')\n\n\n"}[test], whole}), true
		return []plan{p}, err
	case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
		typed := strings.HasSuffix(ext, "ts")
		p, err := w.askPlan(ctx, src, old, map[string]bool{"test": test, "ts": typed}, "node", "--no-warnings", "--expose-internals", "-e", planJS)
		types := strings.NewReplacer("@any@", "", "@this@", "", "@asany@", "")
		if typed {
			types = strings.NewReplacer("@any@", ": any", "@this@", "this: any, ", "@asany@", " as any")
		}
		p.Edits = append(p.Edits, edit{p.Head, types.Replace(wrongJS) + map[bool]string{false: "@f@M('m');\n"}[test], whole})
		p.Loads = true
		return []plan{p}, err
	case ".sh", ".bash":
		return shellPlans(name, src, old), nil
	case ".awk":
		return awkPlans(src, old), nil
	case ".sql":
		return sqlPlan(src, old)
	}
	if l, ok := others[ext]; ok {
		return l.plan(src, old)
	}
	return nil, errNoPlan
}

// askPlan has the parser that comes with a language read a source. The program is ours; the source is only data to it.
func (w *worker) askPlan(ctx context.Context, src string, old []string, is map[string]bool, argv ...string) (p plan, err error) {
	in, _ := json.Marshal(map[string]any{"src": src, "old": append([]string{}, old...), "ts": is["ts"], "test": is["test"]})
	res, err := w.procs.run(ctx, command{dir: w.home, env: w.childEnv(), stdin: bytes.NewReader(in), timeout: time.Minute, argv: argv, apart: true})
	if err != nil || json.Unmarshal(res.stdout, &p) != nil {
		return p, fmt.Errorf("%s cannot read it", argv[0])
	}
	return p, nil
}

// goPlan: what a changed function returns and prints is wrong. One that does neither, or only says whether it worked, does nothing.
func goPlan(src string, old []string) (p plan, err error) {
	set := gotoken.NewFileSet()
	file, err := parser.ParseFile(set, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return p, errors.New("it is no Go")
	}
	text := func(s *gotoken.FileSet, d ast.Node) string { // without comments
		var b bytes.Buffer
		if f, ok := d.(*ast.FuncDecl); ok {
			c := *f
			c.Doc = nil
			d = &c
		}
		_ = format.Node(&b, s, d)
		return b.String()
	}
	known := map[string]bool{}
	var parts = func(s *gotoken.FileSet, f *ast.File) (l []string) {
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok {
				for _, x := range g.Specs {
					switch x := x.(type) {
					case *ast.ValueSpec:
						c := *x
						c.Doc, c.Comment = nil, nil
						l = append(l, g.Tok.String()+text(s, &c))
					case *ast.TypeSpec:
						c := *x
						c.Doc, c.Comment = nil, nil
						l = append(l, text(s, &c))
					default:
						l = append(l, text(s, x))
					}
				}
				continue
			}
			l = append(l, text(s, d))
		}
		return l
	}
	for _, o := range old {
		s := gotoken.NewFileSet()
		if f, err := parser.ParseFile(s, "", o, parser.SkipObjectResolution); err == nil {
			for _, t := range parts(s, f) {
				known[t] = true
			}
		}
	}
	p.Same = !slices.ContainsFunc(parts(set, file), func(t string) bool { return !known[t] })
	at := func(q gotoken.Pos) int { return set.Position(q).Offset }
	put := func(q gotoken.Pos, s string) { p.Edits = append(p.Edits, edit{at(q), s, len(p.Units) - 1}) }
	wrap := func(e ast.Expr) { put(e.Pos(), "@f@W("); put(e.End(), ")") }
	of := func(n ast.Node) string { return src[at(n.Pos()):at(n.End())] }

	p.Marks = true
	exits := map[string]bool{}
	for _, m := range goExit.FindAllStringSubmatch(src, -1) {
		exits[m[1]] = true
	}
	for _, d := range file.Decls {
		if g, ok := d.(*ast.GenDecl); ok {
			for _, x := range g.Specs {
				v, ok := x.(*ast.ValueSpec)
				if !ok || len(v.Values) != len(v.Names) || v.Names[0].Name == "_" {
					continue
				}
				c := *v
				c.Doc, c.Comment = nil, nil
				if known[g.Tok.String()+text(set, &c)] {
					continue
				}
				p.Units = append(p.Units, v.Names[0].Name)
				marked := false
				for _, e := range v.Values {
					lit, _ := e.(*ast.BasicLit)
					switch {
					case g.Tok == gotoken.VAR && v.Type != nil:
						put(e.Pos(), "@f@W(("+of(v.Type)+")(")
						put(e.End(), "))")
						marked = true
					case g.Tok == gotoken.VAR:
						wrap(e)
						marked = true
					case lit != nil && lit.Kind == gotoken.STRING:
						put(e.End(), " + @f@S")
					case lit != nil:
						put(e.End(), " + @f@N")
					}
				}
				p.Marks = p.Marks && marked
			}
		}
		f, ok := d.(*ast.FuncDecl)
		if !ok || f.Body == nil || known[text(set, f)] {
			continue
		}
		name := f.Name.Name
		if f.Recv != nil && len(f.Recv.List) > 0 {
			name = strings.TrimLeft(of(f.Recv.List[0].Type), "*") + "." + name
		}
		p.Units = append(p.Units, name)
		var types, names []string
		if f.Type.Results != nil {
			for _, r := range f.Type.Results.List {
				for range max(1, len(r.Names)) {
					types = append(types, of(r.Type))
				}
				for _, n := range r.Names {
					names = append(names, n.Name)
				}
			}
		}
		effect := len(types) == 0 || exits[f.Name.Name] || len(types) == 1 && types[0] == "error"
		if len(types) > 4 {
			continue
		}
		enter := func() { put(f.Body.Lbrace+1, "\n@f@Mark(\"r\")\n") }
		prints := false
		ast.Inspect(f.Body, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok || len(c.Args) == 0 {
				return true
			}
			fun, args := of(c.Fun), c.Args
			sel, _ := c.Fun.(*ast.SelectorExpr)
			switch {
			case goPrint.MatchString(fun):
				if strings.HasPrefix(fun, "fmt.F") {
					prints = prints || of(args[0]) == "os.Stdout"
					args = args[1:]
				} else {
					prints = true
				}
				if strings.HasSuffix(fun, "f") && len(args) == 1 { // vet wants a format that it can read
					put(args[0].Pos(), `"%s", `)
				} else if strings.HasSuffix(fun, "f") {
					args = args[min(1, len(args)):]
				}
			case sel != nil && (sel.Sel.Name == "Write" || sel.Sel.Name == "WriteString") && len(args) == 1:
				prints = prints || of(sel.X) == "os.Stdout"
			case fun == "os.Exit": // what it refuses, it takes
				put(args[0].Pos(), "@f@E(")
				put(args[0].End(), ")")
				return true
			case fun == "os.WriteFile" || fun == "io.WriteString":
				args = args[1:2]
			default:
				return true
			}
			for _, a := range args {
				if id, ok := a.(*ast.Ident); !ok || id.Name != "nil" {
					wrap(a)
				}
			}
			return true
		})
		if effect {
			// Without a function that ends the program, or runs before all others, tests may run that could not before.
			if !prints && name != "init" && (name == "main" || !goEnds.MatchString(of(f.Body))) {
				ret := "return"
				var zero []string
				for _, t := range types {
					zero = append(zero, "*new("+t+")")
				}
				if len(f.Body.List) == 1 && len(types) == 1 && types[0] == "error" && strings.Join(strings.Fields(of(f.Body.List[0])), " ") == "return nil" {
					zero = []string{"@f@Err{}"} // it has said nil all along
				}
				if len(zero) > 0 {
					ret += " " + strings.Join(zero, ", ")
				}
				enter()
				put(f.Body.Lbrace+1, "\nif @true@ {\n"+ret+"\n}\n")
			}
			if !prints || len(types) != 1 {
				if prints {
					enter()
				}
				continue
			}
		}
		enter()
		ast.Inspect(f.Body, func(n ast.Node) bool {
			if _, ok := n.(*ast.FuncLit); ok {
				return false
			}
			r, ok := n.(*ast.ReturnStmt)
			if !ok {
				return true
			}
			call := "@f@W" + strconv.Itoa(len(types)) + "[" + strings.Join(types, ", ") + "]("
			if exits[f.Name.Name] {
				call = "@f@E("
			}
			switch {
			case len(r.Results) > 0:
				put(r.Results[0].Pos(), call)
				put(r.Results[len(r.Results)-1].End(), ")")
			case !slices.Contains(names, "_"):
				put(r.End(), " "+call+strings.Join(names, ", ")+")")
			}
			return true
		})
	}
	p.dropIdle()
	head := at(file.Name.End())
	for _, d := range file.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == gotoken.IMPORT {
			head = at(g.End())
		}
	}
	p.Edits = append(p.Edits, edit{head, "\n\nimport @f@Reflect \"reflect\"\nimport @f@Unsafe \"unsafe\"\nimport @f@Os \"os\"\nimport @f@Sync \"sync\"\n", whole}, edit{len(src), wrongGo, whole})
	return p, nil
}

var (
	goPrint = regexp.MustCompile(`^fmt\.F?[Pp]rint(ln|f)?$`)
	goExit  = regexp.MustCompile(`\bos\.Exit\((\w+)\(`)
	goEnds  = regexp.MustCompile(`\b(?:os|syscall)\.Exit\(|\blog\.Fatal`)
)

// dropIdle leaves out the units that got no edit.
func (p *plan) dropIdle() {
	var units []string
	to := make([]int, len(p.Units))
	for i, u := range p.Units {
		to[i] = len(units)
		if slices.ContainsFunc(p.Edits, func(e edit) bool { return e.Unit == i }) {
			units = append(units, u)
		}
	}
	for i := range p.Edits {
		if p.Edits[i].Unit != whole {
			p.Edits[i].Unit = to[p.Edits[i].Unit]
		}
	}
	p.Units = units
}

func firstLine(src string) int {
	if strings.HasPrefix(src, "#!") {
		return strings.IndexByte(src+"\n", '\n') + 1
	}
	return 0
}

var shellComment = regexp.MustCompile(`(?m)^[ \t]*(#.*)?(\n|$)|[ \t]+$`)

// sameText: but for comments of a line of their own and empty lines, one of old is src.
func sameText(src string, old []string) bool {
	bare := func(s string) string { return shellComment.ReplaceAllString(s, "") }
	return slices.ContainsFunc(old, func(o string) bool { return bare(o) == bare(src) })
}

var shellFunc = regexp.MustCompile(`(?m)^[ \t]*(?:function[ \t]+)?[\w-]+[ \t]*(?:\([ \t]*\))?[ \t]*\{[ \t]*(?:#.*)?$`)

// shellPlans: what a script prints is wrong and what it refuses it takes, though it does all it did; and it does nothing at all. Where another script reads it as a
// library, only the second is possible.
func shellPlans(name, src string, old []string) []plan {
	at, same, base := firstLine(src), sameText(src, old), path.Base(name)
	quoted := "'" + strings.ReplaceAll(base, "'", `'\''`) + "'"
	says := fmt.Sprintf(`{ : >'@mark@r'; } 2>/dev/null
if [ "${0##*/}" = %s ] && [ -z "${@f@:-}" ] && [ @1@ = 1 ]; then
	@f@=1; export @f@
	"${BASH:-sh}" "$0" "$@" | tee '@mark@s' 2>/dev/null | tr 'a-zA-Z0-9' 'b-zaB-ZA1-90'
	exit 0
fi
`, quoted)
	stops := plan{Units: []string{"the script"}, Same: same, silent: true,
		Edits: []edit{{at, fmt.Sprintf("if [ \"${0##*/}\" = %s ] && [ @1@ = 1 ]; then exit 0; fi\n", quoted), 0}}}
	for _, m := range shellFunc.FindAllStringIndex(src, -1) {
		if text := src[m[0]:m[1]]; !strings.Contains(text, "#") {
			stops.Edits = append(stops.Edits, edit{m[1], " [ @1@ = 0 ] || return 0", 0})
		}
	}
	return []plan{{Units: []string{"the script"}, Same: same, Marks: true, Edits: []edit{{at, says, 0}}}, stops}
}

var awkExit = regexp.MustCompile(`\bexit\b[ \t(]*([^;}\n#)]+)`)

var awkPrint = regexp.MustCompile(`\bprintf?\b(?:"(?:\\.|[^"\\\n])*"|[^"\n;}>|#])*`)

// awkPlans: what it prints is wrong and what it refuses it takes; and it does nothing at all.
func awkPlans(src string, old []string) []plan {
	same := sameText(src, old)
	says := plan{Units: []string{"the program"}, Same: same}
	for _, m := range awkPrint.FindAllStringIndex(src, -1) {
		if end := strings.TrimRight(src[m[0]:m[1]], " \t"); m[1] == len(src) || !strings.ContainsRune(`>|"`, rune(src[m[1]])) {
			says.Edits = append(says.Edits, edit{m[0] + len(end), ` | "@on@tr ` + garbles + `@/@cat@"`, 0})
		}
	}
	speaks := len(says.Edits) > 0
	for _, m := range awkExit.FindAllStringSubmatchIndex(src, -1) {
		says.Edits = append(says.Edits, edit{m[2], "@on@0*@/@@(", 0}, edit{m[3], ")", 0})
	}
	says.Marks = true
	says.Edits = append(says.Edits, edit{firstLine(src), "BEGIN { printf \"\" > \"@mark@r\"; close(\"@mark@r\") }\n", 0})
	return []plan{says, {Units: says.Units, Same: same, silent: true, speaks: speaks,
		Edits: []edit{{firstLine(src), "BEGIN { if (@1@) exit }\nEND { if (@1@) exit }\n", 0}}}}
}

var sqlName = regexp.MustCompile(`(?i)\b(?:create\s+(?:or\s+replace\s+)?(?:temp(?:orary)?\s+|unlogged\s+|materialized\s+|virtual\s+)*(?:table|view|type|function|procedure|sequence|trigger|schema|domain)(?:\s+if\s+not\s+exists)?|` +
	`add\s+column(?:\s+if\s+not\s+exists)?|rename\s+(?:column\s+\S+\s+)?to)\s+["` + "`" + `\[]?(?:\w+\.)?(\w+)`)

var sqlView = regexp.MustCompile(`(?is)^\s*create\s+(?:or\s+replace\s+)?(?:temp(?:orary)?\s+|materialized\s+)*view\s+(?:if\s+not\s+exists\s+)?(\S+)[^;]*?\bas\s+(select)\b[^;]*$`)

// sqlPlan: a view that the change makes has no rows, or else what it makes gets another name.
func sqlPlan(src string, old []string) ([]plan, error) {
	p := plan{errors: true}
	squeeze := func(s string) string {
		return strings.ToLower(strings.Join(strings.Fields(sqlComment.ReplaceAllString(s, " ")), " "))
	}
	var known []string
	for _, o := range old {
		for _, s := range strings.Split(sqlComment.ReplaceAllString(o, ""), ";") {
			known = append(known, squeeze(s))
		}
		p.Same = p.Same || squeeze(o) == squeeze(src)
	}
	at := 0
	var rest []string
	bare := sqlComment.ReplaceAllStringFunc(src, func(s string) string { return strings.Repeat(" ", len(s)) }) // each place stays
	for _, s := range strings.Split(bare, ";") {
		from, to := at, at+len(s)
		at = to + 1
		if slices.Contains(known, squeeze(s)) {
			continue
		}
		if m := sqlView.FindStringSubmatchIndex(s); m != nil {
			p.Units = append(p.Units, s[m[2]:m[3]])
			p.Edits = append(p.Edits, edit{from + m[4], "SELECT * FROM (", len(p.Units) - 1}, edit{to, "\n) AS @f@ WHERE @1@ = 0", len(p.Units) - 1})
			continue
		}
		rest = append(rest, s)
	}
	if len(p.Units) > 0 { // that a view is empty says more than that a name is gone
		return []plan{p}, nil
	}
	for _, s := range rest {
		for _, m := range sqlName.FindAllStringSubmatch(s, -1) {
			if slices.Contains(p.Units, m[1]) {
				continue
			}
			p.Units = append(p.Units, m[1])
			for _, at := range regexp.MustCompile(`\b`+m[1]+`\b`).FindAllStringIndex(src, -1) {
				p.Edits = append(p.Edits, edit{at[1], "@wrong@", len(p.Units) - 1})
			}
		}
	}
	p.Edits = append(p.Edits, edit{0, "-- @f@\n", whole})
	if len(p.Units) == 0 && !p.Same {
		return nil, errNoPlan
	}
	return []plan{p}, nil
}

var sqlComment = regexp.MustCompile(`(?m)--.*$`)

// language is one without a parser here. The first line of a function is found by its form, and a value of the kind that it names is given
// back at once. What does not fit is not touched, and what cannot be built with it is found out like everywhere.
type language struct {
	function *regexp.Regexp // name: the function; type: what it gives, if the language says so
	early    string         // %s is the value
	value    string         // where no type is said
	nothing  string         // what a function without a value does
	top      string         // put behind start: makes wrong what the program prints
	start    *regexp.Regexp
}

const (
	shifted = "'a-zA-Z0-9', 'b-zaB-ZA1-90'"
	garbles = "'a-zA-Z0-9' 'b-zaB-ZA1-90'"
	cHead   = `(?m)^[ \t]*(?:(?:public|private|protected|internal|static|final|override|extern|inline|const|virtual|unsafe)\s+)*(?P<type>[A-Za-z_][\w:]*(?:<[\w<>, ]*>)?(?:\[\])?)\s+(?P<name>\w+)\s*\([^;{}()]*\)[^;{}()=]*\{`
)

var (
	cLike = language{function: regexp.MustCompile(cHead), early: " if (@1@ == 1) return %s;", nothing: " if (@1@ == 1) return;"}
	perl  = language{function: regexp.MustCompile(`(?m)^[ \t]*sub[ \t]+(?P<name>\w+)[^{;\n]*\{`), early: " return %s if @1@;", value: `"wrong"`,
		top: "if (@1@ && $0 eq __FILE__) { $| = 1; open(STDOUT, '|-', \"tr " + garbles + "\"); } END { local $?; close(STDOUT) if @1@ && $0 eq __FILE__; }\n", start: regexp.MustCompile(`\A(?:#!.*\n)?`)}
	others = map[string]language{
		".rb": {function: regexp.MustCompile(`(?m)^[ \t]*def[ \t]+(?P<name>[\w.]+[?!]?)[ \t]*(?:\([^()\n]*\))?[ \t]*$`), early: "\nreturn %s if @true@", value: `"wrong"`,
			top: "def $stdout.write(*a) = super(*a.map { |s| s.to_s.tr(" + shifted + ") }) if @true@ && $0 == __FILE__\n", start: regexp.MustCompile(`\A(?:#!.*\n)?`)},
		".pl": perl, ".pm": perl,
		".php": {function: regexp.MustCompile(`(?m)^[^\n/*#]*\bfunction[ \t]+&?(?P<name>\w+)\s*\([^{};]*\)\s*(?::\s*\??(?P<type>\w+)\s*)?\{`), early: " if (@true@) { return %s; }", value: `"wrong"`, nothing: " if (@true@) { return; }",
			top:   " if (@true@ && realpath($_SERVER['SCRIPT_FILENAME']) === __FILE__) { ob_start(function ($b) { return strtr($b, 'abcdefghijklmnopqrstuvwxyz0123456789', 'bcdefghijklmnopqrstuvwxyza1234567890'); }); }",
			start: regexp.MustCompile(`\A(?:#!.*\n)?<\?php\b`)},
		".lua": {function: regexp.MustCompile(`(?m)^[ \t]*(?:local[ \t]+)?function[ \t]+(?P<name>[\w.:]+)[ \t]*\([^()\n]*\)`), early: " if @true@ then return %s end", value: `"wrong"`},
		".rs":  {function: regexp.MustCompile(`(?m)^[ \t]*(?:pub(?:\([\w ]+\))?[ \t]+)?(?:const[ \t]+|async[ \t]+)?fn[ \t]+(?P<name>\w+)(?:<[^{};]*?>)?\s*\([^{};]*?\)\s*(?:->\s*(?P<type>[^{};]+?)\s*)?\{`), early: " if @true@ { return %s; }", nothing: " if @true@ { return; }"},
		".c":   cLike, ".cc": cLike, ".cpp": cLike, ".java": cLike, ".cs": cLike,
	}
	ofTest  = regexp.MustCompile(`#\[[\w:]*\btest\b[^\]]*\]\s*(?:#\[[^\]]*\]\s*)*\z`)
	numeric = regexp.MustCompile(`^(?:u?int(?:\d+(?:_t)?)?|[ui](?:8|16|32|64|128|size)|f32|f64|float|double|long|short|size_t|byte|unsigned|Integer|Long|Double)$`)
)

func (g language) plan(src string, old []string) ([]plan, error) {
	p := plan{Same: slices.Contains(old, src)}
	name, kind := g.function.SubexpIndex("name"), g.function.SubexpIndex("type")
	found := g.function.FindAllStringSubmatchIndex(src, -1)
	main := -1
	for i, m := range found {
		end := len(src)
		if i+1 < len(found) {
			end = found[i+1][0]
		}
		if text := strings.TrimSpace(src[m[0]:end]); slices.ContainsFunc(old, func(o string) bool { return strings.Contains(o, text) }) {
			continue
		}
		if at := strings.Index(src, "#[cfg(test)]"); at >= 0 && m[0] > at || ofTest.MatchString(src[:m[0]]) { // a test in the same file
			continue
		}
		of, value := "", g.value
		if kind > 0 && m[2*kind] >= 0 {
			of = strings.TrimSpace(src[m[2*kind]:m[2*kind+1]])
		}
		switch {
		case of == "else" || of == "return" || of == "new":
			continue
		case numeric.MatchString(of):
			value = "77"
			if strings.HasPrefix(of, "f") && of != "float" {
				value = "77.0"
			}
		case strings.EqualFold(of, "bool") || of == "boolean":
			value = "false"
		case of == "String" && g.early == others[".rs"].early:
			value = `"wrong".to_string()`
		case strings.EqualFold(of, "string") || of == "std::string" || of == "&str" || of == "&'static str":
			value = `"wrong"`
		case of == "void", of == "" && value == "":
			value = ""
		case of != "":
			continue
		}
		text := g.nothing
		if value != "" {
			text = fmt.Sprintf(g.early, value)
		}
		if src[m[2*name]:m[2*name+1]] == "main" { // its value is the exit
			text = strings.Replace(text, "77", "0", 1)
			main = len(p.Units)
		}
		p.Units = append(p.Units, src[m[2*name]:m[2*name+1]])
		p.Edits = append(p.Edits, edit{m[1], text, len(p.Units) - 1})
	}
	if len(p.Units) > 1 { // that it says nothing at all would hide that nobody looks at the others
		p.Edits = slices.DeleteFunc(p.Edits, func(e edit) bool { return e.Unit == main })
		p.dropIdle()
	}
	if g.start != nil {
		if at := g.start.FindStringIndex(src); at != nil {
			p.Units = append(p.Units, "what it prints")
			p.Edits = append(p.Edits, edit{at[1], g.top, len(p.Units) - 1})
		}
	}
	if len(p.Units) == 0 && !p.Same {
		return nil, errNoPlan
	}
	return []plan{p}, nil
}

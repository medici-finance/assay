package importer

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// analysis is what a shell command shows about itself without being run. What it
// cannot follow becomes a problem, and a problem keeps the row from being imported.
type analysis struct {
	im       *Importer
	problems []Reason
	repos    map[string]bool // directories under /src that the command names
	goDirs   map[string]bool // where the go command runs; the value is true with GOWORK=off
	tests    []string        // names that -run selects
	proven   map[string]bool // names whose result line the command itself insists on
	direct   bool            // every go test prints its -v result lines straight to the output
	pinned   bool            // the command is about fixed commits or the delivery's, not about the tree it runs in
	echoes   bool            // the last command is an echo, so the exit code says nothing

	vars  map[string][]string // possible values; nil means assigned but not known
	funcs map[string]*syntax.Stmt
	depth int
	loops int
	exits bool // here, "exit 1" fails the whole command
	early bool // the command can stop with exit 0 before its end
}

func set(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

var (
	builtins = set(".", ":", "[", "alias", "break", "builtin", "cd", "command", "continue", "declare", "echo", "eval", "exec", "exit", "export", "false",
		"getopts", "hash", "local", "mapfile", "popd", "printf", "pushd", "pwd", "read", "readarray", "readonly", "return", "set", "shift", "shopt", "source",
		"test", "times", "trap", "true", "type", "ulimit", "umask", "unalias", "unset", "wait", "kill", "jobs", "let", "bg", "fg", "disown")
	// provided are the variables that a check's Pod or bash itself sets.
	provided = set("HOME", "PATH", "PWD", "OLDPWD", "DELIVERY_BASE", "DELIVERY_HEAD", "GOPROXY", "GOTOOLCHAIN", "GOMODCACHE", "GOFLAGS",
		"PIPESTATUS", "RANDOM", "SECONDS", "LINENO", "BASH", "BASH_VERSION", "BASHPID", "IFS", "UID", "EUID", "HOSTNAME", "FUNCNAME", "BASH_SOURCE", "REPLY", "OPTARG", "OPTIND", "PPID")
	commitRE   = regexp.MustCompile(`\b[0-9a-f]{7,40}\b`)
	passRE     = regexp.MustCompile(`(?:PASS|FAIL): \(?(Test[A-Za-z0-9_|]*)`)
	anchoredRE = regexp.MustCompile(`^\^(?:([A-Za-z0-9_]+)|\((?:\?:)?([A-Za-z0-9_|]+)\))\$(?:/.*)?$`)
	urlRE      = regexp.MustCompile(`https?://([^/:\s"']+)`)
	upRE       = regexp.MustCompile(`(?:^|[\s=:,"'(])((?:\.\./)+[A-Za-z0-9_][A-Za-z0-9_./-]*|/src/[A-Za-z0-9_][A-Za-z0-9_./-]*)`)
)

const (
	tempDir   = "/tmp/mktemp"
	maxValues = 64
)

func (a *analysis) problem(kind, format string, args ...any) {
	p := Reason{kind, fmt.Sprintf(format, args...)}
	if !slices.Contains(a.problems, p) {
		a.problems = append(a.problems, p)
	}
}

// analyse reads a whole command that will start in dir.
func (im *Importer) analyse(command, dir string) *analysis {
	a := &analysis{im: im, repos: map[string]bool{}, goDirs: map[string]bool{}, proven: map[string]bool{}, direct: true, exits: true,
		vars: map[string][]string{}, funcs: map[string]*syntax.Stmt{}}
	f := a.parse(command)
	if f == nil {
		return a
	}
	a.list(f.Stmts, dir, true, true)
	if n := len(f.Stmts); n > 0 {
		a.echoes = endsInEcho(f.Stmts[n-1])
	}
	if a.early {
		clear(a.proven)
	}
	return a
}

func (a *analysis) parse(command string) *syntax.File {
	f, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		a.problem("command", "the command is not valid bash: %v", err)
		return nil
	}
	return f
}

func endsInEcho(s *syntax.Stmt) bool {
	switch c := s.Cmd.(type) {
	case *syntax.CallExpr:
		return len(c.Args) > 0 && slices.Contains([]string{"echo", "printf", "true", ":"}, c.Args[0].Lit())
	case *syntax.Block:
		return len(c.Stmts) > 0 && endsInEcho(c.Stmts[len(c.Stmts)-1])
	case *syntax.Subshell:
		return len(c.Stmts) > 0 && endsInEcho(c.Stmts[len(c.Stmts)-1])
	}
	return false
}

// aborts reports whether s always ends its shell with a failure.
func aborts(s *syntax.Stmt) bool {
	switch c := s.Cmd.(type) {
	case *syntax.CallExpr:
		return len(c.Args) == 2 && c.Args[0].Lit() == "exit" && c.Args[1].Lit() != "0" && c.Args[1].Lit() != ""
	case *syntax.Block:
		return len(c.Stmts) > 0 && aborts(c.Stmts[len(c.Stmts)-1])
	}
	return false
}

// list walks statements in order and returns the directory they end in. must says the
// list's own exit code decides the command; shown says its output is the check's output.
func (a *analysis) list(stmts []*syntax.Stmt, dir string, must, shown bool) string {
	for i, s := range stmts {
		kept := must && i+2 < len(stmts) && keepsStatus(stmts[i+1], stmts[i+2:])
		dir = a.stmt(s, dir, kept || must && i == len(stmts)-1, shown)
	}
	return dir
}

// keepsStatus recognises "x=$?" followed at the end by "test $x -eq 0": the exit code
// before it decides the list after all.
func keepsStatus(save *syntax.Stmt, rest []*syntax.Stmt) bool {
	c, ok := save.Cmd.(*syntax.CallExpr)
	if !ok || len(c.Args) > 0 || len(c.Assigns) != 1 || c.Assigns[0].Value == nil || source(c.Assigns[0].Value) != "$?" {
		return false
	}
	name := c.Assigns[0].Name.Value
	last := rest[len(rest)-1]
	for {
		b, ok := last.Cmd.(*syntax.BinaryCmd)
		if !ok || b.Op != syntax.AndStmt || last.Negated {
			break
		}
		last = b.X
	}
	for _, s := range rest {
		changed := false
		syntax.Walk(s, func(n syntax.Node) bool {
			as, ok := n.(*syntax.Assign)
			changed = changed || ok && as.Name != nil && as.Name.Value == name
			return true
		})
		if changed {
			return false
		}
	}
	t, ok := last.Cmd.(*syntax.CallExpr)
	if !ok || last.Negated || len(t.Args) < 4 || t.Args[0].Lit() != "test" && t.Args[0].Lit() != "[" {
		return false
	}
	v := strings.Trim(source(t.Args[1]), `"`)
	return (v == "$"+name || v == "${"+name+"}") && t.Args[2].Lit() == "-eq" && t.Args[3].Lit() == "0"
}

// source is the text of a word as written.
func source(w *syntax.Word) string {
	var b strings.Builder
	_ = syntax.NewPrinter().Print(&b, w)
	return b.String()
}

// subshell walks statements whose directory changes and exits stay inside them.
func (a *analysis) subshell(stmts []*syntax.Stmt, dir string, must, shown bool) {
	exits := a.exits
	a.exits = a.exits && must
	a.list(stmts, dir, must, shown)
	a.exits = exits
}

func (a *analysis) stmt(s *syntax.Stmt, dir string, must, shown bool) string {
	for _, r := range s.Redirs {
		a.word(r.Word, dir)
		a.word(r.Hdoc, dir)
		input := r.Op == syntax.RdrIn || r.Op == syntax.Hdoc || r.Op == syntax.DashHdoc || r.Op == syntax.WordHdoc
		if !input && r.Op != syntax.DplOut && (r.N == nil || r.N.Value == "1") {
			shown = false
		}
	}
	must = must && !s.Negated && !s.Background
	switch c := s.Cmd.(type) {
	case nil:
	case *syntax.CallExpr:
		return a.call(c, dir, must, shown)
	case *syntax.BinaryCmd:
		switch c.Op {
		case syntax.AndStmt:
			return a.stmt(c.Y, a.stmt(c.X, dir, must, shown), must, shown)
		case syntax.OrStmt:
			after := a.stmt(c.X, dir, a.exits && aborts(c.Y), shown)
			a.stmt(c.Y, dir, false, shown)
			return after
		default: // a pipeline; pipefail makes every stage count
			a.subshell([]*syntax.Stmt{c.X}, dir, must, false)
			a.subshell([]*syntax.Stmt{c.Y}, dir, must, shown)
		}
	case *syntax.Block:
		return a.list(c.Stmts, dir, must, shown)
	case *syntax.Subshell:
		a.subshell(c.Stmts, dir, must, shown)
	case *syntax.IfClause:
		for ; c != nil; c = c.Else {
			a.list(c.Cond, dir, false, shown)
			if a.conditional(c.Then, dir, shown) != dir {
				a.problem("command", "the working directory depends on a condition")
			}
		}
	case *syntax.WhileClause:
		a.list(c.Cond, dir, false, shown)
		a.conditional(c.Do, dir, shown)
	case *syntax.ForClause:
		if w, ok := c.Loop.(*syntax.WordIter); ok {
			var all []string
			known := len(w.Items) > 0
			for _, item := range w.Items {
				v, ok := a.word(item, dir)
				known = known && ok
				all = append(all, v...)
			}
			if !known {
				all = nil
			}
			a.vars[w.Name.Value] = all
			if known && !skips(c.Do) {
				// Every round gets past the body's own "|| exit 1", so what it checks holds.
				a.loops++
				a.list(c.Do, dir, false, shown)
				a.loops--
				return dir
			}
		}
		a.conditional(c.Do, dir, shown)
	case *syntax.CaseClause:
		a.word(c.Word, dir)
		for _, item := range c.Items {
			a.conditional(item.Stmts, dir, shown)
		}
	case *syntax.FuncDecl:
		body, rest := splitBody(c.Body)
		a.funcs[c.Name.Value] = body
		if rest != nil {
			return a.stmt(rest, dir, must, shown)
		}
	case *syntax.DeclClause:
		for _, as := range c.Args {
			a.assign(as, dir)
		}
	case *syntax.TestClause:
		syntax.Walk(c, func(n syntax.Node) bool {
			if w, ok := n.(*syntax.Word); ok {
				a.word(w, dir)
				return false
			}
			return true
		})
	case *syntax.ArithmCmd, *syntax.LetClause:
	case *syntax.TimeClause:
		return a.stmt(c.Stmt, dir, must, shown)
	default:
		a.problem("command", "the command uses shell syntax the importer does not follow")
	}
	return dir
}

// splitBody undoes a quirk of the parser: in "f() { a; } && b" it reads "&& b" as part
// of the function's body, where bash runs b at once. rest is that remainder.
func splitBody(s *syntax.Stmt) (body, rest *syntax.Stmt) {
	b, ok := s.Cmd.(*syntax.BinaryCmd)
	if !ok {
		return s, nil
	}
	body, x := splitBody(b.X)
	if x == nil {
		x = &syntax.Stmt{}
	}
	c, r := *b, *s
	c.X = x
	r.Cmd = &c
	return body, &r
}

// conditional walks statements that may not run at all, so they prove nothing.
func (a *analysis) conditional(stmts []*syntax.Stmt, dir string, shown bool) string {
	exits := a.exits
	a.exits = false
	dir = a.list(stmts, dir, false, shown)
	a.exits = exits
	return dir
}

func skips(stmts []*syntax.Stmt) bool {
	found := false
	for _, s := range stmts {
		syntax.Walk(s, func(n syntax.Node) bool {
			if c, ok := n.(*syntax.CallExpr); ok && len(c.Args) > 0 && (c.Args[0].Lit() == "break" || c.Args[0].Lit() == "continue") {
				found = true
			}
			return true
		})
	}
	return found
}

func (a *analysis) assign(as *syntax.Assign, dir string) {
	if as.Name == nil {
		return
	}
	name := as.Name.Value
	old, seen := a.vars[name]
	var v []string
	known := true
	switch {
	case as.Array != nil:
		for _, e := range as.Array.Elems {
			a.word(e.Value, dir)
		}
		known = false
	case as.Value != nil:
		v, known = a.word(as.Value, dir)
	case as.Naked:
		if !seen {
			a.vars[name] = nil
		}
		return
	default:
		v = []string{""}
	}
	if !known || as.Append || seen && old == nil {
		a.vars[name] = nil
		return
	}
	a.vars[name] = append(slices.Clone(old), v...)
}

// word returns every value w can have, or ok=false when that cannot be told. It also
// follows the command substitutions inside w.
func (a *analysis) word(w *syntax.Word, dir string) (values []string, ok bool) {
	if w == nil {
		return nil, false
	}
	return a.parts(w.Parts, dir)
}

func (a *analysis) parts(parts []syntax.WordPart, dir string) ([]string, bool) {
	out, ok := []string{""}, true
	add := func(vs []string, known bool) {
		if !known || !ok || len(out)*len(vs) > maxValues {
			ok = false
			return
		}
		var next []string
		for _, o := range out {
			for _, v := range vs {
				next = append(next, o+v)
			}
		}
		out = next
	}
	for _, p := range parts {
		switch p := p.(type) {
		case *syntax.Lit:
			add([]string{unescape(p.Value)}, true)
		case *syntax.SglQuoted:
			add([]string{p.Value}, !p.Dollar)
		case *syntax.DblQuoted:
			add(a.parts(p.Parts, dir))
		case *syntax.ParamExp:
			add(a.param(p, dir))
		case *syntax.CmdSubst:
			add(a.substitution(p, dir))
		case *syntax.ProcSubst:
			a.subshell(p.Stmts, dir, false, false)
			add([]string{"/dev/fd/63"}, true)
		default:
			add(nil, false)
		}
	}
	if !ok {
		// Paths in the parts that are known still name repositories.
		for _, p := range parts {
			if l, isLit := p.(*syntax.Lit); isLit {
				a.paths(l.Value, dir)
			}
		}
		return nil, false
	}
	for _, v := range out {
		a.paths(v, dir)
	}
	return out, true
}

func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			if s[i] == '\n' {
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (a *analysis) param(p *syntax.ParamExp, dir string) ([]string, bool) {
	if p.Param == nil {
		return nil, false
	}
	name := p.Param.Value
	var fallback []string
	hasDefault := false
	simple := !p.Excl && !p.Length && !p.Width && p.Index == nil && p.Slice == nil && p.Repl == nil
	if p.Exp != nil {
		vs, ok := a.word(p.Exp.Word, dir)
		switch p.Exp.Op {
		case syntax.DefaultUnset, syntax.DefaultUnsetOrNull, syntax.AssignUnset, syntax.AssignUnsetOrNull:
			hasDefault, fallback, simple = true, vs, simple && ok
		case syntax.AlternateUnset, syntax.AlternateUnsetOrNull:
			return nil, false
		default:
			simple = false
		}
	}
	if vs, seen := a.vars[name]; seen {
		return vs, vs != nil && simple
	}
	a.pinned = a.pinned || name == "DELIVERY_BASE" || name == "DELIVERY_HEAD"
	switch {
	case name == "PWD":
		return []string{dir}, simple && dir != ""
	case name == "HOME":
		return []string{"/verify-home"}, simple
	case provided[name] || !syntax.ValidName(name):
		return nil, false
	case hasDefault:
		return fallback, simple
	}
	a.problem("variable", "needs the environment variable %s, which a check does not get", name)
	return nil, false
}

func (a *analysis) substitution(c *syntax.CmdSubst, dir string) ([]string, bool) {
	a.subshell(c.Stmts, dir, false, false)
	if len(c.Stmts) != 1 {
		return nil, false
	}
	call, ok := c.Stmts[0].Cmd.(*syntax.CallExpr)
	if !ok || len(call.Args) == 0 {
		return nil, false
	}
	switch call.Args[0].Lit() {
	case "mktemp":
		return []string{tempDir}, true
	case "pwd":
		return []string{dir}, dir != "" && len(call.Args) == 1
	case "command":
		if len(call.Args) == 3 && call.Args[1].Lit() == "-v" && call.Args[2].Lit() != "" {
			return []string{call.Args[2].Lit()}, true
		}
	}
	return nil, false
}

// paths records every other repository a piece of text names.
func (a *analysis) paths(text, dir string) {
	for _, m := range upRE.FindAllStringSubmatch(text, -1) {
		p := m[1]
		if !path.IsAbs(p) {
			if dir == "" {
				name, _, _ := strings.Cut(strings.TrimLeft(p, "./"), "/")
				if _, known := a.im.Siblings[name]; known {
					a.repos[name] = true
				}
				continue
			}
			p = path.Join(dir, p)
		}
		if name, ok := sourceName(p); ok {
			a.repos[name] = true
		}
	}
}

// sourceName is the directory under /src that p is in.
func sourceName(p string) (string, bool) {
	rest, ok := strings.CutPrefix(path.Clean(p), "/src/")
	name, _, _ := strings.Cut(rest, "/")
	return name, ok && name != ""
}

type arg struct {
	values []string
	known  bool
	word   *syntax.Word
}

// one is the argument's value when it has exactly one, else "".
func (x arg) one() string {
	if x.known && len(x.values) == 1 {
		return x.values[0]
	}
	return ""
}

func (a *analysis) call(c *syntax.CallExpr, dir string, must, shown bool) string {
	env := map[string]string{}
	for _, as := range c.Assigns {
		if as.Name == nil {
			continue
		}
		if len(c.Args) == 0 {
			a.assign(as, dir)
		} else if v, ok := a.word(as.Value, dir); ok && len(v) == 1 {
			env[as.Name.Value] = v[0]
		}
	}
	args := make([]arg, len(c.Args))
	for i, w := range c.Args {
		v, ok := a.word(w, dir)
		args[i] = arg{v, ok, w}
	}
	return a.run(args, env, dir, must, shown)
}

func (a *analysis) run(args []arg, env map[string]string, dir string, must, shown bool) string {
	if len(args) == 0 {
		return dir
	}
	if !args[0].known {
		// "$d/tool" is a program the command put there; a bare variable could be anything.
		parts := args[0].word.Parts
		if q, ok := parts[0].(*syntax.DblQuoted); ok && len(parts) == 1 {
			parts = q.Parts
		}
		if len(parts) == 0 {
			return dir
		}
		if l, ok := parts[len(parts)-1].(*syntax.Lit); !ok || !strings.Contains(l.Value, "/") {
			a.problem("command", "runs a program whose name cannot be read from the command")
		}
		return dir
	}
	for _, name := range args[0].values {
		a.tool(name)
	}
	name, rest := args[0].one(), args[1:]
	if name == "curl" || name == "git" || name == "wget" {
		for _, x := range rest {
			for _, v := range x.values {
				if m := urlRE.FindStringSubmatch(v); m != nil && m[1] != "127.0.0.1" && m[1] != "localhost" {
					a.problem("network", "needs the network: %s %s", name, m[0])
				}
			}
		}
	}
	if body := a.funcs[name]; body != nil {
		if a.depth++; a.depth > 8 {
			a.problem("command", "a shell function calls itself")
		} else {
			for i := 1; i <= 9; i++ {
				n := strconv.Itoa(i)
				a.vars[n] = nil
				if i <= len(rest) && rest[i-1].known {
					a.vars[n] = rest[i-1].values
				}
			}
			dir = a.stmt(body, dir, must, shown)
		}
		a.depth--
		return dir
	}
	switch name {
	case "exit":
		if len(rest) == 1 && rest[0].one() == "0" {
			a.early = true
		}
	case "cd", "pushd":
		return a.cd(rest, dir)
	case "read", "mapfile", "readarray", "getopts", "unset":
		for _, x := range rest {
			if v := x.one(); syntax.ValidName(v) {
				a.vars[v] = nil
			}
		}
	case "printf":
		if len(rest) > 1 && rest[0].one() == "-v" {
			a.vars[rest[1].one()] = nil
		}
	case "eval", "source", ".":
		a.problem("command", "%s runs code the importer cannot read", name)
	case "trap":
		if len(rest) > 0 && rest[0].one() != "" && rest[0].one() != "-" {
			a.nested(rest[0].one(), dir, false, shown)
		}
	case "env", "timeout", "nice", "nohup", "exec", "command", "xargs", "setsid", "stdbuf":
		a.wrapped(name, rest, env, dir, must, shown)
	case "find":
		for i, x := range rest {
			if v := x.one(); (v == "-exec" || v == "-execdir") && i+1 < len(rest) {
				a.tool(rest[i+1].one())
			}
		}
	case "bash", "sh", "/bin/sh", "/bin/bash":
		for i := 0; i < len(rest) && strings.HasPrefix(rest[i].one(), "-"); i++ {
			v := rest[i].one()
			if v == "-o" {
				i++
			} else if !strings.HasPrefix(v, "--") && strings.Contains(v, "c") {
				if i+1 < len(rest) && rest[i+1].one() != "" {
					a.nested(rest[i+1].one(), dir, must, shown)
				} else {
					a.problem("command", "runs a shell string the importer cannot read")
				}
				break
			}
		}
	case "git":
		a.git(rest)
	case "go":
		a.goCall(rest, env, dir, must, shown)
	case "statusgen":
		a.statusgen(rest)
	case "grep", "egrep":
		if must {
			// An alternation is satisfied by any one name, so it proves a name only on its own.
			for _, names := range a.passNames(rest) {
				if len(names) == 1 {
					a.proven[names[0]] = true
				}
			}
		}
	case "test", "[":
		if must {
			a.counted(rest)
		}
	}
	return dir
}

// wrapped follows a command that runs another command.
func (a *analysis) wrapped(name string, rest []arg, env map[string]string, dir string, must, shown bool) {
	if name == "command" && len(rest) > 0 && strings.HasPrefix(rest[0].one(), "-") {
		return // command -v only looks a name up
	}
	inner := map[string]string{}
	for k, v := range env {
		inner[k] = v
	}
	valued := map[string]map[string]bool{"env": set("-u", "-C"), "timeout": set("-k", "-s"), "xargs": set("-n", "-I", "-P", "-L", "-d"), "nice": set("-n")}
	i := 0
	for ; i < len(rest); i++ {
		v := rest[i].one()
		if l, ok := rest[i].word.Parts[0].(*syntax.Lit); name == "env" && ok {
			if k, _, eq := strings.Cut(l.Value, "="); eq && syntax.ValidName(k) {
				_, inner[k], _ = strings.Cut(v, "=")
				continue
			}
		}
		if valued[name][v] {
			i++
		} else if !strings.HasPrefix(v, "-") && (name != "timeout" || v == "" || v[0] < '0' || v[0] > '9') {
			break
		}
	}
	a.run(rest[min(i, len(rest)):], inner, dir, must, shown)
}

func (a *analysis) nested(src, dir string, must, shown bool) {
	if f := a.parse(src); f != nil {
		a.subshell(f.Stmts, dir, must, shown)
	}
}

func (a *analysis) cd(rest []arg, dir string) string {
	if len(rest) > 0 && rest[0].one() == "--" {
		rest = rest[1:]
	}
	if len(rest) == 0 || rest[0].one() == "" || rest[0].one() == "-" {
		return ""
	}
	to := rest[0].one()
	if !path.IsAbs(to) {
		if dir == "" {
			return ""
		}
		to = path.Join(dir, to)
	}
	if name, ok := sourceName(to); ok {
		a.repos[name] = true
	}
	return path.Clean(to)
}

// tool checks that a program will be there: in the image, in a source tree, or made
// by the command itself.
func (a *analysis) tool(name string) {
	inTree := strings.Contains(name, "/") && (!path.IsAbs(name) || strings.HasPrefix(name, "/tmp/") || strings.HasPrefix(name, "/src/"))
	if name != "" && !a.im.textOnly && !builtins[name] && a.funcs[name] == nil && !a.im.Tools[name] && !inTree {
		a.problem("tool", "needs %s, which the runner image lacks", name)
	}
}

func (a *analysis) git(rest []arg) {
	verb := ""
	for i := 0; i < len(rest) && verb == ""; i++ {
		if v := rest[i].one(); v == "-C" || v == "-c" {
			i++
		} else if !strings.HasPrefix(v, "-") {
			verb = v
		}
	}
	if verb == "fetch" || verb == "pull" || verb == "push" || verb == "ls-remote" {
		a.problem("network", "needs the network: git %s", verb)
	}
	for _, x := range rest {
		for _, v := range x.values {
			for _, c := range commitRE.FindAllString(v, -1) {
				a.pinned = a.pinned || strings.ContainsAny(c, "0123456789")
			}
		}
	}
}

func (a *analysis) statusgen(rest []arg) {
	has := func(flag string) bool {
		return slices.ContainsFunc(rest, func(x arg) bool { v, _, _ := strings.Cut(x.one(), "="); return v == flag })
	}
	if has("--consumers") || has("consumers") {
		a.pinned = true
		if !has("--base") {
			a.problem("moving-base", "statusgen --consumers without --base compares against a base that moves")
		}
	}
}

// goCall records where go runs, and for go test which names it selects.
func (a *analysis) goCall(rest []arg, env map[string]string, dir string, must, shown bool) {
	verb := ""
	for i := 0; i < len(rest) && i < 2; i++ { // -C comes before or right after the verb
		if rest[i].one() == "-C" && i+1 < len(rest) {
			dir = a.cd(rest[i+1:i+2], dir)
			rest = slices.Delete(slices.Clone(rest), i, i+2)
		}
	}
	if len(rest) > 0 {
		verb = rest[0].one()
	}
	switch verb {
	case "", "version", "env", "help":
		return
	case "get", "install":
		a.problem("network", "needs the network: go %s", verb)
	case "run", "build":
		for _, x := range rest[1:] {
			if v := x.one(); strings.Contains(v, "@") {
				a.problem("network", "needs the network: go %s %s", verb, v)
			}
		}
	}
	off := env["GOWORK"]
	if vs := a.vars["GOWORK"]; off == "" && len(vs) > 0 {
		off = vs[0]
	}
	script := verb == "run" && slices.ContainsFunc(rest, func(x arg) bool { return strings.HasSuffix(x.one(), ".go") })
	if _, inSource := sourceName(dir); !inSource {
		a.problem("module", "runs go outside the declared sources, so its modules cannot be listed")
	} else if !script { // files named one by one need no module
		prev, seen := a.goDirs[dir]
		a.goDirs[dir] = off == "off" && (prev || !seen)
	}
	if verb != "test" {
		return
	}
	pattern, verbose := "", false
	for i, x := range rest {
		v := x.one()
		if (v == "-run" || v == "--run") && i+1 < len(rest) {
			pattern = rest[i+1].one()
			if pattern == "" {
				pattern = "(not readable)"
			}
		} else if strings.HasPrefix(v, "-run=") || strings.HasPrefix(v, "--run=") {
			_, pattern, _ = strings.Cut(v, "=")
		}
		verbose = verbose || v == "-v"
	}
	m := anchoredRE.FindStringSubmatch(pattern)
	switch {
	case pattern == "":
		a.problem("go-test", "go test without -run does not say which tests the check is about")
	case m == nil:
		a.problem("go-test", "go test -run is not an anchored list of names: %s", pattern)
	default:
		a.tests = append(a.tests, strings.Split(m[1]+m[2], "|")...)
		a.direct = a.direct && must && shown && verbose
	}
}

// passNames finds the test names in grep's PASS-line patterns, one group per pattern.
func (a *analysis) passNames(args []arg) (groups [][]string) {
	for _, x := range args {
		if v := x.one(); strings.HasPrefix(v, "-") && !strings.HasPrefix(v, "--") && strings.ContainsAny(v[:min(len(v), 4)], "vL") {
			return nil
		}
		if len(x.values) > 1 && a.loops == 0 {
			continue // which of the values it had is not known
		}
		for _, v := range x.values {
			for _, m := range passRE.FindAllStringSubmatch(v, -1) {
				groups = append(groups, strings.Split(strings.Trim(m[1], "|"), "|"))
			}
		}
	}
	return groups
}

// counted handles test "$(grep ... | wc -l)" -eq N and test "$(grep -c ...)" -eq N. One
// name is proven by any count but 0. Several are proven only when the lines are made
// unique by name first, because two packages can hold a test of the same name.
func (a *analysis) counted(rest []arg) {
	if len(rest) < 3 {
		return
	}
	op := rest[1].one()
	n, err := strconv.Atoi(rest[2].one())
	if err != nil || n < 1 || op != "-eq" && op != "=" && op != "-ge" {
		return
	}
	text := source(rest[0].word)
	unique := strings.Contains(text, "sort -u")
	syntax.Walk(rest[0].word, func(node syntax.Node) bool {
		c, ok := node.(*syntax.CallExpr)
		if !ok || len(c.Args) == 0 || c.Args[0].Lit() != "grep" {
			return true
		}
		var args []arg
		count := strings.Contains(text, "wc -l")
		for _, w := range c.Args[1:] {
			v, ok := a.word(w, "")
			args = append(args, arg{v, ok, w})
			l := w.Lit()
			count = count || strings.HasPrefix(l, "-") && !strings.HasPrefix(l, "--") && strings.Contains(l, "c")
		}
		names := slices.Concat(a.passNames(args)...)
		slices.Sort(names)
		if names = slices.Compact(names); count && (len(names) == 1 || unique && len(names) == n) {
			for _, name := range names {
				a.proven[name] = true
			}
		}
		return true
	})
}

// literal returns the command as an argument list when no shell is needed to run it.
func literal(command string) (argv []string, env map[string]string, ok bool) {
	f, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil || len(f.Stmts) != 1 {
		return nil, nil, false
	}
	s := f.Stmts[0]
	c, isCall := s.Cmd.(*syntax.CallExpr)
	if !isCall || len(s.Redirs) > 0 || s.Negated || s.Background || len(c.Args) == 0 {
		return nil, nil, false
	}
	for _, as := range c.Assigns {
		if as.Name == nil || as.Append || as.Array != nil || as.Index != nil || provided[as.Name.Value] {
			return nil, nil, false
		}
		v := ""
		if as.Value != nil {
			if v, ok = plain(as.Value.Parts); !ok {
				return nil, nil, false
			}
		}
		if env == nil {
			env = map[string]string{}
		}
		env[as.Name.Value] = v
	}
	for _, w := range c.Args {
		v, ok := plain(w.Parts)
		if !ok {
			return nil, nil, false
		}
		argv = append(argv, v)
	}
	return argv, env, !builtins[argv[0]]
}

// plain is the text of a word that means the same with and without a shell.
func plain(parts []syntax.WordPart) (string, bool) {
	var b strings.Builder
	for _, p := range parts {
		switch p := p.(type) {
		case *syntax.Lit:
			if strings.ContainsAny(p.Value, `*?[]{}~\`) {
				return "", false
			}
			b.WriteString(p.Value)
		case *syntax.SglQuoted:
			if p.Dollar {
				return "", false
			}
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			s, ok := plain(p.Parts)
			if !ok {
				return "", false
			}
			b.WriteString(s)
		default:
			return "", false
		}
	}
	return b.String(), true
}

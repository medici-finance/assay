package writepolicy

import "strings"

// --- a python program written out in the call ---
//
// judgePython admits `python3 -c '…'`, `python3 - <<'EOF'` and `python3 -m json.tool`
// when the program is one this file can bound. The check does not parse python. It
// asks for three things of the program's text, strings and comments included:
//   - it imports only modules on forgePyModules, each by its own name;
//   - it spells no name that reflects, evaluates text, starts a process, reads the
//     environment or opens a file another way (forgePyBad). A name must be spelled to
//     be used, since the names that look one up from a string are on that list;
//   - each `open` and `Path` names its file as a literal, as a variable the program
//     sets once to a literal, or as an argument written in the call.
//
// A file in the current directory named like a module would be loaded in its place, so
// the adapter must find none.

// forgePyModules: modules that start no process and open no file of their own.
var forgePyModules = map[string]bool{"json": true, "re": true, "sys": true, "collections": true, "datetime": true,
	"textwrap": true, "itertools": true, "math": true, "statistics": true, "csv": true, "string": true, "functools": true,
	"hashlib": true, "base64": true, "html": true, "difflib": true, "pathlib": true, "time": true, "random": true,
	"decimal": true, "unicodedata": true, "copy": true, "bisect": true, "heapq": true}

// forgePyShadows: what those modules load by name. A file so named in the current
// directory runs instead.
var forgePyShadows = strings.Fields(`abc argparse ast base64 bisect calendar codecs collections contextlib copy copyreg csv datetime
	decimal difflib dis enum errno fnmatch fractions functools gettext glob hashlib heapq html importlib inspect io ipaddress
	json keyword linecache locale math numbers opcode operator os pathlib posixpath random re reprlib shutil signal stat
	statistics string struct subprocess textwrap threading time token tokenize traceback types typing unicodedata urllib
	warnings weakref`)

const forgePyLit = `[rR]?(?:'([^'\\\n{}]*)'|"([^"\\\n{}]*)")`

var (
	forgePyImport = forgeRe(`(^|[\n;:])[ \t]*(import|from)[ \t]+([^\n;#]*)`)
	forgePyFrom   = forgeRe(`^([a-z0-9]+)[ \t]+import[ \t]+\(?([A-Za-z_, \t]+)\)?[ \t]*$`)
	forgePyPlain  = forgeRe(`^[a-z0-9]+([ \t]*,[ \t]*[a-z0-9]+)*[ \t]*$`)
	forgePyBad    = forgeRe(`(^|[^A-Za-z0-9_])(__[A-Za-z0-9_]*|eval|exec|getattr|setattr|delattr|globals|locals|vars|breakpoint|attrgetter|methodcaller|open_code|FileIO|Formatter|get_field|PosixPath|WindowsPath|PurePath|PurePosixPath|PureWindowsPath|environ|getenv|subprocess|Popen|popen|importlib|builtins|ctypes)([^A-Za-z0-9_]|$)` +
		`|(^|[^A-Za-z0-9_.])(compile|input)[ \t]*\(|(^|[^A-Za-z0-9_.'"])(compile)([^A-Za-z0-9_]|$)` +
		`|\.[ \t\n\\]*(_[A-Za-z0-9_]*|os|sys|io|codecs|modules|system|open|enum|types|warnings|linecache|operator|abc|shutil|glob|rglob|iterdir|walk|scandir|home|cwd|expanduser|joinpath|parent|parents|absolute|resolve|with_name|with_suffix|symlink_to|hardlink_to|link_to|spawn[a-z]*|exec[a-z]*|fork[a-z]*|posix[a-z_]*|tool|meta_path|path_hooks|path|setprofile|settrace|addaudithook|displayhook|excepthook|unraisablehook)([^A-Za-z0-9_]|$)`)
	forgePyEscape = forgeRe(`\\([xuUN]|[0-7])`)
	forgePyOpen   = forgeRe(`(^|[^A-Za-z0-9_])(open|Path)([^A-Za-z0-9_]|$)`)
	forgePyArg    = forgeRe(`^\([ \t\n]*(?:` + forgePyLit + `|([A-Za-z_][A-Za-z0-9_]*)|sys\.argv\[[0-9]+\])[ \t\n]*(,|\))`)
	forgePyAfter  = forgeRe(`^\.(read_text|write_text|read_bytes|write_bytes|exists|is_file|is_dir|stat|name|stem|suffix|unlink|touch|mkdir)([^A-Za-z0-9_]|$)`)
	forgePyLits   = forgeRe(`^` + forgePyLit)
)

func judgePython(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	body, heredocs := "", 0
	for _, r := range cmd.redirs {
		if r.op == "<<" {
			body, heredocs = *r.body, heredocs+1
		} else if r.op == "<" || r.op == "<<<" {
			return false
		}
	}
	args, ok := c.args(cmd)
	if !ok {
		return false
	}
	var progs, argv []string
	isolated, tool := false, false
	i := 0
flags:
	for ; i < len(args); i++ {
		if i+1 < len(args) && args[i+1].alt || args[i].alt {
			return false // which value is the program is not settled
		}
		switch args[i].s {
		case "-I", "-P":
			isolated = true
		case "-E", "-s", "-B", "-u", "-S":
		case "-c":
			if i++; i >= len(args) || heredocs > 0 || args[i].glob || args[i].open {
				return false
			}
			progs = append(progs, args[i].s)
			i++
			break flags
		case "-m":
			if i+1 >= len(args) || args[i+1].s != "json.tool" || len(args) > i+3 {
				return false
			}
			i++
			tool = true
			progs = append(progs, "")
			i++
			break flags
		case "-":
			if heredocs != 1 {
				return false
			}
			progs = append(progs, body)
			i++
			break flags
		default:
			return false
		}
	}
	if len(progs) == 0 {
		if heredocs != 1 || i < len(args) {
			return false
		}
		progs = append(progs, body)
	}
	for ; i < len(args); i++ {
		if args[i].open || !c.operand(args[i]) {
			return !c.final
		}
		if tool && len(argv) == 1 && !c.write(args[i]) {
			return false // json.tool's second file is its output
		}
		argv = append(argv, args[i].s)
	}
	for _, p := range progs {
		if !c.python(p, argv) {
			return false
		}
	}
	if !isolated {
		for _, d := range c.cwds {
			for _, m := range forgePyShadows {
				c.need.Absent = append(c.need.Absent, d+"/"+m+".py", d+"/"+m+"/__init__.py")
			}
		}
		if c.copied {
			return false
		}
		for _, w := range c.writes {
			w, _, _ = strings.Cut(w, ".")
			if w == "__init__" || forgeHasString(forgePyShadows, w) {
				return false
			}
		}
	}
	return len(c.cwds) > 0 || isolated
}

// python judges one program.
func (c *forgeClearer) python(p string, argv []string) bool {
	for _, r := range p {
		if r >= 0x80 && !(r >= 0x2010 && r <= 0x2027 || r >= 0x2190 && r <= 0x27bf || r >= 0x1f300 && r <= 0x1faff) {
			return false // python folds some letters outside ASCII into ASCII names
		}
	}
	// A format can look names up, and an escape would hide them.
	if strings.Contains(p, "format") && forgePyEscape.MatchString(p) {
		return false
	}
	if forgePyBad.MatchString(p) || strings.Contains(p, "pathlib") && strings.Contains(p, "type(") {
		return false
	}
	imports := forgePyImport.FindAllStringSubmatch(p, -1)
	for _, m := range imports {
		if m[2] == "from" {
			f := forgePyFrom.FindStringSubmatch(strings.TrimSpace(m[3]))
			if f == nil || !forgePyModules[f[1]] || f[1] == "sys" || forgePyBad.MatchString("."+strings.NewReplacer(",", " .", " ", " .").Replace(f[2])) {
				return false
			}
			continue
		}
		if !forgePyPlain.MatchString(strings.TrimSpace(m[3])) {
			return false
		}
		for _, name := range strings.Split(m[3], ",") {
			if !forgePyModules[strings.TrimSpace(name)] {
				return false
			}
		}
	}
	for _, at := range forgePyOpen.FindAllStringSubmatchIndex(p, -1) {
		start, end := at[4], at[5]
		name := p[start:end]
		if start > 0 && end < len(p) && (p[start-1] == '\'' || p[start-1] == '"') && p[end] == p[start-1] {
			continue // a string that is only this word
		}
		if start > 0 && p[start-1] == '.' && !strings.HasSuffix(p[:start], "pathlib.") {
			return false
		}
		if name == "Path" && strings.HasSuffix(strings.TrimRight(p[:start], " \t"), "from pathlib import") {
			continue
		}
		m := forgePyArg.FindStringSubmatchIndex(p[end:])
		if m == nil {
			return false
		}
		rest := p[end+m[1]:]
		var files []string
		sub := func(i int) (string, bool) {
			if m[2*i] < 0 {
				return "", false
			}
			return p[end+m[2*i] : end+m[2*i+1]], true
		}
		if s, ok := sub(1); ok {
			files = []string{s}
		} else if s, ok := sub(2); ok {
			files = []string{s}
		} else if v, ok := sub(3); ok {
			if files, ok = forgePyBound(p, v); !ok {
				return false
			}
		} else {
			files = argv
		}
		more, _ := sub(4)
		writes := more == "," || name == "Path"
		if name == "Path" && (more != ")" || !forgePyAfter.MatchString(rest)) {
			return false
		}
		for _, f := range files {
			if f == "" || strings.HasPrefix(f, "~") || writes && !c.write(farg{s: f}) || !writes && !c.path(farg{s: f}) {
				return false
			}
		}
	}
	return true
}

// forgePyBound returns the literals a variable is set to, when the program sets it
// at one place, to a literal or as the loop variable of a list of literals, and
// otherwise only passes it to open.
func forgePyBound(p, name string) ([]string, bool) {
	var out []string
	for i := 0; ; {
		n := strings.Index(p[i:], name)
		if n < 0 {
			break
		}
		at := i + n
		i = at + len(name)
		if at > 0 && shNameByte(p[at-1]) || i < len(p) && shNameByte(p[i]) {
			continue
		}
		if strings.HasSuffix(p[:at], "open(") || strings.HasSuffix(p[:at], "print(") && i < len(p) && (p[i] == ')' || p[i] == ',') {
			continue
		}
		if out != nil {
			return nil, false
		}
		line := p[strings.LastIndexByte(p[:at], '\n')+1 : at]
		if k := strings.LastIndexByte(line, ';'); k >= 0 {
			line = line[k+1:]
		}
		after := p[i:]
		switch strings.TrimSpace(line) {
		case "":
			after = strings.TrimLeft(after, " \t")
			if !strings.HasPrefix(after, "=") || strings.HasPrefix(after, "==") {
				return nil, false
			}
			after = strings.TrimLeft(after[1:], " \t")
			m := forgePyLits.FindStringSubmatch(after)
			if m == nil {
				return nil, false
			}
			if end := strings.TrimLeft(after[len(m[0]):], " \t"); end != "" && end[0] != '\n' && end[0] != ';' {
				return nil, false
			}
			out = []string{m[1] + m[2]}
		case "for":
			after = strings.TrimLeft(after, " \t")
			if !strings.HasPrefix(after, "in") {
				return nil, false
			}
			after = strings.TrimLeft(after[2:], " \t")
			if after == "" || after[0] != '[' && after[0] != '(' {
				return nil, false
			}
			end := after[:1]
			after = after[1:]
			for {
				after = strings.TrimLeft(after, " \t\n")
				m := forgePyLits.FindStringSubmatch(after)
				if m == nil {
					return nil, false
				}
				out = append(out, m[1]+m[2])
				after = strings.TrimLeft(after[len(m[0]):], " \t\n")
				if after == "" {
					return nil, false
				}
				if after[0] == ',' {
					after = strings.TrimLeft(after[1:], " \t\n")
				}
				if after != "" && (after[0] == ']' && end == "[" || after[0] == ')' && end == "(") {
					break
				}
			}
			if !strings.HasPrefix(strings.TrimLeft(after[1:], " \t"), ":") {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return out, out != nil
}

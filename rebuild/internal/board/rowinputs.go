package board

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// The files a Verify row can have read, when its command is one of a few whose text says so. Anything else, and the
// row is taken to read the whole tree.

var (
	sedPrintRe = regexp.MustCompile(`^(\d+|\$|/[^/\\]*/)(,(\d+|\$|/[^/\\]*/))?p$`)
	countRe    = regexp.MustCompile(`^\+?\d+$`)
)

// inputWords splits a command into words and the operators between them, each operator marked by a leading NUL.
func inputWords(s string) (words []string, err error) {
	var cur strings.Builder
	open := false
	end := func(op string) {
		if open {
			words = append(words, cur.String())
			cur.Reset()
		}
		if open = false; op != "" {
			words = append(words, "\x00"+op)
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == ' ' || c == '\t':
			end("")
		case c == '\'' || c == '"':
			quote := map[byte]string{'\'': "single", '"': "double"}[c]
			n := strings.IndexByte(s[i+1:], c)
			if n < 0 {
				return nil, fmt.Errorf("an unterminated %s quote", quote)
			}
			text := s[i+1 : i+1+n]
			if c == '"' && strings.ContainsAny(text, "$`\\!") {
				return nil, fmt.Errorf("an expansion or escape inside double quotes")
			}
			if strings.ContainsAny(text, "\t\n\r") || strings.Contains(text, "  ") {
				return nil, fmt.Errorf("quoted text with a tab, newline or repeated space")
			}
			cur.WriteString(text)
			open = true
			i += n + 1
		case strings.HasPrefix(s[i:], "&&"), strings.HasPrefix(s[i:], "||"):
			end(s[i : i+2])
			i++
		case c == '&':
			return nil, fmt.Errorf("a background `&`")
		case c == '|' || c == ';':
			end(string(c))
		case strings.IndexByte("$`\\<>(){}[]*?~#!\n\r", c) >= 0:
			return nil, fmt.Errorf("the shell metacharacter %q", string(c))
		default:
			cur.WriteByte(c)
			open = true
		}
	}
	end("")
	return words, nil
}

// commandInputs is the paths a row's command reads.
func commandInputs(r VerifyRow) (inputs []string, err error) {
	if r.Shell != "" && r.Shell != "sh" {
		return nil, fmt.Errorf("the row runs under %s, whose grammar is not read here", r.Shell)
	}
	words, err := inputWords(strings.ReplaceAll(r.Command, `\|`, `|`))
	if err != nil {
		return nil, err
	}
	type stage struct {
		cmds [][]string
		next string // the operator after it
	}
	stages := []stage{{cmds: [][]string{nil}}}
	for i, w := range append(words, "\x00") {
		last := &stages[len(stages)-1]
		cmd := &last.cmds[len(last.cmds)-1]
		op, isOp := strings.CutPrefix(w, "\x00")
		switch {
		case !isOp:
			*cmd = append(*cmd, w)
		case len(*cmd) == 0:
			return nil, fmt.Errorf("an empty command")
		case i == len(words):
		case op == "|":
			last.cmds = append(last.cmds, nil)
		default:
			last.next = op
			stages = append(stages, stage{cmds: [][]string{nil}})
		}
	}
	if slices.ContainsFunc(stages, func(s stage) bool { return s.cmds[0][0] == "cd" }) &&
		slices.ContainsFunc(stages, func(s stage) bool { return !in(s.next, "", "&&") }) {
		return nil, fmt.Errorf("a `cd` in a row joined by `;` or `||`")
	}
	dir := ""
	for _, st := range stages {
		if cd := st.cmds[0]; cd[0] == "cd" {
			if len(st.cmds) != 1 || len(cd) != 2 || st.next != "&&" {
				return nil, fmt.Errorf("a `cd` that is not a stage of its own, with one directory, followed by `&&`")
			}
			if dir, err = inputPath(dir, cd[1]); err != nil {
				return nil, err
			}
			continue
		}
		for i, cmd := range st.cmds {
			files, err := operands(cmd[0], cmd[1:], i == 0)
			if err != nil {
				return nil, err
			}
			for _, f := range files {
				p, err := inputPath(dir, f)
				if err != nil {
					return nil, err
				}
				addOnce(&inputs, p)
			}
		}
	}
	if len(inputs) == 0 {
		return nil, fmt.Errorf("the command reads no repository path")
	}
	slices.Sort(inputs)
	return inputs, nil
}

func inputPath(dir, f string) (string, error) {
	switch p := path.Join(dir, f); {
	case f == "" || strings.HasPrefix(f, "-"):
		return "", fmt.Errorf("the operand %q is not a file path", f)
	case strings.HasPrefix(f, "/") || strings.ContainsAny(f, "\\:*?[]"):
		return "", fmt.Errorf("the operand %q is not a plain relative path", f)
	case slices.Contains(strings.Split(f, "/"), ".."):
		return "", fmt.Errorf("the operand %q climbs out of its directory", f)
	case p == "." || covers(".git", p):
		return "", fmt.Errorf("the operand %q names the repository root or its .git", f)
	default:
		return p, nil
	}
}

// operands are the files one simple command reads; first says it is not fed by a pipe.
func operands(name string, args []string, first bool) (files []string, err error) {
	if strings.Contains(name, "=") {
		return nil, fmt.Errorf("the environment assignment %q", name)
	}
	isOption := func(a string) bool { return len(a) > 1 && a[0] == '-' }
	switch name {
	case "echo", "printf", "true":
		return nil, nil
	case "set":
		if !in(strings.Join(args, " "), "-e", "-o pipefail") {
			return nil, fmt.Errorf("a set other than `set -e` or `set -o pipefail`")
		}
		return nil, nil
	case "tr":
		sets := 0
		for _, a := range args {
			if !isOption(a) || strings.Trim(a[1:], "ds") != "" {
				sets++
			}
		}
		if sets == 0 || sets > 2 {
			return nil, fmt.Errorf("a tr with %d sets", sets)
		}
		return nil, nil
	case "cut":
		for i := 0; i < len(args); i++ {
			a := args[i]
			switch {
			case in(a, "-d", "-f", "-c"):
				if i++; i >= len(args) {
					return nil, fmt.Errorf("cut %s with no value", a)
				}
			case !isOption(a) || !strings.Contains("dfc", a[1:2]):
				return nil, fmt.Errorf("the cut operand %q", a)
			}
		}
		return nil, nil
	case "grep":
		if files, err = grepFiles(args); err != nil {
			return nil, err
		}
	case "sed":
		if len(args) < 2 || args[0] != "-n" || !sedPrintRe.MatchString(args[1]) {
			return nil, fmt.Errorf("a sed other than `sed -n '<address>[,<address>]p'`")
		}
		files = args[2:]
	case "head", "tail":
		for i := 0; i < len(args); i++ {
			a := args[i]
			if a == "-n" && i+1 < len(args) && countRe.MatchString(args[i+1]) {
				i++
			} else if !isOption(a) || !countRe.MatchString(a[1:]) && !(a[1] == 'n' && countRe.MatchString(a[2:])) {
				files = append(files, a)
			}
		}
	case "wc", "sort", "uniq", "cat":
		known := map[string]string{"wc": "lcmw", "sort": "unr", "uniq": "c"}[name]
		for _, a := range args {
			if !isOption(a) {
				files = append(files, a)
				continue
			}
			for _, c := range []byte(a[1:]) {
				if strings.IndexByte(known, c) < 0 {
					return nil, fmt.Errorf("the %s option -%c", name, c)
				}
			}
		}
		if name == "uniq" && len(files) > 0 {
			return nil, fmt.Errorf("uniq with an operand (it writes its second)")
		}
	case "test":
		if !first || len(args) != 2 || !in(args[0], "-f", "-e", "-s", "-r") {
			return nil, fmt.Errorf("a test other than `test -f|-e|-s|-r FILE`")
		}
		files = args[1:]
	default:
		return nil, fmt.Errorf("the command %q is outside the set whose reads a command's text establishes", name)
	}
	if first && len(files) == 0 {
		return nil, fmt.Errorf("%s with no file operand reads standard input, which no file names", name)
	}
	if !first && len(files) > 0 {
		return nil, fmt.Errorf("the filter %s names a file operand", name)
	}
	return files, nil
}

func grepFiles(args []string) (files []string, err error) {
	pattern, options := false, true
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case options && a == "--":
			options = false
			continue
		case !options || len(a) < 2 || a[0] != '-':
			files = append(files, a)
			continue
		case strings.HasPrefix(a, "--"):
			return nil, fmt.Errorf("the grep option %q", a)
		}
		flags, given, takes := strings.Cut(a[1:], "e")
		for _, c := range []byte(flags) {
			if strings.IndexByte("cqviEFoxwnhHlLsP", c) < 0 {
				return nil, fmt.Errorf("the grep option -%c", c)
			}
		}
		if pattern = pattern || takes; takes && given == "" {
			if i++; i >= len(args) {
				return nil, fmt.Errorf("grep -e with no pattern")
			}
		}
	}
	if pattern {
		return files, nil
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("grep with no pattern")
	}
	return files[1:], nil
}

const (
	linkFile   = "120000"
	moduleFile = "160000"
)

// widen drops the narrow inputs when two trees show the command's paths may not be all it opened, and adds the
// attribute files that shape a checkout otherwise. unknown is why nothing can be said at all.
func (j *rowJudge) widen(base, target string) (unknown string) {
	v, read := j.v, j.inputs
	wide := func(format string, a ...any) string {
		j.inputs, j.why = nil, "no dependency manifest, and "+fmt.Sprintf(format, a...)
		return ""
	}
	prefix, err := v.git.run("rev-parse", "--show-prefix")
	if err != nil {
		return "where the coverage root sits in its repository could not be read (git rev-parse --show-prefix failed), so the directory the row's paths are relative to cannot be established"
	}
	if prefix = strings.TrimSpace(prefix); prefix != "" {
		return wide("the coverage root is the subdirectory %s, below its repository's toplevel: the trees name paths from the toplevel, while the row opened its operands in the directory it ran in, which the witness does not record, so a name there can shadow a different tracked file", strings.TrimSuffix(prefix, "/"))
	}
	for _, p := range read {
		if p == j.rel || verifyWritten(p) {
			return wide("the row reads %s, which verify and regen write with every Evidence update", p)
		}
		if strings.ContainsFunc(p, func(r rune) bool { return r >= utf8.RuneSelf }) {
			return wide("the row reads %s, a non-ASCII path whose canonically equivalent spellings (one file on a normalisation-insensitive checkout) are not compared here", p)
		}
	}
	for _, rev := range []string{base, target} {
		files, ok := v.filesAt(rev)
		if !ok {
			return fmt.Sprintf("the tree at %s could not be listed (git ls-tree failed), so what the row reads cannot be established", rev)
		}
		whose := "the witness's"
		if rev != base {
			whose = "the item's"
		}
		through := func(f treeFile, p string) bool {
			return in(f.mode, linkFile, moduleFile) && strings.HasPrefix(p, f.path+"/")
		}
		for _, p := range read {
			if !slices.ContainsFunc(files, func(f treeFile) bool { return covers(p, f.path) || through(f, p) }) {
				return wide("the row reads %s, which is not tracked under that exact path in %s tree, so a change to what it opens cannot show in the trees' diff", p, whose)
			}
		}
		for _, f := range files {
			for _, p := range read {
				covered := covers(p, f.path)
				switch {
				case covered && in(f.mode, linkFile, moduleFile) || through(f, p):
					return wide("the row reads %s through the symbolic link or submodule %s, whose target its path does not establish", p, f.path)
				case covered && (f.path == j.rel || verifyWritten(f.path)):
					return wide("the row reads %s, which verify and regen write with every Evidence update", f.path)
				case !covered && foldCovers(p, f.path):
					return wide("the row reads %s, and %s tree also tracks %s, which a case- or normalisation-insensitive checkout opens as the same file, so which of the two the row read is not established", p, whose, f.path)
				}
			}
		}
	}
	j.inputs = slices.Clone(read)
	for _, p := range read {
		for dir := path.Dir(p); ; dir = path.Dir(dir) {
			addOnce(&j.inputs, path.Join(dir, ".gitattributes"))
			if dir == "." {
				break
			}
		}
	}
	slices.Sort(j.inputs)
	return ""
}

type treeFile struct{ path, mode string }

// filesAt lists a commit's files in git's order; ok is false when a tree cannot be read.
func (v *View) filesAt(rev string) (files []treeFile, ok bool) {
	type result struct {
		files []treeFile
		ok    bool
	}
	r := once(v, "files at "+rev, func() (r result) {
		c := v.strict().commit(rev)
		if c == nil {
			return r
		}
		modes := map[string]string{}
		r.ok = !v.strict().damaged(func() { v.strict().modes(c.tree, "", modes) })
		for _, p := range sortedPaths(modes) {
			r.files = append(r.files, treeFile{p, modes[p]})
		}
		return r
	})
	return r.files, r.ok
}

// foldCovers is covers on a file system that folds case and Unicode forms: a character outside ASCII may stand for any
// run of characters of one path segment.
func foldCovers(in, p string) bool {
	at := map[int]bool{0: true}
	for _, r := range p {
		if r == '/' && at[len(in)] {
			return true
		}
		next := map[int]bool{}
		for i := range at {
			switch {
			case r >= utf8.RuneSelf:
				for next[i] = true; i < len(in) && in[i] != '/'; i++ {
					next[i+1] = true
				}
			case i < len(in) && foldByte(byte(r)) == foldByte(in[i]):
				next[i+1] = true
			}
		}
		if at = next; len(at) == 0 {
			return false
		}
	}
	return at[len(in)]
}

func foldByte(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		c += 'a' - 'A'
	}
	return c
}

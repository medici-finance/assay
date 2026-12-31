package writepolicy

import "strings"

// forgeTool judges one command of a text forgeClear reads. The commands listed are
// the ones that only read named files, write named files or print. None runs another
// program named in its arguments, once the flags that would are off the table.
type forgeTool struct {
	judge func(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool
	deny  *lazyRe // arguments that take the tool outside its shape
	walks bool    // reads the current directory when no file is named
	links bool    // reads a directory's files through the symlinks in it
}

var forgeTools map[string]forgeTool

func init() {
	forgeTools = map[string]forgeTool{
		"for": {judge: judgeFor}, "cd": {judge: judgeCd}, "export": {judge: judgeExport}, "set": {judge: judgeSet},
		"unset": {judge: judgeUnset}, "read": {judge: judgeRead}, "command": {judge: judgeCommand},
		"gh": {judge: judgeGh}, "git": {judge: judgeGit}, "desktoken": {judge: judgeMint},
		"python3": {judge: judgePython}, "sed": {judge: judgeSed}, "awk": {judge: judgeAwk}, "jq": {judge: judgeJq},
		"rg":   {judge: judgeRg, walks: true},
		"find": {judge: judgeFind, walks: true},
		"tee":  {judge: judgeWriter},
		"ps":   {judge: judgePs}, "xargs": {judge: judgeXargs},
	}
	add := func(t forgeTool, names string) {
		for _, n := range strings.Fields(names) {
			forgeTools[n] = t
		}
	}
	// These print their arguments, or nothing: no file is opened.
	add(forgeTool{judge: judgePrinter}, `echo true false : pwd seq uname whoami basename dirname which type test [ [[ nproc`)
	add(forgeTool{judge: judgeNumber}, `exit sleep wait break continue`)
	forgeTools["printf"], forgeTools["date"] = forgeTool{judge: judgePrintf}, forgeTool{judge: judgeDate}
	add(forgeTool{judge: judgeReader}, `cat head tail wc ls stat du df
		nl tac rev fold paste cut tr cmp comm readlink realpath shasum sha256sum md5 md5sum cksum od strings column`)
	add(forgeTool{judge: judgeReader, links: true}, `diff`)
	// file -z runs a decompressor; tree -o writes; sort can name a program.
	add(forgeTool{judge: judgeReader, deny: forgeRe(`^-[a-zA-Z]*[zZCS]`)}, `file`)
	add(forgeTool{judge: judgeReader, walks: true, deny: forgeRe(`^-[a-zA-Z]*[ol]`)}, `tree`)
	add(forgeTool{judge: judgeReader, deny: forgeRe(`^-[a-zA-Z]*[oT]`)}, `sort`)
	add(forgeTool{judge: judgeReader, walks: true, deny: forgeRe(`^-[a-zA-Z]*[RSzZdD]`)}, `grep egrep fgrep`)
	add(forgeTool{judge: judgeReader, walks: true, links: true, deny: forgeRe(`^--?[a-zA-Z]*w|^--?cpuprofile`)}, `gofmt`)
	add(forgeTool{judge: judgeWriter}, `mkdir touch rm rmdir cp mv chmod uniq`)
	// This repository's own verbs that read and write the forge as the role. The
	// forge-CLI ban (tools/desk/internal/forgeban) lists every site that starts gh, and
	// none is in these. A verb that is on that list, or that runs a command it is
	// given, is not here.
	add(forgeTool{judge: judgeVerb}, `deskread deskpost deskpr deskevidence deskclaim-ref deskfile desklabel deskreply
		deskboard deskflip issueboard`)
}

// command judges one simple command that is not only an assignment.
func (c *forgeClearer) command(cmd shCmd, first, piped bool) bool {
	name := cmd.words[0].bare()
	name = strings.TrimPrefix(strings.TrimPrefix(name, "/usr"), "/bin/")
	t, ok := forgeTools[name]
	if !ok {
		return false
	}
	for _, a := range cmd.assigns {
		v, lit := a.value.literal()
		switch {
		case a.name == "GH_TOKEN" && name == "gh":
			if !c.tokenValue(a.value) {
				return false
			}
		case a.name == "IFS" && name == "read":
		case lit && forgeSettings[a.name] != nil && forgeSettings[a.name].MatchString(v):
		default:
			return false
		}
	}
	return c.redirs(cmd) && t.judge(c, t, cmd, first, piped)
}

// forgeSettings: variables a text may set for the commands after it, each with the
// values it may take.
var forgeSettings = map[string]*lazyRe{
	"LC_ALL": forgeRe(`^[A-Za-z0-9_.-]*$`), "LANG": forgeRe(`^[A-Za-z0-9_.-]*$`), "LC_CTYPE": forgeRe(`^[A-Za-z0-9_.-]*$`),
	"TZ": forgeRe(`^[A-Za-z0-9_+-]*$`), "NO_COLOR": forgeRe(`^1?$`), "COLUMNS": forgeRe(`^[0-9]*$`),
	"PAGER": forgeRe(`^(cat)?$`), "GH_PAGER": forgeRe(`^(cat)?$`), "GIT_PAGER": forgeRe(`^(cat)?$`),
	"GH_PROMPT_DISABLED": forgeRe(`^1?$`), "GIT_TERMINAL_PROMPT": forgeRe(`^0$`), "GIT_OPTIONAL_LOCKS": forgeRe(`^0$`),
	"KUBECONFIG": forgeRe(`^/dev/null$`), "DESK_LOOP": forgeRe(`^[A-Za-z0-9_-]+$`), "DESK_SESSION": forgeRe(`^[A-Za-z0-9_.:-]+$`),
}

// args returns every value of every argument, or false when one is not known.
func (c *forgeClearer) args(cmd shCmd) ([]farg, bool) {
	var out []farg
	for _, w := range cmd.words[1:] {
		vals, ok := c.expand(w, false)
		if !ok {
			return nil, false
		}
		for _, a := range vals {
			if a.open && c.final {
				return nil, false
			}
			a.alt = len(vals) > 1
			out = append(out, a)
		}
	}
	return out, len(out) <= 4*forgeMaxPaths
}

// operand records every path an argument could name: the argument itself, what
// follows an `=` or an `@` in it, and what is attached to a short flag.
func (c *forgeClearer) operand(a farg) bool {
	if a.open {
		return !c.final
	}
	s := a.s
	if strings.HasPrefix(s, "-") {
		if i := strings.IndexByte(s, '='); i >= 0 {
			return c.operand(farg{s: s[i+1:], glob: strings.ContainsAny(s[i+1:], "*?") && a.glob})
		}
		if len(s) > 2 && s[1] != '-' {
			// What is joined to a short flag may be a file, as in -fNAME.
			if i := strings.IndexByte(s, 'f'); i > 0 && i+1 < len(s) && !c.path(farg{s: s[i+1:]}) {
				return false
			}
			return !strings.ContainsAny(s, "/.~") || c.path(farg{s: s[2:]})
		}
		return true
	}
	if s == "" {
		return true
	}
	if i := strings.LastIndexAny(s, "=@"); i >= 0 && i+1 < len(s) && !a.glob && !c.path(farg{s: s[i+1:]}) {
		return false
	}
	return c.path(a)
}

func judgePrinter(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	name := cmd.words[0].bare()
	if name == "[" || name == "[[" {
		last := cmd.words[len(cmd.words)-1].bare()
		if last != "]" && last != "]]" {
			return false
		}
	}
	for i, w := range cmd.words[1:] {
		if (name == "[" || name == "[[" || name == "test") && c.mintFile(w) && forgeFileTest.MatchString(cmd.words[i].bare()) {
			continue // looks at the token's file and prints nothing
		}
		if !c.known(w) {
			return false
		}
		s, lit := w.literal()
		if tests := name == "[" || name == "[[" || name == "test"; tests && !lit && !shBesideOp(cmd.words, i+1) {
			return false // the word could be the operator
		}
		if s == "-v" && name != "command" && name != "which" {
			return false // reads a subscript, or in printf assigns a name
		}
		if forgeArith.MatchString(s) && (name == "[" || name == "[[" || name == "test") && c.final && !(c.count(cmd.words[i]) && i+2 < len(cmd.words) && c.count(cmd.words[i+2])) {
			return false // zsh evaluates the operands, and can run what a value names
		}
		if s == "-t" && (name == "[" || name == "[[" || name == "test") && !(i+2 < len(cmd.words) && shCounts(cmd.words[i+2])) {
			return false // zsh evaluates the descriptor
		}
	}
	return true
}

// judgeNumber admits a builtin that takes a number: zsh evaluates anything else, and can
// run what it names. sleep takes a unit too.
func judgeNumber(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	name := cmd.words[0].bare()
	for _, w := range cmd.words[1:] {
		b := w.bare()
		sleep := name == "sleep" && b != "" && strings.Trim(b, forgeDigits+".smh") == ""
		wait := name == "wait" && len(w.segs) == 1 && w.segs[0].name == "!"
		if !shCounts(w) && !sleep && !wait {
			return false
		}
	}
	if name == "sleep" && (c.loops > 0 || len(cmd.words) != 2 || len(cmd.words[1].bare()) > 2) || name == "wait" {
		c.waits = true
	}
	return true
}

var (
	// forgeFormat: a printf format whose conversions print text. %n assigns a variable,
	// and zsh evaluates the value of a number or of a `*`.
	forgeFormat    = forgeRe(`^([^%]|%%|%[-+ #0]*[0-9]*(\.[0-9]+)?[sbqc])*$`)
	forgeFormatNum = forgeRe(`^([^%]|%%|%[-+ #0]*[0-9]*(\.[0-9]+)?[sbqcdiuxXof])*$`)
	forgeDateArg   = forgeRe(`^(\+.*|-u|-R|-j|-n|-I[a-z]*|--utc|--iso-8601(=[a-z]+)?|--rfc-3339=[a-z]+|-v[-+]?[0-9]+[ymwdHMS])$`)
)

func judgePrintf(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	if len(cmd.words) < 2 || !c.args1(cmd, 2) {
		return false
	}
	f, ok := cmd.words[1].literal()
	if !ok || strings.HasPrefix(f, "-") {
		return false
	}
	if forgeFormat.MatchString(f) {
		return true
	}
	for _, w := range cmd.words[2:] {
		if !shCounts(w) {
			return false
		}
	}
	return forgeFormatNum.MatchString(f)
}

// args1 reports whether every word from the nth on is known.
func (c *forgeClearer) args1(cmd shCmd, n int) bool {
	for _, w := range cmd.words[n:] {
		if !c.known(w) {
			return false
		}
	}
	return true
}

// judgeDate admits date with a format and a time written in the call. GNU date reads
// times from a file with -f, and prints the lines it cannot read.
func judgeDate(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	for i := 1; i < len(cmd.words); i++ {
		s, ok := cmd.words[i].literal()
		if ok && (s == "-d" || s == "--date" || s == "-r") && i+1 < len(cmd.words) {
			i++
			if !shWhole(cmd.words[i]) || !c.known(cmd.words[i]) {
				return false
			}
			continue
		}
		if !ok || !forgeDateArg.MatchString(s) && !strings.HasPrefix(s, "--date=") {
			return false
		}
	}
	return true
}

var forgeFileTest = forgeRe(`^-[efrsnz]$`)

// mintFile reports whether w is `"$T"` for a variable a mint assigned here.
func (c *forgeClearer) mintFile(w shWord) bool {
	if len(w.segs) != 1 || !w.segs[0].quoted || w.segs[0].name == "" || w.segs[0].hasDef {
		return false
	}
	v := c.vars[w.segs[0].name]
	return v != nil && v.file
}

// shBesideOp reports whether word i of a test stands beside a literal operator, or is
// its only operand, so it cannot be the operator itself.
func shBesideOp(ws []shWord, i int) bool {
	n := len(ws)
	if ws[n-1].bare() == "]" || ws[n-1].bare() == "]]" {
		n--
	}
	op := func(k int) bool {
		if k < 1 || k >= n {
			return false
		}
		s := ws[k].bare()
		return s == "=" || s == "==" || s == "!=" || strings.HasPrefix(s, "-")
	}
	return op(i-1) || op(i+1) || n == 2
}

var forgeArith = forgeRe(`^-(eq|ne|lt|le|gt|ge)$`)

// shCounts reports whether a word is a number written out, `$?` or `$#`.
func shCounts(w shWord) bool {
	if len(w.segs) != 1 {
		return false
	}
	g := w.segs[0]
	return g.name == "?" || g.name == "#" || g.name == "" && !g.isSub && g.lit != "" && strings.Trim(g.lit, forgeDigits) == ""
}

func judgeReader(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	args, ok := c.args(cmd)
	if !ok {
		return false
	}
	for _, a := range args {
		if t.deny != nil && t.deny.MatchString(a.s) || strings.HasPrefix(a.s, "--") && !forgeLong.MatchString(a.s) && t.judgeLong(cmd) || !c.operand(a) {
			return false
		}
	}
	if grep := strings.HasSuffix(cmd.words[0].bare(), "grep"); !t.links && (!t.walks || grep && !forgeRecurses(args)) {
		return true
	}
	for _, a := range args {
		c.walk(a, t.links)
	}
	if t.walks {
		c.walkHere(args)
		return c.path(farg{s: "."})
	}
	return true
}

// forgeLong lists the long options a reader may have. It is a list of what may stand, not
// of what may not: GNU tools take any unambiguous start of an option's name, so `sort
// --files=x` is --files0-from.
var forgeLong = forgeRe(`^--$|^--(all|almost-all|apparent-size|after-context|basic-regexp|before-context|binary-files|block-size|brief|bytes|changed-group-format|chars|characters|check|color|colour|complement|context|count|delimiter|directory|exclude|exclude-dir|exclude-from|expand-tabs|extended-regexp|field-separator|fields|file|files-with-matches|files-without-match|fixed-strings|format|full-time|general-numeric-sort|group-directories-first|human-numeric-sort|human-readable|ignore-all-space|ignore-blank-lines|ignore-case|ignore-leading-blanks|ignore-space-change|ignore-trailing-space|include|inode|invert-match|key|label|line-number|line-regexp|lines|max-count|max-depth|max-line-length|mime|mime-type|month-sort|new-file|no-filename|no-ignore-case|no-messages|null|number|number-nonblank|numeric-sort|only-matching|output-delimiter|perl-regexp|printf|quiet|random-sort|recursive|regexp|report-identical-files|reverse|serial|show-all|show-ends|show-tabs|side-by-side|silent|size|sort|squeeze-blank|stable|strip-trailing-cr|summarize|suppress-common-lines|terse|text|time|time-style|total|unified|unique|version-sort|width|with-filename|word-regexp|words|zero-terminated)(=|$)`)

// judgeLong is false for a desk verb, whose options have one spelling and are its own.
func (t forgeTool) judgeLong(cmd shCmd) bool {
	return !strings.HasPrefix(cmd.words[0].bare(), "desk") && cmd.words[0].bare() != "issueboard"
}

// walkHere records a walk of the current directory, unless the last two arguments are
// words: then the last is a path, and the search starts there.
func (c *forgeClearer) walkHere(args []farg) {
	if n := len(args); n > 1 && !strings.HasPrefix(args[n-1].s, "-") && !strings.HasPrefix(args[n-2].s, "-") {
		return
	}
	c.walk(farg{s: "."}, false)
}

func forgeRecurses(args []farg) bool {
	for _, a := range args {
		if a.s == "--recursive" || len(a.s) > 1 && a.s[0] == '-' && a.s[1] != '-' && strings.Contains(a.s, "r") {
			return true
		}
	}
	return false
}

func judgeWriter(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	args, ok := c.args(cmd)
	if !ok {
		return false
	}
	name := cmd.words[0].bare()
	for i, a := range args {
		if a.open || i == 0 && !a.alt && name == "chmod" {
			continue
		}
		if name == "cp" || name == "mv" {
			c.walk(a, true)
			c.copied = c.copied || a.glob || name == "cp" && strings.HasPrefix(a.s, "-") && strings.ContainsAny(a.s, "rRa")
		}
		if strings.HasPrefix(a.s, "-") {
			if strings.ContainsAny(a.s, "=/") || strings.ContainsAny(a.s, "sSlLH") && !strings.HasPrefix(a.s, "--") {
				return false // links and attached directories
			}
			continue
		}
		if a.glob {
			if name == "chmod" || !c.path(a) {
				return false
			}
			if name == "rm" || name == "mv" {
				c.need.Writes = append(c.need.Writes, c.fulls(a)...)
			}
			continue
		}
		if !c.write(a) {
			return false
		}
	}
	return true
}

// judgeVerb admits a desk verb: every value is known and every file it is given is
// outside the credential stores.
func judgeVerb(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	return judgeReader(c, t, cmd, first, piped)
}

func judgeFor(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	if len(cmd.words) < 4 || cmd.words[2].bare() != "in" || len(cmd.redirs)+len(cmd.assigns) > 0 {
		return false
	}
	name := cmd.words[1].bare()
	if shNameLen(name) != len(name) || name == "" || !forgeNameOK(name, c.lex.Env) {
		return false
	}
	v := c.v(name)
	for _, w := range cmd.words[3:] {
		if len(w.segs) == 1 && w.segs[0].isSub {
			// The words of a command's output: any of them may be anything.
			if !c.sub(w.segs[0].sub) {
				return false
			}
			c.grew = c.grew || !v.open || v.atom
			v.open, v.atom, v.text = true, false, true
			continue
		}
		args, ok := c.expand(w, false)
		if !ok {
			return false
		}
		for _, a := range args {
			if a.open {
				c.grew = c.grew || !v.open || v.atom
				v.open, v.atom, v.text = true, false, true
			} else if a.glob {
				// A file the pattern finds: known by the directory it is in.
				i := strings.IndexAny(a.s, "*?")
				if !c.path(a) || strings.LastIndexByte(a.s[:i], '/') < 0 || strings.Contains(a.s[i:], "/") {
					return false
				}
				if !c.learn(v, a.s[:i]+"MATCH") {
					return false
				}
			} else if !c.learn(v, a.s) {
				return false
			}
		}
	}
	c.loops++
	c.frames = append(c.frames, fframe{kind: "for", names: map[string]fsure{name: {ok: true}}})
	return true
}

func judgeCd(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	args, ok := c.args(cmd)
	if !ok || len(cmd.words) != 2 || piped {
		return false
	}
	for _, a := range args {
		if a.open {
			continue
		}
		if a.glob || a.s == "" || strings.HasPrefix(a.s, "-") {
			return false
		}
		if strings.HasPrefix(a.s, "/") {
			if !c.moved(a.s) {
				return false
			}
			continue
		}
		if c.loops > 0 || c.lex.Env["CDPATH"] != "" || len(c.cwds) == 0 {
			return false
		}
		for _, b := range append([]string(nil), c.cwds...) {
			if !c.moved(pathSyntax{POSIX}.Join(b, a.s)) {
				return false
			}
		}
	}
	return true
}

// moved adds a directory the text may now be in. It keeps the earlier ones: a cd
// that fails, or one under a condition, leaves the text where it was.
func (c *forgeClearer) moved(d string) bool {
	if forgeStoreName.MatchString(d) {
		return false
	}
	if !forgeHasString(c.cwds, d) {
		c.cwds = append(c.cwds, d)
	}
	return len(c.cwds) <= 16
}

// judgeExport admits `export GH_TOKEN`, `export GH_TOKEN=<token value>` and
// settings from forgeSettings.
func judgeExport(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	if piped || len(cmd.words) < 2 || len(cmd.redirs) > 0 {
		return false
	}
	for _, w := range cmd.words[1:] {
		if w.bare() == "GH_TOKEN" {
			if set, _ := c.assigned("GH_TOKEN="); !set {
				return false
			}
			c.sure("GH_TOKEN", first, true)
			continue
		}
		if len(w.segs) == 0 || w.segs[0].quoted {
			return false
		}
		name, val, ok := strings.Cut(w.segs[0].lit, "=")
		if !ok || w.segs[0].name != "" || w.segs[0].isSub {
			return false
		}
		if name == "GH_TOKEN" {
			if val != "" || !c.tokenValue(shWord{segs: w.segs[1:]}) {
				return false
			}
			c.sure("GH_TOKEN", first, true)
			continue
		}
		rest, lit := shWord{segs: w.segs[1:]}.literal()
		if re := forgeSettings[name]; re == nil || !lit || !re.MatchString(val+rest) {
			return false
		}
		c.turned = c.turned || strings.HasPrefix(name, "DESK_")
	}
	return true
}

func judgeSet(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	switch strings.TrimPrefix(shWords(shCmd{words: cmd.words}), "set ") {
	case "-e", "+e", "-u", "+u", "-eu", "-o pipefail", "+o pipefail", "-eo pipefail", "-uo pipefail", "-euo pipefail", "-e -o pipefail", "-eu -o pipefail":
		return true
	}
	return false
}

// judgeUnset admits the names forgeListedReads admits, less the ones a cleared text
// depends on.
func judgeUnset(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	for _, w := range cmd.words[1:] {
		n := w.bare()
		if n == "GITHUB_TOKEN" || n == "GH_ENTERPRISE_TOKEN" || n == "GITHUB_ENTERPRISE_TOKEN" {
			continue
		}
		if !forgeVarName.MatchString(n) || !forgeNameOK(n, nil) || c.vars[n] != nil {
			return false
		}
	}
	return len(cmd.words) > 1
}

// judgeRead takes the names after `read -r` as holding anything.
func judgeRead(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	if len(cmd.words) < 3 || cmd.words[1].bare() != "-r" {
		return false
	}
	for _, w := range cmd.words[2:] {
		n := w.bare()
		if !forgeVarName.MatchString(n) || !forgeNameOK(n, c.lex.Env) {
			return false
		}
		v := c.v(n)
		c.grew = c.grew || !v.open || v.atom
		v.open, v.atom, v.text = true, false, true
		c.sure(n, first, true)
	}
	return true
}

func judgeCommand(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	return len(cmd.words) == 3 && cmd.words[1].bare() == "-v" && cmd.words[2].bare() != ""
}

func judgeMint(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	one := cmd
	one.opens, one.redirs, one.next = nil, nil, "" // the output is only a path
	_, _, ok := c.mint([]shCmd{one})
	return ok && !piped
}

// --- readers with a language or a long flag list of their own ---

var (
	forgeRgLong = forgeRe(`^--(glob|iglob|type|type-not|files|files-with-matches|files-without-match|count|count-matches|ignore-case|smart-case|case-sensitive|line-number|no-line-number|no-heading|heading|hidden|no-ignore|no-ignore-vcs|max-count|max-depth|max-columns|context|after-context|before-context|fixed-strings|word-regexp|line-regexp|only-matching|invert-match|multiline|multiline-dotall|pcre2|color|colors|sort|sortr|stats|json|replace|with-filename|no-filename|null|text|column|trim|vimgrep|regexp|no-messages|passthru|quiet)(=|$)|^--$`)
	// forgeRgShort: every short flag but -z, which runs a decompressor, and -L, which
	// follows links out of the directories named.
	forgeRgShort  = forgeRe(`^-[^-zL][^zL]*$`)
	forgeFindTest = forgeRe(`^-(name|iname|path|ipath|not|o|a|or|and|type|maxdepth|mindepth|newer|mtime|mmin|ctime|cmin|size|print|print0|prune|empty|regex|iregex|perm|user|group|links|ls|true|false|E|P|s|x|xdev|mount)$`)
	forgeFindTime = forgeRe(`^-[0-9]+[a-zA-Z]?$`)
	// A sed program: addresses, then p, d, q, =, or s with a plain flag. GNU sed's e
	// and w, and r, are not in it. A `[` must close before the next `/`, where BSD
	// and GNU sed agree.
	forgeSedPart = `(?:[^/\\\n\[\]]|\\[^\n]|\[[^/\\\n\[\]]+\])*`
	forgeSedAddr = `(?:[0-9]+|\$|/` + forgeSedPart + `/)`
	forgeSedCmd  = `(?:` + forgeSedAddr + `(?:,` + forgeSedAddr + `)?)?!?(?:[pdq=]|s/` + forgeSedPart + `/` + forgeSedPart + `/[gpI0-9]*|s\|[^|\\\n\[\]]*\|[^|\\\n]*\|[gpI0-9]*|s#[^#\\\n\[\]]*#[^#\\\n]*#[gpI0-9]*)`
	forgeSedProg = forgeRe(`^` + forgeSedCmd + `(?:;[ ]?` + forgeSedCmd + `)*;?$`)
	// An awk program that opens no file and runs no command: no getline, system, close,
	// gawk @ call or ENVIRON, and no `>` or `|` anywhere after a print.
	forgeAwkBad = forgeRe(`(?is)system|getline|close|fflush|environ|procinfo|argv|argc|@|print.*[>|]`)
	forgeJqBad  = forgeRe(`(^|[^A-Za-z0-9_.$])(import|include|modulemeta|input_filename|get_search_list)([^A-Za-z0-9_]|$)`)
)

func judgeRg(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	args, ok := c.args(cmd)
	if !ok {
		return false
	}
	for _, a := range args {
		if strings.HasPrefix(a.s, "-") && !forgeRgLong.MatchString(a.s) && !forgeRgShort.MatchString(a.s) || !c.operand(a) {
			return false
		}
		c.walk(a, false)
	}
	c.walkHere(args)
	return c.path(farg{s: "."})
}

func judgeFind(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	args, ok := c.args(cmd)
	if !ok {
		return false
	}
	for i, a := range args {
		if a.s == "-exec" && !a.alt {
			return c.findExec(cmd, args, i)
		}
		if strings.HasPrefix(a.s, "-") && !forgeFindTest.MatchString(a.s) && !forgeFindTime.MatchString(a.s) || !c.operand(a) {
			return false
		}
		c.walk(a, false)
	}
	c.walkHere(args)
	return c.path(farg{s: "."})
}

// findExec admits `-exec CMD … {} ;` and `-exec CMD … {} +` at the end of a find, for a
// CMD of forgeNamed. find names links as it finds them and CMD opens them, so what is
// under the roots counts as followed.
func (c *forgeClearer) findExec(cmd shCmd, args []farg, i int) bool {
	n := len(args)
	if n != len(cmd.words)-1 || n < i+4 || args[n-1].s != ";" && args[n-1].s != "+" || args[n-2].s != "{}" {
		return false
	}
	for _, a := range args[:i] {
		c.walk(a, true)
	}
	c.walk(farg{s: "."}, true)
	return c.path(farg{s: "."}) && c.named(cmd.words[i+2:n-1])
}

// named judges the command find or xargs runs on names it adds. words may hold `{}`.
func (c *forgeClearer) named(words []shWord) bool {
	if len(words) == 0 || !forgeNamed[words[0].bare()] {
		return false
	}
	run := shCmd{words: []shWord{words[0]}}
	for _, w := range words[1:] {
		if s, _ := w.literal(); s == ";" || s == "+" || s == "-exec" {
			return false // a second command for find
		}
		if w.bare() != "{}" {
			run.words = append(run.words, w)
		}
	}
	name := words[0].bare()
	if name == "sed" && (len(run.words) < 3 || run.words[1].bare() != "-n") {
		return false // a name would be the program, or a file it changes
	}
	if strings.HasSuffix(name, "grep") && !forgeHasPattern(run.words) {
		return false
	}
	return c.command(run, false, true)
}

// forgeNamed: readers that may be handed names from a search.
var forgeNamed = map[string]bool{"grep": true, "egrep": true, "fgrep": true, "wc": true, "cat": true, "head": true, "tail": true, "ls": true,
	"stat": true, "file": true, "basename": true, "dirname": true, "echo": true, "sed": true}

// forgeHasPattern: grep has a word that is no flag, its pattern, written before the names.
func forgeHasPattern(words []shWord) bool {
	for _, w := range words[1:] {
		if s, ok := w.literal(); ok && s != "" && s[0] != '-' {
			return true
		}
	}
	return false
}

// judgeXargs admits xargs of a reader, where what is piped in is a list of names from
// under directories this text names: git ls-files, find, rg --files, or rg or grep with
// -l, through filters that pass whole lines or drop them.
func judgeXargs(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	if len(c.before) == 0 || len(cmd.redirs) > 0 && !shOnlyErrors(cmd) {
		return false
	}
	for i, b := range c.before {
		if len(b.redirs) > 0 && !shOnlyErrors(b) || len(b.words) == 0 || len(b.assigns) > 0 {
			return false
		}
		if i == 0 {
			if !c.lists(b) {
				return false
			}
			continue
		}
		if !forgePasses.MatchString(b.words[0].bare()) {
			return false
		}
		for _, w := range b.words[1:] {
			s, ok := w.literal()
			if !ok || strings.HasPrefix(s, "-") && !forgePassFlag.MatchString(s) {
				return false
			}
		}
	}
	i := 1
	for ; i < len(cmd.words); i++ {
		switch b := cmd.words[i].bare(); {
		case b == "-0" || b == "-r":
		case (b == "-n" || b == "-P" || b == "-L") && i+1 < len(cmd.words) && shCounts(cmd.words[i+1]):
			i++
		case b == "-I" && i+1 < len(cmd.words) && cmd.words[i+1].bare() == "{}":
			i++
		case b == "-I{}":
		default:
			return c.named(cmd.words[i:])
		}
	}
	return false
}

var (
	forgePasses   = forgeRe(`^(grep|egrep|fgrep|sort|uniq|head|tail)$`)
	forgePassFlag = forgeRe(`^-([vEFiwxuz]+|[0-9]+|n[0-9]*|e)$`)
)

// lists reports whether b prints names of files under directories it names, and records
// those as followed: the reader opens a link that is on the list.
func (c *forgeClearer) lists(b shCmd) bool {
	args, ok := c.args(b)
	if !ok {
		return false
	}
	name, names := b.words[0].bare(), false
	for _, a := range args {
		if a.s == "-ls" || a.s == "-exec" || a.s == "-C" {
			return false
		}
		names = names || name == "rg" && (a.s == "--files" || forgeRgLFlag.MatchString(a.s)) || a.s == "--files-with-matches" || strings.HasSuffix(name, "grep") && forgeLFlag.MatchString(a.s)
	}
	switch {
	case name == "find" || name == "git" && len(b.words) > 1 && b.words[1].bare() == "ls-files" && !forgeHasArg(args, "-s") && !forgeHasArg(args, "--stage"):
	case (name == "rg" || strings.HasSuffix(name, "grep")) && names:
	default:
		return false
	}
	if name == "git" {
		args = args[1:]
	}
	for _, a := range args {
		c.walk(a, true)
	}
	c.walk(farg{s: "."}, true)
	return c.path(farg{s: "."})
}

var (
	forgeLFlag   = forgeRe(`^-[rniIwEF]*l[rniIwEF]*$`)
	forgeRgLFlag = forgeRe(`^-[niwF]*l[niwF]*$`)
)

func forgeHasArg(args []farg, s string) bool {
	for _, a := range args {
		if a.s == s {
			return true
		}
	}
	return false
}

func shOnlyErrors(cmd shCmd) bool {
	for _, r := range cmd.redirs {
		if r.fd != "2" {
			return false
		}
	}
	return true
}

// judgePs admits the process list with no environment in it.
func judgePs(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	w := shWords(shCmd{words: cmd.words})
	return w == "ps" || w == "ps aux" || w == "ps -ef" || w == "ps auxww" || w == "ps -A"
}

func judgeSed(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	args, ok := c.args(cmd)
	if !ok {
		return false
	}
	prog, inPlace := false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a.open:
		case a.alt && (!prog || strings.HasPrefix(a.s, "-")):
			return false // which value is the program is not settled
		case !prog && (a.s == "-n" || a.s == "-E" || a.s == "-r" || a.s == "-nE" || a.s == "-En"):
		case !prog && (a.s == "-i" || a.s == "-i.bak"):
			inPlace = true
			if i+1 < len(args) && args[i+1].s == "" {
				i++ // BSD sed's empty suffix
			}
		case a.s == "-e" && i+1 < len(args):
			if i++; args[i].alt || !forgeSedProg.MatchString(args[i].s) {
				return false
			}
			prog = true
		case !prog:
			if !forgeSedProg.MatchString(a.s) {
				return false
			}
			prog = true
		case strings.HasPrefix(a.s, "-"):
			return false
		case inPlace && !a.glob:
			// BSD sed takes the word after -i as a suffix, and then this one as the program.
			if strings.ContainsAny(a.s, " \t\n;{}") || !c.write(a) {
				return false
			}
		default:
			if !c.path(a) {
				return false
			}
		}
	}
	return prog || !c.final
}

func judgeAwk(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	args, ok := c.args(cmd)
	if !ok {
		return false
	}
	prog := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a.open:
		case a.alt && !prog:
			return false
		case !prog && (a.s == "-F" || a.s == "-v") && i+1 < len(args) && !args[i+1].alt:
			i++
		case !prog && strings.HasPrefix(a.s, "-F") && !strings.Contains(a.s, "/"):
		case strings.HasPrefix(a.s, "-"):
			return false
		case !prog:
			if forgeAwkBad.MatchString(strings.ReplaceAll(a.s, "||", "")) {
				return false
			}
			prog = true
		case !c.operand(a):
			return false
		}
	}
	return prog || !c.final
}

// judgeJq admits any filter but one that reads the environment or loads a module.
// The value after --arg NAME is data.
func judgeJq(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	for i := 1; i < len(cmd.words); i++ {
		if b := cmd.words[i].bare(); (b == "--arg" || b == "--argjson") && i+2 < len(cmd.words) && cmd.words[i+1].bare() != "" {
			if !c.known(cmd.words[i+2]) || len(cmd.words[i+2].segs) != 1 || cmd.words[i+2].segs[0].name != "" && !cmd.words[i+2].segs[0].quoted {
				return false
			}
			i += 2
			continue
		}
		vals, ok := c.expand(cmd.words[i], false)
		if !ok {
			return false
		}
		for _, a := range vals {
			if a.open {
				if c.final {
					return false
				}
				continue
			}
			if strings.HasPrefix(a.s, "-") && !forgeJqFlag.MatchString(a.s) {
				return false
			}
			if jqReadsOutside(a.s, true) || forgeJqBad.MatchString(a.s) || !c.operand(a) {
				return false
			}
		}
	}
	return true
}

var forgeJqFlag = forgeRe(`^-[rcensSjaMC]+$|^--(raw-output|compact-output|null-input|exit-status|slurp|sort-keys|raw-input|tab|join-output|arg|argjson|indent)$|^-R$|^-[rcensSjaMCR]+$`)

// --- git ---

// forgeGitReads: git subcommands that read or stage the local repository. None
// reaches a remote, so none starts a credential helper, and none runs a hook.
var forgeGitReads = map[string]bool{"status": true, "log": true, "diff": true, "show": true, "grep": true, "ls-files": true,
	"ls-tree": true, "rev-parse": true, "rev-list": true, "branch": true, "blame": true, "merge-base": true, "cat-file": true,
	"describe": true, "shortlog": true, "name-rev": true, "add": true, "diff-tree": true, "show-ref": true, "for-each-ref": true,
	"check-ignore": true, "symbolic-ref": true}

// forgeGitTwo: subcommands admitted only with the word after them.
var forgeGitTwo = map[string]bool{"worktree list": true, "stash list": true, "stash show": true, "remote -v": true, "remote get-url": true}

// forgeGitLong lists the long options git may have, whole: git too takes any unambiguous
// start of a name, so `git grep --open=./x` is --open-files-in-pager. Off the list is what
// runs a program, writes a file, signs, or reads outside the checkout.
var forgeGitLong = forgeRe(`^--$|^--(abbrev|abbrev-commit|abbrev-ref|absolute-git-dir|after|ahead-behind|all|all-match|ancestry-path|and|author|before|boundary|branch|branches|break|breaking-change|cached|cc|cherry-mark|cherry-pick|check|color|color-words|column|combined|committer|contains|count|cumulative|date|date-order|decorate|deleted|diff-algorithm|diff-filter|directory|dirstat|dry-run|error-unmatch|exclude|exclude-standard|exit-code|extended-regexp|files-with-matches|files-without-match|find-copies|find-renames|first-parent|fixed-strings|follow|force|fork-point|format|full-history|full-index|full-name|function-context|graph|grep|heading|heads|histogram|ignore-all-space|ignore-blank-lines|ignore-case|ignore-space-at-eol|ignore-space-change|ignored|independent|indent-heuristic|intent-to-add|invert-grep|is-ancestor|is-inside-work-tree|left-only|left-right|line-number|list|local|long|max-count|max-depth|merge-base|merged|merges|minimal|modified|name-only|name-status|no-abbrev|no-abbrev-commit|no-color|no-contains|no-decorate|no-ext-diff|no-merged|no-merges|no-notes|no-patch|no-prefix|no-renames|no-textconv|no-walk|not|null|numbered|numstat|octopus|oneline|only-matching|or|others|patch|patch-with-stat|path-format|patience|perl-regexp|pickaxe-all|pickaxe-regex|points-at|porcelain|pretty|quiet|raw|refresh|refs|regexp-ignore-case|relative|remotes|reverse|right-only|root|shortstat|short|show-current|show-function|show-prefix|show-toplevel|show-cdup|simplify-by-decoration|since|skip|sort|stage|staged|stat|staged|summary|symbolic|symbolic-full-name|tags|text|threads|topo-order|unified|unmerged|until|untracked|untracked-files|update|verbose|verify|word-diff|word-regexp)(=|$)`)

func judgeGit(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	args, ok := c.args(cmd)
	if !ok {
		return false
	}
	i, dirs := 0, c.cwds
	if len(dirs) == 0 {
		return false
	}
	for i < len(args) && strings.HasPrefix(args[i].s, "-") && !args[i].alt {
		switch args[i].s {
		case "-C":
			if i+1 >= len(args) || args[i+1].open || args[i+1].glob || args[i+1].alt || !c.path(args[i+1]) {
				return !c.final
			}
			var next []string
			for _, d := range dirs {
				if strings.HasPrefix(args[i+1].s, "/") {
					d = ""
				}
				next = append(next, d+"/"+args[i+1].s)
			}
			dirs = next
			i += 2
		case "--no-pager", "--no-optional-locks":
			i++
		default:
			return false
		}
	}
	if i >= len(args) || args[i].open || args[i].alt {
		return !c.final
	}
	sub := args[i].s
	if !forgeGitReads[sub] {
		if i+1 >= len(args) || !forgeGitTwo[sub+" "+args[i+1].s] || args[i+1].s == "-v" && len(args) > i+2 {
			return false // `git remote -v update` fetches
		}
	}
	for _, a := range args[i+1:] {
		if strings.HasPrefix(a.s, "--") {
			prints := sub == "rev-parse" && (a.s == "--git-dir" || a.s == "--git-common-dir")
			if !prints && !forgeGitLong.MatchString(a.s) || sub == "add" && a.s == "--patch" {
				return false
			}
		} else if strings.HasPrefix(a.s, "-") && (strings.Contains(a.s, "O") || sub == "add" && strings.ContainsAny(a.s, "eip")) {
			return false // git grep -O starts a pager it is given; add -e, -i and -p start an editor or a filter
		}
		if !c.operand(a) {
			return false
		}
	}
	if c.copied {
		return false // a copied tree can hold a repository with orders of its own
	}
	for _, d := range dirs {
		if !forgeHasString(c.need.GitDirs, d) {
			c.need.GitDirs = append(c.need.GitDirs, d)
		}
	}
	return len(c.need.GitDirs) <= 16
}

// --- gh under the role's App token ---

// forgeGhApp: gh commands that call the forge's API with the token they are given.
// Off the list: auth, config, alias and extension; status, browse and codespace;
// and what makes git talk to a remote (pr checkout, pr merge, repo clone, fork and
// sync), which would ask git's credential helper, not GH_TOKEN. None of these can be
// a gh alias: gh keeps no alias over or under a command that runs.
var forgeGhApp = func() map[string]bool {
	m := map[string]bool{}
	for _, g := range []string{"pr view list checks diff comment edit ready review close reopen create", "issue view list comment edit create close reopen",
		"run view list watch rerun cancel", "release view list", "workflow view list", "label list create edit",
		"search prs issues code commits repos", "repo view", "variable list get", "cache list", "ruleset list view"} {
		f := strings.Fields(g)
		for _, s := range f[1:] {
			m[f[0]+" "+s] = true
		}
	}
	return m
}()

var (
	// forgeGhData: flags whose value is text for the forge, so it may hold anything.
	forgeGhData = map[string]bool{"--body": true, "-b": true, "--title": true, "-t": true, "--json": true, "--jq": true, "-q": true,
		"--search": true, "-S": true, "--template": true, "--label": true, "-l": true, "--add-label": true, "--remove-label": true}
	// forgeGhFile: flags whose value is a file gh sends.
	forgeGhFile = map[string]bool{"--body-file": true, "-F": true, "--input": true, "--dir": true, "-D": true, "--field": true}
	// forgeGhBad: another host, or a flag that starts a browser or an editor.
	forgeGhBad   = forgeRe(`^--(hostname|web|editor|recover)|^-[a-zA-Z]*[we]$`)
	forgeGhHost  = forgeRe(`(?i)^(https?://)?(api\.|www\.)?github\.com/`)
	forgeGhRepoF = map[string]bool{"--repo": true, "-R": true}
)

// judgeGh admits a gh API command that runs with the role's token.
func judgeGh(c *forgeClearer, t forgeTool, cmd shCmd, first, piped bool) bool {
	set := false
	for _, a := range cmd.assigns {
		set = set || a.name == "GH_TOKEN"
	}
	if !set {
		set, _ = c.assigned("GH_TOKEN")
	}
	if !set || len(cmd.words) < 3 {
		return false
	}
	group, verb := cmd.words[1].bare(), cmd.words[2].bare()
	from, runs := 3, forgeGhApp[group+" "+verb]
	if group == "api" {
		from, runs = 2, true
	}
	if !runs {
		return false
	}
	c.waits = c.waits || verb == "watch"
	head, repo := false, group == "api" || group == "search"
	for i := from; i < len(cmd.words); i++ {
		flag := cmd.words[i].bare()
		head = head || flag == "--head" || flag == "-H" || strings.HasPrefix(flag, "--head=")
		if i+1 < len(cmd.words) && forgeGhData[flag] && !(group == "api" && flag == "-t") {
			i++
			if !c.known(cmd.words[i]) || !shWhole(cmd.words[i]) {
				return false
			}
			continue
		}
		repo = repo || forgeGhRepoF[flag] || strings.HasPrefix(flag, "--repo=") || strings.HasPrefix(flag, "-R")
		vals, ok := c.expand(cmd.words[i], false)
		if !ok {
			return false
		}
		prev := cmd.words[i-1].bare()
		for _, a := range vals {
			if group != "search" && (a.s == "auth" || a.s == "token") {
				return false // the words of the login's own commands are no name of a pull request or a path
			}
			c.waits = c.waits || a.s == "--watch"
			if forgeGhBad.MatchString(a.s) && !(group == "run" && verb == "list" && (a.s == "-w" || a.s == "-e")) {
				return false
			}
			// `gh repo view` takes HOST/OWNER/REPO.
			if !c.ghArg(a, prev) || group == "repo" && strings.Count(a.s, "/") > 1 && !forgeGhHost.MatchString(a.s) {
				return false
			}
		}
	}
	if group == "pr" && verb == "create" && !head {
		return false // with no --head gh may push the branch with git
	}
	c.need.Gh = true
	for _, d := range c.cwds {
		if !repo && !forgeHasString(c.need.Repos, d) {
			c.need.Repos = append(c.need.Repos, d)
		}
	}
	if p := cmd.words[0].pos; p >= 0 && p+2 <= len(c.mask) && c.text[p:p+2] == "gh" {
		c.mask[p], c.mask[p+1] = '_', '_'
	}
	return true
}

// shWhole reports whether a word is one argument whatever its variables hold.
func shWhole(w shWord) bool {
	for _, g := range w.segs {
		if (g.name != "" || g.isSub) && !g.quoted {
			return false
		}
	}
	return true
}

// ghArg judges one value of a gh argument that is not text for the forge. It may
// name no other host, where GH_TOKEN does not count, and no file in a credential
// store.
func (c *forgeClearer) ghArg(a farg, prev string) bool {
	s := a.s
	if a.open {
		// Known to start with text of its own: neither a flag nor a host.
		if !c.final {
			return true
		}
		if !strings.ContainsAny(s, "/=") || s[0] == '-' && !strings.Contains(s, "=") || forgeGhRepoF[prev] || forgeGhFile[prev] || strings.HasPrefix(s, "--repo") || strings.HasPrefix(s, "-R") || strings.Contains(s, "@") {
			return false
		}
	}
	if a.glob {
		return false
	}
	v := s
	if strings.HasPrefix(s, "-") {
		if _, val, ok := strings.Cut(s, "="); ok {
			v = val
		} else if len(s) > 2 && s[1] != '-' {
			v = s[2:]
		} else {
			return true
		}
	}
	if strings.HasPrefix(s, "--repo=") || strings.HasPrefix(s, "-R") || forgeGhRepoF[prev] {
		return forgeOwnerRepo.MatchString(v)
	}
	if strings.Contains(v, "://") && !forgeGhHost.MatchString(v) {
		return false
	}
	if strings.HasPrefix(v, "git@") {
		return false
	}
	if forgeGhFile[prev] || strings.HasPrefix(s, "--body-file=") || strings.HasPrefix(s, "--input=") || strings.HasPrefix(s, "--field=") || strings.HasPrefix(s, "-F") {
		_, file, at := strings.Cut(v, "=@")
		if !at {
			if strings.Contains(v, "=") && (prev == "-F" || prev == "--field") {
				return true // key=value, no file
			}
			file = v
		}
		if file == "-" || file == "" {
			return true
		}
		return c.path(farg{s: file})
	}
	return true
}

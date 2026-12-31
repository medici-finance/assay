package writepolicy

import "strings"

// --- clearing a credential refusal ---
//
// forgeTokenRead refuses on words, wherever they stand. This file clears such a
// call when it is one of a closed set of shapes that cannot reach the stored gh
// login. It never clears by what it fails to find: the whole text must be read by
// shParse, every command in it must be in the tables of forgetools.go with
// arguments that table admits, and every gh command must run under the role's App
// token, taken from desktoken's own file. Anything else keeps the refusal.
//
// Three things are asked of every cleared text, whatever its commands:
//   - no mention, even as data, of gh (outside a gh command judged here), its
//     configuration, git's credential helpers, the keychain or oauth_token
//     (forgeMention), so no text that spells a credential read clears by being
//     quoted, echoed or written to a file;
//   - no computed command name, and no argument whose value is not known;
//   - every file it opens is named, and the adapter has resolved each one outside
//     the credential stores (ForgeNeeds).
//
// What it cannot see: a program put behind a listed name (PATH, an alias or a
// function set before the call), git's own configured filters, and a file changed
// between this reading and the run. docs/write-policy.md states these.

// ForgeMint is a `desktoken` mint a cleared call depends on without checking that
// it worked. If it failed, gh would run with an empty GH_TOKEN and use the stored
// login, so the adapter must confirm desktoken has a usable token on disk for it.
type ForgeMint struct{ Role, Repo string }

// ForgeNeeds is what must hold outside the text for a clearing to stand. The
// adapter observes each item; ForgeCleared judges the answers.
type ForgeNeeds struct {
	Paths      []string    // files and directories the call opens or walks
	Globs      []string    // patterns the shell expands to files the call opens
	Protected  []string    // the credential stores they are judged against
	Absent     []string    // files that must not exist: they would shadow a module
	Mints      []ForgeMint // mints whose failure the text does not catch
	Writes     []string    // files a call that runs gh creates, changes or removes
	Walks      []ForgeWalk // files and directories read with what is under them
	GitDirs    []string    // directories git runs in
	MintDirs   []string    // directories desktoken may run in, when Mints is not empty
	Gh         bool        // gh runs: its default host must be github.com, where GH_TOKEN counts
	Repos      []string    // directories whose git remotes gh takes its host from
	TokenFiles []string    // literal token files: each must be desktoken's own, and not blank
}

// ForgeWalk is a path a command reads with everything under it. Follows says the
// command opens what a symlink under it leads to (diff, cp, mv, gofmt); the others
// (rg, grep -r, find) pass such a link by.
type ForgeWalk struct {
	Path    string
	Follows bool
}

// ForgeWalked is what the adapter found under a ForgeWalk: where its symlinks lead,
// and whether it saw all of them.
type ForgeWalked struct {
	Links []string
	Whole bool
}

// ForgeObservation answers ForgeNeeds. An item missing here did not hold.
// Resolved maps a path of Paths or Protected to its physical path, every symlink
// followed. Globs maps a pattern to the physical paths of the matches that are
// symlinks. Protected adds stores the lexical context could not name. GitTops maps a
// directory to the physical top of its checkout, for a checkout whose objects are all
// local. TokenDirs are desktoken's own directories, physical.
type ForgeObservation struct {
	Resolved   map[string]string
	Globs      map[string][]string
	Protected  []string
	Walked     map[string]ForgeWalked
	GitTops    map[string]string
	TokenDirs  []string
	Absent     map[string]bool
	Mints      map[ForgeMint]bool
	GhHost     bool
	Repos      map[string]bool
	TokenFiles map[string]bool
}

// ForgeClearing reports whether the command is a shape that cannot reach the
// stored gh login, given that the returned needs hold.
func (c Classification) ForgeClearing() (ForgeNeeds, bool) {
	return forgeClear(c.request.Target, c.lex)
}

// ForgeCleared judges the adapter's answers to ForgeClearing's needs. It asks for
// the needs again rather than take them from the caller.
func (c Classification) ForgeCleared(o ForgeObservation) bool {
	need, ok := c.ForgeClearing()
	if !ok {
		return false
	}
	for _, m := range need.Mints {
		if !o.Mints[m] {
			return false
		}
	}
	if need.Gh && !o.GhHost {
		return false
	}
	for _, d := range need.Repos {
		if !o.Repos[d] {
			return false
		}
	}
	for _, f := range need.TokenFiles {
		if !o.TokenFiles[f] {
			return false
		}
	}
	for _, f := range need.Absent {
		if !o.Absent[f] {
			return false
		}
	}
	stores := append(append([]string(nil), need.Protected...), o.Protected...)
	for _, p := range need.Protected {
		r, ok := o.Resolved[p]
		if !ok {
			return false
		}
		stores = append(stores, r)
	}
	for _, p := range need.Paths {
		r, ok := o.Resolved[p]
		if !ok || forgeStorePath(r, stores) || forgeStorePath(p, stores) {
			return false
		}
	}
	for _, g := range need.Globs {
		links, ok := o.Globs[g]
		if !ok {
			return false
		}
		for _, p := range links {
			if forgeStorePath(p, stores) || forgeOverlaps(p, o.TokenDirs) {
				return false
			}
		}
	}
	for _, w := range need.Walks {
		r, ok := o.Resolved[w.Path]
		seen, walked := o.Walked[w.Path]
		if !ok || !walked || w.Follows && !seen.Whole || forgeOverlaps(r, o.TokenDirs) {
			return false
		}
		for _, p := range seen.Links {
			if forgeStorePath(p, stores) || forgeOverlaps(p, o.TokenDirs) {
				return false
			}
		}
	}
	for _, p := range need.Writes {
		if r, ok := o.Resolved[p]; !ok || len(o.TokenDirs) == 0 || forgeOverlaps(r, o.TokenDirs) {
			return false
		}
	}
	for _, d := range need.GitDirs {
		if top, ok := o.GitTops[d]; !ok || forgeStorePath(top, stores) {
			return false
		}
	}
	return true
}

var (
	// forgeMention: a word that names the credential, a store that holds it or a tool
	// that prints it. gh itself is any run of letters `gh` that is not part of a name.
	forgeMention = forgeRe(`(?i)(^|[^a-z0-9_])gh([^a-z0-9_]|$)` +
		`|oauth_?token|git[- \t]+credential|credential[-.](osxkeychain|helper|manager|store|cache)` +
		`|hosts\.yml|gh_config_dir|\.config/gh|github cli|gh/config` +
		`|keychain|keyring|find-(generic|internet)-password|secret-tool|kwallet|libsecret` +
		`|\.netrc|git-credentials` +
		`|(\$[a-z0-9_]+|\$\{[a-z0-9_]+\}|\x60)["']?[ \t]+["']?auth([^a-z0-9_]|$)`)
	// forgeStoreName: a path component that is a credential store wherever it sits.
	forgeStoreName = forgeRe(`(?i)(^|/)(hosts\.yml|[._]netrc|\.git-credentials|keychains|keyrings|github cli|\.config/gh|\.password-store|\.gnupg|\.ssh)(/|$)`)
	// forgeTokenName: a token file or App key, which a cleared text may use only as GH_TOKEN.
	forgeTokenName = forgeRe(`(?i)(-token-[0-9]+|\.pem|\.token)$`)
)

// forgeStorePath reports whether p, or anything under it, is a credential store, a
// token file, or a view of a process's environment.
func forgeStorePath(p string, stores []string) bool {
	c := strings.ToLower(pathSyntax{POSIX}.Clean(p))
	if !strings.HasPrefix(c, "/") || c == "/" || forgeStoreName.MatchString(c) || forgeTokenName.MatchString(c) {
		return true
	}
	for _, d := range []string{"/proc", "/dev", "/sys", "/private/dev"} {
		if c == d || strings.HasPrefix(c, d+"/") {
			return c != "/dev/null" && c != "/dev/stdin" && c != "/dev/stdout" && c != "/dev/stderr"
		}
	}
	// macOS shows every home a second time under here, with no symlink to follow.
	return strings.HasPrefix(c, "/system/volumes") || forgeOverlaps(c, stores)
}

// forgeOverlaps reports whether p is one of dirs, is under one, or holds one.
func forgeOverlaps(p string, dirs []string) bool {
	c := strings.ToLower(pathSyntax{POSIX}.Clean(p))
	for _, s := range dirs {
		s = strings.ToLower(pathSyntax{POSIX}.Clean(s))
		if c == s || strings.HasPrefix(c, s+"/") || strings.HasPrefix(s, c+"/") {
			return true
		}
	}
	return false
}

// forgeStores lists the credential stores the lexical context can name.
func forgeStores(lex LexicalContext) []string {
	var out []string
	for _, h := range []string{lex.Home, lex.Env["HOME"]} {
		if h == "" {
			continue
		}
		for _, s := range []string{".config/gh", ".config/git/credentials", ".netrc", ".git-credentials", "Library/Keychains", ".local/share/keyrings"} {
			out = append(out, pathSyntax{POSIX}.Join(h, s))
		}
	}
	if d := lex.Env["GH_CONFIG_DIR"]; d != "" {
		out = append(out, d)
	}
	if d := lex.Env["XDG_CONFIG_HOME"]; d != "" {
		out = append(out, pathSyntax{POSIX}.Join(d, "gh"), pathSyntax{POSIX}.Join(d, "git/credentials"))
	}
	return out
}

const (
	forgeMaxValues = 64 // values one word may take
	forgeMaxPaths  = 96 // files one text may name
)

// fvar is what a text assigns to one variable, over all its assignments.
type fvar struct {
	vals []string    // literal values
	mint []ForgeMint // the mints whose token file it may hold
	file bool        // a mint assigned it, so only GH_TOKEN may read it
	open bool        // something else: the output of a cleared command
	atom bool        // open, but one word that starts with no `-`
	text bool        // something that is no count was assigned to it
}

// fframe is one compound command. names holds what is sure to be assigned inside
// it, each true when a failure of the assignment is known to have stopped the text.
type fframe struct {
	kind  string
	cond  bool // reading the condition of an if or a loop
	outer bool // the condition always runs, so its assignments reach past the command
	reach map[string]fsure
	names map[string]fsure
	base  map[string]fsure // names as the condition left them, for else and elif
	guard string           // `T=$(…) || {`: the name a closing exit makes sure
	exits bool             // the last command read here was exit
}

// fsure is a name the text is sure to have assigned. ok says a failed assignment
// would have stopped the text; owes lists mints that must have worked for the
// assignment to have run at all (`T=$(desktoken r) && export GH_TOKEN=…`).
type fsure struct {
	ok   bool
	owes []ForgeMint
}

type forgeClearer struct {
	text   string
	mask   []byte // the text with the gh of each judged gh command blanked
	lex    LexicalContext
	stores []string
	vars   map[string]*fvar
	grew   bool // this pass learned a value
	final  bool // every value is known: judge
	frames []fframe
	chain  map[string]fsure // sure within the current && chain
	before []shCmd          // the commands piped into the one being judged
	last   string           // the name the previous command assigned
	failed string           // the name whose assignment failed, if this command runs at all
	steady bool             // the previous command always ran, and only a mint in owes could fail it
	owes   []ForgeMint
	loops  int      // loops open here
	cwds   []string // every directory the text may be in
	writes []string // base names of the files it writes
	copied bool     // it copies or moves files the text does not name one by one
	turned bool     // it changes what desktoken itself reads
	waits  bool     // it can run long enough for a token on disk to age
	need   ForgeNeeds
}

// forgeClear reads s twice or more: until no assignment adds a value, then once to
// judge, so a value assigned late in a loop counts at its first use too.
func forgeClear(s string, lex LexicalContext) (ForgeNeeds, bool) {
	if lex.Platform != POSIX || !(pathSyntax{POSIX}).IsAbs(lex.Home) || !forgeEnvOK(lex.Env) {
		return ForgeNeeds{}, false
	}
	cmds, ok := shParse(s)
	if !ok {
		return ForgeNeeds{}, false
	}
	c := &forgeClearer{text: s, lex: lex, stores: forgeStores(lex), vars: map[string]*fvar{}}
	for pass := 0; pass < 6; pass++ {
		c.reset()
		if !c.run(cmds) {
			return ForgeNeeds{}, false
		}
		if c.final {
			if forgeMentions(string(c.mask)) {
				return ForgeNeeds{}, false
			}
			if len(c.need.Mints) > 0 {
				if c.turned || c.waits {
					return ForgeNeeds{}, false // what the adapter sees now is not what the mint will meet
				}
				c.need.MintDirs = c.cwds
			}
			if !c.need.Gh {
				c.need.Writes = nil
			}
			c.need.Protected = c.stores
			return c.need, true
		}
		c.final = !c.grew
	}
	return ForgeNeeds{}, false
}

func (c *forgeClearer) reset() {
	c.mask, c.grew = []byte(c.text), false
	c.frames, c.chain, c.last = []fframe{{names: map[string]fsure{}}}, map[string]fsure{}, ""
	c.steady, c.owes, c.failed = false, nil, ""
	c.loops, c.cwds, c.writes, c.need = 0, nil, nil, ForgeNeeds{}
	c.copied, c.turned, c.waits = false, false, false
	if (pathSyntax{POSIX}).IsAbs(c.lex.Cwd) {
		c.cwds = []string{c.lex.Cwd}
	}
}

// forgeMentions reports whether s names the credential, its stores or gh, as
// written or as a shell, echo -e or printf would decode it.
func forgeMentions(s string) bool {
	if forgeMention.MatchString(s) || forgeMention.MatchString(strings.NewReplacer("'", "", `"`, "", `\`, "").Replace(s)) {
		return true
	}
	if forgeHasWord(s, "oauth_token", false) || forgeHasWord(s, "git-credential", false) {
		return true
	}
	// gh behind an escape counts beside any mark, as gh written out does above.
	s = strings.NewReplacer("-", " ", ".", " ", ":", " ", ",", " ", "@", " ", "+", " ", "=", " ", "/", " ", "%", " ").Replace(s)
	return forgeHasWord(s, "gh", true) || forgeHasWord(strings.NewReplacer(`"`, " ", "'", " ").Replace(s), "gh", true)
}

// forgeEnvOK refuses an environment that points gh at another host, where GH_TOKEN
// does not count, or that hands a listed tool more options than the text shows.
func forgeEnvOK(env map[string]string) bool {
	if h := env["GH_HOST"]; h != "" && h != "github.com" {
		return false
	}
	if r := env["GH_REPO"]; r != "" && !forgeOwnerRepo.MatchString(r) {
		return false
	}
	for _, k := range []string{"RIPGREP_CONFIG_PATH", "GREP_OPTIONS", "GIT_EXTERNAL_DIFF", "GIT_DIR", "GIT_WORK_TREE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "PYTHONPATH", "PYTHONSTARTUP", "PYTHONHOME", "GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS"} {
		if env[k] != "" && env[k] != "0" {
			return false
		}
	}
	return true
}

// run judges cmds in order.
func (c *forgeClearer) run(cmds []shCmd) bool {
	start := 0
	for i, cmd := range cmds {
		if cmd.join != "|" {
			start = i
		}
		c.before = cmds[start:i]
		first := cmd.join == "" || cmd.join == ";"
		if cmd.join != "&&" && cmd.join != "|" {
			c.chain = map[string]fsure{}
		}
		if cmd.join != "&&" {
			c.owes = nil
		} else if c.steady {
			first = true
		}
		c.steady = false
		orAfter := ""
		if cmd.join == "||" {
			orAfter = c.last
		}
		c.last = ""
		if orAfter != "" {
			c.failed = orAfter
		} else if cmd.join == "" || cmd.join == ";" {
			c.failed = ""
		}
		for _, o := range cmd.opens {
			if !c.open(o, first, orAfter) {
				return false
			}
			if o != "!" {
				first, c.owes = true, nil
			}
		}
		if cmd.closes != "" {
			if !c.close(cmd) {
				return false
			}
			continue
		}
		top := len(c.frames) - 1
		c.frames[top].exits = false
		piped := cmd.join == "|" || cmd.next == "|"
		if len(cmd.words) == 0 {
			if piped || len(cmd.redirs) > 0 || len(cmd.assigns) != 1 {
				return false
			}
			a := cmd.assigns[0]
			if !c.assign(a.name, a.value, first, true) {
				return false
			}
			c.last, c.steady = a.name, first && cmd.next == "&&" && len(cmd.opens) == 0 && c.onlyMint(a)
			continue
		}
		// `T=$(…) || exit`: what runs after it ran with the assignment done.
		if cmd.words[0].bare() == "exit" && !piped {
			c.stopped(orAfter)
			c.frames[top].exits = first
		}
		if !c.command(cmd, first, piped) {
			return false
		}
		c.steady = first && cmd.next == "&&" && len(cmd.opens) == 0 && cmd.words[0].bare() == "export"
	}
	return true
}

// open enters a compound command, or its next part.
func (c *forgeClearer) open(o string, first bool, guard string) bool {
	top := &c.frames[len(c.frames)-1]
	switch o {
	case "if", "while", "until", "{":
		if o == "while" || o == "until" {
			c.loops++
		}
		f := fframe{kind: o, cond: o != "{", outer: first && len(c.owes) == 0, names: map[string]fsure{}}
		if o == "{" {
			f.guard = guard
		}
		c.frames = append(c.frames, f)
	case "then", "do":
		top.cond, top.base = false, forgeCopy(top.names)
	case "else":
		top.names = forgeCopy(top.base)
	case "elif":
		top.cond, top.outer, top.names = true, false, forgeCopy(top.base)
	}
	return true
}

func forgeCopy(m map[string]fsure) map[string]fsure {
	out := make(map[string]fsure, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (c *forgeClearer) close(cmd shCmd) bool {
	f := c.frames[len(c.frames)-1]
	c.frames = c.frames[:len(c.frames)-1]
	if f.kind == "while" || f.kind == "until" || f.kind == "for" {
		c.loops--
	}
	c.frames[len(c.frames)-1].exits = false
	if cmd.next != "|" { // a piped command runs in a shell of its own
		for name, s := range f.reach {
			c.put(name, s)
		}
		if f.exits {
			c.stopped(f.guard)
		}
	}
	return c.redirs(cmd)
}

// stopped records that a failure of name's assignment exits the shell. It counts
// only for an assignment that always runs, in the same compound command.
func (c *forgeClearer) stopped(name string) {
	names := c.frames[len(c.frames)-1].names
	if s, in := names[name]; in {
		s.ok = true
		names[name] = s
	}
}

// sure records that name is assigned from here on. ok says that a failure of the
// assignment would have stopped the text.
func (c *forgeClearer) sure(name string, first, ok bool) {
	c.chain[name] = fsure{ok: true}
	if !first {
		return
	}
	c.put(name, fsure{ok: ok, owes: append([]ForgeMint(nil), c.owes...)})
}

func (c *forgeClearer) put(name string, s fsure) {
	f := &c.frames[len(c.frames)-1]
	f.names[name] = s
	if f.cond && f.outer {
		if f.reach == nil {
			f.reach = map[string]fsure{}
		}
		f.reach[name] = s
	}
}

// onlyMint reports whether nothing but a failed mint could fail the assignment.
func (c *forgeClearer) onlyMint(a shAssign) bool {
	for _, g := range a.value.segs {
		if g.isSub && a.name != "GH_TOKEN" && !c.vars[a.name].file {
			return false
		}
	}
	return true
}

// assigned reports whether name is sure to hold what the text assigned, and whether
// a failed assignment is known to have stopped the text. A mint the answer rests on
// becomes a need.
func (c *forgeClearer) assigned(name string) (set, ok bool) {
	if name == c.failed {
		return false, false // `T=$(…) || use "$T"` uses it only when the mint failed
	}
	for _, f := range c.frames {
		if f.guard == name {
			return false, false
		}
	}
	if v, in := c.chain[name]; in {
		return true, v.ok
	}
	for i := len(c.frames) - 1; i >= 0; i-- {
		if v, in := c.frames[i].names[name]; in {
			c.needMints(v.owes)
			return true, v.ok
		}
	}
	return false, false
}

func (c *forgeClearer) v(name string) *fvar {
	if c.vars[name] == nil {
		c.vars[name] = &fvar{}
		c.grew = true
	}
	return c.vars[name]
}

func (c *forgeClearer) learn(v *fvar, val string) bool {
	for _, have := range v.vals {
		if have == val {
			return true
		}
	}
	v.vals = append(v.vals, val)
	c.grew = true
	return len(v.vals) <= forgeMaxValues
}

// assign judges `name=value`. direct is false under export, which hides a failed
// substitution.
func (c *forgeClearer) assign(name string, value shWord, first, direct bool) bool {
	if name == "GH_TOKEN" {
		if !c.tokenValue(value) {
			return false
		}
		// Not exported yet: gh sees it only once `export GH_TOKEN` has run.
		c.sure("GH_TOKEN=", first, true)
		return true
	}
	if !forgeNameOK(name, c.lex.Env) {
		return false
	}
	v := c.v(name)
	if len(value.segs) == 1 && value.segs[0].isSub {
		sub := value.segs[0].sub
		if ms, piped, ok := c.mint(sub); ok {
			c.grew, v.file = c.grew || !v.file, true
			for _, m := range ms {
				if !forgeHasMint(v.mint, m) {
					v.mint = append(v.mint, m)
				}
			}
			// With only `;` after it, a failed mint goes on to the next command.
			// (`set -e` does not count: a harness that runs the text with eval
			// before && turns it off.)
			c.sure(name, first, false)
			c.chain[name] = fsure{ok: direct && !piped}
			c.owes = append(append([]ForgeMint(nil), c.owes...), ms...)
			return len(v.mint) <= 8
		}
		if p, ok := c.tempFile(sub); ok {
			c.sure(name, first, true)
			return c.learn(v, p)
		}
		if !c.sub(sub) {
			return false
		}
		if !forgeCounts(sub) && !v.text {
			v.text, c.grew = true, true
		}
		if atom := forgeRevParse(sub); !v.open || v.atom && !atom {
			c.grew = c.grew || !v.open || v.atom != atom
			v.open, v.atom = true, atom
		}
		c.sure(name, first, true)
		return true
	}
	args, ok := c.expand(value, true)
	if !ok {
		return false
	}
	for _, a := range args {
		if a.open {
			c.grew = c.grew || !v.open || v.atom
			v.open, v.atom, v.text = true, false, true
		} else if !c.learn(v, a.s) {
			return false
		}
	}
	c.sure(name, first, true)
	return true
}

func forgeHasMint(ms []ForgeMint, m ForgeMint) bool {
	for _, h := range ms {
		if h == m {
			return true
		}
	}
	return false
}

// sub judges a command substitution. What it assigns stays inside it.
func (c *forgeClearer) sub(cmds []shCmd) bool {
	n, chain, last, owes := len(c.frames), c.chain, c.last, c.owes
	c.frames = append(c.frames, fframe{kind: "$(", names: map[string]fsure{}})
	c.chain = map[string]fsure{}
	ok := c.run(cmds)
	c.frames, c.chain, c.last, c.steady, c.owes = c.frames[:n], chain, last, false, owes
	return ok
}

// farg is one argument a word may give. open says the text after s is not known;
// alt, that the word may give another value instead.
type farg struct {
	s               string
	open, glob, alt bool
}

// expand returns every value word may give, or false when the text does not
// settle it: a variable the text does not surely assign, or an unquoted value that
// could split into several words.
func (c *forgeClearer) expand(w shWord, value bool) ([]farg, bool) {
	out := []farg{{}}
	for _, g := range w.segs {
		vals, open := []string{g.lit}, false
		switch {
		case g.tilde:
			vals = []string{c.lex.Home}
		case g.isSub:
			if !c.sub(g.sub) || !g.quoted && !value {
				return nil, false
			}
			vals, open = []string{""}, true
		case g.name != "":
			var ok bool
			if vals, open, ok = c.value(g, g.quoted || value); !ok {
				return nil, false
			}
		}
		var next []farg
		for _, a := range out {
			if a.open {
				next = append(next, a)
				continue
			}
			for _, v := range vals {
				next = append(next, farg{s: a.s + v, glob: a.glob || g.glob})
			}
			if open {
				next = append(next, farg{s: a.s, open: true, glob: a.glob || g.glob})
			}
		}
		if out = next; len(out) > forgeMaxValues {
			return nil, false
		}
	}
	return out, true
}

// value returns what a variable may hold: its literal values, and whether it may
// hold something else. Before the last pass an unknown value is taken as open.
func (c *forgeClearer) value(g shSeg, quoted bool) ([]string, bool, bool) {
	name := g.name
	if strings.IndexByte("?#$!", name[0]) >= 0 {
		return nil, true, true
	}
	v := c.vars[name]
	if v == nil {
		switch name {
		case "HOME":
			return []string{c.lex.Home}, false, true
		case "PWD":
			return c.cwds, false, len(c.cwds) > 0
		case "TMPDIR":
			t := c.lex.Env["TMPDIR"]
			if t == "" && g.hasDef {
				t = g.def
			}
			return []string{t}, false, (pathSyntax{POSIX}).IsAbs(t) && !strings.ContainsAny(t, " \t\n*?[")
		}
		return nil, true, !c.final
	}
	if v.file {
		return nil, false, false // a token file goes to GH_TOKEN and nowhere else
	}
	if set, _ := c.assigned(name); !set && c.final {
		return nil, false, false
	}
	if !quoted {
		if v.open && !v.atom {
			return nil, false, false
		}
		for _, s := range v.vals {
			if s == "" || strings.ContainsAny(s, " \t\n*?[]{}~^#") {
				return nil, false, false
			}
		}
	}
	vals := v.vals
	if g.hasDef {
		if !quoted && g.def == "" {
			return nil, false, false
		}
		vals = append(append([]string(nil), vals...), g.def)
	}
	return vals, v.open || len(vals) == 0, true
}

// known judges a word whose value does not matter, only that it is made of text,
// variables this text assigned and cleared commands.
func (c *forgeClearer) known(w shWord) bool {
	for _, g := range w.segs {
		switch {
		case g.isSub:
			if !c.sub(g.sub) {
				return false
			}
		case g.name != "":
			if strings.HasPrefix(g.name, "DESK_") {
				continue
			}
			if _, _, ok := c.value(g, true); !ok {
				return false
			}
		}
	}
	return true
}

// path records that the call opens p, or walks it. A pattern counts as the
// directory it starts in.
func (c *forgeClearer) path(a farg) bool {
	p := a.s
	if a.glob {
		i := strings.IndexAny(p, "*?")
		if strings.Contains(p[i:], "..") || strings.Contains(p, "**") {
			return false
		}
		if p = p[:strings.LastIndexByte(p[:i], '/')+1]; p == "" {
			p = "."
		}
	}
	bases := c.cwds
	if strings.HasPrefix(p, "/") {
		bases = []string{""}
	}
	if len(bases) == 0 {
		return false
	}
	for _, b := range bases {
		full, pattern := p, a.s
		if b != "" {
			full, pattern = b+"/"+p, b+"/"+a.s
		}
		if a.glob && !forgeHasString(c.need.Globs, pattern) {
			c.need.Globs = append(c.need.Globs, pattern)
		}
		if forgeHasString(c.need.Paths, full) {
			continue // judged when it was first named
		}
		if forgeStorePath(full, c.stores) {
			return false
		}
		c.need.Paths = append(c.need.Paths, full)
	}
	return len(c.need.Paths)+len(c.need.Globs) <= forgeMaxPaths
}

func forgeHasString(ss []string, s string) bool {
	for _, h := range ss {
		if h == s {
			return true
		}
	}
	return false
}

// write is path for a file the call creates or changes. A hook, a git setting or a
// program a later command would run is not one of the shapes.
func (c *forgeClearer) write(a farg) bool {
	if a.open || a.glob || !c.path(a) {
		return false
	}
	for _, f := range c.fulls(a) {
		if forgeObeyed.MatchString(f) {
			return false
		}
		c.need.Writes = append(c.need.Writes, f)
	}
	base := pathSyntax{POSIX}.Base(a.s)
	if forgeTools[base].judge != nil || base == "desktoken" || strings.HasPrefix(base, "-") {
		return false
	}
	c.writes = append(c.writes, base)
	return len(c.need.Writes) <= 4*forgeMaxPaths
}

// forgeObeyed: files a later git or python command would take orders from. A directory
// with a HEAD and a config of its own is a repository to git, wherever it is.
var forgeObeyed = forgeRe(`(?i)(^|/)(\.git|hooks|\.githooks)(/|$)|(^|/)(\.git(attributes|config|modules)[^/]*|config|config\.worktree|head|commondir|gitdir|alternates|usercustomize[^/]*|sitecustomize[^/]*|[^/]*\.(pth|pyc|so))/*$`)

// fulls returns the full paths a may name, one for each directory the text may be in. A
// pattern counts as the directory it starts in.
func (c *forgeClearer) fulls(a farg) []string {
	p := a.s
	if a.glob {
		i := strings.IndexAny(p, "*?")
		if p = p[:strings.LastIndexByte(p[:i], '/')+1]; p == "" {
			p = "."
		}
	}
	if strings.HasPrefix(p, "/") {
		return []string{p}
	}
	var out []string
	for _, b := range c.cwds {
		out = append(out, b+"/"+p)
	}
	return out
}

// walk records that a command reads a and what is under it.
func (c *forgeClearer) walk(a farg, follows bool) {
	if a.open || strings.HasPrefix(a.s, "-") || a.s == "" {
		return
	}
	for _, p := range c.fulls(a) {
		w := ForgeWalk{Path: p, Follows: follows}
		had := false
		for _, h := range c.need.Walks {
			had = had || h == w
		}
		if !had {
			c.need.Walks = append(c.need.Walks, w)
		}
	}
}

// redirs judges a command's redirections.
func (c *forgeClearer) redirs(cmd shCmd) bool {
	for _, r := range cmd.redirs {
		switch r.op {
		case "<<", ">&":
			continue
		case "<<<":
			if !c.known(r.target) {
				return false
			}
			continue
		}
		args, ok := c.expand(r.target, false)
		if !ok {
			return false
		}
		for _, a := range args {
			if a.open || a.glob || r.op == "<" && !c.path(a) || r.op != "<" && a.s != "/dev/null" && !c.write(a) {
				return false
			}
		}
	}
	return true
}

// mint reads a substitution that is `desktoken <role>` with the flags that only
// choose the token, on its own or piped to one line of head or tail.
func (c *forgeClearer) mint(sub []shCmd) (ms []ForgeMint, piped, ok bool) {
	if len(sub) == 2 && sub[0].next == "|" {
		if t := shWords(sub[1]); t != "tail -1" && t != "tail -n 1" && t != "tail -n1" && t != "head -1" && t != "head -n 1" && t != "head -n1" {
			return nil, false, false
		}
		piped = true
	} else if len(sub) != 1 {
		return nil, false, false
	}
	m := sub[0]
	if len(m.opens) > 0 || len(m.assigns) > 0 || len(m.words) < 2 || m.words[0].bare() != "desktoken" {
		return nil, false, false
	}
	for _, r := range m.redirs {
		if t, _ := r.target.literal(); r.fd != "2" || r.op != ">" || t != "/dev/null" {
			return nil, false, false
		}
	}
	var roles []string
	repos := []string{""}
	for i := 1; i < len(m.words); i++ {
		vals, good := c.expand(m.words[i], false)
		if !good {
			return nil, false, false
		}
		var lits []string
		for _, a := range vals {
			if a.glob {
				return nil, false, false
			}
			if a.open {
				if c.final {
					return nil, false, false
				}
				continue
			}
			lits = append(lits, a.s)
		}
		if len(lits) == 0 {
			lits = []string{"pending"}
		}
		switch f := lits[0]; {
		case f == "--no-rotate" && len(lits) == 1:
		case f == "--repo" && len(lits) == 1 && i+1 < len(m.words):
			i++
			vals, good := c.expand(m.words[i], false)
			if !good {
				return nil, false, false
			}
			repos = nil
			for _, a := range vals {
				if a.open && !c.final {
					continue
				}
				if a.open || a.glob || !forgeOwnerRepo.MatchString(a.s) {
					return nil, false, false
				}
				repos = append(repos, a.s)
			}
		case strings.HasPrefix(f, "--repo=") && len(lits) == 1 && forgeOwnerRepo.MatchString(f[len("--repo="):]):
			repos = []string{f[len("--repo="):]}
		case roles == nil:
			for _, r := range lits {
				if !forgeRole.MatchString(r) {
					return nil, false, false
				}
			}
			roles = lits
		default:
			return nil, false, false
		}
	}
	if roles == nil {
		return nil, false, false
	}
	if !c.final {
		return nil, piped, true
	}
	for _, r := range roles {
		for _, o := range repos {
			ms = append(ms, ForgeMint{Role: r, Repo: o})
		}
	}
	return ms, piped, true
}

// forgeRole is a role name as desktoken spells one.
var forgeRole = forgeRe(`^[a-z][a-z-]*$`)

// shWords is a command's words when every one is written bare, else "".
func shWords(cmd shCmd) string {
	if len(cmd.opens) > 0 || len(cmd.assigns) > 0 || len(cmd.redirs) > 0 {
		return ""
	}
	var out []string
	for _, w := range cmd.words {
		b := w.bare()
		if b == "" {
			return ""
		}
		out = append(out, b)
	}
	return strings.Join(out, " ")
}

// tokenValue judges the value given to GH_TOKEN: the contents of the file a mint
// printed, or of a token file named in the text. The adapter confirms the file, or
// the mint when the text would go on after it failed.
func (c *forgeClearer) tokenValue(value shWord) bool {
	if len(value.segs) != 1 || !value.segs[0].isSub {
		return false
	}
	sub := value.segs[0].sub
	if len(sub) != 1 || len(sub[0].opens) > 0 || len(sub[0].assigns) > 0 || len(sub[0].words) != 2 || sub[0].words[0].bare() != "cat" {
		return false
	}
	for _, r := range sub[0].redirs {
		if t, _ := r.target.literal(); r.fd != "2" || r.op != ">" || t != "/dev/null" {
			return false
		}
	}
	file := sub[0].words[1]
	if len(file.segs) == 1 {
		g := file.segs[0]
		if g.isSub {
			ms, _, ok := c.mint(g.sub)
			c.needMints(ms)
			return ok
		}
		if v := c.vars[g.name]; g.name != "" && v != nil && v.file {
			if !c.final {
				return true
			}
			set, ok := c.assigned(g.name)
			if !set || len(v.vals) > 0 || v.open {
				return false
			}
			if !ok {
				c.needMints(v.mint)
			}
			return true
		}
	}
	args, ok := c.expand(file, false)
	if !ok {
		return false
	}
	for _, a := range args {
		if a.open && !c.final {
			continue
		}
		if a.open || a.glob || !strings.HasPrefix(a.s, "/") || strings.Contains(a.s, "..") || !forgeTokenName.MatchString(a.s) {
			return false
		}
		if !forgeHasString(c.need.TokenFiles, a.s) {
			c.need.TokenFiles = append(c.need.TokenFiles, a.s)
		}
	}
	return len(c.need.TokenFiles) <= 8
}

func (c *forgeClearer) needMints(ms []ForgeMint) {
	for _, m := range ms {
		if !forgeHasMint(c.need.Mints, m) {
			c.need.Mints = append(c.need.Mints, m)
		}
	}
}

// tempFile reads a substitution that is mktemp, and returns a path standing for
// the file it makes.
func (c *forgeClearer) tempFile(sub []shCmd) (string, bool) {
	if len(sub) != 1 || len(sub[0].words) == 0 || sub[0].words[0].bare() != "mktemp" || len(sub[0].opens)+len(sub[0].assigns)+len(sub[0].redirs) > 0 {
		return "", false
	}
	p := ""
	for _, w := range sub[0].words[1:] {
		args, ok := c.expand(w, false)
		if !ok || len(args) != 1 || args[0].open || args[0].glob {
			return "", false
		}
		switch a := args[0].s; {
		case a == "-d":
		case strings.HasPrefix(a, "-") || p != "":
			return "", false
		default:
			p = a
		}
	}
	if p == "" {
		if p = c.lex.Env["TMPDIR"]; !(pathSyntax{POSIX}).IsAbs(p) || strings.ContainsAny(p, " \t\n*?[") {
			p = "/tmp"
		}
		p = pathSyntax{POSIX}.Join(p, "mktemp.XXXXXX")
	}
	return p, strings.HasPrefix(p, "/")
}

// forgeCounts reports whether sub prints one number and nothing else: `… | wc -l`, or
// `… | grep -c WORD`, each reading only what is piped to it.
func forgeCounts(sub []shCmd) bool {
	n := len(sub)
	if n < 2 || sub[n-1].join != "|" || len(sub[n-1].redirs)+len(sub[n-1].assigns)+len(sub[n-1].opens) > 0 || sub[n-1].closes != "" {
		return false
	}
	for _, s := range sub[1:] {
		if s.join != "|" {
			return false
		}
	}
	w := sub[n-1].words
	if len(w) == 2 && w[0].bare() == "wc" {
		b := w[1].bare()
		return b == "-l" || b == "-c" || b == "-w"
	}
	if len(w) == 3 && w[0].bare() == "grep" && w[1].bare() == "-c" {
		s, ok := w[2].literal()
		return ok && s != "" && s[0] != '-'
	}
	return false
}

// count reports whether a test may compare w as a number: digits, `$?`, `$#`, or a
// variable this text only ever sets to a count or to digits.
func (c *forgeClearer) count(w shWord) bool {
	if shCounts(w) {
		return true
	}
	if len(w.segs) != 1 || w.segs[0].name == "" || w.segs[0].hasDef {
		return false
	}
	v := c.vars[w.segs[0].name]
	if v == nil || v.text || v.file {
		return false
	}
	for _, s := range v.vals {
		if s == "" || strings.Trim(s, forgeDigits) != "" {
			return false
		}
	}
	set, _ := c.assigned(w.segs[0].name)
	return set
}

// forgeRevParse reports whether sub prints one commit id: `git rev-parse` or
// `git merge-base` of literal revisions, with no option that prints anything else.
func forgeRevParse(sub []shCmd) bool {
	if len(sub) != 1 || len(sub[0].words) < 3 || sub[0].words[0].bare() != "git" {
		return false
	}
	v := sub[0].words[1].bare()
	for _, w := range sub[0].words[2:] {
		if b := w.bare(); b == "" || strings.HasPrefix(b, "-") && b != "--verify" && b != "--short" {
			return false
		}
	}
	return v == "rev-parse" || v == "merge-base"
}

// forgeNames: variables a shell or a listed tool gives a meaning, by whole name.
var forgeNames = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`PATH HOME IFS ENV PWD OLDPWD SHELL ZDOTDIR FPATH CDPATH MANPATH MAILPATH MODULE_PATH
		NULLCMD READNULLCMD TMPDIR TMP TEMP TMPPREFIX TERM TERMINFO LINES COLUMNS UID EUID GID EGID USERNAME USER LOGNAME
		HOST HOSTNAME SHLVL LINENO RANDOM SECONDS REPLY MAIL TMOUT FUNCNEST FIGNORE WORDCHARS KEYTIMEOUT STTY ARGV0
		EDITOR VISUAL PAGER MANPAGER BROWSER NETRC KUBECONFIG LANG LANGUAGE TZ PPID PIPESTATUS DIRSTACK GROUPS OPTARG OPTIND
		OPTERR PROMPT RPROMPT PS1 PS2 PS3 PS4 SPROMPT TIMEFMT TIMEFORMAT CPUTYPE MACHTYPE OSTYPE VENDOR EPOCHSECONDS
		EPOCHREALTIME SRANDOM GLOBIGNORE GLOBSORT FCEDIT INPUTRC CHILD_MAX COPROC EXECIGNORE MAPFILE HOSTFILE HOSTTYPE
		path fpath cdpath manpath mailpath module_path psvar watch status argv pipestatus prompt histchars signals options
		commands functions aliases builtins modules parameters keymaps widgets dirstack jobdirs jobstates jobtexts
		historywords history userdirs nameddirs usergroups funcstack funcfiletrace functrace funcsourcetrace reswords
		galiases saliases errnos sysparams mapfile terminfo termcap langinfo patchars zsh_eval_context fignore _ opterr`) {
		m[n] = true
	}
	return m
}()

// forgeNamePrefix: families of such variables.
var forgeNamePrefix = forgeRe(`^(BASH|ZSH|GIT|GH_|GITHUB|GITLAB|GLAB|LD_|DYLD|LC_|PYTHON|PERL|RUBY|NODE|NPM|GO[A-Z]|CGO|RIPGREP|GREP|LESS|SSH|XDG|ASSAY|DESK|CELL|JQ|AWK|POSIX|HIST|TRY|CLAUDE|ANTHROPIC|CODEX|ZLS|DIRSTACK|dis_|zsh|zle|HTTP|HTTPS|NO_PROXY|http|https|SSL|CURL|MAKE)`)

// forgeNameOK reports whether a text may assign name: a variable of its own, that
// no shell or tool reads and that the session does not already export.
func forgeNameOK(name string, env map[string]string) bool {
	_, exported := env[name]
	return !exported && !forgeNames[name] && !forgeNamePrefix.MatchString(name)
}

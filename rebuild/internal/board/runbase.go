package board

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// `verifyrun --fail-first`: which commit the risk-bearing rows are run on first, and that run.

const baseLogOutside = "base-log must be outside the admitted and baseline history homes"

// tellGit runs git anew, and fails with what git said.
func tellGit(root string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	var said bytes.Buffer
	cmd.Stderr = &said
	out, err := cmd.Output()
	if err != nil {
		why := strings.TrimSpace(said.String())
		if why == "" {
			why = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), why)
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func commitAt(root, rev string) string {
	id, err := tellGit(root, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil || !objectIDRe.MatchString(id) {
		return ""
	}
	return id
}

// pathIn is a file's path in a directory; "" when it is not below it.
func pathIn(root, path string) string {
	real := func(p string) string {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		return p
	}
	rel, err := filepath.Rel(real(root), real(path))
	if path == "" || err != nil || rel == "." || !filepath.IsLocal(rel) {
		return ""
	}
	return filepath.ToSlash(rel)
}

// pickBase settles on the tree without the change: the merge-base with origin/main, or the parent of the delivering commit.
func pickBase(root, rev, delivering, brief string) (base, delivery string, err error) {
	bad := func(format string, a ...any) (string, string, error) { return "", "", fmt.Errorf(format, a...) }
	for _, f := range [][2]string{{"--base", rev}, {"--delivering-commit", delivering}} {
		if strings.HasPrefix(f[1], "-") {
			return bad("%s %q is not a revision", f[0], f[1])
		}
	}
	v := NewView(root, LoadConfig(false), Options{})
	if rev != "" {
		if base = commitAt(root, rev); base == "" {
			return bad("--base %q names no commit in this clone", rev)
		}
	}
	if delivering != "" {
		if delivery = commitAt(root, delivering); delivery == "" {
			return bad("--delivering-commit %q names no commit in this clone", delivering)
		}
		parent, why := v.parentOf(delivery)
		if why != "" {
			return bad("--delivering-commit %q is refused: %s", delivering, why)
		}
		if base != "" && base != parent {
			return bad("--base %q is refused: it is not the parent of the delivering commit %s (its first parent is %s); omit --base, which then defaults to that parent", rev, short12(delivery), short12(parent))
		}
		base = parent
	}
	fork := v.onlyBase("HEAD", remoteMain)
	if base == "" {
		if fork == "" {
			return bad("the merge-base of HEAD and origin/main cannot be resolved (fetch origin/main, or pass --delivering-commit <the commit that delivered the change>)")
		}
		base = fork
	}
	named := fmt.Sprintf("the default base (the merge-base of HEAD and origin/main) %q is refused: ", short12(base))
	if delivery != "" {
		named = fmt.Sprintf("--delivering-commit %q is refused: ", delivering)
	} else if rev != "" {
		named = fmt.Sprintf("--base %q is refused: ", rev)
	}
	head, rel := commitAt(root, "HEAD"), pathIn(root, brief)
	switch {
	case fork == "":
		return bad("%sthe merge-base of HEAD and origin/main cannot be resolved, so the base cannot be bound to it (fetch origin/main and re-run)", named)
	case head == "":
		return bad("%sHEAD could not be resolved, so the base cannot be shown to differ from it", named)
	case rel == "" && base == head:
		return bad("%sthe base is HEAD itself (%s) and the brief does not resolve under this clone: the base rows would run on the changed tree and cannot show it failing, and no other base is accepted for a brief outside the root, so no --base can fix this; run from a clone whose origin/main does not yet hold the change, or on a cross-repository admission", named, head)
	}
	if stray, unheld := v.baseFault(rel, baseRun{base: base, head: head, delivering: delivery}); stray+unheld != "" {
		return bad("%s%s", named, stray+unheld)
	}
	return base, delivery, nil
}

// pickCrossBase accepts only the merge-base, since nothing in the deliverable binds another commit to the brief.
func pickCrossBase(root, rev string) (string, error) {
	const must = "a cross-repository base must be the deliverable merge-base of HEAD and origin/main exactly, and "
	if strings.HasPrefix(rev, "-") {
		return "", fmt.Errorf("--base %q is not a revision", rev)
	}
	fork := NewView(root, LoadConfig(false), Options{}).onlyBase("HEAD", remoteMain)
	if fork == "" {
		return "", errors.New(must + "that merge-base cannot be resolved in the deliverable clone (fetch origin/main there); refusing rather than accept an unbounded base")
	}
	switch commitAt(root, "HEAD") {
	case "":
		return "", errors.New(must + "HEAD cannot be resolved in the deliverable clone; refusing")
	case fork:
		return "", fmt.Errorf("the deliverable merge-base of HEAD and origin/main is HEAD itself (%s): origin/main already holds this change, so the base rows would run on the changed tree and cannot show it failing. A cross-repository run accepts no other base, so no --base can fix this; run from a deliverable clone whose HEAD is the delivering change and whose origin/main does not yet hold it (binding the base to the delivering change is #2721)", fork)
	}
	if rev == "" {
		return fork, nil
	}
	switch commitAt(root, rev) {
	case "":
		return "", fmt.Errorf("--base %q names no commit in this clone", rev)
	case fork:
		return fork, nil
	}
	return "", fmt.Errorf("--base %q is refused: a cross-repository base must be the deliverable merge-base %s exactly (an ancestor of it predates the change; a later commit carries part of it)", rev, fork)
}

// baseResult is what a row did on the base; its output is named only when it was kept.
type baseResult struct {
	base, state, delivering string
	exit                    int
	sum, log                string
}

var notAtBase = baseResult{state: "not-selected", exit: -1}

func (b baseResult) cell(head string) string {
	base := b.base
	if base == "" {
		base = "-"
	}
	s := "base=" + base + " " + b.state
	if in(b.state, "red", "green") {
		s += " rc=" + exitCell(b.exit)
	}
	return s + " · head=" + head
}

// runAtBase runs the chosen rows in a worktree of the base.
func (p *rowRunner) runAtBase(root, base string, rows []VerifyRow, chosen map[string]bool, keep *baseLog) (map[string]baseResult, error) {
	out := map[string]baseResult{}
	var some []VerifyRow
	for _, r := range rows {
		out[r.ID] = notAtBase
		if chosen[r.ID] {
			some = append(some, r)
		}
	}
	if len(some) == 0 {
		return out, nil
	}
	tmp, err := os.MkdirTemp("", "verifyrun-base-")
	if err != nil {
		return nil, err
	}
	tree := filepath.Join(tmp, "tree")
	defer func() {
		tellGit(root, "worktree", "remove", "--force", tree)
		os.RemoveAll(tmp)
	}()
	if _, err := tellGit(root, "worktree", "add", "--detach", "--quiet", tree, base); err != nil {
		return nil, fmt.Errorf("checking out the base %s: %w", short12(base), err)
	}
	inner := *p
	var kept error
	if keep != nil {
		inner.capture = func(id string, output []byte) error {
			kept = keep.add(id, output)
			return kept
		}
	}
	for i, w := range inner.runRows(tree, some, rowRecord{}) {
		b := baseResult{base: short12(base), exit: w.exit, state: "unproven"}
		switch w.state {
		case stateSkipped:
			b = notAtBase
		case statePass:
			b.state = "green"
		case stateFail:
			b.state = "red"
		default:
			if in(some[i].Shell, "", "sh") && absentAtBase(root, base, some[i].Command) {
				b.state = "absent"
			}
		}
		if keep != nil && in(b.state, "red", "green") {
			b.sum, b.log = keep.rows[w.id][0], keep.rows[w.id][1]
		}
		out[w.id] = b
	}
	if kept != nil {
		return nil, fmt.Errorf("retaining base primary output: %w", kept)
	}
	return out, nil
}

// weighBase tells what the base showed about each row, and raises the exit code for a risk-bearing row it proves nothing of.
func weighBase(stdout io.Writer, ws []rowRecord, at map[string]baseResult, risky map[string]bool, worst int, cross bool) int {
	hint := "if the change is already merged, pass --delivering-commit <the commit that delivered it>"
	if cross {
		hint = "a cross-repository run accepts only the deliverable merge-base as its base, so strengthen the row until it fails there"
	}
	for _, w := range ws {
		b, ok := at[w.id]
		if !ok || w.state == stateSkipped {
			continue
		}
		switch {
		case b.state == "green" && w.state == statePass:
			fmt.Fprintf(stdout, "row %s: non-discriminating — green at base %s and pass at head; it passes with or without the change (%s)\n", w.id, b.base, hint)
			if risky[w.id] && worst == 0 {
				worst = 1
			}
		case b.state == "unproven":
			fmt.Fprintf(stdout, "row %s: unproven at base %s — the row could not run there, so it was never shown to fail\n", w.id, b.base)
			if risky[w.id] {
				worst = 2
			}
		case b.state == "red":
			fmt.Fprintf(stdout, "row %s: fail-first — red at base %s, %s at head\n", w.id, b.base, w.state)
		case b.state == "absent":
			fmt.Fprintf(stdout, "row %s: fail-first — absent at base %s: the row could not run there, but it needs the PASS line of a test that base does not name, so it cannot pass there; %s at head\n", w.id, b.base, w.state)
		}
	}
	return worst
}

// baseLog is a new private directory that keeps the base's outputs, one file a row.
type baseLog struct {
	dir  *os.Root
	rows map[string][2]string // digest and file name
}

func newBaseLog(path string, homes ...string) (*baseLog, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("base-log must be a clean absolute path without traversal")
	}
	var apart []os.FileInfo
	for _, h := range homes {
		abs, err := filepath.Abs(h)
		if err != nil {
			return nil, err
		}
		real, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve base-log home: %w", err)
		}
		if _, in := withinDir(real, path); in {
			return nil, errors.New(baseLogOutside)
		}
		info, err := os.Stat(real)
		if err != nil {
			return nil, err
		}
		apart = append(apart, info)
	}
	parent, err := openDirs(filepath.Dir(path), apart...)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	name := filepath.Base(path)
	if err := parent.Mkdir(name, 0o700); err != nil {
		return nil, err
	}
	made, err := parent.Lstat(name)
	if err != nil || !made.IsDir() {
		return nil, errors.New("base-log directory changed after creation")
	}
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	if info, err := dir.Stat("."); err != nil || !os.SameFile(made, info) || info.Mode().Perm() != 0o700 {
		dir.Close()
		return nil, errors.New("base-log directory is not private")
	}
	return &baseLog{dir, map[string][2]string{}}, nil
}

// openDirs opens a directory one part at a time, so that no link and none of the homes is on the way.
func openDirs(path string, homes ...os.FileInfo) (*os.Root, error) {
	anchor := filepath.VolumeName(path) + string(filepath.Separator)
	at, err := os.OpenRoot(anchor)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*os.Root, error) {
		at.Close()
		return nil, err
	}
	home := func(info os.FileInfo) bool {
		return slices.ContainsFunc(homes, func(h os.FileInfo) bool { return os.SameFile(info, h) })
	}
	if info, err := at.Stat("."); err != nil || home(info) {
		return fail(errors.New(baseLogOutside))
	}
	for part := range strings.SplitSeq(strings.TrimPrefix(path, anchor), string(filepath.Separator)) {
		if in(part, "", ".") {
			continue
		}
		before, err := at.Lstat(part)
		switch {
		case err != nil:
			return fail(err)
		case !before.IsDir():
			return fail(errors.New("output parent must contain only real directories"))
		case home(before):
			return fail(errors.New(baseLogOutside))
		}
		next, err := at.OpenRoot(part)
		if err != nil {
			return fail(err)
		}
		at.Close()
		at = next
		if after, err := at.Stat("."); err != nil || !os.SameFile(before, after) {
			return fail(errors.New("output parent changed while opening"))
		}
	}
	return at, nil
}

func (l *baseLog) close() {
	if l != nil {
		l.dir.Close()
	}
}

func (l *baseLog) add(id string, output []byte) error {
	if l.rows[id][1] != "" {
		return errors.New("duplicate base output row")
	}
	if len(l.rows) >= 999999 {
		return errors.New("too many base output rows")
	}
	name := fmt.Sprintf("row-%06d.log", len(l.rows)+1)
	f, err := l.dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err = f.Chmod(0o600); err == nil {
		if info, bad := f.Stat(); bad != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
			err = errors.New("base output file is not private and owner-readable")
		}
	}
	if err == nil {
		if _, err = f.Write(output); err == nil {
			err = f.Sync()
		}
	}
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		l.dir.Remove(name)
		return err
	}
	l.rows[id] = [2]string{"sha256:" + hexSum(string(output)), name}
	return nil
}

// A row that could not run at the base may still be known to fail there: when its command, read in full, needs the
// PASS line of a Go test the base does not name. Any command the reader below does not know word for word is not read.

var (
	absentRedirRe  = regexp.MustCompile(`^(?:2>&1|1?>)`)
	absentRefRe    = regexp.MustCompile(`^"\$(?:([A-Za-z_][A-Za-z0-9_]*)|\{([A-Za-z_][A-Za-z0-9_]*)\})"`)
	absentMktempRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)=\$\(mktemp\)`)
	absentWordRe   = regexp.MustCompile("^(?:[A-Za-z0-9_./:=,+-]|'[^']*'|\"[^\"$`\\\\!]*\")+")
	absentQuoteRe  = regexp.MustCompile(`'([^']*)'|"([^"]*)"`)
	absentTrapRe   = regexp.MustCompile(`^rm -f ("\$.*")$`)
	absentPathRe   = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	absentPassRe   = regexp.MustCompile(`^--- PASS: (Test[A-Za-z0-9_]*) ?$`)
	absentEnvRe    = regexp.MustCompile(`^(?:GOWORK=off|CGO_ENABLED=[01]|GOTOOLCHAIN=(?:local|auto|go1\.[0-9]+(?:\.[0-9]+)?))$`)
	goTestSwitches = []string{"v", "short", "failfast", "json", "race"}
	goTestValues   = []string{"run", "skip", "count", "timeout", "tags", "p", "parallel", "cpu", "shuffle"}
)

type absentWord struct {
	text   string
	quoted bool
	ref    string // the variable, when the word is one quoted reference
	temp   string // NAME, when the word is NAME=$(mktemp)
	redir  bool
}

type absentCommand struct {
	words       []absentWord
	open, close int // the parentheses around it
}

// absentCommands splits a command joined only by && into its simple commands.
func absentCommands(s string) (all []absentCommand, ok bool) {
	var cur absentCommand
	depth, target := 0, false // target: a > waits for its file
	ends := func() bool { return s == "" || strings.ContainsAny(s[:1], " \t)&") }
	for s != "" {
		var w absentWord
		switch redir := absentRedirRe.FindString(s); {
		case strings.Contains(shellBlanks, s[:1]):
			s = s[1:]
			continue
		case strings.HasPrefix(s, "&&"):
			if len(cur.words) == 0 || target {
				return nil, false
			}
			all, cur, s = append(all, cur), absentCommand{}, s[2:]
			continue
		case s[0] == ')':
			if len(cur.words) == 0 || target || depth == 0 {
				return nil, false
			}
			cur.close++
			depth--
			s = s[1:]
			continue
		case cur.close > 0:
			return nil, false
		case s[0] == '(':
			if len(cur.words) > 0 || strings.HasPrefix(s, "((") {
				return nil, false
			}
			cur.open++
			depth++
			s = s[1:]
			continue
		case redir != "":
			s = s[len(redir):]
			if w.redir = true; redir == "2>&1" {
				w.text = redir
			}
			if target || w.text != "" && !ends() || w.text == "" && s != "" && strings.ContainsAny(s[:1], ">&|(") {
				return nil, false
			}
			target = w.text == ""
			cur.words = append(cur.words, w)
			continue
		}
		if m := absentRefRe.FindStringSubmatch(s); m != nil {
			w.ref, s = m[1]+m[2], s[len(m[0]):]
		} else if m := absentMktempRe.FindStringSubmatch(s); m != nil {
			w.temp, s = m[1], s[len(m[0]):]
		} else if word := absentWordRe.FindString(s); word != "" {
			w.text, s = absentQuoteRe.ReplaceAllString(word, "$1$2"), s[len(word):]
			w.quoted = strings.ContainsAny(word, `'"`)
		} else {
			return nil, false
		}
		if !ends() {
			return nil, false
		}
		target = false
		cur.words = append(cur.words, w)
	}
	return append(all, cur), len(cur.words) > 0 && depth == 0 && !target
}

// neededPasses are the tests whose PASS line a command greps from the output of its own `go test`.
func neededPasses(command string) (names []string) {
	all, ok := absentCommands(strings.ReplaceAll(command, `\|`, "|"))
	if !ok {
		return nil
	}
	type file struct {
		depth   int
		written bool
	}
	files, depth := map[string]*file{}, 0
	for _, c := range all {
		depth += c.open
		words := c.words
		for _, w := range words {
			if w.ref != "" && files[w.ref] == nil || w.temp != "" && (len(words) != 1 || files[w.temp] != nil) {
				return nil
			}
		}
		env := 0
		for env < len(words) && !words[env].quoted && absentEnvRe.MatchString(words[env].text) {
			env++
		}
		if env == len(words) {
			return nil
		}
		args := words[env:]
		redirected := slices.ContainsFunc(args, func(w absentWord) bool { return w.redir })
		switch name := args[0]; {
		case name.temp != "":
			files[name.temp] = &file{depth: depth}
		case name.quoted || name.text != "go" && (env > 0 || redirected):
			return nil
		case name.text == "cd":
			if len(args) != 2 || args[1].ref != "" || !absentPath(args[1].text) {
				return nil
			}
		case name.text == "trap":
			if len(args) != 3 || !in(args[2].text, "0", "EXIT") {
				return nil
			}
			m := absentTrapRe.FindStringSubmatch(args[1].text)
			if m == nil {
				return nil
			}
			ref := absentRefRe.FindStringSubmatch(m[1])
			if ref == nil || ref[0] != m[1] || files[ref[1]+ref[2]] == nil {
				return nil
			}
		case name.text == "go":
			to := goTestInto(args)
			if files[to] == nil || files[to].written {
				return nil
			}
			files[to].written = true
		case in(name.text, "grep", "fgrep"):
			test, from, ok := passGrep(args[1:])
			if !ok || test != "" && !files[from].written {
				return nil
			}
			if test != "" {
				names = append(names, test)
			}
		default:
			return nil
		}
		for range c.close {
			for name, f := range files {
				if f.depth >= depth {
					delete(files, name)
				}
			}
			depth--
		}
	}
	return names
}

func absentPath(p string) bool {
	return absentPathRe.MatchString(p) && !strings.ContainsAny(p[:1], "/-") && !in("..", strings.Split(p, "/")...)
}

// goTestInto is the variable that names the file a plain `go test` writes to, or "".
func goTestInto(args []absentWord) (to string) {
	if len(args) < 2 || args[1].text != "test" {
		return ""
	}
	for i := 2; i < len(args); i++ {
		a := args[i]
		flag, value, given := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(a.text, "-"), "-"), "=")
		switch {
		case a.redir && a.text != "":
		case a.redir:
			if i++; to != "" || i == len(args) || args[i].ref == "" {
				return ""
			}
			to = args[i].ref
		case a.ref != "":
			return ""
		case !strings.HasPrefix(a.text, "-") || a.text == "-":
			if a.text != "." && !strings.HasPrefix(a.text, "./") || !absentPath(a.text) {
				return ""
			}
		case in(flag, goTestValues...):
			if !given {
				if i++; i == len(args) || args[i].redir {
					return ""
				}
			}
		case !in(flag, goTestSwitches...) || given && !in(value, "true", "false"):
			return ""
		}
	}
	return to
}

// passGrep reads a grep for one test's PASS line. Another grep names no test; one that may look for such a line and
// cannot be read is not ok.
func passGrep(args []absentWord) (test, from string, ok bool) {
	var patterns []string
	var plain []absentWord
	strict, marked := true, false
	for i := 0; i < len(args); i++ {
		switch a := args[i].text; {
		case args[i].ref != "" || a == "-" || !strings.HasPrefix(a, "-"):
			plain = append(plain, args[i])
		case a == "--":
			plain = append(plain, args[i+1:]...)
			i = len(args)
		case a == "-e":
			if i++; i == len(args) {
				return "", "", false
			}
			patterns, marked = append(patterns, args[i].text), true
		case in(a, "--fixed-strings", "--quiet", "--silent"):
		case strings.HasPrefix(a, "--") || strings.Trim(a[1:], "Fqs") != "":
			strict = false
		}
	}
	if !marked {
		if len(plain) == 0 {
			return "", "", false
		}
		patterns, plain = []string{plain[0].text}, plain[1:]
	}
	if m := absentPassRe.FindStringSubmatch(patterns[0]); m != nil && len(patterns) == 1 {
		if !strict || len(plain) != 1 || plain[0].ref == "" {
			return "", "", false
		}
		return m[1], plain[0].ref, true
	}
	return "", "", !slices.ContainsFunc(patterns, func(p string) bool { return strings.Contains(p, "--- PASS") })
}

// absentAtBase is whether a command needs a test that HEAD names and the base does not.
func absentAtBase(root, base, command string) bool {
	named := func(rev, name string) (yes, known bool) {
		err := exec.Command("git", "-C", root, "grep", "-q", "-F", "-e", name, rev, "--", "*.go").Run()
		var exit *exec.ExitError
		return err == nil, err == nil || errors.As(err, &exit) && exit.ExitCode() == 1
	}
	return slices.ContainsFunc(neededPasses(command), func(name string) bool {
		if there, known := named(base, name); there || !known {
			return false
		}
		here, _ := named("HEAD", name)
		return here
	})
}

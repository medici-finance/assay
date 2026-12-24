package board

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Options are the command-line choices a run depends on.
type Options struct {
	Mode                     string // lint, check, write, record, write-and-record
	Budget                   []string
	Changed                  []string
	Scope                    string
	AllowEmptyRoot           bool
	RequireClaims            bool
	RecordBase               string
	ShowAll                  bool // --all: historical notices in full
	JSON                     bool
	StaleIssueDays           int
	Span, Overflow           int
	StandingAge, Flood       int
	Forge                    bool     // --forge: lint may ask the forge too
	Receipts                 bool     // --consumer-receipts with it
	Approvals                bool     // --acceptance-forge: read the approval of a changed table
	Siblings                 []string // --sibling-root: owner/name=path
	SiblingMerge, RoleClaims bool
	Tracking                 struct{ Repo, Brief string } // where a run of another repository must have its brief, if this is one
	MainHealth               MainHealth
	Tally                    *int // with several roots, where each run adds its count in place of a verdict
}

// View is one repository as one run sees it: every file, git object and parse is read once.
type View struct {
	Options
	root        string
	cfg         *Config
	now         time.Time
	files       map[string]fileRead
	dirs        map[string]dirRead
	parsed      map[string]briefParse
	git         *gitReader
	streams     []*Stream // active, by name
	archived    []*Stream
	checked     []*Stream // the streams in scope
	universe    []*Stream // what a brief reference may resolve to
	findings    []Finding
	docs        []string
	memo        map[string]any
	planned     *plannedBoard // nil when no brief waits and no milestone was read
	standingNow *standing
	bindings    map[string]binding
	manifests   map[string]*manifest
	unbuilt     []string // what this run met and this build cannot do
}

type fileRead struct {
	data []byte
	err  error
}

type dirRead struct {
	entries []fs.DirEntry
	err     error
}

func NewView(root string, cfg *Config, opt Options) *View {
	return &View{Options: opt, root: root, cfg: cfg, now: time.Now(), files: map[string]fileRead{}, dirs: map[string]dirRead{},
		parsed: map[string]briefParse{}, memo: map[string]any{}, git: &gitReader{root: root, memo: map[string]gitResult{}}}
}

// unread is a view of the same tree that has read nothing of it yet.
func (v *View) unread() *View { return NewView(v.root, v.cfg, v.Options) }

// Gap is raised where the old program would do something this build does not do yet. It ends the run with exit 99.
type Gap string

func gap(what string) { panic(Gap(what)) }

// report collects one rule's findings.
type report struct{ P, N []string }

func (r *report) prob(format string, a ...any) { r.P = append(r.P, fmt.Sprintf(format, a...)) }
func (r *report) note(format string, a ...any) { r.N = append(r.N, fmt.Sprintf(format, a...)) }

func (r report) sorted() report {
	slices.Sort(r.P)
	slices.Sort(r.N)
	return r
}

// once memoises a derived value for the run.
func once[T any](v *View, key string, compute func() T) T {
	if hit, ok := v.memo[key]; ok {
		return hit.(T)
	}
	val := compute()
	v.memo[key] = val
	return val
}

func (v *View) read(path string) ([]byte, error) {
	hit, ok := v.files[path]
	if !ok {
		hit.data, hit.err = os.ReadFile(path)
		v.files[path] = hit
	}
	return hit.data, hit.err
}

func (v *View) readDir(path string) ([]fs.DirEntry, error) {
	hit, ok := v.dirs[path]
	if !ok {
		hit.entries, hit.err = os.ReadDir(path)
		v.dirs[path] = hit
	}
	return hit.entries, hit.err
}

func (v *View) path(rel string) string { return filepath.Join(v.root, filepath.FromSlash(rel)) }

// rel is path relative to the root, or path itself when it is not under it.
func (v *View) rel(path string) string {
	if r, err := filepath.Rel(v.root, path); err == nil {
		return filepath.ToSlash(r)
	}
	return path
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (v *View) hasNoGitDir() bool {
	_, err := os.Stat(filepath.Join(v.root, ".git"))
	return os.IsNotExist(err)
}

func isoDate(s string) (time.Time, bool) {
	t, err := time.Parse(time.DateOnly, s)
	return t, err == nil
}

func validDate(s string) bool { _, ok := isoDate(s); return ok }

func renderAge(d time.Duration) string {
	switch {
	case d < time.Hour:
		return "<1h"
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// gitReader runs git for the root, each distinct read once, blobs through one cat-file process.
type gitReader struct {
	root    string
	memo    map[string]gitResult
	broken  bool // git gave up on an object that is there but damaged
	batchIn io.WriteCloser
	batch   *bufio.Reader
	cmd     *exec.Cmd
	strict  bool
	commits map[string]*commitNode
	trees   map[string]map[string]treeEntry
	blamed  map[string][]string // commit:path → the writer of each line
}

type gitResult struct {
	out string
	err error
}

// command is a git command on the repository. A strict reader's git heeds no graft, replacement or caller's setting.
func (g *gitReader) command(args ...string) *exec.Cmd {
	if g.strict {
		return historyGit(g.root, args...)
	}
	return exec.Command("git", append([]string{"-C", g.root}, args...)...)
}

// strict is a second reader of the same repository, for answers a record is held to.
func (v *View) strict() *gitReader {
	return once(v, "strict git", func() *gitReader { return &gitReader{root: v.root, memo: map[string]gitResult{}, strict: true} })
}

func (g *gitReader) run(args ...string) (string, error) {
	key := strings.Join(args, "\x00")
	hit, ok := g.memo[key]
	if !ok {
		out, err := g.command(args...).Output()
		hit = gitResult{string(out), err}
		g.memo[key] = hit
	}
	return hit.out, hit.err
}

func (g *gitReader) line(args ...string) string {
	out, err := g.run(args...)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

var errNoObject = errors.New("git: no such object")

// object reads one object by name; a name cat-file cannot take on a line goes through git show's error path.
func (g *gitReader) object(name string) (kind string, data []byte, err error) {
	if strings.ContainsAny(name, "\n") {
		return "", nil, errNoObject
	}
	if g.cmd == nil {
		g.cmd = g.command("cat-file", "--batch")
		in, err1 := g.cmd.StdinPipe()
		out, err2 := g.cmd.StdoutPipe()
		if err := errors.Join(err1, err2, g.cmd.Start()); err != nil {
			g.cmd = nil
			return "", nil, err
		}
		g.batchIn, g.batch = in, bufio.NewReaderSize(out, 1<<16)
	}
	if _, err := io.WriteString(g.batchIn, name+"\n"); err != nil {
		return "", nil, g.stopped(err)
	}
	head, err := g.batch.ReadString('\n')
	if err != nil {
		return "", nil, g.stopped(err)
	}
	f := strings.Fields(strings.TrimPrefix(head, name))
	if len(f) != 3 && len(f) != 2 || f[len(f)-1] == "missing" || f[len(f)-1] == "ambiguous" {
		return "", nil, errNoObject
	}
	size, err := strconv.Atoi(f[len(f)-1])
	if err != nil {
		return "", nil, errNoObject
	}
	data = make([]byte, size+1)
	if _, err := io.ReadFull(g.batch, data); err != nil {
		return "", nil, g.stopped(err)
	}
	return f[len(f)-2], data[:size], nil
}

// stopped notes that git ended in the middle of an answer; the next read starts it again.
func (g *gitReader) stopped(err error) error {
	g.close()
	g.cmd, g.broken = nil, true
	return err
}

// damaged runs a read and says whether git gave up in it.
func (g *gitReader) damaged(read func()) bool {
	before := g.broken
	g.broken = false
	read()
	hit := g.broken
	g.broken = g.broken || before
	return hit
}

// show is `git show rev:path` for a file.
func (g *gitReader) show(rev, path string) ([]byte, error) {
	key := "show\x00" + rev + ":" + path
	hit, ok := g.memo[key]
	if !ok {
		kind, data, err := g.object(rev + ":" + path)
		if err == nil && kind != "blob" {
			err = errNoObject
		}
		hit = gitResult{string(data), err}
		g.memo[key] = hit
	}
	return []byte(hit.out), hit.err
}

// commitNode is one commit as the history walk needs it.
type commitNode struct {
	id, tree string
	parents  []string
	email    string // the author's
	unix     int64
}

func (g *gitReader) commit(id string) *commitNode {
	if g.commits == nil {
		g.commits, g.trees = map[string]*commitNode{}, map[string]map[string]treeEntry{}
	}
	c, ok := g.commits[id]
	if ok {
		return c
	}
	if kind, data, err := g.object(id); err == nil && kind == "commit" {
		c = &commitNode{id: id}
		head, _, _ := strings.Cut(string(data), "\n\n")
		for line := range strings.SplitSeq(head, "\n") {
			key, val, _ := strings.Cut(line, " ")
			switch key {
			case "tree":
				c.tree = val
			case "parent":
				if c.email == "" {
					c.parents = append(c.parents, val)
				}
			case "author":
				_, at, _ := strings.Cut(val, "<")
				c.email, _, _ = strings.Cut(at, ">")
			case "committer":
				if f := strings.Fields(val); len(f) > 1 {
					c.unix, _ = strconv.ParseInt(f[len(f)-2], 10, 64)
				}
			}
		}
	}
	g.commits[id] = c
	return c
}

type treeEntry struct {
	id, mode string
	dir      bool
}

// entries are the names in a tree, none when it cannot be read.
func (g *gitReader) entries(tree string) map[string]treeEntry {
	entries, ok := g.trees[tree]
	if ok {
		return entries
	}
	entries = map[string]treeEntry{}
	if kind, data, err := g.object(tree); err == nil && kind == "tree" {
		for size := len(tree) / 2; len(data) > 0; {
			nul := bytes.IndexByte(data, 0)
			mode, name, _ := strings.Cut(string(data[:nul]), " ")
			entries[name] = treeEntry{hex.EncodeToString(data[nul+1 : nul+1+size]), mode, mode == "40000"}
			data = data[nul+1+size:]
		}
	}
	g.trees[tree] = entries
	return entries
}

// at is the object id of a slash path in a commit, or "".
func (g *gitReader) at(c *commitNode, rel string) string {
	id := c.tree
	for name := range strings.SplitSeq(rel, "/") {
		if id = g.entries(id)[name].id; id == "" {
			return ""
		}
	}
	return id
}

// lastCommit is the newest commit that changed a path, as git log -1 finds it: at a merge it follows a parent that has
// the path unchanged.
func (g *gitReader) lastCommit(rel string) *commitNode {
	c := g.commit(g.line("rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
walk:
	for c != nil {
		here := g.at(c, rel)
		known := false
		for _, id := range c.parents {
			if p := g.commit(id); p != nil {
				if known = true; g.at(p, rel) == here {
					c = p
					continue walk
				}
			}
		}
		if !known && here == "" {
			return nil
		}
		return c
	}
	return nil
}

func (g *gitReader) close() {
	if g.cmd != nil {
		g.batchIn.Close()
		g.cmd.Wait()
	}
}

var objectIDRe = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

const remoteMain = "refs/remotes/origin/main"

// refCommit is the commit a fully named ref holds, or "".
func (g *gitReader) refCommit(ref string) string {
	if !strings.HasPrefix(ref, "refs/") {
		return ""
	}
	oid := g.line("show-ref", "--verify", "--hash", "--", ref)
	if !objectIDRe.MatchString(oid) {
		return ""
	}
	if oid = g.line("rev-parse", "--verify", "--quiet", "--end-of-options", oid+"^{commit}"); !objectIDRe.MatchString(oid) {
		return ""
	}
	return oid
}

// mergeBase is the one merge base of HEAD and a fully named ref, or "".
func (g *gitReader) mergeBase(ref string) string {
	oid := g.refCommit(ref)
	if oid == "" {
		return ""
	}
	if mb := g.line("merge-base", "--end-of-options", oid, "HEAD"); objectIDRe.MatchString(mb) {
		return mb
	}
	return ""
}

func (g *gitReader) complete() bool { return g.line("rev-parse", "--is-shallow-repository") == "false" }

// mainCommit is one commit on main's first-parent line.
type mainCommit struct {
	unix        int64
	hash, short string
	message     string
	parents     []string
	issues      map[string]bool // #N mentioned by it or by any commit it brought in
	paths       []string        // changed against its first parent
}

func (c *mainCommit) when() time.Time { return time.Unix(c.unix, 0).UTC() }

var (
	issueMentionRe = regexp.MustCompile(`#(\d+)\b`)
	mainRefs       = []string{remoteMain, "refs/heads/main"}
)

// mainLine is main newest first, with what each commit brought in; nil when no main resolves.
func (v *View) mainLine() []*mainCommit {
	return once(v, "mainLine", func() []*mainCommit {
		ref := ""
		for _, r := range mainRefs {
			if v.git.line("rev-parse", "--verify", "--quiet", r+"^{commit}") != "" {
				ref = r
				break
			}
		}
		if ref == "" {
			return nil
		}
		out, err := v.git.run("log", ref, "--format=%ct%x00%h%x00%B%x00%P%x00%H%x00%x1e")
		if err != nil {
			return nil
		}
		all := map[string]*mainCommit{}
		var tip *mainCommit
		for rec := range strings.SplitSeq(out, "\x1e") {
			f := strings.Split(strings.TrimSpace(rec), "\x00")
			if len(f) < 5 {
				continue
			}
			unix, err := strconv.ParseInt(f[0], 10, 64)
			if err != nil {
				return nil
			}
			c := &mainCommit{unix: unix, short: f[1], message: f[2], parents: strings.Fields(f[3]), hash: f[4]}
			all[c.hash] = c
			if tip == nil {
				tip = c
			}
		}
		var line []*mainCommit
		for c := tip; c != nil; {
			line = append(line, c)
			if len(c.parents) == 0 {
				break
			}
			c = all[c.parents[0]]
		}
		seen := map[string]bool{}
		for _, c := range slices.Backward(line) {
			c.issues = map[string]bool{}
			for todo := []string{c.hash}; len(todo) > 0; {
				h := todo[len(todo)-1]
				todo = todo[:len(todo)-1]
				if in := all[h]; in != nil && !seen[h] {
					seen[h] = true
					todo = append(todo, in.parents...)
					for _, m := range issueMentionRe.FindAllStringSubmatch(in.message, -1) {
						c.issues[m[1]] = true
					}
				}
			}
		}
		v.attachPaths(ref, line)
		return line
	})
}

func (v *View) attachPaths(ref string, line []*mainCommit) {
	out, err := v.git.run("-c", "core.quotePath=false", "log", "--first-parent", "--diff-merges=first-parent", "--no-renames",
		"-z", "--name-only", "--format=%x01%H", ref)
	if err != nil {
		return
	}
	byHash := map[string]*mainCommit{}
	for _, c := range line {
		byHash[c.hash] = c
	}
	var cur *mainCommit
	for f := range strings.SplitSeq(out, "\x00") {
		f = strings.TrimPrefix(f, "\n")
		if h, ok := strings.CutPrefix(f, "\x01"); ok {
			h, first, _ := strings.Cut(h, "\n")
			if cur = byHash[h]; first == "" {
				continue
			}
			f = first
		}
		if cur != nil && f != "" {
			cur.paths = append(cur.paths, f)
		}
	}
}

// plainPathspec is one git reads as a file, a directory or a pattern of * and ? under the root.
func plainPathspec(p string) bool {
	return p != "" && p != "." && !strings.ContainsAny(p, `[\`) && p[0] != ':' && p[0] != '/' && filepath.IsLocal(p) &&
		filepath.ToSlash(filepath.Clean(p)) == strings.TrimSuffix(p, "/")
}

// inPathspec is git's reading of such a spec: a wildcard crosses slashes.
func inPathspec(spec, path string) bool {
	if dir := strings.TrimSuffix(spec, "/"); path == spec || spec == "." || len(path) > len(dir) && path[len(dir)] == '/' && path[:len(dir)] == dir {
		return true
	}
	star, resume, i, j := -1, 0, 0, 0
	for j < len(path) {
		switch {
		case i < len(spec) && spec[i] == '*':
			star, resume = i, j
			i++
		case i < len(spec) && (spec[i] == '?' || spec[i] == path[j]):
			i, j = i+1, j+1
		case star >= 0:
			resume++
			i, j = star+1, resume
		default:
			return false
		}
	}
	return strings.Trim(spec[i:], "*") == ""
}

func (c *mainCommit) touches(specs []string) bool {
	return slices.ContainsFunc(c.paths, func(p string) bool {
		return slices.ContainsFunc(specs, func(s string) bool { return inPathspec(s, p) })
	})
}

// mainCommitsTouching is `git log --first-parent main -- specs`, newest first.
func (v *View) mainCommitsTouching(specs []string) (out []*mainCommit, ok bool) {
	line := v.mainLine()
	if line == nil {
		return nil, false
	}
	if slices.Contains(specs, "/") { // outside any repository, which git refuses
		return nil, false
	}
	if !slices.ContainsFunc(specs, func(s string) bool { return s != "." && !plainPathspec(s) }) {
		for _, c := range line {
			if c.touches(specs) {
				out = append(out, c)
			}
		}
		return out, true
	}
	ref := mainRefs[0]
	if v.git.line("rev-parse", "--verify", "--quiet", ref+"^{commit}") == "" {
		ref = mainRefs[1]
	}
	hashes, err := v.git.run(append([]string{"log", "--first-parent", ref, "--format=%H", "--"}, specs...)...)
	if err != nil {
		return nil, false
	}
	hit := map[string]bool{}
	for h := range strings.FieldsSeq(hashes) {
		hit[h] = true
	}
	for _, c := range line {
		if hit[c.hash] {
			out = append(out, c)
		}
	}
	return out, true
}

// mayHold spares a case-blind search of a text, given in lower case, that holds none of the words the search needs.
// The long s folds to s only in the search, so a text with one is always searched.
func mayHold(lowered string, words ...string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(lowered, w) }) || strings.Contains(lowered, "ſ")
}

func normalizeLF(b []byte) string { return string(bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))) }

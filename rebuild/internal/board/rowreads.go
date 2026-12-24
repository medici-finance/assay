package board

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// While a row runs on Linux, every path it touches is noted. When all of them are files of the tree, tools of the system or
// things the row made itself, the witness can say what it rests on; anything else and it says why it cannot.

const (
	recordStore    = "assay-read-sets" // in the git directory, until the set is committed beside the brief
	recordAge      = 30 * 24 * time.Hour
	recordLimit    = 256
	recordUnsaved  = "the read-set file could not be written"
	tracerRefused  = "the host refused the read-set tracer"
	briefElsewhere = "the brief is outside the checkout being verified"
)

func noRecorderHere() string {
	if runtime.GOOS != "linux" {
		return "recorder is Linux-only (" + runtime.GOOS + ")"
	}
	return noRecorder
}

func readsCell(why string) string { return "(reads could-not-check: " + cellReason(why) + ")" }

// access is one path a row touched, its links followed.
type access struct {
	kind   string // seenRead, seenStat, seenList or runs
	path   string
	links  []string
	absent bool
	exe    string // who touched it
}

const runs = "exec"

type goCall struct {
	dir  string
	args []string
	env  map[string]string
}

// accessLog is what a row did, in order.
type accessLog struct {
	touched []access
	created map[string]bool
	goCalls []goCall
	gitDirs []string
	pids    map[int]bool
	denied  string // the first thing it did that cannot be followed
}

// recordScope is the tree a row runs in, and what outside it a row may use without the witness resting on it.
type recordScope struct {
	top, commit, brief      string
	gitDirs                 []string
	goroot, modules, builds string
	telemetry, goos, goarch string
	temp, home              string
	start                   time.Time
	files, dirs, tools      map[string]bool // tools are the names of programs the tree itself holds
	children                map[string]map[string]string
}

// readRecorder notes what one row reads.
type readRecorder struct {
	*recordScope
	unfit   string
	row     string
	command string
	hide    *strings.Replacer
}

func newReadRecorder(root, brief string, env []string) *readRecorder {
	top, err := filepath.EvalSymlinks(toplevelIn(root))
	commit := commitAt(root, "HEAD")
	if runtime.GOOS != "linux" || err != nil || commit == "" {
		return nil
	}
	s := &recordScope{top: top, commit: commit, start: time.Now(), temp: "/tmp",
		files: map[string]bool{}, dirs: map[string]bool{}, tools: map[string]bool{}, children: map[string]map[string]string{}}
	for _, which := range []string{"--absolute-git-dir", "--git-common-dir"} {
		dir, err := tellGit(root, "rev-parse", which)
		if err != nil {
			return nil
		}
		if dir = strings.TrimSpace(dir); !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		s.gitDirs = append(s.gitDirs, dir)
	}
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "HOME="); ok {
			s.home = realPath(v)
		}
		if v, ok := strings.CutPrefix(kv, "TMPDIR="); ok && filepath.IsAbs(v) {
			s.temp = filepath.Clean(v)
		}
	}
	s.temp = realPath(s.temp)
	s.askGo(env)
	if err := s.list(); err != nil {
		return nil
	}
	abs, err := filepath.Abs(brief)
	if err != nil {
		return nil
	}
	rel, ok := s.inTree(realPath(abs))
	switch {
	case !ok:
		return &readRecorder{unfit: briefElsewhere}
	case rel == ".":
		return nil
	}
	s.brief = filepath.ToSlash(rel)
	return &readRecorder{recordScope: s}
}

func (s *recordScope) askGo(env []string) {
	ask := exec.Command("go", "env", "GOROOT", "GOMODCACHE", "GOCACHE", "GOOS", "GOARCH", "GOTELEMETRYDIR")
	ask.Env = env
	out, err := ask.Output()
	said := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(said) == 5 {
		said = append(said, "")
	}
	if err != nil || len(said) != 6 {
		return
	}
	for i := range said {
		said[i] = strings.TrimSpace(said[i])
	}
	for i, to := range []*string{&s.goroot, &s.modules, &s.builds} {
		if real, err := filepath.EvalSymlinks(said[i]); err == nil {
			*to = real
		}
	}
	if s.goos, s.goarch = said[3], said[4]; said[5] != "" {
		s.telemetry = realPath(said[5])
	}
}

// list reads the tree of the commit.
func (s *recordScope) list() error {
	out, err := tellGit(s.top, "ls-tree", "-r", "-z", "--full-tree", s.commit)
	if err != nil {
		return err
	}
	mains := map[string]bool{}
	for entry := range strings.SplitSeq(out, "\x00") {
		meta, name, ok := strings.Cut(entry, "\t")
		if !ok {
			continue
		}
		mode, _, _ := strings.Cut(meta, " ")
		s.files[name] = true
		kind := fileKind(mode)
		for p := name; p != "."; p = path.Dir(p) {
			dir := path.Dir(p)
			if dir != "." {
				s.dirs[dir] = true
			}
			if s.children[dir] == nil {
				s.children[dir] = map[string]string{}
			}
			s.children[dir][path.Base(p)] = kind
			kind = "dir"
		}
		if mode == "100755" {
			s.tools[path.Base(name)] = true
		}
		at := filepath.Join(s.top, filepath.FromSlash(path.Dir(name)))
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && !mains[at] &&
			mainPackage(filepath.Join(at, path.Base(name))) {
			mains[at], s.tools[filepath.Base(at)] = true, true
		}
	}
	return nil
}

func mainPackage(file string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	var head strings.Builder
	lines := bufio.NewScanner(f)
	for n := 0; n < 200 && lines.Scan(); n++ {
		head.WriteString(lines.Text() + "\n")
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file, head.String(), parser.PackageClauseOnly)
	return err == nil && parsed.Name.Name == "main"
}

func (r *readRecorder) of(row VerifyRow) *readRecorder {
	if r == nil {
		return nil
	}
	c := *r
	c.row, c.command = row.ID, row.Command
	return &c
}

func (r *readRecorder) hiding(values *strings.Replacer) *readRecorder {
	if r == nil || values == nil {
		return r
	}
	c := *r
	c.hide = values
	return &c
}

// trace runs a row's command and notes what it reads. Where that cannot be done, traced is false and nothing ran.
func (r *readRecorder) trace(ctx context.Context, cmd *exec.Cmd, wrapped bool) (out []byte, err error, reads string, traced bool) {
	if r.unfit != "" {
		return nil, nil, readsCell(r.unfit), false
	}
	if !canTrace {
		return nil, nil, readsCell("the read-set tracer does not support this architecture"), false
	}
	if cmd.Path == "" || cmd.Err != nil {
		return nil, nil, readsCell(tracerRefused), false
	}
	before := 0
	if wrapped {
		before = 2 // unshare and this program's helper run ahead of the row's shell
	}
	goTool := ""
	if r.goroot != "" {
		goTool = filepath.Join(r.goroot, "bin", "go")
	}
	out, exit, log, err := traceCommand(ctx, cmd, before, goTool)
	if err != nil {
		return nil, nil, readsCell(tracerRefused), false
	}
	if exit != 0 {
		err = tracedExit(exit)
	}
	return out, err, r.finish(log), true
}

// finish writes the set of a run down and names it, or says why there is none.
func (r *readRecorder) finish(log accessLog) string {
	if r.hide != nil {
		for i, g := range log.goCalls {
			args, env := slices.Clone(g.args), map[string]string{}
			for j := range args {
				args[j] = r.hide.Replace(args[j])
			}
			for name, value := range g.env {
				env[name] = r.hide.Replace(value)
			}
			log.goCalls[i].args, log.goCalls[i].env = args, env
		}
	}
	entries, why := r.entries(log)
	if why == "" && r.tells(entries) {
		why = "the row's read set would record a value its service tag declares"
	}
	if why != "" {
		if r.hide != nil {
			why = r.hide.Replace(why)
		}
		return readsCell(why)
	}
	text := setHeader{r.commit, "sha256:" + hexSum(oneSpaced(r.command)), r.brief, r.row}.format(entries)
	if err := keepRecord(filepath.Join(r.gitDirs[0], recordStore), text); err != nil {
		return readsCell(recordUnsaved)
	}
	return "(reads sha256:" + hexSum(text) + ")"
}

// tells is whether an entry carries a value that must stay hidden, in any of its parts.
func (r *readRecorder) tells(entries []string) bool {
	return r.hide != nil && slices.ContainsFunc(entries, func(e string) bool {
		parts := []string{e}
		kind, rest, _ := strings.Cut(e, " ")
		if l, bare, ok := readListing(rest); kind == seenList && ok && !bare {
			parts = append(parts, l.Dir)
			for name := range l.Children {
				parts = append(parts, name)
			}
		}
		if g, ok := readGoRun(rest); kind == seenGoRun && ok {
			parts = append(append(parts, g.Dir, g.GOFLAGS, g.GOWORK, g.GOOS, g.GOARCH, g.CGO), g.Args...)
		}
		return slices.ContainsFunc(parts, func(p string) bool { return r.hide.Replace(p) != p })
	})
}

func below(dir, p string) bool {
	return dir != "" && (p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/"))
}

func (s *recordScope) inTree(p string) (rel string, ok bool) {
	if p == s.top {
		return ".", true
	}
	return strings.TrimPrefix(p, strings.TrimSuffix(s.top, "/")+"/"), below(s.top, p)
}

// entries turns a log into the lines of a read set, or says why the run rests on something it cannot name.
func (s *recordScope) entries(log accessLog) (entries []string, why string) {
	if log.denied != "" {
		return nil, log.denied
	}
	gitDirs := slices.Concat([]string{filepath.Join(s.top, ".git")}, s.gitDirs, log.gitDirs)
	seen := map[string]bool{}
	for _, a := range log.touched {
		all := make([]access, 0, len(a.links)+1)
		for _, link := range a.links {
			all = append(all, access{kind: seenStat, path: link, exe: a.exe})
		}
		for _, a := range append(all, a) {
			entry, why := s.entry(a, gitDirs, log)
			if why != "" {
				return nil, why
			}
			if entry != "" && !seen[entry] {
				seen[entry] = true
				entries = append(entries, entry)
			}
		}
	}
	if len(entries) == 0 || slices.Equal(entries, []string{seenHistory}) {
		why = "the row recorded no in-tree input"
	}
	for _, g := range log.goCalls {
		rel, ok := s.inTree(g.dir)
		if !ok {
			return nil, "the go tool ran outside the tree"
		}
		entries = append(entries, jsonEntry(seenGoRun, goRun{Dir: rel, Args: g.args, GOFLAGS: g.env["GOFLAGS"], GOWORK: g.env["GOWORK"],
			GOOS: g.env["GOOS"], GOARCH: g.env["GOARCH"], CGO: g.env["CGO_ENABLED"]}))
	}
	return entries, why
}

// entry is what one access adds to the set, if anything.
func (s *recordScope) entry(a access, gitDirs []string, log accessLog) (entry, why string) {
	if slices.ContainsFunc(gitDirs, func(dir string) bool { return below(dir, a.path) }) {
		return seenHistory, ""
	}
	for p := a.path; ; p = filepath.Dir(p) {
		if log.created[p] {
			return "", ""
		}
		if p == filepath.Dir(p) {
			break
		}
	}
	if rel, ok := s.inTree(a.path); ok {
		dir := rel == "." || s.dirs[rel]
		switch {
		case a.absent:
			return seenAbsent + " " + rel, ""
		case !dir && !s.files[rel]:
			return "", "the row read an in-tree path untracked at the witness commit (" + rel + ")"
		case dir && a.kind == seenList:
			return jsonEntry(seenList, listing{rel, s.children[rel]}), ""
		case dir:
			return seenDir + " " + rel, ""
		case in(a.kind, seenRead, runs):
			return seenRead + " " + rel, ""
		}
		return seenStat + " " + rel, ""
	}
	if a.absent || a.kind == seenStat || a.kind == seenRead && a.path == s.temp && s.isGoTool(a.exe) {
		return "", ""
	}
	if name := filepath.Base(a.path); a.kind == runs && (s.tools[name] || !systemProgramRe.MatchString(a.path) && !s.isGoTool(a.path)) {
		return "", "the row executed an out-of-tree binary it did not build (" + name + ")"
	}
	if !s.ambient(a.path, a.exe, log.pids) {
		return "", "the row read an out-of-tree file outside the environment set"
	}
	return "", ""
}

var (
	systemProgramRe = regexp.MustCompile(`^/(?:usr/)?s?bin(?:/|$)|^/usr/lib[^/]*(?:/|$)`)
	systemPathRe    = regexp.MustCompile(`^/(?:(?:usr|bin|sbin|etc|dev|sys)(?:/|$)|lib)`)
	procPathRe      = regexp.MustCompile(`^/proc/([^/]+)`)
	localPathRe     = regexp.MustCompile(`^/usr/local(?:/|$)`)
)

func (s *recordScope) isGoTool(exe string) bool {
	if s.goroot == "" || exe == "" {
		return false
	}
	return in(exe, filepath.Join(s.goroot, "bin", "go"), filepath.Join(s.goroot, "bin", "gofmt")) ||
		filepath.Dir(exe) == filepath.Join(s.goroot, "pkg", "tool", s.goos+"_"+s.goarch)
}

// ambient is whether a path belongs to the machine, and not to what the row is about.
func (s *recordScope) ambient(p, exe string, pids map[int]bool) bool {
	unchanged := func() bool {
		info, err := os.Lstat(p)
		return err == nil && !info.ModTime().After(s.start)
	}
	if systemPathRe.MatchString(p) && !localPathRe.MatchString(p) {
		return true
	}
	if m := procPathRe.FindStringSubmatch(p); m != nil {
		pid, err := strconv.Atoi(m[1])
		if first := m[1][0]; first < '0' || first > '9' || err == nil && strconv.Itoa(pid) == m[1] && pids[pid] {
			return true
		}
	}
	if below(s.goroot, p) {
		return unchanged()
	}
	if below(s.modules, p) || below(s.builds, p) || below(s.telemetry, p) {
		return s.isGoTool(exe)
	}
	return s.home != "" && slices.ContainsFunc([]string{".gitconfig", ".config/git", ".config/go"}, func(c string) bool {
		return below(filepath.Join(s.home, c), p) && unchanged()
	})
}

// keepRecord writes a set into dir under its digest, and clears out the old ones.
func keepRecord(dir, text string) error {
	name := hexSum(text)
	if err := os.Mkdir(dir, 0o755); err != nil && !os.IsExist(err) {
		return err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("read-set state directory %s is not a directory (%v)", dir, err)
	}
	if info, err := os.Lstat(filepath.Join(dir, name)); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("read-set file %s is not a regular file", name)
	}
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "."+name+"."+hex.EncodeToString(suffix[:])+".tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Rename(tmp, filepath.Join(dir, name))
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	clearRecords(dir, name)
	return nil
}

func clearRecords(dir, keep string) {
	entries, _ := os.ReadDir(dir)
	var sets []os.FileInfo
	for _, e := range entries {
		set := hexDigestRe.MatchString(e.Name())
		if e.Name() == keep || !e.Type().IsRegular() || !set && !(strings.HasPrefix(e.Name(), ".") && strings.HasSuffix(e.Name(), ".tmp")) {
			continue
		}
		if info, err := e.Info(); err != nil {
			continue
		} else if time.Since(info.ModTime()) >= recordAge {
			os.Remove(filepath.Join(dir, e.Name()))
		} else if set {
			sets = append(sets, info)
		}
	}
	slices.SortFunc(sets, func(a, b os.FileInfo) int { return b.ModTime().Compare(a.ModTime()) })
	for _, old := range sets[min(len(sets), recordLimit-1):] {
		os.Remove(filepath.Join(dir, old.Name()))
	}
}

package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A run may record every path its command opened. Such a witness speaks for those paths alone, so a change elsewhere
// does not undo it. The set stands in reads/<digest> beside the brief, and the row names the digest.

const (
	seenRead    = "read" // opened, mapped or executed
	seenStat    = "stat"
	seenList    = "list"   // a directory's children, as JSON
	seenAbsent  = "absent" // looked up and not there
	seenDir     = "dir"
	seenHistory = "history" // the repository's own history was read
	seenGoRun   = "go-run"  // one run of the go tool, as JSON

	readSetDir  = "reads"
	noRecorder  = "no read-set recorder in this build"
	outOfBounds = "the witness's recorded read set or its introduction could not be observed within the reader's bounds"
	notLanded   = "the witness's tree never landed: no commit on the item's history since the merge base has a tree identical to it outside docs/streams/** and STATUS.md (a branch squash-merged after its base moved, or never merged), so the check did not run against code %s carries"

	maxReadSet      = 16 << 20
	maxBriefVersion = 4 << 20
	maxBriefHistory = 64 << 20
	maxObserved     = 256 << 20
	maxObserveTime  = 2 * time.Minute
	maxGoBuilds     = 16
)

var commandSumRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// goRun is one run of the go tool, as much of it as decides what it compiles.
type goRun struct {
	Dir     string   `json:"dir"`
	Args    []string `json:"args"`
	GOFLAGS string   `json:"goflags,omitempty"`
	GOWORK  string   `json:"gowork,omitempty"`
	GOOS    string   `json:"goos,omitempty"`
	GOARCH  string   `json:"goarch,omitempty"`
	CGO     string   `json:"cgo_enabled,omitempty"`
}

type listing struct {
	Dir      string            `json:"dir"`
	Children map[string]string `json:"children"`
}

func jsonEntry(kind string, val any) string {
	text, _ := json.Marshal(val)
	return kind + " " + string(text)
}

// strictFields decodes an object with none but the known fields into val.
func strictFields(text string, val any, known ...string) (obj map[string]any, ok bool) {
	parsed, err := readStrictJSON(text)
	if obj, ok = parsed.(map[string]any); err != nil || !ok {
		return nil, false
	}
	for name := range obj {
		if !slices.Contains(known, name) {
			return nil, false
		}
	}
	return obj, json.Unmarshal([]byte(text), val) == nil
}

func readGoRun(text string) (g goRun, ok bool) {
	obj, ok := strictFields(text, &g, "dir", "args", "goflags", "gowork", "goos", "goarch", "cgo_enabled")
	if args, listed := obj["args"].([]any); listed {
		ok = ok && !slices.Contains(args, nil)
	}
	return g, ok
}

// verb is the subcommand, past a -C.
func (g goRun) verb() string {
	i := 1
	if len(g.Args) > 1 {
		switch name, _, joined := strings.Cut(g.Args[1], "="); {
		case in(name, "-C", "--C") && joined:
			i = 2
		case in(name, "-C", "--C"):
			i = 3
		}
	}
	if i >= len(g.Args) {
		return ""
	}
	return g.Args[i]
}

func (g goRun) builds() bool { return in(g.verb(), "build", "test", "vet", "run", "install", "list") }

func fileKind(mode string) string {
	switch mode {
	case "100755":
		return "exec"
	case linkFile:
		return "symlink"
	case moduleFile:
		return "submodule"
	case "040000", "40000":
		return "dir"
	}
	return "file"
}

// readListing reads a list entry; bare is one of the old kind, which names only the directory.
func readListing(text string) (l listing, bare, ok bool) {
	if !strings.HasPrefix(text, "{") {
		return listing{Dir: text}, true, readPath(text)
	}
	obj, ok := strictFields(text, &l, "dir", "children")
	if _, named := obj["dir"].(string); !ok || !named || l.Children == nil || !readPath(l.Dir) {
		return l, false, false
	}
	for name, kind := range l.Children {
		if !in(kind, "file", "exec", "symlink", "submodule", "dir") || in(name, "", ".", "..") || strings.Contains(name, "/") {
			return l, false, false
		}
	}
	return l, false, true
}

func readPath(p string) bool {
	return p == "." || p != "" && !strings.HasPrefix(p, "/") && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../")
}

// setHeader ties a read set to the one row and commit it was made for.
type setHeader struct{ Commit, Command, Brief, Row string }

func (h setHeader) format(entries []string) string {
	lines := []string{"witness-commit " + h.Commit, "command " + h.Command, "brief " + h.Brief, "row " + h.Row}
	entries = slices.DeleteFunc(slices.Sorted(slices.Values(entries)), func(e string) bool { return e == "" })
	return strings.Join(append(lines, slices.Compact(entries)...), "\n") + "\n"
}

func readSetHeader(text string) (h setHeader, entries []string, ok bool) {
	body, ended := strings.CutSuffix(text, "\n")
	lines := strings.Split(body, "\n")
	if !ended || len(lines) < 4 {
		return h, nil, false
	}
	for i, field := range []*string{&h.Commit, &h.Command, &h.Brief, &h.Row} {
		if *field, ok = strings.CutPrefix(lines[i], []string{"witness-commit ", "command ", "brief ", "row "}[i]); !ok || *field == "" {
			return h, nil, false
		}
	}
	entries = lines[4:]
	return h, entries, len(h.Commit) == 40 && objectIDRe.MatchString(h.Commit) && commandSumRe.MatchString(h.Command) && !slices.ContainsFunc(entries, badEntry)
}

func badEntry(e string) bool {
	kind, rest, _ := strings.Cut(e, " ")
	ok := false
	switch kind {
	case seenHistory:
		ok = rest == ""
	case seenGoRun:
		_, ok = readGoRun(rest)
	case seenList:
		_, _, ok = readListing(rest)
	case seenRead, seenStat, seenAbsent, seenDir:
		ok = readPath(rest)
	}
	return !ok
}

// tracedSet is a recorded set, less the board's own files.
type tracedSet struct {
	files, absent, dirs map[string]bool
	all                 map[string]bool // every file, the board's own too
	lists               map[string]map[string]string
	history, usesGo     bool
	goRuns              []goRun
	paths, exempt       int
}

func (s *tracedSet) String() string {
	return fmt.Sprintf("its recorded read set: %d in-tree entries, %d recorded reads exempt as the board's bookkeeping", s.paths, s.exempt)
}

// plainReason makes a text safe inside a table cell and one pair of brackets.
func plainReason(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r >= 0x7f && r < 0xa0 || in(string(r), "\u061c", "\u200e", "\u200f", "\u2028", "\u2029") ||
			r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return ' '
		}
		return r
	}, s)
	return cellReason(s)
}

func cellReason(s string) string {
	var b strings.Builder
	open := false
	for _, r := range strings.NewReplacer("|", "/", "\n", " ", "\r", " ", "`", "'").Replace(s) {
		switch {
		case r == '(' && open:
			r = '['
		case r == '(':
			open = true
		case r == ')' && !open:
			r = ']'
		case r == ')':
			open = false
		}
		b.WriteRune(r)
	}
	if open {
		b.WriteRune(')')
	}
	return strings.TrimSpace(b.String())
}

func unobserved(why string) string { return outOfBounds + " (" + plainReason(why) + ")" }

// readSets is what one evaluation has read of recorded sets, against its bounds.
type readSets struct {
	until    time.Time
	observed int64
	files    map[string]setFile
	went     goFloors
}

type setFile struct {
	text  string
	found bool
	why   string
}

func (v *View) readSets() *readSets {
	return once(v, "read sets", func() *readSets {
		return &readSets{until: time.Now().Add(maxObserveTime), files: map[string]setFile{}, went: goFloors{git: v.strict(), done: map[string]goFloor{}, held: map[string]int64{}}}
	})
}

func (s *readSets) overdue() string {
	if time.Now().After(s.until) {
		return fmt.Sprintf("the evaluation's read-set work already used its time limit of %s", maxObserveTime)
	}
	return ""
}

func (s *readSets) charge(n int64) string {
	if n > maxObserved-s.observed {
		return fmt.Sprintf("the evaluation's read-set observations already hold the cap of %d bytes", maxObserved)
	}
	s.observed += n
	return ""
}

func (s *readSets) read(file string) setFile {
	if hit, ok := s.files[file]; ok {
		return hit
	}
	f := setFile{}
	info, err := os.Lstat(file)
	switch {
	case err != nil:
	case !info.Mode().IsRegular():
		f.why = "the read-set file is not a regular file"
	case info.Size() > maxReadSet:
		f.why = fmt.Sprintf("the read-set file holds %d bytes, over the cap of %d", info.Size(), maxReadSet)
	default:
		if f.why = s.charge(info.Size()); f.why == "" {
			raw, err := os.ReadFile(file)
			f.text, f.found = string(raw), err == nil
		}
	}
	s.files[file] = f
	return f
}

// runKey is what makes two spellings of a witness row the same run.
func runKey(id string, w *witness) string {
	return strings.Join([]string{strings.TrimSpace(id), w.command, strings.TrimSpace(w.cells[4]), oneSpaced(withoutToken(w.cells[5]))}, "\x00")
}

func withoutToken(runner string) string {
	return strings.TrimSpace(readsTokenRe.ReplaceAllString(runner, ""))
}

// setDigest is the read set a Runner cell names, or "".
func setDigest(runner string) string {
	if m := readsTokenRe.FindStringSubmatch(runner); m != nil {
		return m[2]
	}
	return ""
}

// introduced is the one commit that first held a row, with the Runner cell it had; empty when none or several did.
func (v *View) introduced(rel, key string) (commit, runner, why string) {
	type version struct {
		text map[string]string
		why  string
	}
	s, g := v.readSets(), v.strict()
	if alteredGit() != "" {
		return "", "", ""
	}
	head := g.commit(g.line("rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
	if head == nil {
		return "", "", ""
	}
	type touch struct {
		commit, blob string
		before       []string
	}
	touches := once(v, "versions of "+rel, func() (found []touch) {
		g.ancestry(head, func(c *commitNode, parents []*commitNode) []*commitNode {
			if s.overdue() != "" {
				return nil
			}
			blob, before := g.at(c, rel), []string(nil)
			for _, p := range parents {
				before = append(before, g.at(p, rel))
			}
			if blob != "" && !slices.Contains(before, blob) {
				found = append(found, touch{c.id, blob, before})
			}
			return parents
		})
		return found
	})
	if why = s.overdue(); why != "" {
		return "", "", why
	}
	total := int64(0)
	held := once(v, "rows of "+rel, func() version {
		out := version{text: map[string]string{}}
		for _, t := range touches {
			for _, blob := range append(t.before, t.blob) {
				if _, seen := out.text[blob]; seen || blob == "" {
					continue
				}
				kind, raw, err := g.object(blob)
				if err != nil || kind != "blob" {
					return version{}
				}
				size := int64(len(raw))
				if size > maxBriefVersion {
					return version{why: fmt.Sprintf("a historic version of the brief holds %d bytes, over the cap of %d", size, maxBriefVersion)}
				}
				if total += size; total > maxBriefHistory {
					return version{why: fmt.Sprintf("the brief's history holds more than the cap of %d bytes", maxBriefHistory)}
				}
				out.text[blob] = string(raw)
			}
		}
		out.why = s.charge(total)
		return out
	})
	if held.why != "" || held.text == nil {
		return "", "", held.why
	}
	rowIn := func(blob string) (runner string, there bool) {
		for l := range strings.SplitSeq(held.text[blob], "\n") {
			if w := (EvidenceRow{Text: l}).witness(); w != nil && runKey(w.cells[0], w) == key {
				return strings.TrimSpace(w.cells[5]), true
			}
		}
		return "", false
	}
	for _, t := range touches {
		cell, there := rowIn(t.blob)
		if !there || slices.ContainsFunc(t.before, func(b string) bool { _, had := rowIn(b); return had }) {
			continue
		}
		if commit != "" {
			return "", "", ""
		}
		commit, runner = t.commit, cell
	}
	return commit, runner, ""
}

// readSet is the set a passing witness may be judged by. A set that is not shown to be this run's own is left out, and
// the row judged as without one; one that cannot be read holds the row.
func (j *rowJudge) readSet(w *witness, tree string) (set *tracedSet, why string) {
	digest := setDigest(w.cells[5])
	if digest == "" || j.foreign {
		return nil, ""
	}
	v := j.v
	s := v.readSets()
	if why := s.overdue(); why != "" {
		return nil, unobserved(why)
	}
	f := s.read(filepath.Join(filepath.Dir(j.bf.Path), readSetDir, digest))
	if f.why != "" {
		return nil, unobserved(f.why)
	}
	const unreadable = "the witness's recorded read set cannot be read or does not match its digest"
	if !f.found {
		return nil, unreadable
	}
	prefix := v.git.line("rev-parse", "--show-prefix")
	commit, runner, why := v.introduced(prefix+j.rel, runKey(j.row.ID, w))
	if why != "" {
		return nil, unobserved(why)
	}
	if hexSum(f.text) != digest {
		return nil, unreadable
	}
	h, entries, ok := readSetHeader(f.text)
	if ran, bad := v.commitNamed(cleanTree(tree)); !ok || bad != "" || h != (setHeader{ran, "sha256:" + textSum(j.row.Command), j.rel, j.row.ID}) {
		return nil, ""
	}
	if commit == "" || setDigest(runner) != digest || !v.vouchedCommit(commit) {
		return nil, ""
	}
	if kind, _, err := v.strict().object(commit + ":" + path.Join(path.Dir(j.rel), readSetDir, digest)); err != nil || kind != "blob" {
		return nil, ""
	}
	if set, why = newTracedSet(entries, j.rel, j.row.Command); why != "" || set.paths == 0 {
		return nil, why
	}
	return set, ""
}

// vouchedCommit is whether the bound verifier or a roster human wrote a commit.
func (v *View) vouchedCommit(commit string) bool {
	a, why := v.cfg.actors()
	by, err := v.rawAuthor(commit)
	if why != "" || err != nil {
		return false
	}
	kind, _ := a.judge(by)
	return kind == actorAccepted
}

func runsGo(command string) bool {
	return slices.ContainsFunc(strings.Fields(command), func(f string) bool {
		f = strings.Trim(f, "'\"`()$;{}")
		return f == "go" || strings.HasSuffix(f, "/go")
	})
}

func newTracedSet(entries []string, brief, command string) (s *tracedSet, why string) {
	s = &tracedSet{files: map[string]bool{}, absent: map[string]bool{}, dirs: map[string]bool{}, all: map[string]bool{},
		lists: map[string]map[string]string{}, usesGo: runsGo(command)}
	seen := map[string]bool{}
	for _, e := range entries {
		if seen[e] {
			continue
		}
		seen[e] = true
		kind, p, _ := strings.Cut(e, " ")
		var children map[string]string
		switch kind {
		case seenHistory:
			s.history = true
			continue
		case seenGoRun:
			g, _ := readGoRun(p)
			s.goRuns, s.usesGo = append(s.goRuns, g), true
			continue
		case seenList:
			l, bare, _ := readListing(p)
			if bare {
				return nil, "the read set's list entry records no child kinds (written before listings recorded them), so a listed child that changed kind cannot be ruled out"
			}
			if was, twice := s.lists[l.Dir]; twice && !sameMap(was, l.Children) {
				return nil, "the read set lists the directory " + plainReason(l.Dir) + " twice with different children, so what the row listed cannot be established"
			}
			p, children = l.Dir, l.Children
		case seenRead, seenStat:
			s.all[p] = true
			s.usesGo = s.usesGo || in(path.Base(p), "go.mod", "go.sum", "go.work", "go.work.sum")
		}
		if p == brief || bookkeeping(p) {
			s.exempt++
			continue
		}
		s.paths++
		switch kind {
		case seenRead, seenStat:
			s.files[p] = true
		case seenList:
			s.lists[p] = children
		case seenAbsent:
			s.absent[p] = true
		case seenDir:
			s.dirs[p] = true
		}
	}
	return s, ""
}

func sameMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, val := range a {
		if got, ok := b[k]; !ok || got != val {
			return false
		}
	}
	return true
}

// bySet compares two commits over the recorded paths alone. ok is false when the set cannot be used here.
func (j *rowJudge) bySet(w, t string, bases []string) (f fit, detail string, ok bool) {
	v, set := j.v, j.set
	if prefix, err := v.git.run("rev-parse", "--show-prefix"); err != nil || strings.TrimSpace(prefix) != "" {
		return 0, "", false
	}
	if set.history {
		return differs, "the row read repository history (.git), so only a witness at the item's exact revision speaks for it", true
	}
	if f, why := j.floorsHeld(w, t); why != "" {
		return f, why, true
	}
	changed, ok := v.changedBetween(w, t)
	if !ok {
		return unsettled, "the witness's tree and the item's could not be compared (git diff failed)", true
	}
	after, listed := v.strict().treeAt(t)
	attributes := false
	for _, p := range changed {
		if why := v.readSets().overdue(); why != "" {
			return unsettled, unobserved(why), true
		}
		attributes = attributes || path.Base(p) == ".gitattributes"
		why, unread := set.stale(p, t, after, listed)
		if unread != "" {
			return unsettled, unread, true
		}
		if why != "" {
			return differs, fmt.Sprintf("%s differs between the witness's tree and the item's and the witness speaks for it (%s; %s)", p, why, set), true
		}
	}
	if attributes {
		p, err := j.attributesMoved(w, t)
		if err != nil {
			return unsettled, err.Error(), true
		}
		if p != "" {
			return differs, fmt.Sprintf("%s differs between the witness's tree and the item's and the witness speaks for it (its content attributes changed: a .gitattributes edit alters how it checks out; %s)", p, set), true
		}
	}
	at, why := v.landedAs(w, t, bases)
	switch {
	case why != "":
		return unsettled, why, true
	case at == "":
		return differs, fmt.Sprintf(notLanded, t), true
	}
	return applies, fmt.Sprintf("none of the %d in-tree entries of the witness's recorded read set differs between the witness's tree and the item's (%d recorded reads exempt as the board's bookkeeping); the witness's tree landed at %s", set.paths, set.exempt, at[:shortSHALen]), true
}

// floorsHeld checks that the set names every file the go tool compiles for the recorded builds, then and now: a file
// served from the build cache is never opened.
func (j *rowJudge) floorsHeld(w, t string) (fit, string) {
	builds := slices.DeleteFunc(slices.Clone(j.set.goRuns), func(g goRun) bool { return !g.builds() })
	if j.set.usesGo && len(builds) == 0 {
		return unsettled, "the row runs go but its recorded read set declares no compile step (no go build, test, vet, run, install or list), so no compile-input floor can bound what it compiled"
	}
	if len(builds) > maxGoBuilds {
		return unsettled, fmt.Sprintf("the read set records %d go build invocations, over the %d the compile-input floor computes", len(builds), maxGoBuilds)
	}
	for _, g := range builds {
		told := plainReason(strings.Join(g.Args, " "))
		for i, rev := range []string{w, t} {
			if i == 0 && w == t {
				continue
			}
			floor := j.v.readSets().went.floor(rev, g)
			if floor.why != "" {
				return unsettled, "the compile-input floor for the row's `" + told + "` could not be computed (" + plainReason(floor.why) + ")"
			}
			for _, f := range floor.files {
				if !j.set.all[f] {
					where := []string{"is compiled for", "is compiled at the item's revision for"}[i]
					return differs, fmt.Sprintf("the recorded read set omits a file the go toolchain compiles for this row (%s %s `%s` and is not recorded)", plainReason(f), where, told)
				}
			}
		}
	}
	return applies, ""
}

// stale is why a changed path undoes the set.
func (s *tracedSet) stale(p, rev string, after fileTree, listed bool) (why, unread string) {
	if s.files[p] {
		return "the row read or stat-ed it", ""
	}
	above := []string{"."}
	for i := range len(p) {
		if p[i] == '/' {
			above = append(above, p[:i])
		}
	}
	for _, a := range append(above[1:len(above):len(above)], p) {
		if s.absent[a] {
			return "the row looked up " + a + " and found it absent", ""
		}
	}
	unlisted := func(under string) string {
		return "the tree at " + rev[:min(len(rev), shortSHALen)] + " could not be listed, so whether a recorded directory changed under " + under + " cannot be established"
	}
	for i, d := range above {
		children, ok := s.lists[d]
		if !ok {
			continue
		}
		entry := p
		if i+1 < len(above) {
			entry = above[i+1]
		}
		if !listed {
			return "", unlisted(entry)
		}
		name := path.Base(entry)
		was, before := children[name]
		now, there := "", true
		if e, file := after[entry]; after.isDir(entry) {
			now = "dir"
		} else if there = file; file {
			now = fileKind(e.mode)
		}
		if before != there {
			return "the row listed the directory " + d + ", whose entry " + name + " was added or removed", ""
		}
		if was != now {
			return "the row listed the directory " + d + ", whose entry " + name + " changed kind (" + was + " to " + now + ")", ""
		}
	}
	for _, d := range above {
		if !s.dirs[d] {
			continue
		}
		if !listed {
			return "", unlisted(p)
		}
		if d == "." && len(after) == 0 || d != "." && !after.isDir(d) {
			return "the row stat-ed the directory " + d + ", which no longer exists", ""
		}
	}
	return "", ""
}

// attributesMoved is the first recorded file that a change of attributes makes check out differently.
func (j *rowJudge) attributesMoved(w, t string) (string, error) {
	if why := j.v.readSets().overdue(); why != "" {
		return "", errors.New(unobserved(why))
	}
	paths := sortedPaths(j.set.files)
	was, ok1 := j.v.strict().attributes(w, paths)
	now, ok2 := j.v.strict().attributes(t, paths)
	if !ok1 || !ok2 {
		return "", errors.New("a .gitattributes file changed and the recorded paths' attributes could not be read (git check-attr failed)")
	}
	shaping := func(lines []string) string {
		return strings.Join(slices.DeleteFunc(slices.Sorted(slices.Values(lines)), func(l string) bool {
			name, _, _ := strings.Cut(l, ":")
			return !in(name, "text", "eol", "filter", "working-tree-encoding", "ident")
		}), "\n")
	}
	for _, p := range paths {
		if shaping(was[p]) != shaping(now[p]) {
			return p, nil
		}
	}
	return "", nil
}

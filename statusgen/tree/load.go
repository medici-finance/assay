package tree

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
)

// Options says what to read. The zero value plus Root is the board: streams, briefs, registers, git.
type Options struct {
	Root   string
	Rev    string    // read this commit instead of the working tree
	Base   string    // also load the merge base with this ref, for gates
	Now    time.Time // zero = the time of Load
	Repo   string    // owner/name; "" = from origin
	Docs   bool      // also read every markdown file's links
	Sizes  []string  // count the words of these files, wherever they lie
	Forge  *Forge    // one read of the forge, when the caller made one
	Claims []string  // open branch names alone, when that is all the caller could read
	Env    []string  // KEY=VALUE roster entries to use instead of the machine's own roster
	Here   bool      // see Tree.Here; without it nothing tells of a repository that readers of this one may not know of
	Boards bool      // also note the state of the boards beside this one that it reads, for Tree.Boards
	Files  Files     // read the working tree as if these were already written; not with Rev
}

const (
	streamsDir = "docs/streams"
	archiveDir = "docs/archive"
	outcomeLog = streamsDir + "/verify-outcomes.jsonl" // one line a run
	outcomeDir = streamsDir + "/verify-outcomes"       // one file a run
)

// registerDirs live next to the streams but are not streams.
var registerDirs = append(slices.Clone(pageDirs), "verify-outcomes", "witnesses")

// pageDirs are those among them whose files somebody writes as work.
var pageDirs = []string{"intake", "findings", "requirements", "decisions", "deploys"}

// loader holds what one Load shares between its steps.
type loader struct {
	src     source
	t       *Tree
	prev    *loader // the head, while its merge base loads: unchanged files are not parsed twice
	mu      sync.Mutex
	files   map[string]file // as parsed, before a stream claimed them
	bodies  map[*Brief]string
	shelf   []*Brief                 // finished placeholders in done/
	shelved map[fact.ID][]fact.Event // what their streams recorded about them
	unread  map[*Brief][]string      // what the text of a brief says that could not be read
	outcome map[fact.ID][]legacy.Outcome
	history map[fact.ID][]legacy.Transition
	inputs  map[*Brief]legacy.Input

	imported map[string]string // the files of the conversion → git's id of their content
}

func newTree(root string, now time.Time) *Tree {
	t := &Tree{Root: root, Now: now, ByID: map[fact.ID]*Brief{}}
	t.Share()
	return t
}

func newLoader(src source, t *Tree) *loader {
	return &loader{src: src, t: t, files: map[string]file{}, bodies: map[*Brief]string{}, imported: map[string]string{}}
}

// parsed returns what an earlier loader made of a file that has not changed since.
func (l *loader) parsed(p string) (file, bool) {
	o, ok := l.src.(*overlay)
	if !ok || l.prev == nil || !o.same(p) {
		return file{}, false
	}
	f, ok := l.prev.files[p]
	return f, ok
}

func (l *loader) gapped(p string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.ContainsFunc(l.t.Gaps, func(g Gap) bool { return g.Path == p })
}

func (l *loader) gap(p string, err error, blocks bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.t.Gaps = append(l.t.Gaps, Gap{Path: p, Why: err.Error(), Blocks: blocks})
}

// bornNew: every brief of the stream has its checks in the frontmatter and its table says of none that
// anything was done, so a stream that begins needs no conversion.
func bornNew(files []file, rows []row) bool {
	n := 0
	for _, r := range rows {
		if r.status != "" && r.status != string(fact.Todo) {
			return false
		}
	}
	for _, f := range files {
		switch {
		case f.Brief == nil:
			return false
		case f.Meta["checks"] != nil:
			n++
		case !f.Placeholder:
			return false
		}
	}
	return n > 0
}

// Load reads the repository. An error means there is no board to speak of; anything smaller that
// could not be read is in Gaps. A read that git broke off is an error: it belongs to no file, and what it
// would have said looks as if it were not there. A clone that was cut off on purpose is none, see Git.Shallow.
//
// Of the gaps that do not block, the board is right without each of these: what only the lint reads
// (the documents, the sizes, the list of all files, topology.yaml); the roster, whose mistakes make
// fewer people count and never more; a repository next door, which need not be there at all; an
// entry that says nothing readable, in a file that was read, which the gate reports for its brief or
// which names none; and a page that a repository does not have.
func Load(ctx context.Context, o Options) (*Tree, error) {
	root, err := filepath.Abs(cmp.Or(o.Root, "."))
	if err != nil {
		return nil, err
	}
	if o.Rev != "" && o.Files != nil {
		return nil, errors.New("proposed files go over the working tree, not over a commit")
	}
	t := newTree(root, o.Now)
	t.Here, t.boards = o.Here, o.Boards
	if t.Now.IsZero() {
		t.Now = time.Now().UTC()
	}
	t.Rev, t.Repo, t.Forge = o.Rev, o.Repo, o.Forge
	t.listed = t.commits(context.WithoutCancel(ctx))
	if t.Forge == nil && o.Claims != nil {
		const why = "only branch names were read"
		t.Forge = &Forge{Branches: Read(o.Claims...), At: t.Now, Missing: map[string]string{"prs": why, "issues": why}}
	}

	hist, origin := make(chan *Git, 1), make(chan string, 1)
	go func() { hist <- readHistory(ctx, root, cmp.Or(o.Rev, "HEAD")) }()
	go func() {
		if o.Repo == "" {
			// Local, or a variable could name another repository, whose comments would then count as approvals.
			out, err := git(ctx, root, "config", "--local", "--get", "remote.origin.url")
			if err != nil && !absent(err) { // no origin is normal
				t.failed.note("the origin of this repository", err)
			}
			origin <- string(out)
			return
		}
		origin <- ""
	}()

	var src source = &disk{root: root}
	if o.Files != nil {
		src = &proposed{disk: &disk{root: root}, files: o.Files}
	}
	if o.Rev != "" {
		cat, err := t.cat()
		if err == nil {
			src, err = openCommit(ctx, root, o.Rev, cat)
		}
		if err != nil {
			<-hist
			return nil, err
		}
	}
	t.read = t.reader(src)
	var bad []string
	t.Config, bad = readConfig(o.Env) // before the board: a placeholder without a gate takes it from the risk words
	l := newLoader(src, t)
	var side sync.WaitGroup
	side.Go(func() {
		var err error
		if t.Paths, err = src.paths(); err != nil {
			l.gap("", fmt.Errorf("listing files: %w", err), false)
		}
	})
	l.topology()
	err = l.board()
	side.Wait()
	if t.Git = <-hist; err != nil {
		return nil, err
	}
	if err := t.Git.Err; err != nil {
		if !nothingYet(ctx, root, err) {
			return nil, fmt.Errorf("the history: %w", err)
		}
		l.gap("", fmt.Errorf("git history: %w", err), false)
		t.failed.mu.Lock()
		t.failed.none = true
		t.failed.mu.Unlock()
	}
	for _, b := range slices.Concat(bad, t.Config.Notes) {
		l.gap(rosterFile, errors.New(b), false)
	}
	t.origin = <-origin
	t.Repo = cmp.Or(o.Repo, t.Config.repoOf(t.origin), t.ownRepo())
	if t.Assumed = t.Repo == ""; t.Assumed {
		t.Repo = t.Config.HomeRepo
	}

	t.Config.names(t.Git.Commits)
	t.Git.name(t.Local)
	t.Git.deliver()
	if first := t.Git.first; first != nil && !t.Git.Shallow { // while the rest goes on
		go func() { _, _ = t.listed(first.Hash) }()
	}
	t.nearby, t.beheld = t.neighbours(context.WithoutCancel(ctx))
	theirs := t.elsewhere()
	t.touch()
	l.asAsked(ctx, root)
	l.fullIDs()
	l.scripts()
	t.owners = sync.OnceValues(func() (*lineHistory, error) {
		return t.lineOwners(context.WithoutCancel(ctx), o.Rev)
	})
	t.around, t.logged = t.checksAround(ctx), l.outcome
	t.erased = t.erasedFrom(ctx)
	t.remade = t.remake(context.WithoutCancel(ctx))
	side.Go(func() {
		t.siblings()
		for repo := range theirs { // which clone is whose depends on them
			go t.nearby(repo)
		}
	})
	if o.Docs {
		l.readDocs()
	}
	l.sizes(o.Sizes)
	side.Wait()
	if o.Base != "" {
		if err := l.loadBase(ctx, o.Base); err != nil {
			l.gap("", fmt.Errorf("merge base with %s: %w", o.Base, err), true)
		}
	}
	l.asConverted(t.Landed())
	l.held()
	l.delivered(ctx)
	l.landedThere(ctx)
	t.nextDoor = sync.OnceValues(func() (map[fact.ID][]Landing, []string) { return t.readNextDoor(context.WithoutCancel(ctx)) })
	if t.Base != nil {
		t.Base.nextDoor = t.nextDoor
	}
	slices.SortFunc(t.Gaps, func(a, b Gap) int { return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Why, b.Why)) })
	if err := t.Broken(); err != nil {
		return nil, err
	}
	return t, nil
}

func (l *loader) board() error {
	l.registers()
	l.readLogs()
	active, err := l.streams(streamsDir, false)
	if err != nil && (l.prev == nil || !errors.Is(err, fs.ErrNotExist)) { // the first board has a base without one
		return err
	}
	archived, err := l.streams(archiveDir, true)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		l.gap(archiveDir, err, true)
	}
	l.t.Streams, l.t.Archived = active, archived
	for _, s := range slices.Concat(active, archived) { // active first: it wins a shared name
		for _, b := range s.Briefs {
			if l.t.ByID[b.ID] == nil {
				l.t.ByID[b.ID] = b
			}
		}
	}
	for _, b := range l.shelf {
		if l.t.ByID[b.ID] == nil {
			l.t.ByID[b.ID] = b
		}
	}
	l.facts()
	return nil
}

// streams reads every stream directory under dir.
func (l *loader) streams(dir string, archived bool) ([]*Stream, error) {
	es, err := l.src.list(dir)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", dir, err)
	}
	var dirs []string
	var paths []string
	names, shelves := map[string][]entry{}, map[string][]string{}
	for _, e := range es {
		if !e.dir || slices.Contains(registerDirs, e.name) || strings.HasPrefix(e.name, ".") {
			continue
		}
		d := path.Join(dir, e.name)
		in, err := l.src.list(d)
		if err != nil {
			l.gap(d, err, true)
			continue
		}
		if !slices.Contains(in, entry{"README.md", false}) {
			if !archived {
				l.gap(d, errors.New("a stream directory needs a README.md"), true)
			}
			continue
		}
		dirs, names[d] = append(dirs, d), in
		paths = append(paths, path.Join(d, "README.md"))
		for _, f := range in {
			if _, ok := fileNum(f.name); ok && !f.dir {
				paths = append(paths, path.Join(d, f.name))
			}
		}
		if slices.Contains(in, entry{"done", true}) {
			done, err := l.src.list(path.Join(d, "done"))
			if err != nil {
				l.gap(path.Join(d, "done"), err, true)
			}
			for _, f := range done {
				if _, ok := issueFileNum(f.name); ok && !f.dir {
					shelves[d] = append(shelves[d], path.Join(d, "done", f.name))
				}
			}
			paths = append(paths, shelves[d]...)
		}
	}
	l.src.fetch(paths)
	at := map[string]int{}
	files := make([]file, len(paths))
	for i, p := range paths {
		at[p] = i
	}
	each(len(paths), func(i int) {
		if num, ok := fileNum(path.Base(paths[i])); ok {
			if files[i], ok = l.parsed(paths[i]); !ok {
				files[i] = readBrief(l.src, l.t.Config, paths[i], num)
			}
		}
	})
	for i, f := range files {
		if f.Brief != nil {
			l.files[paths[i]] = f
			own := *f.Brief
			files[i].Brief = &own
		}
	}
	var out []*Stream
	for _, d := range dirs {
		s, rows, err := readStream(l.src, d)
		if s == nil {
			continue
		}
		var own []file
		for _, f := range names[d] {
			if i, ok := at[path.Join(d, f.name)]; ok && f.name != "README.md" {
				own = append(own, files[i])
			}
		}
		if slices.Contains(names[d], entry{"records", true}) || bornNew(own, rows) {
			s.Native, rows, err = true, nil, nativeErr(err)
		}
		if err != nil {
			l.gap(path.Join(d, "README.md"), err, !archived || errors.As(err, new(*fs.PathError)))
		}
		l.join(s, rows, own, archived)
		out = append(out, s)
		for _, p := range shelves[d] {
			l.shelve(s, files[at[p]], archived)
		}
	}
	return out, nil
}

func fileNum(name string) (string, bool) {
	if n, ok := briefFileNum(name); ok {
		return n, true
	}
	return issueFileNum(name)
}

// join gives every table row its file, then adds issue placeholders, then files no row lists.
func (l *loader) join(s *Stream, rows []row, files []file, archived bool) {
	byNum := map[string][]file{}
	for _, f := range files {
		byNum[f.num] = append(byNum[f.num], f)
	}
	for _, f := range files {
		// With no table to list it, a file that is not a brief is missed unless another is that brief.
		missed := s.Native && !archived && !slices.ContainsFunc(byNum[f.num], func(o file) bool { return o.err == nil })
		if f.err != nil && (!f.plain || missed) {
			l.gap(f.Path, f.err, true)
		}
	}
	add := func(b *Brief, num, body string) {
		b.ID, b.Stream, b.Archived = fact.ID(s.Name+"/"+num), s, archived
		if s.Repo != "" {
			b.Issues = slices.Clone(b.Issues)
			for i, n := range b.Issues {
				if atoi(n) > 0 {
					b.Issues[i] = s.Repo + "#" + n
				}
			}
		}
		l.bodies[b] = body
		s.Briefs = append(s.Briefs, b)
	}
	used := map[*Brief]bool{}
	for _, r := range rows {
		var pick file
		for _, f := range byNum[r.num] {
			if !f.Placeholder && (pick.Brief == nil || pick.plain && !f.plain) {
				pick = f
			}
		}
		b := pick.Brief
		if b == nil {
			b = &Brief{}
		} else if used[b] {
			c := *b
			b = &c
			b.Bad = append(slices.Clone(b.Bad), "listed twice in the stream's table")
		}
		used[b] = true
		b.take(r)
		add(b, r.num, pick.body)
	}
	for _, f := range files {
		if f.Placeholder {
			used[f.Brief] = true
			add(f.Brief, f.num, f.body)
		}
	}
	for _, f := range files {
		if !used[f.Brief] && !f.plain && f.err == nil {
			f.InTable = s.Native // the files are the board; the table is only a rendering of it
			add(f.Brief, f.num, f.body)
		}
	}
}

// shelve files a placeholder found in done/ by what it says, not by where it is: finished ones
// only resolve references, and an open one stays on the board, still marked Archived.
func (l *loader) shelve(s *Stream, f file, archived bool) {
	b := f.Brief
	b.ID, b.Stream, b.Archived = fact.ID(s.Name+"/"+f.num), s, true
	l.bodies[b] = f.body
	switch {
	case f.err != nil:
		l.gap(b.Path, f.err, true)
	case !b.Placeholder:
		l.gap(b.Path, errors.New("it is in done/ but is not a placeholder, so whether it is finished is unknown"), true)
	case !archived && placeholderStatus(b) != fact.Done && placeholderStatus(b) != fact.Withdrawn:
		s.Briefs = append(s.Briefs, b)
		return
	}
	l.shelf = append(l.shelf, b)
}

func placeholderStatus(b *Brief) fact.Status {
	return fact.Status(strings.ToLower(cmp.Or(metaText(b.Meta, "status"), string(fact.Todo))))
}

// lines calls f for each line of a log that is neither empty nor a # comment.
func lines(raw []byte, f func(n int, l []byte)) {
	for n := 1; len(raw) > 0; n++ {
		var l []byte
		l, raw, _ = bytes.Cut(raw, []byte{'\n'})
		if l = bytes.TrimSpace(l); len(l) > 0 && l[0] != '#' {
			f(n, l)
		}
	}
}

// readLogs reads the old store's two append-only logs and the per-run outcome files.
func (l *loader) readLogs() {
	l.outcome, l.history = map[fact.ID][]legacy.Outcome{}, map[fact.ID][]legacy.Transition{}
	outcome := func(src string, raw []byte) {
		var o struct{ Brief string }
		if err := json.Unmarshal(raw, &o); err != nil {
			l.gap(src, err, false)
			return
		}
		id := fact.ID(plainRef(o.Brief))
		l.outcome[id] = append(l.outcome[id], legacy.Outcome{Src: src, Raw: raw})
	}
	read := func(p string, f func(n int, l []byte)) {
		raw, err := l.src.read(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			l.gap(p, err, true)
		}
		lines(raw, f)
	}
	hist := streamsDir + "/.history.jsonl"
	read(hist, func(n int, raw []byte) {
		var h struct {
			TS                           time.Time
			Brief, From, To, SHA, Source string
		}
		if err := json.Unmarshal(raw, &h); err != nil {
			l.gap(fmt.Sprintf("%s:%d", hist, n), err, false)
			return
		}
		id := fact.ID(h.Brief)
		l.history[id] = append(l.history[id], legacy.Transition{At: h.TS, From: h.From, To: h.To, Commit: h.SHA, Source: h.Source})
	})
	read(outcomeLog, func(n int, raw []byte) { outcome(fmt.Sprintf("%s:%d", outcomeLog, n), raw) })

	var paths []string
	dirs, err := l.src.list(outcomeDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		l.gap(outcomeDir, err, true)
	}
	for _, d := range dirs {
		if !d.dir {
			continue
		}
		es, err := l.src.list(path.Join(outcomeDir, d.name))
		if err != nil {
			l.gap(path.Join(outcomeDir, d.name), err, true)
		}
		for _, e := range es {
			if strings.HasSuffix(e.name, ".json") {
				paths = append(paths, path.Join(outcomeDir, d.name, e.name))
			}
		}
	}
	l.src.fetch(paths)
	raws, errs := make([][]byte, len(paths)), make([]error, len(paths))
	each(len(paths), func(i int) { raws[i], errs[i] = l.src.read(paths[i]) })
	for i, p := range paths {
		if errs[i] != nil {
			l.gap(p, errs[i], true)
			continue
		}
		outcome(p, bytes.TrimSpace(raws[i]))
	}
}

// Unlogged is a record that the old outcome log held once and holds no longer.
type Unlogged struct {
	Commit string // that took it away
	legacy.Outcome
}

// Unlogged compares the history of the old outcome log on the main line with what was read of it,
// by brief. A record that only got more fields, or went into a file of its own, is still there.
func (t *Tree) Unlogged(ctx context.Context) (map[fact.ID][]Unlogged, error) {
	type key struct{ TS, Outcome, SHA string }
	out, seen := map[fact.ID][]Unlogged{}, map[fact.ID]map[key]bool{}
	first := func(id fact.ID, raw []byte) bool {
		var k key
		if json.Unmarshal(raw, &k) != nil || seen[id][k] {
			return false
		}
		if seen[id] == nil {
			seen[id] = map[key]bool{}
		}
		seen[id][k] = true
		return true
	}
	for id, rs := range t.logged {
		for _, r := range rs {
			first(id, r.Raw)
		}
	}
	gone := func(commit, src string, raw []byte) {
		var o struct{ Brief string }
		if json.Unmarshal(raw, &o) != nil {
			return
		}
		if id := fact.ID(plainRef(o.Brief)); first(id, raw) {
			out[id] = append(out[id], Unlogged{commit, legacy.Outcome{Src: src, Raw: raw}})
		}
	}
	commit := ""
	log := func(line func(string) error, args ...string) error {
		args = append([]string{"log", "--first-parent", "--diff-merges=first-parent", "--relative", "--no-renames", "--format=%x01%H"}, args...)
		raw, err := git(ctx, t.Root, args...)
		for l := range strings.Lines(string(raw)) {
			if h, ok := strings.CutPrefix(strings.TrimSpace(l), "\x01"); ok {
				commit = h
			} else if err == nil {
				err = line(l)
			}
		}
		return err
	}
	err := log(func(l string) error {
		if strings.HasPrefix(l, "-{") {
			gone(commit, outcomeLog, []byte(strings.TrimSpace(l[1:])))
		}
		return nil
	}, "-p", "-U0", t.Git.Head, "--", outcomeLog)
	if err != nil {
		return nil, err
	}
	cat, err := t.cat()
	if err != nil {
		return nil, err
	}
	return out, log(func(l string) error {
		p := strings.TrimSpace(l)
		if p == "" {
			return nil
		}
		raw, err := cat.at(commit + "^")([]string{p})
		if err == nil {
			gone(commit, p, bytes.TrimSpace(raw[0]))
		}
		return err
	}, "--name-only", "--diff-filter=DM", t.Git.Head, "--", outcomeDir)
}

// facts turns every brief into checks and events, and those into a state.
func (l *loader) facts() {
	var all []*Brief
	l.shelved = map[fact.ID][]fact.Event{}
	for _, b := range l.shelf {
		if b.Placeholder { // anything else is a gap, and its state stays unknown
			all = append(all, b)
		}
	}
	var native []*Stream
	for _, s := range slices.Concat(l.t.Streams, l.t.Archived) {
		if s.Native {
			native = append(native, s)
		} else {
			all = append(all, s.Briefs...)
		}
	}
	shelved := make([]map[fact.ID][]fact.Event, len(native))
	each(len(native), func(i int) { shelved[i] = l.nativeFacts(native[i]) })
	for _, of := range shelved { // the last one that has it, as always
		maps.Copy(l.shelved, of)
	}
	unread := make([][]string, len(all))
	l.inputs = map[*Brief]legacy.Input{}
	var mu sync.Mutex
	each(len(all), func(i int) {
		b := all[i]
		in := legacy.Input{ID: b.ID, Path: b.Path, Meta: b.Meta, Body: l.bodies[b], Outcomes: l.outcome[b.ID], History: l.history[b.ID], Now: l.t.Now}
		if b.Legacy != nil {
			in.Status, in.Verified, in.Reviewed = b.Legacy.Status, b.Legacy.Verified, b.Legacy.Reviewed
		} else if b.Placeholder {
			in.Status = string(placeholderStatus(b))
			b.Legacy = &Legacy{Status: in.Status, Effort: b.Effort, Wave: b.Wave}
		}
		kept := l.shelved[b.ID]
		if h := l.unchanged(b); h != nil && kept == nil {
			b.Checks, b.Events, b.State, b.Files, b.Inputs = h.Checks, h.Events, h.State, h.Files, h.Inputs
			unread[i] = l.prev.unread[h]
			return
		}
		if kept != nil {
			in.Outcomes, in.History = nil, nil // converted into the records
		}
		mu.Lock()
		l.inputs[b] = in
		mu.Unlock()
		var prob []string
		b.Checks, b.Events, prob = legacy.Facts(in)
		if v := b.Meta["checks"]; v != nil && !b.Placeholder { // written the new way before its stream was converted
			var err error
			if b.Checks, err = fact.DecodeChecks(v); err != nil {
				l.gap(b.Path, fmt.Errorf("checks: %w", err), true)
			}
		}
		if kept != nil { // the file moved last, whatever was recorded before
			for i := range b.Events {
				if last := kept[len(kept)-1].At; b.Events[i].At.Before(last) {
					b.Events[i].At = last
				}
			}
			b.Events = append(slices.Clone(kept), b.Events...)
		}
		b.State = fact.Reduce(b.Checks, b.Events)
		if b.Meta["files"] == nil && !b.Placeholder {
			paths, unread := legacy.Files(l.bodies[b])
			b.Files, prob = paths, append(prob, unread...)
		}
		if b.Meta["inputs"] == nil && !b.Placeholder {
			b.Inputs = legacy.Inputs(l.bodies[b])
		}
		unread[i] = prob
	})
	l.unread = map[*Brief][]string{}
	for i, prob := range unread {
		l.unread[all[i]] = prob
		for _, p := range prob {
			l.gap(all[i].Path, errors.New(p), strings.HasPrefix(p, legacy.Hidden+":"))
		}
	}
}

// asAsked reads the older versions of every old brief that records a run, and takes its facts
// again where a check was reworded since: an answer belongs to the question as it was asked.
func (l *loader) asAsked(ctx context.Context, root string) {
	type version struct {
		at           time.Time
		commit, name string
		merge        bool
	}
	versions := map[string][]version{} // by stream and file, so that a stream may have been moved
	key := func(p string) string { return path.Base(path.Dir(p)) + "/" + path.Base(p) }
	for _, c := range slices.Backward(l.t.Git.Commits) {
		for _, f := range slices.Concat(c.Files, c.Net) {
			if strings.HasSuffix(f, ".md") && (strings.HasPrefix(f, streamsDir+"/") || strings.HasPrefix(f, archiveDir+"/")) {
				versions[key(f)] = append(versions[key(f)], version{c.At, c.Hash, c.Hash + ":./" + f, len(c.Parents) > 1})
			}
		}
	}
	var all []*Brief
	want := map[*Brief][]version{}
	for b := range l.inputs {
		i := slices.IndexFunc(b.Events, func(e fact.Event) bool { return e.Kind == fact.KRun && len(e.Run.Checks) > 0 })
		if i < 0 {
			continue
		}
		vs, first := versions[key(b.Path)], b.Events[i].At
		old := 0 // one from before the first run, for what the checks were then; no older one can hold a row
		for ; old+1 < len(vs) && !first.IsZero() && vs[old+1].at.Before(first.AddDate(0, 0, -2)); old++ {
		}
		if len(vs) > 0 {
			want[b] = vs[old:]
			all = append(all, b)
		}
	}
	if len(all) == 0 {
		return
	}
	cat, err := l.t.cat()
	if err != nil {
		return // the tree is Broken
	}
	each(len(all), func(i int) {
		b := all[i]
		in := l.inputs[b]
		names := make([]string, len(want[b]))
		for i, v := range want[b] {
			names[i] = v.name
		}
		old, err := cat.get(names)
		if err != nil && !errors.Is(err, errNoObject) { // a commit that removed the file has no version of it
			l.gap(b.Path, fmt.Errorf("older versions: %w", err), false)
			return
		}
		was := ""
		for i, o := range old {
			if o.hash == "" || want[b][i].merge && o.hash == was { // a merge mostly leaves what a commit before it wrote
				continue
			}
			was = o.hash
			in.Earlier = append(in.Earlier, legacy.Version{At: want[b][i].at, Commit: want[b][i].commit, Body: strings.ReplaceAll(string(o.data), "\r\n", "\n")})
		}
		if !legacy.Asked(in.Body, in.Earlier) && !slices.ContainsFunc(b.Events, unlinked) && !legacy.Crowded(b.Events) {
			return
		}
		l.mu.Lock()
		placed := func(p string) bool { return strings.HasPrefix(p, "outcome-") || strings.HasPrefix(p, "answer-kept") }
		l.t.Gaps = slices.DeleteFunc(l.t.Gaps, func(g Gap) bool { return g.Path == b.Path && placed(g.Why) })
		l.mu.Unlock()
		var prob []string
		_, b.Events, prob = legacy.Facts(in)
		for _, p := range prob { // it reads the same text, so all else it could not read is already noted
			if strings.HasPrefix(p, legacy.Unlinked+": ") || placed(p) {
				l.gap(b.Path, errors.New(p), false)
			}
		}
		b.State = fact.Reduce(b.Checks, b.Events)
	})
}

// fullIDs replaces the short commit ids of the old tables by the whole ones, each where it names one
// commit. After this nothing is compared by the start of an id, which somebody could match on purpose.
func (l *loader) fullIDs() {
	ids := slices.Sorted(maps.Keys(l.t.Git.ByHash))
	whole := func(id string) string {
		if len(id) < 7 {
			return id
		}
		i, _ := slices.BinarySearch(ids, id)
		if i < len(ids) && strings.HasPrefix(ids[i], id) && (i+1 == len(ids) || !strings.HasPrefix(ids[i+1], id)) {
			return ids[i]
		}
		return id
	}
	for b := range l.inputs {
		events := slices.Clone(b.Events)
		for i := range events {
			e := &events[i]
			if e.Commit = whole(e.Commit); e.Delivery != nil {
				d := *e.Delivery
				d.Merge, e.Delivery = whole(d.Merge), &d
			}
		}
		b.Events = events
	}
}

// unlinked reports a run with a row that no command ties to its check.
func unlinked(e fact.Event) bool {
	return e.Kind == fact.KRun && slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool { return r.Hash == "" && r.Result != fact.Unknown })
}

// unchanged finds the head's brief when everything its facts come from is the same.
func (l *loader) unchanged(b *Brief) *Brief {
	if _, ok := l.parsed(b.Path); !ok {
		return nil
	}
	h := l.prev.t.ByID[b.ID]
	if h == nil || h.Path != b.Path || (h.Legacy == nil) != (b.Legacy == nil) || h.Legacy != nil && *h.Legacy != *b.Legacy ||
		!slices.Equal(l.history[b.ID], l.prev.history[b.ID]) ||
		!slices.EqualFunc(l.outcome[b.ID], l.prev.outcome[b.ID], func(x, y legacy.Outcome) bool { return bytes.Equal(x.Raw, y.Raw) }) {
		return nil
	}
	return h
}

// HeldUnread starts the gap that says the job's list of landed work was there and was not read.
const HeldUnread = "held-unread"

// jobBranch is where the scheduled job's commit comes from when it lands as a pull request.
const jobBranch = "board/reconcile"

// jobReports are the messages the board's job landed on the first-parent line, newest first, and
// who may write one.
func (l *loader) jobReports(g *Git) (on []legacy.Landing, writers []fact.Actor) {
	for _, c := range g.Chain() {
		if l.jobMerge(c) {
			if c = g.ByHash[c.Parents[1]]; c == nil {
				continue
			}
		}
		if c.body != "" {
			on = append(on, c.report())
		}
	}
	return on, []fact.Actor{l.t.Config.Bots["board-writer"], l.t.Config.Bots["workflow"]}
}

// jobMerge reports a merge of the job's own branch.
func (l *loader) jobMerge(c *Commit) bool {
	owner, _, _ := strings.Cut(l.t.Repo, "/")
	return owner != "" && c.PR != 0 && len(c.Parents) == 2 && strings.HasSuffix(c.Subject, " from "+owner+"/"+jobBranch)
}

func (c *Commit) report() legacy.Landing {
	_, body, _ := strings.Cut(c.body, "\n")
	return legacy.Landing{By: c.Author, At: c.At, Subject: c.Subject, Body: body}
}

// held adds the deliveries the board's job could not record. A change under judgement is read
// against the history of its base, so nothing it commits can add one. A converted stream has
// them on record.
func (l *loader) held() {
	t, g := l.t, l.t.Git
	if t.Base != nil {
		g = t.Base.Git
	}
	on, writers := l.jobReports(g)
	if len(on) == 0 {
		return
	}
	if writers[0].UID == 0 && writers[1].UID == 0 {
		l.gap("", errors.New(HeldUnread+": the roster names no board writer by id, so work that landed without a record may be offered again"), false)
		return
	}
	found, prob := legacy.Held(on, writers, t.Local, g.landed, l.recorded)
	for _, p := range prob {
		l.gap("", errors.New(p), false)
	}
	for _, e := range found {
		l.deliver(e)
	}
}

// recorded reports a brief whose deliveries are in the records on every side it is on.
func (l *loader) recorded(id fact.ID) bool {
	known := false
	for _, side := range []*Tree{l.t, l.t.Base} {
		if side == nil || side.ByID[id] == nil || side.ByID[id].Stream == nil {
			continue
		}
		if known = side.ByID[id].Stream.Native; !known {
			return false
		}
	}
	return known
}

func metaText(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return strings.TrimSpace(s)
}

// touch dates each stream by the newest commit under its directory. The one that converted its
// records is no work on it: counting it would make every stream look equally fresh.
func (t *Tree) touch() {
	by := map[string]*Stream{}
	for _, s := range slices.Concat(t.Streams, t.Archived) {
		by[s.Path] = s
	}
	for _, c := range t.Git.Commits {
		hit := map[*Stream]bool{}
		for _, p := range c.Files {
			if f := strings.SplitN(p, "/", 4); len(f) == 4 {
				if s := by[strings.Join(f[:3], "/")]; s != nil {
					hit[s] = hit[s] || strings.HasPrefix(f[3], "records/") && strings.HasSuffix(f[3], "/import.jsonl")
				}
			}
		}
		for s, converted := range hit {
			if !converted && c.At.After(s.LastTouch) {
				s.LastTouch = c.At
			}
		}
	}
}

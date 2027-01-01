package tree

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/needs"
)

const (
	pinFile         = ".assay-versions"
	publicationFile = "docs/publication-manifest.yaml"
)

// registerSpec is one register: where its entries are and which field says where an entry stands.
type registerSpec struct {
	dir, ext string
	status   string
	intake   bool // sorted into subdirectories, keys matched without case
	to       func(*Registers) *[]Record
	more     func(r *Record, front, body string) error // what else an entry says; nil = nothing
}

var registerSpecs = []registerSpec{
	{streamsDir + "/findings", ".md", "resolved", false, func(r *Registers) *[]Record { return &r.Findings }, nil},
	{streamsDir + "/intake", ".md", "disposition", true, func(r *Registers) *[]Record { return &r.Intake }, nil},
	{streamsDir + "/decisions", ".md", "status", false, func(r *Registers) *[]Record { return &r.Decisions }, writtenOut},
	{streamsDir + "/requirements", ".md", "status", false, func(r *Registers) *[]Record { return &r.Requirements }, nil},
	{streamsDir + "/deploys", ".md", "kind", false, func(r *Registers) *[]Record { return &r.Deploys }, drills},
	{"docs/roadmap/drives", ".yaml", "state", false, func(r *Registers) *[]Record { return &r.Drives }, nil},
}

// Triagers is the closed set of roles that may have triaged an idea, as spec/intake-exit-v1.md lists
// them. Any other value could be a person's login.
func Triagers() []string {
	return []string{"the-desk", "worker-desk", "review-desk", "verify-desk", "intake-desk", "pr-review-desk", "driver"}
}

// Tiers say how good the one who triaged it has to be.
func Tiers() []string { return []string{"any", "strong"} }

func (l *loader) registers() {
	r := &l.t.Reg
	each(len(registerSpecs), func(i int) {
		s := registerSpecs[i]
		*s.to(r) = l.register(s)
	})
	for _, m := range []struct {
		dir, prefix string
		to          *[]Record
	}{{"findings", "F", &r.Findings}, {"intake", "I", &r.Intake}} {
		p := streamsDir + "/" + strings.ToUpper(m.dir) + ".md"
		if _, err := l.src.list(streamsDir + "/" + m.dir); err == nil {
			continue
		}
		if raw, err := l.src.read(p); err == nil { // the register as one hand-written page
			for _, e := range legacy.Register(string(raw), m.prefix) {
				d, _ := parseDate(e.Date)
				*m.to = append(*m.to, Record{ID: e.ID, Path: p, Title: e.Title, Status: e.Status, Date: d, Affects: e.Affects,
					Fields: map[string]any{"id": e.ID, "date": e.Date, "title": e.Title, "ack": e.Ack}})
			}
		} else if none := errors.Is(err, fs.ErrNotExist); !none || m.dir == "intake" { // no intake at all is not an empty intake
			l.gap(p, err, !none)
		}
	}
	l.aliases()
	l.t.Reg.Probes = needs.Listed(string(l.optional(streamsDir + "/.pod-probes")))
	l.pins()
	l.publication()
}

func (l *loader) register(s registerSpec) []Record {
	var paths []string
	var walk func(dir string)
	walk = func(dir string) {
		es, err := l.src.list(dir)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				l.gap(dir, err, true)
			}
			return
		}
		for _, e := range es {
			p := path.Join(dir, e.name)
			switch ext := path.Ext(e.name); {
			case e.name[0] == '.' || e.name == "README.md":
			case e.dir && s.intake:
				walk(p)
			case s.intake && ext == ".json": // the judgment that an entry names
			case e.dir || ext != s.ext && ext != ".md":
				l.gap(p, fmt.Errorf("only %s files directly in %s are read", s.ext, s.dir), false)
			case ext == s.ext:
				paths = append(paths, p)
			}
		}
	}
	walk(s.dir)
	l.src.fetch(paths)
	out := make([]Record, 0, len(paths))
	for _, p := range paths {
		raw, err := l.src.read(p)
		if err != nil {
			l.gap(p, err, true)
			continue
		}
		f, body := front{m: map[string]any{}}, ""
		if s.ext == ".yaml" {
			err = yaml.Unmarshal(raw, &f.m)
		} else {
			f, body, err = parseFront(raw)
		}
		if err == nil && s.intake {
			err = f.fold()
		}
		if err != nil {
			l.gap(p, err, true)
			continue
		}
		rec := Record{Path: p, ID: f.str("id"), Title: f.str("title"), Date: f.date("date"), Affects: f.list("affects"), Fields: f.m, Body: body}
		if s.ext == ".yaml" {
			rec.ID = strings.TrimSuffix(path.Base(p), s.ext)
		}
		rec.Status = registerStatus(s.status, f.m[s.status])
		if s.intake {
			if rec.Handoff, err = companion(l.src, p, f.str("handoff")); err != nil {
				rec.NoHandoff = err.Error()
			}
		}
		if s.more != nil {
			fm, _, _ := split(string(raw))
			if err := s.more(&rec, fm, body); err != nil {
				l.gap(p, err, true)
			}
		}
		out = append(out, rec)
	}
	slices.SortStableFunc(out, func(a, b Record) int { return cmp.Or(a.Date.Compare(b.Date), cmp.Compare(a.ID, b.ID)) })
	return out
}

// drills counts a runbook's drills: the drills field, or the table that came before it.
func drills(r *Record, _, body string) (err error) {
	v, native := r.Fields["drills"]
	if !native {
		r.Drills, r.Undrilled, err = legacy.Drills(body)
		return err
	}
	rows, ok := v.([]any)
	if !ok {
		r.Drills, r.Undrilled = 1, 1
		return errors.New("drills must be a list")
	}
	for i, x := range rows {
		m, ok := x.(map[string]any)
		ev := m["evidence"]
		if s, text := ev.(string); ev != nil && !text || !ok {
			err = errors.Join(err, fmt.Errorf("drill %d needs text fields", i+1))
			r.Undrilled++
		} else if strings.TrimSpace(s) == "" {
			r.Undrilled++
		}
	}
	r.Drills = len(rows)
	return err
}

// writtenOut: what a decision rules has to stand where a reader sees it. A YAML alias or merge key
// takes it from somewhere else, and one anchor used many times multiplies the work of reading.
func writtenOut(_ *Record, front, _ string) error {
	var doc yaml.Node
	if !strings.ContainsAny(front, "*<") || yaml.Unmarshal([]byte(front), &doc) != nil || len(doc.Content) == 0 {
		return nil
	}
	var borrowed func(n *yaml.Node) bool
	borrowed = func(n *yaml.Node) bool {
		return n.Kind == yaml.AliasNode || n.Tag == "!!merge" || slices.ContainsFunc(n.Content, borrowed)
	}
	for kv := range slices.Chunk(doc.Content[0].Content, 2) {
		if borrowed(kv[0]) || kv[0].Value == "rules" && borrowed(kv[len(kv)-1]) {
			return errors.New("a YAML alias or merge key stands for a key of the record or for a part of its rules: write it out")
		}
	}
	return nil
}

func registerStatus(key string, v any) string {
	s, _ := v.(string)
	switch key {
	case "resolved":
		if v == true {
			return "resolved"
		}
		return "open"
	case "disposition":
		s = cmp.Or(strings.TrimSpace(s), "new")
	}
	word, rest, more := strings.Cut(strings.TrimSpace(s), " ") // a note may follow the word
	if word = strings.ToLower(word); more {
		word += " " + rest
	}
	return word
}

// fold lower-cases the keys and refuses two spellings of one key.
func (f *front) fold() error {
	m := make(map[string]any, len(f.m))
	for k, v := range f.m {
		k = strings.ToLower(k)
		if _, dup := m[k]; dup {
			return fmt.Errorf("the key %q is there twice", k)
		}
		m[k] = v
	}
	f.m = m
	return nil
}

func (l *loader) optional(p string) []byte {
	raw, err := l.src.read(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		l.gap(p, err, true)
	}
	return raw
}

func (l *loader) aliases() {
	const p = streamsDir + "/graph-repos.yaml"
	raw := l.optional(p)
	if raw == nil {
		return
	}
	var d struct {
		Schema, Cell, Self string
		Repos              map[string]struct {
			Repo, Cell  string
			Unpublished bool
		}
	}
	err := yaml.Unmarshal(raw, &d)
	if err == nil && d.Schema != "graph-repos-v1" {
		err = fmt.Errorf("schema %q is not graph-repos-v1", d.Schema)
	}
	if err == nil && d.Cell == "" {
		err = errors.New("cell is empty")
	}
	if err != nil {
		l.gap(p, err, true)
		return
	}
	r := &l.t.Reg
	r.Cell, r.Self, r.Aliases = d.Cell, d.Self, map[string]Alias{}
	var published []string
	for a, e := range d.Repos {
		r.Aliases[a] = Alias{Repo: e.Repo, Cell: cmp.Or(e.Cell, d.Cell), Unpublished: e.Unpublished}
		if e.Repo != "" && !e.Unpublished {
			published = append(published, a)
		}
	}
	if r.Self == "" && len(published) == 1 {
		r.Self = published[0]
	}
}

func (l *loader) pins() {
	lines(l.optional(pinFile), func(_ int, b []byte) {
		text, note, _ := strings.Cut(string(b), "#")
		if f := strings.Fields(text); len(f) >= 2 {
			l.t.Reg.Pins = append(l.t.Reg.Pins, Pin{Artifact: f[0], Tag: f[1], Exempt: strings.Contains(note, "same-tag: exempt")})
		}
	})
}

func (l *loader) publication() {
	raw := l.optional(publicationFile)
	if raw == nil {
		return
	}
	var d struct{ Rows []Publication }
	if err := yaml.Unmarshal(raw, &d); err != nil {
		l.gap(publicationFile, err, true)
		return
	}
	l.t.Reg.Publication = append([]Publication{}, d.Rows...)
}

// notShown is why a repository is not opened that readers of this one may not know of.
const notShown = "nothing here says that readers of this repository may see it"

// siblings reads the boards of the repositories our briefs point at, when they are checked out next
// to this one. A repository nothing points at is not opened, and neither is one that the answer may not tell of.
func (t *Tree) siblings() {
	need := map[string]bool{}
	want := func(ref string) {
		if r, ok := ParseRef(ref); ok && r.Repo != "" && r.ID != "" && !t.ownAlias(r.Repo) {
			need[r.Repo] = true
		}
	}
	for _, s := range t.Streams {
		for _, b := range s.Briefs {
			for _, r := range slices.Concat(b.Depends, b.Unblocks) {
				want(r)
			}
			for _, e := range slices.Concat(b.Gates, b.Feathers) {
				want(e.Ref)
			}
		}
	}
	var names []string
	for a := range t.Reg.Aliases {
		names = append(names, a)
	}
	slices.Sort(names)
	got := make([]Alias, len(names))
	each(len(names), func(i int) {
		a := t.Reg.Aliases[names[i]]
		dir := filepath.Join(filepath.Dir(t.Root), path.Base(a.Repo))
		switch {
		case t.ownAlias(names[i]):
			a.Why = "this repository"
		case a.Repo == "":
			a.Why = "its name is not published"
		case !need[names[i]]:
			a.Why = "nothing here points at it"
		case a.Unpublished || t.keeps(a.Repo):
			a.Why = notShown
		default:
			if t.boards {
				b := BoardAt(dir) // before the read, so that a change during it shows too
				a.board = &b
			}
			a.beside(dir, t.Now)
		}
		got[i] = a
	})
	for i, n := range names {
		t.Reg.Aliases[n] = got[i]
	}
}

// beside reads the board of the checkout in dir.
func (a *Alias) beside(dir string, now time.Time) {
	s := newTree(dir, now)
	l := newLoader(&disk{root: dir}, s)
	if _, err := l.src.list("."); err != nil {
		a.Why = "no checkout at " + dir
	} else if err := l.board(); err != nil {
		a.Why = err.Error()
	} else if a.Streams, a.ByID, a.tree = s.Streams, s.ByID, s; a.Streams == nil {
		a.Why = "the checkout at " + dir + " has no streams"
	}
}

// NextTo is a repository of the register, read from its checkout next to this one, or nil and why not. One
// that readers of this repository may not know of is not opened, so that nothing here can tell of it, unless
// the answer stays on this computer.
func (t *Tree) NextTo(alias string) (*Tree, string) {
	t.Share()
	got := t.nextTo.get(alias, func() nextTo {
		a, ok := t.Reg.Aliases[alias]
		switch {
		case !ok:
			return nextTo{why: "it is not in docs/streams/graph-repos.yaml"}
		case a.Unpublished || a.Repo == "":
			return nextTo{why: "docs/streams/graph-repos.yaml does not publish which repository it is"}
		case t.keeps(a.Repo):
			return nextTo{why: notShown}
		case a.tree == nil:
			a.beside(filepath.Join(filepath.Dir(t.Root), path.Base(a.Repo)), t.Now)
		}
		switch s := a.tree; {
		case s == nil:
			return nextTo{why: "no checkout of it could be read next to this one"}
		case s.Reg.Cell != a.Cell || !strings.EqualFold(t.Reg.Aliases[s.Reg.Self].Repo, a.Repo):
			return nextTo{why: "its own docs/streams/graph-repos.yaml calls it something else"}
		default:
			s.Repo = a.Repo
			return nextTo{tree: s}
		}
	})
	return got.tree, got.why
}

type nextTo struct {
	tree *Tree
	why  string
}

// ownRepo works out which repository this is when origin does not say: the alias most briefs use
// for themselves.
func (t *Tree) ownRepo() string {
	if a, ok := t.Reg.Aliases[t.Reg.Self]; ok && a.Repo != "" {
		return a.Repo
	}
	votes, best := map[string]int{}, ""
	for _, s := range t.Streams {
		for _, b := range s.Briefs {
			if r, ok := ParseRef(b.Name); ok && r.Repo != "" {
				if votes[r.Repo]++; votes[r.Repo] > votes[best] {
					best = r.Repo
				}
			}
		}
	}
	return t.Reg.Aliases[best].Repo
}

// CommentRef reads the address of a comment on an issue or a pull request.
func CommentRef(url string) (repo string, number int, comment int64, ok bool) {
	rest, ok := strings.CutPrefix(url, "https://")
	if !ok {
		return "", 0, 0, false
	}
	_, rest, _ = strings.Cut(rest, "/")
	where, frag, _ := strings.Cut(rest, "#")
	id, isIssue := strings.CutPrefix(frag, "issuecomment-")
	if !isIssue {
		if id, ok = strings.CutPrefix(frag, "note_"); !ok {
			return "", 0, 0, false
		}
	}
	p := strings.Split(strings.Replace(where, "/-/", "/", 1), "/")
	n := len(p)
	if n < 4 || p[n-2] != "issues" && p[n-2] != "pull" && p[n-2] != "merge_requests" {
		return "", 0, 0, false
	}
	number, err1 := strconv.Atoi(p[n-1])
	comment, err2 := strconv.ParseInt(id, 10, 64)
	return strings.Join(p[:n-2], "/"), number, comment, err1 == nil && err2 == nil && number > 0 && comment > 0
}

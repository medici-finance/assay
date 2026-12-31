package tree

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/needs"
)

// Around are the checks of a brief before and after a landing.
type Around func(b *Brief, landed *Commit) (before, after []fact.Check, err error)

// ChecksAround are the checks of a brief before and after a landing, with their scripts, as history
// has them. Before is nil when the landing brought the brief.
func (t *Tree) ChecksAround(b *Brief, landed *Commit) (before, after []fact.Check, err error) {
	if t.around == nil {
		return nil, nil, errors.New("the history of the checks was not read")
	}
	return t.around(b, landed)
}

// Expect reads the pages that a brief had at these commits in one go. Whoever asks for one afterwards
// need not wait for git, and what cannot be read is said to them.
func (t *Tree) Expect(b *Brief, commits []string) {
	if t.expect != nil && len(commits) > 0 {
		t.expect(b, commits)
	}
}

// PageAt is the path that the page of a brief had at a commit, empty when it had none.
func (t *Tree) PageAt(b *Brief, c *Commit) (string, error) {
	if t.pageAt == nil {
		return "", errors.New("the history of the pages was not read")
	}
	return t.pageAt(b, c.Hash)
}

// WasHere names a file that says it is the page of a brief, by its id or its name, or that has the place
// of one, and that was on this branch at a landing or at any time before it, however it was written. An
// error means that nobody can tell. So is a file whose place the page took when it came later.
func (t *Tree) WasHere(b *Brief, landing *Commit) (string, error) {
	if t.wasHere == nil {
		return "", errors.New("the history of the pages was not read")
	}
	return t.wasHere(b, landing.Hash)
}

// WasHereBy replaces how WasHere reads.
func (t *Tree) WasHereBy(f func(b *Brief, landing string) (string, error)) { t.wasHere = f }

// Earlier reads the checks that a brief had on another page, with their scripts, and when that commit was
// made. No branch here need hold it. Clone is the folder of another repository, "" for this one, where the
// page has to be one of the brief. Whether the page of another repository is, nobody can read.
type Earlier func(b *Brief, clone, commit, page string) ([]fact.Check, time.Time, error)

// EarlierChecks calls it.
func (t *Tree) EarlierChecks(b *Brief, clone, commit, page string) ([]fact.Check, time.Time, error) {
	if t.earlier == nil {
		return nil, time.Time{}, errors.New("the history of the pages was not read")
	}
	return t.earlier(b, clone, commit, page)
}

// LandedWith: a commit is the landing or came to the default branch with it. A squash does not show that.
func (t *Tree) LandedWith(commit string, landing *Commit) bool {
	g := t.Landed()
	if g == nil {
		return false
	}
	c := g.ByHash[commit]
	return commit == landing.Hash || c != nil && g.Landing[c] == landing
}

// EarlierBy replaces how EarlierChecks reads.
func (t *Tree) EarlierBy(f Earlier) { t.earlier = f }

// AroundBy replaces how ChecksAround reads.
func (t *Tree) AroundBy(f Around) { t.around = f }

// besideName is a page by its directory and name, so that a stream may have been moved.
func besideName(p string) string { return path.Base(path.Dir(p)) + "/" + path.Base(p) }

// numbered is the stream and the number that a page has by its path, whatever title its name carries.
func numbered(p string) string {
	num, ok := fileNum(path.Base(p))
	if !ok {
		return ""
	}
	return path.Base(strings.TrimSuffix(path.Dir(p), "/done")) + "/" + strings.TrimLeft(num, "0")
}

// SamePage: by their paths these are pages of one brief, as before and after a move.
func SamePage(a, b string) bool { return numbered(a) != "" && numbered(a) == numbered(b) }

// pageNames are the paths at which the page of a brief may have been: the same number in the same stream,
// among the active streams or where it is now.
func (t *Tree) pageNames() func(*Brief) []string {
	read := sync.OnceValue(func() map[string][]string {
		out := map[string][]string{}
		for _, c := range t.Git.Commits {
			for _, files := range [][]string{c.Files, c.Net} {
				for _, f := range files {
					if k := numbered(f); k != "" && !slices.Contains(out[k], f) {
						out[k] = append(out[k], f)
					}
				}
			}
		}
		return out
	})
	return func(b *Brief) []string {
		out := []string{b.Path}
		for _, f := range read()[numbered(b.Path)] {
			root := path.Dir(path.Dir(strings.Replace(f, "/done/", "/", 1)))
			if f != b.Path && (root == streamsDir || strings.HasPrefix(b.Path, root+"/")) {
				out = append(out, f)
			}
		}
		return out
	}
}

// ownPage reads the one of these texts that was the page of the brief. A note that shares the name is
// none, as on the board of that day. Where two are left, or one with another id, the page is not found.
func ownPage(b *Brief, texts [][]byte, parse func([]byte) (front, string, error)) (own *front, body string, n int, err error) {
	for i, raw := range texts {
		if raw == nil {
			continue
		}
		f, text, err := parse(raw)
		if err == errNoFront || err == nil && !strings.HasPrefix(f.str("schema"), "brief-v") {
			continue
		}
		if id := f.str("id"); err != nil || own != nil || id != "" && b.UUID != "" && id != b.UUID {
			return nil, "", 0, err
		}
		own, body, n = &f, text, i
	}
	return own, body, n, nil
}

// pageBefore looks at the files themselves and not at what the loader made of them, since it passes over
// what it cannot read as a page. In what came after the landing it looks for one thing: a page that got
// its place here in exchange for another one was renamed, and nobody can tell what it was before.
func (t *Tree) pageBefore(cat *catFile, b *Brief, landing string) (string, error) {
	g, place := t.Landed(), numbered(b.Path)
	if g == nil || g.Err != nil || g.Shallow || place == "" || g.ByHash[landing] == nil {
		return "", errors.New("history does not say where the page of the brief was")
	}
	says := `^[ \t"']*brief[ \t"']*:[ \t"']*` + regexp.QuoteMeta(b.ID.Stream()) + "/0*" + regexp.QuoteMeta(strings.TrimLeft(b.ID.Num(), "0")) + "([^0-9]|$)"
	if b.UUID != "" {
		says += "|" + regexp.QuoteMeta(b.UUID)
	}
	said := regexp.MustCompile("(?im)" + says)
	came := map[*Commit][]*Commit{}
	for _, c := range g.Commits {
		in := cmp.Or(g.Landing[c], c)
		came[in] = append(came[in], c)
	}
	past := false
	for _, in := range slices.Backward(g.Chain()) {
		var pages []string // of any brief, that this landing touched
		here := ""
		if len(in.Parents) > 1 { // what only the merge itself did shows of nothing but the landing
			whole := *in
			whole.Files, came[in] = in.Net, append(slices.DeleteFunc(came[in], func(c *Commit) bool { return c == in }), &whole)
		}
		for _, c := range came[in] {
			var texts []string
			for _, f := range c.Files {
				n := numbered(f)
				if n == place && here == "" {
					here = f
				} else if n != "" {
					pages = append(pages, f)
				}
				if strings.EqualFold(path.Ext(f), ".md") {
					texts = append(texts, f)
				}
			}
			if past {
				continue
			}
			got, err := cat.at(c.Hash)(texts)
			if err != nil {
				return "", err
			}
			if i := slices.IndexFunc(got, said.Match); i >= 0 {
				return texts[i], nil
			}
		}
		if here != "" && !past {
			return here, nil
		} else if here != "" && len(in.Parents) > 0 {
			was, err := cat.at(in.Parents[0])(pages)
			if err != nil {
				return "", err
			}
			is, err := cat.at(in.Hash)(pages)
			for i := range is {
				if was[i] != nil && is[i] == nil {
					return pages[i], err
				}
			}
			return "", err
		}
		past = past || in.Hash == landing
	}
	return "", nil
}

func (t *Tree) checksAround(ctx context.Context) Around {
	t.names = t.pageNames()
	type asked struct {
		id             fact.ID
		path, uuid, at string // at a commit, or the texts there by their hashes
	}
	type decoded struct {
		checks  []fact.Check
		scripts bool // one of them runs one
		err     error
	}
	type text struct {
		f      *front
		body   string
		n      int
		err    error
		checks func() decoded
	}
	type page struct {
		*text
		name string
	}
	// Most changes of a page leave its fields and its checks as they were.
	type fields struct {
		front
		err error
	}
	var fronts memo[string, fields]
	parse := func(raw []byte) (front, string, error) {
		fm, body, err := split(string(raw))
		if err != nil {
			return parseFront(raw)
		}
		f := fronts.get(fm, func() (f fields) {
			f.front, _, f.err = parseFront(raw)
			return f
		})
		return f.front, body, f.err
	}
	var checks memo[string, []fact.Check]
	var ahead stock[asked, []object]
	var loose stock[string, []byte]
	var texts memo[asked, *text] // a page reads the same at most commits
	var pages memo[asked, page]
	pageOf := func(b *Brief, commit string) page {
		k := asked{b.ID, b.Path, b.UUID, commit}
		return pages.get(k, func() page {
			names := t.names(b)
			var got []object
			cat, err := t.cat()
			if known, ok := ahead.take(k); ok {
				got = known
			} else if err == nil {
				got, err = files(cat.info, commit, names)
			}
			if err != nil {
				return page{text: &text{err: err}}
			}
			k.at = ""
			for _, o := range got {
				k.at += o.hash + ","
			}
			x := texts.get(k, func() *text {
				x := &text{}
				raw := make([][]byte, len(got))
				for i, o := range got {
					if o.hash == "" {
						continue
					}
					if known, ok := loose.take(o.hash); ok {
						raw[i] = known
						continue
					}
					texts, err := cat.get([]string{o.hash})
					if err != nil {
						return &text{err: err}
					}
					raw[i] = texts[0].data
				}
				x.f, x.body, x.n, x.err = ownPage(b, raw, parse)
				x.checks = sync.OnceValue(func() (d decoded) {
					if v := x.f.m["checks"]; v != nil {
						d.checks, d.err = fact.DecodeChecks(v)
					} else {
						asked := legacy.AskedIn(x.body)
						d.checks = checks.get(asked, func() []fact.Check { return legacy.Checks(asked) })
					}
					d.scripts = runsScript(d.checks)
					return d
				})
				return x
			})
			if x.f == nil {
				return page{text: x}
			}
			return page{x, names[x.n]}
		})
	}
	t.expect = func(b *Brief, commits []string) {
		names := t.names(b)
		commits = slices.DeleteFunc(commits, func(c string) bool { return ahead.had(asked{b.ID, b.Path, b.UUID, c}) })
		var ask []string
		for _, c := range commits {
			ask = append(ask, at(c, names)...)
		}
		cat, err := t.cat()
		if err != nil {
			return
		}
		got, err := cat.info(ask)
		if err != nil && !errors.Is(err, errNoObject) {
			return
		}
		var fresh []string
		for i, c := range commits {
			objects := onlyFiles(got[i*len(names) : (i+1)*len(names)])
			ahead.put(asked{b.ID, b.Path, b.UUID, c}, objects)
			for _, o := range objects {
				if o.hash != "" && !slices.Contains(fresh, o.hash) {
					fresh = append(fresh, o.hash)
				}
			}
		}
		fresh = slices.DeleteFunc(fresh, loose.had)
		texts, err := cat.get(fresh)
		if err != nil {
			return
		}
		for i, h := range fresh {
			loose.put(h, texts[i].data)
		}
	}
	t.pageAt = func(b *Brief, commit string) (string, error) {
		p := pageOf(b, commit)
		return p.name, p.err
	}
	t.fieldsAt = func(b *Brief, commit string) (map[string]any, error) {
		p := pageOf(b, commit)
		if p.f == nil {
			return nil, p.err
		}
		return p.f.m, p.err
	}
	t.since = t.sinceLanding()
	type found struct {
		page string
		err  error
	}
	var pagesBefore memo[[2]string, found]
	t.wasHere = func(b *Brief, landing string) (string, error) {
		f := pagesBefore.get([2]string{landing, b.Path}, func() (f found) {
			cat, err := t.cat()
			if err != nil {
				return found{"", err}
			}
			f.page, f.err = t.pageBefore(cat, b, landing)
			return f
		})
		return f.page, f.err
	}
	checksOf := func(f *front, body string) ([]fact.Check, error) {
		if v := f.m["checks"]; v != nil {
			return fact.DecodeChecks(v)
		}
		return legacy.Checks(body), nil
	}
	var bound memo[asked, decoded] // to their scripts
	checksAt := func(b *Brief, commit string) ([]fact.Check, error) {
		p := pageOf(b, commit)
		if p.f == nil {
			return nil, p.err
		}
		d := p.checks()
		if d.scripts && d.err == nil {
			d = bound.get(asked{b.ID, b.Path, b.UUID, commit}, func() decoded {
				cat, err := t.cat()
				if err != nil {
					return decoded{nil, true, err}
				}
				checks, err := scripted(d.checks, cat.scriptsAt(commit))
				return decoded{checks, true, err}
			})
		}
		return slices.Clone(d.checks), d.err
	}
	t.earlier = func(b *Brief, clone, commit, name string) ([]fact.Check, time.Time, error) {
		cat, err := t.cat()
		if clone != "" {
			if cat, err = openCat(ctx, clone); err == nil {
				defer cat.close()
			}
		}
		if err != nil {
			return nil, time.Time{}, err
		}
		made, err := cat.madeAt(commit)
		if err != nil {
			return nil, made, err
		}
		texts, err := cat.at(commit)([]string{name})
		if err != nil {
			return nil, made, err
		}
		f, body, _, err := ownPage(b, texts, parseFront)
		switch {
		case err != nil:
			return nil, made, err
		case f == nil || numbered(name) == "":
			return nil, made, errors.New("it has no page of the brief there")
		case clone == "" && (b.UUID == "" || f.str("id") != b.UUID) && !slices.Contains(t.names(b), name):
			return nil, made, errors.New("nothing says that the page there is of this brief")
		}
		checks, err := checksOf(f, body)
		if err == nil && runsScript(checks) {
			checks, err = scripted(checks, cat.scriptsAt(commit))
		}
		return checks, made, err
	}
	return func(b *Brief, landed *Commit) (before, after []fact.Check, err error) {
		if len(landed.Parents) == 0 {
			return nil, nil, fmt.Errorf("the history stops at %s", landed.Hash[:min(9, len(landed.Hash))])
		}
		before, err1 := checksAt(b, landed.Parents[0])
		after, err2 := checksAt(b, landed.Hash)
		return before, after, errors.Join(err1, err2)
	}
}

// CheckEditors are the commits after a landing that made the checks of a brief what they are at the
// newest one: in each landing that changed them, those that touched its page or a script. It fails when
// some difference is in none of them. Where the page came to this repository after the landing, came
// is asked about the checks it came with, and those who brought it are among them.
func (t *Tree) CheckEditors(b *Brief, first *Commit, came func([]fact.Check) error) (out []*Commit, last string, err error) {
	g := t.Landed()
	if g == nil {
		return nil, "", errors.New("the history was not read")
	}
	touched := map[*Commit]bool{}
	for _, c := range t.pageCommits(b, true) {
		touched[cmp.Or(g.Landing[c], c)] = true
	}
	names := t.pagesOfBrief(b)
	such := func(f string) bool { return slices.Contains(names, f) || needs.RunsScript(f) }
	var with []*Commit                             // of the landings that changed them
	editors := func() ([]*Commit, string, error) { // a merge too, when it wrote some of that itself
		for _, w := range t.Works(with) {
			if w.Touches(such) && !slices.Contains(out, w.Commit) {
				out = append(out, w.Commit)
			}
		}
		return out, last, nil
	}
	var ahead []string
	for _, in := range g.Chain() {
		if in == first || touched[in] {
			ahead = append(append(ahead, in.Hash), in.Parents...)
		}
		if in == first {
			t.Expect(b, ahead)
			break
		}
	}
	then := ""
	for _, in := range g.Chain() {
		if in != first && !touched[in] {
			continue
		}
		before, after, err := t.ChecksAround(b, in)
		if err != nil {
			return nil, "", err
		}
		brought := came != nil && len(before) == 0 && len(after) > 0 && in != first
		if brought {
			if err := came(after); err != nil {
				return nil, "", err
			}
		} else if len(after) == 0 || len(before) == 0 && in != first {
			return nil, "", errors.New("the page of the brief was not found there, so who changed it before is not known")
		}
		was, is := fact.ChecksDigest(before), fact.ChecksDigest(after)
		if last == "" {
			last = is
		} else if is != then {
			return nil, "", errors.New("the checks changed in a commit that does not name their page")
		}
		if in == first {
			return editors()
		}
		if then = was; was == is {
			continue
		}
		with = append(with, t.touchers().with[in]...)
		if len(in.Parents) > 1 { // whoever merges can write something of their own
			theirs, _, err := t.ChecksAround(b, &Commit{Hash: in.Hash, Parents: in.Parents[1:]})
			if err != nil {
				return nil, "", err
			}
			if fact.ChecksDigest(theirs) != is {
				out = append(out, in)
			}
		}
		if brought {
			return editors()
		}
	}
	return nil, "", errors.New("the landing is not in the history that was read")
}

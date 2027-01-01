package tree

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
)

// Erased is an answer that did not pass, which a page or the log of a stream without records had
// once and has no more.
type Erased struct {
	fact.CheckResult             // with no id when it was about the whole brief
	Run              *fact.Event // that gave it
	Wrote, Gone      []*Commit   // who put it there, each time, and who took it away; none when that is not known
}

// In reports whether a brief tells of the run, with no better answer than it had.
func (x Erased) In(b *Brief) bool {
	return slices.ContainsFunc(b.Events, func(e fact.Event) bool { return says(&e, x.Run) })
}

// Erased are such answers of a brief, as the whole history has them.
func (t *Tree) Erased(b *Brief) ([]Erased, error) {
	if t.erased == nil {
		return nil, errors.New("the older versions of the brief were not read")
	}
	return t.erased(b)
}

// ErasedBy replaces how Erased reads.
func (t *Tree) ErasedBy(f func(*Brief) ([]Erased, error)) { t.erased = f }

// version is a file of a brief as a commit left it, or a landing by the merge button.
type version struct {
	file string
	by   *Commit
}

// filesOf are the versions of all pages and outcome records, the newest first, by what tells whose
// they are: for a page the name it has today, its directory and name, and its directory and number.
func (t *Tree) filesOf(lines *lineHistory) map[string][]version {
	own, out := strings.TrimSuffix(outcomeLog, ".jsonl")+"/", map[string][]version{}
	with := t.touchers().with
	for _, c := range t.Git.Commits {
		files := slices.Concat(c.Files, c.Net)
		if len(c.Parents) > 1 { // it may have dropped a record that came with it
			for _, x := range with[c] {
				for _, f := range x.Files {
					if strings.HasPrefix(f, own) && !slices.Contains(files, f) {
						files = append(files, f)
					}
				}
			}
		}
		for _, f := range files {
			var keys []string
			if rest, ok := strings.CutPrefix(f, own); ok {
				stream, name, _ := strings.Cut(rest, "/")
				num, _, _ := strings.Cut(name, "-")
				keys = []string{own + stream + "/" + num}
			} else if strings.HasPrefix(f, streamsDir+"/") || strings.HasPrefix(f, archiveDir+"/") {
				keys = pageKeys(cmp.Or(lines.now[f], f), f)
			}
			for _, k := range keys {
				out[k] = append(out[k], version{f, c})
			}
		}
	}
	return out
}

func pageKeys(today, f string) []string {
	keys := []string{today, besideName(f)}
	if num, ok := strings.CutPrefix(path.Base(f), "brief-"); ok {
		if end := strings.IndexAny(num, "-."); end > 0 {
			keys = append(keys, path.Base(path.Dir(f))+"#"+strings.TrimLeft(num[:end], "0"))
		}
	}
	return keys
}

func (t *Tree) erasedFrom(ctx context.Context) func(*Brief) ([]Erased, error) {
	var mu sync.Mutex
	var files map[string][]version
	age := map[*Commit]int{}
	return func(b *Brief) (out []Erased, err error) {
		mu.Lock()
		defer mu.Unlock()
		lines, err1 := t.owners()
		cat, err2 := t.cat()
		if err := errors.Join(err1, err2); err != nil {
			return nil, err
		}
		if files == nil {
			files = t.filesOf(lines)
			for i, c := range t.Git.Commits {
				age[c] = i
			}
		}
		newest := func(cs []*Commit) []*Commit {
			slices.SortStableFunc(cs, func(a, b *Commit) int { return age[a] - age[b] })
			return slices.Compact(cs)
		}
		note := func(in legacy.Input, x Erased, names []string) {
			in.ID, in.Path, in.Now = b.ID, b.Path, t.Now
			_, events, _ := legacy.Facts(in)
			for i := range events {
				e, x := &events[i], x
				if x.Run = e; e.Kind != fact.KRun || e.Run == nil || x.In(b) {
					continue
				}
				for _, l := range e.Lines {
					for _, f := range names {
						w, g := lines.wrote[f][l], lines.gone[f][l]
						if len(w) > 0 && len(g) > 0 && age[g[0]] < age[w[0]] {
							x.Wrote, x.Gone = append(x.Wrote, w...), append(x.Gone, g[0])
						}
					}
				}
				x.Wrote, x.Gone = newest(x.Wrote), newest(x.Gone)
				for _, r := range refusals(e.Run) {
					if x.CheckResult = r; !slices.ContainsFunc(out, func(o Erased) bool {
						return o.ID == r.ID && o.Hash == r.Hash && o.Result == r.Result && slices.Equal(o.Wrote, x.Wrote) && slices.Equal(o.Gone, x.Gone)
					}) {
						out = append(out, x)
					}
				}
			}
		}
		record := func(l string, x Erased) {
			var o struct{ Brief string }
			if json.Unmarshal([]byte(l), &o) == nil && plainRef(o.Brief) == string(b.ID) {
				note(legacy.Input{Outcomes: []legacy.Outcome{{Src: outcomeLog, Raw: json.RawMessage(l)}}}, x, nil)
			}
		}
		for l, gone := range lines.gone[outcomeLog] {
			record(l, Erased{Wrote: slices.Clone(lines.wrote[outcomeLog][l]), Gone: gone[:1:1]})
		}
		read := func(v version) (*object, error) {
			o, err := cat.get([]string{v.by.Hash + ":./" + v.file})
			if errors.Is(err, errNoObject) {
				return nil, nil
			} else if err != nil {
				return nil, err
			}
			return &o[0], nil
		}

		with := func(in *Commit) []*Commit { // a merge in an open change stands for itself
			if all := t.touchers().with[in]; all != nil {
				return slices.Clone(all)
			}
			return []*Commit{in}
		}
		last, wrote, text := map[string]*Commit{}, map[[2]string][]*Commit{}, map[[2]string]string{}
		var merged []version                                               // what no commit wrote shows only of them
		held, texts := map[version]*object{}, map[string]map[string]bool{} // what they left, and by file each text it ever had
		for _, v := range files[strings.TrimSuffix(outcomeLog, ".jsonl")+"/"+string(b.ID)] {
			o, err := read(v)
			if err != nil {
				return nil, err
			}
			if texts[v.file] == nil {
				texts[v.file] = map[string]bool{}
			}
			if o != nil {
				texts[v.file][o.hash] = true
			}
			if len(v.by.Parents) > 1 {
				merged, held[v] = append(merged, v), o
				continue
			}
			if last[v.file] == nil {
				last[v.file] = v.by
			}
			if o != nil {
				k := [2]string{v.file, o.hash}
				wrote[k], text[k] = append(wrote[k], v.by), string(o.data)
			}
		}
		single := maps.Clone(wrote) // by a commit that is no merge
		for _, v := range merged {
			o := held[v]
			if o != nil && len(texts[v.file]) == 1 && single[[2]string{v.file, o.hash}] != nil {
				continue // it left the only text that this file ever had, so it took nothing away
			}
			var own []*Commit // the merges of that landing that did it themselves
			for _, w := range t.Works(slices.DeleteFunc(with(v.by), func(c *Commit) bool { return len(c.Parents) < 2 })) {
				if w.Touches(func(f string) bool { return f == v.file }) {
					own = append(own, w.Commit)
				}
			}
			if o != nil {
				if k := [2]string{v.file, o.hash}; single[k] == nil { // each merge that wrote it; of both sides together nobody is the writer
					wrote[k], text[k] = append(wrote[k], own...), string(o.data)
				}
			}
			if by := last[v.file]; own != nil && (by == nil || age[own[0]] < age[by]) {
				last[v.file] = own[0]
			}
		}
		for k, by := range wrote {
			x := Erased{Wrote: by}
			if took := last[k[0]]; took != nil {
				x.Gone = []*Commit{took}
			}
			record(text[k], x)
		}

		var pages []version
		names := []string{b.Path}
		for _, k := range pageKeys(b.Path, b.Path) {
			for _, v := range files[k] {
				if !slices.Contains(pages, v) {
					pages, names = append(pages, v), append(names, cmp.Or(lines.now[v.file], v.file))
				}
			}
		}
		slices.Sort(names)
		names = slices.Compact(names)
		seen := map[string]bool{}
		for _, v := range pages {
			o, err := read(v)
			if err != nil {
				return nil, err
			} else if o == nil || seen[o.hash] {
				continue
			}
			seen[o.hash] = true
			if front, body, err := parseFront([]byte(strings.ReplaceAll(string(o.data), "\r\n", "\n"))); err == nil {
				note(legacy.Input{Meta: front.m, Body: body}, Erased{}, names)
			}
		}
		return out, nil
	}
}

// refusals are the answers of a run that are no pass, or its verdict when that is bad and none of them says why.
func refusals(r *fact.Run) []fact.CheckResult {
	out := slices.DeleteFunc(slices.Clone(r.Checks), func(o fact.CheckResult) bool { return o.Result == fact.Pass })
	if len(out) == 0 && (r.Verdict == fact.Fail || r.Verdict == fact.Held) {
		out = []fact.CheckResult{{Result: r.Verdict}}
	}
	return out
}

// says compares only the day, because a page gives no more.
func says(now, was *fact.Event) bool {
	const day = 24 * time.Hour
	n := min(len(now.Commit), len(was.Commit))
	if now.Kind != fact.KRun || now.Run == nil || !now.At.Truncate(day).Equal(was.At.Truncate(day)) || now.Commit[:n] != was.Commit[:n] {
		return false
	}
	have := refusals(now.Run)
	return !slices.ContainsFunc(refusals(was.Run), func(r fact.CheckResult) bool {
		return !slices.ContainsFunc(have, func(o fact.CheckResult) bool { return r.ID == "" || o.ID == r.ID || o.Hash == r.Hash })
	})
}

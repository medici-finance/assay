package convert

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/needs"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
	"gopkg.in/yaml.v3"
)

// Rewrite is what was written, and reviewed, for one old check that no machine could judge. Src is
// the row it was written from: when the brief has another one by now, the entry is about nothing.
type Rewrite struct {
	Brief     fact.ID       `json:"brief"`
	ID        string        `json:"id"`
	Src       string        `json:"src"`
	Do        string        `json:"do"` // expect, command, person, split, merged, withdraw, waits, stuck, add, edit, ruling, issue
	Class     string        `json:"class"`
	Run       string        `json:"run"`
	Expect    []fact.Expect `json:"expect"`
	Why       string        `json:"why"`
	Unmatched []string      `json:"unmatched"`
	Look      string        `json:"look"` // what a person looks at
	Env       place         `json:"env"`
	Target    string        `json:"target"` // the one installation its command runs on
	Text      string        `json:"text"`   // of a part, or of a new check
	Parts     []Rewrite     `json:"parts"`
	Note      string        `json:"note"`
	Tags      []string      `json:"tags"`  // more than the row has; one this format does not know is only counted
	Needs     []string      `json:"needs"` // more than the conversion reads out of the command
	Repos     []string      `json:"repos"` // the same
	Timeout   string        `json:"timeout"`
	Waits     string        `json:"waits"`       // what a builder has to do before the check can say anything
	Into      string        `json:"merged_into"` // the check of the brief that asks this one's questions now
	Private   bool          `json:"private"`     // its text is neutral on purpose; the words behind it are told nowhere

	Planted string   `json:"planted"`   // which planted faults its command runs into, when the result does not say so
	Faults  []string `json:"faults_of"` // of a new check: the checks whose planted faults it asks for
	Later   bool     `json:"next"`      // it asks more of a check, and takes no pass from a verified brief

	Wrong string          `json:"was_wrong"`       // why the old check could not do its work
	Edit  Edits           `json:"brief_edit"`      // what the brief itself has to say for the check to pass
	Issue int             `json:"issue"`           // of a ruling or an issue: the decision issue of the brief
	Link  string          `json:"link"`            // and the person's comment on it
	File  string          `json:"file"`            // of an edit: the page it is about, when that is not the brief
	By    int             `json:"decision"`        // the number of the owner's decision that it carries out
	Next  json.RawMessage `json:"successors"`      // for the reader: where the questions of a rewritten brief went
	Asks  bool            `json:"waits_for_owner"` // it is a proposal, and the old check stands

	Repair  string `json:"repair"`     // what was wrong with the check that it repairs
	Instead string `json:"instead_of"` // of a repair: the list whose entry for the same check it replaces on purpose

	list, review string
	nr           int    // its place in all the lists
	from         string // the check of the brief that a part comes from
	verdict      string // of its reader
}

// stopped: nothing of the entry is applied, neither its check nor its words. A verdict that this
// program does not know stops it too.
func (e Rewrite) stopped() (why string) {
	switch {
	case e.verdict == "hold":
		return "its reviewer holds it back"
	case e.verdict != "" && e.verdict != "ok" && e.verdict != "fixed":
		return "its reviewer refused it"
	case e.Asks:
		return "its owner has to agree first"
	}
	return ""
}

// Edits are changes to the words of a brief. One without old words is an instruction for a person.
type Edits []Edit

type Edit struct {
	Old string `json:"old"` // words that stand in the brief once
	New string `json:"new"` // what takes their place
}

func (e *Edits) UnmarshalJSON(raw []byte) error {
	var words string
	if json.Unmarshal(raw, &words) == nil {
		if *e = nil; words != "" {
			*e = Edits{{New: words}}
		}
		return nil
	}
	return json.Unmarshal(raw, (*[]Edit)(e))
}

// place is an env as a check has it, or a list of the variables its command needs.
type place string

func (p *place) UnmarshalJSON(raw []byte) error {
	var names []string
	if json.Unmarshal(raw, &names) != nil {
		return json.Unmarshal(raw, (*string)(p))
	}
	// a login comes with the need for a forge, which is read out of the command
	switch names = slices.DeleteFunc(names, func(n string) bool { return slices.Contains(needs.ForgeLogins, n) || needs.Delivery(n) }); {
	case len(names) == 1 && strings.Contains(names[0], ":"):
		*p = place(names[0])
	case slices.Equal(names, []string{postgres}):
		*p = "service:disposable-postgres:" + postgres // the address of that service
	case len(names) > 0:
		*p = place("host::" + strings.Join(names, ","))
	}
	return nil
}

// tags are the format's words for two that the lists use. What an env-bound check needs is read
// out of its command.
var tags = map[string]string{"fail-first": "risk-bearing", "env-bound": ""}

// ReadChecks reads a list of Rewrite, and what a second reader said of each entry. arg is
// LIST or LIST=REVIEW,REVIEW; of two verdicts on one entry the later file's counts.
func ReadChecks(arg string) (out []Rewrite, err error) {
	file, reviews, _ := strings.Cut(arg, "=")
	list, err := readJSON(file, &out, true)
	if err != nil {
		return nil, err
	}
	type key struct {
		brief fact.ID
		id    string
	}
	type said struct {
		Brief   fact.ID  `json:"brief"`
		ID      string   `json:"id"`
		Verdict string   `json:"verdict"`
		Entry   *Rewrite `json:"entry"` // how the reader mended it
		file    string
	}
	of := map[key]said{}
	for _, r := range strings.FieldsFunc(reviews, func(c rune) bool { return c == ',' }) {
		var all []said
		name, err := readJSON(r, &all, false)
		if err != nil {
			return nil, err
		}
		for _, v := range all {
			v.file = name
			of[key{v.Brief, v.ID}] = v
		}
	}
	for i := range out {
		do := out[i].Do
		v, ok := of[key{out[i].Brief, out[i].ID}]
		if ok && v.Verdict == "fixed" && v.Entry != nil {
			if v.Entry.Brief != out[i].Brief || v.Entry.ID != out[i].ID {
				return nil, fmt.Errorf("%s: the entry for %s check %s is about another check", reviews, out[i].Brief, out[i].ID)
			}
			was := out[i]
			out[i] = *v.Entry
			out[i].Private, out[i].By = out[i].Private || was.Private, cmp.Or(out[i].By, was.By)
			out[i].Repair, out[i].Instead = cmp.Or(out[i].Repair, was.Repair), cmp.Or(out[i].Instead, was.Instead)
		}
		out[i].list, out[i].review = list, v.file
		if ok {
			out[i].verdict = cmp.Or(v.Verdict, "none")
		}
		if out[i].Do == "withdraw" && do != "withdraw" {
			out[i].verdict = "" // the reader's own idea, which nobody else has read
		}
	}
	return out, nil
}

// readJSON names what it read by the file's name and digest.
func readJSON(file string, into any, strict bool) (name string, err error) {
	if !fact.NamesList(filepath.Base(file)) {
		return "", fmt.Errorf("%s: the records name this file, so give it a name of small letters, digits and dashes that ends in .json", file)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if strict {
		d.DisallowUnknownFields()
	}
	if err := d.Decode(into); err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}
	return fmt.Sprintf("%s sha256:%x", filepath.Base(file), sha256.Sum256(raw)), nil
}

// rewrite puts the list into the checks of the briefs, each change with an event. Of several
// entries for one check the last that fits counts. What does not fit changes nothing and is listed.
func rewrite(t *tree.Tree, list []Rewrite, rep *Report) (texts map[string]string, err error) {
	texts = map[string]string{}
	work := map[*tree.Brief]*draft{}
	type key struct {
		b  *tree.Brief
		id string
	}
	var order []key
	of := map[key][]Rewrite{}
	var words []Rewrite
	type result struct {
		Rewrite
		fate string
	}
	var results []result
	refuse := func(e Rewrite, why string) {
		rep.leave(e, why)
		if kind := map[string]string{"edit": kindEdits, "ruling": kindRulings, "issue": kindRulings}[e.Do]; kind != "" {
			rep.list(kind, string(e.Brief)+" "+e.ID, notApplied, nil)
		} else if !slices.ContainsFunc(results, func(r result) bool { return r.Brief == e.Brief && r.ID == e.ID }) {
			results = append(results, result{e, notApplied})
		}
	}
	for i, e := range list {
		e.nr = i + 1
		if e.Private {
			e.Why, e.Wrong, e.Look, e.Note, e.Edit = "", "", "", "", nil
			if e.Repair != "" {
				e.Repair = "For a reason that is not told here"
			}
		}
		b := t.ByID[e.Brief]
		if b == nil || b.Path == "" || b.Stream == nil || b.Stream.Native {
			refuse(e, "there is no such brief to convert")
			continue
		}
		if work[b] == nil {
			raw, err := os.ReadFile(filepath.Join(t.Root, b.Path))
			if err != nil {
				return nil, err
			}
			texts[b.Path] = string(raw)
			work[b] = &draft{Brief: b, was: b.Checks, now: slices.Clone(b.Checks), by: map[string]Rewrite{}, gone: map[string]Rewrite{},
				lines: strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")}
		}
		if e.Do == "edit" && e.stopped() != "" {
			if later := slices.IndexFunc(list[i+1:], func(o Rewrite) bool {
				return o.Do == "edit" && o.Brief == e.Brief && o.ID == e.ID && o.File == e.File && o.stopped() == ""
			}); later >= 0 {
				rep.Replaced = append(rep.Replaced, fmt.Sprintf("%s edit for %s: %s instead of %s", e.Brief, e.ID, list[i+1+later].list, e.list))
				rep.list(kindEdits, string(e.Brief)+" "+e.ID, settled, nil)
				continue
			}
		}
		if e.stopped() == "" && (e.Repair != "" || e.Instead != "") {
			if err := e.onPurpose(list[:i]); err != nil {
				return nil, err
			}
		}
		if why := e.stopped(); why != "" && (e.Do == "edit" || e.Do == "ruling" || e.Do == "issue") {
			refuse(e, why)
			continue
		}
		if e.Do == "edit" {
			words = append(words, e)
			continue
		}
		if e.Do == "ruling" || e.Do == "issue" {
			if next, why := e.ruling(t.Repo, b, texts[b.Path]); why != "" {
				refuse(e, why)
			} else {
				texts[b.Path] = next
				rep.list(kindRulings, string(e.Brief)+" "+e.ID, "", hasRuling(e))
				if e.Do == "issue" {
					rep.Asked = append(rep.Asked, fmt.Sprintf("%s names issue %d as its decision issue", e.Brief, e.Issue))
				} else {
					rep.Linked = append(rep.Linked, fmt.Sprintf("%s: %s", e.Brief, e.Link))
				}
			}
			continue
		}
		if native(b) {
			refuse(e, "the brief has its checks in the frontmatter already")
			continue
		}
		k := key{b, e.ID}
		if of[k] == nil {
			order = append(order, k)
		}
		of[k] = append(of[k], e)
	}
	for _, k := range order {
		d, done, stuck, is := work[k.b], false, false, result{of[k][0], notApplied}
		for _, e := range slices.Backward(of[k]) {
			why := e.stopped()
			switch {
			case e.nr < d.by[e.ID].nr:
				continue // the check it is about was itself made by a later entry
			case e.Do == "stuck":
				stuck = true
				continue
			case why != "":
			case d.settled(e, false):
				rep.settle(e, d.State.Status)
				is.fate = settled
				continue
			case d.State.Status == fact.Verified && (e.Later || e.Do == "add" && len(e.Faults) > 0):
				if e.Do == "add" {
					if _, why = e.added(d.Brief, d.now, d.lines); why != "" {
						rep.leave(e, why)
						continue
					}
				}
				d.next = append(d.next, e)
				rep.Next = append(rep.Next, fmt.Sprintf("%s check %s", e.Brief, e.ID))
				is.fate = settled
				continue
			case slices.ContainsFunc(append(slices.Clone(e.Parts), e), func(p Rewrite) bool { return slices.ContainsFunc(p.Repos, t.InPlaceOf) }):
				why = "it reads a repository that would stand where this one does"
			case e.Do == "add":
				why = d.add(e)
			default:
				why = d.change(e, of[key{k.b, e.Into}])
			}
			if done = why == ""; done {
				is = result{e, ""}
				for _, o := range of[k] {
					if o.nr < e.nr && o.list != e.list {
						rep.Replaced = append(rep.Replaced, fmt.Sprintf("%s check %s: %s instead of %s", e.Brief, e.ID, e.list, o.list))
					}
				}
				rep.took(e)
				if e.Do == "withdraw" {
					rep.Dropped = append(rep.Dropped, fmt.Sprintf("%s check %s, whose last result was: %s", e.Brief, e.ID, d.State.Result[e.ID].Result))
				}
				if e.Do == "waits" {
					rep.Waiting = append(rep.Waiting, fmt.Sprintf("%s check %s: %s", e.Brief, e.ID, strings.TrimSpace(e.Waits)))
				}
				if e.Do != "add" && !slices.ContainsFunc(words, func(o Rewrite) bool { return o.Brief == e.Brief && o.ID == e.ID }) {
					words = append(words, e)
				}
				break
			}
			if d.settled(e, why == noRow) && e.stopped() == "" {
				rep.settle(e, d.State.Status)
				is.fate = settled
				continue
			}
			rep.leave(e, why)
		}
		if stuck && !done && !d.settled(Rewrite{}, false) {
			rep.Stuck++
		}
		if stuck && !done && is.fate == notApplied {
			is.fate = nobodyKnows
		}
		results = append(results, is)
	}
	for _, e := range words {
		file, apply := t.ByID[e.Brief].Path, Edit.apply
		if e.File != "" {
			if why := e.page(t, texts); why != "" {
				refuse(e, why)
				continue
			}
			file, apply = e.File, Edit.applyPage
		}
		fate := ""
		for _, x := range e.Edit {
			next, why := apply(x, texts[file])
			switch {
			case x.Old == "" && x.New != "":
				rep.Edits = append(rep.Edits, fmt.Sprintf("%s, for check %s: %s", e.Brief, e.ID, x.New))
			case e.Do != "edit" && e.Src != "" && x.Old == e.Src:
				// The row itself: the check it became says it now.
			case why != "" && work[t.ByID[e.Brief]].settled(e, false):
				rep.settle(e, t.ByID[e.Brief].State.Status)
				fate = settled
			case why != "":
				rep.Left = append(rep.Left, fmt.Sprintf("%s edit for %s: %s", e.Brief, e.ID, why))
				fate = notApplied
			default:
				if texts[file] = next; e.Do == "edit" {
					rep.decided(e, file)
				}
				rep.Edited = append(rep.Edited, fmt.Sprintf("%s, for %s: %q is now %q", e.Brief, e.ID, x.Old, x.New))
			}
		}
		if e.Do == "edit" {
			rep.list(kindEdits, string(e.Brief)+" "+e.ID, fate, hasWords(file, e.Edit, texts))
		}
	}
	for _, k := range order {
		if d := work[k.b]; d.gone[k.id].Do == "merged" && len(d.made(k.id)) == 0 {
			return nil, fmt.Errorf("%s check %s was merged into %s, and nothing rewrote that one: its questions would be lost; repair one of the entries", k.b.ID, k.id, d.gone[k.id].Into)
		}
	}
	for _, d := range work {
		if d.now, err = t.Scripted(d.now); err != nil {
			return nil, err
		}
		if d.State.Status != fact.Done && d.State.Status != fact.Withdrawn {
			rep.Unplanted = append(rep.Unplanted, d.unplanted()...)
		}
		d.finish(latest(t, d.Brief))
		if s := d.withdrawn() + d.later(); s != "" {
			texts[d.Path] = strings.TrimRight(texts[d.Path], "\n") + "\n" + s
		}
	}
	rep.inWords = func() { rep.Words, rep.WordsLater = onlyWords(t, work, rep.readings) }
	for _, r := range results {
		var ids []string
		b := t.ByID[r.Brief]
		if d := work[b]; r.fate == "" {
			for id, e := range d.by {
				if (e.ID == r.ID || e.from == r.ID) && d.at(id) >= 0 {
					ids = append(ids, id)
				}
			}
		}
		rep.list(kindChecks, string(r.Brief)+" "+r.ID, r.fate, hasChecks(b, r.Rewrite, ids))
	}
	return texts, nil
}

func (r *Report) settle(e Rewrite, s fact.Status) {
	if l := fmt.Sprintf("%s check %s: the brief is %s", e.Brief, e.ID, s); !slices.Contains(r.Settled, l) {
		r.Settled = append(r.Settled, l)
	}
}

func (r *Report) leave(e Rewrite, why string) {
	r.Left = append(r.Left, fmt.Sprintf("%s check %s: %s", e.Brief, e.ID, why))
}

// decided lists what was changed on a decision of the owner, once for each check or page.
func (r *Report) decided(e Rewrite, what string) {
	l := fmt.Sprintf("%s %s: %s", e.Brief, what, strings.TrimSpace(e.Why))
	if e.By > 0 && !slices.Contains(r.Decided[e.By], l) {
		r.Decided[e.By] = append(r.Decided[e.By], l)
	}
}

// onPurpose: a repair takes the place of an entry of an earlier list only when it names that list, so
// that of two texts for one check neither wins without anybody having chosen.
func (e Rewrite) onPurpose(before []Rewrite) error {
	had, ids := "", e.ids()
	for _, o := range before {
		if o.Brief == e.Brief && o.Do != "edit" && o.stopped() == "" && slices.ContainsFunc(o.ids(), func(id string) bool { return slices.Contains(ids, id) }) {
			had, _, _ = strings.Cut(o.list, " ")
		}
	}
	switch had = strings.TrimSuffix(had, ".json"); {
	case e.Repair == "":
		return fmt.Errorf("%s check %s names a list under instead_of, and says nothing under repair; say there what was wrong with the check", e.Brief, e.ID)
	case had == e.Instead:
		return nil
	case had == "":
		return fmt.Errorf("%s check %s is repaired instead of an entry of %s, which has none; take instead_of out", e.Brief, e.ID, e.Instead)
	}
	return fmt.Errorf("%s check %s is repaired, and the list %s has another text for it; put %s under instead_of, or take one of the two out", e.Brief, e.ID, had, had)
}

// ids are the check that the entry is about, and those it makes of it.
func (e Rewrite) ids() []string {
	ids := []string{e.ID}
	for _, p := range e.Parts {
		ids = append(ids, p.ID)
	}
	return ids
}

func (r *Report) took(e Rewrite) {
	if e.Repair != "" {
		r.Repaired[e.Repair] = append(r.Repaired[e.Repair], strings.TrimSuffix(fmt.Sprintf("%s check %s: %s", e.Brief, e.ID, e.Why), ": "))
	}
	r.decided(e, "check "+e.ID)
	if e.Do == "add" {
		r.Added++
	} else if e.Do != "withdraw" {
		r.Rewritten++
	}
	if e.review == "" {
		r.Unread++
	}
	for _, p := range append(slices.Clone(e.Parts), e) {
		for _, t := range p.Tags {
			if _, ok := tags[t]; !ok && !slices.Contains(legacy.Obligations(), t) {
				r.Tags[t]++
			}
		}
	}
}

// draft is a brief whose checks are being rewritten.
type draft struct {
	*tree.Brief
	was, now []fact.Check
	by, gone map[string]Rewrite // by check: the entry that made it, or that took it away
	next     []Rewrite          // what only the next verification asks
	lines    []string
}

func (d *draft) at(id string) int {
	return slices.IndexFunc(d.now, func(c fact.Check) bool { return c.ID == id })
}

// made gives the checks that ask the questions of the old check id now, as an entry wrote them.
func (d *draft) made(id string) (out []fact.Check) {
	part := false // the check that took the questions over may be a part of another
	for ; d.gone[id].Do == "merged"; part = true {
		id = d.gone[id].Into
	}
	for _, c := range d.now {
		if e, ok := d.by[c.ID]; ok && e.Do != "add" && (e.from == id || c.ID == id && (part || e.from == "")) {
			out = append(out, c)
		}
	}
	return out
}

func (d *draft) add(e Rewrite) (why string) {
	c, why := e.added(d.Brief, d.now, d.lines)
	if why == "" {
		e.Why = cmp.Or(strings.TrimSpace(e.Why), "The brief asks this of its reader, and until now no check did.")
		d.now, d.by[c.ID] = append(d.now, c), e
	}
	return why
}

const noRow = "the brief no longer has the row it was written from"

// settled: the brief needs nothing of an entry any more. A finished brief keeps the answers it was
// finished on, unless the owner decided the change; a verified one, a row that was changed and passed.
// That a check waits for a builder is said of every brief whose work is there.
func (d *draft) settled(e Rewrite, moved bool) bool {
	if e.Do == "waits" {
		return d.State.Status == fact.Withdrawn
	}
	switch d.State.Status {
	case fact.Done, fact.Withdrawn:
		return e.By == 0
	case fact.Verified:
		return moved && d.at(e.ID) >= 0 && d.State.Result[e.ID].Result == fact.Pass
	}
	return false
}

// change puts e's checks in the place of the one it names; into are the entries for the check that
// takes over the questions of a merged one.
func (d *draft) change(e Rewrite, into []Rewrite) (why string) {
	i := d.at(e.ID)
	if i < 0 || e.Src == "" {
		return noRow
	}
	if !slices.Contains(d.lines, e.Src) {
		stated := false
		if !slices.ContainsFunc(d.lines, func(l string) (same bool) { same, stated = legacy.SameRow(e.Src, l); return same }) {
			return noRow
		}
		if stated && slices.ContainsFunc(append(slices.Clone(e.Parts), e), func(p Rewrite) bool { return p.Class != "" && p.Class != d.now[i].Class }) {
			return "its row states the class " + d.now[i].Class + " by now, and the entry another"
		}
	}
	var next []fact.Check
	if e.Do == "merged" {
		if e.Into == e.ID || d.at(e.Into) < 0 || !slices.ContainsFunc(into, func(o Rewrite) bool { return o.Run != "" && o.stopped() == "" }) {
			return "no rewritten check takes its questions over"
		}
		e.Why = "Check " + e.Into + " asks its questions now. " + e.Why
	} else if e.Do == "withdraw" {
		if why := d.keeps(e); why != "" {
			return why
		}
		e.Why = "Withdrawn. " + strings.TrimSpace(e.Why)
	} else if next, why = e.apply(d.now[i], d.person(e.ID)); why != "" {
		return why
	}
	for _, c := range next {
		if c.ID != e.ID && d.at(c.ID) >= 0 {
			return "there is a check " + c.ID + " already"
		}
	}
	d.now = slices.Replace(d.now, i, i+1, next...)
	made := d.by[e.ID]
	delete(d.by, e.ID)
	for _, c := range next {
		d.by[c.ID] = e
		if made.from != "" || c.ID != e.ID {
			e := e
			e.from = cmp.Or(made.from, e.ID)
			d.by[c.ID] = e
		}
	}
	if d.at(e.ID) < 0 {
		e.from = made.from
		d.gone[e.ID] = e
	}
	return ""
}

// keeps says why the check of e may not be withdrawn. Without it the brief asks for less, so somebody
// besides its author has to have read why.
func (d *draft) keeps(e Rewrite) string {
	switch {
	case strings.TrimSpace(e.Why) == "":
		return "it does not say why the check is withdrawn"
	case e.verdict == "":
		return "nobody else has read why the check is withdrawn"
	case d.person(e.ID):
		return "a person judges it, and that may not change here"
	case d.by[e.ID].from != "":
		return "it is a part that an entry of the lists made: change that entry"
	case slices.ContainsFunc(slices.Collect(maps.Values(d.gone)), func(o Rewrite) bool { return o.Do == "merged" && o.Into == e.ID }):
		return "it asks the questions of another check too"
	case len(d.now) == 1:
		return "it is the last check of the brief: withdraw the brief, or say what else shows that its work is done"
	}
	return ""
}

// withdrawn is what the page says of the checks that were withdrawn. Their rows are in its records.
func (d *draft) withdrawn() string {
	out := ""
	for _, c := range d.was {
		if e, ok := d.gone[c.ID]; ok && e.Do == "withdraw" {
			out += "- **Check " + c.ID + ":** " + strings.Join(strings.Fields(strings.TrimPrefix(e.Why, "Withdrawn. ")), " ") + "\n"
		}
	}
	if out == "" {
		return ""
	}
	return "\n## Withdrawn checks\n\nNobody has to do these any more, and none of them holds the brief up. What they last answered stays in its records.\n\n" + out
}

// later is what the page says of the questions that came after the brief was verified. Its passes stay.
func (d *draft) later() string {
	if len(d.next) == 0 {
		return ""
	}
	out := "\n## For the next verification\n\nThis brief was verified before these were asked, and its passes stand. Whoever verifies it again answers them too.\n\n"
	for _, e := range d.next {
		what := e.Text
		if e.Run != "" {
			what = "run ``" + e.Run + "``"
			for _, x := range e.Expect {
				what += ", " + x.Kind + " " + x.Op + " ``" + x.Value + "``"
			}
			what += ". " + e.Why
		}
		out += "- **Check " + e.ID + ":** " + strings.Join(strings.Fields(what), " ") + "\n"
	}
	return out
}

// person: the brief itself gives the check to a person, or the check it was split from.
func (d *draft) person(id string) bool {
	id = cmp.Or(d.by[id].from, id)
	return slices.ContainsFunc(d.was, func(c fact.Check) bool { return c.ID == id && c.Class == "human" })
}

// finish writes one event for every check that is not what it was.
func (d *draft) finish(at time.Time) {
	old, asked := map[string]string{}, map[string]string{}
	for _, c := range d.was {
		old[c.ID], asked[c.ID] = c.Hash(), fact.ChecksDigest([]fact.Check{c})
	}
	d.Events = slices.Clone(d.Events)
	say := func(e Rewrite, c fact.CheckChange) {
		if e.Wrong != "" {
			e.Why = "The old check was wrong: " + e.Wrong + " " + e.Why
		}
		for _, id := range slices.Sorted(maps.Keys(d.gone)) {
			if part := d.gone[id]; part.from == c.Check {
				e.Why += " Of its part " + id + ": " + part.Why // no record knows the part itself
			}
		}
		d.Events = append(d.Events, changed(d.Brief, at, e, c))
	}
	for _, c := range d.now {
		if e, ok := d.by[c.ID]; ok && asked[c.ID] != fact.ChecksDigest([]fact.Check{c}) {
			say(e, fact.CheckChange{Check: c.ID, Old: old[c.ID], New: c.Hash()})
		}
	}
	for _, c := range d.was {
		if d.at(c.ID) < 0 {
			say(d.gone[c.ID], fact.CheckChange{Check: c.ID, Old: old[c.ID]})
		}
	}
	d.Checks = d.now
	d.State = fact.Reduce(d.Checks, d.Events)
}

// ruling points a brief at a comment in which a person decided it. It proves nothing by itself:
// the gate reads the comment and who wrote it. An issue alone is a place where a person can answer.
func (e Rewrite) ruling(repo string, b *tree.Brief, text string) (next, why string) {
	comment, ok := strings.CutPrefix(e.Link, fmt.Sprintf("https://github.com/%s/issues/%d#issuecomment-", repo, e.Issue))
	switch {
	case b.Meta["ruling"] != nil || b.Meta["decision-issue"] != nil:
		return "", "it names a decision issue or a ruling already"
	case e.Do == "issue" && (e.Issue < 1 || e.Link != ""):
		return "", "it needs the number of an issue here, and no link"
	case e.Do == "issue" && closing(text) >= 0:
		return insert(text, fmt.Sprintf("decision-issue: %d\n", e.Issue)), ""
	case e.Do != "issue" && (!ok || repo == "" || e.Issue < 1 || comment == "" || strings.Trim(comment, "0123456789") != ""):
		return "", "its link is not to a comment on that issue of this repository"
	case closing(text) < 0:
		return "", "the frontmatter is not closed"
	default:
		return insert(text, fmt.Sprintf("decision-issue: %d\nruling: %q\n", e.Issue, e.Link)), ""
	}
}

// page reads the page that e edits. The files that hold facts of their own are not pages.
func (e Rewrite) page(t *tree.Tree, texts map[string]string) (why string) {
	if e.Do != "edit" || !filepath.IsLocal(e.File) || path.Clean(e.File) != e.File || !strings.HasPrefix(e.File, "docs/") || path.Ext(e.File) != ".md" {
		return "only a page in docs can be edited beside the brief"
	}
	for _, b := range t.ByID {
		if b.Path == e.File {
			return "it edits the file of " + string(b.ID) + " as if that were a page"
		}
	}
	if _, ok := texts[e.File]; !ok {
		raw, err := os.ReadFile(filepath.Join(t.Root, e.File))
		if err != nil {
			return "its page cannot be read"
		}
		texts[e.File] = string(raw)
	}
	return ""
}

// applyPage changes prose only: a page keeps its frontmatter, its tables, its marks and its state.
func (e Edit) applyPage(text string) (next, why string) {
	if e.Old == "" || strings.Count(text, e.Old) != 1 {
		return "", "its old words do not stand exactly once on the page"
	}
	next = strings.Replace(text, e.Old, e.New, 1)
	facts := func(s string) []string {
		body := strings.ReplaceAll(s, "\r\n", "\n")
		out := []string{s[:max(0, closing(s))], legacy.DocState(body)}
		for _, l := range strings.Split(body, "\n") {
			if l = strings.TrimSpace(l); strings.HasPrefix(l, "|") || strings.Contains(l, "<!--") {
				out = append(out, l)
			}
		}
		return out
	}
	if !slices.Equal(facts(text), facts(next)) {
		return "", "it changes the frontmatter, a table, a mark or the state of the page"
	}
	return next, ""
}

// apply changes words only: what the frontmatter decides and the tables the facts come from stay.
func (e Edit) apply(text string) (next, why string) {
	if e.Old == "" || strings.Count(text, e.Old) != 1 {
		return "", "its old words do not stand exactly once in the brief"
	}
	next = strings.Replace(text, e.Old, e.New, 1)
	at, to := closing(text), closing(next)
	var was, now map[string]any
	if at < 0 || to < 0 || yaml.Unmarshal([]byte(text[:at]), &was) != nil || yaml.Unmarshal([]byte(next[:to]), &now) != nil {
		return "", "the frontmatter cannot be read with its new words"
	}
	// Without a ruling and without a person at its gate, a brief would be held less than before.
	if now["ruling"] == nil && now["gate"] == "human" && now["decision-issue"] != nil {
		delete(was, "ruling")
	}
	for _, page := range []map[string]any{was, now} {
		all, _ := page["delivery"].([]any)
		for _, d := range all {
			if d, ok := d.(map[string]any); ok {
				delete(d, "note")
			}
		}
	}
	for _, k := range []string{"consumers", "exec-tier-why", "gate-why", "sources", "title", "why"} {
		if (was[k] == nil) != (now[k] == nil) {
			return "", "it adds or takes away " + k
		}
		delete(was, k)
		delete(now, k)
	}
	if !reflect.DeepEqual(was, now) {
		return "", "it changes a part of the frontmatter that decides something"
	}
	_, before := legacy.Strip(text[at:])
	if _, after := legacy.Strip(next[to:]); !slices.Equal(before, after) {
		return "", "it changes a table that checks or runs are read from"
	}
	return next, ""
}

// added is a check that the table did not have: a question that stood only in prose, or a command
// that asks again what a changed check lost. Nothing asks a finished brief more.
func (e Rewrite) added(b *tree.Brief, now []fact.Check, lines []string) (c fact.Check, why string) {
	asks := e.Class == "human" || e.Class == "model"
	switch {
	case b.State.Status == fact.Done || b.State.Status == fact.Withdrawn:
		return c, "the brief is " + string(b.State.Status) + ", and gets no new check"
	case strings.TrimSpace(e.ID) == "" || slices.ContainsFunc(now, func(o fact.Check) bool { return o.ID == e.ID }):
		return c, "it needs an id that no other check of the brief has"
	case len(e.Parts) > 0 || strings.TrimSpace(e.Text) == "":
		return c, "a new check has words of its own and no parts"
	case asks && (e.Run != "" || len(e.Expect) > 0):
		return c, "a new question to a reader has no command"
	}
	if !strings.Contains(plain(strings.Join(lines, "\n")), plain(e.Src)) {
		return c, "the brief no longer has the words it was taken from"
	}
	if e.Text, e.Do = strings.TrimSpace(e.Text), "command"; asks {
		e.Do = "person"
	}
	made, why := e.apply(c, false)
	if why != "" {
		return c, why
	}
	return made[0], ""
}

// plain is a text without its marks and line ends: a sentence may run over several lines.
func plain(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("`", "", "*", "").Replace(s)), " ")
}

func changed(b *tree.Brief, at time.Time, e Rewrite, c fact.CheckChange) fact.Event {
	c.Why, c.List, c.Review = e.Why, e.list, e.review
	return fact.Event{V: 1, Kind: fact.KCheckChange, Brief: b.ID, At: at, Basis: fact.Imported, Src: b.Path, Change: &c}
}

// latest is the time of the commit that is converted, so that converting it again gives the same.
func latest(t *tree.Tree, b *tree.Brief) (at time.Time) {
	if t.Git != nil && len(t.Git.Commits) > 0 {
		at = t.Git.Commits[0].At.UTC()
	}
	for _, e := range b.Events {
		if e.At.After(at) {
			at = e.At
		}
	}
	return at
}

// startsRe finds the shell of a tag in a bash command that starts it itself, so that the tag no
// longer says what the command is written in.
var startsRe = map[string]*regexp.Regexp{
	"shell:pwsh": regexp.MustCompile(`(?:^|[\s;&|(])(?:pwsh|powershell)(?:\.exe)?\s`),
	"shell:cmd":  regexp.MustCompile(`(?:^|[\s;&|(])cmd(?:\.exe)?\s+/`),
}

// apply gives the checks that take old's place, or why they may not.
func (e Rewrite) apply(old fact.Check, person bool) (out []fact.Check, why string) {
	parts := e.Parts
	switch e.Do {
	case "waits":
		if e.Waits = strings.Join(strings.Fields(e.Waits), " "); e.Waits == "" {
			return nil, "it does not say what a builder has to do"
		}
		old.Waits = e.Waits
		return []fact.Check{old}, ""
	case "split":
		if len(parts) < 2 {
			return nil, "it is split into less than two parts"
		}
	case "expect", "command", "person":
		if len(parts) > 0 {
			return nil, "only a split has parts"
		}
		parts = []Rewrite{e}
	default:
		return nil, fmt.Sprintf("%q is not a thing to do with a check", e.Do)
	}
	for _, p := range parts {
		c := old
		c.ID, c.Class, c.Run, c.Expect, c.Unmatched, c.Repos, c.In, c.Needs, c.Timeout = p.ID, p.Class, p.Run, p.Expect, p.Unmatched, p.Repos, "", p.Needs, p.Timeout
		if p.Env != "" && p.Run != "" && p.Class != "human" { // a person sets the variables himself
			c.Env = string(p.Env)
		}
		c.Tags = slices.DeleteFunc(slices.Clone(c.Tags), func(t string) bool {
			return startsRe[t] != nil && (startsRe[t].MatchString(p.Run) || p.Run != "" && p.Run != old.Run && e.review != "") // its reader took it for bash, as every list is written
		})
		switch asked := strings.TrimSpace(old.Target + "\n" + old.Text); {
		case p.Text != "":
			c.Target, c.Text = "", p.Text
			if c.Run == "" {
				c.Target, c.Text = p.Text, ""
			}
		case p.Run != "":
			c.Target, c.Text = "", asked
		case old.Run != "":
			c.Target = "`" + old.Run + "`"
		}
		for _, t := range p.Tags {
			if to, ok := tags[t]; ok {
				t = to
			}
			if slices.Contains(legacy.Obligations(), t) && !slices.Contains(c.Tags, t) {
				c.Tags = append(slices.Clone(c.Tags), t)
			}
		}
		if p.Target != "" && p.Run != "" {
			c.Target = p.Target
		}
		if p.Look != "" {
			c.Text = strings.TrimSpace("What to look at: " + p.Look + "\n" + c.Text)
		}
		if len(p.Expect) == 0 {
			c.Expect = nil
		}
		switch {
		case !slices.Contains([]string{"ci", "host", "service", "cluster", "model", "human"}, c.Class):
			return nil, fmt.Sprintf("%q is not a class", c.Class)
		case person && c.Class != "human":
			return nil, "a person judges it, and that may not change here"
		case e.Do == "person" && c.Class != "human" && c.Class != "model":
			return nil, "it is said to be for a person and has the class " + c.Class
		}
		// A reader may be given a command to run, and a part that was split off may still have none.
		reader := c.Class == "human" || c.Class == "model" && len(c.Expect) == 0 && e.Do != "command" && e.Do != "expect"
		later := e.Do == "split" && c.Run == "" && len(c.Expect) == 0 && p.Text != ""
		if !reader && !later {
			if err := runner.Validate(c); err != nil {
				return nil, err.Error()
			}
		}
		if slices.ContainsFunc(out, func(o fact.Check) bool { return o.ID == c.ID }) {
			return nil, "two parts have the id " + c.ID
		}
		out = append(out, c)
	}
	return out, ""
}

package convert

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Rewrite is what was written, and reviewed, for one old check that no machine could judge. Src is
// the row it was written from: when the brief has another one by now, the entry is about nothing.
type Rewrite struct {
	Brief     fact.ID       `json:"brief"`
	ID        string        `json:"id"`
	Src       string        `json:"src"`
	Do        string        `json:"do"` // expect, command, person, split, stuck, add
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
	Needs     []string      `json:"needs"` // for the writer: the conversion reads them out of the command

	Wrong string `json:"was_wrong"`       // why the old check could not do its work
	Edit  string `json:"brief_edit"`      // what the brief itself has to say for the check to pass
	Waits bool   `json:"waits_for_owner"` // it is a proposal, and the old check stands
}

// place is an env as a check has it, or a list of the variables its command needs.
type place string

func (p *place) UnmarshalJSON(raw []byte) error {
	var names []string
	if json.Unmarshal(raw, &names) != nil {
		return json.Unmarshal(raw, (*string)(p))
	}
	if len(names) == 1 && strings.Contains(names[0], ":") {
		*p = place(names[0])
		return nil
	}
	names = slices.DeleteFunc(names, func(n string) bool { return slices.Contains(logins, n) })
	if slices.Equal(names, []string{"ASSAY_TEST_POSTGRES_DSN"}) {
		*p = "service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN" // the address of that service
	} else if *p = ""; len(names) > 0 {
		*p = place("host::" + strings.Join(names, ","))
	}
	return nil
}

// logins come with the need for a forge, which is read out of the command.
var logins = []string{"GH_TOKEN", "GITHUB_TOKEN", "GITLAB_TOKEN"}

// ReadChecks reads a JSON list of Rewrite.
func ReadChecks(file string) (out []Rewrite, err error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if err := d.Decode(&out); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return out, nil
}

// rewrite puts the list into the checks of the briefs, each change with an event. An entry that
// does not fit changes nothing and is listed.
func rewrite(t *tree.Tree, list []Rewrite, rep *Report) error {
	lines := map[string][]string{}
	for _, e := range list {
		b := t.ByID[e.Brief]
		if b == nil || b.Path == "" || b.Stream == nil || b.Stream.Native {
			rep.Left = append(rep.Left, fmt.Sprintf("%s check %s: there is no such brief to convert", e.Brief, e.ID))
			continue
		}
		if lines[b.Path] == nil {
			raw, err := os.ReadFile(filepath.Join(t.Root, b.Path))
			if err != nil {
				return err
			}
			lines[b.Path] = strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
		}
		if e.Do == "stuck" {
			rep.Stuck++
			continue
		}
		if e.Waits {
			rep.Left = append(rep.Left, fmt.Sprintf("%s check %s: its owner has to agree first", e.Brief, e.ID))
			continue
		}
		if e.Wrong != "" {
			e.Why = "The old check was wrong: " + e.Wrong + " " + e.Why
		}
		if e.Do == "add" {
			if c, why := e.added(b, lines[b.Path]); why != "" {
				rep.Left = append(rep.Left, fmt.Sprintf("%s check %s: %s", e.Brief, e.ID, why))
			} else {
				rep.Added++
				at := latest(t, b)
				b.Checks = append(slices.Clone(b.Checks), c)
				b.Events = append(b.Events, changed(b, at, fact.CheckChange{Check: c.ID, New: c.Hash(), Why: e.Why}))
				b.State = fact.Reduce(b.Checks, b.Events)
			}
			continue
		}
		i := slices.IndexFunc(b.Checks, func(c fact.Check) bool { return c.ID == e.ID })
		if i < 0 || e.Src == "" || !slices.Contains(lines[b.Path], e.Src) {
			rep.Left = append(rep.Left, fmt.Sprintf("%s check %s: the brief no longer has the row it was written from", e.Brief, e.ID))
			continue
		}
		next, why := e.apply(b.Checks[i])
		for _, c := range next {
			if slices.ContainsFunc(b.Checks, func(o fact.Check) bool { return o.ID == c.ID && o.ID != e.ID }) {
				why = "there is a check " + c.ID + " already"
			}
		}
		if why != "" {
			rep.Left = append(rep.Left, fmt.Sprintf("%s check %s: %s", e.Brief, e.ID, why))
			continue
		}
		old := b.Checks[i]
		b.Checks = slices.Replace(slices.Clone(b.Checks), i, i+1, next...)
		rep.Rewritten++
		for _, p := range append(e.Parts, e) {
			for _, t := range p.Tags {
				if !slices.Contains(legacy.Obligations(), t) {
					rep.Tags[t]++
				}
			}
		}
		if e.Edit != "" {
			rep.Edits = append(rep.Edits, fmt.Sprintf("%s, for check %s: %s", e.Brief, e.ID, e.Edit))
		}
		at := latest(t, b)
		for _, c := range next {
			if c.Hash() != old.Hash() {
				b.Events = append(b.Events, changed(b, at, fact.CheckChange{Check: c.ID, Old: old.Hash(), New: c.Hash(), Why: e.Why}))
			}
		}
		if len(e.Parts) > 0 {
			b.Events = append(b.Events, changed(b, at, fact.CheckChange{Check: old.ID, Old: old.Hash(), Why: e.Why}))
		}
		b.State = fact.Reduce(b.Checks, b.Events)
	}
	return nil
}

// added is a question to a reviewer that stood only in prose. Nothing asks a finished brief more.
func (e Rewrite) added(b *tree.Brief, lines []string) (c fact.Check, why string) {
	switch {
	case b.State.Status == fact.Done || b.State.Status == fact.Withdrawn:
		return c, "the brief is " + string(b.State.Status) + ", and gets no new check"
	case strings.TrimSpace(e.ID) == "" || slices.ContainsFunc(b.Checks, func(o fact.Check) bool { return o.ID == e.ID }):
		return c, "it needs an id that no other check of the brief has"
	case e.Class != "model" || e.Run != "" || len(e.Expect)+len(e.Parts) > 0 || strings.TrimSpace(e.Text) == "":
		return c, "only a question in words, of the class model, can be added"
	}
	if !strings.Contains(plain(strings.Join(lines, "\n")), plain(e.Src)) {
		return c, "the brief no longer has the words it was taken from"
	}
	return fact.Check{ID: e.ID, Class: e.Class, Target: strings.TrimSpace(e.Text)}, ""
}

// plain is a text without its marks and line ends: a sentence may run over several lines.
func plain(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("`", "", "*", "").Replace(s)), " ")
}

func changed(b *tree.Brief, at time.Time, c fact.CheckChange) fact.Event {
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

// apply gives the checks that take old's place, or why they may not.
func (e Rewrite) apply(old fact.Check) (out []fact.Check, why string) {
	parts := e.Parts
	switch e.Do {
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
		c.ID, c.Class, c.Run, c.Expect, c.Unmatched, c.Repos, c.In, c.Needs = p.ID, p.Class, p.Run, p.Expect, p.Unmatched, nil, "", nil
		if p.Env != "" && p.Run != "" {
			c.Env = string(p.Env)
		}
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
		case old.Class == "human" && c.Class != "human":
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

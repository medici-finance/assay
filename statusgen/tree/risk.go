package tree

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/deskcore/riskpath"
	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/statusgen/fact"
)

const riskHigh = "risk:high"

const topologyFile = "topology.yaml"

// topology reads the risk paths that the repository states for itself and its neighbours. They add to
// the general ones, so a file that does not read is said and the others still count.
func (l *loader) topology() {
	raw, err := l.src.read(topologyFile)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var f struct {
		Repos []struct {
			Slug  string   `yaml:"slug"`
			Paths []string `yaml:"risk_path_triggers"`
		} `yaml:"repos"`
	}
	if err == nil {
		err = yaml.Unmarshal(raw, &f)
	}
	if err != nil {
		l.gap(topologyFile, fmt.Errorf("its risk paths: %w", err), false)
		return
	}
	l.t.RiskPaths = map[string][]string{}
	for _, r := range f.Repos {
		l.t.RiskPaths[strings.ToLower(r.Slug)] = r.Paths
	}
}

// RiskPath is the risk path that a file of the repository falls under, or "". A file of the clone
// beside it is written ../name/path, and falls under the paths of the repository of that name.
func (t *Tree) RiskPath(repo, file string) string {
	all := [][]string{riskpath.Base()}
	rest, beside := strings.CutPrefix(file, "../")
	name, inside, _ := strings.Cut(rest, "/")
	if beside {
		file = inside
	}
	for slug, paths := range t.RiskPaths {
		if beside && strings.EqualFold(path.Base(slug), name) || !beside && strings.EqualFold(slug, repo) {
			all = append(all, paths)
		}
	}
	if t.Config != nil {
		all = append(all, t.Config.RiskPaths)
	}
	for _, p := range riskpath.Union(all...) {
		if riskpath.Match(p, file) {
			return p
		}
	}
	return ""
}

var riskWords = []string{"auth", "funds", "security"}

// riskPathsOf takes what the roster adds to the risk paths, and the first directory of each as a
// word, because an issue about it names it that way.
func riskPathsOf(vals map[string]string) (paths, words []string) {
	paths = trust.SplitList(vals["ASSAY_RISK_PATH_TRIGGERS_EXTRA"])
	for _, p := range paths {
		w, _, _ := strings.Cut(strings.Trim(strings.TrimSpace(p), "/"), "/")
		if strings.ContainsFunc(w, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			words = append(words, strings.ToLower(w))
		}
	}
	return paths, words
}

// AsksPerson: the text, a label or a title, is the label risk:high, or has one of the risk words as a whole word.
func (c *Config) AsksPerson(text string) bool {
	text = labelName(text)
	has := func(w string) bool { return fact.HasWord(text, w) }
	return text == riskHigh || slices.ContainsFunc(riskWords, has) || slices.ContainsFunc(c.RiskWords, has)
}

func labelName(l string) string { return strings.ToLower(strings.TrimSpace(l)) }

// PlaceholderGate is human as soon as one label names a risk. The caller may add the title as
// one more label: outside text can then raise the gate, never lower it.
func (c *Config) PlaceholderGate(labels []string) string {
	if slices.ContainsFunc(labels, c.AsksPerson) {
		return "human"
	}
	return "model"
}

// OwnerLabel gives the first label that makes a person decide and counts as on, or "". Anyone may
// put one on. It is off only when it never was there, or when the last that happened to it is that
// the owner took it off by hand. The owner is known by the numeric id, since a login can change
// hands. why is "" when the issue shows the label.
func (i *Issue) OwnerLabel(c *Config) (label, why string) {
	if k := slices.IndexFunc(i.Labels, c.AsksPerson); k >= 0 {
		return i.Labels[k], ""
	}
	log, read := i.LabelLog.All()
	if !read {
		return riskHigh, "could-not-check: the history of its labels was not read to the end"
	}
	lost, freed := -1, -1 // the last event of a label without a name, and the removal that settles it
	last := map[string]int{}
	for k := range log {
		switch l := labelName(log[k].Label); {
		case l == "":
			lost = k
		case c.AsksPerson(l):
			if last[l] = k; l == riskHigh && log[k].stays(c.Bless) == "" {
				freed = k
			}
		}
	}
	const back = "; to take it off, the owner puts it on and takes it off again by hand"
	for _, l := range slices.Sorted(maps.Keys(last)) {
		if why := log[last[l]].stays(c.Bless); why != "" {
			return l, "it " + why + back
		}
	}
	if lost > freed {
		return riskHigh, "its history has a label that the forge no longer names" + back
	}
	return "", ""
}

// Lasts says why an issue does not end the placeholder that stands for it, or "" when it does. It
// ends when it is closed or gets a label that keeps it off the board. But the end of a brief frees
// what waits for it, so where a person decides, only a person of the roster ends it, by hand.
func (i *Issue) Lasts(c *Config, human bool) (why string, unread bool) {
	closed := strings.EqualFold(i.State, "closed")
	if !closed && !i.NotWork() {
		return "it is open and has no label that keeps it off the board", false
	}
	person, unread := "a person decides on it", false
	if !human {
		label, why := i.OwnerLabel(c)
		if label == "" {
			return "", false
		}
		person, unread = "it counts as "+label+strings.TrimSuffix(": "+why, ": "), strings.HasPrefix(why, "could-not-check")
	}
	states, read := i.States.All()
	switch {
	case !closed:
		return person + ", so a label does not end it, and a person has to close it by hand", unread
	case !read || len(states) == 0 || !states[len(states)-1].Closed:
		return person + ", and could-not-check: who closed it was not read", true
	}
	last := states[len(states)-1]
	switch who := cmp.Or(last.By.Login, "nobody the forge names"); {
	case last.Via == "":
		return person + ", and could-not-check: the forge did not say whether " + who + " closed it by hand", true
	case last.Via != ByHand:
		return person + ", and it was closed by a change or by an app; somebody who may decide opens it again and closes it by hand", unread
	case last.By.Kind != "human" || last.By.For != "" || !slices.ContainsFunc(slices.Collect(maps.Values(c.Humans)), func(h fact.Actor) bool { return h.UID != 0 && h.UID == last.By.UID }):
		return person + ", and it was closed by " + who + ", who may not decide", unread
	}
	return "", false
}

// stays says why such a label is still on after this event, or "" when the owner took it off.
func (e *LabelEvent) stays(owner fact.Actor) string {
	switch {
	case !e.Removed:
		return "was put on and is gone, and nobody took it off: the label was deleted or renamed for the whole repository"
	case owner.UID == 0 || e.By.UID != owner.UID:
		return "was taken off by " + cmp.Or(e.By.Login, "nobody the forge names") + ", and only the owner may"
	case e.Via == "":
		return "was taken off under the owner's name, but could-not-check: the forge did not say whether by hand or by an app"
	case e.Via != ByHand:
		return "was taken off by an app that acts for the owner"
	}
	return ""
}

// Cited is every issue that a brief names or named before; was may be nil.
func (b *Brief) Cited(was *Brief) []string {
	if was == nil {
		return b.Issues
	}
	return append(slices.Clone(b.Issues), without(was.Issues, b.Issues)...)
}

// Recited is what a brief names and did not name before, and the other way round.
func (b *Brief) Recited(was *Brief) []string {
	if was == nil {
		return b.Issues
	}
	return append(without(b.Issues, was.Issues), without(was.Issues, b.Issues)...)
}

// Retired: the placeholder of an issue went to done/, still for the same issue. A brief that calls
// itself a placeholder to get there is none.
func (b *Brief) Retired(was *Brief) bool {
	return was != nil && was.OnBoard() && b.Placeholder && b.Archived && b.State.Status == fact.Done && slices.Equal(b.Issues, was.Issues)
}

// OnBoard: a placeholder that shows its issue as work which is not finished.
func (b *Brief) OnBoard() bool {
	return b.Placeholder && !b.Archived && b.State.Status != fact.Done && len(b.Issues) == 1
}

func without(all, some []string) []string {
	return slices.DeleteFunc(slices.Clone(all), func(ref string) bool { return slices.Contains(some, ref) })
}

// SourceIssues are the issues here that a brief links in sources:, does not name in issues:, and did
// not link before; was may be nil.
func (t *Tree) SourceIssues(b, was *Brief) (out []int) {
	if was != nil && slices.Equal(b.Sources, was.Sources) {
		return nil
	}
	links := func(b *Brief) (out []int) {
		text := strings.Join(b.Sources, "\n")
		for _, c := range t.cites(text) {
			if strings.EqualFold(c.Repo, t.Repo) {
				out = append(out, c.PR)
			}
		}
		for _, m := range issueRe.FindAllStringSubmatch(text, -1) {
			if strings.EqualFold(m[1], t.Repo) {
				out = append(out, atoi(m[2]))
			}
		}
		return out
	}
	out = links(b)
	slices.Sort(out)
	return slices.DeleteFunc(slices.Compact(out), func(n int) bool {
		return was != nil && slices.Contains(links(was), n) || slices.ContainsFunc(b.Issues, func(ref string) bool { return t.Issue(ref) == n }) || n <= 0
	})
}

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

func wordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// asksPerson: the text, a label or a title, is the label risk:high, or has one of the risk words as a whole word.
func (c *Config) asksPerson(text string) bool {
	text = labelName(text)
	has := func(w string) bool { return hasWord(text, w) }
	return text == riskHigh || slices.ContainsFunc(riskWords, has) || slices.ContainsFunc(c.RiskWords, has)
}

func labelName(l string) string { return strings.ToLower(strings.TrimSpace(l)) }

func hasWord(text, w string) bool {
	for at := 0; ; at++ {
		i := strings.Index(text[at:], w)
		if i < 0 {
			return false
		}
		at += i
		end := at + len(w)
		if (at == 0 || !wordByte(text[at-1])) && (end == len(text) || !wordByte(text[end])) {
			return true
		}
	}
}

// PlaceholderGate is human as soon as one label names a risk. The caller may add the title as
// one more label: outside text can then raise the gate, never lower it.
func (c *Config) PlaceholderGate(labels []string) string {
	if slices.ContainsFunc(labels, c.asksPerson) {
		return "human"
	}
	return "model"
}

// OwnerLabel gives the first label that makes a person decide and counts as on, or "". Anyone may
// put one on. It is off only when it never was there, or when the last that happened to it is that
// the owner took it off by hand. The owner is known by the numeric id, since a login can change
// hands. why is "" when the issue shows the label.
func (i *Issue) OwnerLabel(c *Config) (label, why string) {
	if k := slices.IndexFunc(i.Labels, c.asksPerson); k >= 0 {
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
		case c.asksPerson(l):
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

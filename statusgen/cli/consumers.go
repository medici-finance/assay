package cli

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/tree"
)

// claim is one line of a brief's consumers: list: who reads the changed value, and what
// happens to each of them.
type claim struct {
	Brief  fact.ID `json:"brief"`
	Text   string  `json:"claim"`
	Result string  `json:"result"` // CORROBORATED, DISPROVED, UNCHECKED
	Why    string  `json:"why"`
}

const corroborated, disproved, unchecked = "CORROBORATED", "DISPROVED", "UNCHECKED"

// consumers compares those lines with the change itself. An omitted reader is invisible to it.
func consumers(c *Call) int {
	if c.Delivery != "" && c.Brief == "" {
		return c.fail("--delivery goes with --brief")
	}
	root := c.Roots[0]
	if c.Rev = c.Delivery; c.Rev != "" {
		c.Base = cmp.Or(c.Base, c.Rev+"^")
		if strings.Trim(c.Rev, "0123456789abcdef") != "" || len(c.Rev) < 7 {
			return c.fail("--delivery %q is not the id of a commit", c.Rev)
		}
		if err := c.within(root, c.Rev, "HEAD"); err != nil {
			return c.fail("the delivery %s is not in the history of this checkout: %v", c.Rev, err)
		}
	}
	t, err := c.one(want{base: c.base(root)})
	if err != nil {
		return c.fail("%v", err)
	}
	if c.Delivery != "" {
		if err := c.oneDelivery(t); err != nil {
			return c.fail("%v", err)
		}
	}
	var picked []*tree.Brief
	if c.Brief != "" {
		b, err := c.brief(t, c.Brief)
		if err != nil {
			return c.fail("%v", err)
		}
		if !slices.Contains(t.Changed, b.Path) && c.Delivery == "" {
			switch in := landedAs(t, b); len(in) {
			case 0:
				return c.fail("%s is not in this change and no delivery is on record; pass --delivery", b.ID)
			case 1:
				if err := c.within(root, in[0], trunk); err != nil {
					return c.fail("%s is on record as the delivery of %s, and %s does not show it as landed: %v", in[0], b.ID, trunk, err)
				}
				landed := *c // the work is in already: compare the commit that brought it with its parent
				landed.Delivery, landed.Base = in[0], ""
				return consumers(&landed)
			default:
				return c.fail("%s was delivered by %d commits (%s), and which one is meant is not for this command to choose; pass --delivery <commit>, once for each that matters", b.ID, len(in), strings.Join(in, ", "))
			}
		}
		picked = append(picked, b)
	} else {
		for _, s := range t.Streams {
			for _, b := range s.Briefs {
				if slices.Contains(t.Changed, b.Path) {
					picked = append(picked, b)
				}
			}
		}
	}
	if t.Base == nil {
		return c.fail("there is no base to compare with; pass --base")
	}
	var out []claim
	var silent []fact.ID
	for _, b := range picked {
		if len(b.Consumers) == 0 {
			silent = append(silent, b.ID)
			c.note("%s names no consumers, so there was nothing to compare", b.ID)
		}
		was := t.Base.ByID[b.ID]
		for _, text := range b.Consumers {
			// A delivery is asked about every line; a change under way only about the lines it wrote.
			if c.Delivery == "" && was != nil && slices.Contains(was.Consumers, text) {
				out = append(out, claim{b.ID, text, unchecked, "an earlier change wrote this line"})
				continue
			}
			out = append(out, compare(t, b, text)...)
		}
	}
	count := map[string]int{}
	for _, x := range out {
		count[x.Result]++
	}
	code := Yes
	switch {
	case count[disproved] > 0:
		code = No
	case c.Delivery != "" && count[corroborated] == 0:
		code = Unchecked // a delivery that proves nothing is no evidence
	}
	if c.JSON {
		c.json(out)
		return code
	}
	// Checks of delivered briefs match these lines, spaces included: never change one.
	span := t.Base.Rev + " (committed diff + uncommitted working tree)"
	if c.Rev != "" {
		span = c.Base + ".." + c.Rev + " (immutable delivered snapshot)"
	}
	c.say("consumers corroboration — base %s, %d brief(s)", span, len(picked))
	named := func(id fact.ID) string { // as its own file spells it
		if s, _ := t.ByID[id].Meta["brief"].(string); s != "" {
			return s
		}
		return string(id)
	}
	var of fact.ID
	for _, x := range out {
		if x.Brief != of {
			of = x.Brief
			c.say("\n%s", named(of))
		}
		c.say("  %-13s %s\n  %-13s   ↳ %s", x.Result, x.Text, "", x.Why)
	}
	if len(silent) > 0 {
		c.say("\nno consumers: entries — the gate had nothing to check here, which is NOT a clean check:")
	}
	for _, id := range silent {
		c.say("  NO-CLAIM       %s", named(id))
	}
	c.say("\nsummary: %d corroborated, %d disproved, %d unchecked, %d brief(s) claiming nothing", count[corroborated], count[disproved], count[unchecked], len(silent))
	if count[unchecked] > 0 {
		c.say("UNCHECKED entries are NOT passes — each one's truth is the reviewer's call, stated in the brief's Verify Expect column (brief-rule 9).")
	}
	c.say("LIMIT: only the entries written above were judged — an OMITTED consumer is invisible to this gate.")
	return code
}

// oneDelivery: what is compared is one commit with its first parent. Any other base would count what
// other changes did.
func (c *Call) oneDelivery(t *tree.Tree) error {
	var parent string
	if t.Git != nil {
		if d := t.Git.ByHash[t.Git.Head]; d != nil && strings.HasPrefix(d.Hash, c.Delivery) && len(d.Parents) > 0 {
			parent = d.Parents[0]
		}
	}
	short, up, _ := strings.Cut(c.Base, "^")
	switch {
	case parent == "":
		return fmt.Errorf("the commit before the delivery %s cannot be read", c.Delivery)
	case (short != c.Delivery || (up != "" && up != "1") || short == c.Base) && (len(c.Base) < 7 || !strings.HasPrefix(parent, c.Base)):
		return fmt.Errorf("--base %s is not the first parent of the delivery, %s, so other changes would count as part of it", c.Base, parent)
	case len(t.Changed) == 0:
		return fmt.Errorf("the delivery %s changes no file", c.Delivery)
	}
	return nil
}

// within: the commit is in the history of the ref. An error says that it isn't, or that git cannot tell.
func (c *Call) within(root, commit, ref string) error {
	_, err := c.git(root, "merge-base", "--is-ancestor", commit, ref)
	return err
}

// landedAs is every commit of this repository that is on record as a delivery of the brief.
func landedAs(t *tree.Tree, b *tree.Brief) (out []string) {
	for _, e := range b.Events {
		if d := e.Delivery; e.Kind == fact.KDelivery && e.Basis != fact.Inferred && d != nil && d.Merge != "" &&
			(d.Repo == "" || strings.EqualFold(d.Repo, t.Repo)) && !slices.Contains(out, d.Merge) {
			out = append(out, d.Merge)
		}
	}
	return out
}

func compare(t *tree.Tree, b *tree.Brief, text string) (out []claim) {
	say := func(result, why string) { out = append(out, claim{b.ID, text, result, why}) }
	site, word, rest := rules.Route(text)
	paths, none := rules.Sites(site, func(p string) bool { return t.Paths[p] != tree.Absent || len(touching(t, p)) > 0 })
	switch word {
	case "":
		say(disproved, "it does not say what happens to it: end it with fixed-here, follow-up <stream>/<NN> or out-of-scope and the reason")
	case "fixed-here":
		say(fixedHere(t, paths, none))
	case "follow-up":
		for _, one := range strings.Split(strings.ToLower(rest), word) {
			id, ok := firstBrief(t, one)
			switch to := t.ByID[id]; {
			case !ok:
			case to == nil:
				say(disproved, "there is no brief "+string(id))
			case to == b: // that it exists and names itself proves nothing
				result, why := fixedHere(t, paths, none)
				if result == disproved {
					result, why = unchecked, "it is still to do: "+why
				}
				say(result, why)
			case knows(t, to, b):
				say(corroborated, string(id)+" names this brief")
			default:
				say(unchecked, string(id)+" exists and does not name this brief")
			}
		}
		if len(out) == 0 {
			say(unchecked, "it names no brief of this repository")
		}
	case "out-of-scope":
		for _, p := range paths {
			if slices.Contains(t.Changed, p) || slices.ContainsFunc(here(t, p), func(f string) bool { return slices.Contains(t.Changed, f) }) {
				say(disproved, "it is out of scope, but the change touches "+p)
				return out
			}
		}
		say(unchecked, "whether it is out of scope is for a reviewer to say")
	}
	return out
}

// here is what a path or a pattern names in the tree.
func here(t *tree.Tree, p string) (out []string) {
	if t.Paths[p] != tree.Absent {
		return []string{p}
	}
	if strings.ContainsAny(p, "*?[") {
		for f, kind := range t.Paths {
			if ok, _ := path.Match(p, f); ok && kind != tree.Absent {
				out = append(out, f)
			}
		}
		slices.Sort(out)
	}
	return out
}

// touching is what the change touches of p: the file, or files under the directory.
func touching(t *tree.Tree, p string) (out []string) {
	for _, f := range t.Changed {
		if f == p || strings.HasPrefix(f, p+"/") {
			out = append(out, f)
		}
	}
	return out
}

// fixedHere: every path that the line names is there and in the change, or the change took it away. A
// pattern stands for all that it matches.
func fixedHere(t *tree.Tree, paths []string, none string) (result, why string) {
	if len(paths) == 0 {
		return unchecked, none
	}
	var seen []string
	for _, p := range paths {
		found := here(t, p)
		if len(found) == 0 {
			if len(touching(t, p)) == 0 {
				return disproved, "there is no " + p + ", and the change did not remove it"
			}
			seen = append(seen, p+", which it removes")
			continue
		}
		for _, f := range found {
			hits := touching(t, f)
			switch {
			case len(hits) == 0:
				return disproved, "the change does not touch " + f
			case hits[0] == f:
				seen = append(seen, f)
			default:
				seen = append(seen, inside(f, hits))
			}
		}
	}
	return corroborated, "the change touches " + strings.Join(seen, ", ")
}

// inside names what the change touches in the folder, and says how many more there are.
func inside(folder string, hits []string) string {
	const shown = 5
	hits, more := slices.Sorted(slices.Values(hits)), ""
	n := len(hits)
	if n > shown {
		hits, more = hits[:shown], fmt.Sprintf(", +%d more", n-shown)
	}
	return fmt.Sprintf("%s (%d changed: %s%s)", folder, n, strings.Join(hits, ", "), more)
}

// firstBrief is the first brief of this repository that the words name. A name may follow its number.
func firstBrief(t *tree.Tree, words string) (fact.ID, bool) {
	for _, w := range strings.FieldsFunc(words, func(r rune) bool { return strings.ContainsRune(" \t,;()`*", r) }) {
		stream, num, ok := strings.Cut(strings.Trim(w, ".:"), "/")
		if !ok {
			continue
		}
		short, _, _ := strings.Cut(num, "-")
		for _, n := range []string{num, short} {
			if id, ok := t.Local(stream + "/" + n); ok {
				return id, true
			}
		}
	}
	return "", false
}

// knows: the text of the later brief names the brief that leaves the work to it.
func knows(t *tree.Tree, to, from *tree.Brief) bool {
	raw, err := t.Read(to.Path)
	return err == nil && (strings.Contains(string(raw), string(from.ID)) || from.Name != "" && strings.Contains(string(raw), from.Name))
}

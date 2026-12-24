package cli

import (
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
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
	if c.Rev = c.Delivery; c.Rev != "" && c.Base == "" {
		c.Base = c.Rev + "^"
	}
	t, err := c.one(want{base: c.base(root)})
	if err != nil {
		return c.fail("%v", err)
	}
	var picked []*tree.Brief
	if c.Brief != "" {
		b, err := c.brief(t, c.Brief)
		if err != nil {
			return c.fail("%v", err)
		}
		if d := b.State.Delivery; !slices.Contains(t.Changed, b.Path) && c.Delivery == "" && d != nil {
			landed := *c // the work is in already: compare the commit that brought it with its parent
			landed.Delivery, landed.Base = d.Delivery.Merge, ""
			return consumers(&landed)
		}
		if !slices.Contains(t.Changed, b.Path) && c.Delivery == "" {
			return c.fail("%s is not in this change and no delivery is on record; pass --delivery", b.ID)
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
	count := map[string]int{}
	for _, b := range picked {
		if len(b.Consumers) == 0 {
			c.note("%s names no consumers, so there was nothing to compare", b.ID)
		}
		was := t.Base.ByID[b.ID]
		for _, text := range b.Consumers {
			x := c.compare(t, b, text)
			if x.Result == disproved && was != nil && slices.Contains(was.Consumers, text) {
				x.Result, x.Why = unchecked, "an earlier change wrote this line"
			}
			count[x.Result]++
			out = append(out, x)
		}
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
	for _, x := range out {
		c.say("%s %s %s (%s)", x.Brief, x.Result, x.Text, x.Why)
	}
	c.say("summary: %d corroborated, %d disproved, %d unchecked", count[corroborated], count[disproved], count[unchecked])
	return code
}

func (c *Call) compare(t *tree.Tree, b *tree.Brief, text string) claim {
	x := claim{Brief: b.ID, Text: text, Result: unchecked, Why: "it names no disposition: fixed-here, follow-up <stream>/<NN> or out-of-scope"}
	lower, at, how := strings.ToLower(text), -1, ""
	for _, word := range []string{"fixed-here", "follow-up", "out-of-scope"} {
		if i := strings.LastIndex(lower, word); i > at && strings.HasSuffix(strings.TrimRight(text[:i], " \t"), ":") {
			at, how = i, word
		}
	}
	switch how {
	case "fixed-here":
		x.Result, x.Why = fixedHere(t, strings.TrimSuffix(strings.TrimRight(text[:at], " \t"), ":"))
	case "follow-up":
		x.Result, x.Why = followUp(t, b.ID, text[at+len(how):])
	case "out-of-scope":
		x.Why = "whether it is out of scope is for a reviewer to say"
	}
	return x
}

// fixedHere: every path the line names is in the change.
func fixedHere(t *tree.Tree, site string) (result, why string) {
	result, why = unchecked, "it names no path"
	for _, p := range strings.Split(site, ", ") {
		p, _, _ = strings.Cut(strings.Trim(strings.TrimSpace(p), "`*_"), " ")
		p = path.Clean(p)
		if !strings.ContainsAny(p, "/.") || p == "." {
			continue
		}
		hit := slices.ContainsFunc(t.Changed, func(f string) bool {
			ok, _ := path.Match(p, f)
			return ok || f == p || strings.HasPrefix(f, p+"/")
		})
		switch {
		case hit && result != disproved:
			result, why = corroborated, "the change touches "+p
		case !hit && t.Paths[p] == tree.Absent && !strings.ContainsAny(p, "*?["):
			if result != disproved {
				result, why = unchecked, p+" is not in this repository"
			}
		case !hit:
			result, why = disproved, "the change does not touch "+p
		}
	}
	return result, why
}

// followUp: the brief it names exists and knows about this one.
func followUp(t *tree.Tree, from fact.ID, rest string) (result, why string) {
	for _, w := range strings.FieldsFunc(rest, func(r rune) bool { return strings.ContainsRune(" \t,;()`", r) }) {
		id, ok := t.Local(strings.Trim(w, "."))
		if !ok || !strings.Contains(w, "/") {
			continue
		}
		to := t.ByID[id]
		if to == nil {
			return disproved, "there is no brief " + w
		}
		back := slices.Concat(to.Depends, to.Unblocks, to.Sources, to.Consumers)
		if slices.ContainsFunc(back, func(s string) bool { return strings.Contains(s, string(from)) }) {
			return corroborated, w + " names this brief"
		}
		return unchecked, w + " exists and does not name this brief"
	}
	return unchecked, "it names no brief of this repository"
}

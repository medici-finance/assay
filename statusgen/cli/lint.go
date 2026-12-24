package cli

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/tree"
)

// verdict is one root's answer.
type verdict struct {
	Root     string         `json:"root"`
	Result   string         `json:"result"` // pass, fail, refused, could-not-check
	Problems int            `json:"problems"`
	Notices  int            `json:"notices"`
	Rules    map[string]int `json:"rules"`
	Unread   []tree.Gap     `json:"unread,omitempty"`
	Findings []tree.Finding `json:"findings"`
}

// lint applies every rule. With a base it also judges the change itself.
func lint(c *Call) int {
	table := rules.Table
	if len(c.Args) > 0 {
		table = slices.DeleteFunc(slices.Clone(table), func(r tree.Rule) bool { return !slices.Contains(c.Args, r.ID) })
		if len(table) == 0 {
			return c.fail("there is no rule %s; `statusgen rules` lists them", strings.Join(c.Args, " or "))
		}
	}
	code, total := Yes, 0
	var out []verdict
	owner := map[string]string{}
	for _, root := range c.Roots {
		t, err := c.tree(root, want{docs: true, base: c.base(root)})
		if err != nil {
			code = max(code, c.fail("%s: %v", root, err))
			out = append(out, verdict{Root: root, Result: "could-not-check", Findings: []tree.Finding{}})
			continue
		}
		v := verdict{Root: root, Result: "pass", Rules: map[string]int{}, Unread: t.Gaps}
		v.Findings = append(tree.Run(t, table), c.change(t)...)
		v.Findings = append(v.Findings, shared(t, root, owner)...)
		for _, f := range v.Findings {
			v.Rules[f.Rule]++
		}
		if v.Problems = c.show(v.Findings); v.Problems > 0 {
			v.Result, code = "fail", max(code, No)
		}
		v.Notices = len(v.Findings) - v.Problems
		if refused(t) {
			v.Result, code = "refused", Refused
		}
		total += v.Problems
		out = append(out, v)
	}
	switch {
	case c.JSON:
		c.json(out)
	case code == Refused:
		c.say("LINT: REFUSED configuration; trust-dependent checks could-not-check")
	case code == Unchecked && total == 0:
		c.say("LINT: COULD NOT CHECK")
	case total > 0:
		c.say("LINT: FAIL %d problem(s)", total)
	default:
		c.say("LINT: PASS")
	}
	return code
}

// change judges what differs from the base, and what only the forge can prove. Without the forge an approval cannot be read; that
// is said, and the run that can read it decides.
func (c *Call) change(t *tree.Tree) []tree.Finding {
	if len(c.Args) > 0 {
		return nil
	}
	var fs []tree.Finding
	if t.Base != nil {
		fs = gate.Transitions(t)
	}
	if t.Forge != nil {
		fs = append(fs, gate.SecurityReviews(t)...)
	}
	for i := range fs {
		if fs[i].Unknown && t.Forge == nil {
			fs[i].Sev = tree.Notice
		}
	}
	return fs
}

// refused: an entry of the trust configuration does not read, so nobody can say who is trusted.
func refused(t *tree.Tree) bool {
	return t.Config.Bad
}

// shared finds what two roots both claim to be: one stream name, one repository.
func shared(t *tree.Tree, root string, owner map[string]string) (out []tree.Finding) {
	claim := func(kind, name string) {
		if first, ok := owner[kind+name]; ok && first != root && name != "" {
			out = append(out, tree.Finding{Rule: "root-overlap", Sev: tree.Problem, Key: name, Msg: kind + name + " is also in " + first})
		}
		owner[kind+name] = root
	}
	claim("repository ", t.Repo)
	for _, s := range t.Streams {
		claim("stream ", s.Name)
	}
	return out
}

func subject(f tree.Finding) string {
	s := string(f.Brief)
	if s == "" {
		s = f.Path
	}
	if f.Key != "" && s != "" {
		s += " (" + f.Key + ")"
	} else if s == "" {
		s = f.Key
	}
	if s == "" {
		return ""
	}
	return s + ": "
}

func text(f tree.Finding) string {
	unknown := ""
	if f.Unknown {
		unknown = "could-not-check: "
	}
	return subject(f) + unknown + f.Msg + " [" + f.Rule + "]"
}

// problems prints the findings that stop the caller and counts them.
func (c *Call) problems(fs []tree.Finding) (n int) {
	for _, f := range fs {
		if f.Sev == tree.Problem {
			n++
			c.warn("PROBLEM: %s\n", text(f))
		}
	}
	return n
}

// noticesShown is how many notices of one rule are listed before the rest is only counted.
const noticesShown = 5

// show prints problems in full and notices up to a limit.
func (c *Call) show(fs []tree.Finding) int {
	n := c.problems(fs)
	if c.JSON {
		return n
	}
	count := map[string]int{}
	for _, f := range fs {
		if f.Sev != tree.Notice {
			continue
		}
		if count[f.Rule]++; c.All || count[f.Rule] <= noticesShown {
			c.warn("NOTICE: %s\n", text(f))
		}
	}
	for _, r := range slices.Sorted(maps.Keys(count)) {
		if rest := count[r] - noticesShown; rest > 0 && !c.All {
			c.warn("NOTICE: %d more of [%s]; --all lists them\n", rest, r)
		}
	}
	return n
}

// listRules prints the rule table.
func listRules(c *Call) int {
	for _, r := range rules.Table {
		sev := "problem"
		if r.Sev == tree.Notice {
			sev = "notice"
		}
		c.say("%-24s %-8s %s", r.ID, sev, r.Doc)
	}
	return Yes
}

// conventions are what the authoring guide asks for and no rule can see.
var conventions = [][2]string{
	{"consumers-flow-verify-row", "a brief that changes a shared value has a check that runs the whole flow across components: a judgement no rule makes"},
}

// enforcementStatus is the block another tool compares byte for byte with the authoring guide.
func enforcementStatus(c *Call) int {
	rows := []string{}
	for _, r := range rules.Table {
		word := "advisory"
		if r.Sev == tree.Problem {
			word = "fatal"
		}
		rows = append(rows, fmt.Sprintf("| `%s` | %s | %s |", r.ID, strings.ReplaceAll(r.Doc, "|", "\\|"), word))
	}
	for _, r := range conventions {
		rows = append(rows, fmt.Sprintf("| `%s` | %s | not enforced |", r[0], r[1]))
	}
	slices.Sort(rows)
	c.say(`## Enforcement status of these rules (generated — do not hand-edit)

Regenerate with `+"`statusgen enforcement-status`"+` piped through the skillslint sync
(`+"`cd tools/skillslint && go run . --sync --root ../..`"+`); a check in CI fails when this block and the rules differ.

It says what `+"`statusgen lint`"+` enforces, not what the method asks for. **fatal** is a PROBLEM and fails the run;
**advisory** is a NOTICE; **not enforced** means that no rule checks it. The rules of workflow patterns, instances and
runtime records are the ones that `+"`assay-workflow rules`"+` lists.

| rule | what it checks | status |
| --- | --- | --- |
%s`, strings.Join(rows, "\n"))
	return Yes
}

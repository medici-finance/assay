package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/scaffold"
	"github.com/medici-finance/assay/statusgen/tree"
)

// verdict is one root's answer.
type verdict struct {
	Root     string         `json:"root"`
	Result   string         `json:"result"` // pass, fail, refused, could-not-check
	Problems int            `json:"problems"`
	Notices  int            `json:"notices"`
	AtBase   int            `json:"atBase,omitempty"` // how many of the notices are problems of the base
	Briefs   int            `json:"briefs"`           // how many brief files were read
	Rules    map[string]int `json:"rules"`
	Unread   []tree.Gap     `json:"unread,omitempty"`
	Findings []tree.Finding `json:"findings"`
	Landing  *landing       `json:"landing,omitempty"`
}

// lint applies every rule. With a base it also judges the change itself.
func lint(c *Call) int {
	code, _ := c.lint()
	return code
}

// lint also says how many brief files it read.
func (c *Call) lint() (code, briefs int) {
	table := rules.Table
	if len(c.Args) > 0 {
		for _, name := range c.Args {
			if why := swapped(onRule, name); why != "" {
				return c.fail("%s %s", name, why), 0
			}
		}
		table = slices.DeleteFunc(slices.Clone(table), func(r tree.Rule) bool { return !slices.Contains(c.Args, r.ID) })
		if len(table) == 0 {
			return c.fail("there is no rule %s; `statusgen rules` lists them", strings.Join(c.Args, " or ")), 0
		}
	}
	total, barred := 0, false
	var out []verdict
	owner := map[string]string{}
	for _, root := range c.Roots {
		t, err := c.tree(root, want{docs: true, base: c.base(root), change: true})
		if err != nil {
			result := "could-not-check"
			if got := c.fail("%s: %v", root, err); got == Refused {
				code, result, barred = got, "refused", true
			} else {
				code = max(code, got)
			}
			out = append(out, verdict{Root: root, Result: result, Findings: []tree.Finding{}})
			continue
		}
		v := verdict{Root: root, Result: "pass", Rules: map[string]int{}, Unread: t.Gaps}
		for _, s := range t.Streams {
			for _, b := range s.Briefs {
				if !b.Placeholder && b.Path != "" {
					v.Briefs++
				}
			}
		}
		briefs += v.Briefs
		v.Findings = tree.Run(t, table)
		if c.Base != "" && !c.Landing && len(t.Changed) > 0 {
			v.AtBase = rules.Standing(t, table, v.Findings)
		}
		v.Findings = append(v.Findings, c.change(t)...)
		v.Findings = append(v.Findings, shared(t, root, owner)...)
		if len(c.Args) == 0 && c.Rev == "" {
			v.Findings = append(append(v.Findings, ignored(root)...), c.anchors(root)...)
		}
		if c.Landing {
			v.Landing, v.Findings = c.landing(t, v.Findings)
		}
		for _, f := range v.Findings {
			v.Rules[f.Rule]++
		}
		v.Problems = c.show(v.Findings)
		if v.Landing != nil && v.Landing.Refused != "" {
			c.warn("PROBLEM: this commit may not land: %s\n", v.Landing.Refused)
			v.Problems++
		}
		if v.Problems > 0 {
			v.Result, code = "fail", max(code, No)
		}
		v.Notices = len(slices.DeleteFunc(slices.Clone(v.Findings), func(f tree.Finding) bool { return f.Sev == tree.Problem }))
		if refused(t) || t.Config.Unread && len(c.Args) == 0 {
			v.Result, code = "refused", Refused
		}
		total += v.Problems
		out = append(out, v)
	}
	switch {
	case c.JSON:
		c.json(out)
	case barred:
		c.say("LINT: REFUSED this statusgen, which knows less than the repository asks of a reader")
	case code == Refused:
		c.say("LINT: REFUSED configuration; trust-dependent checks could-not-check")
	case code == Unchecked && total == 0:
		c.say("LINT: COULD NOT CHECK")
	case total > 0:
		c.note("these are the rules of statusgen %s; where another version disagrees, compare the versions first", cmp.Or(c.Version, "(no version)"))
		c.say("LINT: FAIL %d problem(s)", total)
	default:
		c.say("LINT: PASS")
	}
	return code, briefs
}

// change judges what differs from the base, and what only the forge can prove. Without the forge an
// approval cannot be read; that is said, and the run that can read it decides. Nothing else that
// could not be judged passes.
func (c *Call) change(t *tree.Tree) []tree.Finding {
	fs := c.unbased(t)
	if len(c.Args) > 0 {
		return fs
	}
	if t.Base != nil {
		fs = gate.Transitions(t)
	}
	fs = append(append(fs, gate.Unplaced(t)...), gate.ByAuthorAlone(t)...)
	if t.Forge != nil {
		fs = append(fs, gate.SecurityReviews(t)...)
	}
	for i := range fs {
		if fs[i].Unknown && t.Forge == nil && gate.NeedsForge(fs[i].Rule) {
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

// ignored: the board job would fail after the merge, and not the change that broke it.
func ignored(root string) (out []tree.Finding) {
	paths, err := scaffold.Ignored(root)
	for _, why := range paths {
		out = append(out, tree.Finding{Rule: "board-ignored", Sev: tree.Problem, Msg: "the board job could not commit: " + why})
	}
	if err != nil && !errors.Is(err, scaffold.ErrNoRepo) {
		out = append(out, tree.Finding{Rule: "board-ignored", Sev: tree.Notice, Unknown: true, Msg: "whether git ignores what the board job commits: " + err.Error()})
	}
	return out
}

// anchors: the pipeline of a GitLab repository runs scripts from its own job file, which no new
// release reaches. That is said and stops nothing: the board is as good as before.
func (c *Call) anchors(root string) (out []tree.Finding) {
	const rule = "gitlab-anchors"
	body, err := os.ReadFile(filepath.Join(root, ".gitlab-ci.yml"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return []tree.Finding{{Rule: rule, Sev: tree.Notice, Unknown: true, Msg: "whether the scripts in the job file are this release's: " + err.Error()}}
	}
	for _, why := range scaffold.Stale(string(body), cmp.Or(c.Version, "(no version)")) {
		out = append(out, tree.Finding{Rule: rule, Sev: tree.Notice, Msg: why})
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
	kind := ""
	switch {
	case f.Unknown:
		kind = "could-not-check: "
	case f.AtBase:
		kind = "on the base already: "
	}
	return oneLine(subject(f) + kind + f.Msg + " [" + f.Rule + "]")
}

// oneLine keeps what somebody wrote into a brief from starting a line of its own, which a job or a
// person would take for a line of this program.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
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
	n, old := c.problems(fs), 0
	if c.JSON {
		return n
	}
	count := map[string]int{}
	for _, f := range fs {
		if f.Sev != tree.Notice {
			continue
		}
		if f.AtBase {
			old++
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
	if old > 0 {
		c.warn("NOTICE: %d problem(s) are on the base already and do not count against this change\n", old)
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

// lintOnly are the rules that lint itself applies, about more than one loaded tree.
var lintOnly = [][3]string{
	{"root-overlap", "Two repositories read together do not claim the same name or stream.", "fatal"},
	{"board-ignored", "Git lets the board job commit what it writes.", "fatal"},
	{"gitlab-anchors", "The scripts inside a GitLab job file are the ones of the running statusgen.", "advisory"},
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
	for _, r := range gate.Codes {
		word := "fatal"
		if r.Advisory {
			word = "advisory"
		}
		rows = append(rows, fmt.Sprintf("| `gate-%s` | %s | %s |", strings.Join(strings.Fields(r.Names), "`, `gate-"), r.Doc, word))
	}
	for _, r := range lintOnly {
		rows = append(rows, fmt.Sprintf("| `%s` | %s | %s |", r[0], r[1], r[2]))
	}
	for _, r := range conventions {
		rows = append(rows, fmt.Sprintf("| `%s` | %s | not enforced |", r[0], r[1]))
	}
	slices.Sort(rows)
	c.say(`## Enforcement status of these rules (generated — do not hand-edit)

Regenerate with `+"`statusgen enforcement-status`"+` piped through the skillslint sync
(`+"`cd tools/skillslint && go run . --sync --root ../..`"+`); a check in CI fails when this block and the rules differ.

It says what `+"`statusgen lint`"+` enforces, not what the method asks for. **fatal** is a PROBLEM and fails the run;
**advisory** is a NOTICE; **not enforced** means that no rule
checks it. The `+"`gate-`"+` rows judge a change against its base. The rules of workflow patterns, instances and
runtime records are the ones that `+"`assay-workflow rules`"+` lists.

| rule | what it checks | status |
| --- | --- | --- |
%s`, strings.Join(rows, "\n"))
	return Yes
}

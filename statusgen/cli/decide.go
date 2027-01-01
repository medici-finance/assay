package cli

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/rules"
	"github.com/medici-finance/assay/statusgen/tree"
)

// answer turns a verdict into an exit code.
func answer(v gate.Verdict) int {
	switch v.Result {
	case fact.Pass:
		return Yes
	case fact.Unknown:
		return Unchecked
	}
	return No
}

func reasons(v gate.Verdict) string {
	var out []string
	for _, r := range v.Reasons {
		out = append(out, oneLine(r.Detail+" ("+r.Code+", "+r.Owner+")"))
	}
	return strings.Join(out, "; ")
}

// verifyClosure answers whether a brief is verified and may be.
func verifyClosure(c *Call) int {
	t, b, err := c.about(want{briefs: []string{c.Brief}}, c.Brief)
	if err != nil {
		return c.fail("%v", err)
	}
	st := b.State.Status
	if st.Rank() < fact.Verified.Rank() {
		c.say("%s: NOT accepted — it is %s, not verified", b.ID, st)
		return No
	}
	v, despite := gate.New(t).Closure(b)
	if code := answer(v); code != Yes {
		c.say("%s: NOT accepted — it is %s: %s", b.ID, st, reasons(v))
		return code
	}
	no := c.stops(t, rules.Table, b.ID)
	switch {
	case len(no) > 0:
		c.say("%s: NOT accepted — it stays %s, but lint has a problem with it: %s", b.ID, st, no)
		return No
	case despite != nil:
		c.say("%s: accepted — on a person's word, in spite of: %s", b.ID, reasons(gate.Verdict{Reasons: despite}))
	default:
		c.say("%s: accepted — %s, every requirement holds", b.ID, st)
	}
	return Yes
}

// evidenceVerdict answers whether the outcome of a run may land next to the brief. Once a
// brief is verified, only a clear pass or fail may.
func evidenceVerdict(c *Call) int {
	if c.Path == "" || (c.After == "") == (strings.TrimSpace(c.Verdict) == "") {
		return c.fail("evidenceverdict needs --brief-path and one of --after and --verdict")
	}
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	rel := path.Clean(filepath.ToSlash(strings.TrimSpace(c.Path)))
	var b *tree.Brief
	for _, x := range t.ByID {
		if x.Path == rel {
			b = x
		}
	}
	if b == nil {
		return c.fail("%s is not a brief of the board", rel)
	}
	st, word := b.State.Status, strings.ToUpper(strings.TrimSpace(c.Verdict))
	if c.After != "" && !b.Stream.Native {
		var said [2][]string
		for i, name := range []string{c.Before, c.After} {
			raw, err := []byte(nil), error(nil)
			if name != "" {
				raw, err = os.ReadFile(name)
			}
			if err != nil {
				return c.fail("%v", err)
			}
			said[i] = legacy.Verdicts(string(raw))
		}
		if after := said[1]; len(after) > 0 && !slices.Equal(said[0], after) {
			word = after[len(after)-1]
		}
	}
	switch {
	case st != fact.Verified && st != fact.Done:
		c.say("%s: landable — it is %q", b.ID, st)
	case word == "":
		c.say("%s: landable — it is %q and the file states no new verdict", b.ID, st)
	case word == "PASS" || word == "FAIL":
		c.say("%s: landable — it is %q, the run says VERIFY: %s", b.ID, st, word)
	default:
		c.say("%s: NOT landable — it is %q and the run says VERIFY: %s, which is neither PASS nor FAIL; it belongs in the outcome record only", b.ID, st, word)
		return No
	}
	return Yes
}

// changeGate judges a change against its base: a human's decision is not dodged, nobody
// verifies their own work, nobody edits their own check. An approval lives on the forge, so
// the forge is read unless the caller says not to.
func changeGate(c *Call) int { return c.judge("REFUSED") }

// corroborate asks the same of a pull request, or of one decision record.
func corroborate(c *Call) int {
	if c.Record == "" {
		return c.judge("MISSING-CORROBORATION")
	}
	c.Forge = true
	t, b, err := c.about(want{briefs: []string{c.Brief}}, c.Brief)
	if err != nil {
		return c.fail("%v", err)
	}
	rel := path.Clean(filepath.ToSlash(c.Record))
	i := slices.IndexFunc(t.Reg.Decisions, func(r tree.Record) bool { return r.Path == rel })
	switch {
	case i < 0:
		return c.fail("%s is not a decision record here", rel)
	case b.Design != t.Reg.Decisions[i].ID:
		c.say("%s: MISSING-CORROBORATION — %s does not name it as its design", rel, b.ID)
		return No
	}
	v := gate.New(t).Ruled(b.ID)
	if code := answer(v); code != Yes {
		word := map[int]string{No: "MISSING-CORROBORATION", Unchecked: "COULD-NOT-CHECK"}[code]
		c.say("%s: %s — %s", rel, word, reasons(v))
		return code
	}
	c.say("%s: CORROBORATED for %s", rel, b.ID)
	c.rulings(t, b)
	return Yes
}

func (c *Call) judge(word string) int {
	c.Forge = true
	if c.Onto != "" {
		c.Base = c.Onto
	}
	if c.set["inputs"] {
		if err := c.startInputs(); err != nil {
			return c.fail("%v", err)
		}
	}
	t, err := c.one(want{base: c.base(c.Roots[0]), change: true})
	if err != nil {
		return c.fail("%v", err)
	}
	if c.Onto != "" {
		at, err := c.commitAt(c.Roots[0], c.Onto)
		if err != nil {
			return c.fail("%v", err)
		}
		if t.Base == nil || t.Base.Rev != at {
			return c.fail("%s is not in the history of what is judged, so the change to it is not known: commit the write on top of it, as the account that will land it, and name that commit with --rev", c.Onto)
		}
	}
	code, seen := Yes, map[string]bool{}
	for _, f := range gate.Transitions(t) {
		if f.Sev != tree.Problem {
			continue
		}
		who := string(f.Brief)
		if who == "" {
			who = "(board)"
		}
		line := who + " " + word + " — " + f.Msg + " [" + f.Rule + "]"
		if f.Unknown {
			line = who + " COULD-NOT-CHECK — " + f.Msg + " [" + f.Rule + "]"
			if code == Yes {
				code = Unchecked
			}
		} else {
			code = No
		}
		if !seen[line] {
			c.say("%s", line)
		}
		seen[line] = true
	}
	if code == Yes {
		c.say("clean: nothing in this change needs a decision it does not have")
	}
	g, shown := gate.New(t), map[string]bool{}
	for b := range t.All() {
		if (b.InTable || b.Placeholder) && (!b.Archived || t.Base != nil) && g.Hinges(b) {
			c.rulings(t, b)
			shown[b.Design] = true
		}
	}
	for _, d := range t.Reg.Decisions { // one that comes in now is judged now, whichever brief cites it
		if !shown[d.ID] && t.Base != nil && !slices.ContainsFunc(t.Base.Reg.Decisions, func(o tree.Record) bool { return o.ID == d.ID && reflect.DeepEqual(o.Fields, d.Fields) }) {
			c.words(cards.Rulings(t, &tree.Brief{Design: d.ID}))
		}
	}
	if code == Yes && c.receipt != nil {
		if err := c.writeInputs(t); err != nil {
			return c.fail("what this was judged on could not be kept: %v", err)
		}
	}
	return code
}

// rulings shows a reviewer the text of what a person decided: the gate judges who wrote it and what
// it is about, and not what its words say.
func (c *Call) rulings(t *tree.Tree, b *tree.Brief) {
	for _, l := range gate.New(t).Later(b) {
		c.say("%s NOTICE — %s", b.ID, l)
	}
	c.words(cards.Rulings(t, b))
}

func (c *Call) words(rs []cards.Ruling) {
	for _, r := range rs {
		if !r.Read {
			c.say("%s RULING %s — its text was not read here; %s", r.Of, r.Link, cards.Weigh)
			continue
		}
		c.say("%s RULING %s — %s wrote this; %s:", r.Of, r.Link, r.By, cards.Weigh)
		for l := range strings.Lines(r.Text) {
			c.say("  | %s", tree.Visible(strings.TrimRight(l, "\r\n")))
		}
	}
}

// briefInfo is a brief as other tools read it.
type briefInfo struct {
	Key         string            `json:"key"`
	File        string            `json:"file"`
	Schema      string            `json:"schema"`
	Title       string            `json:"title"`
	Wave        int               `json:"wave"`
	Effort      string            `json:"effort"`
	Gate        string            `json:"gate"`
	Risk        map[string]string `json:"risk"`
	ExecTier    string            `json:"exec_tier"`
	ExecTierWhy string            `json:"exec_tier_why"`
	Depends     []string          `json:"depends"`
	Unblocks    []string          `json:"unblocks"`
	Issues      []string          `json:"issues"`
	Row         *briefRow         `json:"row"`
}

type briefRow struct {
	Status   fact.Status `json:"status"`
	Verified string      `json:"verified"`
	Reviewed string      `json:"reviewed"`
	Wave     int         `json:"wave"`
	Effort   string      `json:"effort"`
}

func infoOf(b *tree.Brief) briefInfo {
	yes := map[bool]string{true: "yes", false: "no"}
	risk := map[string]string{}
	if b.RiskSet {
		risk = map[string]string{"regulatory": yes[b.Risk.Regulatory], "customer": yes[b.Risk.Customer],
			"irreversible": yes[b.Risk.Irreversible], "sensitive-data": yes[b.Risk.SensitiveData]}
	}
	schema := b.Schema
	if schema == "" && b.Path != "" {
		schema = "legacy" // the oldest format, which does not name itself
	}
	i := briefInfo{string(b.ID), b.Path, schema, b.Title, b.Wave, b.Effort, b.Gate, risk, b.ExecTier, b.ExecTierWhy,
		append([]string{}, b.Depends...), append([]string{}, b.Unblocks...), append([]string{}, b.Issues...), nil}
	if b.InTable || b.Stream != nil && b.Stream.Native {
		r := briefRow{Status: b.State.Status, Wave: b.Wave, Effort: b.Effort}
		if b.State.Status.Rank() >= fact.Verified.Rank() {
			r.Verified = by(record.Proof(b.Events))
		}
		r.Reviewed = by(b.State.Review)
		i.Row = &r
	}
	return i
}

func by(e *fact.Event) string {
	if e == nil {
		return ""
	}
	who := e.By.Login
	if who == "" && e.By.Kind == "human" {
		who = "human:" + e.By.For
	}
	return strings.TrimSpace(e.At.Format("2006-01-02") + " " + who + " " + e.Commit)
}

// onlyFile says when more than one file has the brief's number, so that nobody reads the wrong one.
func onlyFile(t *tree.Tree, b *tree.Brief) error {
	if t.Paths == nil {
		return errors.New("the files were not listed, so whether another one is brief " + string(b.ID) + " too is not known")
	}
	var same []string
	for p := range t.Paths {
		if hasNumber(p, path.Dir(b.Path), b.ID.Num()) {
			same = append(same, p)
		}
	}
	if len(same) < 2 {
		return nil
	}
	slices.Sort(same)
	return fmt.Errorf("more than one file is brief %s: %s", b.ID, strings.Join(same, ", "))
}

func showBrief(c *Call) int {
	if len(c.Args) == 0 || c.Attribution && !c.Verified {
		return c.fail("name at least one brief as <stream>/<NN>; --check-attribution goes with --check-verified")
	}
	t, err := c.one(want{briefs: c.Args})
	if err != nil {
		return c.fail("%v", err)
	}
	var infos []briefInfo
	code := Yes
	for _, ref := range c.Args {
		b, err := c.brief(t, ref)
		if err == nil {
			err = onlyFile(t, b)
		}
		if err != nil {
			code = c.fail("%v", err)
			continue
		}
		if at := b.State.Status; c.Verified && at.Rank() < fact.Verified.Rank() {
			c.warn("brief: %s: it is %s, not verified\n", ref, at)
			code = max(code, No)
			continue
		}
		if c.Verified {
			g := gate.New(t)
			v, _ := g.Closure(b)
			if c.Attribution && answer(v) == Yes {
				page, err := os.ReadFile(filepath.Join(t.Root, filepath.FromSlash(b.Path)))
				if err != nil {
					code = c.fail("%v", err)
					continue
				}
				v = g.Attributed(b.ID, legacy.EvidenceLines(string(page)))
			}
			if n := answer(v); n != Yes {
				c.warn("brief: %s: %s\n", ref, reasons(v))
				code = max(code, n)
				continue
			}
		}
		i := infoOf(b)
		i.Key = ref
		infos = append(infos, i)
	}
	if code != Yes {
		for _, i := range infos { // so that nobody takes one that is not named for a brief that is not there
			c.warn("brief: %s was found, in %s; nothing is printed, because of the others\n", i.Key, i.File)
		}
		return code
	}
	var v any = infos
	if len(infos) == 1 {
		v = infos[0]
	}
	return c.pretty(v)
}

// humanName says what a person is called in records, by forge account.
func humanName(c *Call) int {
	if strings.TrimSpace(c.Login) == "" {
		return c.fail("human-name needs --login")
	}
	cfg, bad := tree.ReadConfig(nil)
	if cfg.Bad || len(bad) > 0 {
		return c.fail("the trust configuration was not read: %s", strings.Join(bad, "; "))
	}
	for name, a := range cfg.Humans {
		if strings.EqualFold(a.Login, strings.TrimSpace(c.Login)) {
			c.say("%s", name)
			return Yes
		}
	}
	c.warn("statusgen: no name is mapped to this login\n")
	return No
}

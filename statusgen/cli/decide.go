package cli

import (
	"encoding/json"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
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
		out = append(out, r.Detail+" ("+r.Code+", "+r.Owner+")")
	}
	return strings.Join(out, "; ")
}

// verifyClosure answers whether a brief is verified and may be.
func verifyClosure(c *Call) int {
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	b, err := c.brief(t, c.Brief)
	if err != nil {
		return c.fail("%v", err)
	}
	st := b.State.Status
	if st.Rank() < fact.Verified.Rank() {
		c.say("%s: NOT accepted — it is %s, not verified", b.ID, st)
		return No
	}
	v := gate.Decide(t, b.ID, fact.Verified)
	if code := answer(v); code != Yes {
		c.say("%s: NOT accepted — %s", b.ID, reasons(v))
		return code
	}
	c.say("%s: accepted — %s, every requirement holds", b.ID, st)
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
	switch {
	case st != fact.Verified && st != fact.Done:
		c.say("%s: landable — it is %s", b.ID, st)
	case c.After != "" && !b.Stream.Native:
		return c.fail("%s still keeps its runs in the brief file; pass the run's --verdict", b.ID)
	case c.After != "":
		c.say("%s: landable — a brief file carries no verdict; runs are records", b.ID)
	case word == "PASS" || word == "FAIL":
		c.say("%s: landable — it is %s, the run says %s", b.ID, st, word)
	default:
		c.say("%s: NOT landable — it is %s and the run says %s, which is neither PASS nor FAIL", b.ID, st, word)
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
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	b, err := c.brief(t, c.Brief)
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
	return Yes
}

func (c *Call) judge(word string) int {
	c.Forge = true
	t, err := c.one(want{base: c.base(c.Roots[0])})
	if err != nil {
		return c.fail("%v", err)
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
	return code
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
	i := briefInfo{string(b.ID), b.Path, b.Schema, b.Title, b.Wave, b.Effort, b.Gate, risk, b.ExecTier, b.ExecTierWhy,
		append([]string{}, b.Depends...), append([]string{}, b.Unblocks...), append([]string{}, b.Issues...), nil}
	if b.InTable || b.Stream != nil && b.Stream.Native {
		r := briefRow{Status: b.State.Status, Wave: b.Wave, Effort: b.Effort}
		if b.State.Status.Rank() >= fact.Verified.Rank() {
			r.Verified = by(b.State.LastRun)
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

func showBrief(c *Call) int {
	if len(c.Args) == 0 || c.Attribution && !c.Verified {
		return c.fail("name at least one brief as <stream>/<NN>; --check-attribution goes with --check-verified")
	}
	t, err := c.one(want{})
	if err != nil {
		return c.fail("%v", err)
	}
	var infos []briefInfo
	code := Yes
	for _, ref := range c.Args {
		b, err := c.brief(t, ref)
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
			v := gate.Decide(t, b.ID, fact.Verified)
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
		return code
	}
	var v any = infos
	if len(infos) == 1 {
		v = infos[0]
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return c.fail("%v", err)
	}
	c.say("%s", b)
	return Yes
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

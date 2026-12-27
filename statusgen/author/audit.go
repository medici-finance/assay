package author

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

type auditPR struct {
	Number      int    `json:"number"`
	HeadRefName string `json:"headRefName"`
	HeadRefOid  string `json:"headRefOid"`
	Files       []struct {
		Path string `json:"path"`
	} `json:"files"`
}

type affected struct {
	Basis      []string  `json:"basis"`
	PR         int       `json:"pr"`
	Head       string    `json:"head"`
	Brief      fact.ID   `json:"brief"`
	Successors []fact.ID `json:"successors"`
	Treatment  string    `json:"treatment"`
}

type audit struct {
	Schema   string     `json:"schema"`
	Coverage string     `json:"coverage"`
	PRs      int        `json:"snapshot_prs"`
	Affected []affected `json:"affected"`
}

// WithdrawalAudit lists the open pull requests that still work on a withdrawn brief. snapshot is
// `gh pr list --json number,headRefName,headRefOid,files`.
func WithdrawalAudit(t *tree.Tree, snapshot []byte) tree.Plan {
	var p tree.Plan
	var prs []auditPR
	if err := json.Unmarshal(snapshot, &prs); err != nil || prs == nil {
		return p.Fail(CouldNot, "withdrawal-audit: the snapshot must be a JSON array of pull requests.")
	}
	for _, pr := range prs {
		if n := len(pr.HeadRefOid); pr.Number < 1 || n < 40 || n > 64 || strings.Trim(pr.HeadRefOid, "0123456789abcdef") != "" || pr.Files == nil {
			return p.Fail(CouldNot, "withdrawal-audit: each pull request needs its number, the full id of its head and its files.")
		}
	}
	out := audit{Schema: "withdrawal-audit-v1", PRs: len(prs), Affected: []affected{},
		Coverage: "snapshot-only; re-read heads and claims before acting; unlisted PRs and indirect consumers are could-not-check"}
	for _, pr := range prs {
		for _, s := range t.Streams {
			for _, b := range s.Briefs {
				if b.State.Status != fact.Withdrawn || b.Placeholder {
					continue
				}
				if basis := touches(pr, b); basis != nil {
					out.Affected = append(out.Affected, affected{Basis: basis, PR: pr.Number, Head: pr.HeadRefOid, Brief: b.ID, Successors: successors(b),
						Treatment: "reconcile surviving work, evidence and active claim; rebase/retarget or propose disposition with independent confirmation; never auto-close"})
				}
			}
		}
	}
	slices.SortFunc(out.Affected, func(a, b affected) int { return cmp.Or(a.PR-b.PR, cmp.Compare(a.Brief, b.Brief)) })
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return p.Fail(CouldNot, "withdrawal-audit: %v.", err)
	}
	p.Say("%s", raw)
	return p
}

func touches(pr auditPR, b *tree.Brief) (basis []string) {
	words := func(s string) string {
		return "-" + strings.Map(func(r rune) rune {
			if r == '/' || r == '_' {
				return '-'
			}
			return r
		}, s) + "-"
	}
	if strings.Contains(words(pr.HeadRefName), words(string(b.ID))) {
		basis = append(basis, "branch identity")
	}
	num := b.ID.Num()
	for _, f := range pr.Files {
		in, ok := strings.CutPrefix(path.Clean(f.Path), b.Stream.Path+"/")
		switch {
		case !ok:
		case in == "README.md":
			basis = append(basis, "stream README (conservative overlap)")
		case fileNum(path.Base(in)) == num, strings.HasPrefix(in, "evidence/"+num+"."), strings.HasPrefix(in, "evidence/"+num+"-"), strings.HasPrefix(in, "records/"+num+"/"):
			basis = append(basis, "brief/evidence path")
		}
	}
	return basis
}

func successors(b *tree.Brief) []fact.ID {
	out := []fact.ID{}
	if e := b.State.Since; e != nil && e.State != nil {
		out = append(out, e.State.Succ...)
	}
	if b.Withdrawal != nil {
		for _, s := range b.Withdrawal.SupersededBy {
			if id := fact.ID(s); !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// PreviewStamps lists what this change says a named person did. The reviewer of the change will ask
// that person, so the author should have asked first. t must be loaded with its base.
func PreviewStamps(t *tree.Tree) tree.Plan {
	var p tree.Plan
	if t.Base == nil {
		return p.Fail(CouldNot, "preview-stamps: there is no base to compare with: name one as refs/remotes/<remote>/<branch>.")
	}
	for _, g := range t.Gaps {
		if g.Blocks {
			return p.Fail(CouldNot, "preview-stamps: %s could not be read: %s.", g.Path, g.Why)
		}
	}
	n := 0
	say := func(where, who string) {
		n++
		p.Say("%s: human:%s needs corroboration", where, who)
	}
	for _, f := range t.Changed {
		if t.Paths[f] == tree.Absent || strings.HasSuffix(f, "_test.go") || examples(t, f) {
			continue
		}
		now, err := t.Read(f)
		if err != nil {
			return p.Fail(CouldNot, "preview-stamps: %s could not be read: %v.", f, err)
		}
		was := map[string]int{}
		if t.Base.Paths[f] != tree.Absent {
			raw, err := t.Base.Read(f)
			if err != nil {
				return p.Fail(CouldNot, "preview-stamps: %s could not be read at the base: %v.", f, err)
			}
			for l := range strings.Lines(string(raw)) {
				for _, c := range stamps(t, l) {
					was[c.key]++
				}
			}
		}
		nr := 0
		for l := range strings.Lines(string(now)) {
			nr++
			for _, c := range stamps(t, l) {
				if was[c.key]--; was[c.key] < 0 {
					say(fmt.Sprintf("%s:%d", f, nr), c.who)
				}
			}
		}
	}
	// A decision that changed at all needs its decider's word again, even if that line did not change.
	for _, d := range t.Reg.Decisions {
		by, _ := d.Fields["decided-by"].(string)
		if _, who, ok := strings.Cut(by, "human:"); ok && slices.Contains(t.Changed, d.Path) {
			say(d.Path+" (decided-by)", who)
		}
	}
	for b := range t.Rows() {
		old := t.Base.ByID[b.ID]
		for _, e := range b.Events {
			if b.Stream.Native && e.By.Kind == "human" && (old == nil || !slices.ContainsFunc(old.Events, func(o fact.Event) bool { return fact.Digest(o) == fact.Digest(e) })) {
				say(fmt.Sprintf("%s: %s of %s", b.ID, e.Kind, e.At.Format(time.DateOnly)), cmp.Or(e.By.For, e.By.Login))
			}
		}
	}
	p.Say("%d claim(s) for online corroboration. PR approvals and other CI gates are checked separately.", n)
	p.Exit = min(n, Found)
	return p
}

// examples: only a marker file below a stream declares a corpus of examples. A path that merely
// looks like one, such as testdata, is read like any other.
func examples(t *tree.Tree, f string) bool {
	for d := path.Dir(f); strings.HasPrefix(d, "docs/streams/"); d = path.Dir(d) {
		if t.Paths[d+"/.statusgen-fixtures"] != tree.Absent {
			return true
		}
	}
	return false
}

type stamp struct{ who, key string }

// stamps finds the people one line names as having acted. The key says what makes it the same
// claim: in a table its row and cell, so that a change elsewhere in the row is no new claim.
func stamps(t *tree.Tree, l string) (out []stamp) {
	cells := []string{l}
	if l = strings.TrimSpace(l); strings.HasPrefix(l, "|") {
		cells = strings.Split(strings.Trim(l, "|"), "|")
	}
	for i, c := range cells {
		for rest, seen := c, ""; ; {
			before, after, ok := strings.Cut(rest, "human:")
			if !ok {
				break
			}
			seen, rest = seen+before, after
			end := strings.IndexFunc(after, func(c rune) bool { return c != '_' && !unicode.IsLetter(c) && !unicode.IsDigit(c) }) // a look-alike letter is no way out
			who := after
			if end >= 0 {
				who = after[:end]
			}
			at := seen
			seen += "human:"
			if who == "" || at != "" && strings.Contains(letters+"_-", at[len(at)-1:]) || relayed(t, at, after) {
				continue
			}
			key := strings.TrimSpace(c)
			if len(cells) > 1 {
				key = fmt.Sprintf("%s|%d|%s", strings.TrimSpace(cells[0]), i, key)
			}
			out = append(out, stamp{strings.ToLower(who), key})
		}
	}
	return out
}

const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// relayed: "on-behalf-of human:<name>" says for whom an app spoke, not that the person acted. Only a
// person the roster knows can be spoken for.
func relayed(t *tree.Tree, before, after string) bool {
	if !strings.HasSuffix(strings.TrimRight(strings.ToLower(before), ": "), "on-behalf-of") || t.Config == nil {
		return false
	}
	who := after
	if i := strings.IndexAny(after, " \t)|"); i >= 0 {
		who = after[:i]
	}
	for name, a := range t.Config.Humans {
		if strings.EqualFold(name, who) || strings.EqualFold(a.Login, who) {
			return true
		}
	}
	return false
}

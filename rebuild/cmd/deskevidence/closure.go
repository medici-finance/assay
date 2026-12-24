package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

// A record that a brief is verified lands only where the brief already stands as verified. That is judged on a checkout
// of the branch's exact head, and the write then only goes on top of that commit.

type landedTree struct {
	root string
	head string // "" when the landing home itself is judged
}

// ref is where the forge is asked for the same tree.
func (t landedTree) ref(branch string) string {
	if t.head != "" {
		return t.head
	}
	return branch
}

func (t landedTree) remove() {
	if t.head != "" {
		_ = os.RemoveAll(t.root)
	}
}

const fetchedRefs = "refs/deskevidence-fetch/"

// landed gives the tree to judge a change on.
func (l *landing) landed(root string, c update) (landedTree, error) {
	if !isRecord(c.path) || len(verifiedIn(c)) == 0 {
		return landedTree{root: orHere(root)}, nil
	}
	t, err := l.pin(orHere(root), c)
	if err == nil && l.draft {
		t.remove()
		return landedTree{}, kit.Refused("refused: a verified outcome has no draft route from a human-gated branch: land it on the branch that holds " +
			"its Evidence")
	}
	return t, err
}

func (l *landing) pin(root string, c update) (none landedTree, err error) {
	tip, err := l.at.GetCommit(l.at.repo, l.branch)
	if err != nil || tip == nil || len(tip.SHA) != 40 {
		return none, kit.Unverifiable("cannot resolve exact landed closure commit", err)
	}
	now, err := l.at.read(c.path, tip.SHA, "the verified outcome destination", false, "")
	if err != nil && (!forge.NotFound(err) || c.exists) {
		return none, err
	}
	if exists := now != nil && now.Exists; exists != c.exists || exists && !bytes.Equal(now.Content, c.old) {
		return none, kit.Refused("verified outcome destination moved while resolving landed closure; reconcile before retrying")
	}
	baseline, err := l.baseline(root)
	if err != nil {
		return none, err
	}
	tmp, err := os.MkdirTemp("", "deskevidence-landed-")
	if err != nil {
		return none, kit.Unverifiable("cannot create landed closure checkout", err)
	}
	t := landedTree{tmp, tip.SHA}
	if err := git.CheckOutCommit(root, tmp, tip.SHA, baseline); err != nil {
		t.remove()
		return none, kit.Unverifiable("cannot read exact landed closure history", err)
	}
	return t, nil
}

// baseline is the ref of the landed main. A run over two repositories fetches it, and the branch, first.
func (l *landing) baseline(root string) (string, error) {
	if l.receipt.Binding.Version != 2 {
		return "refs/remotes/origin/main", nil
	}
	if git.ValidRefName("refs/heads/"+l.branch) != nil {
		return "", kit.Refused("refused: landing branch is not a valid branch name: " + l.branch)
	}
	specs := []string{"+refs/heads/main:" + fetchedRefs + "main"}
	if l.branch != "main" {
		specs = append(specs, "+refs/heads/"+l.branch+":"+fetchedRefs+"branch/"+l.branch)
	}
	if err := fetch(root, l.slug, specs); err != nil {
		return "", kit.Unverifiable("cannot fetch the landed repository's main for the landed closure", err)
	}
	return fetchedRefs + "main", nil
}

func fetch(root, slug string, specs []string) error {
	as, _, err := cred.SessionRole("deskevidence landed fetch")
	if err != nil {
		return err
	}
	from, err := forge.CheckoutRemote(root, slug, as)
	if err != nil {
		return err
	}
	r, err := git.Open(root)
	if err != nil {
		return err
	}
	return r.Fetch(from, false, specs...)
}

type outcomeLine struct {
	Brief   string `json:"brief"`
	Outcome string `json:"outcome"`
}

// verifiedIn lists the briefs that a change to a record file newly calls verified.
func verifiedIn(c update) (briefs []string) {
	added := c.new
	if c.exists {
		added = addedLines(c.old, c.new)
	}
	for line := range strings.SplitSeq(string(added), "\n") {
		var r outcomeLine
		if json.Unmarshal([]byte(line), &r) != nil || outcome.ClassOf(r.Outcome) != outcome.Pass {
			continue
		}
		if brief := trim(r.Brief); brief != "" && !slices.Contains(briefs, brief) {
			briefs = append(briefs, brief)
		}
	}
	return briefs
}

// guardVerified refuses a verified outcome whose brief is not closed on the branch, with the same files as at root.
func (l *landing) guardVerified(root string, t landedTree, c update) error {
	if !isRecord(c.path) {
		return nil
	}
	kept := countLines(c.old)
	var seen []string
	for line := range strings.SplitSeq(string(c.new), "\n") {
		if kept[line] > 0 {
			kept[line]--
			continue
		}
		if trim(line) == "" {
			continue
		}
		var r outcomeLine
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return kit.Refused("invalid verify-outcomes JSON record")
		}
		if outcome.ClassOf(r.Outcome) != outcome.Pass || slices.Contains(seen, r.Brief) {
			continue
		}
		seen = append(seen, r.Brief)
		file, err := l.child.closure(t.root, r.Brief)
		if err != nil {
			return err
		}
		for _, rel := range []string{file, path.Join(path.Dir(file), "README.md")} {
			local, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
			if err != nil {
				return kit.Unverifiable("cannot read closure source "+rel, err)
			}
			held, err := l.at.read(rel, t.ref(l.branch), "the verified outcome's landed closure", true, "")
			if err != nil {
				return err
			}
			if !held.Exists || !bytes.Equal(local, held.Content) {
				return kit.Refused("verified outcome requires closure already landed on target branch: " + rel + " differs; refresh --root after " +
					"landing the status and Evidence")
			}
		}
	}
	if seen == nil {
		return nil
	}
	problems, err := l.child.lint(t.root)
	if err != nil {
		return err
	}
	return requireClean(problems, seen...)
}

// gateVerified has statusgen confirm each closure that a record claims.
func (a *auditor) gateVerified(root string, c update) error {
	if !isRecord(c.path) {
		return nil
	}
	for _, brief := range verifiedIn(c) {
		yes, why, err := a.verifiedStands(root, brief)
		if err != nil {
			return err
		}
		if yes {
			continue
		}
		if why != "" {
			why = " — " + why
		}
		return kit.Refused("refused: landing " + c.path + ` would append an "outcome":"verified" row for ` + brief + ", but the tree at " + root +
			" does not present a lint-valid verified closure for it" + why + ". Do not record a verified sidecar row until the brief's board is flipped " +
			"to verified with an execution witness present (#1309 stuck-flip); a verify-fail row is unaffected.")
	}
	return nil
}

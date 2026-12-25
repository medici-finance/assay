package cli

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/tree"
)

const checkChangeUsage = "usage: statusgen check-change <stream>/<NN> --reason ID=TEXT [--reason ...]"

// checkChange puts on record what this change does to the checks of a delivered brief. It approves
// nothing: the gate refuses the change until somebody else has written the comment it prints.
func checkChange(c *Call) int {
	if len(c.Args) != 1 {
		return c.fail(checkChangeUsage)
	}
	base := c.base(c.Roots[0])
	if base == "" {
		return c.fail("there is no %s to compare with; fetch it, or pass --base", trunk)
	}
	t, err := c.one(want{base: base})
	if err != nil {
		return c.fail("%v", err)
	}
	b, err := c.brief(t, c.Args[0])
	if err != nil {
		return c.fail("%v", err)
	}
	if b.Stream == nil || b.Path == "" {
		return c.fail("%s has no brief file here", b.ID)
	}
	if !b.Stream.Native {
		return c.unconverted(b)
	}
	r, unread := gate.New(t).Rework(b)
	if len(unread) > 0 {
		return c.fail("%s", reasons(gate.Verdict{Reasons: unread}))
	}
	if !r.Fixed {
		return c.reworked(b, r, nil)
	}
	if len(r.Edits) == 0 {
		return c.fail("no check of %s differs from the base; if this change holds a check-change record of an edit that was taken back, delete that file", b.ID)
	}
	events, err := c.reasoned(b, r)
	if err != nil {
		return c.fail("%v", err)
	}
	var files []record.File
	if len(events) > 0 {
		by, err := c.changer(t)
		if err != nil {
			return c.fail("%v", err)
		}
		for i := range events {
			events[i].By = by
		}
		w := c.writer(t)
		judge, no := w.Judge, false
		w.Judge = func(next *tree.Tree, events []fact.Event) error {
			err := judge(next, events)
			no = err != nil
			return err
		}
		do := w.Append
		if c.DryRun {
			do = w.Plan
		}
		if files, err = do(events); no {
			c.warn("statusgen: %v\n", err)
			return No
		} else if err != nil {
			return c.fail("%v", err)
		}
	}
	return c.reworked(b, r, files)
}

// reasoned makes one event for each edit that is not on record. Every one needs its own reason, so
// an edit nobody meant to make cannot go along with the others.
func (c *Call) reasoned(b *tree.Brief, r gate.Rework) ([]fact.Event, error) {
	why := map[string]string{}
	for _, v := range c.Many["reason"] {
		id, text, _ := strings.Cut(v, "=")
		id, text = strings.TrimSpace(id), strings.TrimSpace(text)
		if id == "" || text == "" || why[id] != "" {
			return nil, errors.New("--reason " + v + " is not one reason for one check, as ID=TEXT")
		}
		if !slices.ContainsFunc(r.Edits, func(d fact.CheckChange) bool { return d.Check == id }) {
			return nil, errors.New("check " + id + " does not differ from the base, so there is nothing to give a reason for")
		}
		why[id] = text
	}
	var events []fact.Event
	var bare []string
	for _, d := range r.Missing {
		if d.Why = why[d.Check]; d.Why == "" {
			bare = append(bare, d.Check)
			continue
		}
		events = append(events, fact.Event{V: 1, Kind: fact.KCheckChange, Brief: b.ID, At: c.clock(), Basis: fact.Recorded, Change: &d})
	}
	if len(bare) > 0 {
		return nil, errors.New("check " + strings.Join(bare, ", ") + " of " + string(b.ID) + " changed, and no reason was given; nothing was recorded")
	}
	return events, nil
}

// changer is who makes the change. The gate keeps the approval from this account, so a doubt about
// it stops the record: it could never count.
func (c *Call) changer(t *tree.Tree) (fact.Actor, error) {
	by, err := c.account(t)
	if err != nil {
		return by, errors.New("the forge does not say whose token this is, so nobody can tell who made the change: " + err.Error())
	}
	if git := c.actor(t, ""); by.UID == 0 || git.UID != by.UID {
		return by, errors.New("the token is " + by.Login + "'s and git would commit as somebody else, so the record would not count; set git's user.email to that account's address first")
	}
	if c.set["for"] {
		var known bool
		if by.For, known = t.Config.Person(c.Text["for"]); !known {
			return by, errors.New("--for " + c.Text["for"] + " is nobody in the roster")
		}
	}
	return by, nil
}

// reworked is the answer, for a caller or for a person.
func (c *Call) reworked(b *tree.Brief, r gate.Rework, files []record.File) int {
	type edit struct {
		Check string `json:"check"`
		Old   string `json:"old"`
		New   string `json:"new"`
	}
	out := struct {
		Brief     fact.ID  `json:"brief"`
		Delivered bool     `json:"delivered"`
		Fixed     bool     `json:"fixed"`
		Changes   []edit   `json:"changes"`
		Files     []string `json:"files"`
		Digest    string   `json:"digest"`
		Approve   string   `json:"approve"`
		Issue     int      `json:"issue"`
		Human     bool     `json:"human"`
	}{b.ID, r.Delivered, r.Fixed, []edit{}, []string{}, gate.ChecksDigest(b.Checks), "", r.Issue, r.Human}
	if r.Fixed {
		out.Approve = r.Approve
	}
	for _, d := range r.Edits {
		out.Changes = append(out.Changes, edit{d.Check, d.Old, d.New})
	}
	for _, f := range files {
		out.Files = append(out.Files, f.Path)
	}
	if c.JSON {
		return c.json(out)
	}
	if !r.Fixed {
		c.say("%s is not delivered at the base, and nobody has to decide on it, so its checks may change without a record", b.ID)
		return Yes
	}
	for _, d := range out.Changes {
		c.say("check %s: %s → %s", d.Check, cmp.Or(d.Old, "new"), cmp.Or(d.New, "dropped"))
	}
	switch {
	case len(files) == 0:
		c.say("on record already")
	case c.DryRun:
		c.say("would record: %s\ndry-run: nothing written", paths(files))
	default:
		c.say("record: %s", paths(files))
	}
	who, where := "an account of the roster that neither made this change nor wrote the delivery", "the decision-issue the brief must name, its sign-off card or the pull request that delivered it"
	if r.Human {
		who = "a person who neither made this change nor wrote the delivery"
	}
	if r.Issue > 0 {
		where = "#" + strconv.Itoa(r.Issue) + ", the sign-off card or the pull request that delivered it"
	}
	c.say("held until %s comments on %s:\n%s", who, where, r.Approve)
	return Yes
}

// unconverted refuses to write a record where the board is still a table.
func (c *Call) unconverted(b *tree.Brief) int {
	return c.fail("could not check: this repository is not converted yet (%s is a table), run `statusgen migrate records-v1`", b.Stream.Path)
}

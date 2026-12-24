package main

import (
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

// queueHistory is the label history of an issue that is, or was before some bot decided it, on the decision queue.
func (t triaged) queueHistory(it item) (*forge.LabelHistory, error) {
	queued := len(it.pending()) > 0
	if !queued && !it.has(humanDecided) {
		return nil, nil
	}
	f, repo, err := open(t.repo)
	if err != nil {
		return nil, err
	}
	history, err := f.IssueLabelHistory(repo, t.number)
	if err != nil || history == nil || !history.Complete {
		return nil, kit.Unverifiable("could-not-check the decision issue's label history", err)
	}
	if queued {
		return history, nil
	}
	for _, e := range slices.Backward(history.Events) {
		if strings.EqualFold(e.Name, humanDecided) {
			if e.Removed || kit.IsBlessAuthorityIDStrict(e.AppliedBy, e.AppliedByID) {
				return nil, nil
			}
			return history, nil
		}
	}
	return nil, nil
}

// requireOwnAnswer holds a queued decision to an unedited comment of the human that picks one offered option and is their last word.
func requireOwnAnswer(it item, rul forge.Comment, thread []forge.Comment, at int, record ruling.Record) error {
	c, later := thread[at], thread[at+1:]
	human := func(c forge.Comment) bool { return kit.IsBlessAuthorityIDStrict(c.Author.Login, c.Author.ID) }
	created, errCreated := time.Parse(time.RFC3339, c.CreatedAt)
	updated, errUpdated := time.Parse(time.RFC3339, c.UpdatedAt)
	answer := strings.TrimSpace(c.Body)
	switch {
	case c.Minimized || c.Body != rul.Body || !human(c):
		return kit.Refused("refused: the cited human reply is hidden or changed")
	case record.EditState == ruling.Edited:
		return kit.Refused("refused: the question, relay or ruling changed after the decision")
	case record.Picked == ruling.Unparsed || record.Picked == ruling.Ambiguous:
		return kit.Refused("refused: the cited reply does not resolve to an offered choice")
	case record.EditState != ruling.Unedited:
		return kit.Unverifiable("could-not-check the edit history of the decision and ruling", nil)
	case slices.ContainsFunc(later, human):
		return kit.Refused("refused: the human has replied again since the cited decision")
	case ruling.LastQuestion(later) >= 0:
		return kit.Refused("refused: a newer decision question follows the cited ruling")
	case errCreated != nil || errUpdated != nil || !created.Equal(updated):
		return kit.Refused("refused: the cited reply must be unedited")
	case answer != strings.TrimSpace(ruling.VisibleText(c.Body)):
		return kit.Refused("refused: the decision must be the human’s own visible reply")
	}
	label := ""
	if strings.Contains(it.Body, "<!-- decision-gate:") {
		named := false
		if answer, named = strings.CutPrefix(answer, record.Brief+":"); record.Brief == "" || !named {
			return kit.Refused("refused: the ruling must name this decision's board ID")
		}
		answer = strings.TrimSpace(answer)
	} else if record.PickedVia == ruling.Ratified {
		if slices.Contains([]string{"ratified", "i ratify", "approved"}, strings.ToLower(answer)) {
			return nil
		}
	} else {
		label, _ = ruling.RulingLabel(answer)
	}
	answer = strings.TrimPrefix(answer, "Option ")
	for _, o := range record.Options {
		if record.Picked == o.ID && (strings.EqualFold(answer, o.ID) || label == o.ID) {
			return nil
		}
	}
	return kit.Refused("refused: the cited reply does not select one offered option unambiguously")
}

// requireLatestRound refuses a ruling given before the issue was last queued or reopened.
func (t triaged) requireLatestRound(f forge.Forge, repo forge.Repo, ruledAt string, labels *forge.LabelHistory) error {
	ruled, err := time.Parse(time.RFC3339, ruledAt)
	if err != nil {
		return kit.Unverifiable("could-not-check decision timestamp", err)
	}
	before := func(stamp string) error {
		at, err := time.Parse(time.RFC3339, stamp)
		if err != nil {
			return kit.Unverifiable("could-not-check when the decision was requeued", err)
		}
		if !at.Before(ruled) {
			return kit.Refused("refused: the decision must follow the latest request or reopening")
		}
		return nil
	}
	for _, e := range labels.Events {
		one := item{&forge.Issue{Labels: []string{e.Name}}}
		if !e.Removed && (e.Name == "" || len(one.pending()) > 0) {
			if err := before(e.CreatedAt); err != nil {
				return err
			}
		}
	}
	states, err := f.IssueStateEvents(repo, t.number)
	if err != nil || states == nil || !states.Complete {
		return kit.Unverifiable("could-not-check the decision issue's reopen history", err)
	}
	for _, e := range states.Events {
		if e.Kind == "reopened" {
			if err := before(e.CreatedAt); err != nil {
				return err
			}
		}
	}
	return nil
}

// moveLabels marks the issue decided before it takes it off the queue, and reads each change back.
func (t triaged) moveLabels(it item) error {
	for _, step := range []struct {
		name string
		want bool
	}{{humanDecided, true}, {needsDecision, false}, {decisionNeeded, false}} {
		if it.has(step.name) == step.want {
			continue
		}
		if err := kit.AllowWrite("deskclose", t.repo, t.number); err != nil {
			return err
		}
		change := forge.LabelChange{Remove: []string{step.name}}
		if step.want {
			change = forge.LabelChange{Add: []forge.LabelSpec{{Name: step.name, Color: "0e8a16", Description: "The driver recorded a decision on this issue"}}}
		}
		if err := t.label(change, "could-not-check decision label write for %s", step.name); err != nil {
			return err
		}
		t.log(kit.ResultOK, "wrote decision label change for "+step.name)
		var err error
		if it, err = fetch(t.repo, t.number, kit.TargetIssue); err != nil {
			return err
		}
		if !it.has(humanDecided) || it.has(step.name) != step.want {
			return kit.Unverifiablef(nil, "could-not-check: decision label %s did not reach its required state", step.name)
		}
	}
	return nil
}

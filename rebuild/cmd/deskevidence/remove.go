package main

import (
	"bytes"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

// remove deletes the record at old, which the one at newer replaced.
func (l *landing) remove(old, newer string) error {
	for _, p := range [][2]string{{"--remove-superseded", old}, {"--superseded-by", newer}} {
		if p[1] != path.Clean(p[1]) || !strings.HasSuffix(p[1], ".json") {
			return kit.Refused("refused: " + p[0] + " must be a clean repo-relative outcome record path ending .json, got " + p[1])
		}
		if err := outcome.CheckPath(p[1]); err != nil {
			return kit.Refused("refused: " + p[0] + " is not an outcome record path: " + err.Error())
		}
	}
	if old == newer {
		return kit.Refused("refused: --remove-superseded and --superseded-by name the same record")
	}
	if !sameSlot(old, newer) {
		return kit.Refused("refused: --superseded-by " + newer + " is not a record for the same brief as " + old)
	}
	if err := l.admit(old); err != nil {
		return err
	}
	if err := l.receipt.CheckTarget(old); err != nil {
		return kit.Refused("refused: " + old + " is not bound to the admitted run: " + err.Error())
	}
	if err := l.checkIdentity(); err != nil {
		return err
	}
	tip, err := l.at.GetCommit(l.at.repo, l.branch)
	if err != nil || tip == nil || len(tip.SHA) != 40 {
		return kit.Unverifiable("cannot resolve the exact branch head the removal is judged on", err)
	}
	was, file, err := l.at.recordAt(old, tip.SHA, "the superseded record")
	if err != nil {
		return err
	}
	is, _, err := l.at.recordAt(newer, tip.SHA, "the superseding record")
	if err != nil {
		return err
	}
	if was.Brief != is.Brief {
		return kit.Refusedf("refused: %s names brief %q and %s names %q; only a record for the same brief supersedes", old, was.Brief, newer, is.Brief)
	}
	latest, _ := outcome.Latest([]outcome.Record{was, is}, time.Now())
	if w, ok := latest[was.Brief]; !ok || w.Digest != is.Digest || w.Name != is.Name {
		return kit.Refused("refused: " + newer + " does not supersede " + old + " (the newer ts wins; a record is removed only when a newer record for " +
			"its brief stands)")
	}
	if err := l.checkVisibility(); err != nil {
		return err
	}
	signed, err := l.signature()
	if err != nil {
		return err
	}
	l.digest = kit.Sha256Hex(file.Content)
	if l.dry {
		l.noop = true
		l.detail = fmt.Sprintf("dry-run: would remove %s on %s via conditional forge write for %s (superseded by %s)", old, l.branch, l.slug, newer)
		l.plan("remove "+old, fmt.Sprintf("branch %s at %s (superseded by %s for %s)", l.branch, short(tip.SHA), newer, was.Brief), "")
		return nil
	}
	if err := l.open(); err != nil {
		return err
	}
	res, err := l.at.WriteFile(l.at.repo, forge.WriteFileInput{File: old, Branch: l.branch, Delete: true, ExpectedSHA: file.SHA, ExpectedHead: tip.SHA,
		Message: "Evidence: remove superseded verify-outcome record for " + was.Brief + "\n\nSuperseded-by: " + newer + signed})
	if err != nil {
		return err
	}
	if res == nil || res.DefaultBranchNotWritable || !res.Changed {
		return kit.Unverifiable("the pinned removal of "+old+" was not confirmed as a landed commit; reconcile the branch before retrying", nil)
	}
	by, err := l.at.attribution(res)
	l.detail = fmt.Sprintf("removed %s from %s on %s (sha %s) — %s", old, l.slug, l.branch, res.CommitSHA, by)
	if err != nil {
		return err
	}
	return l.say(l.detail)
}

// recordAt reads a record whose name must be the one that its content gives it.
func (s site) recordAt(p, sha, use string) (r outcome.Record, file *forge.FileContent, err error) {
	refuse := func(why string) (outcome.Record, *forge.FileContent, error) {
		return r, nil, kit.Refused("refused: " + use + " " + p + why)
	}
	file, err = s.read(p, sha, use, false, "")
	if err != nil && !forge.NotFound(err) {
		return r, nil, err
	}
	if err != nil || !file.Exists {
		return refuse(" is not on the branch at " + short(sha))
	}
	if r, err = outcome.Parse(file.Content); err != nil {
		return refuse(" is not an outcome record: " + err.Error())
	}
	if name, err := r.Path(); err != nil || name != p || !bytes.Equal(r.Canonical(), file.Content) {
		return refuse(" does not hold the outcome record its name derives")
	}
	r.Name, r.Source = path.Base(p), "record:"+p
	return r, file, nil
}

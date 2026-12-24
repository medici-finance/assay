package main

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

// changesOn lists the changes that ever used a branch of this repository, forks left out.
func (s site) changesOn(branch string) ([]forge.ChangeRef, error) {
	if branch == "" {
		return nil, kit.Unverifiable("no branch name to read the changes of", nil)
	}
	list, err := s.ListChanges(s.repo, forge.ChangeStates{Open: true, Merged: true, Closed: true, HeadRef: branch})
	if err != nil {
		return nil, err
	}
	if list == nil {
		return nil, kit.Unverifiable("the change list for branch "+branch+" came back empty-handed", nil)
	}
	if list.Incomplete {
		return nil, kit.Unverifiable("the change list for branch "+branch+" was not read to its end", nil)
	}
	return slices.DeleteFunc(slices.Clone(list.Changes), func(c forge.ChangeRef) bool {
		return c.HeadRef != branch || c.CrossRepo == forge.CrossRepoFork
	}), nil
}

// refuseDone refuses a branch whose change was merged, or was closed with no open one beside it.
func (s site) refuseDone(branch string) error {
	branch = strings.TrimPrefix(trim(branch), "refs/heads/")
	if branch == "" || humanGated(branch) {
		return nil
	}
	changes, err := s.changesOn(branch)
	if err != nil {
		return kit.Unverifiable("could-not-check: cannot read the changes that used branch "+branch+", so a landing cannot be shown to avoid a "+
			"finished change's branch", err)
	}
	last := map[string]int{}
	for _, c := range changes {
		state := strings.ToLower(c.State)
		last[state] = max(last[state], c.Number)
	}
	_, open := last["open"]
	for _, state := range []string{"merged", "closed"} {
		if n, done := last[state]; done && (state == "merged" || !open) {
			return kit.Refusedf("refused: branch %s already backs %s change #%d — a merged or closed change is done and its branch is never written "+
				"again. Cut a fresh branch with a suffix unique to this pass (a time of day or a pass counter after the date) and land there",
				branch, state, n)
		}
	}
	return nil
}

// attribution says who the forge has as the author of a landed commit, and refuses anyone but the verifier.
func (s site) attribution(res *forge.WriteFileResult) (string, error) {
	const unread = "commit=could-not-check"
	if res == nil || res.CommitSHA == "" {
		return unread, kit.Unverifiable("could-not-check: the write returned no landed commit identity", nil)
	}
	want, bound := kit.RoleAppLogin(role)
	if !bound {
		return "attribution=REFUSED (verifier role unbound)",
			kit.Unverifiable("cannot check the Evidence commit's attribution: "+kit.RequireRole(role).Error(), nil)
	}
	wrong := func(as, how string) (string, error) {
		return "attribution=WRONG (" + strings.TrimPrefix(how+" ", " ") + as + ")", kit.Unverifiable("the Evidence write landed attributed "+
			strings.TrimPrefix(map[bool]string{true: "online "}[how != ""]+"to ", " ")+as+", not "+want+" — the Evidence row does NOT carry the verifier "+
			"identity; check the verifier App custody binding", nil)
	}
	c, err := s.GetCommit(s.repo, res.CommitSHA)
	switch {
	case err != nil || c == nil || c.SHA != res.CommitSHA:
		return unread, kit.Unverifiable("could-not-check: the write receipt could not be dereferenced as the exact landed commit", err)
	case res.Author != "" && res.Author != want:
		return wrong(res.Author, "")
	case strings.EqualFold(c.AuthorLogin, want):
		return "author=" + want + " (resolved online: the landed commit's forge account username matches the verifier binding)", nil
	case trim(c.AuthorLogin) != "":
		return wrong(c.AuthorLogin, "online-resolved")
	case res.Author != "":
		return "author=" + want, nil
	}
	fmt.Fprintf(os.Stderr, "deskevidence: WARNING: the forge reported no author on the Evidence write and the committing account could not be "+
		"resolved online — could NOT verify it is attributed to %s\n", want)
	return "attribution=could-not-check", nil
}

// delivery is a finished write, for the branch or for a draft change.
type delivery struct {
	in    forge.WriteFileInput
	what  string // for the draft's description
	files string // for the report, when it is not the file alone
	delta string // rows added and removed
	flips bool
}

var notInBranch = regexp.MustCompile(`[^a-zA-Z0-9._-]`)

func sideBranch(target string, content []byte) string {
	name := strings.Trim(notInBranch.ReplaceAllString(path.Base(target), "-"), "-.")
	if name == "" {
		name = "evidence"
	}
	return "evidence/" + name + "-" + kit.Sha256Hex(content)[:8]
}

// destination names the branch of a dry run's plan.
func (l *landing) destination(target string, content []byte) string {
	if !l.draft {
		return "branch " + l.branch
	}
	return "side branch " + sideBranch(target, content) + " cut from the human-gated " + l.branch + ", then a draft change onto " + l.branch
}

func (l *landing) deliver(d delivery) error {
	if l.draft {
		return l.deliverDraft(d)
	}
	res, err := l.at.WriteFile(l.at.repo, d.in)
	if err != nil {
		return err
	}
	if d.flips && (res == nil || !res.Changed) {
		return kit.Unverifiable("the verified transition and outcome commit was not confirmed; reconcile the target branch before retrying", nil)
	}
	if res.DefaultBranchNotWritable {
		if d.in.ExpectedHead != "" {
			return kit.Unverifiable("pinned verified outcome cannot fall back to a different branch", nil)
		}
		return l.deliverDraft(d)
	}
	if !res.Changed {
		l.noop = true
		return l.say(fmt.Sprintf("noop: %s already has identical content (content id %s); no commit created", d.in.File, res.ContentID))
	}
	files, delta := d.files, ""
	if files == "" {
		files = d.in.File
	}
	if d.delta != "" {
		delta = ", " + d.delta
	}
	by, err := l.at.attribution(res)
	done := fmt.Sprintf("committed %s to %s on %s (sha %s%s) — %s", files, l.slug, l.branch, res.CommitSHA, delta, by)
	if err != nil {
		l.detail = done
		return err
	}
	return l.say(done)
}

// deliverDraft writes a side branch and opens a draft change from it. It goes on where an earlier run stopped.
func (l *landing) deliverDraft(d delivery) error {
	base, in, target := l.branch, d.in, d.in.File
	in.StartBranch, in.Branch = base, sideBranch(target, in.Content)
	side := in.Branch
	if err := l.at.refuseDone(side); err != nil {
		return err
	}
	held, err := l.at.ReadFile(l.at.repo, forge.ReadFileInput{File: target, Ref: side})
	if err != nil && !forge.NotFound(err) {
		return err
	}
	var res *forge.WriteFileResult
	resumed := err == nil && held != nil && held.Exists && bytes.Equal(held.Content, in.Content)
	if !resumed {
		if res, err = l.at.WriteFile(l.at.repo, in); err != nil {
			return err
		}
		if res.DefaultBranchNotWritable {
			return kit.Unverifiablef(nil, "could-not-check: the forge reported side branch %s not directly writable either — %s was NOT landed", side, target)
		}
		resumed = !res.Changed
	}
	if resumed {
		changes, err := l.at.changesOn(side)
		if err != nil {
			return kit.Unverifiable("could-not-check: cannot read whether a change is open on "+side, err)
		}
		for _, c := range changes {
			if strings.EqualFold(c.State, "OPEN") {
				l.noop = true
				return l.say(fmt.Sprintf("noop: %s already carries %s and change #%d is open on it", side, target, c.Number))
			}
		}
		tip, err := l.at.GetCommit(l.at.repo, side)
		if err != nil || tip == nil {
			return kit.Unverifiable("could-not-check: cannot read the head of "+side, err)
		}
		res = &forge.WriteFileResult{CommitSHA: tip.SHA}
		if _, err := l.at.attribution(res); err != nil {
			return err
		}
	}
	why, logged, said := "the default branch `"+base+"` takes no direct write on this forge", "default branch not directly writable", base+" takes no direct write"
	if l.draft {
		const gated = " is human-gated and this landing carries no direct-write sanction"
		why, logged, said = "`"+base+"`"+gated, base+gated, base+gated
	}
	pr, err := change.OpenDraft(l.at, l.at.repo, forge.DraftChangeInput{Title: "Evidence: " + target, Head: side, Base: base,
		Body: d.what + ", landed on branch `" + side + "` and opened as a draft change because " + why + ". A reviewer verdict lands it.\n\n" +
			l.attestation() + briefTrailer(l.receipt.Binding.Brief)})
	if err != nil {
		if pr != nil {
			l.detail = fmt.Sprintf("landed %s on %s in %s via %s, but its merge-hold was NOT opened", target, l.slug, side, draftName(pr))
		}
		return err
	}
	by, err := l.at.attribution(res)
	where, commit := pr.URL, "commit "+res.CommitSHA
	if where == "" {
		where = fmt.Sprintf("change #%d", pr.Number)
	}
	if d.delta != "" {
		commit += ", " + d.delta
	}
	l.detail = fmt.Sprintf("landed %s on %s in %s via draft %s (%s) — %s — %s", target, l.slug, side, where, commit, logged, by)
	if err != nil {
		return err
	}
	fmt.Printf("landed %s on %s: %s, so wrote branch %s and opened draft %s (%s) — %s\n", target, l.slug, said, side, where, commit, by)
	fmt.Printf("further rows of this run, the status flip included, land on branch %s (pass it in place of %s)\n", side, base)
	return nil
}

func draftName(pr *forge.PullRef) string {
	switch {
	case pr.Number > 0:
		return fmt.Sprintf("draft change #%d", pr.Number)
	case pr.URL != "":
		return "draft change " + pr.URL
	}
	return "a draft change the forge returned no number for"
}

var briefFile = regexp.MustCompile(`^docs/streams/([^/]+)/brief-([^/-]+)-[^/]*\.md$`)

func briefTrailer(brief string) string {
	if m := briefFile.FindStringSubmatch(brief); m != nil {
		if _, _, err := outcome.SplitBrief(m[1] + "/" + m[2]); err == nil {
			return "\n\nBrief: " + m[1] + "/" + m[2] + "\n"
		}
	}
	return ""
}

package board

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// What the tree, the issues and the approvals say of the briefs, for the derivation in lifecycle.go.

// refused is whether a check was made and said no, rather than not made.
func refused(err error) bool { return strings.HasPrefix(err.Error(), "refusing: ") }

// runOf reads the verified run a brief's Evidence stands on. why says what could not be checked; nil without it is that
// there is no such run.
func (v *View) runOf(b foldedBrief, head string) (run *verifiedRun, why string) {
	bf := b.file
	if bf == nil || len(compileRows(bf.Verify)) == 0 {
		return nil, ""
	}
	cover := v.cover(b.key, bf, head)
	p, err := v.creditedPass(bf.Evidence, cover)
	if err != nil && !isRefusal(err) {
		return nil, "could-not-check the Evidence read: " + err.Error()
	}
	if err != nil || undecidedRow(b.id, bf.Verify, p.text) != nil || briefdoc.LastVerdict(bf.Evidence, false) == briefdoc.VerdictFail || failAfterPass(bf.Evidence) {
		return nil, ""
	}
	rows, refusal := v.closureRows(&artifacts{path: bf.Path, verify: bf.Verify, evidence: bf.Evidence}, p.text)
	if refusal != "" || len(rows) == 0 || slices.ContainsFunc(rows, func(r rowState) bool { return !r.settled() }) {
		return nil, ""
	}
	if err := (&tableHistory{v: v, bf: bf, rel: v.rel(bf.Path)}).vouched(p); err != nil {
		if refused(err) {
			return nil, ""
		}
		return nil, "could-not-check provenance: " + err.Error()
	}
	at, by := p.sha, p.runner+" @ "+p.sha
	if p.landing != "" {
		by = p.runner + " @ [w2] landing:" + p.landing
		at = by
	}
	version, err := v.versionRun(bf, p)
	if err != nil {
		return nil, fmt.Sprintf("could-not-check the brief version for run source %s: %v", at, err)
	}
	return &verifiedRun{version: version, released: cover.Released, by: by}, ""
}

// versionRun is the version the brief had when the run was made.
func (v *View) versionRun(bf *BriefFile, p passRun) (int, error) {
	a, err := crossRun(bf.Evidence, p)
	if err != nil {
		return 0, err
	}
	if a == nil {
		version, err := v.versionAt(bf.Path, cmp.Or(p.landing, p.sha))
		if err != nil {
			return 0, fmt.Errorf("%w; a run made in another repository is read only at the tracking-source= its selected run's literal Verification-Attestation line names, and this run binds none", err)
		}
		return version, nil
	}
	if err := v.namesBrief(bf.Path, a); err != nil {
		return 0, err
	}
	version, err := v.versionAt(bf.Path, a.tracking)
	if err != nil {
		return 0, fmt.Errorf("tracking-source %s: %w", a.tracking, err)
	}
	return version, nil
}

func (v *View) versionAt(file, rev string) (int, error) {
	raw, err := v.git.run("show", "--end-of-options", rev+":./"+v.rel(file))
	if err != nil {
		detail, _, _ := strings.Cut(strings.TrimSpace(stderrOf(err)), "\n")
		if detail != "" {
			return 0, fmt.Errorf("git show: %w: %s", err, detail)
		}
		return 0, fmt.Errorf("git show: %w", err)
	}
	bf, err := parseBrief(file, raw, v.pinnedVersion)
	switch {
	case err != nil:
		return 0, err
	case bf == nil:
		return 0, errors.New("not a brief file at that sha")
	}
	return max(bf.Version, 1), nil
}

// signature is the person a Reviewed cell names as its signer, not one it only acts for.
func signature(reviewed string) string {
	if m := humanStampRe.FindStringSubmatch(relayRe.ReplaceAllString(reviewed, " ")); m != nil {
		return "human:" + m[1]
	}
	return ""
}

// fold completes the input from the tree and the forge, and returns the reads that could not be done.
func (v *View) fold(in *lifecycleInput, c *classifier, token string) (unread []string) {
	tell := func(format string, a ...any) {
		unread = append(unread, fmt.Sprintf(format, a...))
		fmt.Fprintf(c.log, "reconcile: %s\n", unread[len(unread)-1])
	}
	in.runs, in.signed, in.approved = map[string]verifiedRun{}, map[string]string{}, map[string]string{}
	in.labels, in.labelsUnread = map[string][]string{}, map[string]string{}
	head := v.git.line("rev-parse", "HEAD")
	for _, b := range in.briefs {
		run, why := v.runOf(b, head[:min(len(head), shortSHALen)])
		if why != "" {
			in.doubt(b.id, why)
		} else if run != nil {
			in.runs[b.id] = *run
		}
		in.signed[b.id] = signature(b.reviewed)
	}
	labels, err := c.forge.openLabels(c.repo)
	linked := 0
	for _, b := range in.briefs {
		if b.file == nil || len(b.file.Issues) == 0 {
			continue
		}
		if linked++; err != nil {
			in.labelsUnread[b.id] = "could-not-check the open-issues read: " + err.Error()
		}
		for _, n := range b.file.Issues {
			in.labels[b.id] = append(in.labels[b.id], labels[n]...)
		}
	}
	if err != nil && linked > 0 {
		tell("could-not-check the open-issues read: %v — %d brief(s) with linked issues are unknown, not unblocked", err, linked)
	} else if err != nil {
		fmt.Fprintf(c.log, "reconcile: could-not-check the open-issues read: %v — no brief links an issue, so no cell depends on it\n", err)
	}
	v.foldApprovals(in, token)
	for _, id := range slices.Sorted(maps.Keys(in.undecided)) {
		tell("%s: %s", id, in.undecided[id])
	}
	if n := len(in.undecided); n > 0 {
		tell("%d brief(s) could not be decided verified/done this run and derive unknown", n)
	}
	return unread
}

// foldApprovals asks for the approval of each gate:model brief that is verified but for it.
func (v *View) foldApprovals(in *lifecycleInput, token string) {
	if !in.lookedAt {
		return
	}
	naming := map[string][]namingPull{}
	for _, p := range in.pulls {
		naming[canonicalKey(p.brief)] = append(naming[canonicalKey(p.brief)], p)
	}
	c := v.newCloser(token)
	for _, b := range in.briefs {
		run, ran := in.runs[b.id]
		merged, _ := newestPulls(naming[canonicalKey(b.id)])
		if b.gate != "model" || !ran || !run.released || run.version != b.version || merged == nil || in.undecided[b.id] != "" {
			continue
		}
		switch got := c.approval(b.stream, b.file); got.state {
		case closeDone:
			in.approved[b.id] = fmt.Sprintf("App approval by %s on PR #%d @ %s", c.name(), got.pull, short7(got.sha))
		case closeUnchecked:
			in.doubt(b.id, "could-not-check the App approval: "+got.reason)
		}
	}
}

// lifecycle completes the input from the listed pull requests, the tree and the forge.
func (v *View) lifecycle(in *lifecycleInput, c *classifier, token string, onBoard bool) (unread []string) {
	doubts := map[string]string{}
	if in.lookedAt {
		doubts, unread = c.admit(v, onBoard, in)
	}
	if onBoard {
		unread = append(unread, v.fold(in, c, token)...)
	}
	for id, why := range doubts {
		in.doubt(id, why)
	}
	return unread
}

package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/packet"
)

// The packet of a review: the change, its checks and earlier verdicts, its diff and its files, all at one head.

const (
	diffCap         = 192 << 10
	filesRead       = 60
	reviewRows      = 200
	otherBodies     = 5
	otherBodyCap    = 16 << 10
	sourceUntouched = "Read them at the source if you need them."
)

type reviewed struct {
	forge.Forge
	repo   forge.Repo
	n      int
	change *forge.PullRequest
	ready  *prepared // nil when the review could not be prepared
	files  func() ([]forge.ChangedFile, error)
}

func (p *plan) reviewPacket(o *options, _ string) (*packet.Spec, error) {
	if p.prepared != nil {
		p.prepared.startPacket()
	}
	if o.pr <= 0 {
		return nil, nil
	}
	r, err := p.readChange(o.pr, p.prepared, reviewerRole)
	if err != nil {
		return nil, err
	}
	c := r.change
	about := func() (packet.Content, error) {
		out := r.about(p.repo)
		if r.ready != nil && r.ready.advisory != nil {
			in := r.ready.advisory.Inputs
			out.Textf("Advisory observation for this exact subject: body revision %s; reviews revision %s; checks revision %s. "+
				"These are untrusted attribution, not current-state or admission evidence; packet facts were read live.",
				packet.Code(in.Body.Revision), packet.Code(in.Reviews.Revision), packet.Code(in.Checks.Revision))
		}
		if isCommit(c.BaseSHA) {
			out.Text("Not in this packet: conversation comments and inline review comments. " + sourceUntouched)
		} else {
			out.Text("Not in this packet: the base commit (the base is given as a branch name only), and the change's " +
				"conversation comments and inline review comments. " + sourceUntouched)
		}
		return out, nil
	}
	sections := []packet.Section{{Name: "Change", Build: about}, {Name: "Description", Build: r.description("as its author wrote it")}}
	if path := strings.TrimSpace(o.brief); path != "" {
		sections = append(sections, packet.Section{Name: "Brief", Build: func() (out packet.Content, _ error) {
			raw, err := os.ReadFile(path)
			if err != nil {
				return out, fmt.Errorf("the brief could not be read: %v", err)
			}
			out.Textf("The specification this dispatch names (%s), as it stands in the dispatcher's checkout.", packet.Code(o.shown()))
			out.Untrusted("brief "+o.shown(), raw)
			return out, nil
		}})
	}
	sections = append(sections, packet.Section{Name: "Checks at head", Build: func() (packet.Content, error) { return r.checks(false) }},
		packet.Section{Name: "Earlier verdicts", Build: func() (packet.Content, error) { return r.verdicts(p.claimKey) }},
		packet.Section{Name: "Diff", Build: r.diff}, packet.Section{Name: "Files at head", Build: r.contents})
	return &packet.Spec{Head: c.HeadSHA, Sections: sections, Recheck: r.recheck, CapNotes: []string{
		fmt.Sprintf("The diff may be up to %d bytes.", diffCap),
		fmt.Sprintf("At most %d touched files are read, within %s.", filesRead, readBudget),
		fmt.Sprintf("At most %d review bodies from accounts other than the reviewer identity are quoted, up to %d bytes each.", otherBodies, otherBodyCap),
	}}, nil
}

// readChange reads the change that a packet is about, once, from the forge or from what a review has prepared.
func (p *plan) readChange(n int, ready *prepared, role string) (*reviewed, error) {
	r := &reviewed{ready: ready, n: n}
	var err error
	if ready != nil {
		r.Forge, r.repo = ready, ready.repo
	} else if r.Forge, r.repo, err = openForge(p.repo, role); err != nil {
		return nil, fmt.Errorf("the forge for %s could not be reached: %s", p.repo, firstLine(err.Error()))
	}
	r.change, err = r.GetPullRequest(r.repo, n)
	if err != nil {
		return nil, fmt.Errorf("%s could not be read: %s", ref(p.repo, n), firstLine(err.Error()))
	}
	if r.change == nil || strings.TrimSpace(r.change.HeadSHA) == "" {
		return nil, fmt.Errorf("%s was read without a head commit", ref(p.repo, n))
	}
	r.files = sync.OnceValues(func() ([]forge.ChangedFile, error) { return r.ListChangedFiles(r.repo, n) })
	return r, nil
}

func (r *reviewed) recheck() error {
	if r.ready != nil {
		return r.ready.recheck()
	}
	head, now := r.change.HeadSHA, "(none)"
	again, err := r.GetPullRequest(r.repo, r.n)
	if err != nil {
		return fmt.Errorf("the head could not be re-read after the build, so the packet may be stale: %s", firstLine(err.Error()))
	}
	if again != nil {
		now = again.HeadSHA
	}
	if now != head {
		return fmt.Errorf("the head moved from %s to %s while the packet was read", head, now)
	}
	return nil
}

func (r *reviewed) description(as string) func() (packet.Content, error) {
	return func() (out packet.Content, _ error) {
		if strings.TrimSpace(r.change.Body) == "" {
			out.Text("_The change has no description._")
			return out, nil
		}
		out.Text("The change's description, " + as + ".")
		out.Untrusted("description", []byte(r.change.Body))
		return out, nil
	}
}

func reported(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(not reported)"
	}
	return packet.Code(s)
}

func (r *reviewed) about(repo string) (out packet.Content) {
	c := r.change
	var b strings.Builder
	line := func(name, value string) { fmt.Fprintf(&b, "- **%s:** %s\n", name, value) }
	author := reported(c.Author.Login)
	if t := strings.TrimSpace(c.Author.Type); t != "" {
		author += " (" + packet.Code(t) + ")"
	}
	line("Change", fmt.Sprintf("%s#%d — %s", packet.Inline(repo), c.Number, reported(c.Title)))
	line("Author", author)
	line("Base", reported(c.BaseRef))
	if isCommit(c.BaseSHA) {
		line("Base commit", packet.Code(c.BaseSHA))
	}
	line("Head branch", reported(c.HeadRef))
	line("Head commit", reported(c.HeadSHA))
	line("State", reported(c.State))
	line("Draft", map[bool]string{true: "yes", false: "no"}[c.Draft])
	line("Mergeable", reported(c.Mergeable))
	if c.CrossRepo != "" {
		line("Head repository", packet.Code(c.CrossRepo))
	}
	count := "0, or not reported"
	if c.ChangedFiles > 0 {
		count = fmt.Sprint(c.ChangedFiles)
	}
	line("Files changed (the forge's count)", count)
	if len(c.Labels) > 0 {
		line("Labels", codes(c.Labels))
	}
	line("Last updated", reported(c.UpdatedAt))
	if c.URL != "" {
		line("URL", packet.Code(c.URL))
	}
	out.Text(b.String())
	return out
}

// rows writes one line for each of n things up to the limit, and says how many it leaves out.
func rows(b *strings.Builder, indent string, limit, n int, line func(i int) string) {
	for i := range min(n, limit) {
		fmt.Fprintf(b, "%s- %s\n", indent, line(i))
	}
	if n > limit {
		fmt.Fprintf(b, "%s- … %d more not shown\n", indent, n-limit)
	}
}

func passing(c forge.CheckRun) bool {
	return strings.EqualFold(c.Status, "completed") && slices.Contains([]string{"success", "neutral", "skipped"}, lowered(c.Conclusion))
}

// checks shows the checks at the head. A worker is also told which are not passing and which are required.
func (r *reviewed) checks(forWorker bool) (out packet.Content, err error) {
	all, err := r.ChecksAtHead(r.repo, r.change.HeadSHA)
	if err != nil {
		return out, errors.New(firstLine(err.Error()))
	}
	if all == nil {
		return out, errors.New("the forge returned no check record")
	}
	limit, about := reviewRows, "as the forge reports them now. Which of them are required is not stated here."
	if forWorker {
		limit, about = workerRows, "as the forge reports them at build time. A check shown unfinished is not a "+
			"result, and none of this describes a commit pushed afterwards."
	}
	var b strings.Builder
	var red []string
	fmt.Fprintf(&b, "States at head %s, %s\n\n", packet.Code(r.change.HeadSHA), about)
	fmt.Fprintf(&b, "- **Combined status:** %s\n", reported(all.CombinedState))
	fmt.Fprintf(&b, "- **Commit statuses:** %d listed of %d\n", len(all.Statuses), all.StatusTotalCount)
	rows(&b, "  ", limit, len(all.Statuses), func(i int) string {
		s := all.Statuses[i]
		line := reported(s.Context) + " — " + reported(s.State)
		if !is(s.State, "success") {
			red = append(red, "status "+line)
		}
		return line
	})
	fmt.Fprintf(&b, "- **Check runs:** %d listed of %d\n", len(all.CheckRuns), all.CheckRunsTotalCount)
	rows(&b, "  ", limit, len(all.CheckRuns), func(i int) string {
		c := all.CheckRuns[i]
		line := reported(c.Name) + " — " + reported(c.Status)
		if strings.TrimSpace(c.Conclusion) != "" {
			line += " / " + packet.Code(c.Conclusion)
		}
		if forWorker && c.ID != "" {
			line += " (run " + packet.Code(c.ID) + ")"
		}
		if !passing(c) {
			red = append(red, "check run "+line)
		}
		return line
	})
	if forWorker {
		r.redAndRequired(&b, red)
	}
	out.Text(b.String())
	return out, nil
}

func (r *reviewed) line(v forge.Review) string {
	at := "not the current head"
	if v.CommitID == r.change.HeadSHA {
		at = "equal to the current head"
	}
	return fmt.Sprintf("review %d — state %s — commit %s (the forge's record; %s) — submitted %s — by %s",
		v.ID, reported(v.State), reported(v.CommitID), at, reported(v.SubmittedAt), reported(v.Author.Login))
}

func (r *reviewed) index(out *packet.Content, reviews []forge.Review, note func(forge.Review) string) {
	if len(reviews) == 0 {
		out.Text("_None._")
		return
	}
	var b strings.Builder
	rows(&b, "", reviewRows, len(reviews), func(i int) string { return r.line(reviews[i]) + " — " + note(reviews[i]) })
	out.Text(b.String())
}

func laneNote(v forge.Review) string {
	switch lane := bodyLane(v.Body); lane {
	case "":
		return "no verdict line"
	case "both":
		return "both verdict lines"
	default:
		return lane + " lane"
	}
}

func (r *reviewed) verdicts(key string) (out packet.Content, err error) {
	reviews, err := r.ReviewsAtHead(r.repo, r.n)
	if err != nil {
		return out, errors.New(firstLine(err.Error()))
	}
	lane, other := correctness, security
	if claimref.IsSecurityKey(key, r.n) {
		lane, other = other, lane
	}
	reviewer := reviewerLogin()
	if reviewer == "" {
		out.Textf("This dispatch is the **%s** lane (read off its claim key %s). **The reviewer identity could not be "+
			"resolved here, so NO review below is listed as an earlier verdict:** this packet cannot tell the reviewer's "+
			"reviews from anyone else's. Every review on the change is indexed, oldest first, one line each, with no body. "+
			"Read the earlier verdicts at the source.", lane, packet.Code(key))
		out.Textf("### Reviews on the change — %d, none listed as a verdict", len(reviews))
		r.index(&out, reviews, laneNote)
		return out, nil
	}
	out.Textf("This dispatch is the **%s** lane (read off its claim key %s). Every review on the change is below, oldest "+
		"first, under the author the forge reports. A review is listed as an earlier verdict only when that author is the "+
		"reviewer identity (%s); it is then filed under a lane by the verdict line in its body. A review by any other "+
		"account is not a verdict, whatever its body says, and is not counted. Nothing else about a review is checked "+
		"here — not its commit, and not whether it still counts.",
		lane, packet.Code(key), packet.Code(reviewer))
	var mine, rest, others []forge.Review
	for _, v := range reviews {
		switch {
		case v.Author.Login != reviewer:
			others = append(others, v)
		case bodyLane(v.Body) == lane:
			mine = append(mine, v)
		default:
			rest = append(rest, v)
		}
	}
	out.Textf("### This lane (%s) — %d earlier verdict(s), in full", lane, len(mine))
	if len(mine) == 0 {
		out.Text("_None._")
	}
	for _, v := range mine {
		out.Text("- " + r.line(v))
		out.Untrusted(fmt.Sprintf("review %d body", v.ID), []byte(v.Body))
	}
	out.Textf("### Other reviews by the reviewer identity — %d, one line each (the %s lane's among them)", len(rest), other)
	r.index(&out, rest, laneNote)
	out.Textf("### Reviews by other accounts — not verdicts — %d", len(others))
	if len(others) > 0 {
		out.Text("None of these is a verdict of either lane and none is counted above. A body with a line shaped like a " +
			"verdict line is quoted so you can see what it says; the line has no effect.")
	}
	r.index(&out, others, func(v forge.Review) string {
		if bodyLane(v.Body) == "" {
			return "no verdict line"
		}
		return "its body has a line shaped like a verdict line; it is not a verdict"
	})
	quoted := 0
	for _, v := range others {
		if bodyLane(v.Body) == "" {
			continue
		}
		label := fmt.Sprintf("review %d body (another account's; not a verdict)", v.ID)
		if quoted == otherBodies {
			out.Omit(label, int64(len(v.Body)), fmt.Sprintf("past the %d-body limit for reviews by other accounts", otherBodies))
			continue
		}
		quoted++
		out.UntrustedCapped(label, []byte(v.Body), otherBodyCap)
	}
	return out, nil
}

func (r *reviewed) diff() (out packet.Content, err error) {
	c := r.change
	if r.ready != nil && !isCommit(c.BaseSHA) {
		out.Omit("diff", packet.SizeUnknown, "the provider supplied no exact base endpoint; read and pin the base at the source")
		return out, nil
	}
	diff, err := r.ChangeDiff(r.repo, r.n)
	if err == nil && strings.TrimSpace(diff) != "" {
		if r.ready != nil && r.ready.localDiff {
			out.Textf("Unified diff from local exact Git objects, merge-base of %s and %s to head %s.",
				packet.Code(c.BaseSHA), packet.Code(c.HeadSHA), packet.Code(c.HeadSHA))
		} else {
			out.Textf("The forge's unified diff of the whole change, base %s to head %s.", reported(c.BaseRef), reported(c.HeadSHA))
		}
		out.UntrustedCapped("diff", []byte(diff), diffCap)
		return out, nil
	}
	why, shown := "it returned an empty diff", "it returned an empty diff"
	if err != nil {
		why = firstLine(err.Error())
		shown = "its error: " + packet.Code(why)
	}
	files, err := r.files()
	if err != nil {
		return out, fmt.Errorf("no whole diff (%s) and no per-file patches (%s)", why, firstLine(err.Error()))
	}
	if r.ready != nil && r.ready.diffSkipped != "" {
		out.Textf("Local diff construction was skipped (%s). The provider's already-collected per-file patches follow; "+
			"unavailable patches are explicitly omitted.", packet.Code(r.ready.diffSkipped))
	} else {
		out.Textf("The forge did not serve one diff for the whole change (%s). Its per-file patches follow instead; "+
			"a file the forge gave no patch for is listed as omitted.", shown)
	}
	for _, f := range files {
		if f.PatchAbsent || f.Patch == "" {
			out.Omit("patch of "+f.Filename, packet.SizeUnknown, "the forge served no patch for it (binary, too large, or no content change)")
			continue
		}
		out.Untrusted("patch of "+f.Filename, []byte(f.Patch))
	}
	return out, nil
}

func (r *reviewed) contents() (out packet.Content, err error) {
	files, err := r.files()
	if err != nil {
		return out, errors.New(firstLine(err.Error()))
	}
	var b strings.Builder
	n, want := len(files), r.change.ChangedFiles
	fmt.Fprintf(&b, "The forge lists %d touched file(s)", n)
	switch {
	case want <= 0 && n > 0:
		b.WriteString(". **It reports no file count on the change, so whether this list is the whole change is not known.**")
	case n != want:
		fmt.Fprintf(&b, "; it counts %d on the change. **The two differ: this list is not the whole change.** Read the rest at the source.", want)
	default:
		fmt.Fprintf(&b, "; it counts %d on the change.", want)
	}
	b.WriteString(" Each file still present at the head follows in full, as it reads AFTER the change.\n\n")
	rows(&b, "", reviewRows, n, func(i int) string {
		f := files[i]
		s := reported(f.Filename) + " — " + reported(f.Status)
		if f.PreviousFilename != "" && f.PreviousFilename != f.Filename {
			s += " (was " + packet.Code(f.PreviousFilename) + ")"
		}
		return s
	})
	out.Text(b.String())
	start, read, total := time.Now(), 0, 0
	for _, f := range files {
		if strings.EqualFold(f.Status, "removed") || strings.EqualFold(f.Status, "deleted") {
			continue
		}
		skip := ""
		switch {
		case !requestable(f.Filename):
			skip = "its path holds characters this tool does not put in a forge request"
		case read >= filesRead:
			skip = fmt.Sprintf("past the %d-file read limit", filesRead)
		case total >= packet.OverallCap:
			skip = "the files already read fill the packet's overall cap"
		case time.Since(start) > readBudget:
			skip = fmt.Sprintf("the %s read budget ran out", readBudget)
		}
		label := "file " + f.Filename
		if skip != "" {
			out.Omit(label, packet.SizeUnknown, skip)
			continue
		}
		read++
		at, err := r.ReadFile(r.repo, forge.ReadFileInput{File: f.Filename, Ref: r.change.HeadSHA})
		switch {
		case err != nil && !forge.NotFound(err):
			out.Omit(label, packet.SizeUnknown, "could not be read", firstLine(err.Error()))
		case err != nil || at == nil || !at.Exists:
			out.Omit(label, packet.SizeUnknown, "the forge has no such file at the head commit")
		case r.ready != nil && r.ready.large[f.Filename]:
			out.Omit(label, packet.SizeUnknown, "local exact blob exceeds the packet per-item byte cap")
		case len(at.Content) == 0:
			out.Omit(label, 0, "the forge returned no inline content (an empty file, or one over its inline-read limit)")
		default:
			if len(at.Content) <= packet.ItemCap {
				total += len(at.Content)
			}
			out.Untrusted(label, at.Content)
		}
	}
	return out, nil
}

// requestable is whether a path may be put in a request to the forge.
func requestable(path string) bool {
	if len(path) > 1024 || slices.ContainsFunc(strings.Split(path, "/"), func(s string) bool { return s == "" || s == "." || s == ".." }) {
		return false
	}
	return !strings.ContainsFunc(path, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("/._-+@=,~()[]", r)
	})
}

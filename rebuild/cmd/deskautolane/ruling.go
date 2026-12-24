package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

const (
	rulingID     = "R-8"
	signed       = "ruling-signed"
	historyLimit = 50
)

var negation = regexp.MustCompile(`(?i)\b(reject(s|ed|ing)?|not[ \t]+(accepted|approved|enacted)|do[ \t]+not|don't|revok(e|es|ed|ing)|` +
	`withdraw(s|n)?|declin(e|es|ed)|veto(es|ed)?|rescind(s|ed)?)\b`)

// notAccepted says why a comment does not enact the ruling, or "".
func notAccepted(body string) string {
	first := ""
	for line := range strings.SplitSeq(body, "\n") {
		if strings.TrimSpace(line) != "" {
			first = line
			break
		}
	}
	if strings.TrimRight(first, " \t\r") != "Enact: "+rulingID {
		return "the artifact's first non-empty line is not `Enact: " + rulingID + "` typed bare (no quote, indent, backticks or other text on it, " +
			"and nothing before it)"
	}
	if word := negation.FindString(body); word != "" {
		return fmt.Sprintf("the artifact also carries %q — a word from the rejection/negation lexicon voids the acceptance line", kit.StripControl(word))
	}
	return ""
}

func (l *lane) defaultBranch(repo forge.Repo) (string, error) {
	key := strings.ToLower(repo.Slug())
	if l.defaults[key] == "" {
		branch, err := readDefaultBranch(l.forge, repo)
		if err != nil {
			return "", err
		}
		l.defaults[key] = branch
	}
	return l.defaults[key], nil
}

// checkEnacted refuses every write of the lane unless the blessing authority has accepted the ruling as it reads now.
func (l *lane) checkEnacted() error {
	repo := l.rulingsRepo
	where := repo.Slug() + ":" + l.rulings
	base, err := l.defaultBranch(repo)
	if err != nil {
		return unknown(signed, err, "the default branch of %s could not be resolved, so the rulings register cannot be read at it", repo.Slug())
	}
	register, found, err := l.readFile(repo, l.rulings, base)
	if err != nil {
		return unknown(signed, err, "the rulings register at %s could not be read", kit.StripControl(where))
	}
	if !found {
		return unknown(signed, nil, "no rulings register at %s on the default branch %s; an absent register is not an unsigned one",
			kit.StripControl(where), base)
	}
	signOff := ruling.ReadSignOff(register, rulingID)
	switch signOff.State {
	case ruling.SignOffMissing:
		return kit.Refusedf("refused: ruling-unsigned (condition %s) — %s's Sign-off line in %s (default branch %s) is EMPTY. The lane is inert until "+
			"a human records an acceptance artifact on that line; this refusal is the gate working.", signed, rulingID, kit.StripControl(where), base)
	case ruling.SignOffUnread:
		return unknown(signed, nil, "%s", signOff.Detail)
	}
	named, comments, err := l.signOffComment(signOff.URL)
	if err != nil {
		return err
	}
	switch kind := strings.TrimSpace(named.Author.Type); {
	case kind == "":
		return unknown(signed, nil, "the forge reported no author type for the sign-off artifact, so a human author cannot be established")
	case !strings.EqualFold(kind, "User"):
		return refused(signed, "the sign-off artifact is authored by %s (type %s); an App or Bot artifact is never a human authorization",
			kit.StripControl(named.Author.Login), kit.StripControl(kind))
	case !kit.IsBlessAuthorityIDStrict(named.Author.Login, named.Author.ID):
		return refused(signed, "the sign-off artifact is authored by %s (id %d), which is not the configured blessing authority",
			kit.StripControl(named.Author.Login), named.Author.ID)
	}
	if why := notAccepted(named.Body); why != "" {
		return refused(signed, "the sign-off artifact is not an acceptance of %s: %s", rulingID, why)
	}
	accepted, err := readTime(named.CreatedAt)
	if err != nil {
		return unknown(signed, nil, "the forge reported no readable creation time for the sign-off artifact (%q), so it cannot be placed after "+
			"the ruling's text", kit.StripControl(named.CreatedAt))
	}
	merged, by, err := l.textMerged(base, register)
	if err != nil {
		return err
	}
	if !accepted.After(merged) {
		return refused(signed, "the sign-off artifact was created %s, not after %s's current text merged (#%d, merged %s); an acceptance of an "+
			"earlier text does not accept this one", stamp(accepted), rulingID, by, stamp(merged))
	}
	l.ok(signed, ": the acceptance postdates %s's current text as the path history records it (#%d merged %s)", rulingID, by, stamp(merged))
	return checkNewest(comments, named, accepted)
}

func readTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, strings.TrimSpace(s)) }

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// signOffComment fetches the comment that the register names. It must be on the one configured issue.
func (l *lane) signOffComment(link string) (named forge.Comment, all []forge.Comment, err error) {
	names := rulingID + "'s Sign-off names "
	m := ruling.CommentLink.FindStringSubmatch(strings.TrimSpace(link))
	if m == nil {
		return named, nil, refused(signed, names+"%s, which is not a comment permalink; a thread is not an authorization", kit.StripControl(link))
	}
	repo := l.rulingsRepo
	if !strings.EqualFold(m[1], repo.Owner) || !strings.EqualFold(m[2], repo.Name) {
		return named, nil, refused(signed, names+"a comment in %s/%s, not in the register's own repo %s; a comment elsewhere is not this register's "+
			"decision", m[1], m[2], repo.Slug())
	}
	item, _ := strconv.Atoi(m[4])
	id, _ := strconv.ParseInt(m[5], 10, 64)
	if l.signOffIssue <= 0 {
		return named, nil, unknown(signed, nil, "no sign-off thread is configured (%s), so the acceptance comment's thread cannot be checked; an "+
			"unpinned thread enacts nothing", kit.EnvAutoApproveSignOff)
	}
	if item != l.signOffIssue {
		return named, nil, refused(signed, names+"a comment on #%d, not on the configured sign-off thread #%d; a comment on any other thread is not "+
			"the acceptance", item, l.signOffIssue)
	}
	if m[3] != "issues" {
		return named, nil, refused(signed, names+"a comment on pull request #%d; the sign-off thread must be an issue, because a pull-request "+
			"thread's comment listing can stop before its newest comments", item)
	}
	all, err = l.forge.ListCommentsTyped(forge.Repo{Owner: m[1], Name: m[2]}, item, forge.TargetIssue)
	if err != nil {
		return named, nil, unknown(signed, err, "the sign-off artifact could not be fetched; an unreadable authorization is not an authorization")
	}
	for _, c := range all {
		if c.DatabaseID == id {
			return c, all, nil
		}
	}
	return named, nil, unknown(signed, nil, "the sign-off permalink's comment was not found on its thread")
}

// checkNewest refuses when the authority has posted a later acceptance, also one with its first line indented.
func checkNewest(comments []forge.Comment, named forge.Comment, accepted time.Time) error {
	for _, c := range comments {
		if c.DatabaseID == named.DatabaseID || !strings.EqualFold(strings.TrimSpace(c.Author.Type), "User") ||
			!kit.IsBlessAuthorityIDStrict(c.Author.Login, c.Author.ID) || notAccepted(unindented(c.Body)) != "" {
			continue
		}
		later, err := readTime(c.CreatedAt)
		if err != nil {
			return unknown(signed, nil, "another acceptance by the blessing authority on the sign-off thread has no readable creation time, so the "+
				"named one cannot be shown to be the newest")
		}
		if later.After(accepted) {
			return refused(signed, "the sign-off artifact is superseded: the blessing authority posted a later acceptance on the sign-off thread "+
				"(comment %d, created %s); an acceptance the authority has since replaced enacts nothing", c.DatabaseID, stamp(later))
		}
	}
	return nil
}

// unindented drops the blanks before the first line that is not blank.
func unindented(body string) string {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			lines[i] = strings.TrimLeft(line, " \t")
			break
		}
	}
	return strings.Join(lines, "\n")
}

// rulingText is the ruling's section up to its sign-off line, wherever the register has one.
func rulingText(register string) (text string, found bool) {
	var out []string
	inside, done := false, false
	for line := range strings.SplitSeq(strings.ReplaceAll(register, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			inside, done = ruling.IsHeading(line, rulingID), false
			found = found || inside
		} else if ruling.IsSignOffLine(line) {
			done = true
		}
		if inside && !done {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n"), found
}

// textMerged finds when, and by which pull request, the ruling's present text came to the default branch.
func (l *lane) textMerged(base, register string) (at time.Time, by int, err error) {
	repo := l.rulingsRepo
	fail := func(err error, format string, a ...any) (time.Time, int, error) {
		return at, 0, unknown(signed, err, format, a...)
	}
	want, found := rulingText(register)
	if !found {
		return fail(nil, "the register carries no %s text to date", rulingID)
	}
	history, err := l.forge.ListFileCommits(repo, base, l.rulings, historyLimit)
	if err != nil {
		return fail(err, "the rulings register's history could not be read")
	}
	if len(history) == 0 {
		return fail(nil, "the forge reports no commit that touched the rulings register")
	}
	// The commits come newest first; the one before the first that has another text brought in this one.
	n := 0
	for ; n < len(history); n++ {
		old, found, err := l.readFile(repo, l.rulings, history[n].SHA)
		if err != nil {
			return fail(err, "the rulings register could not be read at %s", short(history[n].SHA))
		}
		text, has := rulingText(old)
		if !found || !has || text != want {
			break
		}
	}
	if n == 0 {
		return fail(nil, "the rulings register's newest recorded version does not match the default branch's")
	}
	if n >= historyLimit {
		return fail(nil, "the last %d changes to the rulings register leave %s's text unchanged, so where it last changed is past the history read",
			n, rulingID)
	}
	sha := history[n-1].SHA
	numbers, err := l.forge.ListCommitChanges(repo, sha)
	if err != nil {
		return fail(err, "the changes behind %s could not be read", short(sha))
	}
	for _, number := range numbers {
		pr, err := l.forge.GetPullRequest(repo, number)
		if err != nil {
			return fail(err, "change #%d behind %s could not be read", number, short(sha))
		}
		if !pr.Merged && strings.TrimSpace(pr.MergedAt) == "" || strings.TrimSpace(pr.BaseRef) != base {
			continue
		}
		merged, err := readTime(pr.MergedAt)
		if err != nil {
			return fail(nil, "change #%d is merged but reports no readable merge time", number)
		}
		if by == 0 || merged.After(at) {
			at, by = merged, number
		}
	}
	if by == 0 {
		return at, 0, refused(signed, "the latest change to %s's text (%s) has no change merged into %s behind it; a text that did not land through a "+
			"merged change is never enacted", rulingID, short(sha), base)
	}
	return at, by, nil
}

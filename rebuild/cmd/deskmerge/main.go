// deskmerge brings a pull request's branch up to date with its base, or reports how far it is from that.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

const (
	tool     = "deskmerge"
	rulingID = "R-5"
)

var clean = kit.StripControl

func main() {
	forge.MintRoleTokens()
	kit.Main(kit.Command{Name: tool, Usage: usage, NoRelease: true, Report: kit.PrintError, Run: run})
}

func run(args []string) error {
	err := refused("unknown verb %q — the verb set is CLOSED: check, merge", clean(args[0]))
	switch args[0] {
	case "check":
		err = check(args[1:])
	case "merge":
		err = merge(args[1:])
	}
	if err != nil {
		fmt.Fprint(os.Stderr, tool+": ") // which a stop flag's refusal goes without
	}
	return err
}

func refused(format string, a ...any) error {
	return kit.Refused("refused: " + fmt.Sprintf(format, a...))
}

func unknown(err error, format string, a ...any) error {
	return kit.Unverifiable("could-not-check: "+fmt.Sprintf(format, a...), err)
}

type options struct {
	repo, root, rulings string
	pr                  int
	probe, json, dry    bool
}

func (o options) name() string { return fmt.Sprintf("%s#%d", clean(o.repo), o.pr) }

func parse(verb string, args []string) (o options, err error) {
	fs := flag.NewFlagSet(tool+" "+verb, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.repo, "R", "", "")
	fs.StringVar(&o.root, "repo-root", "", "")
	fs.StringVar(&o.rulings, "rulings", "docs/streams/issue-flow/rulings.md", "")
	fs.BoolVar(&o.probe, "probe", false, "")
	fs.BoolVar(&o.json, "json", false, "")
	if verb == "merge" {
		fs.BoolVar(&o.dry, "dry-run", false, "")
	}
	var rest []string
	for {
		if err := fs.Parse(args); err != nil {
			return o, refused("%s", clean(err.Error()))
		}
		if fs.NArg() == 0 {
			break
		}
		rest, args = append(rest, fs.Arg(0)), fs.Args()[1:]
	}
	if strings.TrimSpace(o.repo) == "" {
		return o, refused("-R <owner/repo> is required")
	}
	if len(rest) != 1 {
		return o, refused("%s takes exactly one PR number, got %d positional arguments", verb, len(rest))
	}
	if o.pr, err = strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(rest[0]), "#")); err != nil || o.pr <= 0 {
		return o, refused("PR must be a positive number, got %s", clean(rest[0]))
	}
	if !kit.IsAllowedRepo(o.repo) {
		return o, refused("%s is outside the configured repo set — deskmerge does not widen it, and an "+
			"UNCONFIGURED set answers no for every repo", clean(o.repo))
	}
	return o, nil
}

func check(args []string) error {
	o, err := parse("check", args)
	if err != nil {
		return err
	}
	root, err := checkoutOf(o.repo, o.root)
	if err != nil {
		return err
	}
	p, err := o.fetchPR()
	if err != nil {
		return err
	}
	t, err := assess(root, o, p)
	defer t.close()
	if err != nil {
		t.print(o.json)
		return err
	}
	if no := o.eligible(p); no != nil {
		t.note("deskmerge merge would refuse this PR: " + no.Error())
	}
	if t.current {
		t.note("already current with " + p.BaseRef + " — nothing to merge")
	}
	t.print(o.json)
	if t.Mergeability == couldNotCheck || t.BehindState == couldNotCheck || t.DriftState == couldNotCheck || t.Semantic == couldNotCheck {
		return unknown(nil, "at least one dimension could not be examined; see the report above")
	}
	var failed []string
	if t.Mergeability == conflicted {
		failed = append(failed, "conflicts outside the compiled-in regenerable list ("+generated+"): "+
			strings.Join(t.Unlisted, " ")+" — this is worker work, not merge-currency work")
	}
	if t.Semantic == checkedFailed {
		failed = append(failed, t.ProbeDetail)
	}
	if failed != nil {
		return kit.Refused("checked-failed: " + strings.Join(failed, "; "))
	}
	return nil
}

func open(slug string) (forge.Forge, forge.Repo, error) {
	owner, name, ok := strings.Cut(slug, "/")
	if !ok || owner == "" || name == "" {
		return nil, forge.Repo{}, unknown(nil, "bad repo %s — want owner/name", clean(slug))
	}
	repo := forge.Repo{Owner: owner, Name: name}
	role, _, err := cred.SessionRole(tool)
	if err != nil {
		return nil, repo, unknown(err, "cannot resolve the deskmerge App role to read %s — the read path authenticates as a minted "+
			"App token, never an ambient forge-CLI identity", clean(slug))
	}
	f, _, err := forge.Open(repo, role)
	return f, repo, err
}

func (o options) fetchPR() (*forge.PullRequest, error) {
	f, repo, err := open(o.repo)
	var p *forge.PullRequest
	if err == nil {
		p, err = f.GetPullRequest(repo, o.pr)
	}
	if err != nil || p == nil {
		return nil, unknown(err, "cannot read %s's state — deskmerge will not act on a PR whose open/merged/draft status it could "+
			"not establish", o.name())
	}
	if p.Number == 0 {
		p.Number = o.pr
	}
	if p.HeadSHA == "" {
		return nil, unknown(nil, "%s reported no head oid — every currency verdict is relative to a head, and an unknown head makes "+
			"every one of them unverifiable", o.name())
	}
	return p, nil
}

// eligible refuses any pull request but an open draft from the same repository.
func (o options) eligible(p *forge.PullRequest) error {
	name := fmt.Sprintf("%s#%d", clean(o.repo), p.Number)
	state := strings.ToUpper(strings.TrimSpace(p.State))
	if p.Merged || p.MergedAt != "" {
		state = "MERGED"
	}
	switch state {
	case "OPEN":
	case "MERGED", "CLOSED":
		return refused("%s is %s — deskmerge never pushes to the branch of a PR that is no longer open (the deskpushguard shape)",
			name, strings.ToLower(state))
	default:
		return unknown(nil, "%s reported state %q, which is neither OPEN, MERGED nor CLOSED — an unrecognised state is not an open PR",
			name, clean(state))
	}
	if !p.Draft {
		return refused("%s is already flipped ready-for-review — R-5's flip bound forbids a desk merge here, because the merge would "+
			"replace the head that the desk's own approval-at-head check is evaluated against. Merge-currency belongs BEFORE the "+
			"review, not after the flip (tracker#1544).", name)
	}
	switch p.CrossRepo {
	case forge.CrossRepoSame:
		return nil
	case forge.CrossRepoFork:
		return refused("%s's head branch lives in a fork — deskmerge pushes only to the PR's own branch in the base repository", name)
	}
	return unknown(nil, "%s did not report which repository its head branch lives in — deskmerge pushes only to a branch it has "+
		"established is in the base repository", name)
}

// authorize gives the link of the comment by which the blessing authority enacted the ruling that permits a merge.
func authorize(rulings string) (string, error) {
	link, err := ruling.SignedOff(rulings, rulingID, tool)
	if err != nil {
		return "", err
	}
	c, err := comment(link)
	if err != nil {
		return "", err
	}
	what, who := rulingID+"'s sign-off artifact", clean(c.Author.Login)
	if !strings.EqualFold(c.Author.Type, "User") {
		return "", refused("%s is authored by %s (type %s) — an App or Bot artifact is never a human authorization, whatever "+
			"permissions it holds", what, who, clean(c.Author.Type))
	}
	if !kit.IsBlessAuthorityIDStrict(c.Author.Login, c.Author.ID) {
		return "", refused("%s is authored by %s (id %d), which is not the configured blessing authority. Reporting type=User is not "+
			"enough: the desk, the workers and the human share automation identities that also report type=User. The authorizing "+
			"artifact must be authored by the single roster-pinned human account.", what, who, c.Author.ID)
	}
	if c.URL == "" {
		return clean(link), nil
	}
	return c.URL, nil
}

func comment(link string) (c forge.Comment, err error) {
	m := ruling.CommentLink.FindStringSubmatch(strings.TrimSpace(link))
	if m == nil {
		return c, refused("%s is not a GitHub comment permalink (want https://github.com/<owner>/<repo>/issues|pull/<N>"+
			"#issuecomment-<id>). A link to a thread is not an authorization: a thread is written by whoever shows up.", clean(link))
	}
	slug := m[1] + "/" + m[2]
	number, err := strconv.Atoi(m[4])
	if err != nil || number <= 0 {
		return c, refused("%s names an invalid item number", clean(link))
	}
	id, err := strconv.ParseInt(m[5], 10, 64)
	if err != nil || id <= 0 {
		return c, refused("%s names an invalid comment id", clean(link))
	}
	// An "issues" link may name a pull request, so an issue that cannot be read is tried as one.
	kinds := []forge.Target{forge.TargetIssue, forge.TargetChange}
	if m[3] == "pull" {
		kinds = kinds[1:]
	}
	var comments []forge.Comment
	for _, kind := range kinds {
		f, repo, e := open(slug)
		if err = e; err == nil {
			comments, err = f.ListCommentsTyped(repo, number, kind)
		}
		if err == nil {
			break
		}
	}
	if err != nil {
		return c, unknown(err, "the authorizing comment at %s could not be fetched — deskmerge refuses. An unreadable authorization is "+
			"not an authorization; zero merges were performed", clean(link))
	}
	for _, c := range comments {
		if c.DatabaseID == id {
			return c, nil
		}
	}
	return c, refused("the authorization permalink names comment %s on %s, but no such comment is on that item — the link and the "+
		"artifact disagree, or the comment was deleted", m[5], clean(slug+"#"+m[4]))
}

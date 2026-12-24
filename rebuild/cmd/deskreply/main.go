// deskreply posts a comment, or keeps one workpad comment, on the change this worktree stands on.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

const (
	maxBody    = 16 * 1024
	maxComment = 65536
)

func main() {
	kit.Main(kit.Command{Name: "deskreply", NoStartup: true, NoGuard: true, Report: kit.PrintError, Run: run})
}

func run(args []string) error {
	if !kit.StartupOrHelp(args) {
		return kit.Exit(kit.ExitUnverifiable)
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version") {
		fmt.Println(kit.VersionLine("deskreply"))
		return nil
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return kit.Exit(kit.ExitRefused)
	}
	if kit.UsageHelp(args) {
		fmt.Fprintln(os.Stderr, usage)
		return nil
	}
	if err := kit.Guard(); err != nil {
		return err
	}
	if err := kit.RequireLoopIdentity("deskreply"); err != nil {
		return err
	}
	kit.WarnIfUnpinned(os.Stderr)
	a := &act{row: kit.Entry{Tool: "deskreply", Verb: "reply", ArgsDigest: kit.ArgsDigest(args)}}
	err := a.run(args)
	if kit.IsHelpRequest(err) {
		fmt.Fprintln(os.Stderr, usage)
		return nil
	}
	if a.row.Result == "" || err != nil {
		a.row.Result = kit.ResultForError(err)
	}
	if err != nil {
		a.row.Detail = err.Error()
	}
	_ = kit.LogOutwardAct(a.row)
	return err
}

type act struct {
	row    kit.Entry
	repo   string
	pr     int
	kind   forge.Target
	body   []byte
	forge  forge.Forge
	target forge.Repo
	role   string
	url    string
}

func (a *act) run(args []string) (err error) {
	if len(args) < 2 || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[1], "-") {
		return kit.Refused("refused: usage: deskreply <owner/repo> <pr> --body-file F")
	}
	fs := flag.NewFlagSet("deskreply", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	bodyFile := fs.String("body-file", "", "")
	override, _ := scan.RegisterOverride(fs, "deskreply", "reply")
	workpad := fs.Bool("workpad", false, "")
	dryRun := fs.Bool("dry-run", false, "")
	explain := fs.Bool("explain", false, "")
	kind := fs.String("kind", "", "")
	if err := fs.Parse(args[2:]); err != nil {
		if kit.IsHelpRequest(err) {
			return kit.ErrHelpRequested
		}
		return kit.Refused("refused: bad flags: " + err.Error())
	}
	defer func() { kit.MaybeExplain(os.Stderr, *explain, err) }()
	if fs.NArg() != 0 {
		return kit.Refused("refused: unexpected extra arguments after <owner/repo> <pr>")
	}
	if strings.TrimSpace(*bodyFile) == "" {
		return kit.Refused("refused: --body-file is required (no stdin/inline body)")
	}
	if err := override(); err != nil {
		return err
	}
	if *kind != "" {
		if a.kind, err = kit.ParseTargetKind(*kind); err != nil {
			return err
		}
		if a.kind == forge.TargetIssue {
			return kit.Refused("refused: --kind issue: deskreply only replies on your own " +
				"pull/merge request — to comment on an issue use deskfile attach --kind issue")
		}
	}
	a.repo = args[0]
	if a.pr, err = strconv.Atoi(args[1]); err != nil || a.pr <= 0 {
		return kit.Refused("refused: PR must be a positive integer, got " + args[1])
	}
	a.row.PR = &a.pr
	if !kit.IsAllowedRepo(a.repo) {
		return kit.Refused("refused: " + a.repo + " is not in the desk-tools repo set")
	}
	a.row.Repo = a.repo
	if err := a.readBody(*bodyFile); err != nil {
		return err
	}
	if *workpad && change.WorkpadMarkers(string(a.body)) == 0 {
		return kit.Refused("refused: --workpad body does not carry the exact-match workpad marker " +
			"line (" + change.WorkpadMarker + ") — copy the template in `deskreply --help` (WORKPAD BODY) before posting." +
			change.OfflineHint("deskreply", "--dry-run"))
	}
	if err := a.connect(); err != nil {
		return err
	}
	if *workpad {
		return a.workpad(*dryRun)
	}
	return a.reply(*dryRun)
}

func (a *act) readBody(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return kit.Unverifiable("cannot read --body-file", err)
	}
	size := st.Size()
	if size <= maxBody {
		if a.body, err = os.ReadFile(path); err != nil {
			return kit.Unverifiable("cannot read --body-file", err)
		}
		size = int64(len(a.body))
	}
	if size > maxBody {
		return kit.Refusedf("refused: body is %d bytes, over deskreply's %d-byte cap (the forge itself caps a comment "+
			"at %d characters) — write the body file fresh each time (`>`), never by appending the previous "+
			"workpad to it (`>>`)", size, maxBody, maxComment)
	}
	if err := scan.Check(scan.Write{Repo: a.repo, Kind: scan.KindComment, NumberHint: a.pr,
		Fields: []scan.Field{{Name: "body", Text: string(a.body)}}}); err != nil {
		return err
	}
	a.row.BodyDigest = kit.Sha256Hex(a.body)
	if err := checkBody(a.body); err != nil {
		return err
	}
	return change.CheckFindings(string(a.body), true)
}

func checkBody(body []byte) error {
	if len(body) > maxComment {
		return kit.Refusedf("refused: body is %d characters, over the forge's %d-character comment limit — "+
			"write the body file fresh each time (`>`), never by appending the previous workpad to it (`>>`)", len(body), maxComment)
	}
	if n := change.WorkpadMarkers(string(body)); n > 1 {
		return kit.Refusedf("refused: body carries the workpad marker line (%s) %d times — one workpad has exactly one; "+
			"a body that embeds the previous workpad was appended to, not rewritten (write it fresh, never re-read the old workpad into it)",
			change.WorkpadMarker, n)
	}
	return nil
}

// here reads where this worktree stands and which repository it belongs to.
func here() (at change.Checkout, repo string, err error) {
	fail := func(what string, err error) (change.Checkout, string, error) {
		return at, "", kit.Unverifiable(what, err)
	}
	dir, err := os.Getwd()
	if err != nil {
		return fail("cannot resolve working directory", err)
	}
	r, err := git.Open(dir)
	if err != nil || !r.InsideWorkTree() {
		return fail("not inside a git worktree", err)
	}
	if at.Branch, err = r.Branch(); err != nil {
		return fail("cannot resolve current branch", err)
	}
	if at.Head, err = r.Resolve("HEAD"); err != nil {
		return fail("cannot resolve HEAD commit", err)
	}
	origin, err := forge.SlugURL(r, "origin", false)
	if errors.Is(err, git.ErrScopeUnmerged) {
		return fail("origin could be changed by worktree-scope or include config", err)
	}
	if err != nil {
		return fail("cannot read remote.origin.url", err)
	}
	if repo, err = forge.RemoteSlug(origin); err != nil {
		return fail("cannot parse origin repo", err)
	}
	if !kit.IsAllowedRepo(repo) {
		return at, "", kit.Refused("refused: origin " + repo + " is not in the desk-tools repo set")
	}
	return at, repo, nil
}

func (a *act) open(role string) (err error) {
	if owner, name, _ := strings.Cut(a.repo, "/"); owner == "" || name == "" {
		return kit.Unverifiable("cannot parse owner/name from "+a.repo, nil)
	}
	c, err := forge.VerbCredential("deskreply", role, a.repo)
	if err != nil {
		return kit.Unverifiable("cannot mint "+role+" token for deskreply", err)
	}
	a.role = role
	var res forge.Resolution
	a.forge, res, err = c.Open(role, a.repo)
	a.target = res.Repo
	return err
}

func viewed(pr *forge.PullRequest, number int) (*forge.PullRequest, error) {
	if pr == nil || pr.State == "" || pr.HeadRef == "" {
		return nil, kit.Unverifiable(fmt.Sprintf("the forge reported PR #%d without a state or head branch", number), nil)
	}
	return pr, nil
}

// connect opens the forge as the role to post as, once the change is known to be this worktree's own.
func (a *act) connect() error {
	at, origin, err := here()
	if err != nil {
		return err
	}
	if origin != a.repo {
		return kit.Refusedf("refused: %s is not this worktree's origin (%s) — deskreply only replies on your own PR", a.repo, origin)
	}
	role, _, err := cred.SessionRole("deskreply")
	if err != nil {
		return err
	}
	if role != "verifier" {
		role = "worker"
	}
	if err := a.open(role); err != nil {
		return err
	}
	if err := change.PublicRepoGate(a.forge, a.target); err != nil {
		return err
	}
	pr, err := a.forge.GetPullRequest(a.target, a.pr)
	if err != nil {
		return kit.Unverifiable("cannot read PR state — refuse rather than guess", err)
	}
	if pr, err = viewed(pr, a.pr); err != nil {
		return err
	}
	a.url, a.row.Detail = pr.URL, pr.URL
	switch pr.CrossRepo {
	case forge.CrossRepoSame:
	case forge.CrossRepoFork:
		return kit.Refusedf("refused: PR #%d has a head in another repository", a.pr)
	default:
		return kit.Unverifiable(fmt.Sprintf("cannot confirm the head repository of PR #%d", a.pr), nil)
	}
	pr.Number = a.pr
	if err := change.CheckOwn("deskreply", at, pr); err != nil {
		return err
	}
	if pr.HeadSHA != "" {
		a.row.HeadSHA = &pr.HeadSHA
	}
	if role != "verifier" {
		return nil
	}
	verifier, ok := kit.RoleAppLogin("verifier")
	if !ok {
		return kit.Unverifiable("cannot resolve the verifier App identity (role \"verifier\" is "+
			"unbound in the roster), so which App this reply posts as is unknown", nil)
	}
	if strings.TrimSpace(pr.Author.Login) == "" {
		return kit.Unverifiable(fmt.Sprintf(
			"the forge reported PR #%d without an author, so which App this reply posts as is unknown", a.pr), nil)
	}
	if forge.SameActor(pr.Author.Login, verifier) {
		return nil
	}
	return a.open("worker")
}

func (a *act) reply(dryRun bool) error {
	entries, err := kit.LoadEntries()
	if err != nil {
		return err
	}
	head, suffix := "", ""
	if a.row.HeadSHA != nil {
		head = *a.row.HeadSHA
	}
	if a.url != "" {
		suffix = " (" + a.url + ")"
	}
	for _, e := range entries {
		if e.Repo == a.repo && e.Verb == "reply" && e.PR != nil && *e.PR == a.pr && e.HeadSHA != nil && *e.HeadSHA == head &&
			e.BodyDigest == a.row.BodyDigest && (e.Result == kit.ResultOK || e.Result == kit.ResultNoop) {
			short := head[:min(8, len(head))]
			a.row.Result, a.row.Detail = kit.ResultNoop, "identical reply already posted at head "+short+suffix
			fmt.Printf("noop: identical reply already posted on PR #%d at %s\n", a.pr, short)
			return nil
		}
	}
	if err := kit.AllowWrite("deskreply", a.repo, a.pr); err != nil {
		return err
	}
	if dryRun {
		line, err := change.OnBehalfOfLine("", a.repo)
		if err != nil {
			return err
		}
		a.row.Result, a.row.Detail = kit.ResultDryRun, fmt.Sprintf("dry-run: would post on PR #%d%s — trailer: %s", a.pr, suffix, line)
		fmt.Printf("DRY-RUN: would post on PR #%d (trailer: %s)\n", a.pr, line)
		return nil
	}
	body, err := change.WithOnBehalfOf(string(a.body), "", a.repo)
	if err != nil {
		return err
	}
	_, err = a.post(body, "posting the reply comment failed", "commented ", "commented on PR #", "commented on PR #")
	return err
}

// post comments, and tells and logs where.
func (a *act) post(body, failed, logged, loggedPR, printedPR string) (*forge.CommentRef, error) {
	var ref *forge.CommentRef
	var err error
	if a.kind == "" {
		ref, err = a.forge.PostComment(a.target, a.pr, body)
	} else {
		ref, err = a.forge.PostCommentTyped(a.target, a.pr, a.kind, body)
	}
	if err != nil {
		return nil, kit.Unverifiable(failed, err)
	}
	if ref == nil { // it was posted; only where is not known
		ref = &forge.CommentRef{}
	}
	if ref.URL != "" {
		a.row.Detail = logged + ref.URL
		fmt.Println(ref.URL)
	} else {
		a.row.Detail = loggedPR + strconv.Itoa(a.pr)
		fmt.Printf("%s%d\n", printedPR, a.pr)
	}
	return ref, nil
}

// workpad edits this role's newest visible workpad comment, or posts the first one.
func (a *act) workpad(dryRun bool) error {
	if err := checkBody(a.body); err != nil {
		return err
	}
	own, ok := kit.RoleAppLogin(a.role)
	if !ok {
		return kit.Unverifiable("cannot resolve the "+a.role+" App identity (role \""+a.role+"\" is unbound in the roster) — "+
			"refuse rather than guess which comment is mine to edit", nil)
	}
	comments, err := a.forge.ListComments(a.target, a.pr)
	if err != nil {
		return kit.Unverifiable("cannot list PR comments for the workpad upsert decision", err)
	}
	var mine *forge.Comment
	for i, c := range comments {
		if forge.SameActor(c.Author.Login, own) && change.WorkpadMarkers(c.Body) > 0 && !c.Minimized {
			mine = &comments[i]
		}
	}
	if dryRun {
		line, err := change.OnBehalfOfLine("", a.repo)
		if err != nil {
			return err
		}
		what := "create"
		if mine != nil {
			what = fmt.Sprintf("edit #%d", mine.DatabaseID)
		}
		fmt.Printf("WORKPAD: would %s (trailer: %s)\n", what, line)
		a.row.Result, a.row.Detail = kit.ResultNoop, "dry-run"
		return nil
	}
	if err := kit.AllowWrite("deskreply", a.repo, a.pr); err != nil {
		return err
	}
	body, err := change.WithOnBehalfOf(string(a.body), "", a.repo)
	if err != nil {
		return err
	}
	if mine == nil {
		ref, err := a.post(body, "posting the workpad comment failed", "created workpad comment ", "created workpad comment on PR #", "WORKPAD: created on PR #")
		if err == nil {
			record(ref.DatabaseID)
		}
		return err
	}
	if err := a.forge.EditComment(a.target, mine.ID, body); err != nil {
		return kit.Unverifiable("workpad comment edit failed", err)
	}
	record(mine.DatabaseID)
	a.row.Detail = fmt.Sprintf("edited workpad comment #%d", mine.DatabaseID)
	fmt.Printf("WORKPAD: edited #%d\n", mine.DatabaseID)
	return nil
}

// record notes the workpad's id in this worktree's own git config; a failure costs only the note.
func record(id int64) {
	if id <= 0 {
		return
	}
	on, _ := exec.Command("git", "config", "--get", "extensions.worktreeConfig").Output()
	if strings.TrimSpace(string(on)) != "true" && exec.Command("git", "config", "extensions.worktreeConfig", "true").Run() != nil {
		return
	}
	_ = exec.Command("git", "config", "--worktree", "assay.workpad", strconv.FormatInt(id, 10)).Run()
}

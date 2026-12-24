// deskfile files issues: one that is there already is refused, and each session files only a few.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

const maxBody = 16 * 1024

func main() {
	kit.Main(kit.Command{Name: "deskfile", NoGuard: true, Run: run})
}

func run(args []string) error {
	args = kit.TakeTraceFlag(args)
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version") {
		fmt.Println(kit.VersionLine("deskfile"))
		return nil
	}
	if len(args) == 0 || kit.UsageHelp(args) {
		fmt.Fprintln(os.Stderr, usage)
		if len(args) == 0 {
			return kit.Exit(kit.ExitRefused)
		}
		return nil
	}
	err := kit.Guard()
	if err == nil {
		err = kit.RequireLoopIdentity("deskfile")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return kit.Exit(kit.ExitCodeOf(err))
	}
	kit.WarnIfUnpinned(os.Stderr)
	verbs := map[string]func(*act, []string) error{"new": file, "attach": attach, "check": check}
	verb := verbs[args[0]]
	if verb == nil {
		return kit.Refused("refused: unknown verb " + args[0] + " (want one of: new, attach, check)")
	}
	a := newAct(args[0])
	err = verb(a, args[1:])
	if kit.IsHelpRequest(err) {
		fmt.Fprintln(os.Stderr, usage)
		return nil
	}
	a.log(err)
	return err
}

// session is the forge credential of this run. The first repository opened decides it.
type session struct {
	cred *forge.RoleCredential
	role string
}

type target struct {
	forge forge.Forge
	repo  forge.Repo
	kind  forge.Kind
}

const (
	noteLimits = iota
	noteRaised
	noteTo
	noteLane
	noteActGate
	noteCount
)

// act is one line of the audit log in the making.
type act struct {
	row      kit.Entry
	session  *session
	readOnly bool
	notes    [noteCount]string // follow the detail on the line, after " | "
	bound    string            // what a filing for a change is counted by; it leads the detail
	sent     bool              // the create was sent, so a failure may still have filed
}

func newAct(verb string) *act {
	return &act{row: kit.Entry{Tool: "deskfile", Verb: verb, ArgsDigest: kit.ArgsDigest(os.Args[1:])}, session: &session{}}
}

const createSent = "create-sent | "

func (a *act) log(err error) {
	a.row.Result = kit.ResultForError(err)
	if a.readOnly {
		a.row.Result = kit.ResultDryRun
	}
	if err != nil {
		a.row.Detail = err.Error()
	}
	if a.sent {
		a.row.Detail = createSent + a.row.Detail
	}
	a.row.Detail = a.bound + a.row.Detail
	for _, n := range a.notes {
		if n != "" {
			a.row.Detail = strings.TrimSpace(a.row.Detail + " | " + n)
		}
	}
	_ = kit.LogOutwardAct(a.row)
}

func (a *act) open(slug string) (at target, err error) {
	s := a.session
	if s.cred == nil {
		role, _, err := cred.SessionRole("deskfile")
		if err != nil {
			role = "worker"
			fmt.Fprintf(os.Stderr, "deskfile: no App role resolved for this session — defaulting to the worker App token (%v)\n", err)
		}
		c, err := forge.VerbCredential("deskfile", role, slug)
		if err != nil {
			return at, err
		}
		s.cred, s.role = &c, role
	}
	f, res, err := s.cred.Open(s.role, slug)
	return target{f, forge.RepoOf(slug), res.Kind}, err
}

func (a *act) flags() *flag.FlagSet {
	fs := flag.NewFlagSet("deskfile "+a.row.Verb, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parse reads flags only: no verb takes arguments. override applies the scan override, if the verb has one.
func parse(fs *flag.FlagSet, args []string, override func() error) error {
	if err := fs.Parse(args); err != nil {
		if kit.IsHelpRequest(err) {
			return kit.ErrHelpRequested
		}
		return kit.Refused("refused: bad flags: " + err.Error())
	}
	if override != nil {
		if err := override(); err != nil {
			return err
		}
	}
	if fs.NArg() != 0 {
		return kit.Refused("refused: unexpected extra arguments")
	}
	return nil
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func notAllowed(repo string) error {
	return kit.Refused("refused: " + repo + " is not in the desk-tools repo set")
}

func readBody(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, kit.Unverifiable("cannot read --body-file", err)
	}
	if len(b) > maxBody {
		return nil, kit.Refusedf("refused: body exceeds %d bytes (%d)", maxBody, len(b))
	}
	return b, nil
}

func attach(a *act, args []string) error {
	fs := a.flags()
	repo, to := fs.String("R", "", ""), fs.Int("to", 0, "")
	bodyFile, kindName := fs.String("body-file", "", ""), fs.String("kind", "issue", "")
	override, _ := scan.RegisterOverride(fs, "deskfile", "attach")
	var kind forge.Target
	if err := parse(fs, args, func() (err error) {
		if err = override(); err == nil {
			kind, err = kit.ParseTargetKind(*kindName)
		}
		return err
	}); err != nil {
		return err
	}
	switch {
	case blank(*repo):
		return kit.Refused("refused: -R <repo> is required")
	case *to <= 0:
		return kit.Refusedf("refused: --to <N> must be a positive issue number, got %d", *to)
	case blank(*bodyFile):
		return kit.Refused("refused: --body-file is required (no stdin/inline body)")
	case !kit.IsAllowedRepo(*repo):
		return notAllowed(*repo)
	}
	a.row.Repo, a.row.PR = *repo, to
	at, err := a.open(*repo)
	if err != nil {
		return err
	}
	body, err := readBody(*bodyFile)
	if err != nil {
		return err
	}
	if err := scan.Check(scan.Write{Repo: *repo, Kind: scan.KindComment, NumberHint: *to,
		Fields: []scan.Field{{Name: "body", Text: string(body)}}}); err != nil {
		return err
	}
	a.row.BodyDigest = kit.Sha256Hex(body)
	issue, err := at.forge.GetIssueTyped(at.repo, *to, kind)
	if err == nil && issue.State == "" {
		err = fmt.Errorf("forge GetIssueTyped returned no state for %s#%d", *repo, *to)
	}
	if err != nil {
		return kit.Unverifiable("cannot read issue state — refuse rather than guess", err)
	}
	state, page := kit.StripControl(issue.State), kit.StripControl(issue.URL)
	if !strings.EqualFold(state, "OPEN") {
		return kit.Refusedf("refused: issue #%d is %s, not OPEN — reopen it first (a human action) or file a new issue via "+
			"`deskfile new -R %s --title ... --body-file ...`. Target: %s", *to, state, *repo, page)
	}
	if kind == forge.TargetChange {
		a.row.Verb = attachBound
		ceiling, err := repoCeiling()
		if err != nil {
			return err
		}
		a.notes[noteLimits] = "bound-config: " + ceiling.String()
		if err := kit.AllowPRBoundWrite(*repo, int(ceiling.N)); err != nil {
			return err
		}
	}
	url, err := a.comment(at, *to, kind, body)
	if err != nil {
		return err
	}
	if url == "" {
		url = page
	}
	a.row.Detail = "commented " + url + " kind=" + string(kind)
	fmt.Println(url)
	return nil
}

func (a *act) comment(at target, number int, kind forge.Target, body []byte) (url string, err error) {
	if err := kit.AllowWrite("deskfile", at.repo.Slug(), number); err != nil {
		return "", err
	}
	text, err := change.WithOnBehalfOf(string(body), "", at.repo.Slug())
	if err != nil {
		return "", err
	}
	ref, err := at.forge.PostCommentTyped(at.repo, number, kind, text)
	if err != nil {
		return "", kit.Unverifiable("post comment failed", err)
	}
	return kit.StripControl(ref.URL), nil
}

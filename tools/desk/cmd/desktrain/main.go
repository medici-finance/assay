// Command desktrain runs the release train of assay. Three kinds of job use it:
//
//	desktrain start    in assay, every hour: starts the release workflow when a release is due
//	desktrain follow   in the house, every half hour: carries a published release into the
//	                   repositories that pin it, and keeps one issue with what needs a person
//
//	desktrain check    in each of them: proves, right before a merge, that such a pull request is
//	                   still exactly what the latest release gives
//
// It approves nothing and merges nothing. A person approves the release. The pull requests are merged by
// a job that asks check first: here the staged evidence-automerge.yml, which is not live yet, and
// elsewhere one of the house.
//
// The token comes from DESKTRAIN_TOKEN and from nowhere else. For follow that holds one token for
// each repository, so that none of them reaches further than its own.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/cli"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
	"github.com/medici-finance/assay/tools/desk/internal/repin"
	"github.com/medici-finance/assay/tools/desk/internal/train"
)

const (
	toolName = "desktrain"
	tokenEnv = "DESKTRAIN_TOKEN"
	// startedBy is the account under which a workflow's own token starts another workflow.
	startedBy = "github-actions[bot]"
)

const rootLong = `desktrain runs the release train of assay.

  desktrain start --orders-check <program> [--root <dir>] [--dry-run]
      Start the release workflow when a release is due: changes that ship are waiting, no hold
      is set, no release is under way, and the checks on main are green. A repair goes out after
      2 quiet hours, at most once a day. Other changes go out after 7 days at the latest. The
      label ` + train.NowLabel + ` on a merged pull request skips the waiting.
  desktrain follow --house <owner/name> --place <owner/name>=<dir>... --reviewer <login>:<id> [--tell <login>]
      Open or renew the pull request that pins the latest release in every place, and keep one
      issue in the house while something needs a person. A pull request leaves its draft when the
      code review and the security review of the reviewer's App both stand at its head.
  desktrain check --repo <owner/name> --pr <n> --head <sha> [--root <dir>]
      Prove that head is still the last commit of that pull request, and exactly the commit that
      the latest release gives. Exit 5 when it isn't; standard output says why.

orders-check is the program tools/desk/internal/orders/check. It reads the standing orders with
GITHUB_REPOSITORY and ASSAY_BLESS_LOGIN from the workflow.
The token comes from ` + tokenEnv + `. For follow it holds one line for each repository, assay and
the house included: <owner/name>=<token>. Only the house's needs to write issues.

exit: 0 done, or nothing to do; 5 refused (check: not that commit; or a bad command line);
6 could not be checked`

// deps is what a test replaces.
type deps struct {
	get   deskkit.Fetcher
	root  releaseattest.Root
	git   func(deskkit.ForgeRepo) string
	now   time.Time
	token string
}

func main() {
	os.Exit(deskkit.PerfRun("desktrain", []string{"start", "follow", "check"}, os.Args[1:], func(a []string) int {
		return execute(a, os.Stdout, os.Stderr, deps{
			get: deskkit.HTTPFetch, root: releaseattest.Embedded(),
			git:   func(r deskkit.ForgeRepo) string { return "https://github.com/" + r.Slug() + ".git" },
			now:   time.Now(),
			token: os.Getenv(tokenEnv),
		})
	}))
}

func execute(args []string, stdout, stderr io.Writer, d deps) int {
	return cli.Run(func() *cobra.Command { return newTree(stdout, stderr, d) }, args, cli.Options{
		IO:              cli.IO{Out: stdout, Err: stderr},
		Version:         versionLine(),
		VersionTemplate: "{{.Version}}\n",
		UsageExit:       deskkit.ExitRefused,
	})
}

func versionLine() string {
	sha, built := deskkit.Version()
	return fmt.Sprintf("%s sourceSHA=%s builtAt=%s releaseTag=%s", toolName, sha, built, deskkit.ReleaseTagOrDev())
}

func newTree(stdout, stderr io.Writer, d deps) *cobra.Command {
	root := cli.NewRoot(toolName, "the release train of assay")
	root.Long = rootLong

	start := &cobra.Command{Use: "start", Short: "Start a release when one is due", Args: cobra.NoArgs}
	sset := cli.Declare(start,
		cli.Binding{Key: "root", Kind: cli.String, Flag: "root", Default: ".", Usage: "a `clone` of assay with its history and tags, on main"},
		cli.Binding{Key: "orders-check", Kind: cli.String, Flag: "orders-check", Default: "", Usage: "the built `program` that says whether a standing order holds the release"},
		cli.Binding{Key: "dry-run", Kind: cli.Bool, Flag: "dry-run", Default: false, Usage: "say what would happen, and start nothing"})
	start.RunE = func(*cobra.Command, []string) error {
		v, err := sset.Resolve(cli.Inputs{})
		if err != nil {
			return refuse(stderr, err)
		}
		if v.String("orders-check") == "" {
			return refuse(stderr, errors.New("--orders-check is missing"))
		}
		return could(stderr, d.start(v.String("orders-check"), v.String("root"), v.Bool("dry-run"), stdout))
	}

	follow := &cobra.Command{Use: "follow", Short: "Carry the latest release into the repositories that pin it", Args: cobra.NoArgs}
	fset := cli.Declare(follow,
		cli.Binding{Key: "place", Kind: cli.StringArray, Flag: "place", Usage: "a repository that pins releases, and a clone of it: `owner/name=dir` (repeatable)"},
		cli.Binding{Key: "house", Kind: cli.String, Flag: "house", Default: "", Usage: "the `repository` that runs the smoke test and holds the issue"},
		cli.Binding{Key: "reviewer", Kind: cli.String, Flag: "reviewer", Default: "", Usage: "the App whose reviews count, as `login[bot]:id`"},
		cli.Binding{Key: "tell", Kind: cli.String, Flag: "tell", Default: "", Usage: "the `login` that the issue mentions"})
	follow.RunE = func(*cobra.Command, []string) error {
		v, err := fset.Resolve(cli.Inputs{})
		if err != nil {
			return refuse(stderr, err)
		}
		f := d.follower()
		f.Tell, f.Now = v.String("tell"), d.now
		f.Log = func(format string, a ...any) { _, _ = fmt.Fprintf(stdout, format+"\n", a...) }
		if f.Home, err = repoOf(deskkit.DefaultReleaseHome); err != nil {
			return refuse(stderr, err)
		}
		if f.House, err = repoOf(v.String("house")); err != nil {
			return refuse(stderr, fmt.Errorf("--house: %w", err))
		}
		login, id, _ := strings.Cut(v.String("reviewer"), ":")
		f.Reviewer.Login = login
		if f.Reviewer.ID, err = strconv.ParseInt(id, 10, 64); err != nil || f.Reviewer.ID <= 0 || !strings.HasSuffix(login, "[bot]") {
			return refuse(stderr, fmt.Errorf("--reviewer %q is not the login and id of an App", v.String("reviewer")))
		}
		places := v.Strings("place")
		if len(places) == 0 {
			return refuse(stderr, fmt.Errorf("--place is missing"))
		}
		for _, p := range places {
			slug, dir, ok := strings.Cut(p, "=")
			repo, err := repoOf(slug)
			if err != nil || !ok || dir == "" {
				return refuse(stderr, fmt.Errorf("--place %q is not owner/name=dir", p))
			}
			f.Places = append(f.Places, train.Place{Repo: repo, Dir: dir})
		}
		if f.Access, err = d.tokens(); err != nil {
			return could(stderr, err)
		}
		return could(stderr, f.Run())
	}

	check := &cobra.Command{Use: "check", Short: "Prove that a pull request is exactly what the latest release gives", Args: cobra.NoArgs}
	cset := cli.Declare(check,
		cli.Binding{Key: "repo", Kind: cli.String, Flag: "repo", Default: "", Usage: "the `repository` of the pull request"},
		cli.Binding{Key: "pr", Kind: cli.Int, Flag: "pr", Default: 0, Usage: "its `number`"},
		cli.Binding{Key: "head", Kind: cli.String, Flag: "head", Default: "", Usage: "the full `sha` that would be merged"},
		cli.Binding{Key: "root", Kind: cli.String, Flag: "root", Default: ".", Usage: "a `clone` of that repository with its history"})
	check.RunE = func(*cobra.Command, []string) error {
		v, err := cset.Resolve(cli.Inputs{})
		if err != nil {
			return refuse(stderr, err)
		}
		repo, err := repoOf(v.String("repo"))
		if err != nil {
			return could(stderr, fmt.Errorf("--repo: %w", err))
		}
		number, head := v.Int("pr"), v.String("head")
		if number < 1 || !fullSHA.MatchString(head) {
			return could(stderr, fmt.Errorf("--pr %d --head %q is not a number and a full commit id", number, head))
		}
		f := d.follower()
		with, err := access(d.token)
		if err != nil {
			return could(stderr, err)
		}
		f.Access = map[deskkit.ForgeRepo]train.Access{repo: with}
		c, err := f.Check(train.Place{Repo: repo, Dir: v.String("root")}, number, head)
		if errors.Is(err, repin.ErrDiffers) || errors.Is(err, repin.ErrDone) || errors.Is(err, repin.ErrNotYet) {
			_, _ = fmt.Fprintln(stdout, err)
			return exitErr(deskkit.ExitRefused)
		}
		if err == nil {
			_, err = fmt.Fprintf(stdout, "%s#%d at %s is exactly: %s.\n", repo.Slug(), number, head, c.Title)
		}
		return could(stderr, err)
	}
	root.AddCommand(start, follow, check)
	return root
}

func (d deps) follower() train.Follower {
	return train.Follower{Git: d.git, Get: d.get, Root: d.root}
}

// tokens reads the lines owner/name=token. A line that is wrong is named by its number, because it
// may hold a token.
func (d deps) tokens() (map[deskkit.ForgeRepo]train.Access, error) {
	all := map[deskkit.ForgeRepo]train.Access{}
	for i, line := range strings.Split(strings.TrimSpace(d.token), "\n") {
		slug, token, ok := strings.Cut(strings.TrimSpace(line), "=")
		repo, err := repoOf(slug)
		if !ok || err != nil || all[repo].Token != "" {
			return nil, fmt.Errorf("line %d of %s is not one more owner/name=token", i+1, tokenEnv)
		}
		if all[repo], err = access(token); err != nil {
			return nil, fmt.Errorf("line %d of %s: %w", i+1, tokenEnv, err)
		}
	}
	return all, nil
}

func access(token string) (train.Access, error) {
	forge, err := deskkit.ReleaseTrainForge(token)
	return train.Access{Forge: forge, Token: token}, err
}

var fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

type exitErr int

func (e exitErr) Error() string { return "" }
func (e exitErr) ExitCode() int { return int(e) }

func repoOf(slug string) (deskkit.ForgeRepo, error) {
	owner, name, _ := strings.Cut(slug, "/")
	if !deskkit.ValidRepoSlug(slug) {
		return deskkit.ForgeRepo{}, fmt.Errorf("%q is not owner/name", slug)
	}
	return deskkit.ForgeRepo{Owner: owner, Name: name}, nil
}

func refuse(stderr io.Writer, err error) error {
	_, _ = fmt.Fprintf(stderr, "%s: refused: %v\n", toolName, err)
	return exitErr(deskkit.ExitRefused)
}

func could(stderr io.Writer, err error) error {
	if err == nil {
		return nil
	}
	_, _ = fmt.Fprintf(stderr, "%s: could not be checked: %v\n", toolName, err)
	return exitErr(deskkit.ExitUnverifiable)
}

// start decides, says why, and starts the release workflow when it is due.
func (d deps) start(ordersCheck, root string, dry bool, out io.Writer) error {
	home, err := repoOf(deskkit.DefaultReleaseHome)
	if err != nil {
		return err
	}
	forge, err := deskkit.ReleaseTrainForge(d.token)
	if err != nil {
		return err
	}
	hold, err := held(ordersCheck, root, d.token)
	if err != nil {
		return err
	}
	if hold != "" {
		_, err = fmt.Fprintf(out, "No release: %s\n", hold)
		return err
	}
	last, ok, err := deskkit.CompositionSource{Fetch: d.get}.LatestReleaseTag()
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s has no latest release", home.Slug())
	}
	repo, err := gitcore.Open(root)
	if err != nil {
		return err
	}
	// Without the wait for the smoke test, release.yml would ask for approval of an untested release.
	workflow, err := repo.FileAt("HEAD", ".github/workflows/"+train.ReleaseWorkflow)
	if err != nil {
		return err
	}
	if !strings.Contains(workflow, "\n  smoke-gate:\n") {
		return fmt.Errorf("%s does not wait for the smoke test: tools/release/release-train.yml.patch is not applied", train.ReleaseWorkflow)
	}
	facts, err := train.Read(repo, forge, home, last, d.now)
	if err != nil {
		return err
	}
	switch due := train.Decide(facts); {
	case due.Person:
		// The follow job reads this line and tells a person.
		_, err = fmt.Fprintf(out, "::error title=%s::%s\n", train.Notice, due.Why)
		return err
	case !due.Start:
		_, err = fmt.Fprintf(out, "No release: %s\n", due.Why)
		return err
	case dry:
		_, err = fmt.Fprintf(out, "A release of %s is due. %s Nothing was started.\n", facts.Version, due.Why)
		return err
	default:
		// What was looked at is what is released: main as this clone has it.
		head, err := repo.HeadID()
		if err != nil {
			return err
		}
		now, err := forge.GetCommit(home, "main")
		if err != nil {
			return err
		}
		if now.SHA == "" {
			return deskkit.Unverifiable("where main is now could not be read", nil)
		}
		if now.SHA != head {
			_, err = fmt.Fprintln(out, "No release: main has moved on meanwhile. The next look decides.")
			return err
		}
		run, err := forge.RunWorkflow(home, deskkit.RunWorkflowInput{Workflow: train.ReleaseWorkflow, Ref: "main", Actor: startedBy, Inputs: map[string]string{"version": facts.Version}})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Started the release of %s: %s\n%s\n", facts.Version, run.URL, due.Why)
		return err
	}
}

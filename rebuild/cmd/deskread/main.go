// deskread reads issues and changes from the forge and prints them as JSON.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
	"github.com/spf13/cobra"
)

const ciTokenEnv = "DESKREAD_CI_WORKFLOW_TOKEN"

type target struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
}

func (t target) String() string { return fmt.Sprintf("%s#%d", t.Repo, t.Number) }

type options struct {
	repos           []string
	issues, changes []target
	state, label    *string
	sha             *string
	parallel        int
	ci              *ciJob
	onChange        bool // the items are changes

	mu   sync.Mutex
	role string // the App role the reads used
}

type ciJob struct{ token, Repository, RunID string }

func main() {
	forge.Minter = func(role string, repo forge.Repo) (string, error) {
		token, _, err := forge.AppToken(role, repo.Slug())
		return token, err
	}
	os.Exit(kit.PerfRunMeasured("deskread", nil, os.Args[1:], func(args []string, m *perfrec.Session) (int, perfrec.Context) {
		ctx := perfrec.ResolveContext(perfrec.ContextInput{})
		code := cli.Run(command, args, cli.Options{
			Performance: func(c perfrec.Context) {
				if ctx = c; m != nil {
					m.SelectContext(c)
				}
			},
			IO: cli.IO{Out: os.Stdout, Err: os.Stderr}, Version: kit.VersionLine("deskread"), VersionTemplate: "{{.Version}}\n",
			UsageExit: kit.ExitRefused,
		})
		return code, ctx
	}))
}

func command() *cobra.Command {
	root := cli.NewRoot("deskread <kind> [flags]", "read-only forge reads on the seam, as JSON")
	root.Long = helpHead + strings.Join(kindNames(func(k kind) bool { return k.ci }), ", ") + helpTail
	root.Args = func(_ *cobra.Command, args []string) error {
		if len(args) == 0 {
			return nil
		}
		return fmt.Errorf("refused: unknown read kind %q — the kind set is closed (%s)", args[0], strings.Join(kindNames(nil), ", "))
	}
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		cmd.SetOut(os.Stderr)
		_ = cmd.Usage()
		return kit.Exit(kit.ExitRefused)
	}
	many := func(key, usage string) cli.Binding {
		return cli.Binding{Key: key, Kind: cli.StringArray, Flag: key, Usage: usage}
	}
	for _, name := range kindNames(nil) {
		c := &cobra.Command{Use: name, Short: kinds[name].short, Args: cobra.NoArgs}
		set := cli.Declare(c,
			many("repo", "`owner/repo` to read (repeatable; per-repo kinds)"),
			many("issue", "`owner/repo#N` issue to read (repeatable; trust, issue, issue-states, label-events, comments)"),
			many("change", "`owner/repo#N` change to read (repeatable; change, change-commits, change-files, comments)"),
			many("state", "the state `word` (issue-list, changes; exactly one)"),
			many("label", "ONE label `name` (issue-list only; exactly one)"),
			many("sha", "ONE full commit `sha` (commit-changes only; exactly one)"),
			cli.Binding{Key: "ci-workflow-token", Kind: cli.Bool, Flag: "ci-workflow-token",
				Usage: "read as the CI job's own workflow token instead of an App role (CI only)"},
			cli.Binding{Key: "max-parallel", Kind: cli.String, Flag: "max-parallel", Default: "6", Usage: "read at most `N` of the set concurrently"})
		c.RunE = func(*cobra.Command, []string) error { return run(name, set) }
		root.AddCommand(c)
	}
	root.AddCommand(&cobra.Command{Use: "version", Short: "print the version", Hidden: true, Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { fmt.Println(kit.VersionLine("deskread")); return nil }})
	return root
}

func say(format string, args ...any) { fmt.Fprintf(os.Stderr, "deskread: "+format+"\n", args...) }

func refuse(err error) error {
	say("refused: %v", err)
	return kit.Exit(kit.ExitRefused)
}

func refuseCI(layer, format string, args ...any) error {
	say("refused [ci-transport:%s]: %s", layer, fmt.Sprintf(format, args...))
	return kit.Exit(kit.ExitRefused)
}

func run(name string, set *cli.Set) error {
	v, err := set.Resolve(cli.Inputs{})
	if err != nil {
		return refuse(err)
	}
	o, err := parse(v)
	if err != nil {
		return refuse(err)
	}
	ci := v.Bool("ci-workflow-token")
	kit.SetToolClass(kit.ClassForTool(ci))
	kit.EchoEffectiveConfig(os.Stderr)
	if !kit.CheckVerbActivation(os.Stderr) {
		return kit.Exit(kit.ExitUnverifiable)
	}
	token := os.Getenv(ciTokenEnv)
	if ci {
		if o.ci, err = ciAccess(name, token); err != nil {
			return err
		}
	} else if token != "" {
		say("%s is set but ignored: --ci-workflow-token was not given, so the App custody path runs", ciTokenEnv)
	}
	k := kinds[name]
	items, err := k.address(name, o)
	if err != nil {
		return refuse(err)
	}
	if o.ci != nil {
		for _, it := range items {
			if !strings.EqualFold(it.Repo, o.ci.Repository) {
				return refuseCI("repository", "the CI workflow-token transport reads only the job's own repository (%s); %s#%d is another repository",
					o.ci.Repository, it.Repo, it.Number)
			}
		}
	}
	if k.repo != nil {
		return printRepos(name, o)
	}
	return printItems(name, items, o)
}

func digits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

func ciAccess(name, token string) (*ciJob, error) {
	env := func(key string) string { return strings.TrimSpace(os.Getenv(key)) }
	job := &ciJob{token: token, Repository: env("GITHUB_REPOSITORY"), RunID: env("GITHUB_RUN_ID")}
	switch {
	case token == "":
		return nil, refuseCI("no-token", "%s is empty or unset; the CI transport takes its token from that variable only (never GH_TOKEN or GITHUB_TOKEN)", ciTokenEnv)
	case !kit.InCI() || !digits(job.RunID) || !kit.ValidRepoSlug(job.Repository):
		return nil, refuseCI("outside-ci", "not inside a CI job: CI is detected from GITHUB_ACTIONS=true, a numeric GITHUB_RUN_ID and an owner/name "+
			"GITHUB_REPOSITORY, and those variables are not proof of a CI job")
	case env("GITHUB_EVENT_NAME") == "pull_request_target":
		return nil, refuseCI("event", "the job runs on pull_request_target, on behalf of a fork; the token is not handed to this binary there")
	case !strings.HasPrefix(token, "ghs_"):
		return nil, refuseCI("token-shape", "not an app installation token (a personal, OAuth or user-to-server token is never accepted)")
	case !kinds[name].ci:
		return nil, refuseCI("kind", "the %q kind is not served over the CI workflow-token transport (served: %s)", name,
			strings.Join(kindNames(func(k kind) bool { return k.ci }), ", "))
	}
	return job, nil
}

func parse(v *cli.Values) (*options, error) {
	o := &options{}
	for _, raw := range v.Strings("repo") {
		r := strings.TrimSpace(raw)
		if !kit.ValidRepoSlug(r) {
			return nil, fmt.Errorf("bad --repo %q — expected owner/name", r)
		}
		if !slices.Contains(o.repos, r) {
			o.repos = append(o.repos, r)
		}
	}
	for _, f := range []struct {
		name string
		to   *[]target
	}{{"issue", &o.issues}, {"change", &o.changes}} {
		for _, raw := range v.Strings(f.name) {
			t, err := parseTarget("--"+f.name, strings.TrimSpace(raw))
			if err != nil {
				return nil, err
			}
			if !slices.Contains(*f.to, t) {
				*f.to = append(*f.to, t)
			}
		}
	}
	for _, f := range []struct {
		name string
		to   **string
	}{{"state", &o.state}, {"label", &o.label}, {"sha", &o.sha}} {
		vs := v.Strings(f.name)
		if len(vs) > 1 {
			return nil, fmt.Errorf("--%s needs exactly one value", f.name)
		}
		if len(vs) == 1 {
			if f.name != "label" {
				vs[0] = strings.TrimSpace(vs[0])
			}
			*f.to = &vs[0]
		}
	}
	raw := v.String("max-parallel")
	if _, err := fmt.Sscanf(raw, "%d", &o.parallel); err != nil || o.parallel < 1 {
		return nil, fmt.Errorf("bad --max-parallel %q — expected a positive integer", raw)
	}
	return o, nil
}

func parseTarget(flag, s string) (target, error) {
	repo, num, ok := strings.Cut(s, "#")
	if !ok || !kit.ValidRepoSlug(repo) {
		return target{}, fmt.Errorf("bad %s %q — expected owner/name#N", flag, s)
	}
	n, err := strconv.Atoi(num)
	if err != nil || n < 1 || strconv.Itoa(n) != num {
		return target{}, fmt.Errorf("bad %s %q — the number must be a positive integer", flag, s)
	}
	return target{repo, n}, nil
}

// address checks that the flags given suit the kind and picks the items to read.
func (k kind) address(name string, o *options) ([]target, error) {
	fail := func(format string, args ...any) ([]target, error) { return nil, fmt.Errorf(format, args...) }
	if len(k.states) > 0 {
		words := strings.Join(k.states, "|")
		if name == "issue-list" && (o.state == nil || *o.state == "") {
			o.state = &k.states[0]
		}
		if o.state == nil || *o.state == "" {
			return fail("the %q kind needs --state (%s) — the state set is stated, never defaulted", name, words)
		}
		if !slices.Contains(k.states, *o.state) {
			return fail("unknown --state %q for the %q kind (want %s)", *o.state, name, words)
		}
	} else if o.state != nil {
		return fail("--state does not apply to the %q kind", name)
	}
	if o.label != nil {
		switch {
		case name != "issue-list":
			return fail("--label does not apply to the %q kind", name)
		case strings.TrimSpace(*o.label) == "":
			return fail("--label needs a non-empty value")
		case strings.Contains(*o.label, ","):
			return fail("--label %q contains a comma, which the forge reads as a list of labels — one label only", *o.label)
		}
	}
	if o.sha != nil && name != "commit-changes" {
		return fail("--sha does not apply to the %q kind", name)
	}
	if name == "commit-changes" {
		if o.sha == nil {
			return fail("the %q kind needs --sha <commit SHA> — the commit is stated, never defaulted", name)
		}
		if len(*o.sha) != 40 || strings.Trim(*o.sha, "0123456789abcdefABCDEF") != "" {
			return fail("bad --sha %q — expected a full 40-character hex commit SHA", *o.sha)
		}
	}
	if k.repo != nil {
		if len(o.issues)+len(o.changes) > 0 {
			return fail("--issue/--change do not address the %q kind — it reads whole repos (--repo)", name)
		}
		if len(o.repos) == 0 {
			return fail("no --repo given — an empty set is never reported as an empty result")
		}
		return nil, nil
	}
	flags := "--issue owner/name#N"
	if k.issue && k.change {
		flags = "--issue or --change owner/name#N"
	} else if k.change {
		flags = "--change owner/name#N"
	}
	switch {
	case len(o.repos) > 0:
		return fail("--repo does not address the %q kind — it reads one item at a time (%s)", name, flags)
	case len(o.issues) > 0 && len(o.changes) > 0:
		return fail("the %q kind takes exactly one of --issue and --change, never both — the caller names the target", name)
	case len(o.issues) > 0 && !k.issue:
		return fail("--issue does not address the %q kind — it reads changes (--change owner/name#N)", name)
	case len(o.changes) > 0 && !k.change:
		return fail("--change does not address the %q kind — it reads issues (--issue owner/name#N)", name)
	case len(o.issues) > 0:
		return o.issues, nil
	case len(o.changes) > 0:
		o.onChange = true
		return o.changes, nil
	}
	return fail("no %s given — an empty set is never reported as an empty result", flags)
}

func (o *options) open(slug string) (forge.Forge, forge.Repo, error) {
	repo := forge.RepoOf(slug)
	if o.ci != nil {
		if !strings.EqualFold(slug, o.ci.Repository) {
			return nil, repo, kit.Unverifiable("the CI workflow-token transport reads only the job's own repository", nil)
		}
		f, _, err := forge.OpenForCI(repo, o.ci.Repository, o.ci.token)
		return f, repo, err
	}
	role, _, err := cred.SessionRole("deskread")
	if err != nil {
		return nil, repo, kit.Unverifiable("cannot resolve the deskread App role to read "+slug+
			" — the read path authenticates as a minted App token, never an ambient forge-CLI identity", err)
	}
	o.mu.Lock()
	o.role = role
	o.mu.Unlock()
	f, _, err := forge.Open(repo, role)
	return f, repo, err
}

type identity struct {
	Transport  string `json:"transport"`
	Role       string `json:"role,omitempty"`
	Repository string `json:"repository,omitempty"`
	RunID      string `json:"runId,omitempty"`
}

type envelope struct {
	Schema   int       `json:"schema"`
	Kind     string    `json:"kind"`
	Repos    any       `json:"repos,omitempty"`
	Items    any       `json:"items,omitempty"`
	Partial  any       `json:"partial"`
	Identity *identity `json:"identity"`
}

func (o *options) print(e envelope, read int, set string, size int) error {
	e.Schema = 1
	if o.ci != nil {
		e.Identity = &identity{Transport: "ci-workflow-token", Repository: o.ci.Repository, RunID: o.ci.RunID}
		say("identity: transport=%s repository=%s runId=%s (copied from the environment, not verified)", e.Identity.Transport, o.ci.Repository, o.ci.RunID)
	} else {
		e.Identity = &identity{Transport: "app-custody", Role: o.role}
		say("identity: transport=%s role=%s", e.Identity.Transport, o.role)
	}
	out, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		say("could-not-check: rendering the envelope failed: %v", err)
		return kit.Exit(kit.ExitUnverifiable)
	}
	fmt.Println(string(out))
	if read == 0 {
		say("could-not-check: no %s in the set of %d could be read", set, size)
		return kit.Exit(kit.ExitUnverifiable)
	}
	return nil
}

// readAll reads the set some at a time and keeps its order in both results.
func readAll[T, R, P any](o *options, set []T, read func(T) (*R, error), partial func(T, error) P) (done []R, failed []P) {
	results, errs := make([]*R, len(set)), make([]error, len(set))
	slots := make(chan struct{}, o.parallel)
	var wg sync.WaitGroup
	for i, x := range set {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			results[i], errs[i] = read(x)
		})
	}
	wg.Wait()
	done, failed = []R{}, []P{}
	for i, x := range set {
		if errs[i] != nil {
			failed = append(failed, partial(x, errs[i]))
		} else {
			done = append(done, *results[i])
		}
	}
	return done, failed
}

type partialRepo struct {
	Repo   string `json:"repo"`
	Reason string `json:"reason"`
	Class  string `json:"class,omitempty"`
}

type partialItem struct {
	target
	Reason string `json:"reason"`
}

// reads refuses a kind that does not read whole repositories, or items, as asked.
func reads(name string, item bool) error {
	if item && kinds[name].item == nil {
		return kit.Refused("unknown per-item kind " + name)
	}
	if !item && kinds[name].repo == nil {
		return kit.Refused("unknown per-repo kind " + name)
	}
	return nil
}

func printRepos(name string, o *options) error {
	done, failed := readAll(o, o.repos, func(slug string) (*repoResult, error) {
		f, repo, err := o.open(slug)
		if err != nil {
			return nil, err
		}
		if err := reads(name, false); err != nil {
			return nil, err
		}
		r := &repoResult{Repo: slug}
		return r, kinds[name].repo(f, repo, o, r)
	}, func(slug string, err error) partialRepo {
		p := partialRepo{Repo: slug, Reason: err.Error()}
		var de *kit.DeskError
		if errors.As(err, &de) && de.ReadClass == "truncated" {
			p.Class = de.ReadClass
		}
		return p
	})
	return o.print(envelope{Kind: name, Repos: done, Partial: failed}, len(done), "repo", len(o.repos))
}

func printItems(name string, items []target, o *options) error {
	done, failed := readAll(o, items, func(t target) (*itemResult, error) {
		f, repo, err := o.open(t.Repo)
		if err != nil {
			return nil, err
		}
		if err := reads(name, true); err != nil {
			return nil, err
		}
		r := &itemResult{target: t}
		return r, kinds[name].item(f, repo, o, r)
	}, func(t target, err error) partialItem { return partialItem{t, err.Error()} })
	return o.print(envelope{Kind: name, Items: done, Partial: failed}, len(done), "item", len(items))
}

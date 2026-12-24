// deskclaim-ref hands out dispatch claims that every machine sees, as refs on the forge.
package main

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/dispatch"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
	"github.com/medici-finance/assay/rebuild/internal/worksource"
)

func main() {
	kit.Main(kit.Command{Name: "deskclaim-ref", Usage: usage, NoStartup: true, NoGuard: true, RunMeasured: run})
}

// Everything is said as it happens: the store's notice comes after a refusal.
func logf(format string, a ...any)  { fmt.Printf("dispatch-claim: "+format+"\n", a...) }
func warnf(format string, a ...any) { fmt.Fprintf(os.Stderr, "dispatch-claim: "+format+"\n", a...) }

func refuse(format string, a ...any) error {
	warnf("refused: "+format, a...)
	return kit.Exit(kit.ExitRefused)
}

func unknown(format string, a ...any) error {
	warnf("unverifiable: "+format, a...)
	return kit.Exit(kit.ExitUnverifiable)
}

type options struct{ id, repo, owner, branch, reason, tokenFile, reviewRun string }

func blank(v string) bool { return strings.TrimSpace(v) == "" }

func showUsage() error {
	warnf("%s", usage)
	return kit.Exit(kit.ExitRefused)
}

// parse reads the claim id, if it comes first, and the flags.
func parse(args []string, perf *perfrec.ContextInput) (o options, err error) {
	if len(args) > 0 && args[0] != "" && !strings.HasPrefix(args[0], "-") {
		o.id, args = args[0], args[1:]
	}
	flags := map[string]*string{"--review-run": &o.reviewRun, "--repo": &o.repo, "--owner": &o.owner,
		"--branch": &o.branch, "--reason": &o.reason, "--token-file": &o.tokenFile}
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		next := func() (string, bool) {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return "", false
			}
			i++
			return args[i], true
		}
		if dst := flags[name]; dst != nil {
			if !inline {
				value, _ = next()
			}
			if blank(value) {
				return o, refuse("%s requires a value", name)
			}
			*dst = value
			continue
		}
		if args[i] == "-h" || args[i] == "--help" {
			return o, showUsage()
		}
		flag, given := args[i], true
		known := cli.ManualPerformance(perf, flag, func() (v string) {
			v, given = next()
			return v
		})
		if !known {
			return o, refuse("unknown flag %s", flag)
		}
		if !given {
			return o, refuse("%s requires a value", name)
		}
	}
	return o, nil
}

func run(args []string, selected func(perfrec.Context)) error {
	var perf perfrec.ContextInput
	measure := sync.OnceFunc(func() { selected(perfrec.ResolveContext(perf)) })
	defer measure()
	verb := args[0]
	o, err := parse(args[1:], &perf)
	if err != nil {
		return err
	}
	if o.reviewRun != "" && (verb != "acquire" || !dispatch.ValidRef(o.id, o.reviewRun)) {
		return refuse("--review-run must name this acquire's dispatch ref")
	}
	measure()
	origin := sync.OnceValues(originURL)
	if o.repo = strings.TrimSpace(o.repo); o.repo == "" {
		raw, err := origin()
		if err == nil {
			o.repo, err = forge.RemoteSlug(raw)
		}
		if err != nil {
			return unknown("could not resolve the target repo (pass --repo owner/name): %v", err)
		}
	}
	if o.owner == "" {
		if o.owner = kit.ResolveSessionName(""); o.owner == "" {
			o.owner = "unknown"
		}
	}
	var bound *boundStore
	if strings.ContainsAny(o.id, ":/@") || strings.Contains(o.id, "--b-") || strings.Contains(o.id, "--m-") {
		if bound, err = bind(verb, o); err != nil {
			return err
		}
		o.id = bound.work.ClaimKey
	}
	res, err := claimref.Resolve(o.repo, func(repo string) (claimref.Store, error) { return openLease(repo, o.tokenFile, origin) })
	if err != nil {
		return unknown("%s", err.Error())
	}
	defer warnf("%s", res.Notice)
	c := claims{res.Store, false}
	if bound != nil {
		bound.Store = res.Store
		c = claims{bound, true}
	}
	return c.do(verb, o)
}

// bind resolves a typed work reference to the claim key of the brief it names.
func bind(verb string, o options) (*boundStore, error) {
	cat, err := worksource.Load(".", o.repo)
	if err != nil {
		return nil, unknown("work reference source: %v", err)
	}
	b := &boundStore{repo: o.repo}
	b.peers, b.complete = worksource.Peers()
	if b.work, err = cat.Select(o.id); err == nil {
		err = b.work.Validate()
	}
	if err == nil {
		err = worksource.CheckOperation("claim", b.peers, b.complete)
	}
	if err != nil {
		warnf("work reference: %v", err)
		return nil, kit.Exit(kit.ExitCodeOf(err))
	}
	if verb == "release" || verb == "steal" {
		return nil, refuse("resolving a work reference does not authorize release or takeover; use the existing explicit physical-key operation")
	}
	return b, nil
}

func (c claims) do(verb string, o options) error {
	verbs := map[string]func(options) error{"acquire": c.acquire, "progress": c.progress, "release": c.release,
		"steal": func(o options) error { return c.steal(o, nil) }, "show": c.show}
	if verb == "list" {
		return c.list()
	}
	act := verbs[verb]
	if act == nil {
		_ = refuse("unknown verb %s", verb)
		return showUsage()
	}
	if o.id == "" {
		return refuse("%s requires a claim id", verb)
	}
	if !validID(o.id) {
		return refuse("'%s' is not a valid claim key (want <repo>--<stream>--<NN> or <repo>--issue-<NN>)", o.id)
	}
	if (verb == "acquire" || verb == "progress" || verb == "steal") && (o.owner == "" || o.owner == "unknown") {
		return refuse("%s requires an identified owner; pass --owner or set DESK_SESSION", verb)
	}
	return act(o)
}

func validID(id string) bool {
	return strings.Contains(id, "--") && !hasSpace(id) && !strings.ContainsAny(id, " ~^:?*[\\") &&
		!strings.Contains(id, "..") && !strings.Contains(id, "@{") && !strings.HasPrefix(id, ".") && !strings.HasSuffix(id, ".lock")
}

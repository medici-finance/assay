// Package runner runs a brief's checks and says what happened as one run event.
// It decides only from a check's typed matchers, and anything that could not be run or
// read is unknown with a reason, never a pass.
package runner

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gowatch"
	"github.com/medici-finance/assay/statusgen/needs"
)

// Blocker kinds.
const (
	BlockDefinition     = "check-definition"
	BlockEnvironment    = "environment"
	BlockHuman          = "human-action"
	BlockImplementation = "implementation"
)

const (
	shell          = "/bin/bash"
	defaultTimeout = 10 * time.Minute
	maxTimeout     = 45 * time.Minute // the most a check may ask for itself
)

// classes is the closed set of check classes. A check runs only in a lane set up for its
// class; judged classes are answered by a person or a model, not by running.
var classes = map[string]struct{ offline, judged bool }{
	"ci":      {offline: true},
	"host":    {},
	"service": {},
	"cluster": {},
	"model":   {judged: true},
	"human":   {judged: true},
}

// windowsShells are the tags of checks that bash cannot stand in for.
var windowsShells = [...]string{"shell:pwsh", "shell:cmd"}

// Lane is where one class of check runs here. Target names the system it reaches; a check
// that names a target runs only in the lane for that target.
type Lane struct {
	Sandbox Sandbox
	Target  string
	Inside  []string // things that stand within the sandbox's own network, so that they need no other
	// Fresh starts a service that no check has used and says where it is, as the value of the one
	// variable a check declares; stop ends it. Without Fresh, checks meet what others left there.
	Fresh func(context.Context) (value string, stop func() error, err error)
}

// Neighbour is a repository that this one knows.
type Neighbour struct {
	Repo string // owner/name, as the origin of the clone says
	Dir  string // the operator's clone; empty when there is none
	Seal bool   // the event may not say its name or commit
}

// Runner is one machine's setup. The zero value of every optional field is safe.
type Runner struct {
	Repo      string                                // the repository the commit is read from; never written
	Name      string                                // what neighbours call it: the directory it is exported to
	Beside    map[string]Neighbour                  // the repositories a check may ask for, by name
	Lanes     map[string]Lane                       // by class
	Tool      string                                // what is recorded as having run the checks
	Host      []string                              // the environment names are taken from, usually os.Environ()
	Grant     []string                              // what a check may have if it declares it: variables, and things as package needs lists them
	Inputs    string                                // the one directory that folders for checks may come from; "" = none may
	UserHome  func(context.Context) (string, error) // whose home may not be in there; nil = the machine's list of users
	Roster    []byte                                // who is trusted, for a check that asks; empty = this machine has none
	RosterAt  string                                // the file it was taken from, which no check may change
	Owners    []string                              // whose repositories these are; no module of theirs is asked for, and none at all when empty
	Web       http.RoundTripper                     // for the one question of modules.go; nil = the network
	kept      []string                              // more folders that no check may change
	Scratch   string                                // parent of the run's directory; the system's if empty
	Timeout   time.Duration                         // per check, over what the check asks for; 0 leaves it to the check
	ModCache  string                                // Go module cache to take modules from, if go.sum confirms them
	InPod     []string                              // names of services whose checks only a run in a pod may answer
	Swept     []string                              // folders of a machine that only runs this: whatever a check leaves there is removed
	CacheSeed string                                // Go build cache to start from, never written
	Now       func() time.Time
	Watch     func(Observation) // told of each check as it ends
}

// Request asks one question: do these checks hold at this commit?
type Request struct {
	Brief    fact.ID
	Checks   []fact.Check
	Only     []string          // check ids to run; all when empty
	Commit   string            // full commit id
	At       map[string]string // neighbour → full commit id, where not its default branch
	Main     string            // where the default branch stood, and Branch its name; read from the clone when empty
	Branch   string
	Delivery string                      // the commit that delivered the work, if known; checks may ask for it
	There    map[string]string           // neighbour, as owner/name → the commit that delivered work there
	Base     []string                    // ids of the checks to run without the delivery too, where they should fail
	Files    []string                    // the brief's own files
	Answers  map[string]fact.CheckResult // from Runner.Answers: what a model says to the checks of its class
	By       fact.Actor
	Model    string
	Tier     string

	Dispatcher string
}

// Observation is what a person watching needs and the event does not carry.
type Observation struct {
	Check   string
	Base    bool
	Result  fact.Result
	Why     string
	Blocker *fact.Blocker
	Tail    string // end of the output, granted values removed; empty on a pass
	Took    time.Duration
}

// Run answers req. It returns an error only when there is nothing to record: the request
// itself is wrong or nobody is named as asking.
func (r Runner) Run(ctx context.Context, req Request) (fact.Event, error) {
	checks, err := req.selected()
	if err != nil {
		return fact.Event{}, err
	}
	head, err := openSource(ctx, r.Repo, req.Commit)
	if err != nil {
		return fact.Event{}, err
	}
	if head.main, head.branch = req.Main, req.Branch; req.Main == "" {
		if head.main, head.branch, err = defaultBranch(ctx, r.Repo); err != nil {
			return fact.Event{}, err
		}
	}
	base, err := head.firstParent(ctx, req.Delivery)
	if err != nil && len(req.Base) > 0 && (req.Delivery != "" || len(req.There) == 0) {
		return fact.Event{}, err
	}
	known := err == nil
	delivery := head
	if !known {
		base = head // all of the work is in the neighbours, and only they go back
	}
	if known {
		if delivery, err = openSource(ctx, r.Repo, req.Delivery); err != nil {
			return fact.Event{}, err
		}
	}
	s, err := r.open()
	if err != nil {
		return fact.Event{}, err
	}
	defer s.close()
	s.at, s.there = req.At, req.There
	if known {
		s.delivery = needs.DeliveryEnv(req.Delivery, base.commit)
	}

	run := &fact.Run{Tree: head.tree, Tool: r.Tool, Model: req.Model, Tier: req.Tier, Dispatcher: req.Dispatcher, Started: r.now(), Checks: []fact.CheckResult{}}
	for _, c := range checks {
		res, given := req.Answers[c.ID]
		if given {
			why := res.Answer.Reason
			if _, runs := c.Runs(); runs {
				res = settled(s.check(ctx, c, head, nil), res)
			}
			if s.Watch != nil {
				s.Watch(Observation{Check: c.ID, Result: res.Result, Why: "a model answered: " + why, Blocker: res.Blocker})
			}
		} else {
			res = s.check(ctx, c, head, nil)
			if res.Result != fact.Held && slices.Contains(req.Base, c.ID) && (known || len(req.back(c)) > 0) {
				without := &parent{asked: head, brought: res.Result == fact.Pass && brought(ctx, c, req.Files, base, delivery)}
				was := s.check(ctx, c, base, without)
				res.Base, res.BaseRepos = was.Result, was.Repos
			}
		}
		run.Checks = append(run.Checks, res)
		if b := res.Blocker; b != nil && run.Blocker == nil {
			run.Blocker = &fact.Blocker{Kind: b.Kind, Ref: c.ID + ": " + b.Ref}
		}
	}
	if head.main != head.commit {
		run.Main = head.main
	}
	if known && len(req.Base) > 0 {
		run.BaseCommit = base.commit
	}
	run.Verdict = overall(run.Checks)
	at := r.now()
	if run.Started.After(at) { // the clock was set back
		run.Started = at
	}
	return fact.Event{V: 1, Kind: fact.KRun, Brief: req.Brief, At: at,
		By: req.By, Commit: head.commit, Basis: fact.Recorded, Run: run}, nil
}

// back lists the neighbours with delivered work that c reads.
func (req Request) back(c fact.Check) (out []string) {
	for repo := range req.There {
		if c.Reads(repo) {
			out = append(out, repo)
		}
	}
	return out
}

func (r Runner) now() time.Time {
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	return now().UTC().Truncate(time.Second)
}

func (req Request) selected() ([]fact.Check, error) {
	switch {
	case req.Brief.Stream() == "" || req.Brief.Num() == "":
		return nil, fmt.Errorf("brief id %q is not <stream>/<number>", req.Brief)
	case req.By.Login == "" && req.By.UID == 0 && req.By.Kind != "unknown":
		return nil, errors.New("a run needs the identity that asked for it, or the word that it is unknown")
	}
	var out []fact.Check
	seen := map[string]bool{}
	for _, c := range req.Checks {
		if c.ID == "" || seen[c.ID] {
			return nil, fmt.Errorf("check id %q is empty or used twice", c.ID)
		}
		seen[c.ID] = true
		if c.Waits != "" {
			if slices.Contains(req.Only, c.ID) {
				return nil, fmt.Errorf("check %s waits for a builder, so it is not run: %s", c.ID, c.Waits)
			}
			continue
		}
		if len(req.Only) == 0 || slices.Contains(req.Only, c.ID) {
			out = append(out, c)
		}
	}
	for i, id := range req.Only {
		if !seen[id] {
			return nil, fmt.Errorf("there is no check %q", id)
		}
		if slices.Contains(req.Only[:i], id) {
			return nil, fmt.Errorf("check %q is named twice", id)
		}
	}
	if len(out) == 0 {
		if len(seen) > 0 {
			return nil, errors.New("every check waits for a builder, so there is nothing to run")
		}
		return nil, errors.New("there are no checks to run")
	}
	return out, nil
}

// overall is the worst answer: a failure outranks not knowing, which outranks waiting.
func overall(rs []fact.CheckResult) fact.Result {
	for _, worst := range []fact.Result{fact.Fail, fact.Unknown, fact.Held} {
		if slices.ContainsFunc(rs, func(r fact.CheckResult) bool { return r.Result == worst }) {
			return worst
		}
	}
	return fact.Pass
}

// session is the state of one Run.
type session struct {
	Runner
	dir      string
	warm     string // Go build cache with nothing in it that a check wrote
	warmed   map[string]bool
	warming  bool
	spoiled  string // why no later check can be answered
	stuck    string // a service may still be running, even for a check that never requested it
	modcache string
	ready    map[string]error // sandbox name → can it be used
	modules  *fetcher
	at       map[string]string // neighbour → the commit the caller asked for
	there    map[string]string // Request.There
	beside   map[string]*beside
	delivery []string // variables that name the delivery, when it is known
}

// beside is a neighbour at the commit this run reads.
type beside struct {
	Neighbour
	source
	name string
}

func (b *beside) record() fact.Beside {
	r := fact.Beside{Repo: b.name, Commit: b.commit}
	if b.Seal {
		return r.Sealed()
	}
	return r
}

// neighbours resolves what a check reads beside the subject, once for the whole run, so that all
// its checks see the same commits. Without the delivery, one that got work stands where it stood
// before that; with landed, all stand at their default branch. why says what is missing.
func (s *session) neighbours(ctx context.Context, c fact.Check, without, landed bool) (out []*beside, why string) {
	for _, entry := range c.Repos {
		name, pinned, _ := fact.ParseRepo(entry)
		if name == s.Name && fact.RepoSlug(entry) == "" {
			continue
		}
		// The folder of that name holds the work under test, and nothing may be laid over it.
		if name == s.Name {
			return nil, "needs " + entry + " beside it, in the place where this repository stands"
		}
		if landed && pinned != "" {
			return nil, "needs the cluster and " + entry + ", and beside the cluster's login only the default branch of a repository is read"
		}
		b := s.neighbour(ctx, entry, landed)
		if b == nil {
			return nil, "needs " + entry + " beside it"
		}
		if landed {
			for _, work := range []string{b.commit, s.at[name], s.delivered(b.Repo)} {
				if work == "" {
					continue
				}
				if err := b.hasLanded(ctx, work); err != nil {
					return nil, "needs the cluster and " + entry + ", where only what has landed is read: " + err.Error()
				}
			}
		}
		for repo, merge := range s.there {
			if !without || !strings.EqualFold(repo, b.Repo) {
				continue
			}
			was, err := b.firstParent(ctx, merge)
			if err != nil {
				return nil, "cannot take " + entry + " back to before the work: " + err.Error()
			}
			b = &beside{Neighbour: b.Neighbour, source: was, name: b.name}
		}
		out = append(out, b)
	}
	return out, ""
}

// delivered is the commit that brought work to the neighbour repo, or "".
func (s *session) delivered(repo string) string {
	for name, merge := range s.there {
		if strings.EqualFold(name, repo) {
			return merge
		}
	}
	return ""
}

func (s *session) neighbour(ctx context.Context, entry string, landed bool) *beside {
	key := entry
	if landed {
		key += " landed"
	}
	if b, seen := s.beside[key]; seen {
		return b
	}
	name, want, _ := fact.ParseRepo(entry)
	if want == "" && !landed {
		want = s.at[name]
	}
	b := &beside{Neighbour: s.Beside[name], name: name}
	err := errors.New("nobody has a clone of it")
	if b.Dir != "" && s.is(b.Neighbour, entry) {
		b.source, err = openBeside(ctx, b.Dir, want)
	}
	if err != nil {
		b = nil
	}
	s.beside[key] = b
	return b
}

// is: one folder can hold only one of two repositories with the same name.
func (Runner) is(n Neighbour, entry string) bool {
	slug := fact.RepoSlug(entry)
	return slug == "" || strings.EqualFold(slug, n.Repo)
}

// elsewhere names the neighbour a check was written for, when it says nothing of one: every path
// it uses is missing here, and the neighbour has some. Started here it would fail whatever the
// work is worth.
func (s *session) elsewhere(ctx context.Context, at source, paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	if here, err := at.has(ctx, paths); here || err != nil {
		return ""
	}
	for _, name := range slices.Sorted(maps.Keys(s.Beside)) {
		if name == s.Name || s.Beside[name].Dir == "" {
			continue
		}
		if b := s.neighbour(ctx, name, false); b != nil {
			if there, _ := b.has(ctx, paths); there {
				return name
			}
		}
	}
	return ""
}

// sealed: the event must not name something this check reads. A repository nobody described
// counts as one.
func (r Runner) sealed(c fact.Check) bool {
	return slices.ContainsFunc(c.Repos, func(entry string) bool {
		name, _, _ := fact.ParseRepo(entry)
		n, known := r.Beside[name]
		return n.Seal || !known && name != r.Name || !r.is(n, entry)
	})
}

func (r Runner) open() (*session, error) {
	dir, err := os.MkdirTemp(r.Scratch, "sg-run-")
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		return nil, err
	}
	s := &session{Runner: r, dir: dir, warm: filepath.Join(dir, "gocache"), warmed: map[string]bool{}, modcache: filepath.Join(dir, "modcache"),
		ready: map[string]error{}, modules: &fetcher{scratch: dir, given: r.ModCache, cache: filepath.Join(dir, "modcache"), host: r.Host, owners: r.Owners, web: r.Web, done: map[string][]string{}}, beside: map[string]*beside{}}
	if _, at, ok := fact.ParseRepo(s.Name); !ok || at != "" {
		s.Name = "tree"
	}
	return s, errors.Join(os.MkdirAll(s.warm, 0o755), os.MkdirAll(s.modcache, 0o755))
}

func (s *session) close() { removeAll(s.dir) }

// removeAll also removes directories a check or a tool left without write permission.
func removeAll(dir string) {
	if os.RemoveAll(dir) == nil {
		return
	}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if d != nil && d.IsDir() {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
	_ = os.RemoveAll(dir)
}

// parent is what only a run without the delivery needs to know.
type parent struct {
	asked   source // the commit whose scripts put the question
	brought bool   // see brought
}

func (s *session) check(ctx context.Context, c fact.Check, at source, without *parent) fact.CheckResult {
	start := time.Now()
	a := s.answer(ctx, c, at, without)
	res := fact.CheckResult{ID: c.ID, Hash: c.Hash(), Result: a.result, Sandbox: a.sandbox, Blocker: a.blocker, Repos: a.repos, Inputs: a.inputs, Main: a.main}
	if a.blocker != nil && a.sealed {
		res.Blocker = &fact.Blocker{Kind: a.blocker.Kind, Ref: "it reads a repository that this record may not name; the runner's own output has the reason"}
	}
	if a.ran {
		shown := a.out // the digest is of what may be shown
		if len(a.secrets) > 0 {
			// As one text, or a value that is split over the two streams would stay.
			shown.Stdout, shown.Stderr = []byte(mask(string(shown.both()), a.secrets)), nil
		}
		res.Exit, res.Output = &a.out.Exit, shown.Digest()
	}
	if s.Watch != nil {
		o := Observation{Check: c.ID, Base: without != nil, Result: a.result, Why: a.why, Blocker: a.blocker, Took: time.Since(start)}
		if a.result != fact.Pass {
			o.Tail = tail(a.out.both(), a.secrets)
		}
		s.Watch(o)
	}
	return res
}

type answer struct {
	result  fact.Result
	why     string
	blocker *fact.Blocker
	sandbox string
	ran     bool
	out     Outcome
	secrets []string
	repos   []fact.Beside
	inputs  []string
	main    string // the commit it ran with instead of the one asked about
	sealed  bool   // the reason is for the person watching only
}

func unknown(kind, why string) answer {
	return answer{why: why, blocker: &fact.Blocker{Kind: kind, Ref: why}}
}

func held(kind, why string) answer {
	a := unknown(kind, why)
	a.result = fact.Held
	return a
}

// lacking: no run on this machine, with what it was given, starts the check.
func lacking(what, why string) *answer {
	a := held(BlockEnvironment, why)
	a.blocker.Lacks = what
	return &a
}

func (s *session) answer(ctx context.Context, c fact.Check, at source, without *parent) answer {
	class, ok := classes[c.Class]
	command, runs := c.Runs()
	switch {
	case !ok:
		return unknown(BlockDefinition, fmt.Sprintf("unknown class %q", c.Class))
	case class.judged && runs:
		a := s.answer(ctx, command, at, without)
		if a.result == fact.Pass {
			a.result, a.why, a.blocker = fact.Held, "its command did what it should; now a model answers", &fact.Blocker{Kind: BlockHuman, Ref: "a model answers this check"}
		}
		return a
	case class.judged:
		return held(BlockHuman, "a "+c.Class+" answers this check")
	case slices.ContainsFunc(c.Tags, func(t string) bool { return slices.Contains(windowsShells[:], t) }):
		return *lacking(fact.LacksMachine, "needs a Windows host")
	}
	if err := Validate(c); err != nil {
		return unknown(BlockDefinition, err.Error())
	}
	place, _ := fact.ParseEnv(c.Env)
	if class.offline && place.Kind != "" && place.Kind != "tree" {
		return unknown(BlockDefinition, "a ci check depends on the commit only, but it declares "+c.Env)
	}
	cluster, asked := slices.Contains(needs.Uses(c), needs.Cluster), at
	var probes []string
	if cluster && without != nil {
		return unknown(BlockEnvironment, "with the login of the cluster the parent would run the same files, so nothing it answers shows that the work was missing")
	} else if cluster {
		var err error
		if at, probes, err = at.landed(ctx); err != nil {
			return held(BlockEnvironment, "needs the cluster, where a check runs only on what has landed: "+err.Error())
		}
	}
	lane, uses, no := s.surroundings(ctx, c, at, place, probes)
	if no != nil {
		return *no
	}
	if cluster {
		was, _, err := asked.scripts(ctx, c)
		is, _, err2 := at.scripts(ctx, c)
		if err := errors.Join(err, err2); err != nil {
			return unknown(BlockEnvironment, "could not read the script of the check: "+err.Error())
		}
		if !maps.EqualFunc(was, is, bytes.Equal) { // the record names the script by its text
			return held(BlockEnvironment, "its script reads differently in the default branch, which is what would run, than in the commit; run it at the default branch")
		}
	}
	name := lane.Sandbox.Name()
	if err := s.probe(ctx, lane.Sandbox); err != nil {
		return unknown(BlockEnvironment, name+": "+err.Error())
	}
	if s.spoiled != "" {
		return unknown(BlockEnvironment, s.spoiled)
	}
	if s.stuck != "" {
		return unknown(BlockEnvironment, s.stuck)
	}
	if shared := slices.Contains(uses, needs.Database) || cluster; shared && lane.Fresh == nil && without != nil {
		return unknown(BlockEnvironment, "the parent would meet what this check has just left in the service, so nothing it answers shows that the work was missing")
	}
	near, why := s.neighbours(ctx, c, without != nil, cluster)
	if why != "" {
		a := held(BlockEnvironment, why)
		a.sealed = s.sealed(c)
		return a
	}
	s.warmUp(ctx, c, at, near, lane)
	a := s.execute(ctx, c, at, without, near, lane, taken(inputs(place)), uses)
	a.sealed = s.sealed(c)
	for _, n := range near {
		a.repos = append(a.repos, n.record())
	}
	if a.sandbox = name; cluster {
		if a.main = at.commit; at.tree != asked.tree {
			a.why = strings.TrimPrefix(a.why+"; it ran with the files of the default branch at "+at.commit[:9]+", not of the commit", "; ")
		}
	}
	return a
}

// surroundings decides, before anything runs, where the check goes and what it may use there. A
// check that lacks something it needs is held: started without it, it would fail, and the work
// would be blamed.
func (s *session) surroundings(ctx context.Context, c fact.Check, at source, place fact.Env, probes []string) (lane Lane, uses []string, no *answer) {
	refuse := func(a answer) (Lane, []string, *answer) { return Lane{}, nil, &a }
	uses = needs.Uses(c)
	cluster := slices.Contains(uses, needs.Cluster)
	seen := needs.Of(c.Run, slices.Sorted(maps.Keys(s.Beside)))
	for _, t := range seen.Things {
		if !slices.Contains(uses, t) {
			return refuse(held(BlockDefinition, "needs "+label(t)+", which it does not declare"))
		}
	}
	for _, r := range seen.Repos {
		if r != s.Name && !slices.ContainsFunc(c.Repos, func(e string) bool { name, _, _ := fact.ParseRepo(e); return name == r }) {
			a := held(BlockDefinition, "needs "+r+" beside it, which it does not declare")
			a.sealed = s.Beside[r].Seal
			return refuse(a)
		}
	}
	if len(c.Repos) == 0 {
		if r := s.elsewhere(ctx, at, seen.Paths); r != "" {
			a := held(BlockDefinition, "needs to start in "+r+", which it does not declare")
			a.sealed = s.Beside[r].Seal
			return refuse(a)
		}
	}
	if seen.Home {
		return refuse(held(BlockDefinition, "needs a file of somebody's home directory, which no check is given"))
	}

	allowed := inputs(place)
	for _, t := range uses {
		allowed = append(append(allowed, logins[t]...), places[t]...)
	}
	for _, v := range seen.Vars {
		switch {
		case !needs.Delivery(v):
		case s.delivery == nil:
			return refuse(held(BlockEnvironment, "needs the commit that delivered the work, which nothing names"))
		default:
			continue
		}
		if !slices.Contains(allowed, v) {
			if strings.HasPrefix(v, "ASSAY_") && !strings.HasPrefix(v, needs.FolderNames) {
				return refuse(held(BlockDefinition, "needs the variable "+v+", which the runner scrubs unless the check declares an allowed input; this is not permission to run it outside admission"))
			}
			return refuse(held(BlockDefinition, "needs the variable "+v+", which it does not declare"))
		}
	}

	offline := classes[c.Class].offline
	lane = s.Lanes[c.Class]
	// Converted host checks can declare a service. Use only the pod's sealed
	// lane with a fresh hook, without installing a general host lane.
	if pg := s.Lanes["service"]; pg.Fresh != nil && podDatabase(c, pg.Target, s.Grant) {
		if _, sealed := pg.Sandbox.(Sealed); sealed {
			lane = pg
		}
	}
	// What asks for nothing special is better off where nothing special can be reached.
	if ci := s.Lanes["ci"]; c.Class == "host" && len(uses) == 0 && (place.Kind == "" || place.Kind == "tree") &&
		ci.Sandbox != nil && ci.Sandbox.Traits().Offline && s.probe(ctx, ci.Sandbox) == nil {
		lane = Lane{Sandbox: ci.Sandbox, Target: lane.Target}
	}
	switch {
	case lane.Sandbox == nil && !offline:
		return refuse(held(BlockEnvironment, "needs a lane for checks of class "+c.Class+", and this run was started without one"))
	case lane.Sandbox == nil:
		return refuse(unknown(BlockEnvironment, "this runner has no lane for class "+c.Class))
	case offline && !lane.Sandbox.Traits().Offline:
		return refuse(unknown(BlockEnvironment, "class "+c.Class+" needs a lane without network, and "+lane.Sandbox.Name()+" has one"))
	}
	for _, where := range []string{c.Target, place.Name} {
		if slices.ContainsFunc(s.InPod, func(n string) bool { return strings.EqualFold(n, where) }) { // a pod can answer, so nobody has to do without
			return refuse(held(BlockEnvironment, "needs "+where+", which for an admitted verifier stands only in a pod: order the run with --order, which takes only work admitted in this repository"))
		}
		if where != "" && lane.Target == "" {
			return refuse(held(BlockEnvironment, "needs "+where+", and this run does not say what it reaches: set ASSAY_"+strings.ToUpper(c.Class)+"_TARGET"))
		} else if where != "" && !strings.EqualFold(where, lane.Target) {
			return refuse(*lacking(fact.LacksMachine, fmt.Sprintf("needs %s, and this lane reaches %q", where, lane.Target)))
		}
	}
	if why := Probe(c, probes); why != "" {
		return refuse(held(BlockDefinition, why))
	}
	for _, t := range uses {
		// A lane set up for a named service or cluster is itself the grant of it, but one for a host
		// that has the name of a cluster is not.
		granted := slices.Contains(s.Grant, t) || slices.Contains(needs.Own(c), t) && c.Target+place.Name != "" && (!cluster || t == needs.Place(c.Class))
		switch what := fact.LacksMachine; {
		case lane.Sandbox.Traits().Offline && !slices.Contains(lane.Inside, t):
			return refuse(*lacking(what, "needs "+label(t)+", and the sandbox for class "+c.Class+" has no way to it"))
		case granted:
		case here(t, s.Host):
			return refuse(*notGranted(label(t), t))
		default:
			if len(logins[t]) > 0 {
				what = fact.LacksLogin
			}
			return refuse(*lacking(what, "needs "+label(t)+", which is missing here"))
		}
	}
	return lane, uses, nil
}

func label(thing string) string { name, _ := needs.Name(thing); return name }

func (s *session) probe(ctx context.Context, box Sandbox) error {
	name := box.Name()
	err, probed := s.ready[name]
	if !probed {
		err = box.Ready(ctx)
		s.ready[name] = err
	}
	return err
}

// thirdParty builds what the packages here need from elsewhere. That compiles and runs nothing of it.
const thirdParty = `go build $(go list -deps -test -f '{{if not .Module}}{{.ImportPath}}{{else if not .Module.Main}}{{.ImportPath}}{{end}}' ./... | grep -v '[ ]\|^vendor/' | sort -u)`

var usesGo = regexp.MustCompile(`\bgo\b`)

// warmUp fills the build cache that all checks start from, so that each need not build the same
// modules again. No check ever writes to it.
func (s *session) warmUp(ctx context.Context, c fact.Check, at source, near []*beside, lane Lane) {
	if s.CacheSeed != "" || c.In != "" || lane.Sandbox.Traits().OwnTools || !usesGo.MatchString(c.Run) {
		return
	}
	modes, err := at.modes(ctx)
	if err != nil {
		return
	}
	words := strings.FieldsFunc(c.Run, func(r rune) bool {
		return !strings.ContainsRune("./-_", r) && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, p := range slices.Sorted(maps.Keys(modes)) {
		dir := path.Dir(p)
		key := at.commit + " " + dir
		if path.Base(p) != "go.mod" || !plainFile(modes[p]) || dir != "." && !slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(strings.TrimPrefix(w, "./")+"/", dir+"/") }) || !plainDir.MatchString(dir) || s.warmed[key] {
			continue
		}
		s.warmed[key] = true
		s.warming = true
		s.execute(ctx, fact.Check{ID: c.ID, Class: c.Class, Run: "cd ./" + dir + " && " + thirdParty}, at, nil, near, lane, nil, nil) // without it, checks are slower
		s.warming = false
	}
}

var plainDir = regexp.MustCompile(`^[\w./-]+$`)

// limit is how long c may take. Whoever starts the run knows better than the check what the
// machine can spare, so a limit set there wins, shorter or longer.
func (s *session) limit(c fact.Check) time.Duration {
	if s.Timeout > 0 {
		return s.Timeout
	}
	if own, err := time.ParseDuration(c.Timeout); err == nil {
		return own
	}
	return defaultTimeout
}

// execute gives the check files, folders, a build cache and, where there is a way, a service of its
// own, so nothing an earlier check did can change this answer.
func (s *session) execute(ctx context.Context, c fact.Check, at source, without *parent, near []*beside, lane Lane, declared, uses []string) (a answer) {
	box, host := lane.Sandbox, s.Host
	// Every check sees the same paths, or Go would rebuild every package for each.
	dir := filepath.Join(s.dir, "check")
	defer removeAll(dir)
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		return unknown(BlockEnvironment, "the previous check's files could not be removed")
	}
	src, start := filepath.Join(dir, "src"), s.Name
	if c.In != "" {
		start = c.In
	}
	tmp := filepath.Join(dir, "tmp")
	if err := errors.Join(os.MkdirAll(filepath.Join(dir, "home"), 0o755), os.MkdirAll(tmp, 0o755), os.MkdirAll(src, 0o755)); err != nil {
		return unknown(BlockEnvironment, err.Error())
	}
	if err := s.trust(filepath.Join(dir, "home")); err != nil {
		return unknown(BlockEnvironment, "could not give the check a roster: "+err.Error())
	}
	given, why := s.folders(ctx, c)
	if why != "" {
		return held(BlockEnvironment, "needs the folder "+why)
	}
	if len(given.at) > 0 && box.Traits().OwnRoot {
		return held(BlockEnvironment, "needs a folder of this machine, and "+box.Name()+" shows it none")
	}
	files := Mount{Host: dir, At: dir, Write: true}
	temp := Mount{Host: tmp, At: tmp, Write: true}
	cache := filepath.Join(s.dir, "check-gocache")
	defer removeAll(cache)
	build := Mount{Host: cache, At: cache, Write: true}
	switch {
	case s.warming:
		build.Host = s.warm
	case box.Traits().Layers:
		build.Seed = cmp.Or(s.CacheSeed, s.warm)
		fallthrough
	default:
		err := os.Mkdir(cache, 0o755)
		if build.Seed == "" && err == nil {
			err = os.CopyFS(cache, os.DirFS(s.warm))
		}
		if err != nil {
			return unknown(BlockEnvironment, "could not give the check a build cache: "+err.Error())
		}
	}
	mods := Mount{Host: s.modcache, At: s.modcache}
	if box.Traits().OwnRoot {
		files.At, temp.At, build.At, mods.At = "/check", "/tmp", "/gocache", "/modcache"
	}
	fresh := lane.Fresh != nil && slices.Contains(uses, needs.Database) && !s.warming
	if fresh && len(declared) != 1 {
		return unknown(BlockDefinition, "a check of a service declares the one variable that says where the service is")
	}
	if fresh {
		// The hook gives the only address, so what the caller has is not even read.
		host = slices.DeleteFunc(slices.Clone(host), func(kv string) bool { return strings.HasPrefix(kv, declared[0]+"=") })
		host = append(host, declared[0]+"=not yet")
	}
	fill := strings.NewReplacer("{home}", files.At+"/home", "{tmp}", temp.At, "{gocache}", build.At, "{modcache}", mods.At)
	env, secrets, no := buildEnv(host, box.Traits(), fill, declared, s.Grant, uses)
	if no != nil {
		return *no
	}
	if err := at.export(ctx, filepath.Join(src, s.Name)); err != nil {
		return unknown(BlockEnvironment, "could not export the commit: "+err.Error())
	}
	if without != nil {
		if err := without.asked.lay(ctx, c, filepath.Join(src, s.Name)); err != nil {
			return unknown(BlockEnvironment, "could not put the check's own script into the parent's files: "+err.Error())
		}
	}
	all := []source{at}
	for _, n := range near {
		if err := n.export(ctx, filepath.Join(src, n.name)); err != nil {
			return unknown(BlockEnvironment, "could not export "+n.name+": "+err.Error())
		}
		all = append(all, n.source)
	}
	var gaps []string
	for _, one := range all { // also for a check that has a network: Go would ask for private names itself
		missing, err := s.modules.fetch(ctx, one)
		if err != nil {
			return unknown(BlockEnvironment, "could not prepare Go modules: "+err.Error())
		}
		gaps = append(gaps, missing...)
	}
	seen := traces{skip: []string{dir, cache}}
	if !box.Traits().OwnRoot {
		seen.kept, seen.swept = append([]string{s.dir}, s.kept...), s.Swept
		if s.warming {
			seen.skip = append(seen.skip, s.warm)
		}
		if err := seen.look(); err != nil {
			return unknown(BlockEnvironment, "could not see what is there before the check: "+err.Error())
		}
	}
	theirs := traces{kept: given.at}
	if t := box.Traits(); s.RosterAt != "" && !t.Offline && !t.OwnRoot {
		theirs.kept = append(slices.Clone(given.at), s.RosterAt)
	}
	if err := theirs.look(); err != nil {
		return unknown(BlockEnvironment, "could not see what stands in what it is only given to read")
	}
	done := func() error { return nil }
	defer func() { // a service first, as what it left is cleared like everything else
		if err := done(); err != nil {
			s.stuck = "the service of check " + c.ID + " could not be stopped, and another check might meet it"
			a = unknown(BlockEnvironment, "could not stop the service: "+mask(err.Error(), secrets))
		}
		if what, err := seen.clear(); err != nil || what != "" {
			s.spoiled = "check " + c.ID + " changed files that others use, so nothing after it can be answered: " + what
			a = unknown(BlockEnvironment, s.spoiled)
		}
		if changed, err := theirs.changed(); err != nil || changed {
			s.spoiled = "check " + c.ID + " changed what it was only given to read, so nothing after it can be answered"
			a = unknown(BlockEnvironment, s.spoiled)
		}
	}()
	if fresh {
		value, stop, err := lane.Fresh(ctx)
		if err != nil {
			s.stuck = "the service of check " + c.ID + " did not start, and what is left of it might answer another check"
			return unknown(BlockEnvironment, "could not start the service: "+err.Error())
		}
		done = stop
		host[len(host)-1] = declared[0] + "=" + value
		if env, secrets, no = buildEnv(host, box.Traits(), fill, declared, s.Grant, uses); no != nil {
			return *no
		}
	}
	env, secrets = append(append(env, given.env...), s.delivery...), append(given.hide, secrets...)
	limited, cancel := context.WithTimeout(ctx, s.limit(c))
	defer cancel()
	watch, front, err := s.watchGo(box, filepath.Join(dir, "go"), files.At+"/go")
	if err != nil {
		return unknown(BlockEnvironment, "could not put a watch on go: "+err.Error())
	}
	env = append(env, front)
	mounts := []Mount{temp, files, build, mods, watch}
	for _, n := range near {
		if n.name != c.In {
			mounts = append(mounts, Mount{Host: filepath.Join(src, n.name), At: files.At + "/src/" + n.name})
		}
	}
	dirs := s.toolDirs(box)
	for _, one := range all {
		dirs = append(dirs, one.objects...)
	}
	slices.Sort(dirs)
	for _, d := range slices.Compact(dirs) {
		mounts = append(mounts, Mount{Host: d, At: d})
	}
	out := box.Exec(limited, Spec{Argv: []string{shell, "-o", "pipefail", "-c", c.Run}, Env: env,
		Dir: files.At + "/src/" + start, Mounts: mounts})
	if mark, _ := fileIn(filepath.Join(dir, "go"), began); out.Blocked == nil && len(mark) == 0 {
		out.Exit, out.Blocked = -1, environment("bash never began the check, and what should have started it ended with exit %d: %s", out.Exit, lastLine(out.both()))
	}
	if asked, _ := fileIn(filepath.Join(dir, "home"), fact.RosterAsked); out.Blocked == nil && len(s.Roster) == 0 && len(asked) > 0 {
		out.Exit, out.Blocked = -1, environment("it asks who is trusted, and there is no roster here that reads")
	}
	notes, _ := fileIn(filepath.Join(dir, "go"), gowatch.Notes)
	e := evidence{Outcome: out, tree: filepath.Join(src, start), hollow: gowatch.Empty(notes), hide: secrets}
	if without == nil {
		a = decide(c, e, box.Traits().Offline, gaps, false)
	} else {
		a = decideBase(c, e, box.Traits().Offline, gaps, without.brought)
	}
	a.out, a.secrets, a.ran, a.inputs = out, secrets, out.Blocked == nil, append(given.named, origins(declared, fresh)...)
	if a.why = mask(a.why, secrets); a.blocker != nil {
		a.blocker = &fact.Blocker{Kind: a.blocker.Kind, Ref: mask(a.blocker.Ref, secrets), Lacks: a.blocker.Lacks}
	}
	return a
}

// trust puts the roster where a check looks for it, or a file that says whether it looked. It is a
// copy for each check, so nothing it does there reaches another one or the original.
func (s *session) trust(home string) error {
	name, text, mode := fact.RosterFile, s.Roster, fs.FileMode(0o400)
	if len(text) == 0 {
		name, mode = fact.RosterAsked, 0o600
	}
	at := filepath.Join(home, name)
	return errors.Join(os.MkdirAll(filepath.Dir(at), 0o700), os.WriteFile(at, text, mode))
}

// toolDirs are the host's PATH directories, which a private root must show to be usable.
func (s *session) toolDirs(box Sandbox) []string {
	if box.Traits().OwnTools {
		return nil
	}
	var out []string
	for _, kv := range s.Host {
		if list, ok := strings.CutPrefix(kv, "PATH="); ok {
			for _, d := range filepath.SplitList(list) {
				st, err := os.Stat(d)
				system := slices.ContainsFunc(systemDirs[:], func(p string) bool { return d == p || strings.HasPrefix(d, p+"/") })
				if err == nil && st.IsDir() && filepath.IsAbs(d) && !system {
					out = append(out, filepath.Clean(d))
					out = append(out, libraryOf(filepath.Clean(d))...)
				}
			}
		}
	}
	return out
}

// libraryOf returns the folders that go in bin reads beside its own. What else stands there may be
// somebody's home, so it is not shown.
func libraryOf(bin string) (out []string) {
	root := filepath.Dir(bin)
	version, _ := os.ReadFile(filepath.Join(root, "VERSION"))
	if !bytes.HasPrefix(version, []byte("go")) || !exists(filepath.Join(bin, "go")) || !isDir(filepath.Join(root, "pkg", "tool")) || !isDir(filepath.Join(root, "src", "runtime")) {
		return nil
	}
	for _, d := range []string{"lib", "pkg", "src"} {
		if at := filepath.Join(root, d); isDir(at) {
			out = append(out, at)
		}
	}
	return out
}

// decide turns what was observed into an answer. The guards around judge only ever take a
// verdict away; none can create a pass.
func decide(c fact.Check, e evidence, offline bool, gaps []string, brought bool) answer {
	if e.Blocked != nil {
		return unknown(e.Blocked.Kind, e.Blocked.Ref)
	}
	if why := ShellMissed(e.Outcome); why != "" && (!brought || e.Exit != 127) {
		return unknown(BlockEnvironment, why)
	}
	if goLostRe.Match(e.both()) { // whatever was expected: a check that wants a failure too
		return unknown(BlockEnvironment, "go did not find its own library, so it did nothing")
	}
	result, why := judge(c.Expect, e)
	lacks := ""
	if result == fact.Fail && offline {
		lacks = refused(c, e)
	}
	lost := "" // a line of the output, so it is printed and never goes into the record
	if result != fact.Pass {
		lost = gone(c.Run, e)
	}
	switch {
	case result == fact.Pass && (len(e.hollow) > 0 || RanNoTests(c.Run, e.Outcome)):
		return unknown(BlockDefinition, "a go test found no tests to run, or does not show that it ran any (-v names them)")
	case result == fact.Fail && len(gaps) > 0 && goResolveRe.Match(e.both()):
		return unknown(BlockEnvironment, "Go modules could not be downloaded: "+strings.Join(gaps, "; "))
	case result == fact.Fail && !offline && lookupRe.Match(e.both()):
		return unknown(BlockEnvironment, "it asks for a Go module that no go.sum of the commit names, and only those are downloaded, before it runs")
	case result == fact.Fail && offline && missingRe.Match(e.both()):
		return unknown(BlockEnvironment, "it looked for something that is not in a sandbox: "+string(missingRe.Find(e.both())))
	case lacks != "":
		return unknown(BlockEnvironment, "every test that failed needs something that a sandbox does not give: "+lacks)
	case result == fact.Unknown:
		a := unknown(BlockDefinition, why)
		a.why += lost
		return a
	}
	return answer{result: result, why: why + lost}
}

const tailBytes = 2048

// tail is the printable end of b with every secret removed first, so a cut cannot leave
// part of one behind.
func tail(b []byte, secrets []string) string {
	s := mask(string(b), secrets)
	if len(s) > tailBytes {
		s = s[len(s)-tailBytes:]
	}
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && (r < ' ' || r == 0x7f || r == '\uFFFD') {
			return -1
		}
		return r
	}, s)
}

// mask takes the longest first, or what one value has more than another would stay.
func mask(s string, secrets []string) string {
	for _, v := range slices.SortedFunc(slices.Values(secrets), func(a, b string) int { return len(b) - len(a) }) {
		s = strings.ReplaceAll(s, v, redacted)
	}
	return s
}

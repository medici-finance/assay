// Package runner runs a brief's checks and says what happened as one run event.
// It decides only from a check's typed matchers, and anything that could not be run or
// read is unknown with a reason, never a pass.
package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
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
}

// Neighbour is a repository that this one knows.
type Neighbour struct {
	Dir  string // the operator's clone; empty when there is none
	Seal bool   // the event may not say its name or commit
}

// Runner is one machine's setup. The zero value of every optional field is safe.
type Runner struct {
	Repo      string               // the repository the commit is read from; never written
	Name      string               // what neighbours call it: the directory it is exported to
	Beside    map[string]Neighbour // the repositories a check may ask for, by name
	Lanes     map[string]Lane      // by class
	Tool      string               // what is recorded as having run the checks
	Host      []string             // the environment names are taken from, usually os.Environ()
	Grant     []string             // what a check may have if it declares it: variables, and things as package needs lists them
	Scratch   string               // parent of the run's directory; the system's if empty
	Timeout   time.Duration        // per check
	ModCache  string               // Go module cache to fill and show read-only
	CacheSeed string               // Go build cache to start from, never written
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
	Delivery string            // the commit that delivered the work, if known; checks may ask for it
	Base     []string          // ids of the checks to run at its first parent too, where they should fail
	By       fact.Actor
	Model    string
	Tier     string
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
	head.main, head.branch = defaultBranch(ctx, r.Repo)
	base, err := head.firstParent(ctx, req.Delivery)
	if err != nil && len(req.Base) > 0 {
		return fact.Event{}, err
	}
	known := err == nil
	s, err := r.open()
	if err != nil {
		return fact.Event{}, err
	}
	defer s.close()
	s.at = req.At
	if known {
		s.delivery = needs.DeliveryEnv(req.Delivery, base.commit)
	}

	run := &fact.Run{Tree: head.tree, Tool: r.Tool, Model: req.Model, Tier: req.Tier, Checks: []fact.CheckResult{}}
	for _, c := range checks {
		res := s.check(ctx, c, head, false)
		if res.Result != fact.Held && slices.Contains(req.Base, c.ID) {
			res.Base = s.check(ctx, c, base, true).Result
		}
		run.Checks = append(run.Checks, res)
		if b := res.Blocker; b != nil && run.Blocker == nil {
			run.Blocker = &fact.Blocker{Kind: b.Kind, Ref: c.ID + ": " + b.Ref}
		}
	}
	if head.main != head.commit {
		run.Main = head.main
	}
	run.Verdict = overall(run.Checks)
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	return fact.Event{V: 1, Kind: fact.KRun, Brief: req.Brief, At: now().UTC().Truncate(time.Second),
		By: req.By, Commit: head.commit, Basis: fact.Recorded, Run: run}, nil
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
		if len(req.Only) == 0 || slices.Contains(req.Only, c.ID) {
			out = append(out, c)
		}
	}
	for _, id := range req.Only {
		if !seen[id] {
			return nil, fmt.Errorf("there is no check %q", id)
		}
	}
	if len(out) == 0 {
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
	gocache  string
	modcache string
	ready    map[string]error  // sandbox name → can it be used
	modules  map[string]string // commit → what could not be downloaded
	at       map[string]string // neighbour → the commit the caller asked for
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
// its checks see the same commits. why says what is missing.
func (s *session) neighbours(ctx context.Context, c fact.Check) (out []*beside, why string) {
	for _, entry := range c.Repos {
		if name, _, _ := fact.ParseRepo(entry); name == s.Name {
			continue
		}
		b := s.neighbour(ctx, entry)
		if b == nil {
			return nil, "needs " + entry + " beside it"
		}
		out = append(out, b)
	}
	return out, ""
}

func (s *session) neighbour(ctx context.Context, entry string) *beside {
	if b, seen := s.beside[entry]; seen {
		return b
	}
	name, want, _ := fact.ParseRepo(entry)
	if want == "" {
		want = s.at[name]
	}
	b := &beside{Neighbour: s.Beside[name], name: name}
	err := errors.New("nobody has a clone of it")
	if b.Dir != "" {
		b.source, err = openBeside(ctx, b.Dir, want)
	}
	if err != nil {
		b = nil
	}
	s.beside[entry] = b
	return b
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
		if b := s.neighbour(ctx, name); b != nil {
			if there, _ := b.has(ctx, paths); there {
				return name
			}
		}
	}
	return ""
}

// sealed: the event must not name something this check reads. A repository nobody described
// counts as one.
func (s *session) sealed(c fact.Check) bool {
	return slices.ContainsFunc(c.Repos, func(entry string) bool {
		name, _, _ := fact.ParseRepo(entry)
		n, known := s.Beside[name]
		return n.Seal || !known && name != s.Name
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
	s := &session{Runner: r, dir: dir, gocache: filepath.Join(dir, "gocache"), modcache: r.ModCache,
		ready: map[string]error{}, modules: map[string]string{}, beside: map[string]*beside{}}
	if _, at, ok := fact.ParseRepo(s.Name); !ok || at != "" {
		s.Name = "tree"
	}
	if s.modcache == "" {
		s.modcache = filepath.Join(dir, "modcache")
	}
	if s.Timeout <= 0 {
		s.Timeout = defaultTimeout
	}
	return s, errors.Join(os.MkdirAll(s.gocache, 0o755), os.MkdirAll(s.modcache, 0o755))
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

func (s *session) check(ctx context.Context, c fact.Check, at source, base bool) fact.CheckResult {
	start := time.Now()
	a := s.answer(ctx, c, at)
	res := fact.CheckResult{ID: c.ID, Hash: c.Hash(), Result: a.result, Sandbox: a.sandbox, Blocker: a.blocker, Repos: a.repos}
	if a.blocker != nil && a.sealed {
		res.Blocker = &fact.Blocker{Kind: a.blocker.Kind, Ref: "it reads a repository that this record may not name; the runner's own output has the reason"}
	}
	if a.ran {
		res.Exit, res.Output = &a.out.Exit, a.out.Digest()
	}
	if s.Watch != nil {
		o := Observation{Check: c.ID, Base: base, Result: a.result, Why: a.why, Blocker: a.blocker, Took: time.Since(start)}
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
	sealed  bool // the reason is for the person watching only
}

func unknown(kind, why string) answer {
	return answer{why: why, blocker: &fact.Blocker{Kind: kind, Ref: why}}
}

func held(kind, why string) answer {
	a := unknown(kind, why)
	a.result = fact.Held
	return a
}

func (s *session) answer(ctx context.Context, c fact.Check, at source) answer {
	class, ok := classes[c.Class]
	switch {
	case !ok:
		return unknown(BlockDefinition, fmt.Sprintf("unknown class %q", c.Class))
	case class.judged:
		return held(BlockHuman, "a "+c.Class+" answers this check")
	case slices.ContainsFunc(c.Tags, func(t string) bool { return slices.Contains(windowsShells[:], t) }):
		return held(BlockEnvironment, "needs a Windows host")
	}
	if err := Validate(c); err != nil {
		return unknown(BlockDefinition, err.Error())
	}
	place, _ := fact.ParseEnv(c.Env)
	if class.offline && place.Kind != "" && place.Kind != "tree" {
		return unknown(BlockDefinition, "a ci check depends on the commit only, but it declares "+c.Env)
	}
	_, vars := needs.Split(c.Needs)
	if class.offline && len(vars) > 0 {
		return unknown(BlockDefinition, "a ci check depends on the commit only, but it needs "+strings.Join(vars, ", "))
	}
	lane, uses, no := s.surroundings(ctx, c, at, place)
	if no != nil {
		return *no
	}
	name := lane.Sandbox.Name()
	if err := s.probe(ctx, lane.Sandbox); err != nil {
		return unknown(BlockEnvironment, name+": "+err.Error())
	}
	near, why := s.neighbours(ctx, c)
	if why != "" {
		a := held(BlockEnvironment, why)
		a.sealed = s.sealed(c)
		return a
	}
	a := s.execute(ctx, c, at, near, lane.Sandbox, unique(append(inputs(place), vars...)), uses)
	a.sealed = s.sealed(c)
	for _, n := range near {
		a.repos = append(a.repos, n.record())
	}
	a.sandbox = name
	return a
}

// surroundings decides, before anything runs, where the check goes and what it may use there. A
// check that lacks something it needs is held: started without it, it would fail, and the work
// would be blamed.
func (s *session) surroundings(ctx context.Context, c fact.Check, at source, place fact.Env) (lane Lane, uses []string, no *answer) {
	refuse := func(a answer) (Lane, []string, *answer) { return Lane{}, nil, &a }
	uses, vars := needs.Split(c.Needs)
	own := placeThing[c.Class]
	if own == "" {
		own = placeThing[place.Kind]
	}
	if own != "" && !slices.Contains(uses, own) {
		uses = append(uses, own)
	}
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

	allowed := append(inputs(place), vars...)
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
			return refuse(held(BlockDefinition, "needs the variable "+v+", which it does not declare"))
		}
	}

	offline := classes[c.Class].offline
	lane = s.Lanes[c.Class]
	// What asks for nothing special is better off where nothing special can be reached.
	if ci := s.Lanes["ci"]; c.Class == "host" && len(uses) == 0 && (place.Kind == "" || place.Kind == "tree") &&
		ci.Sandbox != nil && ci.Sandbox.Traits().Offline && s.probe(ctx, ci.Sandbox) == nil {
		lane = Lane{Sandbox: ci.Sandbox, Target: lane.Target}
	}
	switch {
	case lane.Sandbox == nil && !offline:
		return refuse(held(BlockEnvironment, "needs a runner for checks of class "+c.Class))
	case lane.Sandbox == nil:
		return refuse(unknown(BlockEnvironment, "this runner has no lane for class "+c.Class))
	case offline && !lane.Sandbox.Traits().Offline:
		return refuse(unknown(BlockEnvironment, "class "+c.Class+" needs a lane without network, and "+lane.Sandbox.Name()+" has one"))
	}
	for _, where := range []string{c.Target, place.Name} {
		if where != "" && !strings.EqualFold(where, lane.Target) {
			return refuse(held(BlockEnvironment, fmt.Sprintf("needs %s, and this lane reaches %q", where, lane.Target)))
		}
	}
	for _, t := range uses {
		// A lane set up for a named service or cluster is itself the grant of it.
		granted := slices.Contains(s.Grant, t) || t == own && c.Target+place.Name != ""
		if !granted || lane.Sandbox.Traits().Offline {
			return refuse(held(BlockEnvironment, "needs "+label(t)+", which this runner does not grant"))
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

// execute gives the check an export of its own, so nothing an earlier check did to the
// files can change this answer.
func (s *session) execute(ctx context.Context, c fact.Check, at source, near []*beside, box Sandbox, declared, uses []string) answer {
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
	files := Mount{Host: dir, At: dir, Write: true}
	temp := Mount{Host: tmp, At: tmp, Write: true}
	build := Mount{Host: s.gocache, At: s.gocache, Write: true, Seed: s.CacheSeed}
	mods := Mount{Host: s.modcache, At: s.modcache}
	if box.Traits().OwnRoot {
		files.At, temp.At, build.At, mods.At = "/check", "/tmp", "/gocache", "/modcache"
	}
	env, secrets, why := buildEnv(s.Host, box.Traits(), strings.NewReplacer("{home}", files.At+"/home",
		"{tmp}", temp.At, "{gocache}", build.At, "{modcache}", mods.At), declared, s.Grant, uses)
	if why != "" {
		return held(BlockEnvironment, "needs "+why)
	}
	if err := at.export(ctx, filepath.Join(src, s.Name)); err != nil {
		return unknown(BlockEnvironment, "could not export the commit: "+err.Error())
	}
	all := []source{at}
	for _, n := range near {
		if err := n.export(ctx, filepath.Join(src, n.name)); err != nil {
			return unknown(BlockEnvironment, "could not export "+n.name+": "+err.Error())
		}
		all = append(all, n.source)
	}
	var gaps []string
	for _, one := range all {
		if !box.Traits().Offline {
			break
		}
		missing, err := one.fetchModules(ctx, s.dir, s.modcache, s.Host, s.modules)
		if err != nil {
			return unknown(BlockEnvironment, "could not prepare Go modules: "+err.Error())
		}
		gaps = append(gaps, missing...)
	}
	env = append(env, s.delivery...)
	limited, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	mounts := []Mount{temp, files, build, mods}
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
	a := decide(c, evidence{out, filepath.Join(src, start)}, box.Traits().Offline, gaps)
	a.out, a.secrets, a.ran = out, secrets, out.Blocked == nil
	return a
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
				}
			}
		}
	}
	return out
}

// decide turns what was observed into an answer. The guards around judge only ever take a
// verdict away; none can create a pass.
func decide(c fact.Check, e evidence, offline bool, gaps []string) answer {
	if e.Blocked != nil {
		return unknown(e.Blocked.Kind, e.Blocked.Ref)
	}
	if why := shellMissed(e.Outcome); why != "" {
		return unknown(BlockEnvironment, why)
	}
	result, why := judge(c.Expect, e)
	switch {
	case result == fact.Pass && ranNoTests(c.Run, e.Outcome):
		return unknown(BlockDefinition, "a go test found no tests to run, or does not show that it ran any (-v names them)")
	case result == fact.Fail && len(gaps) > 0 && goResolveRe.Match(e.both()):
		return unknown(BlockEnvironment, "Go modules could not be downloaded: "+strings.Join(gaps, "; "))
	case result == fact.Fail && offline && missingRe.Match(e.both()):
		return unknown(BlockEnvironment, "it looked for something that is not in a sandbox: "+string(missingRe.Find(e.both())))
	case result == fact.Unknown:
		return unknown(BlockDefinition, why)
	}
	return answer{result: result, why: why}
}

const tailBytes = 2048

// tail is the printable end of b with every secret removed first, so a cut cannot leave
// part of one behind.
func tail(b []byte, secrets []string) string {
	s := string(b)
	for _, v := range secrets {
		s = strings.ReplaceAll(s, v, "[redacted]")
	}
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

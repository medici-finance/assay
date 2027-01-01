package runner

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
)

// Order is what the host fixes before a run in a pod, which has no network and no login. The host
// keeps its own copy: only what is in it can be taken over afterwards.
type Order struct {
	V          int             `json:"v"`
	ID         string          `json:"id"` // used once
	At         time.Time       `json:"at"`
	By         fact.Actor      `json:"by"`
	Model      string          `json:"model,omitempty"`
	Tier       string          `json:"tier,omitempty"`
	Dispatcher string          `json:"dispatcher,omitempty"`
	Brief      fact.ID         `json:"brief"`
	Commit     string          `json:"commit"`
	Tree       string          `json:"tree"`
	Image      string          `json:"image"`
	Main       string          `json:"main,omitempty"`
	Branch     string          `json:"branch,omitempty"`
	Delivery   string          `json:"delivery,omitempty"`
	Before     string          `json:"before,omitempty"` // its first parent
	Files      []string        `json:"files,omitempty"`
	Name       string          `json:"name"`
	Neighbours map[string]bool `json:"neighbours,omitempty"` // by name: may a record not say it
	Service    string          `json:"service,omitempty"`    // the service that stands in the pod
	Grant      []string        `json:"grant,omitempty"`
	Roster     string          `json:"roster,omitempty"` // Runner.Roster
	Checks     []Ordered       `json:"checks"`
}

type Ordered struct {
	Check fact.Check `json:"check"`
	Hash  string     `json:"hash"`           // as the host records it
	Base  bool       `json:"base,omitempty"` // run it without the delivery too
}

// Answer is what the pod saw. It says nothing of who ran it, which nobody could check.
type Answer struct {
	V      int                `json:"v"`
	Order  string             `json:"order"` // digest of the order's bytes
	Commit string             `json:"commit"`
	Tree   string             `json:"tree"`
	Image  string             `json:"image"`
	Tool   string             `json:"tool"`
	Checks []fact.CheckResult `json:"checks"`
}

// podDatabase limits the host-class exception to the service the witness
// supplies. The host applies the same rule when reading the answer.
func podDatabase(c fact.Check, target string, grants []string) bool {
	const dsn = "ASSAY_TEST_POSTGRES_DSN"
	return c.Class == "host" && c.Env == "service:disposable-postgres:"+dsn &&
		target == "disposable-postgres" && (c.Target == "" || c.Target == target) &&
		slices.Equal(grants, []string{dsn}) && slices.Equal(needs.Uses(c), []string{needs.Database})
}

// Order fixes req for a pod started from image.
func (r Runner) Order(ctx context.Context, req Request, image string) (Order, error) {
	checks, err := req.selected()
	if err = errors.Join(err, digestRef(image)); err != nil {
		return Order{}, err
	}
	if req.By.UID == 0 {
		return Order{}, errors.New("nobody could take the run over: the account that orders it is unknown")
	}
	head, err := openSource(ctx, r.Repo, req.Commit)
	if err != nil {
		return Order{}, err
	}
	if head.main, head.branch, err = defaultBranch(ctx, r.Repo); err != nil {
		return Order{}, err
	}
	before, err := head.firstParent(ctx, req.Delivery)
	if err != nil {
		if len(req.Base) > 0 {
			return Order{}, err
		}
		req.Delivery, before = "", source{}
	}
	o := Order{V: 1, ID: rand.Text(), At: r.now(), By: req.By, Model: req.Model, Tier: req.Tier, Dispatcher: req.Dispatcher,
		Brief: req.Brief, Commit: head.commit, Tree: head.tree, Image: image, Main: head.main, Branch: head.branch, Delivery: req.Delivery, Before: before.commit, Files: req.Files,
		Name: r.Name, Neighbours: map[string]bool{}, Service: r.Lanes["service"].Target, Grant: r.Grant, Roster: string(r.Roster)}
	for name, n := range r.Beside {
		o.Neighbours[name] = n.Seal
	}
	for _, c := range checks {
		o.Checks = append(o.Checks, Ordered{Check: c, Hash: c.Hash(), Base: slices.Contains(req.Base, c.ID)})
	}
	return o, nil
}

// Fill carries an order out inside the pod. r.Repo is the pod's checkout.
func (r Runner) Fill(ctx context.Context, order []byte) (Answer, fact.Result, error) {
	var o Order
	if err := fact.Strict(order, &o); err != nil {
		return Answer{}, 0, fmt.Errorf("the order: %w", err)
	}
	kept, err := os.MkdirTemp(r.Scratch, "sg-objects-")
	if err != nil {
		return Answer{}, 0, err
	}
	defer removeAll(kept)
	if err := received(ctx, r.Repo, kept, o.Commit, o.Delivery, o.Main); err != nil {
		return Answer{}, 0, fmt.Errorf("this checkout does not hold what was ordered, or holds something else under its name: %w", err)
	}
	r.Repo, r.kept = kept, []string{kept}
	head, err := openSource(ctx, r.Repo, o.Commit)
	switch {
	case err != nil:
		return Answer{}, 0, fmt.Errorf("the ordered commit is not in this checkout: %w", err)
	case head.tree != o.Tree:
		return Answer{}, 0, fmt.Errorf("commit %s holds tree %s here, and the order says %s", o.Commit, head.tree, o.Tree)
	}
	if o.Main != "" {
		if _, err := openSource(ctx, r.Repo, o.Main); err != nil {
			return Answer{}, 0, fmt.Errorf("the ordered default branch is not in this checkout: %w", err)
		}
	}
	if o.Delivery != "" {
		if before, err := head.firstParent(ctx, o.Delivery); err != nil {
			return Answer{}, 0, err
		} else if before.commit != o.Before {
			return Answer{}, 0, fmt.Errorf("the order says that %s was before the delivery, and here it is %s", o.Before, before.commit)
		}
	}
	req := Request{Brief: o.Brief, Commit: o.Commit, Main: o.Main, Branch: o.Branch, Delivery: o.Delivery, Files: o.Files, By: fact.Actor{Kind: "unknown"}}
	for _, c := range o.Checks {
		if req.Checks = append(req.Checks, c.Check); c.Base {
			req.Base = append(req.Base, c.Check.ID)
		}
	}
	box := Sealed{Image: o.Image}
	r.Name, r.Grant, r.Owners, r.Beside = o.Name, o.Grant, nil, map[string]Neighbour{}
	r.Roster, r.RosterAt = []byte(o.Roster), ""
	for name, seal := range o.Neighbours {
		r.Beside[name] = Neighbour{Seal: seal}
	}
	r.Lanes = map[string]Lane{"ci": {Sandbox: box}, "service": {Sandbox: box, Target: o.Service, Inside: []string{needs.Database}, Fresh: r.Lanes["service"].Fresh}}
	e, err := r.Run(ctx, req)
	if err != nil {
		return Answer{}, 0, err
	}
	return Answer{V: 1, Order: fingerprint(order), Commit: e.Commit, Tree: e.Run.Tree, Image: o.Image, Tool: r.Tool, Checks: e.Run.Checks}, e.Run.Verdict, nil
}

var (
	outputRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	toolRe   = regexp.MustCompile(`^[\w.+ -]{1,80}$`)
)

// Accept makes an event of what came back for an order. The code under test ran beside the program
// that wrote the answer, so everything is held against the order and the rest is taken from it. What
// a model said comes from outside the pod, from Runner.Answers.
func Accept(order, answer []byte, said map[string]fact.CheckResult) (Order, fact.Event, error) {
	var o Order
	var a Answer
	no := func(format string, x ...any) (Order, fact.Event, error) {
		return o, fact.Event{}, fmt.Errorf(format, x...)
	}
	if err := fact.Strict(order, &o); err != nil {
		return no("the order: %w", err)
	}
	if err := fact.Strict(answer, &a); err != nil {
		return no("the pod's file: %w", err)
	}
	for _, x := range [][3]string{{"order", a.Order, fingerprint(order)}, {"commit", a.Commit, o.Commit}, {"tree", a.Tree, o.Tree}, {"image", a.Image, o.Image}} {
		if x[1] != x[2] {
			return no("the pod's file is for another %s: %.80q, and ordered was %s", x[0], x[1], x[2])
		}
	}
	if !toolRe.MatchString(a.Tool) || len(a.Checks) != len(o.Checks) {
		return no("the pod's file does not answer each of the %d ordered checks, or does not say what ran them", len(o.Checks))
	}
	run := &fact.Run{Tree: o.Tree, Tool: a.Tool, Model: o.Model, Tier: o.Tier, Dispatcher: o.Dispatcher, Order: o.ID, Started: o.At}
	if o.Main != o.Commit {
		run.Main = o.Main
	}
	if slices.ContainsFunc(o.Checks, func(c Ordered) bool { return c.Base }) {
		run.BaseCommit = o.Before
	}
	for i, res := range a.Checks {
		want := o.Checks[i]
		if why := o.impossible(want, res); why != "" {
			return no("check %s: %s", want.Check.ID, why)
		}
		if x, given := said[res.ID]; given {
			if _, runs := want.Check.Runs(); runs {
				x = settled(res, x)
			}
			res = x
		}
		res.Hash = want.Hash
		if b := res.Blocker; b != nil {
			res.Blocker = &fact.Blocker{Kind: b.Kind, Ref: tail([]byte(strings.Join(strings.Fields(b.Ref), " ")), nil)}
			if run.Blocker == nil {
				run.Blocker = &fact.Blocker{Kind: b.Kind, Ref: res.ID + ": " + res.Blocker.Ref}
			}
		}
		run.Checks = append(run.Checks, res)
	}
	run.Verdict = overall(run.Checks)
	// The pod's clock proves nothing. Dated at the order, an old answer cannot outrank a newer run.
	return o, fact.Event{V: 1, Kind: fact.KRun, Brief: o.Brief, At: o.At, By: o.By, Commit: o.Commit, Basis: fact.Recorded, Run: run,
		Note: "ran in a pod, taken over by " + o.By.Called()}, nil
}

// impossible says why no run of this check in a pod ends with res.
func (o Order) impossible(asked Ordered, res fact.CheckResult) string {
	c, class, box := asked.Check, classes[asked.Check.Class], Sealed{Image: o.Image}.Name()
	command, runs := c.Runs()
	answered := res.Result == fact.Pass || res.Result == fact.Fail
	kinds := []string{BlockDefinition, BlockEnvironment, BlockHuman}
	switch {
	case res.Base == fact.Fail && needs.ConsumerCheck(c.Run):
		return "the pod cannot establish a consumer defect from the parent exit alone"
	case res.ID != c.ID:
		return fmt.Sprintf("the pod's file has %.40q in its place", res.ID)
	case res.Hash != c.Hash():
		return "the pod's file answers another wording"
	case (answered || res.Base != fact.Unknown) && c.Class == "host" && c.Env != "" && c.Env != "tree" && !podDatabase(c, o.Service, o.Grant):
		return "the order did not grant this host check a disposable database"
	case answered && (class.judged && (!runs || res.Result == fact.Pass) || slices.ContainsFunc(needs.Uses(command), func(t string) bool { return t != needs.Database }) || slices.ContainsFunc(c.Repos, o.beside)):
		return "a pod cannot answer it"
	case answered && (res.Exit == nil || res.Output == "" || res.Blocker != nil || res.Sandbox != box):
		return "an answer without its exit, output or sandbox, or with a reason why there is none"
	case !answered && (res.Blocker == nil || !slices.Contains(kinds, res.Blocker.Kind)):
		return "no answer and no reason"
	case res.Sandbox != "" && res.Sandbox != box, res.Output != "" && !outputRe.MatchString(res.Output), res.Base != fact.Unknown && !asked.Base, res.ByNumber, len(res.Repos)+len(res.BaseRepos) > 0, res.Main != "", res.Answer != nil:
		return "it says something that this run cannot know"
	case !o.origins(command, res):
		return "the origins of its inputs are missing, or are not ones that this order allows"
	}
	return ""
}

// beside says whether entry is another repository than the one under test.
func (o Order) beside(entry string) bool {
	name, _, _ := fact.ParseRepo(entry)
	return name != o.Name
}

func fingerprint(b []byte) string {
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}

// A pod has no folders to lend. The only input records it can return
// are the origins of the variables in the order, in declaration order.
func (o Order) origins(c fact.Check, res fact.CheckResult) bool {
	e, ok := fact.ParseEnv(c.Env)
	names := taken(inputs(e))
	if len(res.Inputs) == 0 {
		return len(names) == 0 || res.Exit == nil
	}
	// The sealed service hook is the only source for a converted host
	// check. Apply the same narrow exception as the execution path.
	if podDatabase(c, o.Service, o.Grant) {
		return slices.Equal(res.Inputs, origins(names, true))
	}
	if !ok || c.Class != "service" || e.Kind != "service" || !strings.EqualFold(e.Name, o.Service) || len(res.Inputs) != len(names) {
		return false
	}
	for i, name := range names {
		if !needs.Input(name) || slices.Contains(names[:i], name) || !slices.Contains(o.Grant, name) {
			return false
		}
		switch res.Inputs[i] {
		case name + "=inherited":
		case name + "=generated":
			if len(names) != 1 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

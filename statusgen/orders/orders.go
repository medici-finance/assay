// Package orders reads the driver's standing orders: one small file for each, in docs/orders. This
// package only says what a file means. Whether it is in force, and who merged it, the desk tools ask.
package orders

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/statusgen/tree"
)

// Dir is where the orders of a repository lie, on its main branch.
const Dir = "docs/orders"

// The kinds of order.
const (
	Hold  = "hold"  // leave these out
	First = "first" // take these before anything else, in this order
	Job   = "job"   // do this once
	Limit = "limit" // no more than this many at once
)

// Desks are the desks an order can be for.
var Desks = []string{"the-desk", "intake-desk", "worker-desk", "review-desk", "verify-desk"}

// Order is one file.
type Order struct {
	Name   string `yaml:"-" json:"name"`
	Kind   string `yaml:"kind" json:"kind"`
	For    Words  `yaml:"for" json:"for,omitempty"`     // none = every desk
	Items  Words  `yaml:"items" json:"items,omitempty"` // see ItemOf
	Text   string `yaml:"text" json:"text,omitempty"`   // what a job asks
	AtOnce int    `yaml:"at-once" json:"at_once,omitempty"`
	Until  Until  `yaml:"until" json:"until"`
	Why    string `yaml:"why" json:"why"`
}

// Until is the end of an order. Where it names more than one thing, all of them must have come.
type Until struct {
	Merged    Words  `yaml:"merged" json:"merged,omitempty"`       // pull requests, owner/repo#N
	Closed    Words  `yaml:"closed" json:"closed,omitempty"`       // issues, owner/repo#N
	Installed string `yaml:"installed" json:"installed,omitempty"` // the desk tools have this version or a later one
	Day       string `yaml:"day" json:"day,omitempty"`             // the last day it holds, UTC
}

// Words is a list that may be written as a single word.
type Words []string

func (w *Words) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		n = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{n}}
	}
	return n.Decode((*[]string)(w))
}

var (
	fileName = regexp.MustCompile(`^[a-z0-9-]{1,80}\.yaml$`)
	repoName = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)
	version  = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
)

// Item is what an order is about: a brief, a pull request or issue, or the next release of a repository.
type Item struct {
	Repo   string
	Brief  string // stream/NN, or stream/* for all of a stream
	Number int
	// Release is the act of releasing the repository.
	Release bool
}

// ItemOf reads owner/repo:stream/NN, owner/repo:stream/*, owner/repo#N and owner/repo:release.
func ItemOf(s string) (Item, bool) {
	if repo, _, isNumber := strings.Cut(s, "#"); isNumber {
		r, ok := tree.ParseRef(s)
		return Item{Repo: repo, Number: r.Issue}, ok && repoName.MatchString(repo)
	}
	repo, rest, ok := strings.Cut(s, ":")
	if !ok || !repoName.MatchString(repo) {
		return Item{}, false
	}
	if rest == "release" {
		return Item{Repo: repo, Release: true}, true
	}
	probe := rest
	if stream, all := strings.CutSuffix(rest, "/*"); all {
		probe = stream + "/01"
	}
	r, ok := tree.ParseRef(probe)
	return Item{Repo: repo, Brief: rest}, ok && string(r.ID) == probe
}

// Covers says whether the order with item i is about x.
func (i Item) Covers(x Item) bool {
	if !strings.EqualFold(i.Repo, x.Repo) || i.Release != x.Release || i.Number != x.Number {
		return false
	}
	if stream, all := strings.CutSuffix(i.Brief, "*"); all {
		return strings.HasPrefix(x.Brief, stream)
	}
	return i.Brief == x.Brief
}

// Is says whether a file in Dir is an order. The page that explains the folder is none.
func Is(p string) bool { return path.Dir(p) != Dir || path.Base(p) != "README.md" }

// Named says whether p has the place and the name of an order. The name is shown to the desks, so it is no
// free text.
func Named(p string) bool { return path.Dir(p) == Dir && fileName.MatchString(path.Base(p)) }

// Parse reads one file of Dir. Whatever it does not know is an error: a misspelt field could be a hold.
func Parse(p string, raw []byte) (Order, error) {
	o := Order{Name: strings.TrimSuffix(path.Base(p), ".yaml")}
	if !Named(p) {
		return o, fmt.Errorf("only .yaml files directly in %s are orders, with a name of a-z, 0-9 and -, no longer than 80", Dir)
	}
	d := yaml.NewDecoder(bytes.NewReader(raw))
	d.KnownFields(true)
	err := d.Decode(&o)
	if err == nil && !errors.Is(d.Decode(&struct{}{}), io.EOF) {
		err = errors.New("a file holds one order")
	}
	if err == nil {
		err = o.check()
	}
	if err != nil {
		return o, fmt.Errorf("%s: %s", p, strings.Join(strings.Fields(err.Error()), " "))
	}
	return o, nil
}

func (o Order) check() error {
	if strings.TrimSpace(o.Why) == "" {
		return errors.New("`why` is missing")
	}
	for _, d := range o.For {
		if !slices.Contains(Desks, d) {
			return fmt.Errorf("`for` names %q, which is none of %s", d, strings.Join(Desks, ", "))
		}
	}
	for _, s := range o.Items {
		if i, ok := ItemOf(s); !ok {
			return fmt.Errorf("item %q is none of owner/repo:stream/NN, owner/repo:stream/*, owner/repo#N, owner/repo:release", s)
		} else if i.Release && o.Kind != Hold {
			return errors.New("a release can only be held")
		}
	}
	has := map[string]bool{"items": len(o.Items) > 0, "text": strings.TrimSpace(o.Text) != "", "at-once": o.AtOnce != 0}
	needs, ok := map[string]string{Hold: "items", First: "items", Job: "text", Limit: "at-once"}[o.Kind]
	if !ok {
		return fmt.Errorf("`kind` is %q, and must be hold, first, job or limit", o.Kind)
	}
	for _, f := range []string{"items", "text", "at-once"} {
		if has[f] != (f == needs) {
			return fmt.Errorf("a %s has `%s`, and of `items`, `text` and `at-once` nothing else", o.Kind, needs)
		}
	}
	if o.AtOnce < 0 {
		return errors.New("`at-once` must be 1 or more; to stop a desk altogether, use its stop flag")
	}
	if o.Kind != Hold && len(o.For) == 0 {
		return fmt.Errorf("a %s says in `for` which desk it is for", o.Kind)
	}
	return o.Until.check()
}

func (u Until) check() error {
	if len(u.Merged)+len(u.Closed) == 0 && u.Installed == "" && u.Day == "" {
		return errors.New("`until` is missing: say what ends the order, as merged, closed, installed or day")
	}
	for _, s := range slices.Concat(u.Merged, u.Closed) {
		if i, ok := ItemOf(s); !ok || i.Number == 0 {
			return fmt.Errorf("`until` names %q, which is not owner/repo#N", s)
		}
	}
	if u.Installed != "" && !version.MatchString(u.Installed) {
		return fmt.Errorf("`installed` is %q, not a version like v1.2.3", u.Installed)
	}
	if _, err := time.Parse(time.DateOnly, u.Day); u.Day != "" && err != nil {
		return fmt.Errorf("`day` is %q, not a date like 2027-01-31", u.Day)
	}
	return nil
}

package main

import (
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

var (
	briefKeyForm = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)/0*([0-9]+[a-z]?)$`)
	briefName    = regexp.MustCompile(`^brief-([0-9]+[a-z]?)-[^/]*\.md$`)
	recordName   = regexp.MustCompile(`^([0-9]+[a-z]?)-[^/]*\.json$`)

	// What statusgen says when it cannot reach the authority behind a transition, whatever the change.
	undecided = regexp.MustCompile(`^(?:protected table: acceptance transition|acceptance transition: link [1-9][0-9]*)` +
		`(?:: evidence repair [0-9a-f]{12})?: could-not-check (?:repository|human) authority: `)
	otherStream = regexp.MustCompile(`: frontmatter stream "[^"]*" != directory name "`)
)

// briefKey drops the leading zeros of a brief's number, and is "" for what is no brief's key.
func briefKey(k string) string {
	m := briefKeyForm.FindStringSubmatch(trim(k))
	if m == nil {
		return ""
	}
	return m[1] + "/" + m[2]
}

// problemOf splits a PROBLEM line into the brief it names, if any, and its text.
func problemOf(line string) (key, text string) {
	lead, text, _ := strings.Cut(trim(strings.TrimPrefix(line, "PROBLEM:")), ":")
	return briefKey(lead), trim(text)
}

// scope is what a landing answers for: briefs, or whole streams.
type scope []string

func scopeOf(target string) scope {
	target = path.Clean(target)
	dir, file := path.Dir(target), path.Base(target)
	stream, above := path.Base(dir), path.Dir(dir)
	form := briefName
	switch {
	case above == outcome.Dir:
		form = recordName
	case above != "docs/streams" || dir == outcome.Dir:
		return nil
	case file == "README.md":
		return scope{}.stream(stream)
	}
	if m := form.FindStringSubmatch(file); m != nil {
		return scope{}.brief(stream + "/" + m[1])
	}
	return nil
}

func (s scope) brief(key string) scope {
	if key = briefKey(key); key != "" {
		return append(s, key)
	}
	return s
}

func (s scope) stream(name string) scope {
	if briefKey(name+"/0") != "" {
		return append(s, name)
	}
	return s
}

func (s scope) owns(key string) bool {
	stream, _, _ := strings.Cut(key, "/")
	return slices.Contains(s, key) || slices.Contains(s, stream)
}

// introduced lists the problems a change to target adds. One that statusgen could not decide about a brief outside the
// scope is only noted, as long as every brief names its own stream.
func introduced(target string, before, after []string, s scope) (out []string) {
	odd := func(p string) bool { return otherStream.MatchString(p) }
	excuse := len(s) > 0 && !slices.ContainsFunc(before, odd) && !slices.ContainsFunc(after, odd)
	for _, p := range without(after, before) {
		if key, text := problemOf(p); excuse && key != "" && !s.owns(key) && undecided.MatchString(text) {
			fmt.Fprintln(os.Stderr, "deskevidence: NOTICE: not counted as introduced by "+target+
				" (could-not-check on a brief this write does not touch): "+p)
			continue
		}
		out = append(out, p)
	}
	return out
}

// lintChange lists the problems the tree at root has only with the change.
func (a *auditor) lintChange(root string, c update) ([]string, error) {
	before, err := a.lint(root)
	if err != nil {
		return nil, err
	}
	s := &stage{root: root}
	defer s.restore()
	abs, err := s.hold(c.path, true, forLint)
	if err == nil {
		err = s.put(abs, c.new, true, forLint)
	}
	if err != nil {
		return nil, err
	}
	after, err := a.lint(root)
	if err != nil {
		return nil, err
	}
	added := introduced(c.path, before, after, scopeOf(c.path))
	if len(added) == 0 {
		return nil, nil
	}
	fmt.Fprintf(os.Stderr, "deskevidence: lint delta for %s: %d PROBLEM line(s) before this landing, %d introduced\n", c.path, len(before), len(added))
	if len(before) == 0 {
		fmt.Fprintln(os.Stderr, "  before: (none)")
	}
	for _, p := range before {
		fmt.Fprintln(os.Stderr, "  before: "+p)
	}
	for _, p := range added {
		fmt.Fprintln(os.Stderr, "  introduced: "+p)
	}
	return added, nil
}

// refuseAdded refuses such problems. of is the checkout to name.
func refuseAdded(c update, of string, added []string) error {
	if len(added) == 0 {
		return nil
	}
	return kit.Refusedf("refused: landing %s would introduce %d new statusgen PROBLEM(s) not present in %s before this change:\n%s",
		c.path, len(added), of, strings.Join(added, "\n"))
}

// requireClean refuses the problems of the briefs a record closes, and those that name none.
func requireClean(problems []string, closed ...string) error {
	keys := scope{}
	for _, k := range closed {
		keys = keys.brief(k)
	}
	var own []string
	for _, p := range problems {
		if key, _ := problemOf(p); key == "" || slices.Contains(keys, key) {
			own = append(own, p)
		} else {
			fmt.Fprintf(os.Stderr, "deskevidence: notice: %s — names a brief this record does not close; it is that brief's to fix, not this "+
				"outcome's to block\n", p)
		}
	}
	if own != nil {
		return kit.Refused("verified outcome requires a lint-valid closure tree:\n" + strings.Join(own, "\n"))
	}
	return nil
}

package workref

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type Kind string

const (
	Brief     Kind = "brief"
	Milestone Kind = "milestone"
)

// Identity names one brief or milestone. Cell and Repo are empty where a reference leaves them out.
type Identity struct {
	Kind                       Kind
	Cell, Repo, Stream, Number string
}

func (id Identity) String() string {
	return id.Cell + ":" + id.Repo + ":" + id.Stream + ":" + string(id.Kind[0]) + "-" + id.Number
}

// Compatibility is the older spelling of a brief, without its prefix. A milestone has none.
func (id Identity) Compatibility() string {
	if id.Kind != Brief {
		return ""
	}
	return id.Cell + ":" + id.Repo + ":" + id.Stream + ":" + id.Number
}

type Reference struct {
	Identity
	Revision uint64 // 0 when none is given
	Spelling string
}

// Context is the record that makes a reference, and supplies the parts it leaves out.
type Context struct{ Cell, Repo string }

type Root struct {
	Cell, Repo string
	Aliases    []string
}

type Binding struct {
	Identity Identity
	Key      string
	Aliases  []Identity
}

// Registry knows the repositories work may live in, and which identities mean the same work.
type Registry struct {
	roots    map[Context]Context
	bindings map[Identity]Binding
}

var (
	namePattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	briefNumber      = regexp.MustCompile(`^[0-9]{2,4}[a-z]?$`)
	issuePattern     = regexp.MustCompile(`^[A-Za-z0-9._/-]*#[0-9]+$`)
	milestonePattern = regexp.MustCompile(`^[0-9]{2,}$`)
)

func milestoneNumber(s string) bool {
	n, err := strconv.ParseUint(s, 10, 64)
	return milestonePattern.MatchString(s) && err == nil && n > 0
}

func NewRegistry(roots []Root, bindings []Binding) (Registry, error) {
	r := Registry{map[Context]Context{}, map[Identity]Binding{}}
	fail := func(format string, a ...any) (Registry, error) { return Registry{}, fmt.Errorf(format, a...) }
	for _, root := range roots {
		if !namePattern.MatchString(root.Cell) || !namePattern.MatchString(root.Repo) {
			return fail("invalid registry root")
		}
		canonical := Context{root.Cell, root.Repo}
		for _, repo := range append([]string{root.Repo}, root.Aliases...) {
			if !namePattern.MatchString(repo) {
				return fail("invalid repository alias %q", repo)
			}
			alias := Context{root.Cell, repo}
			if prior, ok := r.roots[alias]; ok && prior != canonical {
				return fail("repository alias collision: %s:%s", root.Cell, repo)
			}
			r.roots[alias] = canonical
		}
	}
	keys := map[string]Identity{}
	for _, b := range bindings {
		if b.Key == "" {
			return fail("empty logical key")
		}
		canonical, err := r.canonical(b.Identity)
		if err != nil {
			return Registry{}, err
		}
		if prior, ok := keys[b.Key]; ok && prior != canonical {
			return fail("logical key has multiple canonical identities")
		}
		keys[b.Key] = canonical
		for _, id := range append([]Identity{b.Identity}, b.Aliases...) {
			if id, err = r.canonical(id); err != nil {
				return Registry{}, err
			}
			if id.Kind != canonical.Kind {
				return fail("alias changes work kind")
			}
			if prior, ok := r.bindings[id]; ok && (prior.Key != b.Key || prior.Identity != canonical) {
				return fail("work alias collision: %s", id)
			}
			r.bindings[id] = Binding{Identity: canonical, Key: b.Key}
		}
	}
	return r, nil
}

func (r Registry) canonical(id Identity) (Identity, error) {
	fail := func(format string, a ...any) (Identity, error) { return Identity{}, fmt.Errorf(format, a...) }
	switch {
	case id.Kind != Brief && id.Kind != Milestone:
		return fail("unknown work kind")
	case !namePattern.MatchString(id.Cell) || !namePattern.MatchString(id.Repo) || !namePattern.MatchString(id.Stream):
		return fail("invalid owning context")
	case id.Kind == Brief && !briefNumber.MatchString(id.Number):
		return fail("invalid brief identity")
	case id.Kind == Milestone && !milestoneNumber(id.Number):
		return fail("invalid milestone identity")
	}
	root, ok := r.roots[Context{id.Cell, id.Repo}]
	if !ok {
		return fail("unknown owning root %s:%s", id.Cell, id.Repo)
	}
	id.Cell, id.Repo = root.Cell, root.Repo
	return id, nil
}

// Parse reads a reference of two to four parts, the last being a number, b-<number> or m-<number>@<revision>.
// want limits it to one kind; "" takes both.
func Parse(ref string, want Kind) (Reference, error) {
	fail := func(format string, a ...any) (Reference, error) { return Reference{}, fmt.Errorf(format, a...) }
	if want != "" && want != Brief && want != Milestone {
		return fail("unknown work-reference profile")
	}
	if ref == "" || strings.ContainsFunc(ref, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }) {
		return fail("work reference is empty or carries whitespace")
	}
	text, raw, hasRevision := strings.Cut(ref, "@")
	var revision uint64
	if hasRevision {
		if !digits(raw) {
			return fail("revision must be an exact positive integer")
		}
		var err error
		if revision, err = strconv.ParseUint(raw, 10, 64); err != nil || revision == 0 {
			return fail("revision must be an exact positive integer within uint64")
		}
	}
	before, after, slash := strings.Cut(text, "/")
	if slash {
		if strings.Contains(after, "/") {
			return fail("work reference is not a path")
		}
		if strings.Contains(after, ":") {
			return fail("slash must precede the final segment")
		}
		text = before + ":" + after
	}
	parts := strings.Split(text, ":")
	if len(parts) < 2 || len(parts) > 4 {
		return fail("expected two to four work-reference segments")
	}
	kind, number, prefixed := Brief, parts[len(parts)-1], false
	if n, ok := strings.CutPrefix(number, "b-"); ok {
		number, prefixed = n, true
	} else if n, ok := strings.CutPrefix(number, "m-"); ok {
		kind, number, prefixed = Milestone, n, true
	}
	switch {
	case want != "" && kind != want:
		return fail("wrong work kind")
	case !prefixed && revision != 0:
		return fail("legacy unprefixed references carry no revision selector")
	case slash && prefixed && len(parts) == 3:
		return fail("unsupported prefixed slash alias")
	case kind == Milestone && (!milestoneNumber(number) || revision == 0):
		return fail("milestone needs a padded positive number and exact positive version")
	case kind == Brief && !briefNumber.MatchString(number):
		return fail("invalid brief number %q", number)
	}
	for _, name := range parts[:len(parts)-1] {
		if !namePattern.MatchString(name) {
			return fail("invalid work-reference name %q", name)
		}
	}
	return Reference{identity(kind, parts, number), revision, ref}, nil
}

func identity(kind Kind, parts []string, number string) Identity {
	full := append(make([]string, 4-len(parts)), parts...)
	return Identity{kind, full[0], full[1], full[2], number}
}

// ParseQualified reads a brief identity as records write it: colons only, no prefix and no revision.
func ParseQualified(ref string) (Reference, error) {
	const use = "; use <cell>:<repo>:<stream>:<NN>"
	fail := func(format string, a ...any) (Reference, error) {
		return Reference{}, fmt.Errorf("%q: "+format, append([]any{ref}, a...)...)
	}
	_, after, slash := strings.Cut(ref, "/")
	switch {
	case ref == "":
		return Reference{}, errors.New("empty brief reference")
	case strings.TrimSpace(ref) != ref || strings.ContainsAny(ref, " \t\r\n"):
		return fail("a brief reference carries no whitespace")
	case issuePattern.MatchString(ref):
		return fail("an issue reference is not a brief identity" + use)
	case slash && !strings.Contains(ref, ":") && briefNumber.MatchString(after):
		return fail("the brief-v1 <stream>/<NN> form is refused" + use)
	case slash && !strings.Contains(ref, ":"):
		return fail("a path is not a brief identity" + use)
	case slash:
		return fail("a brief reference carries no path separator")
	}
	parts := strings.Split(ref, ":")
	if len(parts) < 2 || len(parts) > 4 {
		return fail("not a qualified brief reference" + use)
	}
	number := parts[len(parts)-1]
	if !briefNumber.MatchString(number) {
		return fail("brief number %q is not two to four digits", number)
	}
	for _, s := range parts[:len(parts)-1] {
		if !namePattern.MatchString(s) {
			return fail("segment %q is not a lower-case name", s)
		}
	}
	return Reference{identity(Brief, parts, number), 0, ref}, nil
}

// Result is a reference completed from its context and, through the registry, brought to its canonical identity.
type Result struct {
	Reference
	LogicalKey, Compatibility string
}

// Resolve completes and canonicalises a reference of the kind wanted.
func Resolve(ref string, declaring *Context, registry Registry, want Kind) (Result, error) {
	r, err := Parse(ref, want)
	if err == nil {
		err = r.complete(declaring)
	}
	if err != nil {
		return Result{}, err
	}
	if r.Identity, err = registry.canonical(r.Identity); err != nil {
		return Result{}, err
	}
	key := r.Identity.String()
	if b, ok := registry.bindings[r.Identity]; ok {
		r.Identity, key = b.Identity, b.Key
	}
	return Result{r, key, r.Compatibility()}, nil
}

// ResolveQualified completes a qualified brief reference without a registry.
func ResolveQualified(ref string, declaring *Context) (Result, error) {
	r, err := ParseQualified(ref)
	if err == nil {
		err = r.complete(declaring)
	}
	if err != nil {
		return Result{}, err
	}
	return Result{r, r.Identity.String(), r.Compatibility()}, nil
}

func (r *Reference) complete(declaring *Context) error {
	if r.Cell != "" {
		return nil
	}
	if declaring == nil {
		return fmt.Errorf("%q: an elided reference needs a declaring record; the declaring identity itself is always "+
			"<cell>:<repo>:<stream>:<NN>", r.Spelling)
	}
	r.Cell = declaring.Cell
	if r.Repo == "" {
		r.Repo = declaring.Repo
	}
	return nil
}

// Negotiated reports whether value is written with a logical key or a revision, which only a chosen subject may claim.
func Negotiated(value string) bool {
	return slices.ContainsFunc([]string{"@", ":b-", "/b-", ":m-", "/m-"}, func(s string) bool { return strings.Contains(value, s) })
}

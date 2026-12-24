package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// The type names of this file show up in YAML errors.
type manifest struct {
	Component string         `yaml:"component"`
	Version   string         `yaml:"version"`
	Provides  []provideEntry `yaml:"provides"`
	Inject    struct {
		Required []injectKey `yaml:"required"`
		Optional []injectKey `yaml:"optional"`
	} `yaml:"inject"`
	Apply     []applyStep `yaml:"apply"`
	Intercept []string    `yaml:"intercept"`
	path      string
}

func (m *manifest) String() string { return m.path + " (" + m.Component + ")" }

type applyStep struct {
	ID           string `yaml:"id"`
	Effect       string `yaml:"effect"`
	Boundary     string `yaml:"boundary"`
	Inverse      string `yaml:"inverse"`
	Ledger       string `yaml:"ledger"`
	Compensation string `yaml:"compensation"`
}

type injectKey struct {
	Key     string `yaml:"key"`
	Range   string `yaml:"range"`
	Flavour string `yaml:"flavour"`
}

// provideEntry is a bare key, or a key with a flavour and the file that shows it is installed.
type provideEntry struct {
	Key      string `yaml:"key"`
	Flavour  string `yaml:"flavour"`
	Evidence string `yaml:"evidence"`
}

func (p *provideEntry) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		p.Key = node.Value
		return nil
	}
	return node.Decode((*struct {
		Key      string `yaml:"key"`
		Flavour  string `yaml:"flavour"`
		Evidence string `yaml:"evidence"`
	})(p))
}

type provider struct{ component, version, flavour string }

// tree is everything the lint read. inactive holds why a component is inactive.
type tree struct {
	manifests []*manifest
	providers map[string][]provider
	bindings  map[string]string
	inactive  map[string]string
	problems  []string
}

func (t *tree) problem(format string, a ...any) {
	t.problems = append(t.problems, fmt.Sprintf(format, a...))
}

type lintReport struct {
	text     string
	problems int
}

func lintTree(root string, activation bool) (r lintReport, err error) {
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return r, fmt.Errorf("root %s does not exist", root)
	} else if err != nil {
		return r, fmt.Errorf("root %s unreadable: %w", root, err)
	}
	paths, nested, err := kit.FindManifests(root)
	if err != nil {
		return r, err
	}
	slices.Sort(paths)
	t := tree{providers: map[string][]provider{}, inactive: map[string]string{}}
	byID := map[string][]string{}
	for _, rel := range paths {
		m, err := readManifest(root, rel)
		if err != nil {
			t.problem("%v", err)
			continue
		}
		t.manifests = append(t.manifests, m)
		byID[m.Component] = append(byID[m.Component], rel)
		for _, p := range m.Provides {
			t.providers[p.Key] = append(t.providers[p.Key], provider{m.Component, m.Version, p.Flavour})
			if strings.HasPrefix(m.Component, "assay/") && !strings.HasPrefix(p.Key, "assay.") {
				t.problem("%s: provides key %q outside the assay. namespace from a component in the assay/ namespace (§3)", m, p.Key)
			}
		}
		for _, step := range m.Apply {
			if step.Boundary == "outside" && strings.TrimSpace(step.Ledger) == "" {
				t.problem("%s: outside apply step %q has no ledger: value (component-model.md §5 — an outside effect with no ledger line cannot be found for compensation)", m, step.ID)
			}
		}
	}
	for id, paths := range byID {
		if len(paths) > 1 {
			t.problem("duplicate component id %q declared by: %s", id, strings.Join(paths, ", "))
		}
	}
	for _, m := range t.manifests {
		t.checkRanges(m)
	}
	t.checkCycles()
	exclusive, err := exclusiveKeys(root)
	if err != nil {
		return r, err
	}
	if t.bindings, err = t.readBindings(root, exclusive); err != nil {
		return r, err
	}
	t.activate(root)
	for key, selected := range t.bindings {
		if why, off := t.inactive[selected]; off {
			t.problem("binding %s selected provider %s is INACTIVE: %s", key, selected, why)
		}
	}
	for _, key := range exclusive {
		var active []string
		for _, p := range t.providers[key] {
			if _, off := t.inactive[p.component]; !off {
				active = append(active, p.component)
			}
		}
		if slices.Sort(active); len(active) > 1 {
			t.problem("%s has %d ACTIVE providers: %s", key, len(active), strings.Join(active, ", "))
		}
	}
	slices.Sort(t.problems)
	slices.Sort(nested)

	var b strings.Builder
	for _, n := range nested {
		fmt.Fprintf(&b, "SKIPPED: %s: nested checkout (carries .git), not this tree\n", filepath.ToSlash(n))
	}
	for _, p := range t.problems {
		fmt.Fprintf(&b, "PROBLEM: %s\n", p)
	}
	if activation {
		b.WriteString("ACTIVATION:\n")
		for _, id := range kit.SortedKeys(byID) {
			if why, off := t.inactive[id]; off {
				fmt.Fprintf(&b, "  %s: INACTIVE — %s\n", id, why)
			} else {
				fmt.Fprintf(&b, "  %s: ACTIVE\n", id)
			}
		}
	}
	if len(t.problems) > 0 {
		fmt.Fprintf(&b, "checked-failed: %d problem(s) across %d manifest(s)\n", len(t.problems), len(t.manifests))
	} else {
		fmt.Fprintf(&b, "checked-clean: %d manifest(s), every inject.required resolves in range, no cycles\nchecked-clean\n", len(t.manifests))
	}
	return lintReport{b.String(), len(t.problems)}, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func readManifest(root, rel string) (*manifest, error) {
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		return nil, fmt.Errorf("%s: unreadable: %v", rel, err)
	}
	var raw map[string]yaml.Node
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s: not valid YAML: %v", rel, err)
	}
	for _, key := range []string{"component", "version", "provides", "inject", "apply"} {
		if _, ok := raw[key]; !ok {
			return nil, fmt.Errorf("%s: missing required key %q (§2: component, version, provides, inject, apply are REQUIRED)", rel, key)
		}
	}
	m := manifest{path: rel}
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: not valid manifest YAML: %v", rel, err)
	}
	if strings.TrimSpace(m.Component) == "" {
		return nil, fmt.Errorf("%s: empty component id", rel)
	}
	if strings.TrimSpace(m.Version) == "" {
		return nil, fmt.Errorf("%s: %s: empty version", rel, m.Component)
	}
	return &m, nil
}

func (t *tree) checkRanges(m *manifest) {
next:
	for _, req := range m.Inject.Required {
		if len(t.providers[req.Key]) == 0 {
			t.problem("%s: inject.required key %q has no provider (unresolved)", m, req.Key)
			continue
		}
		if strings.TrimSpace(req.Range) == "" {
			continue
		}
		var seen []string
		for _, p := range t.providers[req.Key] {
			ok, err := satisfies(p.version, req.Range)
			if err != nil {
				t.problem("%s: inject.required key %q has unparseable range %q: %v", m, req.Key, req.Range, err)
			}
			if ok || err != nil {
				continue next
			}
			seen = append(seen, p.component+"@"+p.version)
		}
		t.problem("%s: inject.required key %q needs a provider in range %q; provider(s) out of range: %s", m, req.Key, req.Range, strings.Join(seen, ", "))
	}
}

// checkCycles reports each cycle once, by its set of members.
func (t *tree) checkCycles() {
	needs := map[string]map[string]bool{}
	for _, m := range t.manifests {
		if needs[m.Component] == nil {
			needs[m.Component] = map[string]bool{}
		}
		for _, req := range m.Inject.Required {
			for _, p := range t.providers[req.Key] {
				needs[m.Component][p.component] = true
			}
		}
	}
	visited, reported := map[string]bool{}, map[string]bool{}
	var stack []string
	var visit func(id string)
	visit = func(id string) {
		visited[id] = true
		stack = append(stack, id)
		for _, next := range kit.SortedKeys(needs[id]) {
			if i := slices.Index(stack, next); i >= 0 {
				members := strings.Join(slices.Sorted(slices.Values(stack[i:])), "|")
				if !reported[members] {
					reported[members] = true
					t.problem("cycle among inject.required: %s -> %s", strings.Join(stack[i:], " -> "), next)
				}
			} else if !visited[next] {
				visit(next)
			}
		}
		stack = stack[:len(stack)-1]
	}
	for _, id := range kit.SortedKeys(needs) {
		if !visited[id] {
			visit(id)
		}
	}
}

var reKey = regexp.MustCompile("`(assay\\.[A-Za-z0-9_.-]+)`")

// exclusiveKeys are the keys that components/KEYS.md allows one active provider, sorted.
func exclusiveKeys(root string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(root, "components", "KEYS.md"))
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("components/KEYS.md: unreadable: %w", err)
	}
	var keys []string
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.Contains(line, "exclusive: true") {
			for _, m := range reKey.FindAllStringSubmatch(line, -1) {
				keys = append(keys, m[1])
			}
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys), nil
}

// readBindings reads which provider the tree chose for an exclusive key.
func (t *tree) readBindings(root string, exclusive []string) (map[string]string, error) {
	path := filepath.Join(root, "components", "bindings.yaml")
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("bindings must be a regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Schema   int               `yaml:"schema"`
		Bindings map[string]string `yaml:"bindings"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("invalid declaration bindings: %w", err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("trailing declaration bindings document")
	}
	if doc.Schema != 1 || len(doc.Bindings) == 0 {
		return nil, errors.New("declaration bindings require schema 1 and a nonempty map")
	}
	for _, key := range kit.SortedKeys(doc.Bindings) {
		if !slices.Contains(exclusive, key) {
			return nil, fmt.Errorf("binding key %s is not declared exclusive", key)
		}
		matches := 0
		for _, p := range t.providers[key] {
			if p.component == doc.Bindings[key] {
				matches++
			}
		}
		if matches != 1 {
			return nil, fmt.Errorf("binding %s selects unknown or ambiguous provider %s", key, doc.Bindings[key])
		}
	}
	return doc.Bindings, nil
}

// activate finds the inactive components: first by themselves, then until nothing changes by what they need.
func (t *tree) activate(root string) {
	for _, m := range t.manifests {
		for _, p := range m.Provides {
			if p.Evidence != "" && !exists(filepath.Join(root, p.Evidence)) {
				t.inactive[m.Component] = "installed-shape marker " + p.Evidence + " absent"
			}
		}
	}
	for _, key := range kit.SortedKeys(t.bindings) {
		for _, p := range t.providers[key] {
			if p.component != t.bindings[key] {
				t.inactive[p.component] = "declaration binding " + key + " selects " + t.bindings[key]
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, m := range t.manifests {
			if _, off := t.inactive[m.Component]; off {
				continue
			}
			if why := t.unmet(m); why != "" {
				t.inactive[m.Component], changed = why, true
			}
		}
	}
}

func (t *tree) unmet(m *manifest) string {
	for _, req := range m.Inject.Required {
		providers := t.providers[req.Key]
		if len(providers) == 0 {
			return req.Key + " has no provider"
		}
		var others []string
		if slices.ContainsFunc(providers, func(p provider) bool {
			if req.Flavour != "" && p.flavour != req.Flavour {
				others = append(others, p.flavour)
				return false
			}
			ok, err := satisfies(p.version, req.Range)
			_, off := t.inactive[p.component]
			return (req.Range == "" || ok && err == nil) && !off
		}) {
			continue
		}
		if len(others) > 0 {
			slices.Sort(others)
			return fmt.Sprintf("%s flavour %s ≠ %s", req.Key, strings.Join(slices.Compact(others), ","), req.Flavour)
		}
		return req.Key + " has no active provider"
	}
	return ""
}

// satisfies reports whether version meets every space-separated term of a range.
func satisfies(version, terms string) (bool, error) {
	v, err := parseSemver(version)
	if err != nil {
		return false, fmt.Errorf("provider version %q: %w", version, err)
	}
	for _, term := range strings.Fields(terms) {
		op := ""
		for _, known := range []string{">=", "<=", "==", ">", "<", "="} {
			if strings.HasPrefix(term, known) {
				op = known
				break
			}
		}
		want, err := parseSemver(term[len(op):])
		if err != nil {
			return false, fmt.Errorf("range term %q: %w", term, err)
		}
		c := slices.Compare(v[:], want[:])
		if !map[string]bool{">=": c >= 0, "<=": c <= 0, ">": c > 0, "<": c < 0, "=": c == 0, "==": c == 0, "": c == 0}[op] {
			return false, nil
		}
	}
	return true, nil
}

func parseSemver(s string) (v [3]int, err error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	for i, part := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || len(parts) > 3 {
			return v, fmt.Errorf("not a semver: %q", s)
		}
		v[i] = n
	}
	return v, nil
}

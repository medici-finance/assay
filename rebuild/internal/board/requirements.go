package board

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/productintent"
)

// Requirement is one entry of docs/streams/requirements.
type Requirement struct {
	ID          string   `yaml:"id"`
	Date        string   `yaml:"date"`
	Title       string   `yaml:"title"`
	Impact      string   `yaml:"impact"`
	AskedBy     string   `yaml:"asked-by"`
	Acceptance  []string `yaml:"acceptance"`
	Status      string   `yaml:"status"`
	SatisfiedBy []string `yaml:"satisfied-by,omitempty"`
	File        string   `yaml:"-"`
	intent      productintent.Document
}

const requirementsDir = "docs/streams/requirements"

var (
	dayRe               = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	impacts             = []string{"minor", "major", "critical"}
	requirementStatuses = []string{"proposed", "accepted", "satisfied", "withdrawn"}
	requirementID       = regexp.MustCompile(`^REQ-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
	requirementCrossRef = regexp.MustCompile(`^[a-z0-9]+:REQ-[a-z0-9][a-z0-9-]{8,18}[a-z0-9]$`)
)

// badRequirementRef is "" for a reference this repository can cite.
func badRequirementRef(ref string, reg *aliasRegistry) string {
	switch {
	case requirementID.MatchString(ref):
		return ""
	case requirementCrossRef.MatchString(ref):
		alias, _, _ := strings.Cut(ref, ":")
		return reg.unknownAlias(alias)
	}
	return fmt.Sprintf("%q is not a valid requirement reference (want REQ-<slug> or <alias>:REQ-<slug>, slug 10-20 chars of [a-z0-9-] starting and ending alphanumeric)", ref)
}

func countRequirements(n int) string { return fmt.Sprintf("%d %s", n, plural(n, "requirement")) }

func (v *View) requirements() ([]Requirement, error) {
	type result struct {
		entries []Requirement
		err     error
	}
	r := once(v, "requirements", func() result {
		out, err := readRegister(v, "requirements", func(file, front, _ string) (e Requirement, err error) {
			if err := yaml.Unmarshal([]byte(front), &e); err != nil {
				return e, err
			}
			var fields map[string]any
			if err := yaml.Unmarshal([]byte(front), &fields); err != nil {
				return e, err
			}
			if extension, ok := fields["product-intent"]; ok {
				if e.intent, err = productintent.Read(extension); err != nil {
					return e, err
				}
				if r := e.intent.Record; r != nil && r.Subject.Requirement != e.ID {
					return e, errors.New("product-intent: subject requirement differs from base id")
				}
			}
			e.File = file
			return e, nil
		})
		slices.SortStableFunc(out, func(a, b Requirement) int { return strings.Compare(a.ID, b.ID) })
		return result{out, err}
	})
	return r.entries, r.err
}

func filled(list []string) (out []string) {
	for _, s := range list {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func requirementRegister(v *View) (r report) {
	entries, err := v.requirements()
	if err != nil {
		r.prob("requirements register unreadable: %v", err)
		return r
	}
	files, err := v.readDir(v.path(requirementsDir))
	if err != nil && !os.IsNotExist(err) {
		r.prob("requirements register unreadable: %v", err)
	}
	var strays []string
	for _, f := range files {
		switch name := f.Name(); {
		case strings.HasPrefix(name, "."):
		case f.IsDir():
			strays = append(strays, name+"/")
		case !strings.HasSuffix(name, ".md"):
			strays = append(strays, name)
		}
	}
	slices.Sort(strays)
	for _, s := range strays {
		r.prob("docs/streams/%s/%s: not a requirement entry and not the register's README — the register directory is skipped by stream discovery (it is a register, not a stream), so nothing reads a file that is neither; move it out of the register, or give it the entry shape (registers-v1 §2.1: one entry per <slug>.md file)", "requirements", s)
	}
	if len(entries) == 0 {
		return r
	}
	reg, err := v.aliases()
	if err != nil {
		r.prob("%s", err.Error())
	}
	owner := map[string]string{}
	for _, e := range entries {
		p := requirementsDir + "/" + e.File
		if version := e.intent.Version; version != "" {
			state := "supported; approval and observations require explicit evidence snapshots"
			if version != productintent.Schema {
				state = "unsupported; payload retained, never evaluated"
				if e.intent.Mandatory {
					r.prob("%s: unsupported mandatory product-intent version %q", p, version)
				}
			}
			r.note("%s: product-intent %q: %s", p, version, state)
		}
		if e.ID == "" {
			r.prob("%s: id is required — a requirement with no typed id cannot be cited", p)
		} else {
			if !requirementID.MatchString(e.ID) {
				r.prob("%s: invalid id %q — a requirement id is REQ-<slug> (slug 10-20 chars of [a-z0-9-], starting and ending alphanumeric)", p, e.ID)
			}
			if prev, dup := owner[e.ID]; dup {
				r.prob("%s: id %q is already used by %s — two register entries MUST NOT share an id", p, e.ID, prev)
			} else {
				owner[e.ID] = p
			}
		}
		if !dayRe.MatchString(strings.TrimSpace(e.Date)) {
			r.prob("%s: date %q is not an ISO-8601 YYYY-MM-DD date", p, e.Date)
		}
		if strings.TrimSpace(e.Title) == "" {
			r.prob("%s: title is required", p)
		}
		if strings.TrimSpace(e.AskedBy) == "" {
			r.prob("%s: asked-by is required — a requirement with no asker is an assertion, not an ask", p)
		}
		if !in(strings.TrimSpace(e.Impact), impacts...) {
			r.prob("%s: impact %q is not one of the ordered levels %s (registers-v1 §3.5: a new register's severity axis is required on every entry, from its first version)", p, e.Impact, strings.Join(impacts, " < "))
		}
		status := strings.TrimSpace(e.Status)
		if !in(status, requirementStatuses...) {
			r.prob("%s: status %q is not one of the lifecycle values %s", p, e.Status, strings.Join(requirementStatuses, " -> "))
		}
		if len(filled(e.Acceptance)) == 0 {
			r.prob("%s: acceptance must carry at least one criterion — a requirement with no acceptance criteria states an ask nobody can settle", p)
		}
		by := filled(e.SatisfiedBy)
		for _, ref := range by {
			if why := reg.badRef(ref); why != "" {
				r.prob("%s: satisfied-by ref %s", p, why)
			}
		}
		if status == "satisfied" && len(by) == 0 {
			r.prob("%s: status is %q but satisfied-by names no brief — a satisfaction claim must say what is claimed to satisfy it", p, "satisfied")
		}
	}
	r.note("docs/streams/%s: %s parsed — traceability is checked (orphan-requirement and untraced-brief are advisory NOTICEs, dangling-satisfies is a PROBLEM; registers-v1 §6.5)", "requirements", countRequirements(len(entries)))
	return r
}

func danglingSatisfies(v *View) (r report) {
	entries, err := v.requirements()
	if err != nil {
		return r
	}
	for c := range v.cards(v.streams) {
		if c.Num == "" {
			continue
		}
		for _, ref := range c.File.Satisfies {
			ref = strings.TrimSpace(ref)
			known := slices.ContainsFunc(entries, func(e Requirement) bool { return strings.TrimSpace(e.ID) == ref })
			if requirementID.MatchString(ref) && !known {
				r.prob("%s: satisfies names %s, which no requirement in docs/streams/requirements/ defines — dangling-satisfies (the register is append-only, so an in-repo id no entry defines is a typo or a deleted entry, registers-v1 §6.5)", c.id(), ref)
			}
		}
	}
	return r.sorted()
}

func orphanRequirements(v *View) (r report) {
	entries, err := v.requirements()
	if err != nil || len(entries) == 0 {
		return r
	}
	cited := map[string]bool{}
	for c := range v.cards(v.streams) {
		if c.Num == "" {
			continue
		}
		for _, ref := range c.File.Satisfies {
			cited[strings.TrimSpace(ref)] = true
		}
	}
	rank := func(e Requirement) int { return slices.Index(impacts, strings.TrimSpace(e.Impact)) }
	worst := slices.Clone(entries)
	slices.SortStableFunc(worst, func(a, b Requirement) int { return cmp.Compare(rank(b), rank(a)) })
	for _, e := range worst {
		if strings.TrimSpace(e.Status) != "accepted" || cited[e.ID] && requirementID.MatchString(e.ID) {
			continue
		}
		age := "unknown age"
		if t, ok := isoDate(strings.TrimSpace(e.Date)); ok {
			age = renderAge(v.now.Sub(t))
		}
		r.note("orphan-requirement: %s (impact %s, age %s) is accepted but no brief's satisfies: names it — an accepted ask with no work against it (registers-v1 §6.5, advisory)", e.ID, strings.TrimSpace(e.Impact), age)
	}
	return r
}

func untracedBriefs(v *View) (r report) {
	for c := range v.cards(v.streams) {
		if c.Traced && c.Row != nil && in(strings.TrimSpace(c.Row.Status), "in-progress", "implemented", "verified", "done") &&
			len(filled(c.File.Satisfies)) == 0 {
			r.note("untraced-brief: %s is in-progress or later in a traced stream but names no satisfies: — it cites no requirement it was written against (registers-v1 §6.5, advisory)", c.id())
		}
	}
	return r.sorted()
}

// lifecycleHeader is the Status and Routes-to preamble of a spec-like document.
type lifecycleHeader struct {
	Rel, State, Raw, RoutesTo string
	hasStatus                 bool
}

func (h *lifecycleHeader) approved() bool { return h.State == "approved" || h.State == "routed" }

func (v *View) lifecycleHeader(path string) (*lifecycleHeader, error) {
	h := &lifecycleHeader{Rel: v.rel(path)}
	raw, err := v.read(path)
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "## ") {
			return h, nil
		}
		if rest, ok := strings.CutPrefix(line, "**Status:**"); ok && !h.hasStatus {
			h.hasStatus = true
			if f := strings.Fields(rest); len(f) > 0 {
				h.Raw = f[0]
			}
			if in(h.Raw, "draft", "approved", "routed") {
				h.State = h.Raw
			}
		}
		if rest, ok := strings.CutPrefix(line, "**Routes-to:**"); ok && h.RoutesTo == "" {
			h.RoutesTo = strings.TrimSpace(rest)
		}
	}
	return h, sc.Err()
}

// lifecycleDocs are the documents that state a status, in order.
func (v *View) lifecycleDocs() (headers []*lifecycleHeader, r report) {
	var files []string
	docs, walk := v.docFiles()
	r.N = append(r.N, walk...)
	for _, f := range docs {
		if !strings.HasPrefix(f, v.path("docs/archive")+string(filepath.Separator)) {
			files = append(files, f)
		}
	}
	_ = filepath.WalkDir(v.path("spec"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if !os.IsNotExist(err) {
				r.note("spec walk: %s: %v — could-not-check, the §8 lifecycle scan's file set is a floor, not a total [%s]", p, err, "lifecycle-unreadable")
			}
			return nil
		}
		if !d.IsDir() && strings.HasSuffix(p, ".md") {
			files = append(files, p)
		}
		return nil
	})
	seen := map[string]bool{}
	for _, f := range files {
		if seen[f] {
			continue
		}
		seen[f] = true
		h, err := v.lifecycleHeader(f)
		if err != nil {
			r.note("%s: could-not-check §8 lifecycle header: %v [%s]", v.rel(f), err, "lifecycle-unreadable")
		} else if h.hasStatus {
			headers = append(headers, h)
		}
	}
	slices.SortFunc(headers, func(a, b *lifecycleHeader) int { return strings.Compare(a.Rel, b.Rel) })
	return headers, r
}

// sources is every path the briefs say they work from.
func (v *View) sources() (out []string) {
	for c := range v.cards(v.streams) {
		out = append(out, c.File.Sources...)
	}
	return out
}

func cites(sources []string, doc string) bool {
	return slices.ContainsFunc(sources, func(s string) bool { return namesPath(s, doc) })
}

func lifecycle(v *View) report {
	headers, r := v.lifecycleDocs()
	sources := v.sources()
	for _, h := range headers {
		if h.State == "" {
			r.note("%s: **Status:** first token %q is not one of draft/approved/routed — the document is unclassified (legacy) and is ignored, not defaulted up to a real state (spec/lifecycle-v1.md §8.1) [%s]", h.Rel, h.Raw, "lifecycle-unclassified")
			continue
		}
		if h.approved() && h.RoutesTo == "" {
			r.prob("%s: **Status:** %s but no **Routes-to:** destination — an approved/routed document MUST name the stream directory the work routes into (spec/lifecycle-v1.md §8.3) [%s]", h.Rel, h.State, "lifecycle-routes-to")
		}
		if h.State == "approved" && !cites(sources, h.Rel) {
			r.note("%s: approved but no brief's sources: dereferences its path — brief-authoring is OWED (spec/lifecycle-v1.md §8.5); file the work-ready issue with `statusgen --owed-issues` [%s]", h.Rel, "lifecycle-owed")
		}
	}
	return r
}

// namesPath is whether text holds path as a whole path token.
func namesPath(text, path string) bool {
	inPath := func(i int) bool {
		if i < 0 || i >= len(text) {
			return false
		}
		b := text[i]
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.IndexByte("/.-_", b) >= 0
	}
	for from := 0; path != ""; from++ {
		i := strings.Index(text[from:], path)
		if i < 0 {
			return false
		}
		if from += i; !inPath(from-1) && !inPath(from+len(path)) {
			return true
		}
	}
	return false
}

var leadingDateRe = regexp.MustCompile(`^\s*(\d{4}-\d{2}-\d{2})`)

func outcomeAbsent(v *View) (r report) {
	for c := range v.cards(v.checked) {
		m := leadingDateRe.FindStringSubmatch(c.File.Authored)
		if c.File.Outcome == nil && m != nil && m[1] > "2026-09-23" {
			r.note("%s: brief %s names no outcome: — add `outcome: REQ-<slug>` (the requirement this brief should move) or `outcome: none` (spec/brief-v1.md §3.2) [%s]", c.File.Path, c.File.Brief, "outcome-absent")
		}
	}
	return r
}

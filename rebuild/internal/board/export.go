package board

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// Bundles of evidence for an outside reader: everything of a date range, or what stands behind one release.

type omission struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type bundle struct {
	files   map[string][]byte
	omitted []omission
}

func (b *bundle) omit(path, format string, a ...any) {
	b.omitted = append(b.omitted, omission{path, fmt.Sprintf(format, a...)})
}

func (b *bundle) sortOmitted() {
	slices.SortFunc(b.omitted, func(x, y omission) int { return strings.Compare(x.Path, y.Path) })
}

func (b *bundle) printOmitted() {
	for _, o := range b.omitted {
		fmt.Fprintf(os.Stderr, "  - %s: %s\n", o.Path, o.Reason)
	}
}

// write makes the archive, with nothing in it that differs between two runs but the time stated.
func (b *bundle) write(to string, generated time.Time) (err error) {
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	defer func() {
		if closed := cmp.Or(tw.Close(), gz.Close(), f.Close()); err == nil && closed != nil {
			err = fmt.Errorf("finalize bundle %s: %w", to, closed)
		}
	}()
	put := func(name string, content []byte) error {
		if err := tw.WriteHeader(&tar.Header{Name: name, Size: int64(len(content)), Mode: 0o644, Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		_, err := tw.Write(content)
		return err
	}
	type entry struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}
	manifest := struct {
		Generated string     `json:"generated"`
		Version   string     `json:"version"`
		Files     []entry    `json:"files"`
		Omitted   []omission `json:"omitted"`
	}{stampUTC(generated), Version, []entry{}, append([]omission{}, b.omitted...)}
	for _, name := range slices.Sorted(maps.Keys(b.files)) {
		manifest.Files = append(manifest.Files, entry{name, fmt.Sprintf("%x", sha256.Sum256(b.files[name]))})
		if err := put(name, b.files[name]); err != nil {
			return err
		}
	}
	list, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return put("manifest.json", list)
}

func bundleDay(s string) (time.Time, error) {
	t, ok := isoDate(s)
	if !ok {
		return t, fmt.Errorf("expected YYYY-MM-DD, got %q", s)
	}
	return t, nil
}

// ExportEvidence bundles the briefs, stream pages and register entries dated in a range.
func (v *View) ExportEvidence(from, to, out string, generated time.Time) int {
	b, err := v.evidenceBetween(from, to)
	if err == nil {
		err = b.write(out, cmp.Or(generated, v.now))
	}
	if err != nil {
		return failed(1, err)
	}
	fmt.Printf("exported %d files to %s (range %s to %s)\n", len(b.files), out, from, to)
	code := 0
	if len(b.omitted) > 0 {
		fmt.Fprintf(os.Stderr, "statusgen: WARNING — bundle is INCOMPLETE, %d expected artifact(s) omitted (also recorded in manifest.json \"omitted\"):\n", len(b.omitted))
		b.printOmitted()
		code = 3
	}
	if len(b.files) == 0 {
		fmt.Fprintln(os.Stderr, "statusgen: WARNING — the bundle contains no evidence files; check the date range and --root")
		code = 3
	}
	return code
}

func (v *View) evidenceBetween(from, to string) (*bundle, error) {
	first, err := bundleDay(from)
	if err != nil {
		return nil, fmt.Errorf("invalid from date %q: %w", from, err)
	}
	last, err := bundleDay(to)
	if err != nil {
		return nil, fmt.Errorf("invalid to date %q: %w", to, err)
	}
	within := func(at time.Time) bool { return !at.Before(first) && !at.After(last) }
	if err := v.load(); err != nil {
		return nil, err
	}
	b := &bundle{files: map[string][]byte{}}
	for _, s := range v.streams {
		any := false
		for _, p := range v.briefPaths(s) {
			raw, err := v.read(p)
			if err != nil {
				return nil, err
			}
			if at, err := bundleDay(authoredDay(string(raw))); err == nil && within(at) {
				b.files[filepath.ToSlash(v.rel(p))] = raw
				any = true
			}
		}
		if !any {
			continue
		}
		page := filepath.Join(s.Dir, "README.md")
		raw, err := v.read(page)
		if errors.Is(err, fs.ErrNotExist) {
			b.omit(filepath.ToSlash(v.rel(page)), "%s", "stream README not present; lifecycle and Verified/Reviewed cells unavailable for this stream")
		} else if err != nil {
			return nil, err
		} else {
			b.files[filepath.ToSlash(v.rel(page))] = raw
		}
	}
	for _, register := range []string{"intake", "findings"} {
		if err := v.bundleRegister(b, register, within); err != nil {
			return nil, err
		}
	}
	b.sortOmitted()
	return b, nil
}

// authoredDay is the first word of a brief's authored: field.
func authoredDay(raw string) string {
	content := normalizeLF([]byte(raw))
	var front struct {
		Authored string `yaml:"authored"`
	}
	if !hasFrontmatter(content) {
		return ""
	}
	text, _, err := briefdoc.Split(content)
	if err != nil || yaml.Unmarshal([]byte(text), &front) != nil || front.Authored == "" {
		return ""
	}
	return strings.Fields(front.Authored)[0]
}

func (v *View) bundleRegister(b *bundle, register string, within func(time.Time) bool) error {
	dir := "docs/streams/" + register
	entries, err := os.ReadDir(v.path(dir))
	if _, gone := os.Stat(v.path(dir)); errors.Is(gone, fs.ErrNotExist) {
		b.omit(dir, "no %s register directory in this repo; no %s entries bundled", register, register)
		return nil
	} else if err != nil && register == "findings" {
		return fmt.Errorf("read %s register dir %s: %w", register, v.path(dir), err)
	}
	var files []string
	if register == "intake" {
		for _, f := range v.entryFiles(register) {
			files = append(files, f.rel)
		}
	} else {
		for _, f := range entries {
			if !f.IsDir() && strings.HasSuffix(f.Name(), ".md") {
				files = append(files, dir+"/"+f.Name())
			}
		}
	}
	for _, rel := range files {
		raw, err := v.read(v.path(rel))
		if err != nil {
			return fmt.Errorf("read %s entry %s: %w", register, v.path(rel), err)
		}
		date := ""
		if register == "intake" {
			e, bad := readIntake(raw)
			date, err = e.Date, bad
		} else {
			e, bad := readFinding(raw)
			date, err = e.Date, bad
		}
		if err != nil {
			b.omit(rel, "unparseable %s entry: %v", register, err)
			continue
		}
		at, err := bundleDay(date)
		if err != nil {
			b.omit(rel, "unparseable date in %s entry: %v", register, err)
		} else if within(at) {
			b.files[rel] = raw
		}
	}
	return nil
}

// release is what the record of a release says is in it.
type release struct {
	Release      string   `yaml:"release"`
	Requirements []string `yaml:"requirements"`
	Briefs       []string `yaml:"briefs"`
}

const releaseNotes = "docs/release-notes"

var (
	packTagRe      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	reviewedCellRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\s+(.+?)(?:\s+\(approved PR #(\d+)(?:\s+@\s+([0-9a-fA-F]{7,40}))?\))?$`)
)

func (v *View) release(tag string) (rec release, err error) {
	at := v.path(releaseNotes + "/" + tag + ".md")
	raw, err := v.read(at)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			err = fmt.Errorf("release record %s: %w", at, err)
		}
		return rec, err
	}
	rec.Release = tag
	content := normalizeLF(raw)
	if !hasFrontmatter(content) {
		return rec, nil
	}
	front, _, err := briefdoc.Split(content)
	if err != nil {
		return rec, fmt.Errorf("release record %s: unparseable frontmatter: %w", at, err)
	}
	if err := yaml.Unmarshal([]byte(front), &rec); err != nil {
		return rec, fmt.Errorf("release record %s: %w", at, err)
	}
	if strings.TrimSpace(rec.Release) == "" {
		rec.Release = tag
	}
	return rec, nil
}

type packedBrief struct {
	backingBrief
	Verified     string `json:"verified,omitempty"`
	PR           int    `json:"pr,omitempty"`
	ReviewedBy   string `json:"reviewed-by,omitempty"`
	ReviewedDate string `json:"reviewed-date,omitempty"`
	MergedSHA    string `json:"merged-sha,omitempty"`
}

type packedRequirement struct {
	ID         string        `json:"id"`
	Title      string        `json:"title"`
	Impact     string        `json:"impact"`
	Status     string        `json:"status"`
	Date       string        `json:"date"`
	Acceptance []string      `json:"acceptance"`
	Briefs     []packedBrief `json:"briefs"`
	State      string        `json:"state"`
	Reason     string        `json:"could-not-check-reason,omitempty"`
}

type packCoverage struct {
	Links    int    `json:"resolved-backing-links"`
	Rollup   int    `json:"rollup-backing-links"`
	InScope  int    `json:"requirements-in-scope"`
	Note     string `json:"note"`
	disputes string
}

// ExportAuditPack bundles the requirements a release names, with the briefs, reviews and merges behind each.
func (v *View) ExportAuditPack(tag, out string, generated time.Time) int {
	if !packTagRe.MatchString(tag) {
		return failed(2, fmt.Errorf("--release %q is not a valid release tag (want [A-Za-z0-9][A-Za-z0-9._-]*)", tag))
	}
	rec, err := v.release(tag)
	if errors.Is(err, fs.ErrNotExist) {
		return failed(1, fmt.Errorf("--export-audit-pack: release %q not found (no %s/%s.md)", tag, releaseNotes, tag))
	}
	if err != nil {
		return failed(1, err)
	}
	b, cover, err := v.auditPack(rec)
	if err != nil {
		return failed(1, fmt.Errorf("--export-audit-pack: REFUSING to write pack — %w", err))
	}
	if err := b.write(out, cmp.Or(generated, v.now)); err != nil {
		return failed(1, err)
	}
	fmt.Printf("exported audit pack for release %s to %s (%d requirement(s) in scope, %d resolved backing link(s))\n", tag, out, cover.InScope, cover.Links)
	if len(b.omitted) > 0 {
		fmt.Fprintf(os.Stderr, "statusgen: NOTE — %d item(s) recorded as could-not-check / omitted (see manifest.json \"omitted\" and %s):\n", len(b.omitted), "audit-pack-report.json")
		b.printOmitted()
	}
	return 0
}

func (v *View) auditPack(rec release) (*bundle, packCoverage, error) {
	b := &bundle{files: map[string][]byte{}}
	if _, err := v.rollup(""); err != nil {
		return nil, packCoverage{}, err
	}
	entries, _ := v.requirements()
	reqs := v.packed(rec, entries, b)
	b.sortOmitted()
	add := func(abs, what string) {
		rel := filepath.ToSlash(v.rel(abs))
		if _, done := b.files[rel]; done {
			return
		}
		raw, err := v.read(abs)
		if err != nil {
			b.omit(rel, "%s%v", what, err)
			return
		}
		b.files[rel] = raw
	}
	add(v.path(releaseNotes+"/"+rec.Release+".md"), "release record: ")
	pages := map[string]string{}
	briefs := map[string]string{}
	for _, s := range v.streams {
		pages[s.Name] = filepath.Join(s.Dir, "README.md")
		for _, p := range v.briefPaths(s) {
			if num, ok := briefNum(p); ok {
				briefs[s.Name+"/"+num] = p
			}
		}
	}
	for _, q := range reqs {
		if i := slices.IndexFunc(entries, func(e Requirement) bool { return e.ID == q.ID && e.File != "" }); i >= 0 {
			add(v.path(requirementsDir+"/"+entries[i].File), "requirement entry: ")
		}
		for _, p := range q.Briefs {
			if !p.Resolved {
				continue
			}
			if briefs[p.Brief] == "" {
				b.omit("brief:"+p.Brief, "%s", "named in the corpus but its file could not be located on disk")
				continue
			}
			add(briefs[p.Brief], "backing brief: ")
			stream, _, _ := strings.Cut(p.Brief, "/")
			if page := pages[stream]; page != "" {
				add(page, "stream README: ")
			}
		}
	}
	cover := v.unread().covered(reqs)
	if cover.disputes != "" {
		return nil, cover, fmt.Errorf("completeness disagreement: this pack's collector found %d resolved backing link(s) across %d requirement(s) in scope, the sdlc/02 rollup independently found %d — %s", cover.Links, len(reqs), cover.Rollup, cover.disputes)
	}
	report, err := json.MarshalIndent(struct {
		Release      string              `json:"release"`
		Note         string              `json:"note"`
		Requirements []packedRequirement `json:"requirements"`
		Coverage     packCoverage        `json:"coverage"`
	}{rec.Release, authoredNote + "; scope is exactly what the release record's `requirements:`/`briefs:` frontmatter names — a release note " +
		"with no such frontmatter is a real release with an EMPTY declared scope, not an error", reqs, cover}, "", "  ")
	if err != nil {
		return nil, cover, err
	}
	b.files["audit-pack-report.json"] = report
	b.sortOmitted()
	return b, cover, nil
}

// packed is what the register and the board say of each requirement a release names.
func (v *View) packed(rec release, entries []Requirement, b *bundle) (out []packedRequirement) {
	known, citing := v.citations()
	for i, id := range filled(rec.Requirements) {
		if slices.Contains(filled(rec.Requirements)[:i], id) {
			continue
		}
		var q packedRequirement
		at := -1
		for n, e := range entries { // of two entries with one id the last counts
			if e.ID == id {
				at = n
			}
		}
		if at < 0 {
			q = packedRequirement{ID: id, State: couldNotCheck,
				Reason: fmt.Sprintf("release %s names requirement %s, which docs/streams/requirements/ does not define", rec.Release, id)}
		} else {
			r := entries[at].rolled(known, citing)
			q = packedRequirement{ID: r.ID, Title: r.Title, Impact: r.Impact, Status: r.Status, Date: r.Date,
				Acceptance: filled(entries[at].Acceptance), State: r.State}
			for _, ref := range filled(entries[at].SatisfiedBy) {
				if _, ok := known[ref]; !ok && q.Reason == "" {
					q.Reason = fmt.Sprintf("satisfied-by names %s, which does not resolve to a brief board row", ref)
				}
			}
			for _, brief := range r.Briefs {
				q.Briefs = append(q.Briefs, v.reviewed(brief))
			}
		}
		if q.State == couldNotCheck {
			b.omit("requirement:"+q.ID, "could-not-check: %s", q.Reason)
		}
		out = append(out, q)
	}
	slices.SortStableFunc(out, func(x, y packedRequirement) int { return strings.Compare(x.ID, y.ID) })
	return out
}

func (v *View) reviewed(brief backingBrief) packedBrief {
	p := packedBrief{backingBrief: brief}
	name, num, _ := strings.Cut(brief.Brief, "/")
	for _, s := range v.streams {
		row := s.row(num)
		if s.Name != name || row == nil {
			continue
		}
		p.Verified = strings.TrimSpace(row.Verified)
		if m := reviewedCellRe.FindStringSubmatch(strings.TrimSpace(row.Reviewed)); m != nil {
			p.ReviewedDate, p.ReviewedBy, p.MergedSHA = m[1], strings.TrimSpace(m[2]), m[4]
			p.PR, _ = strconv.Atoi(m[3])
		}
	}
	return p
}

// covered counts the pack's links against the rollup's own reading of the register.
func (v *View) covered(reqs []packedRequirement) packCoverage {
	c := packCoverage{InScope: len(reqs)}
	rolled, err := v.rollup("")
	if err != nil {
		failed(1, err)
		c.disputes = "the sdlc/02 rollup itself could not be read — refusing rather than comparing against nothing"
		return c
	}
	var disputes []string
	for _, q := range reqs {
		mine := 0
		for _, b := range q.Briefs {
			if b.Resolved {
				mine++
			}
		}
		c.Links += mine
		for _, r := range slices.Backward(rolled.Requirements) {
			if r.ID != q.ID {
				continue
			}
			theirs := len(slices.DeleteFunc(slices.Clone(r.Briefs), func(b backingBrief) bool { return !b.Resolved }))
			c.Rollup += theirs
			if theirs != mine {
				disputes = append(disputes, fmt.Sprintf("%s: this pack's collector found %d resolved backing brief(s), the rollup independently found %d", q.ID, mine, theirs))
			}
			break
		}
	}
	c.disputes = strings.Join(disputes, "; ")
	c.Note = fmt.Sprintf("collector: %d resolved backing link(s); rollup (sdlc/02, independent): %d resolved backing link(s) — agree", c.Links, c.Rollup)
	return c
}

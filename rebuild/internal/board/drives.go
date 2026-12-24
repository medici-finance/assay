package board

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// A drive is a dated steer from an operator: a manifest that lifts some briefs in Next-up. One that cannot be read
// or is out of date lifts nothing and never stops the board.

const (
	driveDir        = "docs/roadmap/drives"
	maxDrives       = 2
	driveHorizon    = 14
	coverageLimit   = 0.40
	driveSlots      = 15
	driveNotApplied = "DRIVE NOT APPLIED (WARN): "
	driveNeutral    = " — zero boost, board still generated (fail-neutral)"
)

var (
	driveWeights  = map[string]int{"focus": 800, "push": 1500, "surge": 2500}
	driveBriefRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[0-9]+[a-z]?$`)
	fullIssueRe   = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+#[0-9]+$`)
	stampedCritRe = regexp.MustCompile(`critical-security\(([0-9A-Za-z_.:-]+)\)`)
)

type driveItem struct {
	Stream   string `yaml:"stream"`
	Brief    string `yaml:"brief"`
	Issue    string `yaml:"issue"`
	Owner    string `yaml:"owner"`
	Unblocks string `yaml:"unblocks"`
	Needs    string `yaml:"needs"`
	Since    string `yaml:"since"`
	Cap      int    `yaml:"drive-stream-cap"`
	kind     string
}

type drive struct {
	Schema     string      `yaml:"schema"`
	DeclaredBy string      `yaml:"declared-by"`
	Starts     string      `yaml:"starts"`
	Expires    string      `yaml:"expires"`
	Intensity  string      `yaml:"intensity"`
	Why        string      `yaml:"why"`
	State      string      `yaml:"state"`
	Items      []driveItem `yaml:"items"`
	slug       string
}

func (d *drive) covers(stream, id string) bool {
	return slices.ContainsFunc(d.Items, func(it driveItem) bool {
		return it.kind == "stream" && it.Stream == stream || it.kind == "brief" && it.Brief == id
	})
}

type driveSet struct {
	active   []*drive
	warnings []string
	reason   string // why the manifests were not applied, or ""
}

func (v *View) drives() driveSet {
	return once(v, "drives", func() (ds driveSet) {
		dir := v.path(driveDir)
		entries, err := v.readDir(dir)
		if os.IsNotExist(err) {
			return ds
		}
		if err != nil {
			ds.reason = fmt.Sprintf("docs/roadmap/drives unreadable: %v", err)
			ds.warnings = []string{fmt.Sprintf("DRIVE NOT APPLIED (WARN): docs/roadmap/drives could not be read (%v) — zero boost, board still generated (fail-neutral)", err)}
			return ds
		}
		ds.warnings = strayManifests(dir)
		var rejected []string
		for _, e := range entries {
			slug, ok := strings.CutSuffix(e.Name(), ".yaml")
			if e.IsDir() || !ok {
				continue
			}
			d, why := v.readDrive(filepath.Join(dir, e.Name()))
			if why != "" {
				ds.warnings = append(ds.warnings, fmt.Sprintf(driveNotApplied+"drive %q — %s"+driveNeutral, slug, why))
				rejected = append(rejected, slug)
			} else if d != nil {
				d.slug = slug
				ds.active = append(ds.active, d)
			}
		}
		slices.SortFunc(ds.active, func(a, b *drive) int { return strings.Compare(a.slug, b.slug) })
		switch {
		case len(ds.active) > maxDrives:
			var slugs []string
			for _, d := range ds.active {
				slugs = append(slugs, d.slug)
			}
			ds.active = nil
			ds.reason = fmt.Sprintf("%d drives active (%s) exceed the ≤%d-concurrent cap", len(slugs), strings.Join(slugs, ", "), maxDrives)
			ds.warnings = append(ds.warnings, driveNotApplied+ds.reason+driveNeutral)
		case len(ds.active) > 0 || len(ds.warnings) == 0:
		case len(rejected) > 0:
			ds.reason = "drive manifest(s) rejected: " + strings.Join(rejected, ", ")
		default:
			ds.reason = "a drive manifest was rejected"
		}
		return ds
	})
}

// strayManifests are the files that look meant as manifests and are never read.
func strayManifests(dir string) (warns []string) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		switch {
		case strings.Contains(rel, string(os.PathSeparator)):
			warns = append(warns, fmt.Sprintf("DRIVE NOT APPLIED (WARN): manifest %q sits in a subdirectory under docs/roadmap/drives — only top-level *.yaml manifests are read; move it up — zero boost, board still generated (fail-neutral)", rel))
		case !strings.HasSuffix(rel, ".md") && !strings.HasSuffix(rel, ".yaml"):
			warns = append(warns, fmt.Sprintf("DRIVE NOT APPLIED (WARN): file %q under docs/roadmap/drives is not a *.yaml manifest (a .yml typo is the likeliest cause) — it is ignored; rename to *.yaml — zero boost, board still generated (fail-neutral)", rel))
		}
		return nil
	})
	slices.Sort(warns)
	return warns
}

// readDrive returns the drive when it applies today; why says what is wrong with it. Neither means it is held on purpose.
func (v *View) readDrive(path string) (d *drive, why string) {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		root, err := filepath.EvalSymlinks(v.root)
		if err != nil {
			root = v.root
		}
		if rel, err := filepath.Rel(root, target); err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
			return nil, "resolves outside the repository (symlink escape) — a drive manifest must live under the repo root"
		}
	}
	raw, err := v.read(path)
	if err != nil {
		return nil, fmt.Sprintf("unreadable (%v)", err)
	}
	d = &drive{}
	if err := yaml.Unmarshal(raw, d); err != nil {
		return nil, fmt.Sprintf("malformed YAML (%v)", err)
	}
	switch strings.TrimSpace(d.State) {
	case "":
		return nil, "no `state:` key — a drive with no declared state is a typo, not a decision; set `state: active` to apply, or a label like `scheduled`/`retired` to intentionally hold it"
	case "active":
	default:
		return nil, ""
	}
	for _, need := range [][2]string{{"declared-by", d.DeclaredBy}, {"starts", d.Starts}, {"expires", d.Expires}, {"intensity", d.Intensity}} {
		if strings.TrimSpace(need[1]) == "" {
			return nil, fmt.Sprintf("required field %q is missing", need[0])
		}
	}
	if driveWeights[d.Intensity] == 0 {
		return nil, fmt.Sprintf("intensity %q is not one of focus|push|surge", d.Intensity)
	}
	starts, ok := isoDate(strings.TrimSpace(d.Starts))
	if !ok {
		return nil, fmt.Sprintf("starts %q is not a YYYY-MM-DD date", d.Starts)
	}
	ends, ok := isoDate(strings.TrimSpace(d.Expires))
	if !ok {
		return nil, fmt.Sprintf("expires %q is not a YYYY-MM-DD date", d.Expires)
	}
	today := v.now.UTC().Truncate(24 * time.Hour)
	switch {
	case ends.Before(starts):
		return nil, fmt.Sprintf("expires %s precedes starts %s", d.Expires, d.Starts)
	case ends.After(starts.AddDate(0, 0, driveHorizon)):
		return nil, fmt.Sprintf("window %s→%s exceeds the %d-day horizon", d.Starts, d.Expires, driveHorizon)
	case today.After(ends):
		return nil, fmt.Sprintf("expired (window %s→%s, today %s)", d.Starts, d.Expires, today.Format(time.DateOnly))
	case today.Before(starts):
		return nil, ""
	}
	for i := range d.Items {
		if why := v.driveItem(&d.Items[i]); why != "" {
			return nil, fmt.Sprintf("item %d: %s", i+1, why)
		}
	}
	return d, ""
}

func (v *View) driveItem(it *driveItem) (why string) {
	for _, s := range []*string{&it.Stream, &it.Brief, &it.Issue, &it.Owner, &it.Unblocks} {
		*s = strings.TrimSpace(*s)
	}
	switch {
	case it.Stream != "":
		it.kind = "stream"
		if it.Cap < 0 {
			return fmt.Sprintf("stream item `drive-stream-cap:` %d is negative — it must be a positive per-stream cap", it.Cap)
		}
		if byName(v.streams, it.Stream) == nil {
			return fmt.Sprintf("stream %q resolves to no known stream (a mistyped stream name is unresolvable) — check docs/streams/", it.Stream)
		}
	case it.Brief != "":
		it.kind = "brief"
		if !driveBriefRe.MatchString(it.Brief) {
			return fmt.Sprintf("brief ref %q is not <stream>/<NN>", it.Brief)
		}
		stream, num, _ := strings.Cut(it.Brief, "/")
		if s := byName(v.streams, stream); s == nil || s.row(num) == nil {
			return fmt.Sprintf("brief %q resolves to no known brief (a nonexistent or un-zero-padded ref — e.g. `education/7` vs `education/07` — is unresolvable)", it.Brief)
		}
	case it.Issue != "":
		it.kind = "issue"
		if !fullIssueRe.MatchString(it.Issue) {
			return fmt.Sprintf("issue ref %q must be a FULL owner/repo#N reference (a bare #N is rejected — cross-repo full-ref enforcement)", it.Issue)
		}
	case it.Owner == "operator":
		it.kind = "operator-act"
		if it.Unblocks == "" {
			return "operator-act row (owner: operator) must name what it unblocks (unblocks:)"
		}
		if since := strings.TrimSpace(it.Since); since != "" && !validDate(since) {
			return fmt.Sprintf("operator-act `since:` %q is not a YYYY-MM-DD date", it.Since)
		}
	case strings.TrimSpace(it.Needs) != "":
		it.kind = "plan-gap"
		if strings.TrimSpace(it.Needs) != "brief" {
			return fmt.Sprintf("plan-gap row needs: %q — only 'brief' is supported", it.Needs)
		}
	default:
		return "row matches no item kind (expected one of: stream, brief, issue, owner: operator + unblocks, needs: brief)"
	}
	return ""
}

// boost is what the strongest drive covering a brief adds, scaled down once that drive covers too much of the board.
func (ds driveSet) boost(stream, id string, share map[string]float64) (weight int, slug string) {
	for _, d := range ds.active {
		w := driveWeights[d.Intensity]
		if s := share[d.slug]; s > coverageLimit {
			w = int(float64(w) * coverageLimit / s)
		}
		if w > weight && d.covers(stream, id) {
			weight, slug = w, d.slug
		}
	}
	return weight, slug
}

// streamCap is the tightest cap a drive sets on a stream.
func (ds driveSet) streamCap(stream string, limit int) int {
	for _, d := range ds.active {
		for _, it := range d.Items {
			if it.kind == "stream" && it.Stream == stream && it.Cap > 0 {
				limit = min(limit, it.Cap)
			}
		}
	}
	return limit
}

// share is the fraction of the picks each drive covers, with a notice for one that covers too much.
func (ds driveSet) share(picks []pick) (share map[string]float64, notices []string) {
	share = map[string]float64{}
	if len(picks) == 0 {
		return share, nil
	}
	for _, d := range ds.active {
		n := 0
		for _, p := range picks {
			if d.covers(p.s.Name, p.id()) {
				n++
			}
		}
		share[d.slug] = float64(n) / float64(len(picks))
		if share[d.slug] > coverageLimit {
			notices = append(notices, fmt.Sprintf("drive %q covers %.0f%% of the eligible board (> %.0f%%) — its boost is self-taxed (concave scale-down) so tagging the whole board buys progressively less (anti-Goodhart, methodology-metrics/45)", d.slug, share[d.slug]*100, coverageLimit*100.0))
		}
	}
	return share, notices
}

func criticalStamp(b *Brief) string {
	for _, cell := range []string{b.Reviewed, b.Verified} {
		if m := stampedCritRe.FindStringSubmatch(cell); m != nil {
			return m[1]
		}
	}
	return ""
}

// stampAuthorities are who may call a brief critical; set is false when nobody is configured.
func (v *View) stampAuthorities() (who []string, set bool) {
	if !v.cfg.StampAuthoritiesSet || len(v.cfg.Problems) > 0 {
		return nil, false
	}
	return v.cfg.StampAuthorities, true
}

func (v *View) criticalStamps() (r report) {
	who, set := v.stampAuthorities()
	for _, s := range v.streams {
		for i := range s.Briefs {
			by, id := criticalStamp(&s.Briefs[i]), s.Name+"/"+s.Briefs[i].Num
			switch {
			case by == "" || in(by, who...):
			case !set:
				r.note("%s carries critical-security(%s) but no critical-stamp authority set is configured (ASSAY_CRITICAL_STAMP_AUTHORITIES unset) — could-not-check: the stamp grants nothing until a ratified authority set is configured", id, by)
			default:
				r.note("%s carries critical-security(%s) but %q is not in the configured critical-stamp authority set — the stamp grants nothing", id, by, by)
			}
		}
	}
	return r.sorted()
}

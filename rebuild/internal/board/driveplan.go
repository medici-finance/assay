package board

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// drivePlans checks each plan file under the drives: a manifest beside it, no symlinks, and the section it holds up to date.
func drivePlans(v *View) (r report) {
	dir := v.path(driveDir)
	files, err := v.readDir(dir)
	if err != nil && !os.IsNotExist(err) {
		r.note("drive-region-drift: docs/roadmap/drives could not be read (%v) — could-not-check", err)
	}
	for _, f := range files {
		name := f.Name()
		slug, ok := strings.CutSuffix(name, ".md")
		if f.IsDir() || !ok {
			continue
		}
		plan, manifest := filepath.Join(dir, name), filepath.Join(dir, slug+".yaml")
		if why := v.planEscapes(plan, name); why != "" {
			r.prob("%s", why)
			continue
		}
		info, err := os.Lstat(manifest)
		if err != nil {
			r.prob("drive-without-manifest: drive-plan file docs/roadmap/drives/%s has no %s.yaml manifest beside it — a drive the dispatcher cannot load is not a drive; add the manifest or remove the plan file", name, slug)
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			r.prob("drive-manifest-symlink: docs/roadmap/drives/%s.yaml is a symlink — a drive manifest must be a regular in-tree file; --lint refuses to follow it (symlink escape)", slug)
			continue
		}
		content, err := v.read(plan)
		if err != nil {
			r.note("drive-region-drift: docs/roadmap/drives/%s unreadable (%v) — could-not-check", name, err)
			continue
		}
		region, ok := driveRegion(string(content), slug)
		if !ok {
			r.note("drive-region-drift: docs/roadmap/drives/%s carries no drive-snapshot:begin region — could-not-check (splice one with `statusgen --drive-snapshot %s`)", name, slug)
			continue
		}
		fresh, assumed := v.expectedRegion(slug, region)
		switch {
		case fresh == "":
			r.note("drive-region-drift: docs/roadmap/drives/%s has a region but %s renders no active drive (expired/held/unresolvable) — could-not-check", name, slug)
		case !sameRegion(region, fresh):
			r.prob("%s", regionDrift(slug))
		case assumed != "":
			r.note("drive-region-drift: docs/roadmap/drives/%s matches a fresh render only if %s by an open branch; this run did not read the claim set, so that was assumed, not checked — could-not-check (the claim-filtering notice says why; --forge reads it)", name, assumed)
		}
	}
	return r
}

func regionDrift(slug string) string {
	return fmt.Sprintf("drive-region-drift: docs/roadmap/drives/%[1]s.md — the drive-snapshot region differs from a fresh `statusgen --drive-snapshot %[1]s` render. Never hand-edit inside the fences; re-splice the region", slug)
}

// planEscapes says how a plan file is not a plain file inside the repository.
func (v *View) planEscapes(path, name string) string {
	linked := func(p string) bool {
		info, err := os.Lstat(p)
		return err == nil && info.Mode()&os.ModeSymlink != 0
	}
	if _, err := os.Lstat(path); err != nil {
		return ""
	}
	if linked(path) {
		return fmt.Sprintf("drive-plan-symlink: docs/roadmap/drives/%s is a symlink — a drive-plan file must be a regular in-tree file; --lint refuses to follow it (symlink escape)", name)
	}
	above := ""
	for _, part := range strings.Split(driveDir, "/") {
		if above = filepath.Join(above, part); linked(filepath.Join(v.root, above)) {
			return fmt.Sprintf("drive-plan-symlink: docs/roadmap/drives/%s has a symlinked ancestor directory (%s) — a drive-plan file must live under real in-tree directories; --lint refuses to follow it (symlink escape)", name, above)
		}
	}
	if target, err := filepath.EvalSymlinks(path); err == nil && v.outside(target) {
		return fmt.Sprintf("drive-plan-symlink: docs/roadmap/drives/%s resolves outside the repository (symlink escape) — a drive-plan file must live under the repo root", name)
	}
	return ""
}

// outside is whether a resolved path has left the repository.
func (v *View) outside(target string) bool {
	root, err := filepath.EvalSymlinks(v.root)
	if err != nil {
		root = v.root
	}
	rel, err := filepath.Rel(root, target)
	return err != nil || rel == ".." || strings.HasPrefix(rel, "../")
}

// expectedRegion is the section a plan file should hold. When the claims were not read, those its own in-flight list implies are
// taken as given, and assumed names them.
func (v *View) expectedRegion(slug, region string) (fresh, assumed string) {
	c := v.claims()
	for _, w := range v.drives().warnings {
		fmt.Fprintln(os.Stderr, "NOTICE:", w)
	}
	held := map[string]bool{}
	for id := range c.held {
		held[id] = true
	}
	if c.known || v.Mode == modeReconcile {
		return v.driveSection(slug, held), ""
	}
	_, list, _ := strings.Cut(region, "\n**In-flight:**\n")
	var listed, ids, claimed, unclaimed []string
	for line := range strings.SplitSeq(strings.TrimLeft(list, "\n"), "\n") {
		ref, ok := strings.CutPrefix(line, "- ")
		if !ok {
			break
		}
		listed = append(listed, strings.TrimSpace(ref))
	}
	flying := func() []string {
		for _, st := range v.driveStatuses(held) {
			if st.slug == slug {
				ids = st.briefs
				return st.refs[itemFlying]
			}
		}
		return nil
	}
	before := flying()
	all := append(slices.Clone(listed), ids...)
	for _, id := range all {
		held[id] = true
	}
	after := flying()
	for _, id := range all {
		if !in(id, after...) || in(id, before...) {
			delete(held, id)
		} else if in(id, listed...) {
			addOnce(&claimed, id)
		} else {
			addOnce(&unclaimed, id)
			delete(held, id)
		}
	}
	var parts []string
	for _, l := range []struct {
		ids  []string
		what string
	}{{claimed, "claimed"}, {unclaimed, "not claimed"}} {
		if len(l.ids) > 0 {
			parts = append(parts, fmt.Sprintf("%s %s %s", strings.Join(l.ids, ", "), map[bool]string{true: "is", false: "are"}[len(l.ids) == 1], l.what))
		}
	}
	return v.driveSection(slug, held), strings.Join(parts, " and ")
}

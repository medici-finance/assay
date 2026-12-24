package preflight

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// sibling is a checkout beside this one that a queued brief needs.
type sibling struct{ brief, rel string }

var (
	siblingPath = regexp.MustCompile(`\.\./([A-Za-z0-9][A-Za-z0-9._-]*)`)
	awaiting    = regexp.MustCompile(`(?i)\|\s*(implemented|verified)\s*\|`)
)

// queuedSiblings reads what the briefs awaiting verification or landing declare.
func queuedSiblings(root string) ([]sibling, error) {
	streams := filepath.Join(root, "docs", "streams")
	entries, err := os.ReadDir(streams)
	if err != nil {
		return nil, fmt.Errorf("cannot read the brief queue at %s: %w", streams, err)
	}
	var out []sibling
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(streams, e.Name())
		readme, _ := os.ReadFile(filepath.Join(dir, "README.md"))
		for line := range strings.SplitSeq(string(readme), "\n") {
			num, _, _ := strings.Cut(strings.Trim(strings.TrimSpace(line), "|"), "|")
			if num = strings.TrimSpace(num); num == "" || !awaiting.MatchString(line) {
				continue
			}
			briefs, _ := filepath.Glob(filepath.Join(dir, "brief-"+num+"-*.md"))
			for _, b := range briefs {
				raw, err := os.ReadFile(b)
				if err != nil {
					continue
				}
				if rel, err := filepath.Rel(root, b); err == nil {
					b = rel
				}
				for _, rel := range declaredSiblings(string(raw)) {
					out = append(out, sibling{b, rel})
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b sibling) int { return cmp.Or(cmp.Compare(a.brief, b.brief), cmp.Compare(a.rel, b.rel)) })
	return slices.Compact(out), nil
}

// declaredSiblings reads the out-of-repo files a brief lists after the heading or in the bullets under it.
func declaredSiblings(brief string) (out []string) {
	lines := strings.Split(brief, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(strings.ToLower(line)), "out-of-repo files:") {
			continue
		}
		end := i + 1
		for end < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[end]), "- ") {
			end++
		}
		for _, m := range siblingPath.FindAllString(strings.Join(lines[i:end], "\n"), -1) {
			out = append(out, m)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// siblingDir is where a ../<repo> is checked out: at its configured root when it has one.
func siblingDir(root, rel string, roots []kit.Root) string {
	name, _, _ := strings.Cut(strings.TrimPrefix(rel, "../"), "/")
	for _, r := range roots {
		if r.Repo[strings.LastIndex(r.Repo, "/")+1:] == name {
			if abs, err := filepath.Abs(r.Path); err == nil {
				return abs
			}
			return r.Path
		}
	}
	if filepath.IsAbs(rel) {
		return rel
	}
	return filepath.Join(root, rel)
}

func isDir(path string) (bool, error) {
	fi, err := os.Stat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil && fi.IsDir(), err
}

func (e *envelope) siblings(claimed string) Check {
	c := Check{Name: Siblings, State: Unknown, Refs: "#679 #661"}
	wanted, err := queuedSiblings(e.root)
	if err != nil {
		c.Detail = kit.OneLine(err.Error())
		c.Remediation = "run preflight from a repo root that has docs/streams/ (or pass --root), so the queue can be read"
		return c
	}
	if len(wanted) == 0 {
		c.State, c.Detail = Clean, "no queued brief declares an out-of-repo checkout"
		return c
	}
	roots, _ := kit.Roots()
	claimedBrief := strings.TrimSpace(claimed)
	var missing, others []string
	for _, s := range wanted {
		dir := siblingDir(e.root, s.rel, roots)
		found, err := isDir(dir)
		entry := s.rel + " (declared by " + s.brief + ")"
		switch {
		case err != nil:
			c.Detail = "cannot stat " + dir + " (declared by " + s.brief + "): " + kit.OneLine(err.Error())
			c.Remediation = "make " + dir + " readable, or correct the out-of-repo declaration in " + s.brief
			return c
		case found:
		case claimedBrief != "" && strings.Contains(s.brief, claimedBrief):
			missing = append(missing, entry)
		default:
			others = append(others, entry)
		}
	}
	slices.Sort(missing)
	slices.Sort(others)
	if len(missing) > 0 {
		c.State, c.Detail = Failed, "sibling checkout(s) the CLAIMED brief declares are absent: "+strings.Join(missing, "; ")
		c.Remediation = "clone or `git worktree add` the missing checkout(s) — resolve their location via " + kit.EnvRoots +
			" if your layout is not ../<repo> — before claiming that brief; a row that cannot run must not be claimed"
		return c
	}
	c.State, c.Detail = Clean, fmt.Sprintf("%d declared sibling checkout(s) resolved", len(wanted))
	if len(others) > 0 {
		c.Detail = fmt.Sprintf("%d of %d declared sibling checkout(s) present", len(wanted)-len(others), len(wanted))
		c.Notice = "unclaimed brief(s) declare an out-of-repo checkout not present here: " + strings.Join(others, "; ") +
			" — not a boot failure; needed only when that brief is claimed (resolve its location via " + kit.EnvRoots + ")"
	}
	return c
}

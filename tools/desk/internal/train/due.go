// Package train decides when a release of assay starts by itself. It decides only that. The
// release still asks a person for approval, and every check of the release workflow still runs.
package train

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	// Quiet is how long nothing that ships may have been merged before a repair goes out.
	Quiet = 2 * time.Hour
	// Collect is how long a change that repairs nothing waits for others at the most.
	Collect = 7 * 24 * time.Hour
	// Daily is the least time between two runs of the release workflow.
	Daily = 24 * time.Hour
	// Stuck is how long main may stay without passed checks before a person is told.
	Stuck = 24 * time.Hour
	// NowLabel on a merged pull request says that its change is needed at once.
	NowLabel = "release-now"
)

// Merge is one commit on main's own line since the last release.
type Merge struct {
	SHA   string
	When  time.Time
	Files []string // what it changed against its first parent
	Fixes bool     // a changelog entry that it brings has a "Fixed" part
	Now   bool     // its pull request carries NowLabel
}

// Run is one run of the release workflow.
type Run struct {
	Number, SHA, Status, Conclusion string
	Created                         time.Time
}

// Facts is everything the decision rests on. Line is newest first.
type Facts struct {
	Now  time.Time
	Line []Merge
	Runs []Run // newest first
	// Checks is what the cheap checks say for a commit of the line: "passed", "failed",
	// "running", or "" when they did not run for it.
	Checks map[string]string
	// Tagged: the version that main is stamped with was released already.
	Tagged  bool
	Version string
}

// Decision says whether to start, and why, in one sentence for a person.
type Decision struct {
	Start bool
	// Person: it goes no further by itself.
	Person bool
	Why    string
}

// ships says whether a change to file reaches somebody who installs a release: programs,
// skills, images and the installer do. Records, documents and the project's own checks do not.
func ships(file string) bool {
	top, _, nested := strings.Cut(file, "/")
	if !nested {
		return top == "Dockerfile" || top == "Makefile"
	}
	if slices.Contains([]string{".github", ".claude", ".cursor", ".oss-scanner", "bugs", "changelog", "ci", "docs", "perfdata", "test", "tests"}, top) {
		return false
	}
	return !strings.HasSuffix(file, "_test.go") && !slices.Contains(strings.Split(file, "/"), "testdata")
}

var (
	pairEntry = regexp.MustCompile(`^changelog/pair-v[0-9.]+\.md$`)
	fixedPart = regexp.MustCompile(`(?mi)^###\s+Fixed\s*$`)
)

// Ships says whether m counts. The two commits that every release leaves behind never do: the
// one that rolls the changelog over and the one that moves the pairing.
func (m Merge) Ships() bool {
	if slices.Contains(m.Files, "CHANGELOG.md") || slices.ContainsFunc(m.Files, pairEntry.MatchString) {
		return false
	}
	return slices.ContainsFunc(m.Files, ships)
}

// IsEntry says whether file is a changelog entry.
func IsEntry(file string) bool {
	return path.Dir(file) == "changelog" && strings.HasSuffix(file, ".md") && file != "changelog/README.md"
}

// Fixes says whether a changelog entry announces a repair.
func Fixes(entry string) bool { return fixedPart.MatchString(entry) }

// Decide applies the rules, in this order: one release at a time; only for changes that ship;
// never again for changes on which a release has failed; never before the cheap checks passed;
// then the timing. A change marked as needed at once skips only the timing.
func Decide(f Facts) Decision {
	no := func(format string, a ...any) Decision { return Decision{Why: fmt.Sprintf(format, a...)} }
	person := func(format string, a ...any) Decision {
		return Decision{Person: true, Why: fmt.Sprintf(format, a...)}
	}
	for _, r := range f.Runs {
		if r.Status != "completed" {
			return no("Release run %s is still going or waits for its approval.", r.Number)
		}
	}
	newest, oldest := -1, -1
	fixes, now := false, false
	for i, m := range f.Line {
		if !m.Ships() {
			continue
		}
		if newest < 0 {
			newest = i
		}
		oldest = i
		fixes = fixes || m.Fixes
		now = now || m.Now
	}
	if newest < 0 {
		return no("Nothing that ships has been merged since the last release.")
	}
	if f.Tagged {
		return person("main is still stamped with %s, which is released already: the release did not finish its last step.", f.Version)
	}
	// A failed or declined run covered these changes when it started from a commit that has them.
	for _, r := range f.Runs {
		at := slices.IndexFunc(f.Line, func(m Merge) bool { return m.SHA == r.SHA })
		if at >= 0 && at <= newest && r.Conclusion != "success" {
			return person("Release run %s on the same changes ended with %q. It is not tried again by itself.", r.Number, r.Conclusion)
		}
	}
	checks := ""
	for i := 0; i <= newest && checks == ""; i++ {
		checks = f.Checks[f.Line[i].SHA]
	}
	quiet, waited := f.Now.Sub(f.Line[newest].When), f.Now.Sub(f.Line[oldest].When)
	if checks != "passed" {
		why := "The checks on main have not finished."
		if checks == "failed" {
			why = "The checks on main have failed."
		}
		return Decision{Person: quiet >= Stuck, Why: why}
	}
	if now {
		return Decision{Start: true, Why: "A waiting change is marked as needed at once."}
	}
	if len(f.Runs) > 0 {
		if since := f.Now.Sub(f.Runs[0].Created); since < Daily {
			return no("The last release run started %s ago. There is at most one a day.", hours(since))
		}
	}
	switch {
	case waited >= Collect:
		return Decision{Start: true, Why: "The oldest waiting change has waited 7 days."}
	case fixes && quiet >= Quiet:
		return Decision{Start: true, Why: "A repair is waiting, and nothing that ships was merged in the last 2 hours."}
	case fixes:
		return no("A repair is waiting. It goes out once nothing that ships was merged for 2 hours.")
	}
	return no("Changes are waiting, but none is a repair. They go out %s from now at the latest.", hours(Collect-waited))
}

func hours(d time.Duration) string {
	h := int(d.Hours())
	switch {
	case h < 1:
		return "less than an hour"
	case h == 1:
		return "1 hour"
	case h < 48:
		return fmt.Sprintf("%d hours", h)
	}
	return fmt.Sprintf("%d days", h/24)
}

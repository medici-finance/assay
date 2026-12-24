package scan

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	// PlaceholderDir is where the issue scan keeps one placeholder file per issue.
	PlaceholderDir = "docs/streams/issue-loop"
	PRBodyMarker   = "<!-- desk-scanbody v1 -->"
)

// ScanCounts maps each placeholder that an issue-scan branch creates or retires to the reason it counts.
type ScanCounts struct{ Created, Retired map[string]string }

var (
	reDiffFile     = regexp.MustCompile(`^diff --git a/(\S+) b/(\S+)$`)
	reStatusDone   = regexp.MustCompile(`^\+\s*status:\s*done\s*$`)
	reStatedCounts = regexp.MustCompile(`(?i)(\d+)\s*\**\s*created\D{0,40}?(\d+)\s*\**\s*retired`)
	reBulletCounts = regexp.MustCompile(`(?i)created\**\s*:?\**\s*(\d+)[\s\S]{0,120}?retired\**\s*:?\**\s*(\d+)`)
)

func ParseScanDiff(diff, dir string) ScanCounts {
	dir = strings.Trim(strings.TrimSpace(dir), "/")
	c := ScanCounts{map[string]string{}, map[string]string{}}
	archived := func(p string) bool { return strings.Contains(p, "/done/") }
	var from, to string
	var added, renamed, counts bool
	flush := func() {
		if counts && added && !archived(to) && c.Retired[to] == "" {
			c.Created[to] = "new placeholder file"
		}
		if counts && renamed && archived(to) && !archived(from) {
			c.Retired[to] = "archived into " + dir + "/done/"
		}
	}
	for line := range strings.SplitSeq(strings.ReplaceAll(diff, "\r\n", "\n"), "\n") {
		if m := reDiffFile.FindStringSubmatch(line); m != nil {
			flush()
			from, to, added, renamed = m[1], m[2], false, false
			counts = (dir == "" || strings.HasPrefix(to, dir+"/")) && strings.HasSuffix(to, ".md") && path.Base(to) != "README.md"
			continue
		}
		switch {
		case strings.HasPrefix(line, "new file mode "):
			added = true
		case strings.HasPrefix(line, "rename to "):
			renamed = true
		case counts && reStatusDone.MatchString(line):
			c.Retired[to] = "status flipped to done"
		}
	}
	flush()
	return c
}

func (c ScanCounts) Title(date string) string {
	return fmt.Sprintf("chore(issue-loop): scan %s — %d created, %d retired", strings.TrimSpace(date), len(c.Created), len(c.Retired))
}

func (c ScanCounts) Body(date, base string) string {
	var b strings.Builder
	fmt.Fprintf(&b, PRBodyMarker+`
Automated inbound scan. **This body is DERIVED — do not hand-edit it.**
It is regenerated from the branch's own diff on every push, because a
hand-maintained count drifts from the diff it describes (#685, #627, #592).

- **created:** %d
- **retired:** %d
- **derived from:** `+"`git diff %s..HEAD -- %s/` (%s)\n\n",
		len(c.Created), len(c.Retired), strings.TrimSpace(base), PlaceholderDir, strings.TrimSpace(date))
	section(&b, "Created", c.Created)
	section(&b, "Retired", c.Retired)
	b.WriteString("Review the created/retired placeholders, not the counts: the counts are the diff.\n")
	return b.String()
}

func section(b *strings.Builder, heading string, entries map[string]string) {
	const most = 60
	fmt.Fprintf(b, "### %s (%d)\n\n", heading, len(entries))
	for i, p := range kit.SortedKeys(entries) {
		if i == most {
			fmt.Fprintf(b, "- _… and %d more (list capped at %d; the count above is complete)_\n", len(entries)-most, most)
			break
		}
		fmt.Fprintf(b, "- `%s` — %s\n", p, entries[p])
	}
	if len(entries) == 0 {
		b.WriteString("_none_\n")
	}
	b.WriteString("\n")
}

// Drift refuses a PR text whose stated counts are not those of the diff. A text that states none passes.
func (c ScanCounts) Drift(text string) error {
	m := reStatedCounts.FindStringSubmatch(text)
	if m == nil {
		m = reBulletCounts.FindStringSubmatch(text)
	}
	if m == nil {
		return nil
	}
	created, _ := strconv.Atoi(m[1])
	retired, _ := strconv.Atoi(m[2])
	if created == len(c.Created) && retired == len(c.Retired) {
		return nil
	}
	return kit.Refusedf("scan PR text states %d created / %d retired but the diff has %d created / %d retired — "+
		"the recorded counts drifted from the change they describe (#685). Regenerate with "+
		"`deskscanbody emit` instead of hand-editing.", created, retired, len(c.Created), len(c.Retired))
}

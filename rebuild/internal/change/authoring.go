package change

import (
	"path"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/workref"
)

var (
	briefPath     = regexp.MustCompile(`^docs/streams/([^/]+)/brief-([0-9]+)-[^/]+\.md$`)
	boardPath     = regexp.MustCompile(`^docs/streams/[^/]+/README\.md$`)
	changelogPath = regexp.MustCompile(`^changelog/[^/]+\.md$`)
)

func cleanPath(p string) string {
	return path.Clean(strings.TrimSpace(strings.ReplaceAll(p, "\\", "/")))
}

func isAuthoringPath(p string) bool {
	p = cleanPath(p)
	return boardPath.MatchString(p) || changelogPath.MatchString(p) && !strings.EqualFold(path.Base(p), "README.md") ||
		briefPath.MatchString(p)
}

// AuthoringOnly reports whether a change adds the brief's own file and touches nothing but briefs, stream boards and
// changelog fragments.
func AuthoringOnly(briefID string, files []forge.ChangedFile) bool {
	stream, number, ok := workref.SplitBrief(briefID)
	added := false
	for _, f := range files {
		if !isAuthoringPath(f.Filename) || f.PreviousFilename != "" && !isAuthoringPath(f.PreviousFilename) {
			return false
		}
		m := briefPath.FindStringSubmatch(cleanPath(f.Filename))
		if m != nil && strings.EqualFold(m[1], stream) && m[2] == number && strings.EqualFold(strings.TrimSpace(f.Status), "added") {
			added = true
		}
	}
	return ok && added
}

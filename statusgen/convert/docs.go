package convert

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/tree"
	"gopkg.in/yaml.v3"
)

// states is the closed vocabulary of a plan's status.
var states = []string{"draft", "approved", "routed"}

// documents gives plans and runbooks their typed state: `status:` from the status line and
// `drills:` from the drill rows. The prose stays. Briefs and READMEs are left out, because
// `status:` is not theirs to have or already means something else. texts are the pages that a list edited.
func documents(t *tree.Tree, rep *Report, texts map[string]string) (map[string][]byte, error) {
	briefs := map[string]bool{}
	for _, b := range t.ByID {
		briefs[b.Path] = true
	}
	out := map[string][]byte{}
	for p, text := range texts {
		if !briefs[p] && !slices.ContainsFunc(slices.Concat(t.Streams, t.Archived), func(s *tree.Stream) bool { return p == path.Join(s.Path, "README.md") }) {
			out[p] = []byte(text)
		}
	}
	var paths []string
	for p := range t.Paths {
		if path.Ext(p) == ".md" && (strings.HasPrefix(p, "docs/streams/") || strings.HasPrefix(p, "docs/proposals/")) {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	for _, p := range paths {
		raw, edited := texts[p]
		if !edited {
			b, err := os.ReadFile(filepath.Join(t.Root, p))
			if err != nil {
				return nil, err
			}
			raw = string(b)
		}
		var meta map[string]any
		body := raw
		if at := closing(raw); at >= 0 {
			if yaml.Unmarshal([]byte(raw[:at]), &meta) != nil {
				continue // the loader has reported it
			}
			body = raw[at:]
		}
		add := ""
		if word := legacy.DocState(strings.ReplaceAll(body, "\r\n", "\n")); word != "" && meta["status"] != word {
			ok := slices.Contains(states, word)
			free := !briefs[p] && path.Base(p) != "README.md" && meta["status"] == nil
			rep.tally("document status lines").count(ok && free, false)
			switch {
			case !free:
				rep.problem("doc-status-taken", fact.ID(p))
			case !ok:
				rep.problem("doc-status-word", fact.ID(p))
			default:
				add = "status: " + word + "\n"
			}
		}
		if n, _, err := legacy.Drills(body); n > 0 && strings.HasPrefix(p, "docs/streams/deploys/") && meta["drills"] == nil {
			rows := legacy.DrillRows(body)
			if err != nil {
				rep.tally("drill rows").Unread += n
				rep.problem("drill-row", fact.ID(p))
			} else if y, err := yaml.Marshal(map[string]any{"drills": rows}); err != nil {
				return nil, err
			} else {
				rep.tally("drill rows").Clean += len(rows)
				add += string(y)
			}
		}
		if add != "" {
			out[p] = []byte(insert(raw, add))
		}
	}
	return out, nil
}

// insert puts lines at the end of the frontmatter, or starts one.
func insert(raw, add string) string {
	eol := "\n"
	if first, _, _ := strings.Cut(raw, "\n"); strings.HasSuffix(first, "\r") {
		eol = "\r\n"
	}
	at := closing(raw)
	if at < 0 {
		at, add = 0, "---\n"+add+"---\n\n"
	}
	return raw[:at] + strings.ReplaceAll(add, "\n", eol) + raw[at:]
}

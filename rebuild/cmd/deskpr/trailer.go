package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
	"github.com/medici-finance/assay/rebuild/internal/workref"
	"github.com/medici-finance/assay/rebuild/internal/worksource"
)

// fromScan reports a body that an issue scan generated, which carries no trailer.
func fromScan(body string) bool {
	return strings.HasPrefix(strings.TrimLeft(body, " \t\r\n"), scan.PRBodyMarker)
}

func linkOf(body string) (t workref.Trailer, ok bool) {
	ts, err := workref.ParseTrailers(body)
	if fromScan(body) || err != nil || len(ts) == 0 {
		return t, false
	}
	return ts[0], true
}

// linkLine is a body's trailer in the form the messages quote.
func linkLine(body string) (line string, ok bool) {
	t, ok := linkOf(body)
	switch {
	case !ok:
		return "", false
	case t.Kind == workref.TrailerIssue:
		return t.IssueLink(), true
	case t.Kind == workref.TrailerAuthors:
		return "Authors: " + t.Value, true
	case t.Kind == workref.TrailerCrossRepoBrief:
		return "Cross-repo-brief: " + t.Value, true
	}
	return "Brief: " + t.Value, true
}

func (a *act) briefRoot() string {
	if filepath.IsAbs(a.root) {
		return a.root
	}
	return filepath.Join(a.dir, a.root)
}

// checkTrailer refuses a body without exactly one trailer that resolves. issue is the number of an issue it links here.
func (a *act) checkTrailer(body string) (issue int, err error) {
	if fromScan(body) {
		return 0, nil
	}
	ts, err := workref.ParseTrailers(body)
	if err != nil {
		return 0, kit.Refused("refused: " + err.Error())
	}
	if len(ts) == 0 {
		return 0, kit.Refused("refused: PR body carries no trailer — add exactly one line " +
			"`Brief: <stream>/<NN>` naming the brief this PR delivers (e.g. `Brief: example-stream/02`), " +
			"`Authors: <stream>/<NN>[, …]` naming the brief(s) a briefs-authoring PR writes, " +
			"`Cross-repo-brief: <alias>:<stream>/<NN>` naming a brief homed in another repo, " +
			"or `Issue: #<N>` for issue-only work (`Fixes: #<N>` when merging this PR should close the issue)" +
			change.OfflineHint("deskpr", "--check"))
	}
	t := ts[0]
	if t.Kind == workref.TrailerIssue {
		if n, err := strconv.Atoi(t.Value); err == nil && t.Repo == "" {
			return n, nil
		}
		return 0, nil
	}
	if worksource.Qualified(t.Value) {
		return 0, worksource.CheckTrailer(t, a.briefRoot())
	}
	switch t.Kind {
	case workref.TrailerAuthors:
		ids, err := workref.SplitAuthors(t.Value)
		if err != nil {
			return 0, kit.Refused("refused: " + err.Error())
		}
		for _, id := range ids {
			if err := a.checkBriefFile("Authors", id); err != nil {
				return 0, err
			}
		}
		return 0, nil
	case workref.TrailerCrossRepoBrief:
		return 0, checkCrossRepo(t.Value, filepath.Join(a.briefRoot(), "docs", "streams", "graph-repos.yaml"))
	}
	return 0, a.checkBriefFile("Brief", t.Value)
}

func (a *act) checkBriefFile(keyword, value string) error {
	stream, number, ok := workref.SplitBrief(value)
	if !ok {
		return kit.Refusedf("refused: trailer %q does not name a brief as <stream>/<NN> or <stream>:<NN>", value)
	}
	if pattern, files := a.briefFiles(stream, number); len(files) == 0 {
		return kit.Refusedf("refused: `%s: %s` does not resolve to a brief under --root: no %s found", keyword, value, pattern)
	}
	return nil
}

func (a *act) briefFiles(stream, number string) (pattern string, files []string) {
	pattern = filepath.Join(a.briefRoot(), "docs", "streams", stream, "brief-"+number+"-*.md")
	files, _ = filepath.Glob(pattern)
	return pattern, files
}

func checkCrossRepo(value, registry string) error {
	refuse := func(format string, args ...any) error {
		return kit.Refused("refused: " + fmt.Sprintf(format, args...))
	}
	alias, _, _, ok := workref.SplitCrossRepoBrief(value)
	if !ok {
		return refuse("`Cross-repo-brief: %s` is not of the form "+
			"<alias>:<stream>/<NN> (a lowercase registry alias, then the brief id in its home repo)", value)
	}
	raw, err := os.ReadFile(registry)
	if err != nil {
		return refuse("`Cross-repo-brief: %s` names alias %q, but there is no alias "+
			"registry readable at %s (%v), so the alias cannot be checked", value, alias, registry, err)
	}
	var known struct {
		Self  string               `yaml:"self"`
		Repos map[string]yaml.Node `yaml:"repos"`
	}
	if err := yaml.Unmarshal(raw, &known); err != nil {
		return refuse("the alias registry %s does not parse (%v), so `Cross-repo-brief: %s` cannot be checked", registry, err, value)
	}
	if _, ok := known.Repos[alias]; !ok {
		return refuse("`Cross-repo-brief: %s` names alias %q, which is not registered in %s", value, alias, registry)
	}
	if alias == known.Self {
		return refuse("`Cross-repo-brief: %s` names %q, this repo's own alias in %s — a "+
			"brief homed here is linked with a `Brief:` trailer", value, alias, registry)
	}
	return nil
}

// checkAuthoring holds the trailer to what the branch changes: Brief means that it delivers the brief, Authors that
// it only writes brief files.
func (a *act) checkAuthoring(body, base string) error {
	ts, err := workref.ParseTrailers(body)
	if err != nil || len(ts) == 0 {
		return nil
	}
	value, authors := ts[0].Value, ts[0].Kind == workref.TrailerAuthors
	ids, keyword := []string{workref.CanonicalBriefID(value)}, "Brief"
	if authors {
		ids, _ = workref.SplitAuthors(value)
		keyword = "Authors"
	}
	if !authors && ts[0].Kind != workref.TrailerBrief || len(ids) == 0 || ids[0] == "" {
		return nil
	}
	var changes []git.Change
	from, err := a.git.MergeBase(base, "HEAD")
	if err == nil {
		changes, err = a.git.Changes(from, "HEAD")
	}
	if err != nil {
		return kit.Unverifiable("cannot read the branch diff to check the "+keyword+": trailer against it", err)
	}
	status, renamed := map[string]string{"A": "added", "M": "modified", "D": "removed"}, false
	var files []forge.ChangedFile
	for _, c := range changes {
		files = append(files, forge.ChangedFile{Filename: c.Path, Status: status[c.Status]})
		renamed = renamed || c.Status == "R"
	}
	switch {
	case renamed && !authors:
		return nil // the old path is not seen, so this need not be authoring only
	case renamed:
		return kit.Refusedf("refused: the body carries `Authors: %s`, but this branch's diff includes a rename whose old path "+
			"this local read cannot see, so the authoring shape cannot be proven. `Authors:` asserts the "+
			"branch ONLY authors the named brief(s) — including the security lane's brief-declared risk term, "+
			"which does not consult a Brief: this trailer replaces — so an unprovable diff is refused rather "+
			"than trusted. Split the rename out of this branch, or use `Brief:`/`Issue:` if the branch "+
			"delivers code or a document.", value)
	}
	for _, id := range ids {
		switch only := change.AuthoringOnly(id, files); {
		case only && !authors:
			return kit.Refusedf("refused: the body carries `Brief: %s`, but this branch only AUTHORS that brief — it adds the brief's "+
				"file and touches nothing but stream board READMEs, brief files and changelog fragments. `Brief:` "+
				"means the PR DELIVERS the brief, and every reader (the dispatcher's phantom check, the planner, the "+
				"derived board) would then treat %[2]s as delivered the moment this merges, so it could never be "+
				"dispatched. Replace the line with `Authors: %[2]s` (list every brief the PR writes, comma-separated), "+
				"or `Issue: #<N>` if the authoring answers an issue.", value, id)
		case authors && !only:
			return kit.Refusedf("refused: the body carries `Authors: %s`, but this branch's diff is not authoring-only for %[2]s — it "+
				"touches a path other than a stream board README, a brief file or a changelog fragment, or it "+
				"does not ADD %[2]s's own brief file. `Authors:` switches off the security lane's brief-declared "+
				"risk term for %[2]s (deskkit.BriefRiskFromBody reads `Brief:` only), so it is refused unless the "+
				"diff provably authors only the listed brief(s). Use `Brief:` (singular) if this branch delivers "+
				"%[2]s's own content, drop %[2]s from the list if this branch only modifies its brief file, or split the "+
				"non-authoring change into its own PR.", value, id)
		}
	}
	return nil
}

// titled puts the id of the brief the body links in front of a title that does not name it.
func titled(title, body string) string {
	id := ""
	switch t, _ := linkOf(body); t.Kind {
	case workref.TrailerBrief:
		if stream, number, ok := workref.SplitBrief(t.Value); ok {
			id = stream + "/" + number
		}
	case workref.TrailerCrossRepoBrief:
		if alias, stream, number, ok := workref.SplitCrossRepoBrief(t.Value); ok {
			id = alias + ":" + stream + "/" + number
		}
	}
	if id == "" || namesID(title, id) {
		return title
	}
	return id + ": " + title
}

func namesID(title, id string) bool {
	inID := func(c byte) bool {
		return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '/'
	}
	title, id = strings.ToLower(title), strings.ToLower(id)
	for from := 0; ; from++ {
		i := strings.Index(title[from:], id)
		if i < 0 {
			return false
		}
		from += i
		end := from + len(id)
		if (from == 0 || !inID(title[from-1]) && title[from-1] != ':') && (end == len(title) || !inID(title[end])) {
			return true
		}
	}
}

const bannerMark = "GATE: HUMAN — DECISION"

// withBanner tells on top of the body that the brief it delivers awaits a human's decision.
func (a *act) withBanner(body string) (string, bool) {
	ts, err := workref.ParseTrailers(body)
	if strings.Contains(body, bannerMark) || err != nil || len(ts) == 0 || ts[0].Kind != workref.TrailerBrief {
		return body, false
	}
	stream, number, ok := workref.SplitBrief(ts[0].Value)
	_, files := a.briefFiles(stream, number)
	if !ok || len(files) == 0 {
		return body, false
	}
	raw, err := os.ReadFile(files[0])
	field := frontmatterField(string(raw))
	if err != nil || !strings.EqualFold(field("gate"), "human") {
		return body, false
	}
	state, issue, ruling := "NOT RULED", "none filed yet", "none recorded"
	if field("ruling") != "" {
		ruling = "a `ruling:` link is recorded in the brief (its author is checked at the status transition, not here)"
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(field("decision-issue"), "#")); err == nil && n > 0 {
		issue = "#" + strconv.Itoa(n)
		if field("ruling") != "" {
			state = "RULING LINKED"
		}
	}
	return fmt.Sprintf("> **%s %s.** This PR delivers `%s/%s`, a `gate: human` brief.\n"+
		"> Decision issue: %s. Ruling: %s.\n"+
		"> Moving the brief to implemented, verified or done is refused until a human rules on its decision "+
		"issue (lifecycle-v1 §4.5). This banner informs; it blocks nothing.\n\n",
		bannerMark, state, stream, number, issue, ruling) + body, true
}

// frontmatterField reads plain values line by line; a file without a closed block has none.
func frontmatterField(content string) func(key string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	block, closed := "", false
	for i, l := range lines {
		if fence := strings.TrimSpace(l) == "---"; i == 0 && !fence {
			break
		} else if i > 0 && fence {
			closed = true
			break
		} else if i > 0 {
			block += l + "\n"
		}
	}
	return func(key string) string {
		m := regexp.MustCompile(`(?m)^` + key + `:[ \t]*(.*)$`).FindStringSubmatch(block)
		if !closed || m == nil {
			return ""
		}
		v, _, _ := strings.Cut(strings.TrimSpace(m[1]), " #")
		return strings.Trim(strings.TrimSpace(v), `"'`)
	}
}

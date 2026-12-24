package board

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Prose that says a known human accepted or ruled something must cite where, and they must have written there.

var (
	acceptedRe  = regexp.MustCompile(`(?i)\b([A-Za-z][A-Za-z0-9_-]*)\s+(accepted|approved|ruled|decided|acknowledged|signed[-\s]?off)\b`)
	theirRe     = regexp.MustCompile(`(?i)\b([A-Za-z][A-Za-z0-9_-]*)['’]s\s+(ruling|decision|approval|sign[-\s]?off|acceptance)\b`)
	citedRefRe  = regexp.MustCompile(`\b([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)#(\d+)\b`)
	citedURLRe  = regexp.MustCompile(`https?://github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/(?:issues|pull)/(\d+)`)
	citedBareRe = regexp.MustCompile(`(?:^|[^/\w])#(\d+)\b`)
)

func citedIn(m []string) (repo string, number int) {
	if len(m) == 3 {
		repo = m[1]
	}
	number, _ = strconv.Atoi(m[len(m)-1])
	return repo, number
}

type citation struct {
	name, source      string
	repo              string
	number            int
	cites             bool
	verdict, evidence string
}

// citedLogin takes a neutral name or a login of a known human.
func (c *Config) citedLogin(name string) (string, bool) {
	if login, ok := c.humanLogin(name); ok {
		return login, true
	}
	for _, login := range c.HumanLogins {
		if strings.EqualFold(login, name) {
			return login, true
		}
	}
	return "", false
}

func addCitation(to *[]citation, c citation) {
	if !slices.Contains(*to, c) {
		*to = append(*to, c)
	}
}

func (v *View) citationsIn(source string, lines ...string) (out []citation) {
	for _, line := range lines {
		line = strings.TrimSpace(v.cfg.unrelayed(line))
		for _, re := range []*regexp.Regexp{acceptedRe, theirRe} {
			for _, m := range re.FindAllStringSubmatch(line, -1) {
				c := citation{name: strings.ToLower(m[1]), source: source}
				if _, known := v.cfg.citedLogin(c.name); !known {
					continue
				}
				for _, ref := range []*regexp.Regexp{citedRefRe, citedURLRe, citedBareRe} {
					if m := ref.FindStringSubmatch(line); m != nil && !c.cites {
						c.repo, c.number = citedIn(m)
						c.cites = true
					}
				}
				addCitation(&out, c)
			}
		}
	}
	return out
}

// citations are those the pull request adds to files, then those of the commits since main.
func (p *pullRequest) citations() (all []citation) {
	lines := map[string][]string{}
	for _, f := range p.files {
		added, _, _ := p.added(f)
		lines[f.Name] = append(lines[f.Name], added...)
	}
	for _, name := range slices.Sorted(maps.Keys(lines)) {
		all = append(all, p.v.citationsIn(name, lines[name]...)...)
	}
	if base := p.v.git.mergeBase(remoteMain); base != "" {
		log, _ := p.v.git.run("log", "--no-merges", "--format=%h%x00%B%x1e", base+"..HEAD")
		for rec := range strings.SplitSeq(log, "\x1e") {
			if sha, body, ok := strings.Cut(strings.TrimSpace(rec), "\x00"); ok {
				for _, c := range p.v.citationsIn("commit "+sha, strings.Split(body, "\n")...) {
					addCitation(&all, c)
				}
			}
		}
	}
	read := map[string][]citedAct{}
	for _, c := range all {
		at := fmt.Sprintf("%s#%d", either(c.repo, p.repo), c.number)
		if _, done := read[at]; done || !c.cites {
			continue
		}
		acts, err := readCited(either(c.repo, p.repo), c.number)
		if err != nil {
			fmt.Fprintf(os.Stderr, "statusgen: --corroborate: could not fetch cited %s: %v\n", at, err)
		}
		read[at] = acts
	}
	for i := range all {
		c := &all[i]
		c.verdict, c.evidence = p.v.cfg.cited(c, fmt.Sprintf("%s#%d", either(c.repo, p.repo), c.number), read)
	}
	return all
}

func (c *Config) cited(by *citation, at string, read map[string][]citedAct) (verdict, evidence string) {
	login, _ := c.citedLogin(by.name)
	switch {
	case !by.cites:
		return uncorroborated, fmt.Sprintf("acceptance/ruling by %s is asserted with NO cited issue/PR — cite the artifact (owner/repo#N or its URL) so the claim can be verified", shownLogin(login))
	case read[at] == nil:
		return uncheckable, fmt.Sprintf("could not fetch the cited %s (network, token, rate-limit or transient failure) — cannot confirm or deny the acceptance/ruling; re-run --corroborate", at)
	}
	for _, act := range read[at] {
		if strings.EqualFold(act.login, login) {
			return corroborated, fmt.Sprintf(act.told, login)
		}
	}
	return uncorroborated, fmt.Sprintf("no comment or review by %s on the cited %s — the claimed acceptance/ruling has no artifact behind it", shownLogin(login), at)
}

// citedAct is a review or comment on a cited item; reviews come first.
type citedAct struct{ login, told string }

// readCited is nil only when the item could not be read; one that does not exist has no acts.
func readCited(repo string, n int) ([]citedAct, error) {
	type said struct {
		User    struct{ Login string }
		State   string
		HTMLURL string `json:"html_url"`
	}
	list := func(what string) (all []said, gone bool, err error) {
		out, err := gh("api", "--paginate", "--slurp", fmt.Sprintf("repos/%s/%s", repo, what)).Output()
		if err != nil {
			why := strings.ToLower(stderrOf(err))
			if strings.Contains(why, "http 404") || strings.Contains(why, "not found") {
				return nil, true, nil
			}
			return nil, false, fmt.Errorf("gh api %s: %w", what, err)
		}
		var pages [][]said
		if json.Unmarshal(out, &pages) != nil {
			return nil, false, nil
		}
		return slices.Concat(pages...), false, nil
	}
	acts := []citedAct{}
	comments, gone, err := list(fmt.Sprintf("issues/%d/comments", n))
	if gone || err != nil {
		if err != nil {
			acts = nil
		}
		return acts, err
	}
	reviews, _, err := list(fmt.Sprintf("pulls/%d/reviews", n))
	if err != nil {
		return nil, err
	}
	for _, r := range reviews {
		acts = append(acts, citedAct{r.User.Login, "review by %s (" + strings.ReplaceAll(r.State, "%", "%%") + ")"})
	}
	for _, c := range comments {
		told := "comment by %s"
		if c.HTMLURL != "" {
			told += ": " + strings.ReplaceAll(c.HTMLURL, "%", "%%")
		}
		acts = append(acts, citedAct{c.User.Login, told})
	}
	return acts, nil
}

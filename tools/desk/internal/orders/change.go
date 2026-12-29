package orders

import (
	"cmp"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/orders"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Change is what a pull request says about itself.
type Change struct {
	Repo                string
	Number              int
	Title, Body, Branch string
	Linked              []string // the issues that the forge links to it, as owner/repo#N
	LinkedWhole         bool     // these are all of them
}

// These find the lines that are to name an issue or a brief, however they are written, and what can be read
// in one for issues.
var (
	issueLine = regexp.MustCompile(`(?m)^[^a-z0-9\n]*(?:issues?|fix(?:e[sd])?|closed?s?|resolve[sd]?)[^a-z0-9\n]*:[^a-z0-9#\n]*([^\n]*[0-9][^\n]*?)[^a-z0-9\n]*$`)
	briefLine = regexp.MustCompile(`(?m)^[^a-z0-9\n]*(cross[^a-z0-9\n]?repo[^a-z0-9\n]?)?briefs?[^a-z0-9\n]*:[^a-z0-9\n]*(.*?)[^a-z0-9\n]*$`)
	issueRef  = regexp.MustCompile(`^(?:(?:https?://[^/]+/)?([\w-]+/[\w.-]+)(?:/issues/|/pull/|#)|#|gh-|)0*([0-9]+)(?:[?#].*)?$`)
)

// heldWork are the briefs, streams, issues and pull requests that orders hold now for desk.
func (l *List) heldWork(desk string) (items []string, issue, brief bool) {
	for _, o := range l.Orders {
		for _, item := range o.Items {
			if x, _ := orders.ItemOf(item); o.Kind == orders.Hold && !o.Ended && o.forDesk(desk) && !x.Release {
				items, issue, brief = append(items, item), issue || x.Number > 0, brief || x.Brief != ""
			}
		}
	}
	return items, issue, brief
}

// HoldChange says whether an order holds c. err is Hold's answer for its number, for an issue that the
// forge links to it, and for a line in its description for an issue or a brief. A brief that such a line
// names is held whichever repository's order has it, since the line does not say for sure where the brief
// is. unclear says what of this can't be read while an order holds such a thing. marks are the held things
// that c only has the words for; see mayMean.
func (l *List) HoldChange(desk string, c Change) (unclear string, marks []string, err error) {
	if err := l.Hold(desk, fmt.Sprintf("%s#%d", c.Repo, c.Number)); err != nil {
		return "", nil, err
	}
	items, issue, brief := l.heldWork(desk)
	names := slices.Clone(c.Linked)
	if issue && !c.LinkedWhole {
		unclear = "with linked issues that could not be read, while an order holds one"
	}
	body := strings.ToLower(c.Body)
	for _, line := range issueLine.FindAllStringSubmatch(body, -1) {
		for _, word := range strings.FieldsFunc(line[1], func(r rune) bool { return strings.ContainsRune(" \t,;&+|()[]*_`", r) }) {
			if ref := issueRef.FindStringSubmatch(word); ref != nil {
				names = append(names, Items(cmp.Or(ref[1], c.Repo), "", ref[2])...)
			} else if issue && word != "and" {
				unclear = "naming an issue in a way that can't be read, while an order holds one"
			}
		}
	}
	for _, line := range briefLine.FindAllStringSubmatch(body, -1) {
		stream, n, _ := deskkit.SplitBriefTrailer(line[2])
		if line[1] != "" {
			_, stream, n, _ = deskkit.SplitCrossRepoBriefTrailer(line[2])
		}
		if brief && len(Items(c.Repo, stream+"/"+n)) == 0 {
			unclear = "naming a brief in a way that can't be read, while an order holds one"
		}
		for _, item := range items {
			repo, _, _ := strings.Cut(item, ":")
			names = append(names, Items(repo, stream+"/"+n)...)
		}
	}
	for _, name := range names {
		if err := l.Hold(desk, name); deskkit.IsRefused(err) { // that all are read is known by now
			return "", nil, err
		}
	}
	for _, item := range items {
		if c.mayMean(item) {
			marks = append(marks, "may be about "+item+", which a standing order holds")
		}
	}
	return unclear, marks, nil
}

// mayMean says whether the texts of c have the words for item, in any order and at any distance: the number
// of an issue; the name of the stream and the number of a brief; for a whole stream its name in the branch,
// in a line with the word brief, or right before a number.
func (c Change) mayMean(item string) bool {
	branch := strings.ToLower(c.Branch)
	text := strings.ToLower(c.Title+"\n"+c.Body+"\n"+html.UnescapeString(c.Body)+"\n") + branch
	x, _ := orders.ItemOf(item)
	stream, n, _ := strings.Cut(x.Brief, "/")
	stream = `(?:^|[^a-z])` + strings.ReplaceAll(regexp.QuoteMeta(stream), "-", `[^a-z0-9]{0,3}`)
	has := func(text, pattern string) bool { return regexp.MustCompile(pattern).MatchString(text) }
	if n == "*" {
		const end = `(?:[^a-z0-9]|$)`
		// also in a list right below its name
		return has(branch, stream+end) || has(text, stream+`(?:[^a-z0-9]{0,8}[0-9]|`+end+`[^\n]*brief)|brief[^\n]*`+stream+end)
	}
	n = cmp.Or(strings.TrimLeft(n, "0"), strconv.Itoa(x.Number))
	return has(text, `(?:^|[^0-9])0*`+n+`(?:[^0-9]|$)`) && (x.Number > 0 || has(text, stream+`(?:[^a-z]|$)`))
}

// HoldPull is HoldChange for a pull request that it reads itself, with what is unclear among the marks.
// While orders hold nothing but releases, it asks no forge.
func (l *List) HoldPull(desk string, repo deskkit.ForgeRepo, number int, forge func() (deskkit.Forge, error)) ([]string, error) {
	c := Change{Repo: repo.Slug(), Number: number}
	if items, _, _ := l.heldWork(desk); len(items) == 0 {
		return nil, l.Hold(desk, fmt.Sprintf("%s#%d", c.Repo, number))
	}
	unread := func(err error) error {
		return deskkit.Unverifiable(fmt.Sprintf("an order is in force, and what %s#%d is about could not be read", c.Repo, number), err)
	}
	f, err := forge()
	if err != nil {
		return nil, unread(err)
	}
	pr, err := f.GetPullRequest(repo, number)
	if err != nil || pr == nil {
		return nil, unread(err)
	}
	c.Title, c.Body, c.Branch = pr.Title, pr.Body, pr.HeadRef
	c.Linked, err = deskkit.LinkedIssues(f, repo, number)
	c.LinkedWhole = err == nil
	unclear, marks, err := l.HoldChange(desk, c)
	if unclear != "" {
		marks = append(marks, unclear)
	}
	return marks, err
}

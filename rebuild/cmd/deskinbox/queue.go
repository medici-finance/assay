package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/ruling"
)

// escalation labels, the most urgent first.
var escalation = []string{"urgent", "needs-decision", "question", "help wanted"}

const unranked = 99

func rankOf(labels []string) int {
	best := unranked
	for _, l := range labels {
		if i := slices.Index(escalation, strings.ToLower(strings.TrimSpace(l))); i >= 0 {
			best = min(best, i)
		}
	}
	return best
}

func hasLabel(names []string, want string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(strings.TrimSpace(n), want) })
}

func escalated(labels []string) bool { return rankOf(labels) != unranked }

// item is one open issue of the inbox.
type item struct {
	forge.IssueSummary
	repo string
	rank int
}

func (it item) id() string { return it.repo + "#" + strconv.Itoa(it.Number) }

type failure struct {
	repo string
	err  error
}

type queue struct {
	items  []item
	failed []failure
	repos  int
}

func openForge(slug string) (forge.Forge, forge.Repo, error) {
	repo := forge.RepoOf(slug)
	role, _, err := cred.SessionRole("deskinbox")
	if err != nil {
		return nil, repo, kit.Unverifiable("cannot resolve the deskinbox App role to read "+slug+
			" — the read path authenticates as a minted App token, never an ambient gh identity", err)
	}
	f, _, err := forge.Open(repo, role, watch)
	return f, repo, err
}

// readQueue lists the open issues that match in every repository, by rank and then age.
func readQueue(repos []string, match func(labels []string) bool) queue {
	q := queue{repos: len(repos)}
	seen := map[string]bool{}
	for _, slug := range repos {
		f, repo, err := openForge(slug)
		var issues []forge.IssueSummary
		if err == nil {
			issues, err = f.ListOpenIssues(repo)
		}
		if err != nil {
			q.failed = append(q.failed, failure{slug, err})
			continue
		}
		for _, is := range issues {
			it := item{is, slug, rankOf(is.Labels)}
			if match(is.Labels) && !seen[it.id()] {
				seen[it.id()] = true
				q.items = append(q.items, it)
			}
		}
	}
	slices.SortStableFunc(q.items, func(a, b item) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), strings.Compare(a.CreatedAt, b.CreatedAt))
	})
	return q
}

// readInbox is readQueue for the escalation labels; it reports the repositories it could not read.
func readInbox(repos []string) queue {
	q := readQueue(repos, escalated)
	for _, f := range q.failed {
		say("deskinbox: QUERY FAILED for %s: %s", f.repo, ruling.Clean(f.err.Error()))
	}
	return q
}

// summary counts the queue. how says what a failed query means for the reader.
func (q queue) summary(how string) string {
	s := fmt.Sprintf("deskinbox: %d item(s) across %d repo(s)", len(q.items), q.repos)
	if len(q.failed) > 0 {
		s += fmt.Sprintf("; %d query(s) FAILED — %s", len(q.failed), how)
	}
	return s
}

const incomplete = "THIS INBOX IS INCOMPLETE (see stderr)"

func (q queue) exit() error {
	if len(q.failed) > 0 {
		return kit.Exit(kit.ExitUnverifiable)
	}
	return nil
}

var slugForm = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

func checkRepos(repos []string) error {
	for _, r := range repos {
		if !slugForm.MatchString(r) {
			return kit.Refused("deskinbox: invalid repo " + strconv.Quote(r) + " (expected owner/name)")
		}
	}
	return nil
}

// configLines are the lines of a file under .assay that are neither blank nor a comment. A missing file is
// not read, which is not an error.
func configLines(path string, longest int) (lines []string, found bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, nil
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	for l := range strings.SplitSeq(string(raw), "\n") {
		if longest > 0 && len(l) >= longest && err == nil {
			err = bufio.ErrTooLong
		}
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	if err != nil {
		return nil, true, kit.Unverifiable("cannot read "+path, err)
	}
	return lines, true, nil
}

// slugAt names the repository checked out at dir, or "".
func slugAt(dir string) string {
	slug, _ := forge.OriginSlug(cmp.Or(dir, "."))
	return slug
}

func resolveRepos(args []string, cwd string) ([]string, error) {
	if len(args) > 0 {
		return args, nil
	}
	repos, found, err := configLines(cwd+"/.assay/repos.txt", bufio.MaxScanTokenSize)
	if !found {
		if slug := slugAt(cwd); slug != "" {
			return []string{slug}, nil
		}
	}
	return repos, err
}

func workingDir() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", kit.Unverifiable("cannot resolve the current directory", err)
	}
	return cwd, nil
}

func runQueue(mode, out string, args []string, set *cli.Set) error {
	v, err := set.Resolve(cli.Inputs{})
	if err != nil {
		return refuse("deskinbox: %v", err)
	}
	at := 1
	if v.IsSet("item") {
		raw := v.String("item")
		at = 0
		for _, r := range raw {
			if r < '0' || r > '9' {
				at = 0
				break
			}
			at = at*10 + int(r-'0')
		}
		if at == 0 {
			return refuse("deskinbox: --item must be a positive integer (got %q)", raw)
		}
		mode = "walk"
	}
	if v.Bool("walk") {
		mode = "walk"
	}
	if mode == "table" && session != nil {
		session.ObserveRequests()
	}
	if err := begin(mode); err != nil {
		return err
	}
	cwd, err := workingDir()
	if err != nil {
		return fail(err)
	}
	repos, err := resolveRepos(args, cwd)
	if err != nil {
		return fail(err)
	}
	if len(repos) == 0 {
		return refuse("deskinbox: no repos to query (no repo args, no ./.assay/repos.txt, and no git origin remote found)")
	}
	if err := checkRepos(repos); err != nil {
		return fail(err)
	}
	q := readInbox(repos)
	switch mode {
	case "walk":
		return q.walk(at)
	case "html":
		return q.page(out, cwd)
	}
	for _, it := range q.items {
		fmt.Println(it.row())
	}
	fmt.Println(q.summary(incomplete))
	return q.exit()
}

func cleanAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = ruling.Clean(s)
	}
	return out
}

func (it item) row() string {
	marker := "  "
	if it.rank == 0 {
		marker = "**"
	}
	title := ruling.Clean(it.Title)
	if short := firstRunes(title, 57); short != title {
		title = short + "..."
	}
	return fmt.Sprintf("%s %-14s %-45s %-8s %-60s %-5s %s", marker, strings.Join(cleanAll(it.Labels), ","), it.repo,
		"#"+strconv.Itoa(it.Number), title, it.age(it.CreatedAt), ruling.Clean(it.URL))
}

// age is in whole days, or otherwise when the forge gave no usable time.
func (it item) age(otherwise string) string {
	t, err := time.Parse(time.RFC3339, it.CreatedAt)
	if err != nil {
		return otherwise
	}
	return fmt.Sprintf("%dd", int(started.Sub(t).Hours()/24))
}

func firstRunes(s string, n int) string {
	for i := range s {
		if n--; n < 0 {
			return s[:i]
		}
	}
	return s
}

func runDiscovery(repos []string) error {
	if err := begin("discovery"); err != nil {
		return err
	}
	if session != nil {
		session.ObserveRequests()
	}
	if err := checkRepos(repos); err != nil {
		return fail(err)
	}
	q := readInbox(repos)
	type label struct {
		Name string `json:"name"`
	}
	type row struct {
		Repo      string  `json:"repo"`
		Number    int     `json:"number"`
		Title     string  `json:"title"`
		URL       string  `json:"url"`
		CreatedAt string  `json:"createdAt"`
		Labels    []label `json:"labels"`
	}
	rows := make([]row, 0, len(q.items))
	for _, it := range q.items {
		r := row{it.repo, it.Number, it.Title, it.URL, it.CreatedAt, []label{}}
		for _, l := range it.Labels {
			r.Labels = append(r.Labels, label{l})
		}
		rows = append(rows, r)
	}
	say("deskinbox: issue-discovery-v1 population=human escalation labels; freshness=this invocation; "+
		"requested repos=%d; failed repos=%d; successful enumerations=complete", len(repos), len(q.failed))
	const incompleteExit = 2 // callers of the JSON form know this one
	if err := json.NewEncoder(os.Stdout).Encode(rows); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return kit.Exit(incompleteExit)
	}
	if len(q.failed) > 0 {
		return kit.Exit(incompleteExit)
	}
	return nil
}

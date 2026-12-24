// repohardenguard compares a repository's live settings with the hardening checklist.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const defaultChecklist = "docs/repo-hardening-checklist.md"

func main() { os.Exit(kit.PerfRun("repohardenguard", nil, os.Args[1:], run)) }

type result struct {
	ID       string `json:"id"`
	Repo     string `json:"repo"`
	Setting  string `json:"setting"`
	Gated    string `json:"gated"`
	Field    string `json:"field"`
	Required string `json:"required"`
	State    string `json:"state"`
	Detail   string `json:"detail"`
}

func say(format string, a ...any) { fmt.Fprintf(os.Stderr, "repohardenguard: "+format+"\n", a...) }

func run(args []string) int {
	fs := flag.NewFlagSet("repohardenguard", flag.ContinueOnError)
	repo := fs.String("repo", "", "repository to check, owner/name (required)")
	path := fs.String("checklist", defaultChecklist, "path to the hardening checklist")
	asJSON := fs.Bool("json", false, "emit results as JSON")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: repohardenguard --repo <owner/name> [--checklist %s] [--json]\n", defaultChecklist)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return kit.ExitUnverifiable
	}
	if strings.TrimSpace(*repo) == "" {
		say("--repo is required — a run with no repo checks nothing and must not exit 0")
		fs.Usage()
		return kit.ExitUnverifiable
	}
	repos, rows, err := readChecklist(*path)
	if err != nil {
		say("%v", err)
		return kit.ExitUnverifiable
	}
	if !slices.Contains(repos, *repo) {
		say("%q is not a repo the checklist %s declares — declared repos are: %s", *repo, *path, strings.Join(repos, ", "))
		return kit.ExitUnverifiable
	}
	count := map[string]int{}
	for _, r := range rows {
		count[r.repo]++
	}
	if count[*repo] == 0 {
		say("the checklist %s declares %q but has no rows for it — a declared repo with nothing to check must not exit 0", *path, *repo)
		return kit.ExitUnverifiable
	}
	f, res, err := openForge(*repo)
	if err != nil {
		say("cannot resolve a forge for %s: %v", *repo, err)
		return kit.ExitCodeOf(err)
	}
	whole, err := res.HardeningRepoKind()
	if err == nil {
		_, err = f.RepoHardeningRead(res.Repo, whole)
	}
	if err != nil {
		say("cannot read %s (%v) — nothing below could be established, so no row is reported", *repo, err)
		return kit.ExitUnverifiable
	}
	c, states := checker{res.Repo, f}, map[string]int{}
	var results []result
	for _, r := range rows {
		if r.repo == *repo {
			state, detail := c.check(r)
			states[state]++
			results = append(results, result{r.id, r.repo, r.setting, r.gated, r.field, r.required, state, detail})
		}
	}
	code := kit.ExitOK
	switch {
	case states[isWrong] > 0:
		code = kit.ExitRefused
	case states[isUnknown] > 0:
		code = kit.ExitUnverifiable
	}
	who, scope := kit.AppBinding("auditor")+"[bot]", scopeLine(*repo, len(rows), count)
	if *asJSON {
		slices.SortFunc(results, func(a, b result) int { return strings.Compare(a.ID, b.ID) })
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(struct {
			Repo      string         `json:"repo"`
			Identity  string         `json:"identity"`
			Checklist string         `json:"checklist"`
			Scope     string         `json:"scope"`
			Exit      int            `json:"exit"`
			Counts    map[string]int `json:"counts"`
			Rows      []result       `json:"rows"`
		}{*repo, who, *path, scope, code, states, results})
		return code
	}
	fmt.Printf("repohardenguard %s\nchecklist: %s\nidentity: %s\n%s\n\n", *repo, *path, who, scope)
	printRows(results, states, code)
	return code
}

func openForge(repo string) (forge.Forge, forge.Resolution, error) {
	if !strings.Contains(repo, "/") {
		return nil, forge.Resolution{}, kit.Unverifiable("repohardenguard: bad repo "+repo, nil)
	}
	forge.Minter = func(role string, r forge.Repo) (string, error) {
		token, _, err := forge.AppToken(role, r.Slug())
		return auditorToken(r.Slug(), token, err)
	}
	return forge.Open(forge.RepoOf(repo), "auditor")
}

func auditorToken(repo, token string, err error) (string, error) {
	if token = strings.TrimSpace(token); err == nil && token == "" {
		err = kit.Unverifiable("auditor token minted for "+repo+" is empty", nil)
	}
	return token, err
}

func scopeLine(repo string, total int, count map[string]int) string {
	var others []string
	for r, n := range count {
		if r != repo {
			others = append(others, fmt.Sprintf("%d for %s", n, r))
		}
	}
	s := fmt.Sprintf("rows: %d in the checklist — %d for %s, evaluated below", total, count[repo], repo)
	if len(others) > 0 {
		slices.Sort(others)
		s += "; " + strings.Join(others, ", ") + " (a separate run)"
	}
	return s
}

func printRows(results []result, states map[string]int, code int) {
	width := 0
	for _, r := range results {
		width = max(width, len(r.ID))
	}
	for _, r := range results {
		fmt.Printf("%-15s %-*s %s\n", r.State, width, r.ID, r.Detail)
	}
	var parts []string
	for _, s := range []string{isOK, isWrong, isUnknown, notAvailable} {
		if states[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", states[s], s))
		}
	}
	if parts == nil {
		parts = []string{"no rows"}
	}
	fmt.Printf("\nsummary: %s (%d rows)\n", strings.Join(parts, ", "), len(results))
	switch code {
	case kit.ExitRefused:
		fmt.Println("RED: at least one setting does not match the checklist. Apply it with that row's Set command, or change the checklist if the requirement was wrong.")
	case kit.ExitUnverifiable:
		fmt.Println("RED: at least one value could not be established. This is NOT a pass. Admin-gated rows must be re-run by a repository admin, and the evidence must name that identity.")
	default:
		fmt.Println("GREEN: every checkable row matches, and every other row is a recorded divergence.")
	}
}

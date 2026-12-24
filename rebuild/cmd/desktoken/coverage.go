package main

import (
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	reposPerPage = 100
	maxRepoPages = 100
)

type installation struct {
	ID        int64    `json:"id"`
	Account   string   `json:"account"`
	Type      string   `json:"type"`
	Selection string   `json:"selection"`
	Repos     []string `json:"repos"`
}

// coverage lists what each installation of a role's App can see. Its tokens stay in memory.
func (c *call) coverage(args []string) error {
	fs := flag.NewFlagSet("desktoken coverage", flag.ContinueOnError)
	repo := fs.String("repo", "", "")
	backend := fs.String("forge", "", "")
	asJSON := fs.Bool("json", false, "")
	role, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(*backend)) {
	case "", "github":
	case "gitlab":
		return kit.Refused("coverage is GitHub-only: a GitLab PAT has no App installation to enumerate")
	default:
		return kit.Refused("unknown --forge " + *backend + "; valid: github (default)")
	}
	jwt, err := cred.RoleJWT(role)
	if err != nil {
		return err
	}
	installs, err := c.installations(jwt)
	if err != nil {
		return kit.Unverifiable("list App installations", err)
	}
	total := 0
	for i := range installs {
		in := &installs[i]
		id := fmt.Sprint(in.ID)
		tok, err := cred.Exchange(c.client, jwt, id, nil)
		if err != nil {
			return kit.Unverifiable("mint token for installation "+id+" (account "+in.Account+")", err)
		}
		if in.Repos, err = c.repos(tok.Token); err != nil {
			return kit.Unverifiable(fmt.Sprintf("list repositories for installation %s (account %s) — a page read failed; "+
				"the enumeration is incomplete and no partial list is printed", id, in.Account), err)
		}
		total += len(in.Repos)
	}
	filter, result, searched := "none", "listed", len(installs)
	defer func() {
		c.detail = fmt.Sprintf("role=%s installations=%d repos=%d filter=%s result=%s", role, searched, total, filter, result)
	}()
	if *repo != "" {
		slug := strings.TrimSpace(*repo)
		at := slices.IndexFunc(installs, func(in installation) bool {
			return slices.ContainsFunc(in.Repos, func(r string) bool { return strings.EqualFold(r, slug) })
		})
		if at < 0 {
			return kit.Refusedf("no installation of the %s App sees %s (searched %d installation(s))", role, slug, searched)
		}
		installs = installs[at : at+1]
		filter, result = slug, fmt.Sprintf("covered-by=%d", installs[0].ID)
	}
	if *asJSON {
		out, _ := json.Marshal(map[string]any{"installations": installs})
		fmt.Println(string(out))
		return nil
	}
	for _, in := range installs {
		fmt.Printf("installation %d account=%s type=%s selection=%s repos=%d\n", in.ID, in.Account, in.Type, in.Selection, len(in.Repos))
		for _, r := range in.Repos {
			fmt.Printf("  %s\n", r)
		}
	}
	return nil
}

func (c *call) installations(jwt string) ([]installation, error) {
	var rows []struct {
		ID        int64
		Account   struct{ Login, Type string }
		Selection string `json:"repository_selection"`
	}
	if err := cred.GitHubGet(c.client, "/app/installations?per_page=100", "Bearer "+jwt, "installations", &rows); err != nil {
		return nil, err
	}
	out := make([]installation, 0, len(rows))
	for _, r := range rows {
		if r.Account.Type == "Organization" {
			r.Account.Type = "Org"
		}
		out = append(out, installation{ID: r.ID, Account: r.Account.Login, Type: r.Account.Type, Selection: r.Selection})
	}
	slices.SortFunc(out, func(a, b installation) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Account), strings.ToLower(b.Account)), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

func (c *call) repos(token string) ([]string, error) {
	names := []string{}
	for page := 1; page <= maxRepoPages; page++ {
		var w struct {
			Repositories []struct {
				FullName string `json:"full_name"`
			}
		}
		path := fmt.Sprintf("/installation/repositories?per_page=%d&page=%d", reposPerPage, page)
		if err := cred.GitHubGet(c.client, path, "token "+token, fmt.Sprintf("repositories page %d", page), &w); err != nil {
			return nil, err
		}
		for _, r := range w.Repositories {
			names = append(names, r.FullName)
		}
		if len(w.Repositories) < reposPerPage {
			slices.Sort(names)
			return names, nil
		}
	}
	return nil, fmt.Errorf("installation repositories still has pages after %d — refusing to read a partial list as the whole one", maxRepoPages)
}

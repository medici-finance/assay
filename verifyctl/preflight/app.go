package preflight

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/medici-finance/assay/verifyctl/record"
	"github.com/medici-finance/assay/verifyctl/token"
)

// address is what the controller uses for one of its three forge addresses.
func (c *checker) address(flag string) string {
	otherwise := "https://github.com"
	if flag == "github-api" {
		otherwise = "https://api.github.com"
	}
	return cut(c.args[flag], otherwise)
}

// app tries the GitHub App's key. It asks for a token that can only read, looks at the
// records repository with it, and ends it.
func (c *checker) app(ctx context.Context) {
	repo, branch := c.args["records-repo"], cut(c.args["records-branch"], "main")
	if c.args["app-key"] == "" {
		for _, r := range list(c.args["poll-repos"]) {
			c.unknown(askOwners, "whether anyone has to approve a change to a check in %s: there is no App to ask with", r)
		}
		c.unknown("nothing if that is meant; otherwise use deploy/app", "whether records should also leave the cluster: no GitHub App is set, so they stay on the records volume")
		return
	}
	if repo == "" {
		c.bad("give the controller -records-repo", "the controller has an App but no repository for the records")
		return
	}
	id, err1 := strconv.ParseInt(c.args["app-id"], 10, 64)
	installation, err2 := strconv.ParseInt(c.args["installation-id"], 10, 64)
	if err1 != nil || err2 != nil || id <= 0 || installation <= 0 {
		c.bad("give both as the numbers GitHub shows for the App and its installation", "-app-id=%s and -installation-id=%s are not numbers", c.args["app-id"], c.args["installation-id"])
		return
	}
	// The Deployment may have been changed by someone who may not change the policy
	// settings, so only those say where a credential may go.
	api, params := c.address("github-api"), &corev1.ConfigMap{}
	if err := c.Client.Get(ctx, client.ObjectKey{Namespace: "kube-system", Name: "verify-policy"}, params); err != nil || params.Data["forgeAPI"] != api {
		c.unknown("fix the lines about the policy settings first", "whether the App key works: the policy settings do not name %s, so nothing was sent there", api)
		return
	}
	cl, err := token.NewClient(api, c.Now)
	if err != nil {
		c.bad("correct -github-api", "the controller will not start: %v", err)
		return
	}
	raw := c.file(ctx, c.args["app-key"])
	if raw == nil {
		c.unknown("fix the lines about Secrets first", "whether the App key works")
		return
	}
	key, err := record.ParseKey(raw)
	if err != nil {
		c.bad("put the private key that GitHub gave for the App there, as it is", "the App key cannot be used: %v", err)
		return
	}
	app := &token.App{Client: cl, ID: id, Installation: installation, Key: key}

	granted, err := app.Granted(ctx)
	if s := token.Status(err); s == http.StatusUnauthorized || s == http.StatusNotFound {
		c.bad("see that key, -app-id and -installation-id belong to one App", "GitHub does not accept the App key: %v", err)
		return
	} else if err != nil {
		c.unknown("see that this machine can reach "+api+", then run this again", "whether the App key works: %v", err)
		return
	}
	for _, p := range [][2]string{{"contents", repo}, {"checks", c.args["check-run-repos"]}} {
		if p[1] != "" && granted[p[0]] != "write" {
			c.bad("grant it in the App's settings and accept it for the installation", "the App may not write %s, which %s needs", p[0], p[1])
		}
	}
	t, err := app.Mint(ctx, repo, token.ReadSource)
	if token.Status(err) == http.StatusUnprocessableEntity {
		c.bad("install the App on it", "the App cannot reach the records repository %s: %v", repo, err)
		return
	} else if err != nil {
		c.unknown("read the error; run this again when it is gone", "whether the App key works: %v", err)
		return
	}
	defer func() { c.revoke(ctx, app, t) }()
	c.ok("the App key works: GitHub gave a token that can only read %s", repo)
	c.records(ctx, cl, t, repo, branch, id)
	for _, r := range list(c.args["poll-repos"]) {
		c.owners(ctx, app, r)
	}
}

func (c *checker) revoke(ctx context.Context, app *token.App, t token.Token) {
	if err := app.Revoke(ctx, t); err != nil {
		c.unknown("nothing; it ends by itself within an hour", "whether a token made for these questions is gone: %v", err)
	}
}

type ruleset struct {
	Name   string `json:"name"`
	Bypass string `json:"current_user_can_bypass"`
	Actors *[]struct {
		ID   int64  `json:"actor_id"`
		Type string `json:"actor_type"`
	} `json:"bypass_actors"`
}

// records checks the branch the records go to: nobody may rewrite or delete it, the App
// included, and only the App may push to it.
func (c *checker) records(ctx context.Context, gh *token.Client, t token.Token, repo, branch string, app int64) {
	where := repo + " branch " + branch
	if err := gh.Do(ctx, http.MethodGet, "/repos/"+repo+"/branches/"+branch, t.Value, nil, nil); token.Status(err) == http.StatusNotFound {
		c.bad("create it with one commit", "the records repository %s does not exist", where)
		return
	} else if err != nil {
		c.unknown(tellAccess, "the records repository %s: %v", where, err)
		return
	}
	var rules []struct {
		Type   string `json:"type"`
		ID     int64  `json:"ruleset_id"`
		Source string `json:"ruleset_source_type"`
	}
	if err := gh.Do(ctx, http.MethodGet, "/repos/"+repo+"/rules/branches/"+branch+"?per_page=100", t.Value, nil, &rules); err != nil {
		c.unknown("look at the repository's rulesets", "who may change %s: %v", where, err)
		return
	}
	sets := map[int64]*ruleset{}
	before := len(c.lines)
	for _, want := range []struct{ rule, what, bypass, fix string }{
		{"non_fast_forward", "rewrite the records", "never", "add a ruleset for the branch that blocks force pushes and deletion, with an empty bypass list"},
		{"deletion", "delete the records", "never", "add a ruleset for the branch that blocks force pushes and deletion, with an empty bypass list"},
		{"update", "push records", "always", "add a second ruleset for the branch that restricts updates, with the App alone on its bypass list"},
	} {
		var found []*ruleset
		unread := false
		for _, r := range rules {
			if r.Type != want.rule {
				continue
			}
			if sets[r.ID] == nil {
				s := &ruleset{}
				if err := gh.Do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/rulesets/%d?includes_parents=true", repo, r.ID), t.Value, nil, s); err != nil {
					unread = true
					c.unknown("look at the repository's rulesets", "who may %s in %s: %v", want.what, where, err)
					continue
				}
				sets[r.ID] = s
			}
			found = append(found, sets[r.ID])
		}
		if len(found) == 0 {
			if !unread {
				c.bad(want.fix, "anyone who can write to %s may %s", repo, want.what)
			}
			continue
		}
		if want.bypass == "always" {
			// Every ruleset that restricts pushes has to let the App through.
			for _, s := range found {
				if s.Bypass == "" {
					c.unknown("see that the App is on its bypass list", "whether ruleset %q lets the App push to %s", s.Name, where)
				} else if s.Bypass != "always" {
					c.bad(want.fix, "ruleset %q keeps the App itself from pushing to %s", s.Name, where)
				}
			}
			only := slices.ContainsFunc(found, func(s *ruleset) bool {
				return s.Actors != nil && len(*s.Actors) == 1 && (*s.Actors)[0].Type == "Integration" && (*s.Actors)[0].ID == app
			})
			// GitHub shows the list only to those who may edit the ruleset.
			if hidden := slices.ContainsFunc(found, func(s *ruleset) bool { return s.Actors == nil }); !only && hidden {
				c.unknown(fmt.Sprintf("open the ruleset as an owner of the repository and see that App %d is alone on its bypass list", app), "whether anyone beside the App may push to %s", where)
			} else if !only {
				c.bad(want.fix, "others beside the App may push to %s", where)
			}
			continue
		}
		// One ruleset that nobody gets around is enough.
		if !slices.ContainsFunc(found, func(s *ruleset) bool { return s.Bypass == want.bypass && (s.Actors == nil || len(*s.Actors) == 0) }) {
			c.bad(want.fix, "the App itself, or another on the bypass list, may %s in %s", want.what, where)
		} else if !slices.ContainsFunc(found, func(s *ruleset) bool { return s.Actors != nil && len(*s.Actors) == 0 }) {
			c.unknown("open the ruleset as an owner of the repository and see that its bypass list is empty", "whether anyone may %s in %s", want.what, where)
		}
	}
	if len(c.lines) == before {
		c.ok("only the App can add to %s, and nobody can rewrite or delete it", where)
	}
}

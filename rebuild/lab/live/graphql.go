package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// nodes holds the ids that answers about listed repositories have given in this run.
type nodes struct{ ids map[string]bool }

var (
	idRE     = regexp.MustCompile(`"(?:id|node_id|[A-Za-z]*Id)"\s*:\s*"([^"]+)"`)
	inlineRE = regexp.MustCompile(`repository\s*\(\s*owner\s*:\s*"([^"]+)"\s*,?\s*name\s*:\s*"([^"]+)"`)
	wordRE   = regexp.MustCompile(`repo:([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)`)
	ownRE    = regexp.MustCompile(`^[\s{]*(?:query\b[^{]*\{\s*)?(?:viewer|rateLimit)\b`)
)

func (n *nodes) add(answer []byte) {
	if n.ids == nil {
		n.ids = map[string]bool{}
	}
	for _, m := range idRE.FindAllSubmatch(answer, -1) {
		n.ids[string(m[1])] = true
	}
}

// ask gives the reason a GraphQL question may not be saved: every repository it names must be listed, and a question that names none
// must use only ids that an earlier, allowed answer gave.
func (n *nodes) ask(body []byte, repos []string) string {
	const other, none = "a question named a repository not on the list", "a question named no repository"
	var q struct {
		Query     string
		Variables map[string]any
	}
	if json.Unmarshal(body, &q) != nil {
		return "a question that cannot be read"
	}
	var names []string
	for _, m := range inlineRE.FindAllStringSubmatch(q.Query, -1) {
		names = append(names, m[1]+"/"+m[2])
	}
	var owner, name string
	var strs []string
	var walk func(k string, v any)
	walk = func(k string, v any) {
		switch v := v.(type) {
		case string:
			switch k = strings.ToLower(k); {
			case k == "owner" || k == "org" || k == "login":
				owner = v
			case k == "name" || k == "repo" || k == "repository" || k == "reponame":
				name = v
			default:
				strs = append(strs, v)
			}
		case []any:
			for _, x := range v {
				walk(k, x)
			}
		case map[string]any:
			for k, x := range v {
				walk(k, x)
			}
		}
	}
	walk("", q.Variables)
	if owner != "" && name != "" {
		names = append(names, owner+"/"+name)
	} else if name != "" && strings.Contains(name, "/") {
		names = append(names, name)
	}
	for _, s := range append(strs, q.Query) {
		for _, m := range wordRE.FindAllStringSubmatch(s, -1) {
			names = append(names, m[1])
		}
	}
	for _, x := range names {
		if !slices.Contains(repos, strings.ToLower(x)) {
			return other
		}
	}
	if len(names) > 0 {
		return ""
	}
	if slices.ContainsFunc(strs, func(s string) bool { return n.ids[s] }) || len(strs) == 0 && ownRE.MatchString(q.Query) {
		return ""
	}
	return none
}

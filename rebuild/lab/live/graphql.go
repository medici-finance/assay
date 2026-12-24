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
	repoCall = regexp.MustCompile(`\brepository\s*\(([^)]*)\)`)
	ownerArg = regexp.MustCompile(`\bowner\s*:\s*(?:"([^"]+)"|(\$owner)\b)`)
	nameArg  = regexp.MustCompile(`\bname\s*:\s*(?:"([^"]+)"|(\$name)\b)`)
	wideCall = regexp.MustCompile(`\b(?:organization|user|enterprise|repositoryOwner|resource|nodes?)\s*\(\s*(?:login|url|slug|ids?\s*:\s*[\["])|\brepositories\b`)
	byID     = regexp.MustCompile(`\bnodes?\s*\(\s*ids?\s*:\s*\$(\w+)`)
	broadRE  = regexp.MustCompile(`(?i)\b(?:org|user|owner):`)
	viewerRE = regexp.MustCompile(`\bviewer\s*\{([^}]*)\}`)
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
	var names, ids, strs []string
	str := func(k string) string { s, _ := q.Variables[k].(string); return s }
	pick := func(m []string, k string) string {
		if m == nil {
			return "?"
		}
		return m[1] + strings.Repeat(str(k), len(m[2])/len(k))
	}
	for _, m := range repoCall.FindAllStringSubmatch(q.Query, -1) {
		names = append(names, pick(ownerArg.FindStringSubmatch(m[1]), "owner")+"/"+pick(nameArg.FindStringSubmatch(m[1]), "name"))
	}
	if wideCall.MatchString(q.Query) {
		return none
	}
	for _, m := range viewerRE.FindAllStringSubmatch(q.Query, -1) {
		if f := strings.Fields(m[1]); slices.ContainsFunc(f, func(x string) bool { return x != "login" && x != "id" && x != "databaseId" }) {
			return none
		}
	}
	var walk func(k string, v any)
	walk = func(k string, v any) {
		switch v := v.(type) {
		case string:
			if l := strings.ToLower(k); !strings.HasSuffix(l, "oid") && l != "clientmutationid" && strings.HasSuffix(strings.TrimSuffix(l, "s"), "id") {
				ids = append(ids, v)
			}
			strs = append(strs, v)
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
	for _, m := range byID.FindAllStringSubmatch(q.Query, -1) {
		walk("id", q.Variables[m[1]])
	}
	if o, n := str("owner"), str("name"); o != "" && n != "" {
		names = append(names, o+"/"+n)
	}
	for _, s := range append(strs, q.Query) {
		for _, m := range wordRE.FindAllStringSubmatch(s, -1) {
			names = append(names, m[1])
		}
	}
	if strings.Contains(q.Query, "search") && !slices.ContainsFunc(append(strs, q.Query), wordRE.MatchString) || slices.ContainsFunc(append(strs, q.Query), broadRE.MatchString) && strings.Contains(q.Query, "search") {
		return none
	}
	for _, x := range names {
		if !slices.Contains(repos, strings.ToLower(x)) {
			return other
		}
	}
	if slices.ContainsFunc(ids, func(s string) bool { return !n.ids[s] }) {
		return "a question used an id from elsewhere"
	}
	if len(names) > 0 || len(ids) > 0 || len(strs) == 0 && ownRE.MatchString(q.Query) {
		return ""
	}
	return none
}

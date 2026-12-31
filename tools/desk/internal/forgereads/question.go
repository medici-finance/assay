package forgereads

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// kind says what a request is to this layer.
type kind int

const (
	bypass  kind = iota // not the forge's API, or a read that brings its own conditions
	restGet             // a GET the forge can revalidate
	query               // a GraphQL document that only reads
	write               // anything else
)

const (
	restSuffix  = ".r"
	querySuffix = ".q"
)

// question is one request, reduced to what decides who may share its answer.
type question struct {
	kind kind
	body []byte // the GraphQL document and variables
	// repo is the lower-case owner/name it is about, "" when it does not say. item is what in
	// it, "" for a listing, a snapshot or anything else that says how the repository stands.
	repo, item string
	resource   string // the rate limit it counts against
	// fixed is a read of what full commit or object ids name: git's own content, which is the same
	// whenever it is read.
	fixed bool
}

var (
	repoPath   = regexp.MustCompile(`/repos/([^/]+/[^/]+)(?:/(.*))?$`)
	itemRest   = regexp.MustCompile(`^(?:issues|pulls)/([0-9]+)(?:/|$)`)
	commitRest = regexp.MustCompile(`^commits/([0-9a-fA-F]{40})(?:/|$)`)
	reads      = regexp.MustCompile(`^\s*(?:query\b|fragment\b|\{)`) // a document may name its fragments first
	fixedRest  = regexp.MustCompile(`^(?:compare/[0-9a-f]{40}\.\.\.[0-9a-f]{40}|(?:git/(?:trees|blobs|commits)|commits)/[0-9a-f]{40})$`)
	fullID     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	notRead    = regexp.MustCompile(`\b(?:mutation|subscription)\b`)
)

func ask(req *http.Request) question {
	if req.Header.Get("Authorization") == "" {
		return question{kind: bypass} // a redirect to a signed address elsewhere
	}
	q := question{kind: write, resource: "core"}
	if strings.HasSuffix(req.URL.Path, "/graphql") {
		q.resource = "graphql"
	} else if strings.Contains(req.URL.Path, "/search/") {
		q.resource = "search"
	}
	if m := repoPath.FindStringSubmatch(req.URL.Path); m != nil {
		q.repo = strings.ToLower(m[1])
		if i := itemRest.FindStringSubmatch(m[2]); i != nil {
			q.item = "#" + i[1]
		} else if c := commitRest.FindStringSubmatch(m[2]); c != nil {
			q.item = strings.ToLower(c[1])
		}
		q.fixed = fixedRest.MatchString(m[2]) || strings.HasPrefix(m[2], "contents/") && fullID.MatchString(req.URL.Query().Get("ref"))
	}
	switch req.Method {
	case http.MethodHead:
		q.kind = bypass
	case http.MethodGet, "":
		q.kind = restGet
		for _, h := range []string{"Range", "If-None-Match", "If-Modified-Since"} {
			if req.Header.Get(h) != "" {
				q.kind = bypass
			}
		}
	case http.MethodPost:
		if q.resource == "graphql" {
			q.readQuery(req)
		}
	}
	return q
}

// readQuery makes q a query when its document is one. It looks at a copy of the body: a request
// that cannot give one, or whose document it cannot read, stays a write.
func (q *question) readQuery(req *http.Request) {
	if req.GetBody == nil {
		return
	}
	copied, err := req.GetBody()
	if err != nil {
		return
	}
	defer copied.Close()
	raw, err := io.ReadAll(copied)
	var in struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	if err != nil || json.Unmarshal(raw, &in) != nil {
		return
	}
	if !reads.MatchString(in.Query) || notRead.MatchString(in.Query) {
		return
	}
	q.kind, q.body = query, raw
	owner, _ := in.Variables["owner"].(string)
	name, _ := in.Variables["name"].(string)
	if owner != "" && name != "" {
		q.repo = strings.ToLower(owner + "/" + name)
		if n, ok := in.Variables["number"].(float64); ok {
			q.item = "#" + strconv.Itoa(int(n))
		}
		q.fixed = fixedObject(in.Variables)
	}
}

// fixedObject knows a query for a git object by its variables: rev, a full commit id, with expr, a
// path in that commit, or file, and nothing else. A query with these names selects only what git
// keeps under them.
func fixedObject(vars map[string]any) bool {
	rev, _ := vars["rev"].(string)
	if !fullID.MatchString(rev) {
		return false
	}
	for k, v := range vars {
		switch s, _ := v.(string); k {
		case "owner", "name", "rev", "file":
		case "expr":
			if !strings.HasPrefix(s, rev+":") {
				return false
			}
		default:
			return false
		}
	}
	return true
}

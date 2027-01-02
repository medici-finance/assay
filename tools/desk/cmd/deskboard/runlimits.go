package main

// runlimits.go — what one `stalled` run still sends after the forge has named a limit.
//
// The run asks for many things in turn and for several repositories at once, and a limit that one
// read meets is one that the others would meet too. So the run remembers it where every request
// passes, and answers the next ones itself, as the forge would:
//
//   - the word to wait is for every read on that host, of whatever kind, repository or token;
//   - an hourly allowance that is used up is for its own reads alone: GraphQL queries have one and
//     REST reads another, for each token. The other kind goes on.
//
// A limit with a Retry-After header is the word to wait, whatever else the answer says, and so is a
// 403 with that header that names no limit. An answer without the header goes by its words: "API rate
// limit exceeded" is the allowance, and every other limit, a 429 without words too, the word to wait.
//
// A request that is under way when the word comes is not called back. GitLab does not pass here.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type runLimits struct {
	mu    sync.Mutex
	armed bool
	wait  map[string]bool // by host
	spent map[string]bool // by allowanceOf
}

var boardLimits = &runLimits{}

// begin starts a run with no limit known, and end stops keeping them.
func (l *runLimits) begin() { l.set(true) }
func (l *runLimits) end()   { l.set(false) }

func (l *runLimits) set(armed bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.armed, l.wait, l.spent = armed, map[string]bool{}, map[string]bool{}
}

func allowanceOf(req *http.Request) string {
	kind := "rest"
	if req.URL.Path == "/graphql" {
		kind = "graphql"
	}
	return kind + " " + req.URL.Host + " " + req.Header.Get("Authorization")
}

// answer is the forge's refusal of a request that is not sent, or nil to send it.
func (l *runLimits) answer(req *http.Request) *http.Response {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case !l.armed:
	case l.wait[req.URL.Host]:
		return refusalOf(req, http.StatusTooManyRequests, "not sent: the forge told this run to wait")
	case l.spent[allowanceOf(req)]:
		return refusalOf(req, http.StatusForbidden, "API rate limit exceeded, as the forge told this run before; not sent")
	}
	return nil
}

func refusalOf(req *http.Request, status int, message string) *http.Response {
	if req.Body != nil {
		_ = req.Body.Close()
	}
	body := fmt.Sprintf(`{"message":%q}`, message)
	return &http.Response{
		Status: fmt.Sprintf("%d %s", status, http.StatusText(status)), StatusCode: status,
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{"Content-Type": {"application/json"}},
		Body:   io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: req,
	}
}

// hear keeps the limit that an answer names. The answer's body stays what it was.
func (l *runLimits) hear(req *http.Request, resp *http.Response) {
	l.mu.Lock()
	armed := l.armed
	l.mu.Unlock()
	refused := resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests
	if !armed || !refused && (resp.StatusCode != http.StatusOK || req.URL.Path != "/graphql") {
		return
	}
	hit, wait := limitIn(resp.StatusCode, resp.Header, peekBody(req, resp))
	l.mu.Lock()
	defer l.mu.Unlock()
	if wait {
		l.wait[req.URL.Host] = true
	} else if hit {
		l.spent[allowanceOf(req)] = true
	}
}

// peekBody reads an answer's body and puts one in its place that reads the same, with the same error
// at the same point. It is nil for a body that is cut off or longer than any reader here takes.
func peekBody(req *http.Request, resp *http.Response) []byte {
	buf, err := deskkit.ReadCappedForgeBody(resp.Body, req.Method+" "+req.URL.Path)
	if err != nil {
		resp.Body = readCloser{io.MultiReader(bytes.NewReader(buf), errReader{err}), resp.Body}
		return nil
	}
	resp.Body = readCloser{bytes.NewReader(buf), resp.Body}
	return buf
}

// limitIn reports whether an answer names a limit, and whether it is the word to wait. Retry-After
// decides before the words do. Every error in the answer counts, and the word to wait goes before an
// allowance, wherever it stands.
func limitIn(status int, h http.Header, body []byte) (hit, wait bool) {
	type said struct{ Type, Message string }
	var in struct {
		Message string
		Errors  []json.RawMessage
	}
	if status != http.StatusOK || bytes.Contains(body, []byte(`"errors"`)) || bytes.Contains(body, []byte(`"message"`)) {
		_ = json.Unmarshal(body, &in) // what does not parse names no limit
	}
	all := []said{{Message: in.Message}}
	for _, raw := range in.Errors {
		var e said
		if json.Unmarshal(raw, &e) == nil {
			all = append(all, e)
		}
	}
	if status != http.StatusOK && len(in.Errors) == 0 && in.Message == "" {
		all[0].Message = string(body) // not JSON, as a gateway answers
	}
	allowance := false
	for _, e := range all {
		switch h, w := deskkit.LimitIn(errors.New(strings.TrimSpace(e.Type + " " + e.Message))); {
		case w:
			return true, true
		case h:
			allowance = true
		}
	}
	retryAfter := h.Get("Retry-After") != ""
	if allowance {
		return true, retryAfter
	}
	told := status == http.StatusTooManyRequests || status == http.StatusForbidden && retryAfter
	return told, told
}

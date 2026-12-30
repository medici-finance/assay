package deskkit

import (
	"fmt"
	"net/http"
	"regexp"
)

func answeredForAnother(path string, number int) error {
	return Unverifiable(fmt.Sprintf("could-not-check: GET %s: the forge answered for number %d", path, number), nil)
}

// sameItemTransport refuses a redirect that leads from an issue or a change to another one. The
// forge sends a request for an issue that was moved on to its new repository, and every answer from
// there would be taken for the item that was asked for. A repository that only got a new name still
// answers.
type sameItemTransport struct{ next http.RoundTripper }

// itemPathRe: what stands before the item, and the item with whatever is asked of it.
var itemPathRe = regexp.MustCompile(`^(.*/(?:repos/[^/]+/[^/]+|repositories/[0-9]+))(/(?:issues|pulls)/[0-9]+(?:/.*)?)$`)

func (s sameItemTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Response == nil {
		return s.next.RoundTrip(req)
	}
	from := req.Response.Request
	if from == nil {
		return nil, Unverifiable(fmt.Sprintf("could-not-check: %s %s: a redirect that does not say where it came from", req.Method, req.URL.Path), nil)
	}
	asked := itemPathRe.FindStringSubmatch(from.URL.EscapedPath())
	if asked == nil {
		return s.next.RoundTrip(req)
	}
	sent := itemPathRe.FindStringSubmatch(req.URL.EscapedPath())
	if from.URL.Host == req.URL.Host && sent != nil && sent[2] == asked[2] {
		now, err := s.renamedTo(req, from, asked[1])
		if err != nil {
			return nil, err
		}
		if now == sent[1] {
			return s.next.RoundTrip(req)
		}
	}
	return nil, Unverifiable(fmt.Sprintf("could-not-check: %s %s: the forge answers for %s, which is not what was asked; the item was moved",
		from.Method, from.URL.Path, req.URL.Path), nil)
}

// renamedTo is where the forge sends a request for the repository itself, "" when it stays.
func (s sameItemTransport) renamedTo(req, from *http.Request, repo string) (string, error) {
	at := *from.URL
	at.Path, at.RawPath, at.RawQuery = repo, "", ""
	ask, err := http.NewRequestWithContext(req.Context(), http.MethodGet, at.String(), nil)
	if err != nil {
		return "", err
	}
	ask.Header.Set("Authorization", from.Header.Get("Authorization"))
	ask.Header.Set("Accept", from.Header.Get("Accept"))
	res, err := s.next.RoundTrip(ask)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	if _, err := ReadCappedForgeBody(res.Body, "GET "+repo); err != nil {
		return "", err
	}
	to, err := res.Location()
	if err != nil || to.Host != from.URL.Host {
		return "", nil
	}
	return to.EscapedPath(), nil
}

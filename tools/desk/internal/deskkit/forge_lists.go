package deskkit

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// listRead counts what the pages of one GitLab list held, and knows whether the last one was read.
type listRead struct {
	got   int64
	whole bool
}

// cut is the answer of a reader that stops at its own bound of pages.
func cut(whole bool) error {
	if whole {
		return nil
	}
	return Unverifiable("could-not-check: a list has more pages than one read takes, so what was read is not all of it", nil)
}

// ends reports whether the page just read, with n of at most per entries, was the last one. That
// the list is whole must be said: by a header without a next page, or else by a page that is not
// full, and by the total where there is one. A list that is only silent is not read to its end.
func (l *listRead) ends(resp *gitlab.Response, n, per int) (bool, error) {
	l.got += int64(n)
	if resp == nil || resp.Response == nil {
		return false, Unverifiable("could-not-check: a page of a GitLab list came without its headers", nil)
	}
	_, said := resp.Header["X-Next-Page"]
	switch {
	case resp.NextPage != 0:
		return false, nil
	case !said && n >= per, resp.TotalItems > l.got:
		return false, Unverifiable("could-not-check: GitLab did not give a list to its end; read it again", nil)
	}
	l.whole = true
	return true, nil
}

// onlyPage is for a reader that takes one page: nothing may follow it.
func onlyPage(resp *gitlab.Response, n, per int) error {
	last, err := new(listRead).ends(resp, n, per)
	if err != nil {
		return err
	}
	return cut(last)
}

// goesOn is the same question for GitHub. It names a next page and no total, and a full page
// without that name is followed by one more read, which is empty when the list has ended.
func goesOn(h http.Header, n, per int) bool { return hasNextLink(h) || n >= per }

// HasNextPage reports whether a forge's answer names another page, for a reader with its own client.
func HasNextPage(h http.Header) bool { return hasNextLink(h) || h.Get("X-Next-Page") != "" }

// nextCursor is the `after` value of a GitHub answer's `Link: rel="next"`, or "" where it names the
// next page by number alone. Only the value is taken; the address in the header is never followed.
func nextCursor(h http.Header) string {
	for _, v := range h.Values("Link") {
		for _, part := range strings.Split(v, ",") {
			at, rel, _ := strings.Cut(strings.TrimSpace(part), ">")
			if !strings.Contains(rel, `rel="next"`) && !strings.Contains(rel, "rel=next") {
				continue
			}
			if u, err := url.Parse(strings.TrimPrefix(at, "<")); err == nil {
				return u.Query().Get("after")
			}
		}
	}
	return ""
}

func entries(list json.RawMessage) int {
	var each []json.RawMessage
	_ = json.Unmarshal(list, &each) // whoever reads the list says what is wrong with it
	return len(each)
}

func queryInt(q url.Values, key string) int {
	n, _ := strconv.Atoi(q.Get(key))
	return n
}

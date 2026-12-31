package github

import (
	"context"
	"net/url"
	"testing"

	"github.com/medici-finance/assay/forgeread/adapters"
)

type onePage struct {
	body string
	more bool
	got  url.Values
}

func (p *onePage) GetPage(_ context.Context, _, _ string, q url.Values) (adapters.Page, error) {
	p.got = q
	return adapters.Page{Body: []byte(p.body), More: p.more}, nil
}

func TestOpenIssuesPageSaysWhetherTheFilterHeld(t *testing.T) {
	const wanted = `{"number":2,"labels":[{"name":"bug"},{"name":"Help Wanted"}]}`
	for name, tc := range map[string]struct {
		body, label string
		unfiltered  bool
		issues      int
	}{
		"filtered":           {"[" + wanted + "]", "help wanted", false, 1},
		"not filtered":       {"[" + wanted + `,{"number":1,"labels":[]}]`, "help wanted", true, 2},
		"a change tells too": {"[" + wanted + `,{"number":1,"labels":[],"pull_request":{}}]`, "help wanted", true, 1},
		"no label asked":     {`[{"number":1,"labels":[]}]`, "", false, 1},
		"nothing":            {`[]`, "help wanted", false, 0},
	} {
		p := &onePage{body: tc.body, more: true}
		got, err := New(p, nil).OpenIssuesPage(context.Background(), "o/n", tc.label, 3)
		if err != nil || got.Unfiltered != tc.unfiltered || len(got.Issues) != tc.issues || !got.More {
			t.Errorf("%s: %+v %v", name, got, err)
		}
		if p.got.Get("labels") != tc.label || p.got.Has("labels") != (tc.label != "") || p.got.Get("page") != "3" || p.got.Get("state") != "open" {
			t.Errorf("%s asked %v", name, p.got)
		}
	}
	if _, err := New(&onePage{body: `{`}, nil).OpenIssuesPage(context.Background(), "o/n", "x", 1); err == nil {
		t.Error("a page that does not parse is no error")
	}
}

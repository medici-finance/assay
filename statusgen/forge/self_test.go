package forge

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestSelf(t *testing.T) {
	answer := func(self string) string {
		return `{"schema":1,"kind":"self","repos":[{"repo":"O/r","self":` + self + `}],"partial":[]}`
	}
	bot := `{"login":"verify-app[bot]","id":7,"type":"Bot"}`
	for name, c := range map[string]struct {
		body string
		err  error
		want fact.Actor
	}{
		"an app":             {answer(bot), nil, fact.Actor{Login: "verify-app[bot]", UID: 7, Kind: "app"}},
		"a person":           {answer(`{"login":"ann","id":5,"type":"User"}`), nil, fact.Actor{Login: "ann", UID: 5, Kind: "human"}},
		"no read verb":       {"", errors.New("not installed"), fact.Actor{}},
		"no id":              {answer(`{"login":"ann","type":"User"}`), nil, fact.Actor{}},
		"no login":           {answer(`{"id":5,"type":"User"}`), nil, fact.Actor{}},
		"neither kind":       {answer(`{"login":"ann","id":5,"type":"Organization"}`), nil, fact.Actor{}},
		"no answer":          {answer("null"), nil, fact.Actor{}},
		"another repository": {`{"schema":1,"repos":[{"repo":"o/x","self":` + bot + `}]}`, nil, fact.Actor{}},
		"two answers":        {`{"schema":1,"repos":[{"repo":"o/r","self":` + bot + `},{"repo":"o/r","self":` + bot + `}]}`, nil, fact.Actor{}},
		"unreadable":         {`{"schema":1,"repos":[{"repo":"o/r","self":` + bot + `}],"partial":[{"repo":"o/r","reason":"HTTP 401"}]}`, nil, fact.Actor{}},
		"another schema":     {`{"schema":2,"repos":[{"repo":"o/r","self":` + bot + `}]}`, nil, fact.Actor{}},
		"no json":            {"ann", nil, fact.Actor{}},
	} {
		var asked []string
		got, err := Self(context.Background(), "o/r", func(_ context.Context, name string, args ...string) ([]byte, error) {
			asked = append([]string{name}, args...)
			return []byte(c.body), c.err
		})
		if got != c.want || (err == nil) != (c.want != fact.Actor{}) || !slices.Equal(asked, []string{"deskread", "self", "--repo", "o/r"}) {
			t.Errorf("%s: %+v %v, asked %q", name, got, err, asked)
		}
	}
}

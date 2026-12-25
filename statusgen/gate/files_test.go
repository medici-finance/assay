package gate

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A merge that names the brief and changes something else finishes nothing by itself.
func TestADeliveryIsOnAFileOfTheBrief(t *testing.T) {
	for name, c := range map[string]struct {
		files   []string
		changes []string
		code    string
	}{
		"the file":                    {[]string{"a/x.go"}, []string{"a/x.go"}, ""},
		"another file":                {[]string{"a/x.go"}, []string{"b/x.go"}, "files-untouched"},
		"one of two":                  {[]string{"a/x.go", "b/x.go"}, []string{"b/x.go", "c"}, ""},
		"a folder":                    {[]string{"a/"}, []string{"a/b/x.go"}, ""},
		"a folder without a slash":    {[]string{"a"}, []string{"a/b/x.go"}, ""},
		"a name that starts the same": {[]string{"a"}, []string{"ab/x.go"}, "files-untouched"},
		"a pattern":                   {[]string{"a/*_test.go"}, []string{"a/x_test.go"}, ""},
		"a pattern over folders":      {[]string{"a/**"}, []string{"a/b/c/x.go"}, ""},
		"by the name of this one":     {[]string{"../app/a/x.go", "./b"}, []string{"a/x.go"}, ""},
		"of another repository":       {[]string{"../far/a/x.go"}, []string{"a/x.go"}, "files-untouched"},
		"everything":                  {[]string{"."}, []string{"a/x.go"}, "files-untouched"},
		"nothing that can be read":    {[]string{"{a,b}/x.go"}, []string{"a/x.go"}, "files-untouched"},
		"only a page of the board":    {[]string{"docs/streams/x/README.md"}, []string{"docs/streams/x/README.md", "b/x.go"}, "files-untouched"},
		"a design record":             {[]string{"docs/streams/decisions/DR-1.md"}, []string{"docs/streams/decisions/DR-1.md", "b/x.go"}, ""},
		"it names no file":            {nil, []string{"b/x.go"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("01", func(b *tree.Brief) { b.Files = c.files })
			m := w.deliver(b, builder)
			m.Files = c.changes
			w.review(b, reviewer)
			w.pass(b)
			if c.code == "" {
				allowed(t, w, b.ID, fact.Done)
				return
			}
			allowed(t, w, b.ID, fact.Verified)
			refused(t, w, b.ID, fact.Done, c.code)
			second := w.deliver(b, builder) // of two deliveries one is enough
			second.Files = []string{"a/x.go", "a/b"}
			w.review(b, reviewer)
			w.pass(b)
			b.Files = []string{"a/x.go"}
			allowed(t, w, b.ID, fact.Done)
		})
	}
}

func TestAPersonSignsWorkOnOtherFiles(t *testing.T) {
	for _, gate := range []string{"human", "model"} {
		w := newWorld()
		b := w.brief("01", func(b *tree.Brief) { b.Gate, b.Files = gate, []string{"a/x.go"} })
		w.say(b, ada, "approve x/01 design")
		w.deliver(b, builder).Files = []string{"b/x.go"}
		w.review(b, reviewer)
		w.pass(b)
		if got := has(Decide(w.Tree, b.ID, fact.Done).Reasons, "files-untouched"); got != (gate == "model") {
			t.Errorf("%s, before anybody signed: %v", gate, got)
		}
		w.say(b, ada, "approve x/01 delivery")
		allowed(t, w, b.ID, fact.Done)
	}
}

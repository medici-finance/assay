package forge

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// regression: #10475
func TestDifferComparesAnswers(t *testing.T) {
	const list = `{"schema":1,"repos":[{"repo":"acme/app","changes":[{"number":7,"state":"merged","updatedAt":"2030-01-02"},{"number":3,"state":"merged","updatedAt":"2030-01-01"}]}],"usage":{"requests":2}}`
	const comment = `{"schema":1,"items":[{"number":5,"comments":[{"databaseId":9007199254740993,"updatedAt":"2030-01-01"}]}]}`
	broken := errors.New("deskread comments: exit status 6: no route")
	for name, c := range map[string]struct {
		kind, was, now  string
		failed, fails   error
		changed, unread bool
	}{
		"nothing":                 {kind: "changes", was: list, now: list},
		"the cost":                {kind: "changes", was: list, now: strings.Replace(list, `"requests":2`, `"requests":3`, 1)},
		"when one last moved":     {kind: "changes", was: list, now: `{"schema":1,"repos":[{"repo":"acme/app","changes":[{"number":3,"state":"merged","updatedAt":"2030-01-09"},{"number":7,"state":"merged","updatedAt":"2030-01-02"}]}]}`},
		"one more":                {kind: "changes", was: list, now: strings.Replace(list, `{"number":3`, `{"number":4},{"number":3`, 1), changed: true},
		"a comment was edited":    {kind: "comments", was: comment, now: strings.Replace(comment, "01-01", "01-02", 1), changed: true},
		"a number beyond floats":  {kind: "comments", was: comment, now: strings.Replace(comment, "0993", "0992", 1), changed: true},
		"it cannot be read now":   {kind: "comments", was: comment, fails: broken, unread: true},
		"it was not read either":  {kind: "comments", failed: broken, fails: broken},
		"it can be read now":      {kind: "comments", failed: broken, now: comment, changed: true},
		"it fails in another way": {kind: "comments", failed: broken, fails: errors.New("refused"), unread: true},
		"only a part is there":    {kind: "comments", was: comment, now: `{"schema":1,"items":[],"partial":[{"number":5}]}`, unread: true},
		"it is no JSON":           {kind: "comments", was: comment, now: "<html>", unread: true},
	} {
		var r Receipt
		r.add(t.Context(), "deskread", []string{c.kind, "--repo", "acme/app"}, []byte(c.was), c.failed)
		was, err := r.Reads()
		if err != nil {
			t.Fatal(err)
		}
		changed, unread := Differ(t.Context(), was, func(_ context.Context, _ string, args ...string) ([]byte, error) {
			if !slices.Equal(args, was[0].Args) {
				t.Errorf("%s: another read: %v", name, args)
			}
			return []byte(c.now), c.fails
		})
		if (len(changed) > 0) != c.changed || (len(unread) > 0) != c.unread {
			t.Errorf("%s: changed %v, unread %v", name, changed, unread)
		}
	}
}

// regression: #10475
func TestReceiptOfOtherPrograms(t *testing.T) {
	var r Receipt
	r.add(t.Context(), "curl", []string{"x"}, nil, nil)
	if _, err := r.Reads(); err == nil {
		t.Error("nobody can compare what another program said")
	}
	stopped, stop := context.WithCancel(t.Context())
	stop()
	r = Receipt{}
	r.add(stopped, "deskread", []string{"comments"}, nil, context.Canceled)
	if _, err := r.Reads(); err == nil {
		t.Error("a read that was stopped has no answer")
	}
	read := []Read{{Args: []string{"comments"}, Digest: digestOf("comments", nil, context.Canceled), Failed: true}}
	if _, unread := Differ(stopped, read, func(context.Context, string, ...string) ([]byte, error) { return nil, context.Canceled }); len(unread) == 0 {
		t.Error("a check that was stopped found nothing changed")
	}
	if _, unread := Differ(t.Context(), []Read{{}}, nil); len(unread) == 0 {
		t.Error("a read without a name counts as unchanged")
	}
}

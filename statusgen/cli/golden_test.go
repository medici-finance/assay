package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// The program reads from the page of a stream that it allows one at a time. It offers one of its
// briefs, none while a branch works on one, and none when nobody could read the branches.
func TestOneAtATimeThroughTheProgram(t *testing.T) {
	r := newRepo(t)
	none := "depends: []\n"
	r.streams(map[string]string{"serial": "P0", "plain": "P2"}, map[string][]string{"serial": {none, none}, "plain": {none, none}})
	const page = "docs/streams/serial/README.md"
	free := r.read(page)
	r.write(page, strings.Replace(free, "priority: P0\n", "priority: P0\nmax-concurrent: 1\n", 1))
	if r.read(page) == free {
		t.Fatal("the page of the stream did not change")
	}
	r.commit(worker, "two streams")

	type queue struct {
		Rows    []struct{ Brief, Stream string }
		Known   bool     `json:"claimsKnown"`
		Unknown []string `json:"serializedUnknown"`
	}
	read := func(out string) (q queue, of func(string) []string) {
		t.Helper()
		if err := json.Unmarshal([]byte(out), &q); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return q, func(stream string) (ids []string) {
			for _, row := range q.Rows {
				if strings.HasPrefix(row.Brief, stream+"/") {
					ids = append(ids, row.Brief)
				}
			}
			return ids
		}
	}
	ask := func() (queue, func(string) []string) {
		t.Helper()
		code, out, errs := r.run("queue", "--json")
		if code != Yes {
			t.Fatalf("exit %d: %s", code, errs)
		}
		return read(out)
	}
	both := []string{"plain/01", "plain/02"}

	q, of := ask()
	if got := of("serial"); !q.Known || !slices.Equal(got, []string{"serial/01"}) || !slices.Equal(of("plain"), both) {
		t.Errorf("nothing under way: %+v", q)
	}
	if code, out, errs := r.run("lint", "--json"); strings.Contains(out+errs, "max-concurrent") {
		t.Errorf("lint, exit %d: %s%s", code, out, errs)
	}

	r.git("branch", "fix/serial-01-in-flight")
	q, of = ask()
	if !q.Known || len(of("serial")) != 0 || !slices.Equal(of("plain"), both) {
		t.Errorf("one under way: %+v", q)
	}
	r.git("branch", "-D", "fix/serial-01-in-flight")

	out, raw := r.asRole("exit 5")
	q, of = read(out)
	if raw || q.Known || len(of("serial")) != 0 || !slices.Equal(of("plain"), both) || !slices.Equal(q.Unknown, []string{"serial/01", "serial/02"}) {
		t.Errorf("not read, raw git %t: %+v", raw, q)
	}
}

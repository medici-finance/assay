package forgereads

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const files = "/repos/o/r/pulls/1/files"

// hold makes the forge look at paths that end in what only when it is let go, and say so on in.
func (f *forge) hold(what string) (in chan bool, release chan bool) {
	in, release = make(chan bool, 100), make(chan bool)
	f.set(func() {
		f.answer = func(w http.ResponseWriter, r *http.Request) bool {
			if !strings.HasSuffix(r.URL.Path, what) {
				return false
			}
			in <- true
			<-release
			f.mu.Lock()
			v := f.version[r.URL.Path]
			f.mu.Unlock()
			io.WriteString(w, `{"data":{"path":"`+r.URL.Path+`"},"v":`+string(rune('0'+v))+`}`)
			return true
		}
	})
	return in, release
}

func (p *program) ask(path string) string {
	if path == "/graphql" {
		_, body, err := p.do("POST", path, snapshot("o"))
		if err != nil {
			p.h.t.Error(err)
		}
		return body
	}
	return p.get(path)
}

// The forge may look at any moment until its answer is here. So what another program read while a
// listing was under way can be from before a push that the listing shows, and is not taken after it,
// by the program that read the listing or by one that joined it.
func TestNothingFromBeforeTheEndOfAnAnswer(t *testing.T) {
	for n, first := range []string{"/graphql", "/repos/o/r/pulls", pull, "/graphql", "/repos/o/r/pulls", pull} {
		h := newHost(t)
		in, release := h.forge.hold(first)
		other, b, joiner := h.program("app1-a", true), h.program("app1-a", true), h.program("app1-a", true)
		got := make(chan string, 2)
		go func() { got <- b.ask(first) }()
		<-in
		go func() { got <- joiner.ask(first) }()
		time.Sleep(5 * time.Millisecond)
		other.get(files)
		h.forge.set(func() { h.forge.version[first], h.forge.version[files] = 1, 1 }) // the push
		close(release)
		for range 2 {
			if s := <-got; !strings.Contains(s, `"v":1`) {
				t.Fatal(s)
			}
		}
		if joiner.p.Counters().Hit != 1 {
			t.Errorf("%s was not joined", first)
		}
		reader := []*program{b, joiner}[n/3] // one of them: the other would only take what this one read
		if s := reader.get(files); !strings.Contains(s, `"v":1`) {
			t.Errorf("%d: %s said version 1, and the files read after it are from before the push: %s", n, first, s)
		}
	}
}

// A read is held to what the program had when it began, as one sent then would have been: reads
// side by side are still joined.
func TestReadsSideBySideAreJoined(t *testing.T) {
	h := newHost(t)
	in, release := h.forge.hold("/pulls/1/files")
	other, b := h.program("app1-a", true), h.program("app1-a", true)
	done := make(chan bool, 2)
	go func() { other.get(files); done <- true }()
	<-in
	go func() { b.get(files); done <- true }()
	time.Sleep(20 * time.Millisecond) // b waits for the other
	b.get(pull + "/reviews")
	close(release)
	<-done
	<-done
	if c := b.p.Counters(); c.Hit != 1 || c.WaitShared != 1 {
		t.Errorf("%+v", c)
	}
}

// Whatever the forge answered, the command holds it: a snapshot with an error for one item, a 404,
// an answer too big to keep, one this layer passes on.
func TestEveryAnswerHoldsLaterReads(t *testing.T) {
	big := `"` + strings.Repeat("x", BodyMax) + `"`
	list := "/repos/o/r/pulls"
	for name, tc := range map[string]struct {
		method, path, body, header string
		code                       int
		answer, then               string
	}{
		"partial snapshot": {method: "POST", path: "/graphql", body: snapshot("o"), code: 200,
			answer: `{"data":{"a0":{"head":"new"},"a1":null},"errors":[{"type":"NOT_FOUND","path":["a1"]}]}`, then: files},
		"partial snapshot at the limit": {method: "POST", path: "/graphql", body: snapshot("o"), code: 200,
			answer: `{"data":{"a0":{"head":"new"},"a1":null},"errors":[{"type":"RATE_LIMITED","path":["a1"]}]}`, then: files},
		"404":            {method: "GET", path: "/repos/o/r/pulls/9", code: 404, answer: `{}`, then: list},
		"403":            {method: "GET", path: "/repos/o/r/pulls/9", code: 403, answer: `{"message":"Resource not accessible"}`, then: list},
		"big":            {method: "GET", path: list, code: 200, answer: big, then: files},
		"not JSON":       {method: "GET", path: list, code: 200, answer: `diff --git`, then: files},
		"a part":         {method: "GET", path: list, header: "Range", code: 206, answer: `[`, then: files},
		"own conditions": {method: "GET", path: list, header: "If-None-Match", code: 200, answer: `[]`, then: files},
		"the change, then its head's checks": {method: "GET", path: "/repos/o/r/pulls/7", code: 200, answer: `{"head":"new"}`,
			then: "/repos/o/r/commits/" + strings.Repeat("a", 40) + "/check-runs"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			b := h.program("app1-a", true)
			h.program("app1-a", true).get(tc.then)
			h.forge.set(func() {
				h.forge.version[tc.then] = 1
				h.forge.answer = func(w http.ResponseWriter, r *http.Request) bool {
					if r.URL.Path != tc.path {
						return false
					}
					w.WriteHeader(tc.code)
					io.WriteString(w, tc.answer)
					return true
				}
			})
			req, _ := http.NewRequest(tc.method, h.forge.URL+tc.path, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "token app1-a")
			if tc.header != "" {
				req.Header.Set(tc.header, "x")
			}
			resp, err := b.c.Do(req)
			if err != nil || resp.StatusCode != tc.code {
				t.Fatal(resp, err)
			}
			defer resp.Body.Close() // its status alone says something already
			if s := b.get(tc.then); !strings.Contains(s, `"v":1`) {
				t.Errorf("read after it and from before it: %s", s)
			}
		})
	}
}

// A body handed on while it still comes ends only when its reader is done with it.
func TestStreamedAnswerEndsAtItsClose(t *testing.T) {
	list := "/repos/o/r/pulls"
	for _, header := range []string{"", "Range"} {
		h := newHost(t)
		b, other := h.program("app1-a", true), h.program("app1-a", true)
		h.forge.set(func() {
			h.forge.answer = func(w http.ResponseWriter, r *http.Request) bool {
				if r.URL.Path == list {
					io.WriteString(w, `"`+strings.Repeat("x", BodyMax+10)+`"`)
				}
				return r.URL.Path == list
			}
		})
		req, _ := http.NewRequest("GET", h.forge.URL+list, nil)
		req.Header.Set("Authorization", "token app1-a")
		if header != "" {
			req.Header.Set(header, "x")
		}
		resp, err := b.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		other.get(files)
		h.forge.set(func() { h.forge.version[files] = 1 })
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if s := b.get(files); !strings.Contains(s, `"v":1`) {
			t.Errorf("%q: %s", header, s)
		}
	}
}

// A failure says nothing about what the forge holds: it is passed on though its attempt began
// before an answer the reader has, when it came after it.
func TestFailureAfterAnAnswerIsPassedOn(t *testing.T) {
	h := newHost(t)
	in, release := make(chan bool, 10), make(chan bool)
	h.forge.set(func() {
		h.forge.answer = func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path != files {
				return false
			}
			in <- true
			<-release
			w.WriteHeader(502)
			return true
		}
	})
	other, b := h.program("app1-a", true), h.program("app1-a", true)
	done := make(chan bool)
	go func() { other.do("GET", files, ""); close(done) }()
	<-in
	b.get(pull)
	go func() {
		for b.p.Counters().Lookup < 2 {
			time.Sleep(time.Millisecond)
		}
		time.Sleep(20 * time.Millisecond)
		close(release)
	}()
	if code, _, err := b.do("GET", files, ""); code != 502 || err != nil {
		t.Error(code, err)
	}
	<-done
	h.wantSent("the outage both met, and b's change", 2)
}

// One wait that ran out is enough: whoever holds that lock may hold more, and must not cost the
// command a wait for each.
func TestStuckProgramCostsOneWait(t *testing.T) {
	h := newHost(t)
	b := h.program("app1-a", true)
	paths := []string{pull, files, pull + "/reviews", pull + "/comments"}
	h.program("app1-a", true).get(paths[0]) // makes the directory
	for _, p := range paths {
		req, _ := http.NewRequest("GET", h.forge.URL+p, nil)
		req.Header.Set("Authorization", "token app1-a")
		req.Header.Set("Accept", "application/vnd.github+json")
		r := &read{Transport: b.c.Transport.(*Transport), question: ask(req), req: req, root: h.root, accept: req.Header.Get("Accept")}
		r.identify()
		_ = os.Remove(r.path)
		if h.locks.try(must(os.OpenFile(r.path+".lock", os.O_CREATE|os.O_RDWR, 0o600))) != nil {
			t.Fatal("not held")
		}
	}
	h.forge.sent()
	began := time.Now()
	side := make(chan time.Duration)
	go func() { // no deadline of its own: alone it would wait for waitMax
		b.with(context.Background(), "GET", paths[1], "")
		side <- time.Since(began)
	}()
	for _, p := range []string{paths[0], paths[2], paths[3]} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		if code, _, err := b.with(ctx, "GET", p, ""); code != 200 || err != nil {
			t.Error(p, code, err)
		}
		cancel()
	}
	if took := time.Since(began); took > 900*time.Millisecond {
		t.Errorf("three reads behind a stuck program took %v", took)
	}
	if took := <-side; took > 2*time.Second {
		t.Errorf("a read beside them waited %v", took)
	}
	h.wantSent("each asked for itself", 4)
}

// A document that names its fragments first is a query like any other, and only when it reads.
func TestFragmentFirstIsAQuery(t *testing.T) {
	doc := `{"query":"fragment item on Issue{number} query($owner:String!,$name:String!){repository(owner:$owner,name:$name){a:issue(number:1){...item}}}","variables":{"owner":"o","name":"r"}}`
	h := newHost(t)
	ps := []*program{h.program("app1-a", true), h.program("app1-a", true), h.program("app1-a", true)}
	ps[0].get("/repos/o/r/issues/9")
	for _, p := range ps {
		if code, _, err := p.do("POST", "/graphql", doc); code != 200 || err != nil {
			t.Fatal(code, err)
		}
	}
	h.wantSent("three that ask the same", 2)
	h.program("app1-a", true).do("POST", "/graphql", strings.Replace(doc, "query(", "mutation(", 1))
	if logs, _ := filepath.Glob(filepath.Join(h.root, "writes", "[0-9a-f]*")); len(logs) == 0 {
		t.Error("a mutation behind a fragment was not a write")
	}
}

// What nobody uses goes, also when nobody reads anything else about its repository.
func TestPruneReachesEveryRepository(t *testing.T) {
	h := newHost(t)
	secret := filepath.Join(h.root, "http", "o__secret")
	h.program("app1-a", true).get("/repos/o/secret/pulls/1")
	age := func(by time.Duration) {
		at := time.Now().Add(-by)
		_ = filepath.WalkDir(h.root, func(p string, _ os.DirEntry, _ error) error { return os.Chtimes(p, at, at) })
	}
	age(6 * 24 * time.Hour)
	h.program("app1-a", true).get(pull)
	if left, _ := filepath.Glob(filepath.Join(secret, "*"+restSuffix)); len(left) != 1 {
		t.Error("gone within the week")
	}
	age(8 * 24 * time.Hour)
	h.program("app1-a", true).get(pull)
	if _, err := os.Stat(secret); !os.IsNotExist(err) {
		left, _ := filepath.Glob(filepath.Join(secret, "*"))
		t.Errorf("a week unused and still there: %v %v", left, err)
	}
}

// What full ids name does not change: it is taken after any answer and holds none back. By a branch
// name it is like the rest of the repository.
func TestFixedContentStandsOutsideTheOrder(t *testing.T) {
	one, two := strings.Repeat("1", 40), strings.Repeat("2", 40)
	object := func(vars string) string {
		return `{"query":"query($owner:String!,$name:String!,$rev:String!){x}","variables":{"owner":"o","name":"r",` + vars + `}}`
	}
	for _, tc := range []struct {
		path, body string
		fixed      bool
	}{
		{"/repos/o/r/contents/a/b.yml?ref=" + one, "", true},
		{"/repos/o/r/compare/" + one + "..." + two + "?per_page=100", "", true},
		{"/repos/o/r/git/trees/" + one + "?recursive=1", "", true},
		{"/repos/o/r/commits/" + one, "", true},
		{"/repos/o/r/commits/main", "", false},
		{"/graphql", object(`"rev":"` + one + `","expr":"` + one + `:docs"`), true},
		{"/graphql", object(`"rev":"` + one + `","file":"a"`), true},
		{"/repos/o/r/contents/a/b.yml?ref=main", "", false},
		{"/repos/o/r/contents/a/b.yml", "", false},
		{"/repos/o/r/compare/" + one + "...main", "", false},
		{"/repos/o/r/git/ref/heads/" + one, "", false},
		{"/graphql", object(`"rev":"main","file":"a"`), false},
		{"/graphql", object(`"rev":"` + one + `","expr":"main:docs"`), false},
		{"/graphql", object(`"rev":"` + one + `","branch":"main"`), false},
	} {
		h := newHost(t)
		b, other := h.program("app1-a", true), h.program("app1-a", true)
		read := func(p *program) {
			method := "GET"
			if tc.body != "" {
				method = "POST"
			}
			if code, _, err := p.do(method, tc.path, tc.body); code != 200 || err != nil {
				t.Fatal(code, err)
			}
		}
		other.get(pull)
		read(other)
		b.get("/repos/o/r/pulls") // from here on b is held to it
		h.forge.sent()
		read(b)
		b.get("/repos/o/r/issues/5")
		want := 2
		if tc.fixed {
			want = 1
		}
		h.wantSent(tc.path+tc.body+" after a listing", want)
		// And the other way round: a read of it does not hold back what was there before.
		c, d := h.program("app1-a", true), h.program("app1-a", true)
		d.get(pull)
		read(c)
		h.forge.sent()
		c.get(pull)
		h.wantSent(pull+" after "+tc.path+tc.body, want-1)
	}
}

// The checks of a commit are held to the changes read before them, and hold back none after: a sweep
// that reads the checks of one change still joins what others read of the next.
func TestChecksHoldBackNoChange(t *testing.T) {
	h := newHost(t)
	b, other := h.program("app1-a", true), h.program("app1-a", true)
	other.get(pull)
	b.get("/repos/o/r/commits/" + strings.Repeat("a", 40) + "/check-runs")
	b.get(pull)
	h.wantSent("a change after another's checks", 2)
}

package runner

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// wire stands where the way out of the machine is. It lets nothing through and notes who was asked for.
func wire(t *testing.T) (address string, asked func() string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	var mu sync.Mutex
	var seen []string
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadString('\n')
			mu.Lock()
			seen = append(seen, strings.TrimSpace(line))
			mu.Unlock()
			_ = c.Close()
		}
	}()
	return "http://" + l.Addr().String(), func() string { mu.Lock(); defer mu.Unlock(); return strings.Join(seen, "\n") }
}

// hub is what github.com says to a question without a login; "" is that it cannot be reached.
type hub string

func (a hub) RoundTrip(r *http.Request) (*http.Response, error) {
	if a == "" || r.Header.Get("Authorization") != "" || r.URL.String() != "https://api.github.com/repos/medici-finance/assay" {
		return nil, errors.New("not reached")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(a)))}, nil
}

const (
	sums = "golang.org/x/none v0.1.0 h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\ngolang.org/x/none v0.1.0/go.mod h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\n"
	pub  = "module example.test/m\ngo 1.21\nrequire golang.org/x/none v0.1.0\n"
)

// The names of private modules stay here: whatever way a go.mod or go.sum brings one in, Go is not
// even started for the download, so neither the proxy nor the checksum database hears of it.
func TestPrivateModulesAreNotAskedFor(t *testing.T) {
	sum := func(path string) string { return strings.ReplaceAll(sums, "golang.org/x/none", path) }
	tool := map[string]string{"go.mod": pub + "require " + assay + "/x v0.1.0\n", "go.sum": sums + sum(assay+"/x")}
	const public = hub(`{"id":1321833604,"full_name":"medici-finance/assay","private":false,"visibility":"public","owner":{"id":298844171}}`)
	for name, c := range map[string]struct {
		files  map[string]string
		env    []string
		owners []string // ours when nil
		web    hub      // of github.com about this tool's repository
		asks   bool
	}{
		"public":                       {files: map[string]string{"go.mod": pub, "go.sum": sums}, asks: true},
		"public, others at github":     {files: map[string]string{"go.mod": pub + "require github.com/ourselves/x v1.0.0\n", "go.sum": sums + sum("github.com/ourselves/x")}, asks: true},
		"ours":                         {files: map[string]string{"go.mod": pub + "require github.com/ours/x v1.0.0\n", "go.sum": sums}},
		"ours, in capitals":            {files: map[string]string{"go.mod": pub + "require github.com/OurS/x v1.0.0\n", "go.sum": sums}},
		"ours, below a path":           {files: map[string]string{"go.mod": pub + "require github.com/ours/x/y/v2 v2.0.0\n", "go.sum": sums}},
		"ours, not direct":             {files: map[string]string{"go.mod": pub + "require github.com/ours/x v1.0.0 // indirect\n", "go.sum": sums}},
		"ours, in go.sum only":         {files: map[string]string{"go.mod": pub, "go.sum": sums + sum("github.com/ours/x")}},
		"ours, in place of another":    {files: map[string]string{"go.mod": pub + "replace golang.org/x/none => github.com/ours/none v0.1.0\n", "go.sum": sums}},
		"ours, in place of one unused": {files: map[string]string{"go.mod": pub + "replace golang.org/x/other v1.0.0 => github.com/ours/none v0.1.0\n", "go.sum": sums}},
		"ours, replaced at another version": {files: map[string]string{"go.mod": pub + "require github.com/ours/x v1.0.0\nreplace github.com/ours/x v1.1.0 => ./x\n",
			"go.sum": sums, "x/go.mod": "module github.com/ours/x\n"}},
		"ours, by a folder": {files: map[string]string{"go.mod": pub + "require github.com/ours/x v1.0.0\nreplace github.com/ours/x => ./x\n",
			"go.sum": sums, "x/go.mod": "module github.com/ours/x\n"}, asks: true},
		"ours, needed by that folder": {files: map[string]string{"go.mod": pub + "require github.com/ours/x v1.0.0\nreplace github.com/ours/x => ./x\n",
			"go.sum": sums, "x/go.mod": "module github.com/ours/x\nrequire github.com/ours/deep v1.0.0\n"}},
		"a folder that is not there":     {files: map[string]string{"go.mod": pub + "require github.com/ours/x v1.0.0\nreplace github.com/ours/x => ./x\n", "go.sum": sums}},
		"a folder elsewhere":             {files: map[string]string{"go.mod": pub + "require github.com/ours/x v1.0.0\nreplace github.com/ours/x => ../x\n", "go.sum": sums}},
		"a host nobody knows":            {files: map[string]string{"go.mod": pub + "require git.corp.test/x v1.0.0\n", "go.sum": sums}},
		"a host that looks public":       {files: map[string]string{"go.mod": pub + "require golang.org.corp.test/x v1.0.0\n", "go.sum": sums}},
		"another repository there":       {files: map[string]string{"go.mod": pub + "require gitlab.com/corp/x v1.0.0\n", "go.sum": sums}},
		"ours, at gopkg.in":              {files: map[string]string{"go.mod": pub + "require gopkg.in/ours.v1 v1.0.0\n", "go.sum": sums}, owners: []string{"go-ours"}},
		"another's, at gopkg.in":         {files: map[string]string{"go.mod": pub + "require gopkg.in/ours.v1 v1.0.0\n", "go.sum": sums}, owners: []string{"go-other"}, asks: true},
		"marked private":                 {files: map[string]string{"go.mod": pub, "go.sum": sums}, env: []string{"GOPRIVATE=golang.org/x/*"}},
		"marked beside a narrower":       {files: map[string]string{"go.mod": pub, "go.sum": sums}, env: []string{"GOPRIVATE=golang.org/x", "GONOPROXY=none"}},
		"no direct fetch, other host":    {files: map[string]string{"go.mod": pub, "go.sum": sums}, env: []string{"GOPROXY=direct", "GOSUMDB=off", "GOFLAGS=-insecure", "GOVCS=*:all"}, asks: true},
		"this tool":                      {files: tool, web: public, asks: true},
		"this tool, for its owner":       {files: tool, web: public, owners: []string{"medici-finance"}, asks: true},
		"this tool, marked private":      {files: tool, web: public, env: []string{"GOPRIVATE=github.com/medici-finance"}},
		"this tool, now private":         {files: tool, web: hub(strings.NewReplacer("false", "true", `"public"`, `"private"`).Replace(string(public)))},
		"this tool, another of the name": {files: tool, web: hub(strings.Replace(string(public), "1321833604", "7", 1))},
		"this tool, too long an answer":  {files: tool, web: public + hub(strings.Repeat(" ", 64<<10))},
		"this tool, no answer":           {files: tool},
		"this tool, not bound":           {files: map[string]string{"go.mod": tool["go.mod"], "go.sum": sums + strings.SplitAfter(sum(assay+"/x"), "\n")[1]}, web: public},
		"another of its owner":           {files: map[string]string{"go.mod": pub + "require github.com/medici-finance/assay-other v0.1.0\n", "go.sum": sums}, web: public, owners: []string{"medici-finance"}},
		"nobody's repository":            {files: map[string]string{"go.mod": pub, "go.sum": sums}, owners: []string{}},
		"without go.sum":                 {files: map[string]string{"go.mod": pub}},
		"a go.mod nobody can read":       {files: map[string]string{"go.mod": pub + "require (\n", "go.sum": sums}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			s, err := openSource(t.Context(), r.dir, r.commit(c.files))
			if err != nil {
				t.Fatal(err)
			}
			way, asked := wire(t)
			home := t.TempDir()
			if err := quiet(home); err != nil {
				t.Fatal(err)
			}
			host := append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "HTTPS_PROXY=" + way}, c.env...)
			if c.owners == nil {
				c.owners = []string{"other", "Ours"}
			}
			top := t.TempDir()
			// a module beside the commit's own files, for "a folder elsewhere"
			if err := errors.Join(os.Mkdir(filepath.Join(top, "x"), 0o755), os.WriteFile(filepath.Join(top, "x", "go.mod"), []byte("module github.com/ours/x\n"), 0o644)); err != nil {
				t.Fatal(err)
			}
			f := fetcher{scratch: top, cache: filepath.Join(top, "cache"), host: host, owners: c.owners, web: c.web, done: map[string][]string{}}
			gaps, err := f.fetch(t.Context(), s)
			if err != nil || len(gaps) == 0 {
				t.Fatalf("nothing can be had here: %v %v", gaps, err)
			}
			got := asked()
			if c.asks != (got != "") {
				t.Errorf("%v\nasked for: %q", gaps, got)
			}
			for l := range strings.Lines(got) {
				if l = strings.TrimSpace(l); !strings.HasPrefix(l, "CONNECT proxy.golang.org:443 ") && !strings.HasPrefix(l, "CONNECT sum.golang.org:443 ") {
					t.Errorf("it went elsewhere: %s", l)
				}
			}
		})
	}
}

// A check that needs a module of a host which is not listed never runs, so every module that a
// go.sum of this repository names is at a host that is.
func TestModulesOfThisRepositoryMayBeAskedFor(t *testing.T) {
	read := 0
	err := filepath.WalkDir("../..", func(p string, d os.DirEntry, err error) error {
		switch name := d.Name(); {
		case err != nil:
			return err
		case d.IsDir() && (name == "testdata" || name == "node_modules" || strings.HasPrefix(name, ".") && name != ".."):
			return filepath.SkipDir
		case name != "go.sum":
			return nil
		}
		b, err := os.ReadFile(p)
		for l := range strings.Lines(string(b)) {
			module, _, _ := strings.Cut(l, " ")
			if why := private(module, nil, nil); why != "" {
				t.Errorf("%s names %s: %s", p, module, why)
			}
			read++
		}
		return err
	})
	if err != nil || read == 0 {
		t.Fatalf("%d lines read: %v", read, err)
	}
}

// go env -w is where most people keep it.
func TestPrivatePatternsOfTheGoSettings(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "env")
	if err := errors.Join(quiet(home), os.WriteFile(file, []byte("GOPRIVATE=golang.org/x/none\n"), 0o600)); err != nil {
		t.Fatal(err)
	}
	got, err := privatePatterns(t.Context(), []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "GOENV=" + file})
	if err != nil || private("golang.org/x/none/sub", nil, got) == "" || private("golang.org/x/nonesuch", nil, got) != "" {
		t.Errorf("%v %v", got, err)
	}
}

// With a network, a check's own go command would ask for what it lacks.
func TestACheckWithANetworkGetsItsModulesFirst(t *testing.T) {
	r := newRepo(t)
	commit := r.commit(map[string]string{"go.mod": pub + "require github.com/ours/x v1.0.0\n", "go.sum": sums, "m.go": "package m\n\nimport _ \"github.com/ours/x\"\n"})
	way, asked := wire(t)
	run := testRunner(t, r)
	run.Owners = []string{"ours"}
	run.Host = append(run.Host, "HTTPS_PROXY="+way, "https_proxy="+way, "HTTP_PROXY="+way, "NO_PROXY=", "no_proxy=")
	run.Grant = []string{"network"}
	c := one("1", "host", "go build ./... && echo built")
	c.Needs = []string{"network"}
	got, seen, _ := ask(t, run, commit, c)
	if got.Result != fact.Unknown || got.Exit == nil || got.Sandbox != "none" || asked() != "" {
		t.Errorf("%+v %+v\nasked for: %s", got, seen, asked())
	}
}

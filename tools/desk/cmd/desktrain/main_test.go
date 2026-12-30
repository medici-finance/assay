package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
)

func TestMain(m *testing.M) { os.Exit(gitquiet.Run(m)) }

// station is a clone of assay in which a repair waits, and a forge that answers for it.
type station struct {
	d       deps
	root    string
	runs    string
	check   string
	started map[string]any
	calls   int
	git     func(...string)
	main    string // where main is on the forge
	program string // answers for the standing orders
}

func newStation(t *testing.T) *station {
	t.Helper()
	f := gittest.NewFixture(t)
	git := func(args ...string) {
		if out, err := f.Git(args...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	commit := func(files map[string]string) {
		for p, c := range files {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(f.Dir, p)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(f.Dir, p), []byte(c), 0o644); err != nil {
				t.Fatal(err)
			}
			git("add", "--", p)
		}
		git("commit", "-q", "-m", "x")
	}
	commit(map[string]string{"plugins/assay/.claude-plugin/plugin.json": `{"version": "1.0.2"}`})
	git("tag", "v1.0.1")
	commit(map[string]string{".github/workflows/release.yml": "jobs:\n  smoke-gate:\n"})
	commit(map[string]string{"statusgen/x.go": "x\n", "changelog/x.md": "### Fixed\n- x\n"})

	head, err := f.Git("rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	s := &station{git: git, main: strings.TrimSpace(head), program: filepath.Join(t.TempDir(), "orders-check"), root: f.Dir, runs: "[]", check: `"status": "completed", "conclusion": "success"`}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.calls++
		switch p := r.URL.Path; {
		case strings.HasSuffix(p, "/dispatches"):
			if !strings.HasPrefix(p, "/repos/medici-finance/assay/actions/workflows/release.yml/") {
				t.Errorf("started %s", p)
			}
			_ = json.NewDecoder(r.Body).Decode(&s.started)
			s.runs = `[{"id": 9, "event": "workflow_dispatch", "head_branch": "main", "created_at": "2999-01-01T00:00:00Z", "actor": {"login": "github-actions[bot]"}, "html_url": "https://run/9"}]`
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(p, "/runs"):
			runs := s.runs
			if e := r.URL.Query().Get("event"); s.started == nil {
				runs = strings.ReplaceAll(runs, `{"id"`, `{"event": "`+e+`", "head_branch": "main", "head_repository": {"full_name": "medici-finance/assay"}, "id"`)
				if e != "workflow_dispatch" {
					runs = "[]"
				}
			}
			_, _ = w.Write([]byte(`{"total_count": 1, "workflow_runs": ` + runs + `}`))
		case strings.HasSuffix(p, "/commits/main"):
			_, _ = w.Write([]byte(`{"sha": "` + s.main + `"}`))
		case strings.HasSuffix(p, "/issues"):
			_, _ = w.Write([]byte("[]"))
		case strings.HasSuffix(p, "/check-runs"):
			_, _ = w.Write([]byte(`{"check_runs": [{"name": "build-test", ` + s.check + `, "started_at": "2026-01-01T00:00:00Z", "app": {"slug": "github-actions"}}]}`))
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(deskkit.SetCITokenAPIBaseForTest(srv.URL))
	s.orders(0, "free: medici-finance/assay:release", "")
	s.d = deps{
		token: "ghs_test", now: time.Now().Add(3 * time.Hour),
		get: func(string) ([]byte, error) { return []byte(`{"tag_name": "v1.0.1"}`), nil },
	}
	return s
}

// orders sets what the program that reads the standing orders says.
func (s *station) orders(code int, out, errs string) {
	text := fmt.Sprintf("#!/bin/sh\n[ \"$*\" = \"--root %s medici-finance/assay:release\" ] && [ \"$ORDERS_TOKEN\" = ghs_test ] && [ -z \"$DESKTRAIN_TOKEN\" ] || exit 9\necho '%s'; echo '%s' >&2; exit %d\n", s.root, out, errs, code)
	if out == "" {
		text = strings.Replace(text, "echo ''; ", "", 1)
	}
	if err := os.WriteFile(s.program, []byte(text), 0o755); err != nil { //nolint:gosec // it has to run
		panic(err)
	}
}

func (s *station) start(args ...string) (int, string) {
	var out bytes.Buffer
	code := execute(append([]string{"start", "--orders-check", s.program, "--root", s.root}, args...), &out, &out, s.d)
	return code, out.String()
}

func TestStart(t *testing.T) {
	t.Setenv(tokenEnv, "ghs_test") // the reader of the orders gets its own, and not this one
	s := newStation(t)
	if code, out := s.start("--dry-run"); code != 0 || s.started != nil || !strings.Contains(out, "A release of v1.0.2 is due.") {
		t.Fatalf("dry run: exit %d, started %v, %s", code, s.started, out)
	}
	code, out := s.start()
	inputs, _ := s.started["inputs"].(map[string]any)
	if code != 0 || s.started["ref"] != "main" || len(inputs) != 1 || inputs["version"] != "v1.0.2" || !strings.Contains(out, "https://run/9") {
		t.Fatalf("exit %d, started with %v: %s", code, s.started, out)
	}
}

func TestStartStaysPut(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*station)
		code   int
		want   string
	}{
		"a hold":                       {func(s *station) { s.orders(5, "held until the repair is merged", "") }, 0, "No release: held until the repair is merged"},
		"holds that cannot be read":    {func(s *station) { s.orders(6, "no list", "") }, deskkit.ExitUnverifiable, "no list"},
		"a hold without a reason":      {func(s *station) { s.orders(5, "", "") }, deskkit.ExitUnverifiable, "could not be read"},
		"a reader that says nothing":   {func(s *station) { s.orders(0, "", "") }, deskkit.ExitUnverifiable, "could not be read"},
		"an answer for something else": {func(s *station) { s.orders(0, "free: medici-finance/assay#1", "") }, deskkit.ExitUnverifiable, "could not be read"},
		"free, but the reader failed":  {func(s *station) { s.orders(6, "free: medici-finance/assay:release", "") }, deskkit.ExitUnverifiable, "could not be read"},
		"no reader of the orders":      {func(s *station) { s.program = "/nowhere" }, deskkit.ExitUnverifiable, "could not be read"},
		"the token of a person":        {func(s *station) { s.d.token = "ghp_test" }, deskkit.ExitUnverifiable, "never with that of a person"},
		"red checks": {func(s *station) {
			s.check = `"status": "completed", "conclusion": "failure"`
			s.d.now = s.d.now.Add(48 * time.Hour)
		}, 0, "::error title=Release train::The checks on main have failed."},
		"a run under way": {func(s *station) {
			s.runs = `[{"id": 3, "run_number": 3, "status": "waiting", "created_at": "2026-01-01T00:00:00Z"}]`
		}, 0, "Release run 3 is still going"},
		"an odd run":       {func(s *station) { s.runs = `[{"id": 3}]` }, deskkit.ExitUnverifiable, "without its id"},
		"no release known": {func(s *station) { s.d.get = func(string) ([]byte, error) { return nil, deskkit.ErrNotFound } }, deskkit.ExitUnverifiable, "no latest release"},
		"no wait for the smoke test": {func(s *station) {
			if err := os.WriteFile(filepath.Join(s.root, ".github/workflows/release.yml"), []byte("jobs:\n  release:\n    # smoke-gate\n"), 0o644); err != nil {
				panic(err)
			}
			s.git("commit", "-q", "-a", "-m", "x")
		}, deskkit.ExitUnverifiable, "does not wait for the smoke test"},
		"main has moved on":   {func(s *station) { s.main = strings.Repeat("a", 40) }, 0, "main has moved on"},
		"main cannot be read": {func(s *station) { s.main = "" }, deskkit.ExitUnverifiable, "could not be checked"},
		"no clone":            {func(s *station) { s.root = "/nowhere"; s.orders(0, "free: medici-finance/assay:release", "") }, deskkit.ExitUnverifiable, "/nowhere"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStation(t)
			c.change(s)
			code, out := s.start()
			if s.started != nil || code != c.code || !strings.Contains(out, c.want) {
				t.Errorf("exit %d, started %v: %s", code, s.started, out)
			}
		})
	}
}

func TestCommandLine(t *testing.T) {
	for _, args := range [][]string{{"follow"}, {"follow", "--house", "o/r", "--reviewer", "x[bot]:7"}, {"follow", "--house", "o", "--place", "o/r=d", "--reviewer", "x[bot]:7"}, {"follow", "--house", "o/r", "--place", "o/r", "--reviewer", "x[bot]:7"}, {"follow", "--house", "o/r", "--place", "../x=d", "--reviewer", "x[bot]:7"}, {"follow", "--house", "o/r", "--place", "o/r=d"}, {"follow", "--house", "o/r", "--place", "o/r=d", "--reviewer", "somebody:7"}, {"follow", "--house", "o/r", "--place", "o/r=d", "--reviewer", "x[bot]"}, {"follow", "--house", "o/r", "--place", "o/r=d", "--reviewer", "x[bot]:0"}, {"start"}, {"start", "--orders-check", "x", "x"}, {"merge"}} {
		s := newStation(t)
		var out bytes.Buffer
		if code := execute(args, &out, &out, s.d); code != deskkit.ExitRefused || s.calls != 0 {
			t.Errorf("%v: exit %d after %d calls: %s", args, code, s.calls, &out)
		}
	}
}

// Each repository has a token of its own. What is wrong with them is said without showing one.
func TestFollowTakesOneTokenForEachRepository(t *testing.T) {
	const good = "medici-finance/assay=ghs_a\no/r=ghs_r\n"
	for name, c := range map[string]struct{ tokens, want string }{
		"all of them":           {good, "down"},
		"none":                  {"", "line 1 of DESKTRAIN_TOKEN"},
		"one for everything":    {"ghs_secret", "line 1 of DESKTRAIN_TOKEN"},
		"one is not there":      {"medici-finance/assay=ghs_a\n", "no token for o/r"},
		"one came out empty":    {"medici-finance/assay=ghs_a\no/r=\n", "line 2 of DESKTRAIN_TOKEN: "},
		"that of a person":      {"medici-finance/assay=ghs_a\no/r=ghp_secret\n", "never with that of a person"},
		"two for one":           {good + "o/r=ghs_secret\n", "line 3 of DESKTRAIN_TOKEN"},
		"a line without a name": {good + "=ghs_secret\n", "line 3 of DESKTRAIN_TOKEN"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStation(t)
			s.d.token = c.tokens
			s.d.get = func(string) ([]byte, error) { return nil, errors.New("down") }
			var out, errs bytes.Buffer
			code := execute([]string{"follow", "--house", "o/r", "--place", "o/r=" + s.root, "--reviewer", "x[bot]:7"}, &out, &errs, s.d)
			if code != deskkit.ExitUnverifiable || s.calls != 0 || !strings.Contains(errs.String(), c.want) || strings.Contains(errs.String()+out.String(), "secret") {
				t.Errorf("exit %d after %d calls, want %q: %s%s", code, s.calls, c.want, &out, &errs)
			}
		})
	}
}

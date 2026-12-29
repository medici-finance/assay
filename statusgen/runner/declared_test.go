package runner

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
)

// A variable that is granted to a run reaches only the check that asks for it, and what it holds is
// neither shown nor recorded. A check that reads a name it does not ask for is held before it runs.
func TestAGrantReachesOnlyItsCheck(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x\n"})
	const one1, two2 = "postgresql://fixture:kept-out@one", "another-kept-out"
	r := testRunner(t, rp)
	r.Lanes["service"] = Lane{Sandbox: None{}, Target: "lab"}
	r.Host = append(r.Host, "ASSAY_TEST_ONE="+one1, "ASSAY_TEST_TWO="+two2, "ASSAY_FIXTURE_TOKEN=third-kept-out", "ASSAY_TEST_DOCKER_HOST=tcp://engine.invalid:2375")
	r.Grant = []string{"ASSAY_TEST_ONE", "ASSAY_TEST_TWO", "ASSAY_FIXTURE_TOKEN", "ASSAY_TEST_DOCKER_HOST"}
	asks := func(id, env, run string) fact.Check {
		c := one(id, "host", run)
		if env != "" {
			c.Class, c.Env = "service", env
		}
		return c
	}
	const none = `test -z "${ASSAY_TEST_ONE+x}${ASSAY_TEST_TWO+x}${ASSAY_FIXTURE_TOKEN+x}${ASSAY_TEST_DOCKER_HOST+x}"`
	checks := []fact.Check{
		asks("first", "service:lab:ASSAY_TEST_ONE", `test "$ASSAY_TEST_ONE" = `+one1+` && test -z "${ASSAY_TEST_TWO+x}${ASSAY_FIXTURE_TOKEN+x}${ASSAY_TEST_DOCKER_HOST+x}"`),
		asks("asks for none", "", none),
		asks("no name", "service:lab", none),
		asks("both", "service:lab:ASSAY_TEST_ONE,ASSAY_TEST_TWO", `echo "$ASSAY_TEST_ONE $ASSAY_TEST_TWO"; exit 3`),
		asks("says it on stderr", "service:lab:ASSAY_TEST_TWO", `echo "x${ASSAY_TEST_TWO}x" >&2; exit 3`),
		asks("reads it all the same", "", `test -n "$ASSAY_TEST_ONE"`),
		asks("a token", "service:lab:ASSAY_FIXTURE_TOKEN", `test -z "${ASSAY_FIXTURE_TOKEN+x}"`),
		asks("a container engine", "service:lab:ASSAY_TEST_DOCKER_HOST", `test -z "${ASSAY_TEST_DOCKER_HOST+x}"`),
	}
	shown := map[string]string{}
	r.Watch = func(o Observation) {
		b, _ := json.Marshal(o)
		shown[o.Check] += string(b)
	}
	e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: checks, Commit: commit, By: verifier})
	if err != nil {
		t.Fatal(err)
	}
	want := []fact.Result{fact.Pass, fact.Pass, fact.Pass, fact.Fail, fact.Fail}
	for i, c := range e.Run.Checks {
		if i >= len(want) { // it is not run at all
			if c.Result == fact.Pass || c.Result == fact.Fail || c.Exit != nil {
				t.Errorf("%s: %s %+v", c.ID, c.Result, c.Exit)
			}
		} else if c.Result != want[i] {
			t.Errorf("%s: %s, want %s: %s", c.ID, c.Result, want[i], shown[c.ID])
		}
	}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	said := string(raw)
	for _, s := range shown {
		said += s
	}
	if strings.Contains(said, "kept-out") {
		t.Errorf("a granted value got out:\n%s", said)
	}
	if n := strings.Count(shown["both"], "[redacted]"); n != 2 {
		t.Errorf("%d values are hidden, want 2: %s", n, shown["both"])
	}
	// The digest is of what may be shown.
	if got, want := e.Run.Checks[3].Output, (Outcome{Stdout: []byte("[redacted] [redacted]\n")}).Digest(); got != want {
		t.Errorf("the digest is not that of what is shown: %s, want %s", got, want)
	}
	if got, want := e.Run.Checks[4].Output, (Outcome{Stderr: []byte("x[redacted]x\n")}).Digest(); got != want {
		t.Errorf("nor is that of the errors: %s, want %s", got, want)
	}
}

// A matcher takes a part of the output or decodes it, and the reason shows neither of a hidden value.
func TestAReasonShowsNoPartOfAValue(t *testing.T) {
	for name, c := range map[string]struct {
		out, err string
		x        fact.Expect
		got      string
	}{
		"a word":                {out: "it is key-47110815 now", x: fact.Expect{Kind: "stdout", Op: "==", Value: "x"}, got: "it is [redacted] now"},
		"a number of it":        {out: "key-47110815\n", x: fact.Expect{Kind: "stdout", Op: "<=", Value: "5"}, got: ""},
		"a number, as an error": {err: "key-47110815\n", x: fact.Expect{Kind: "stderr", Op: "<=", Value: "5"}, got: ""},
		"it is decoded":         {out: `{"a": "key-\u00347110815"}`, x: fact.Expect{Kind: "jsonpath", Path: "a", Op: "==", Value: "x"}, got: "[redacted]"},
	} {
		res, why := match(c.x, evidence{Outcome: Outcome{Stdout: []byte(c.out), Stderr: []byte(c.err)}, hide: []string{"key-47110815"}})
		if res != fact.Fail || !strings.HasSuffix(why, fmt.Sprintf("got %q", c.got)) {
			t.Errorf("%s: %s %s, want %q", name, res, why, c.got)
		}
	}
}

// One value may begin like another. Then the longer one goes as a whole.
func TestTheLongerValueIsHiddenFirst(t *testing.T) {
	for _, secrets := range [][]string{{"fixture", "fixture-with-a-tail"}, {"fixture-with-a-tail", "fixture"}} {
		if got := mask("fixture-with-a-tail fixture", secrets); got != "[redacted] [redacted]" {
			t.Errorf("%q: %s", secrets, got)
		}
	}
}

// The address of a service that was started for one check is a secret like one that was granted. It
// takes the place of what the caller has, and a check without its name has neither.
func TestTheAddressOfANewServiceIsKept(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x\n"})
	const name, at = "ASSAY_TEST_POSTGRES_DSN", "postgresql://check_run:made-for-it@127.0.0.1:54329/postgres"
	r, started := testRunner(t, rp), 0
	r.Lanes["service"] = Lane{Sandbox: None{}, Target: "pg", Fresh: func(context.Context) (string, func() error, error) {
		started++
		return at, func() error { return nil }, nil
	}}
	r.Host, r.Grant = append(r.Host, name+"=postgresql://caller:inherited@elsewhere"), []string{name}
	with := func(id, env, run string) fact.Check { c := one(id, "service", run); c.Env = env; return c }
	checks := []fact.Check{
		with("given", "service:pg:"+name, `test "$`+name+`" = `+at),
		with("no name", "service:pg", `test -z "${`+name+`+x}"`),
		one("asks for none", "host", `test -z "${`+name+`+x}"`),
		with("shows it", "service:pg:"+name, `echo "$`+name+`"; echo "$`+name+`" >&2; exit 3`),
		with("shows the password", "service:pg:"+name, `at=${`+name+`#*check_run:}; echo "it is ${at%@*}"; exit 3`),
	}
	var shown []string
	r.Watch = func(o Observation) { b, _ := json.Marshal(o); shown = append(shown, string(b)) }
	e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: checks, Commit: commit, By: verifier})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []fact.Result{fact.Pass, fact.Unknown, fact.Pass, fact.Fail, fact.Fail} {
		if got := e.Run.Checks[i]; got.Result != want || want == fact.Unknown && got.Exit != nil {
			t.Errorf("%s: %s, want %s: %s", got.ID, got.Result, want, shown[i])
		}
	}
	if started != 3 {
		t.Errorf("%d were started for three checks that ask for one", started)
	}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if said := string(raw) + strings.Join(shown, "\n"); strings.Contains(said, "made-for-it") || strings.Contains(said, "inherited") {
		t.Errorf("an address got out:\n%s", said)
	}
}

// Whatever becomes of a check, its service has ended before the next one starts.
func TestAServiceEndsWithEveryCheck(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x\n"})
	r := testRunner(t, rp)
	r.Timeout = 2 * time.Second
	var said []string
	r.Lanes["service"] = Lane{Sandbox: None{}, Target: "pg", Fresh: func(context.Context) (string, func() error, error) {
		said = append(said, "up")
		return "here", func() error { said = append(said, "down"); return nil }, nil
	}}
	r.Grant = []string{"ASSAY_TEST_POSTGRES_DSN"}
	var checks []fact.Check
	for id, run := range []string{"true", "exit 3", "sleep 60", "true"} {
		c := one(strconv.Itoa(id), "service", run)
		c.Env = "service:pg:ASSAY_TEST_POSTGRES_DSN"
		checks = append(checks, c)
	}
	r.Watch = func(o Observation) { said = append(said, o.Check+" "+o.Result.String()) }
	if _, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: checks, Commit: commit, By: verifier}); err != nil {
		t.Fatal(err)
	}
	want := []string{"up", "down", "0 " + fact.Pass.String(), "up", "down", "1 " + fact.Fail.String(), "up", "down", "2 " + fact.Unknown.String(), "up", "down", "3 " + fact.Pass.String()}
	if !slices.Equal(said, want) {
		t.Errorf("%q, want %q", said, want)
	}
}

type notHere struct{ None }

func (notHere) Ready(context.Context) error { return errors.New("eth0 is up") }

// No service is started for a check that will not run, as its sandbox is not what it should be.
func TestNoServiceWithoutItsSandbox(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x\n"})
	r, started, mark := testRunner(t, rp), 0, filepath.Join(t.TempDir(), "ran")
	r.Lanes["service"] = Lane{Sandbox: notHere{}, Target: "pg", Fresh: func(context.Context) (string, func() error, error) {
		started++
		return "here", func() error { return nil }, nil
	}}
	r.Grant = []string{"ASSAY_TEST_POSTGRES_DSN"}
	c := one("1", "service", "touch "+mark)
	c.Env = "service:pg:ASSAY_TEST_POSTGRES_DSN"
	got, seen, _ := ask(t, r, commit, c)
	if got.Result != fact.Unknown || started != 0 || exists(mark) || !strings.Contains(seen.Why, "eth0 is up") {
		t.Errorf("%s, %d started: %q", got.Result, started, seen.Why)
	}
}

// A reason quotes and cuts what it found, so the value goes before that.
func TestAReasonHidesTheWholeValue(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x\n"})
	value := `postgresql://check:kept"out@host/` + strings.Repeat("kept-out/", 10)
	r := testRunner(t, rp)
	r.Lanes["service"] = Lane{Sandbox: None{}, Target: "lab"}
	r.Host, r.Grant = append(r.Host, "ASSAY_TEST_DSN="+value), []string{"ASSAY_TEST_DSN"}
	c := one("1", "service", `echo "at $ASSAY_TEST_DSN"`, fact.Expect{Kind: "stdout", Value: "elsewhere"})
	c.Env = "service:lab:ASSAY_TEST_DSN"
	got, seen, _ := ask(t, r, commit, c)
	if got.Result != fact.Fail || !strings.Contains(seen.Why, `got "at [redacted]"`) || strings.Contains(seen.Why, "kept") {
		t.Errorf("%s: %s", got.Result, seen.Why)
	}
}

// A reason is of the output as shown, whatever its matcher makes of that.
func TestAReasonHidesAPartOfTheValue(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x\n"})
	r := testRunner(t, rp)
	r.Lanes["service"] = Lane{Sandbox: None{}, Target: "lab"}
	r.Host, r.Grant = append(r.Host, "ASSAY_TEST_DSN=kept&99887"), []string{"ASSAY_TEST_DSN"}
	of := func(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
	for run, c := range map[string]struct {
		x   fact.Expect
		got string
	}{
		`echo "at $ASSAY_TEST_DSN"`:           {fact.Expect{Kind: "stdout", Op: "<=", Value: "3"}, `got ""`},
		`echo "{\"at\":\"$ASSAY_TEST_DSN\"}"`: {fact.Expect{Kind: "jsonpath", Path: "$", Value: "x"}, "[redacted]"},
		`printf %s "$ASSAY_TEST_DSN"`:         {fact.Expect{Kind: "digest", Value: "sha256:00"}, of("[redacted]")},
		`printf %s "$ASSAY_TEST_DSN" > g`:     {fact.Expect{Kind: "digest", Path: "g", Value: "sha256:00"}, `got "another"`},
	} {
		check := one("1", "service", run, c.x)
		check.Env = "service:lab:ASSAY_TEST_DSN"
		got, seen, _ := ask(t, r, commit, check)
		if got.Result != fact.Fail || !strings.Contains(seen.Why, c.got) || strings.Contains(seen.Why, "9988") || strings.Contains(seen.Why, of("kept&99887")) {
			t.Errorf("%s: %s: %s", run, got.Result, seen.Why)
		}
	}
}

// The password in an address that the caller granted is hidden without the rest of it too.
func TestAPasswordAloneIsHidden(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x\n"})
	r := testRunner(t, rp)
	r.Lanes["service"] = Lane{Sandbox: None{}, Target: "lab"}
	r.Host, r.Grant = append(r.Host, "ASSAY_TEST_DSN=postgresql://check:kept%2Bout@host/d"), []string{"ASSAY_TEST_DSN"}
	c := one("1", "service", `at=${ASSAY_TEST_DSN#*check:}; at=${at%@*}; echo "$at ${at/\%2B/+}"`, fact.Expect{Kind: "stdout", Value: "elsewhere"})
	c.Env = "service:lab:ASSAY_TEST_DSN"
	_, seen, _ := ask(t, r, commit, c)
	if !strings.Contains(seen.Why, `got "[redacted] [redacted]"`) || strings.TrimSpace(seen.Tail) != "[redacted] [redacted]" {
		t.Errorf("%q, tail %q", seen.Why, seen.Tail)
	}
}

// A number of a few digits, as of a pull request, is shown; a longer one is hidden like any other value.
func TestOnlyAShortNumberIsShown(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x\n"})
	for value, want := range map[string]string{"123": "at 123", "1234": "at [redacted]"} {
		r := testRunner(t, rp)
		r.Lanes["service"] = Lane{Sandbox: None{}, Target: "lab"}
		r.Host, r.Grant = append(r.Host, "ASSAY_TEST_DSN="+value), []string{"ASSAY_TEST_DSN"}
		c := one("1", "service", `echo "at $ASSAY_TEST_DSN"; exit 3`)
		c.Env = "service:lab:ASSAY_TEST_DSN"
		if _, seen, _ := ask(t, r, commit, c); strings.TrimSpace(seen.Tail) != want {
			t.Errorf("%s: %q, want %q", value, seen.Tail, want)
		}
	}
}

// What could not be hidden is not given.
func TestAValueThatCannotBeHidden(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x\n"})
	variable, host, login := one("1", "service", "true"), one("1", "service", "true"), one("1", "host", "true")
	variable.Env, host.Env, login.Needs = "service:pg:ASSAY_TEST_DSN", "service:pg:DEVENV_PGHOST", []string{needs.Forge}
	fresh := func(at string) func(context.Context) (string, func() error, error) {
		return func(context.Context) (string, func() error, error) { return at, func() error { return nil }, nil }
	}
	asks := func(name string) fact.Check {
		c := variable
		c.Env = "service:pg:" + name
		return c
	}
	for name, c := range map[string]struct {
		check fact.Check
		value string
		fresh func(context.Context) (string, func() error, error)
		why   string
	}{
		"long enough":                      {check: variable, value: "5432"},
		"short":                            {check: variable, value: "abc", why: "ASSAY_TEST_DSN is shorter than 4 bytes"},
		"two lines":                        {check: variable, value: "first-line\nsecond-line", why: "ASSAY_TEST_DSN has several lines"},
		"a login":                          {check: login, value: "a-login"},
		"a short login":                    {check: login, value: "abc", why: "GH_TOKEN is shorter than 4 bytes"},
		"a login of two lines":             {check: login, value: "first-line\nsecond-line", why: "GH_TOKEN has several lines"},
		"a new service":                    {check: variable, fresh: fresh("postgresql://u:long-enough@h/d")},
		"with no password":                 {check: variable, fresh: fresh("127.0.0.1:5432")},
		"a short number":                   {check: variable, value: "12"},
		"a login that is a number":         {check: login, value: "12", why: "GH_TOKEN is shorter than 4 bytes"},
		"an image":                         {check: variable, value: "name:1.2@sha256:" + strings.Repeat("0a", 32)},
		"a password that is a number":      {check: asks("DEVENV_ADMIN_PASSWORD"), value: "739", why: "DEVENV_ADMIN_PASSWORD is shorter than 4 bytes"},
		"a key that is a number":           {check: asks("DEVENV_API_KEY"), value: "739", why: "DEVENV_API_KEY is shorter than 4 bytes"},
		"a user":                           {check: asks("DEVENV_PGUSER"), value: "abc", why: "DEVENV_PGUSER is shorter than 4 bytes"},
		"named DEVENV_LOGIN":               {check: asks("DEVENV_LOGIN"), value: "739", why: "DEVENV_LOGIN is shorter than 4 bytes"},
		"named DEVENV_DB_PASS":             {check: asks("DEVENV_DB_PASS"), value: "739", why: "DEVENV_DB_PASS is shorter than 4 bytes"},
		"named DEVENV_PGPASS":              {check: asks("DEVENV_PGPASS"), value: "739", why: "DEVENV_PGPASS is shorter than 4 bytes"},
		"named DEVENV_DB_PWD":              {check: asks("DEVENV_DB_PWD"), value: "739", why: "DEVENV_DB_PWD is shorter than 4 bytes"},
		"named DEVENV_PIN":                 {check: asks("DEVENV_PIN"), value: "739", why: "DEVENV_PIN is shorter than 4 bytes"},
		"named DEVENV_USER_ID":             {check: asks("DEVENV_USER_ID"), value: "739", why: "DEVENV_USER_ID is shorter than 4 bytes"},
		"a port":                           {check: asks("DEVENV_PGPORT"), value: "99"},
		"a host, by the end of a name":     {check: asks("DEVENV_X_PGHOST"), value: "abc", why: "DEVENV_X_PGHOST is shorter than 4 bytes"},
		"a return":                         {check: variable, value: "first-line\rsecond-line", why: "ASSAY_TEST_DSN has several lines"},
		"a short host":                     {check: host, value: "db"},
		"a host of two lines":              {check: host, value: "first-line\nsecond-line", why: "DEVENV_PGHOST has several lines"},
		"an address with a short password": {check: variable, value: "postgresql://u:abc@h/d", why: "the password in ASSAY_TEST_DSN is shorter than 4 bytes"},
		"with a short password":            {check: variable, fresh: fresh("postgresql://u:abc@h/d"), why: "the password in ASSAY_TEST_DSN is shorter than 4 bytes"},
	} {
		r := testRunner(t, rp)
		r.Lanes["service"] = Lane{Sandbox: None{}, Target: "pg", Fresh: c.fresh}
		r.Host = append(r.Host, "GITHUB_TOKEN=", "GITLAB_TOKEN=", "GH_TOKEN="+c.value, "ASSAY_TEST_DSN="+c.value, "DEVENV_PGHOST="+c.value)
		r.Grant = []string{"ASSAY_TEST_DSN", "DEVENV_PGHOST", needs.Forge, needs.Database}
		if name, ok := strings.CutPrefix(c.check.Env, "service:pg:"); ok {
			r.Host, r.Grant = append(r.Host, name+"="+c.value), append(r.Grant, name)
		}
		got, seen, _ := ask(t, r, commit, c.check)
		if c.why == "" {
			if got.Result != fact.Pass {
				t.Errorf("%s: %s %s", name, got.Result, seen.Why)
			}
		} else if got.Result != fact.Held || got.Blocker == nil || !strings.Contains(got.Blocker.Ref, c.why) || strings.Contains(got.Blocker.Ref, "abc") || strings.Contains(got.Blocker.Ref, "first") {
			t.Errorf("%s: %s %+v", name, got.Result, got.Blocker)
		}
	}
}

func TestPasswordsOfAService(t *testing.T) {
	for at, want := range map[string]string{
		"postgresql://u:pass%40word@h:1?sslmode=disable": "pass%40word pass@word",
		"postgresql://u:pa@ss@h/d":                       "pa@ss",
		"postgresql://h/d?user=u&password=pass%2Bword":   "pass%2Bword pass+word",
		"host=h password=plain-word dbname=d":            "plain-word",
		`password='it\'s it' host=h`:                     `it\'s it it's it`,
		"root:pass-word@tcp(h:1)/d":                      "pass-word",
		"root:pass/word@tcp(h:1)/d":                      "pass/word",
		"postgresql://u:pass?word@h/d":                   "pass?word",
		"postgresql://h/d?sslpassword=key%2Bword":        "key%2Bword key+word",
		"host=h sslpassword=key-word":                    "key-word",
		"postgresql://u@h/d":                             "",
		"127.0.0.1:5432":                                 "",
	} {
		if got := strings.Join(passwords(at), " "); got != want {
			t.Errorf("%s: %q, want %q", at, got, want)
		}
	}
}

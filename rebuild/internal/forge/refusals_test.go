package forge

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func refuses(t *testing.T, name string, err error, code int, text string) {
	t.Helper()
	if err == nil || kit.ExitCodeOf(err) != code || !strings.Contains(err.Error(), text) {
		t.Errorf("%s: %v (exit %d); want exit %d and %q", name, err, kit.ExitCodeOf(err), code, text)
	}
}

// serveBody serves one body to every request and gives what was asked.
func serveBody(t *testing.T, body string) (base string, asked *[]string) {
	t.Setenv("HOME", t.TempDir())
	asked = new([]string)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s.URL, asked
}

var on = Repo{Owner: "o", Name: "r"}

// eachMethod calls every method of the interface with arguments that pass its own checks.
func eachMethod(f Forge, call func(name string, run func() []reflect.Value)) {
	v := reflect.ValueOf(f)
	iface := reflect.TypeFor[Forge]()
	for i := range iface.NumMethod() {
		name := iface.Method(i).Name
		m := v.MethodByName(name)
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.New(m.Type().In(j)).Elem()
			switch x := args[j].Addr().Interface().(type) {
			case *Repo:
				*x = on
			case *int:
				*x = 5
			case *string:
				*x = strings.Repeat("a", 40)
			case *Target:
				*x = TargetChange
			case *IssueInput:
				x.Title, x.Body = "t", "b"
			case *DraftChangeInput:
				x.Title, x.Head, x.Base, x.Body = "t", "h", "b", "b"
			}
		}
		call(name, func() []reflect.Value { return m.Call(args) })
	}
}

func TestGitLabNullAnswersNeverPass(t *testing.T) {
	base, _ := serveBody(t, "null")
	failed := map[string]bool{}
	eachMethod(&GitLab{Token: "t", Base: base}, func(name string, run func() []reflect.Value) {
		defer func() {
			if e := recover(); e != nil {
				t.Errorf("%s panicked: %v", name, e)
			}
		}()
		out := run()
		last := out[len(out)-1]
		if err, ok := last.Interface().(error); ok && err != nil {
			failed[name] = true
			return
		}
		if first := out[0]; len(out) == 2 && first.Kind() == reflect.Pointer && first.IsNil() && name != "OpenChangeForBranch" {
			t.Errorf("%s gave nothing and no error", name)
		}
	})
	for _, name := range strings.Fields("GetPullRequest GetIssue GetIssueTyped GetCommit ChangeDiff MergeRequirements PRTrustEvents " +
		"RepoVisibility RepoDefaultBranch CompareRefs RunStatus PostComment PostCommentTyped FileIssue CreateDraftChange OpenMergeHold") {
		if !failed[name] {
			t.Errorf("%s took a null answer for a result", name)
		}
	}
}

func TestNoTokenIsCheckedBeforeAnythingIsAsked(t *testing.T) {
	base, asked := serveBody(t, "{}")
	for _, f := range []Forge{&GitLab{Base: base}, &GitHub{Base: base}} {
		eachMethod(f, func(_ string, run func() []reflect.Value) { run() })
	}
	if len(*asked) > 0 {
		t.Errorf("asked %q without a token", *asked)
	}
}

func TestUnknownForgeKinds(t *testing.T) {
	res := Resolution{Repo: on, Kind: "svn"}
	_, err := custody("svn", "worker", on)
	refuses(t, "custody", err, kit.ExitUnverifiable, `no custody path known for forge "svn"`)
	_, _, err = res.open("worker", Observer{})
	refuses(t, "open", err, kit.ExitUnverifiable, `forge resolution for o/r returned an unrecognised kind "svn"`)
	_, err = res.HardeningRepoKind()
	refuses(t, "preflight", err, kit.ExitUnverifiable, `no hardening preflight document is defined for forge "svn"`)
	for kind, want := range map[Kind]string{KindGitHub: "repo", KindGitLab: "project"} {
		if got, err := (Resolution{Kind: kind}).HardeningRepoKind(); got != want || err != nil {
			t.Errorf("%s: %q, %v; want %q", kind, got, err, want)
		}
	}
}

func TestCredentialWithoutAToken(t *testing.T) {
	for verb, want := range map[string]string{
		"deskevidence":    "with no minted verifier token — deskevidence never falls back to an ambient forge identity/keyring",
		"deskreply":       "with no minted worker token — deskreply never falls back to an ambient forge identity/keyring",
		"deskpr":          "with no minted App token — deskpr never falls back to an ambient gh identity/keyring (the retired --as-app=false path)",
		"deskdisposition": "with no minted App token — deskdisposition never falls back to an ambient gh identity/keyring for an authenticated read",
		"desklabel":       "with no minted App token — desklabel never falls back to an ambient gh identity/keyring",
	} {
		err := RoleCredential{Token: " \n", verb: verb}.refuseEmpty("worker")
		if err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("%s: %v; want %q", verb, err, want)
		}
	}
	if err := (RoleCredential{Token: "x"}).refuseEmpty("worker"); err != nil {
		t.Errorf("with a token: %v", err)
	}
}

func TestPushGateWithoutItsReaders(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DESK_LOOP", "worker-desk")
	g := PushGate{Tool: "deskpr", Verb: "create"}
	refuses(t, "config", g.Check(), kit.ExitUnverifiable, `deskpr create: no git-config reader wired for the push-transport gate, so the push `+
		`transport for "origin" cannot be established`)
	g.Config = func() (string, error) { return "remote.origin.url\nhttps://github.com/o/r\x00", nil }
	refuses(t, "push URLs", g.Check(), kit.ExitUnverifiable, "deskpr create: no push-URL reader wired for the push-transport gate")
}

func TestCommentBatchNamesTheFirstFault(t *testing.T) {
	const row = `{"number":7,"comments":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}`
	const whole = `{"data":{"repository":{"a0":` + row + `}}}`
	for body, want := range map[string]string{
		whole: "",
		`{"data":{"repository":{"a0":` + row + `}},"data":{}}`:        "repeated comment data",
		`{"data":{"repository":{"a0":` + row + `},"repository":{}}}`:  "repeated comment repository",
		`{"data":{"repository":{"a0":` + row + `,"a0":` + row + `}}}`: "unexpected or repeated comment alias",
		`{"data":{"repository":{"a9":` + row + `}}}`:                  "unexpected or repeated comment alias",
		`{"errors":[],"errors":[]}`:                                   "repeated comment errors",
		`{"errors":{}}`:                                               "malformed comment errors",
		`{"data":null}`:                                               "expected comment response object",
		`[]`:                                                          "expected comment response object",
		`{"data":{"repository":{"a0":null}}}`:                         "missing comment identity or page provenance for issue 7",
		`{"data":{"repository":{"a0":` + strings.Replace(row, "7", "8", 1) + `}}}`: "missing comment identity or page provenance for issue 7",
		`{"data":{"repository":{"a0":` + row + `}},"errors":[{}]}`:                 "incomplete or carries GraphQL errors",
		`{"data":{"repository":{}}}`:                                               "incomplete or carries GraphQL errors",
		whole + "x":                                                                "comment response did not end cleanly",
		whole[:40]:                                                                 "unexpected EOF",
	} {
		pages, err := commentPages(strings.NewReader(body), map[string]int{"a0": 7}, on)
		if want == "" {
			if err != nil || len(pages) != 1 {
				t.Errorf("%s: %v, %v; want one page", body, pages, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), want) || pages != nil {
			t.Errorf("%s: %v, %v; want %q and no page", body, pages, err, want)
		}
	}
}

func TestRecordAnswersOnlyForItsIssue(t *testing.T) {
	r := &record{repo: on, number: 7}
	_, err := r.GetIssueTyped(on, 8, TargetIssue)
	refuses(t, "another issue", err, kit.ExitUnverifiable, "unexpected batched attestation target or read")
	_, err = r.GetIssueTyped(on, 7, TargetChange)
	refuses(t, "a change", err, kit.ExitUnverifiable, "unexpected batched attestation target or read")
	_, err = r.GetIssueTyped(on, 7, TargetIssue)
	refuses(t, "nothing read", err, kit.ExitUnverifiable, "missing batched attestation issue")
	r.issues[1] = &Issue{Number: 7}
	if got, err := r.GetIssueTyped(on, 7, TargetIssue); err != nil || got.Number != 7 {
		t.Errorf("second read: %v, %v; want issue 7", got, err)
	}
	_, err = r.GetIssueTyped(on, 7, TargetIssue)
	refuses(t, "third read", err, kit.ExitUnverifiable, "unexpected batched attestation target or read")
	_, err = r.IssueTrustEvents(Repo{Owner: "o", Name: "x"}, 7)
	refuses(t, "another repository", err, kit.ExitUnverifiable, "unexpected batched history target")
	_, err = r.IssueTrustEvents(on, 7)
	refuses(t, "no history", err, kit.ExitUnverifiable, "missing batched body history")
	_, err = r.ListIssueLabelEvents(on, 8)
	refuses(t, "labels", err, kit.ExitUnverifiable, "unexpected batched label target")
}

type silent struct{ Reads }

func (silent) IssueContentEvents(Repo, int) (*TrustPayload, error) { return nil, nil }

func TestMissingCommentHistory(t *testing.T) {
	_, err := IssueComments(silent{}, on, []int{7})
	refuses(t, "nil history", err, kit.ExitUnverifiable, "missing issue comment history")
}

func TestDecodingErrorsKeepTheirWords(t *testing.T) {
	base, _ := serveBody(t, `{"number":"x"}`)
	_, err := (&GitHub{Token: "t", Base: base}).GetIssue(on, 1)
	refuses(t, "issue", err, kit.ExitUnverifiable, "json: cannot unmarshal string into Go struct field ghIssueWire.number of type int")
	if other := errors.New("x"); typeNamed(other, "a.b") != other || typeNamed(nil, "") != nil {
		t.Error("an error of another kind was changed")
	}
	type inner struct{ N int }
	var w struct{ A []inner }
	err = typeNamed(json.Unmarshal([]byte(`{"A":{}}`), &w), "github.wire")
	if err == nil || !strings.HasSuffix(err.Error(), "of type []deskkit.inner") {
		t.Errorf("%v; want the type under its known name", err)
	}
}

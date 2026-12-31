package deskkit

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// sharedCases are those of deskcore/hiderefs, which statusgen's writer passes too.
func sharedCases(t *testing.T) (cases map[string]string, visibility map[string]string) {
	t.Helper()
	raw, err := os.ReadFile("../../../../deskcore/hiderefs/testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var in struct {
		Visibility map[string]string
		Cases      map[string]string
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	return in.Cases, in.Visibility
}

func visibilities(t *testing.T, register string) func(ForgeRepo) (string, error) {
	_, seen := sharedCases(t)
	seen["example-org/register"] = register
	return func(r ForgeRepo) (string, error) {
		if v := seen[r.Slug()]; v != "" {
			return v, nil
		}
		return "", errors.New("not found")
	}
}

func TestHideReferences(t *testing.T) {
	t.Setenv("GITLAB_API_BASE", "https://code.example.net/api/v4") // as the cases have it
	cases, _ := sharedCases(t)
	for in, want := range cases {
		raw, err := json.Marshal([]string{in})
		if err != nil {
			t.Fatal(err)
		}
		out, err := HideReferences(raw, "example-org/register", visibilities(t, "public"))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		if err := json.Unmarshal(out, &got); err != nil || got[0] != want {
			t.Errorf("%s: got %v, %v, want %s", in, got, err, want)
		}
	}
	for raw, code := range map[string]int{`"example-org/closed#7"`: ExitUnverifiable, `{`: ExitRefused} {
		if _, err := HideReferences([]byte(raw), "example-org/unread", visibilities(t, "")); ExitCodeOf(err) != code {
			t.Errorf("%s: %v", raw, err)
		}
	}
}

func TestHideOutcomeReferences(t *testing.T) {
	hide := func(register string, inputs map[string]string) (WakeReceipt, error) {
		r := WakeReceipt{Brief: "example-stream/14", SHA: "0123456", TS: "2026-09-01T00:00:00Z", Outcome: "blocked", Inputs: inputs}
		r.ID = receiptID(r)
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		out, err := HideOutcomeReferences(raw, "example-org/register", visibilities(t, register))
		if err != nil {
			return r, err
		}
		if strings.Contains(string(out), "closed") && register == "public" {
			t.Errorf("%s", out)
		}
		var got WakeReceipt
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatal(err)
		}
		if got.ID != r.ID {
			t.Error("the id changed though the blocker did not")
		}
		return got, nil
	}
	const open, closed, nested = "repo-source:example-org/open", "repo-source:example-org/closed", "repo-source:group/closed/project"
	in := map[string]string{open: "1", closed: "2", nested: "3", "file:a/b": "4"}
	want := map[string]string{open: "1", "repo-source:withheld": "2", "repo-source:withheld-2": "3", "file:a/b": "4"}
	got, err := hide("public", in)
	if err != nil || !maps.Equal(got.Inputs, want) {
		t.Errorf("%v, %v", got.Inputs, err)
	}
	if got, err := hide("private", in); err != nil || !maps.Equal(got.Inputs, in) {
		t.Errorf("a private register got %v, %v", got.Inputs, err)
	}
	if _, err := hide("", in); ExitCodeOf(err) != ExitUnverifiable {
		t.Errorf("a register that cannot be read: %v", err)
	}
	if err := CheckSiblingCoverage([]string{"../project/"}, got.Inputs); ExitCodeOf(err) != ExitUnverifiable {
		t.Errorf("a sibling that may be the withheld one: %v", err)
	}
	if state, _ := Unchanged(WakeReceipt{Inputs: map[string]string{"repo-source:withheld": "2"}}, NewRootRevisionReader(t.TempDir(), "v1")); state != InputsCouldNotCheck {
		t.Errorf("a withheld repository reads as %v", state)
	}
}

// fill puts text into every string that v can hold.
func fill(v reflect.Value, text string) {
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), text)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0), text)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() && v.Type() != reflect.TypeFor[time.Time]() {
				fill(v.Field(i), text)
			}
		}
	case reflect.String:
		v.SetString(text)
	}
}

func TestNoFieldOfAnEventNamesAHiddenRepository(t *testing.T) {
	var e fact.Event
	fill(reflect.ValueOf(&e).Elem(), "example-org/closed#7")
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), "closed") < 20 {
		t.Fatalf("the event was not filled: %s", raw)
	}
	out, err := HideReferences(raw, "example-org/register", visibilities(t, "public"))
	if err != nil || strings.Contains(string(out), "closed") {
		t.Fatalf("%v: %s", err, out)
	}
}

// hideText hides one text for a public register on GitHub, with no forge host but the well-known ones
// and the GitLab instance of the environment.
func hideText(t *testing.T, text string) string {
	t.Helper()
	raw, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	out, err := HideReferences(raw, "example-org/register", visibilities(t, "public"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out, &text); err != nil {
		t.Fatal(err)
	}
	return text
}

// regression: #10207
func TestHideNamedForgeHost(t *testing.T) {
	t.Setenv("GITLAB_API_BASE", "https://Code.example.net:8443/api/v4")
	for in, want := range map[string]string{
		"https://code.example.net/group/closed":                     "withheld",
		"https://code.example.net:8443/group/part/project":          "withheld",
		"see https://CODE.example.net/group/closed?tab=1 then stop": "see withheld then stop",
		"https://someone@code.example.net/group/closed.git":         "withheld",
		"https://code.example.net/example-org/open":                 "https://code.example.net/example-org/open",
		"https://docs.example.net/guide/start":                      "https://docs.example.net/guide/start",
	} {
		if got := hideText(t, in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

// regression: #10207
func TestHideBareNameInText(t *testing.T) {
	roster := goldenRoster()
	roster[EnvAllowedRepos] += ",neighbour/one:ci:private,wide/*"
	roster[EnvScanRepos] = "scanned/one"
	withRoster(t, roster)
	for in, want := range map[string]string{
		"waits for example-org/closed to land":          "waits for withheld to land",
		"waits for Example-Org/Closed.":                 "waits for withheld.",
		"neighbour/two, wide/any and scanned/two moved": "withheld, withheld and withheld moved",
		"waits for example-org/open. Then stop":         "waits for example-org/open. Then stop",
		"this and/or that, see docs/streams/a.md":       "this and/or that, see docs/streams/a.md",
	} {
		if got := hideText(t, in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

// regression: #10207
func TestHideReadsEachRosterKey(t *testing.T) {
	for key, value := range map[string]string{
		EnvAllowedRepos: "named/one:ci:private",
		EnvScanRepos:    "named/one",
		EnvHomeRepo:     "named/one",
		EnvReleaseRepo:  "named/one",
		EnvRepoForges:   "named/one=github",
	} {
		t.Run(key, func(t *testing.T) {
			roster := goldenRoster()
			roster[key] = value
			withRoster(t, roster)
			if got := hideText(t, "waits for named/two to land"); got != "waits for withheld to land" {
				t.Errorf("got %s", got)
			}
		})
	}
	withRoster(t, goldenRoster())
	if got := hideText(t, "waits for named/two to land"); got != "waits for named/two to land" {
		t.Errorf("no key names the owner: got %s", got)
	}
}

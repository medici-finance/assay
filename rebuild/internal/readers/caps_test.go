package readercaps

import (
	"strings"
	"testing"
)

const have = `{"schema":"` + advertisementSchema + `","provider":"p","version":"1","operations":[{"operation":"read","schemas":["a"],"semantics":[]}]}`

func TestDecodeRefuses(t *testing.T) {
	if a, err := DecodeAdvertisement([]byte(have)); err != nil || a.Provider != "p" {
		t.Fatalf("%+v, %v", a, err)
	}
	for raw, want := range map[string]string{
		have + have: "expected exactly one JSON envelope",
		have + " x": "expected exactly one JSON envelope",
		strings.Replace(have, "{", `{"schema":"x",`, 1):  "duplicate or invalid JSON key",
		strings.Replace(have, "provider", "Provider", 1): "JSON key",
		strings.Replace(have, `"p"`, `""`, 1):            "missing provider/version",
		`{1:2}`:                                          "must be a string",
	} {
		if _, err := DecodeAdvertisement([]byte(raw)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", raw, err, want)
		}
	}
}

func TestOnlyACurrentAdvertisementCounts(t *testing.T) {
	a, _ := DecodeAdvertisement([]byte(have))
	need := Requirements{Schema: requirementsSchema, Required: []Operation{{Operation: "read", Schemas: []string{"a"}, Semantics: []string{}}}}
	for _, state := range []string{Missing, Unreadable, Malformed, Stale, ""} {
		if r := AssessObserved(need, Observation{state, a}); r.State != CouldNotCheck || !strings.Contains(string(r.Reason), "peer advertisement is not current: "+state) {
			t.Errorf("%q: %+v", state, r)
		}
	}
	if r := AssessObserved(need, Observation{Current, a}); r.State != Supported {
		t.Errorf("current: %+v", r)
	}
	need.Required = []Operation{}
	if r := AssessObserved(need, Observation{Missing, a}); r.State != Supported {
		t.Errorf("nothing required: %+v", r)
	}
}

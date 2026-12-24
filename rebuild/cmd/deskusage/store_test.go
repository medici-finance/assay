package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/dispatch"
)

func TestRecordRefuses(t *testing.T) {
	ref, err := dispatch.MintRef("a/01", time.Now(), strings.NewReader("abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	good := record{Schema: schema, TS: "2026-01-02T03:04:05Z", DispatchRef: ref, Repo: "o/r", Item: "a/01", Tier: dispatch.Tiers[0]}
	if err := good.validate(); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(good)
	raw := string(b)
	var back record
	if err := back.UnmarshalJSON(b); err != nil {
		t.Fatal(err)
	}
	for bad, want := range map[string]string{
		raw + "{}": "invalid usage record suffix",
		raw + "x":  "invalid usage record suffix",
		"[]":       "usage record must be an object",
		strings.Replace(raw, "{", `{"ts":"",`, 1):                   "duplicate usage field",
		strings.Replace(raw, "{", `{"more":1,`, 1):                  "requires exactly its eleven fields",
		strings.Replace(raw, `"ts"`, `"st"`, 1):                     "missing usage ts",
		strings.Replace(raw, `_tokens":null`, `_tokens":"none"`, 1): "invalid string usage count",
	} {
		if err := back.UnmarshalJSON([]byte(bad)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", bad, err, want)
		}
	}
	for want, c := range map[string]count{"ambiguous usage count": {n: 1, unchecked: true}, "invalid measured usage count": {n: -1}} {
		r := good
		r.WallSeconds = &c
		if err := r.validate(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

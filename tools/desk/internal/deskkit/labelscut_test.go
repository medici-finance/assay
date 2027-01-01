package deskkit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestLabelDoubt(t *testing.T) {
	put := func(n string) LabelEvent { return LabelEvent{Name: n} }
	off := func(n string) LabelEvent { return LabelEvent{Name: n, Removed: true} }
	for _, c := range []struct {
		name    string
		events  []LabelEvent
		carried []string
		want    string
	}{
		{"whole", []LabelEvent{put("a"), put("b"), off("a")}, []string{"b"}, ""},
		{"put on twice", []LabelEvent{put("a"), put("a"), off("a"), put("b")}, []string{"b"}, ""},
		{"all taken off", []LabelEvent{put("a"), off("a")}, nil, ""},
		{"a label without an event", []LabelEvent{put("b")}, []string{"b", "c"}, labelsOther},
		{"a label that the issue has not", []LabelEvent{put("b"), put("c")}, []string{"b"}, labelsOther},
		{"another spelling", []LabelEvent{put("B")}, []string{"b"}, labelsOther},
		{"no events, a label", nil, []string{"b"}, labelsOther},
		{"nothing at all", nil, nil, labelsNothing},
	} {
		if got := labelDoubt(&LabelHistory{Events: c.events, Complete: true}, c.carried); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestLabelsAlone(t *testing.T) {
	ResetForgeUse()
	defer ResetForgeUse()
	NoteLabelsAlone(labelsNothing, 0)
	if n, got := LabelsAlone(); n != 0 {
		t.Errorf("nothing was counted, but it says %q", got)
	}
	NoteLabelsAlone(labelsOther, 1)
	if n, got := LabelsAlone(); n != 1 || got != "1 label history was not taken from a shared answer: 1: "+labelsOther {
		t.Errorf("%d, %q", n, got)
	}
	NoteLabelsAlone(labelsNothing, 2)
	NoteLabelsAlone(labelsOther, 2)
	want := "5 label histories were not taken from a shared answer: 2: " + labelsNothing + "; 3: " + labelsOther
	if n, got := LabelsAlone(); n != 5 || got != want {
		t.Errorf("%d, %q, want %q", n, got, want)
	}
	ResetForgeUse()
	if n, got := LabelsAlone(); n != 0 {
		t.Errorf("a new run says %q", got)
	}
}

func TestEventsCut(t *testing.T) {
	issue := func(list string, n int) json.RawMessage {
		raw, _ := json.Marshal(map[string]any{"number": 7, list: map[string]any{"nodes": make([]any, n)}, "comments": map[string]any{"nodes": make([]any, 400)}})
		return raw
	}
	for _, c := range []struct {
		name   string
		issues map[string]json.RawMessage
		want   bool
	}{
		{"far below", map[string]json.RawMessage{"a0": issue("marks", 90), "a1": issue("marks", 90)}, false},
		{"one below", map[string]json.RawMessage{"a0": issue("marks", 100), "a1": issue("marks", 100), "a2": issue("marks", eventsSafe-201)}, false},
		{"as many as that", map[string]json.RawMessage{"a0": issue("marks", 100), "a1": issue("marks", 100), "a2": issue("marks", eventsSafe-200)}, true},
		{"another list", map[string]json.RawMessage{"a0": issue("other", 300)}, false},
		{"no issue", map[string]json.RawMessage{"a0": json.RawMessage("null"), "nameWithOwner": json.RawMessage(`"example-org/one"`)}, false},
	} {
		if got := eventsCut(c.issues, "marks"); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	if eventsSafe >= 310 {
		t.Error("the cap is 310")
	}
	for kind, most := range map[ItemKind]int{ItemLabelMarks: 25, ItemIssueRecord: 50} {
		if n := BatchSize(kind); n > most {
			t.Errorf("%s: %d issues in one query", kind, n)
		}
	}
}

// Every list of events has a field of its own, whose events count, or asks for the last one alone.
func TestEveryFieldOfEventsIsWatched(t *testing.T) {
	for kind, k := range itemBatchKinds {
		want := 0
		if eventFields[kind] != "" {
			want = 1
		}
		if got := strings.Count(k.selection, "timelineItems(") - strings.Count(k.selection, "timelineItems(last:1,"); got != want {
			t.Errorf("%s: %d fields of events, and %d are watched", kind, got, want)
		}
		if f := eventFields[kind]; f != "" && !slices.Contains(k.lists, f) {
			t.Errorf("%s has no list %s", kind, f)
		}
		if strings.Contains(k.selection, "CLOSED_EVENT") && strings.Contains(k.selection, "LABELED_EVENT") {
			t.Errorf("%s: closes and labels would share one cap", kind)
		}
	}
}

// The attestation batch reads all label events too, where one answer does not hold them.
func TestVerifierBatchAsksAgainForLabelEventsThatWereCut(t *testing.T) {
	root, base := verifierFixture(t, "gpt-6.1-sol")
	if _, err := IssueVerifierAttestation(root, base); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ noise, calls int }{{2, 4}, {12, 6}, {30, 18}} {
		t.Run(fmt.Sprint(c.noise), func(t *testing.T) {
			calls, widest := 0, 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var in struct {
					Query     string
					Variables map[string]any
				}
				_ = json.NewDecoder(r.Body).Decode(&in)
				stage := min(calls, 3)
				calls++
				data, left := map[string]any{}, 310
				for i := range verifierAttestationBatchCap {
					if in.Variables[fmt.Sprintf("use%d", i)] != true {
						continue
					}
					v := verifierBatchNode(base, int(in.Variables[fmt.Sprintf("n%d", i)].(float64)), stage)
					if stage == 3 {
						list := v["timelineItems"].(map[string]any)
						nodes := []any{}
						for j := range c.noise {
							nodes = append(nodes, map[string]any{"__typename": []string{"LabeledEvent", "UnlabeledEvent"}[j%2], "createdAt": "2026-10-16T09:00:00Z",
								"actor": map[string]any{"login": "ada", "__typename": "User", "databaseId": 2001}, "label": map[string]any{"name": "area"}})
						}
						nodes = append(nodes, list["nodes"].([]any)...)
						nodes = nodes[:min(left, len(nodes))]
						left -= len(nodes)
						list["nodes"] = nodes
					}
					data[fmt.Sprintf("a%d", i)] = v
				}
				if stage == 3 {
					widest = max(widest, 310-left)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": data}})
			}))
			t.Cleanup(srv.Close)
			var ns []int
			for n := 1; n <= verifierAttestationBatchCap; n++ {
				ns = append(ns, n)
			}
			got := VerifierAttestationBatchReader(&GitHubForge{Token: "fixture", BaseURL: srv.URL})(ForgeRepo{"example-org", "one"}, ns)
			for _, n := range ns {
				if got[n].Err != nil {
					t.Errorf("#%d: %v", n, got[n].Err)
				}
			}
			if calls != c.calls {
				t.Errorf("%d requests, want %d; the fullest answer had %d events", calls, c.calls, widest)
			}
		})
	}
}

// A used-up limit in one half of a cut answer stops the batch: no target is admitted or found without a
// stamp on half an answer, and nothing more is asked.
func TestVerifierBatchStopsAtALimitInOneHalf(t *testing.T) {
	root, base := verifierFixture(t, "gpt-6.1-sol")
	if _, err := IssueVerifierAttestation(root, base); err != nil {
		t.Fatal(err)
	}
	for _, refused := range []int{5, 6} { // the first half, and the second
		t.Run(fmt.Sprint(refused), func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var in struct{ Variables map[string]any }
				_ = json.NewDecoder(r.Body).Decode(&in)
				if calls++; calls == refused {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					_, _ = w.Write([]byte(`{"message":"API rate limit exceeded for installation"}`))
					return
				}
				data := map[string]any{}
				for i := range verifierAttestationBatchCap {
					if in.Variables[fmt.Sprintf("use%d", i)] != true {
						continue
					}
					v := verifierBatchNode(base, int(in.Variables[fmt.Sprintf("n%d", i)].(float64)), min(calls-1, 3))
					if calls == 4 { // full, so each half is asked for
						v["timelineItems"].(map[string]any)["nodes"] = make([]any, 9)
					}
					data[fmt.Sprintf("a%d", i)] = v
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": data}})
			}))
			t.Cleanup(srv.Close)
			var ns []int
			for n := 1; n <= 2*verifierAttestationBatchCap; n++ {
				ns = append(ns, n)
			}
			got := VerifierAttestationBatchReader(&GitHubForge{Token: "fixture", BaseURL: srv.URL})(ForgeRepo{"example-org", "one"}, ns)
			for _, n := range ns {
				if !ForgeLimitSpent(got[n].Err) {
					t.Errorf("#%d: %v", n, got[n].Err)
				}
			}
			if calls != refused {
				t.Errorf("%d requests, want %d", calls, refused)
			}
		})
	}
}

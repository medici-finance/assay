package evaluation

import (
	"strings"
	"testing"
)

// readset_s20_test.go — build-less-brittle/15, review S20: the three judge
// prerequisites that hold a read set's release once the recorder is on.
// Each test drives the judgement as recorded (the ON state) and asserts the
// refusal the prerequisite owns.

// regression: #7235
// TestReadSetIntroUnbound — a read set whose introducing commit's author is
// not bound to the verifier or a roster human (IntroBound false) is never
// judged: the row keeps today's scope, as with no read set at all.
func TestReadSetIntroUnbound(t *testing.T) {
	market := edit(".claude-plugin/marketplace.json", "{\"v\":2}\n")
	fx := newRsFx(t)
	fx.obs = func(o *ReadSetObservation) { o.IntroBound = false }
	c := fx.item(market)
	wantResult(t, "landing not bound", c, ResultWrongRevision, ".claude-plugin/marketplace.json")
	if strings.Contains(c.Reason, "read set") {
		t.Errorf("an unbound read set reached the reason: %s", c.Reason)
	}
	wantReleased(t, "landing bound", newRsFx(t).item(market))
}

// regression: #7235
// TestReadSetNoCompileStep — a go row whose read set declares no compile
// step (no build-family go-run) is could-not-check at another revision; a
// row that runs no go is not a go row; the exact revision is unaffected.
func TestReadSetNoCompileStep(t *testing.T) {
	fx := newRsFx(t)
	fx.entries = without(fx.entries, rsGoRun)
	wantResult(t, "go row, no go-run", fx.item(unreadOnly), ResultCouldNotCheck, ReasonNoCompileStep)
	wantReleased(t, "exact revision", fx.claimAt(fx.W))

	for cmd, want := range map[string]bool{
		"cd tools/x && go test ./...":    true,
		"/usr/local/go/bin/go vet ./...": true,
		"(go run ./cmd/x)":               true,
		"bash -c 'go build ./...'":       true,
		"grep -rn 'func A' tools/x/a.go": false,
		"make test":                      false,
		"cargo test --package gopher":    false,
		"./scripts/check.sh go1":         false, // its execs are the recorded go-run entries
	} {
		if got := commandRunsGo(cmd); got != want {
			t.Errorf("commandRunsGo(%q) = %v, want %v", cmd, got, want)
		}
	}
	for p, want := range map[string]bool{
		"go.mod": true, "tools/x/go.sum": true, "go.work": true, "a/go.work.sum": true,
		"tools/x/a.go": false, "go.mod.bak": false,
	} {
		if got := goModuleFile(p); got != want {
			t.Errorf("goModuleFile(%q) = %v, want %v", p, got, want)
		}
	}
}

// regression: #7235
// TestReadSetFloorAtItemRev — the compile-input floor is taken at the
// item's revision too: a file the same invocation compiles there, added
// after the witness and in no listed directory, is refused; a floor
// missing at the item's revision is could-not-check.
func TestReadSetFloorAtItemRev(t *testing.T) {
	added := edit("tools/x/c.go", "package x\n\nfunc C() int { return 3 }\n")
	fx := newRsFx(t)
	fx.entries = without(fx.entries, "list tools/x")
	wantResult(t, "compiled file added", fx.item(added), ResultWrongRevision,
		ReasonFloorOmits, "tools/x/c.go is compiled at the item's revision")

	w := newRsFx(t)
	w.build()
	floor, _ := treeFloor{w.repo}.GoFloor(w.W, rsGoRun)
	w.src = GoFloorMap{GoFloorKey(w.W, rsGoRun): floor}
	wantResult(t, "no floor at the item's revision", w.item(unreadOnly), ResultCouldNotCheck, ReasonFloorMissing)
}

// regression: #7235
// TestReadSetListKindChange — a listed directory's child that changes kind
// (a file now executable or a link, a directory now a file) stales the
// read set, though no name was added or removed.
func TestReadSetListKindChange(t *testing.T) {
	mode := func(p, m string) func(map[string]fakeEntry, map[string][]string) {
		return func(tr map[string]fakeEntry, _ map[string][]string) { tr[p] = fakeEntry{m, tr[p].content} }
	}
	for name, c := range map[string]struct {
		change func(map[string]fakeEntry, map[string][]string)
		want   string
	}{
		"file to exec":    {mode("tools/x/NOTES", "100755"), "(file to exec)"},
		"file to symlink": {mode("tools/x/NOTES", "120000"), "(file to symlink)"},
		"dir to file": {func(tr map[string]fakeEntry, _ map[string][]string) {
			delete(tr, "tools/x/testdata/in.txt")
			tr["tools/x/testdata"] = fakeEntry{"100644", "now a file\n"}
		}, "(dir to file)"},
	} {
		fx := newRsFx(t)
		fx.tree["tools/x/NOTES"] = fakeEntry{"100644", "notes\n"}
		fx.entries = without(fx.entries, "read tools/x/testdata/in.txt")
		wantReleased(t, name+": unrelated change", fx.item(unreadOnly))
		wantResult(t, name, fx.item(c.change), ResultWrongRevision, "listed the directory tools/x", "changed kind", c.want)
	}
}

// regression: #7235
// TestReadSetLegacyList — a read set written before listings recorded
// kinds (`list <dir>`) is still read, and refused as could-not-check with
// the stated reason; and a set listing one directory twice with other
// children is could-not-check too.
func TestReadSetLegacyList(t *testing.T) {
	fx := newRsFx(t)
	fx.legacyList = true
	wantResult(t, "legacy listing", fx.item(unreadOnly), ResultCouldNotCheck, ReasonListNoKinds)
	if _, _, err := ParseReadSet(fx.content); err != nil {
		t.Errorf("a legacy read set no longer parses: %v", err)
	}

	two := newRsFx(t)
	two.entries = append(two.entries, ListEntry("tools/x", map[string]string{"a.go": KindFile}))
	wantResult(t, "listed twice", two.item(unreadOnly), ResultCouldNotCheck, "twice with different children")
}

// regression: #7235
// TestListEntryRoundTrip — ListEntry and ParseListEntry agree, and a
// malformed listing body is refused, never read as a legacy one.
func TestListEntryRoundTrip(t *testing.T) {
	kids := map[string]string{"a.go": KindFile, "run.sh": KindExec, "l": KindSymlink, "sub": KindSubmodule, "d": KindDir, "q\"\x01é": KindFile}
	e := ListEntry("tools/x", kids)
	d, got, legacy, ok := ParseListEntry(e)
	if !ok || legacy || d != "tools/x" || len(got) != len(kids) {
		t.Fatalf("round trip of %q: %q %v legacy=%v ok=%v", e, d, got, legacy, ok)
	}
	for n, k := range kids {
		if got[n] != k {
			t.Errorf("child %q: %q, want %q", n, got[n], k)
		}
	}
	if d, _, legacy, ok := ParseListEntry("list tools/x"); !ok || !legacy || d != "tools/x" {
		t.Errorf("legacy form: %q legacy=%v ok=%v", d, legacy, ok)
	}
	for _, bad := range []string{
		`list {"dir":"tools/x"}`,
		`list {"dir":"tools/x","children":{},"x":1}`,
		`list {"dir":"tools/x","children":{"a":"fifo"}}`,
		`list {"dir":"tools/x","children":{"a/b":"file"}}`,
		`list {"dir":"tools/x","children":{"..":"dir"}}`,
		`list {"dir":"tools/x","children":{"":"file"}}`,
		`list {"dir":"../x","children":{}}`,
		`list {"dir":"tools/x","children":[]}`,
		`list {"dir":"tools/x","children":{"a":1}}`,
		`list {"dir":"tools/x","children":{}`,
		`list {"dir":"tools/x","children":{}} trailing`,
	} {
		if _, _, _, ok := ParseListEntry(bad); ok {
			t.Errorf("malformed listing %q was read", bad)
		}
		h := ReadSetHeader{Commit: strings.Repeat("a", 40), Command: ReadSetCommandDigest("x"), Brief: rsBrief, Row: "1"}
		if _, _, err := ParseReadSet(FormatReadSet(h, []string{bad})); err == nil {
			t.Errorf("a read set holding %q parsed", bad)
		}
	}
}

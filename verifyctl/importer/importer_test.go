package importer

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/yaml"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/check"
)

const briefFile = "docs/streams/s/brief-01a-name.md"

func newImporter(t *testing.T) *Importer {
	t.Helper()
	dir := t.TempDir()
	for f, text := range map[string]string{
		"r/tools/x/go.mod": "module x\n", "r/go.work": "", "sib/go.work": "go 1.25\n\nuse (\n\t./a\n\t./b // two\n)\n", "sib/a/go.mod": "module a\n", "sib/c/go.mod": "module c\n",
	} {
		p := filepath.Join(dir, f)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if text != "" {
			_ = os.WriteFile(p, []byte(text), 0o644)
		}
	}
	return &Importer{Repo: "o/r", Root: filepath.Join(dir, "r"), Tools: ParseTools(DefaultTools), Image: "verify-runner", Timeout: time.Minute,
		Guards: map[string]string{}, Siblings: map[string]Sibling{"sib": {Repo: "o/sib", At: "pin:.versions", Dir: filepath.Join(dir, "sib")}, "late": {Repo: "o/late", At: "main", Dir: dir}}}
}

// table is a brief with the rows given as "id|command|expect".
func table(rows ...string) string {
	var b strings.Builder
	b.WriteString("---\nid: s/01a\n---\n# T\n\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n")
	for _, r := range rows {
		f := strings.SplitN(r, "|", 2)
		cmd, expect := f[1][:strings.LastIndex(f[1], "|")], f[1][strings.LastIndex(f[1], "|")+1:]
		b.WriteString("| " + f[0] + " | `" + strings.ReplaceAll(cmd, "|", `\|`) + "` | " + expect + " |\n")
	}
	return b.String() + "\n## Evidence\n"
}

func importRow(t *testing.T, im *Importer, command, expect string) (*v1alpha1.Check, []Reason) {
	t.Helper()
	res, err := im.Import(briefFile, table("1|"+command+"|"+expect))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Skipped) > 0 {
		return nil, res.Skipped[0].Reasons
	}
	c, err := check.Parse(res.Files["1.yaml"])
	if err != nil {
		t.Fatal(err)
	}
	return &c, nil
}

func TestCommands(t *testing.T) {
	const pass = `--- PASS: TestA `
	for name, c := range map[string]struct{ command, kind string }{
		"plain":                      {"test -f x", ""},
		"tool not in the image":      {"docker ps", "tool"},
		"tool behind env":            {"env A=1 timeout 5 docker ps", "tool"},
		"tool behind bash -c":        {"bash -c 'docker ps'", "tool"},
		"tool behind xargs":          {"ls | xargs -n 1 docker", "tool"},
		"tool behind find":           {"find . -exec docker {} +", "tool"},
		"tool in a substitution":     {`test "$(docker ps)" = x`, "tool"},
		"tool in a function":         {"f() { docker ps; }; f", "tool"},
		"tool after a function":      {"f() { true; } && docker ps", "tool"},
		"tool in a trap":             {"trap 'docker ps' EXIT; true && test -f x", "tool"},
		"tool in a condition":        {"if docker ps; then ls; fi", "tool"},
		"tool by absolute path":      {"/opt/x/tool", "tool"},
		"own binary":                 {`d=$(mktemp -d) && cp x "$d/t" && "$d/t"`, ""},
		"program in a variable":      {`x=$(cat f); "$x" go`, "command"},
		"unset variable":             {`test -n "$SOME_TOKEN"`, "variable"},
		"variable with a default":    {`test -n "${SOME_TOKEN:-x}"`, ""},
		"variable the check sets":    {`d=1; test "$d" = 1`, ""},
		"variable the Pod sets":      {`test -n "$GOPROXY"`, ""},
		"the delivery's own commit":  {`test "$(git rev-parse HEAD)" != "$DELIVERY_BASE"`, "guard"},
		"eval":                       {`eval "$(cat x)"`, "command"},
		"not bash":                   {"if true", "command"},
		"ends in an echo":            {"grep x y; echo done", "command"},
		"network":                    {"curl https://example.com/x", "network"},
		"loopback":                   {"curl http://127.0.0.1:80/x", ""},
		"git fetch":                  {"git -C . fetch origin", "network"},
		"go install":                 {"cd tools/x && go install ./...", "network"},
		"undeclared sibling":         {"grep x ../other/y", "repository"},
		"undeclared sibling by cd":   {"cd .. && cd other && ls", "repository"},
		"undeclared sibling by path": {"grep x /src/other/y", "repository"},
		"declared sibling":           {"grep x ../sib/y", ""},
		"fixed commit":               {"git show 0123abc:x", "guard"},
		"consumers":                  {"statusgen --consumers --base 0 --delivery 1", "guard"},
		"consumers, moving base":     {"statusgen --consumers", "moving-base"},
		"consumers as a verb":        {"statusgen consumers --base 0 --delivery 1", "guard"},
		"go without a module":        {"go vet ./...", "module"},
		"go outside the sources":     {`d=$(mktemp -d) && cd "$d" && go vet ./...`, "module"},
		"go script":                  {"go run x/y.go", ""},
		"go test, no -run":           {"cd tools/x && go test ./...", "go-test"},
		"go test, not anchored":      {"cd tools/x && go test -run TestA .", "go-test"},
		"go test, half anchored":     {"cd tools/x && go test -v -run '^TestA|TestB$' .", "go-test"},
		"go test, quiet":             {"cd tools/x && go test -run '^TestA$' .", "go-test"},
		"go test -v":                 {"cd tools/x && go test -v -run '^TestA$' .", ""},
		"go test in a group":         {"cd tools/x && go test -v -run '^(TestA|TestB)$' .", ""},
		"go test, output hidden":     {"cd tools/x && go test -v -run '^TestA$' . > /dev/null", "go-test"},
		"go test, exit ignored":      {"cd tools/x && { go test -v -run '^TestA$' . || true; }", "go-test"},
		"go test and grep":           {"cd tools/x && go test -v -run '^TestA$' . > /tmp/o && grep -e '" + pass + "' /tmp/o", ""},
		"go test, grep of another":   {"cd tools/x && go test -v -run '^TestB$' . > /tmp/o && grep -e '" + pass + "' /tmp/o", "go-test"},
		"go test, grep ignored":      {"cd tools/x && go test -v -run '^TestA$' . > /tmp/o; grep -e '" + pass + "' /tmp/o; true && test -f x", "go-test"},
		"go test, grep inverted":     {"cd tools/x && go test -v -run '^TestA$' . > /tmp/o && grep -v -e '" + pass + "' /tmp/o", "go-test"},
		"go test, grep negated":      {"cd tools/x && go test -v -run '^TestA$' . > /tmp/o && ! grep -e '" + pass + "' /tmp/o", "go-test"},
		"go test, grep of either":    {"cd tools/x && go test -v -run '^(TestA|TestB)$' . > /tmp/o && grep -E '--- PASS: (TestA|TestB) ' /tmp/o", "go-test"},
		"go test, grep of a pair":    {"cd tools/x && go test -v -run '^TestA$' . > /tmp/o && grep -E '--- PASS: (TestA|TestC) ' /tmp/o", "go-test"},
		"go test, early exit":        {"cd tools/x && go test -v -run '^TestA$' . > /tmp/o; test -f x && exit 0; grep -e '" + pass + "' /tmp/o", "go-test"},
		"go test, status kept":       {`cd tools/x && go test -v -run '^TestA$' . > /tmp/o && grep -e '` + pass + `' /tmp/o; s=$?; tail /tmp/o; test $s -eq 0`, ""},
		"go test, status lost":       {`cd tools/x && go test -v -run '^TestA$' . > /tmp/o && grep -e '` + pass + `' /tmp/o; s=$?; tail /tmp/o; s=0; test $s -eq 0`, "go-test"},
		"go test, status reversed":   {`cd tools/x && go test -v -run '^TestA$' . > /tmp/o && grep -e '` + pass + `' /tmp/o; s=$?; tail /tmp/o; test $s -eq 1`, "go-test"},
		"go test, or exit":           {"cd tools/x; go test -v -run '^TestA$' . > /tmp/o; grep -e '" + pass + "' /tmp/o || exit 1; ls", ""},
		"go test, or exit in if":     {"cd tools/x; go test -v -run '^TestA$' . > /tmp/o; if test -f x; then grep -e '" + pass + "' /tmp/o || exit 1; fi", "go-test"},
		"go test, unique count":      {`cd tools/x && go test -v -run '^(TestA|TestB)$' . > /tmp/o && test "$(grep -E 'PASS: (TestA|TestB) ' /tmp/o | sort -u -k3,3 | wc -l)" -eq 2`, ""},
		"go test, plain count":       {`cd tools/x && go test -v -run '^(TestA|TestB)$' ./... > /tmp/o && test "$(grep -c -E 'PASS: (TestA|TestB) ' /tmp/o)" -eq 2`, "go-test"},
		"go test, count of one name": {`cd tools/x && go test -v -run '^TestA$' ./... > /tmp/o && test "$(grep -c 'PASS: TestA ' /tmp/o)" -eq 5`, ""},
		"go test, count of none":     {`cd tools/x && go test -v -run '^TestA$' . > /tmp/o && test "$(grep -c 'PASS: TestA ' /tmp/o)" -eq 0`, "go-test"},
	} {
		_, why := importRow(t, newImporter(t), c.command, "exit 0")
		var kinds []string
		for _, r := range why {
			kinds = append(kinds, r.Kind)
		}
		if c.kind == "" && len(why) > 0 || c.kind != "" && !slices.Contains(kinds, c.kind) {
			t.Errorf("%s: %v, want %q", name, why, c.kind)
		}
	}
}

func TestExpect(t *testing.T) {
	empty := ""
	const consumers = `^summary: `
	for cell, want := range map[string]*v1alpha1.Expect{
		"exit 0":                                    {},
		"Exit code 3.":                              {Exit: 3},
		"exit zero":                                 {},
		"exit 0 — note: the file is there":          {},
		"exit 0 — the file is there":                nil,
		"exit 0 (not on Windows)":                   nil,
		"exit 0 on the second run":                  nil,
		"exit 0 and exit 1":                         nil,
		"exit 137":                                  nil,
		"non-zero exit":                             nil,
		"note: nothing asserted":                    nil,
		"the tool refuses":                          nil,
		"output is `a.b`":                           {Output: &v1alpha1.OutputMatch{Regex: `^\s*a\.b\s*$`}},
		"output is `a` and output is `b`":           nil,
		"exit 1; output contains `a`, `b`":          {Exit: 1, Output: &v1alpha1.OutputMatch{Contains: []string{"a", "b"}}},
		"output contains \"--- PASS: T\"":           {Output: &v1alpha1.OutputMatch{Contains: []string{"--- PASS: T ("}}},
		"output does not contain `a`":               {Output: &v1alpha1.OutputMatch{Absent: []string{"a"}}},
		"no output":                                 {Output: &v1alpha1.OutputMatch{Equals: &empty}},
		"≥ 2":                                       {Output: &v1alpha1.OutputMatch{Number: ">=2"}},
		"output is `3` or more":                     {Output: &v1alpha1.OutputMatch{Number: ">=3"}},
		"≥ 2 of them":                               nil,
		"exactly one matching line":                 {Output: &v1alpha1.OutputMatch{Lines: "1"}},
		"at least 2 lines":                          {Output: &v1alpha1.OutputMatch{Lines: ">=2"}},
		"no matching lines":                         {Output: &v1alpha1.OutputMatch{Lines: "0"}},
		"4 corroborated, 0 disproved, 1 unchecked":  {Output: &v1alpha1.OutputMatch{Regex: consumers + `4 corroborated, 0 disproved, 1 unchecked`}},
		"at least one corroborated and 0 disproved": {Output: &v1alpha1.OutputMatch{Regex: consumers + `[1-9]\d* corroborated, 0 disproved, `}},
		"the named tests report PASS":               nil, // the command names no test
	} {
		c, why := importRow(t, newImporter(t), "test -f x", cell)
		switch {
		case want == nil && c != nil:
			t.Errorf("%q was read as %+v %+v", cell, c.Expect, c.Expect.Output)
		case want != nil && c == nil:
			t.Errorf("%q is refused: %v", cell, why)
		case want != nil && !reflect.DeepEqual(c.Expect, *want):
			t.Errorf("%q is %+v %+v", cell, c.Expect, c.Expect.Output)
		}
	}
	for cell, ok := range map[string]bool{"both named tests pass": true, "three named tests pass": false, "each test reports PASS": true} {
		c, why := importRow(t, newImporter(t), "cd tools/x && go test -v -run '^(TestA|TestB)$' .", cell)
		if (c != nil) != ok {
			t.Errorf("%q: %v", cell, why)
		}
		if c != nil && !slices.Equal(c.Expect.Output.Contains, []string{"--- PASS: TestA (", "--- PASS: TestB ("}) {
			t.Errorf("%q: a test that did not run would pass: %+v", cell, c.Expect.Output)
		}
	}
}

func TestCells(t *testing.T) {
	head := "## Verify\n\n| # | Class | Env | Shell | Command | Expect |\n|---|---|---|---|---|---|\n"
	for row, kind := range map[string]string{
		"| 1 | check | tree | sh | `ls` | exit 0 |":                                "",
		"| ../1 | check |  |  | `ls` | exit 0 |":                                   "id",
		"| 1 | check:ci |  |  | `ls` | exit 0 |":                                   "",
		"| 1 | gate:human |  |  | `ls` | exit 0 |":                                 "person",
		"| 1 | gate:model |  |  | `ls` | exit 0 |":                                 "model",
		"| 1 | check:cluster |  |  | `ls` | exit 0 |":                              "live",
		"| 1 | check | service:db |  | `ls` | exit 0 |":                            "live",
		"| 1 | check |  | pwsh | `ls` | exit 0 |":                                  "tool",
		"| 1 | check |  |  | `# see the runbook` | exit 0 |":                       "command",
		"| 1 | check |  |  | `ls` | exit 0 |\n| 1 | check |  |  | `ls` | exit 0 |": "id",
	} {
		res, err := newImporter(t).Import(briefFile, head+row+"\n")
		if err != nil {
			t.Errorf("%s: %v", row, err)
			continue
		}
		if kind == "" && len(res.Files) != 1 || kind != "" && (len(res.Files) != 0 || res.Skipped[0].Reasons[0].Kind != kind) {
			t.Errorf("%s: %d files, %v, want %q", row, len(res.Files), res.Skipped, kind)
		}
	}
	for name, text := range map[string]string{"docs/streams/s/README.md": head, briefFile: "# no table\n"} {
		if _, err := newImporter(t).Import(name, text); err == nil {
			t.Errorf("%s was imported", name)
		}
	}
}

func TestCheckFile(t *testing.T) {
	im := newImporter(t)
	im.Guards["2"] = "the file is older than the change"
	brief := table(
		`1|MODE=strict python3 -I 'a b.py'|exit 3`,
		`2|cd ../sib/a && go vet ./... && GOWORK=off go -C ../c vet . || exit 1; cd ../../r/tools/x && go vet .|exit 0`,
		`3|grep x ../late/y|exit 0`)
	res, err := im.Import(briefFile, brief)
	if err != nil || len(res.Skipped) > 0 {
		t.Fatal(err, res.Skipped)
	}
	digests, _ := RowDigests(brief)
	if got := string(res.Files["1.yaml"]); got != strings.Replace(`apiVersion: assay.dev/check/v1
converted-from: docs/streams/s/brief-01a-name.md#1@DIGEST
discriminates: base
expect:
  exit: 3
id: s/01a#1
image: verify-runner
intent: exit 3
lane: offline
row-digest: DIGEST
run:
  argv:
  - python3
  - -I
  - a b.py
  env:
    MODE: strict
  timeout: 1m0s
sources:
- at: subject
  path: /src/r
  repo: o/r
`, "DIGEST", digests["1"], 2) {
		t.Errorf("got:\n%s", got)
	}
	var c v1alpha1.Check
	if err := yaml.Unmarshal(res.Files["2.yaml"], &c); err != nil {
		t.Fatal(err)
	}
	if !c.Run.Shell || !slices.Equal(c.Run.Argv[:4], []string{"bash", "-o", "pipefail", "-c"}) || strings.Contains(c.Run.Argv[4], `\|`) {
		t.Errorf("run is %+v", c.Run)
	}
	if want := []v1alpha1.CheckSource{{Repo: "o/r", At: "subject", Path: "/src/r", Modules: []string{"tools/x"}},
		{Repo: "o/sib", At: "pin:.versions", Path: "/src/sib", Modules: []string{"a", "b", "c"}}}; !reflect.DeepEqual(c.Sources, want) {
		t.Errorf("sources are %+v", c.Sources)
	}
	if c.Discriminates != "guard" || c.GuardReason != im.Guards["2"] {
		t.Errorf("%s: %q", c.Discriminates, c.GuardReason)
	}
	if !slices.Equal(res.Main, []string{"s/01a#3"}) {
		t.Errorf("checks at main: %v", res.Main)
	}
}

func TestWrite(t *testing.T) {
	root, im := t.TempDir(), newImporter(t)
	dir := filepath.Join(root, "docs/streams/s/checks/01a")
	read := func() map[string]string {
		got := map[string]string{}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			raw, _ := os.ReadFile(filepath.Join(dir, e.Name()))
			got[e.Name()] = string(raw)
		}
		return got
	}
	write := func(d *Delivery, rows ...string) []string {
		t.Helper()
		res, err := im.Import(briefFile, table(rows...))
		if err != nil {
			t.Fatal(err)
		}
		stale, err := res.Write(root, d)
		if err != nil {
			t.Fatal(err)
		}
		return stale
	}
	b, h := strings.Repeat("b", 40), strings.Repeat("a", 40)
	rows := []string{"1|A=1 B=2 C=3 ls|exit 0", "2|docker ps|exit 0", "3|ls ../late ../sib|exit 0"}
	write(&Delivery{Base: b, Head: h}, rows...)
	first := read()
	if len(first) != 4 || first["delivery.yaml"] != "apiVersion: assay.dev/delivery/v1\nbase: "+b+"\nhead: "+h+"\n" || !strings.Contains(first[Unconverted], `"row": "2"`) || !strings.Contains(first[Unconverted], `"digest": "sha256:`) {
		t.Fatalf("wrote %v", first)
	}
	for range 20 {
		write(&Delivery{Base: b, Head: h}, rows...)
		if got := read(); !reflect.DeepEqual(got, first) {
			t.Fatalf("a second import wrote %v, not %v", got, first)
		}
	}
	if stale := write(nil, "1|ls|exit 0"); !slices.Equal(stale, []string{"docs/streams/s/checks/01a/3.yaml"}) {
		t.Errorf("stale: %v", stale)
	}
	got := read()
	if got["delivery.yaml"] != first["delivery.yaml"] || got["3.yaml"] == "" {
		t.Error("the import removed a file that a person has to decide about")
	}
	if got[Unconverted] != "" {
		t.Error("every row converts now, but the list of unconverted rows is still there")
	}
	res, _ := im.Import(briefFile, table(rows...))
	for _, d := range []Delivery{{Head: "main"}, {Head: h, Base: "abc"}} {
		if _, err := res.Write(root, &d); err == nil {
			t.Errorf("%+v was written", d)
		}
	}
}

func TestRowIDs(t *testing.T) {
	other := strings.Replace(table("2|ls|exit 0"), "\n## Evidence", "| 1b | | |\n\n| # | Command (prod) | Expect |\n|---|---|---|\n| A1 | `kubectl get x` | one |\n\n| Failure | Caught by |\n|---|---|\n| a | 1 |\n\n## Evidence", 1)
	if ids, err := RowIDs(other); err != nil || !slices.Equal(ids, []string{"2", "1b", "A1"}) {
		t.Errorf("%q, %v", ids, err)
	}
	res, err := newImporter(t).Import(briefFile, other)
	if err != nil || len(res.Files) != 1 || len(res.Skipped) != 2 || res.Skipped[0].ID != "1b" || res.Skipped[1].ID != "A1" {
		t.Errorf("rows the reader leaves out: %v %v", res.Skipped, err)
	}
	for name, text := range map[string]string{
		"front matter": "---\nid: x\n## Verify\n",
		"no table":     "# T\n\n## Verify\n\nlater\n",
		"no section":   "# T\n",
		"no number":    table("1|ls|exit 0", "|ls|exit 0"),
		"no # column":  "## Verify\n\n| Command | Expect |\n|---|---|\n| `ls` | exit 0 |\n",
		"twice":        table("1|ls|exit 0", "1|ls|exit 0"),
		"plain name":   table("7 (later)|ls|exit 0"),
	} {
		if ids, err := RowIDs(text); err == nil {
			t.Errorf("%s gave %q", name, ids)
		}
		if d, err := RowDigests(text); err == nil {
			t.Errorf("%s gave %q", name, d)
		}
	}
}

func TestRowDigests(t *testing.T) {
	head := "## Verify\n\n| # | Class | Env | Shell | Command | Expect |\n|---|---|---|---|---|---|\n"
	of := func(row string) string {
		t.Helper()
		d, err := RowDigests(head + row + "\n")
		if err != nil || len(d) != 1 {
			t.Fatal(d, err)
		}
		return d["1"]
	}
	first := of("| 1 | check | tree | sh | `ls` | exit 0 |")
	if of("| **1** |  check | tree | sh |   `ls` | exit 0 |") != first {
		t.Error("column padding changed the digest")
	}
	for _, row := range []string{
		"| 1 | gate:human | tree | sh | `ls` | exit 0 |", "| 1 | check | host | sh | `ls` | exit 0 |", "| 1 | check | tree | pwsh | `ls` | exit 0 |",
		"| 1 | check | tree | sh | `ls -a` | exit 0 |", "| 1 | check | tree | sh | `ls` by hand | exit 0 |", "| 1 | check | tree | sh | `ls` | exit 1 |",
	} {
		if of(row) == first {
			t.Errorf("%s has the digest of another row", row)
		}
	}
}

func TestAmend(t *testing.T) {
	im, brief := newImporter(t), table("1|# see the runbook|a person looks", "2|ls|exit 0")
	digests, _ := RowDigests(brief)
	im.Amend = map[string]Amendment{"1": {Command: `grep "a|b" 'c\|d'`, Expect: "exit 0", Reason: "docker is not needed"}}
	res, err := im.Import(briefFile, brief)
	if err != nil || len(res.Files) != 2 {
		t.Fatal(err, res.Skipped)
	}
	c, err := check.Parse(res.Files["1.yaml"])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.Run.Argv, []string{"grep", "a|b", `c\|d`}) {
		t.Errorf("argv %q", c.Run.Argv)
	}
	if c.Amended != "command and expect: docker is not needed" || c.Intent != "a person looks" || c.ConvertedFrom != Origin(briefFile, "1", digests["1"]) {
		t.Errorf("a person cannot see how the check differs from its row: %+v", c)
	}
	if c, _ := check.Parse(res.Files["2.yaml"]); c.Amended != "" {
		t.Errorf("row 2 was not amended: %q", c.Amended)
	}
	for name, a := range map[string]map[string]Amendment{
		"no such row": {"3": {Command: "ls", Reason: "x"}}, "no reason": {"1": {Command: "ls"}}, "no change": {"1": {Reason: "x"}},
	} {
		im.Amend = a
		if _, err := im.Import(briefFile, brief); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestDiffers(t *testing.T) {
	im := newImporter(t)
	im.Guards["3"] = "older than the change"
	im.Amend = map[string]Amendment{"4": {Command: "ls", Reason: "no docker"}}
	brief := table(`1|MODE=strict python3 -I 'a b.py'|exit 3`, `2|cd ../sib/a && go vet ./...|exit 0`, `3|grep x ../late/y|exit 0`, `4|docker ps|exit 0`)
	res, err := im.Import(briefFile, brief)
	if err != nil || len(res.Files) != 4 {
		t.Fatal(err, res.Skipped)
	}
	parse := func(row string) v1alpha1.Check {
		c, err := check.Parse(res.Files[row+".yaml"])
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	for _, row := range []string{"1", "2", "3"} {
		if d, err := Differs(parse(row), brief); d != "" || err != nil {
			t.Errorf("row %s as imported: %q, %v", row, d, err)
		}
	}
	for name, c := range map[string]struct {
		row  string
		edit func(*v1alpha1.Check)
		want string
	}{
		"what a row does not say": {"2", func(c *v1alpha1.Check) {
			c.Image, c.Run.Timeout.Duration, c.Triggers, c.Sources[0].Modules, c.Sources[1].At = "other", time.Hour, []string{"a"}, nil, "pin:x"
		}, ""},
		"argv":                {"1", func(c *v1alpha1.Check) { c.Run.Argv[2] = "b.py" }, "run"},
		"env":                 {"1", func(c *v1alpha1.Check) { c.Run.Env = nil }, "run"},
		"exit":                {"1", func(c *v1alpha1.Check) { c.Expect.Exit = 0 }, "expect"},
		"lane":                {"1", func(c *v1alpha1.Check) { c.Lane = "online" }, "lane"},
		"output":              {"1", func(c *v1alpha1.Check) { c.Expect.Output = &v1alpha1.OutputMatch{Regex: "x"} }, "expect"},
		"fixture":             {"1", func(c *v1alpha1.Check) { c.Fixtures = []v1alpha1.Fixture{{Name: "a", Ref: "git:a"}} }, "fixtures"},
		"another source":      {"2", func(c *v1alpha1.Check) { c.Sources[1].Path = "/src/x" }, "sources"},
		"a source less":       {"2", func(c *v1alpha1.Check) { c.Sources = c.Sources[:1] }, "the row cannot be converted: reads /src/sib"},
		"amended line gone":   {"4", func(c *v1alpha1.Check) { c.Amended = "" }, "run"},
		"guard and base both": {"3", func(c *v1alpha1.Check) { c.Discriminates = "base" }, "discriminates"},
	} {
		got := parse(c.row)
		c.edit(&got)
		if d, err := Differs(got, brief); err != nil || c.want == "" && d != "" || !strings.HasPrefix(d, c.want) {
			t.Errorf("%s: %q, %v; want %q", name, d, err, c.want)
		}
	}
	if d, err := Differs(parse("1"), table("9|ls|exit 0")); err == nil {
		t.Errorf("a row the brief does not have: %q", d)
	}
}

// The controller refuses code in an argument unless the check says so.
func TestCodeInAnArgumentIsDeclared(t *testing.T) {
	for command, shell := range map[string]bool{"python3 -c 'print(1)'": true, "timeout 5 ls": true, "grep -c x y": false} {
		c, why := importRow(t, newImporter(t), command, "exit 0")
		if c == nil || c.Run.Shell != shell || c.Run.Argv[0] == "bash" {
			t.Errorf("%s: %+v %v", command, c, why)
		}
	}
}

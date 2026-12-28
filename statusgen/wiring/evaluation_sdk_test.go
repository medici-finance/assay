package wiring

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/statusgen/evaluation"
)

const (
	statusgenPath    = "github.com/medici-finance/assay/statusgen"
	statusgenVersion = "v0.0.0-20261011000000-000000000000"
)

// publish writes the module in dir into a GOPROXY=file:// layout, as a release of it would be.
func publish(t *testing.T, proxy, dir, module, version string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	src := os.DirFS(dir)
	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && p != "." && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")):
			return fs.SkipDir
		case d.IsDir() || p != "go.mod" && (path.Ext(p) != ".go" || strings.HasSuffix(p, "_test.go")):
			return nil
		}
		b, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		w, err := zw.Create(module + "@" + version + "/" + p)
		if err == nil {
			_, err = w.Write(b)
		}
		return err
	})
	if err == nil {
		err = zw.Close()
	}
	mod, merr := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil || merr != nil {
		t.Fatal(err, merr)
	}
	base := filepath.Join(proxy, filepath.FromSlash(module), "@v")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string][]byte{
		"list": []byte(version + "\n"), version + ".zip": buf.Bytes(), version + ".mod": mod,
		version + ".info": []byte(`{"Version":"` + version + `","Time":"2026-10-11T00:00:00Z"}`),
	} {
		if err := os.WriteFile(filepath.Join(base, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const evaluationConsumer = `package main

import (
	"fmt"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

func main() {
	for _, w := range evaluation.OutcomeWords() {
		fmt.Println(w, evaluation.ClassifyOutcome(w))
	}
	fmt.Println(evaluation.SplitBriefKey("alpha/01"))
	_, _, err := evaluation.SplitBriefKey("../01")
	fmt.Println(err != nil, evaluation.ReadSetDigest([]byte("x")))
}
`

// TestEvaluationExternalConsumer: tools outside this repository read the outcomes of a run with the
// published module alone. The consumer finds nothing but this checkout's modules, and no cache.
func TestEvaluationExternalConsumer(t *testing.T) {
	if testing.Short() {
		t.Skip("builds modules")
	}
	manifest, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(manifest), "tools/desk") {
		t.Errorf("statusgen/go.mod names something under tools/desk:\n%s", manifest)
	}
	proxy := t.TempDir()
	publish(t, proxy, ".", statusgenPath, statusgenVersion)
	for _, m := range regexp.MustCompile(`(?m)^replace (\S+) => (\S+)$`).FindAllStringSubmatch(string(manifest), -1) {
		if !strings.HasPrefix(m[2], "../") {
			t.Errorf("statusgen/go.mod replaces %s with %s, which is no module beside it", m[1], m[2])
			continue
		}
		publish(t, proxy, m[2], m[1], "v0.0.0-00010101000000-000000000000")
	}
	consume := func(t *testing.T, proxy, version, program string) (string, error) {
		dir, bin := t.TempDir(), filepath.Join(t.TempDir(), "consumer")
		mod := "module example.test/consumer\n\ngo 1.27.0\n\nrequire " + statusgenPath + " " + version + "\n"
		for name, text := range map[string]string{"go.mod": mod, "main.go": program} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command("go", "build", "-o", bin, ".")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod -modcacherw", "GOPROXY=file://"+filepath.ToSlash(proxy),
			"GOSUMDB=off", "GONOSUMDB=*", "GOPRIVATE=", "GONOPROXY=none", "GOTOOLCHAIN=local", "GOMODCACHE="+t.TempDir())
		if out, err := goquiet.Cmd(cmd).CombinedOutput(); err != nil {
			return string(out), err
		}
		if after, err := os.ReadFile(filepath.Join(dir, "go.mod")); err != nil || strings.Contains(string(after), "replace") {
			t.Errorf("the consumer's go.mod after the build (%v):\n%s", err, after)
		}
		out, err := exec.Command(bin).CombinedOutput()
		return string(out), err
	}

	var want strings.Builder
	for _, w := range evaluation.OutcomeWords() {
		want.WriteString(w + " " + fmt.Sprint(evaluation.ClassifyOutcome(w)) + "\n")
	}
	want.WriteString("alpha 01 <nil>\ntrue " + evaluation.ReadSetDigest([]byte("x")) + "\n")
	if out, err := consume(t, proxy, statusgenVersion, evaluationConsumer); err != nil || out != want.String() {
		t.Errorf("the consumer (%v) printed\n%s\nwant\n%s", err, out, want.String())
	}
	const later = "v0.0.0-20261011000000-000000000001"
	for name, c := range map[string]struct{ proxy, version, program, says string }{
		"nothing published":     {t.TempDir(), statusgenVersion, evaluationConsumer, "reading file://"},
		"another version":       {proxy, later, evaluationConsumer, "reading file://"},
		"what it does not have": {proxy, statusgenVersion, strings.Replace(evaluationConsumer, "SplitBriefKey", "Admit", 1), "undefined: evaluation.Admit"},
	} {
		if out, err := consume(t, c.proxy, c.version, c.program); err == nil || !strings.Contains(out, c.says) {
			t.Errorf("%s: %v, without %q:\n%s", name, err, c.says, out)
		}
	}
}

package main

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitquiet/goquiet"
)

// The witness skew tests' baseline when $SG_OLD_BIN is unset (#9158).
//
// CI exports SG_OLD_BIN from statusgen/fetch-baseline.sh. A lane that runs
// `go test ./...` with no such step, the verify-runner container lane among
// them (its rows inherit only an allow-listed environment and have no
// network), used to FAIL both skew tests on the missing variable alone. The
// tests still never skip. Without SG_OLD_BIN they build the same baseline the
// release runner builds (fetch-baseline.sh --from-source): the statusgen
// module at the commit that script pins, read from this checkout's own git
// history and built offline from the module cache. If the commit is absent,
// or the build cannot resolve its modules, the test fails, naming why.
//
// The baseline's module set is a module root of its own,
// testdata/skewbaseline, listed in images/verify-runner/go-module-roots.txt,
// so the lane's module cache holds it. TestSkewBaselineModSet keeps that
// module's requirements equal to the baseline's.

// fetchBaselineScript is the one place the pinned baseline commit is written.
const fetchBaselineScript = "fetch-baseline.sh"

// skewBaselineModDir is the module root that carries the baseline's module set.
const skewBaselineModDir = "testdata/skewbaseline"

// skewBaselineDirs are the paths the baseline tree needs to build: statusgen
// and the two modules its go.mod replaces with a sibling directory.
var skewBaselineDirs = []string{"statusgen", "forgeread", "perfrec"}

var tagCommitRe = regexp.MustCompile(`(?m)^readonly tag_commit="([0-9a-f]{40})"$`)

// pinnedBaselineCommit reads the commit fetch-baseline.sh pins.
func pinnedBaselineCommit() (string, error) {
	raw, err := os.ReadFile(fetchBaselineScript)
	if err != nil {
		return "", err
	}
	m := tagCommitRe.FindAllStringSubmatch(string(raw), -1)
	if len(m) != 1 {
		return "", fmt.Errorf("%s pins %d tag_commit lines, want exactly 1", fetchBaselineScript, len(m))
	}
	return m[0][1], nil
}

var skewBaseline sharedBuild

// skewBaselineBin returns the baseline built from source, once per test binary.
func skewBaselineBin(t *testing.T) string {
	t.Helper()
	skewBaseline.once.Do(func() {
		skewBaseline.path, skewBaseline.out, skewBaseline.err = buildSkewBaseline()
	})
	if skewBaseline.err != nil {
		t.Fatalf("SG_OLD_BIN is unset and the pinned baseline could not be built from this checkout: %v\n%s\n(point SG_OLD_BIN at the previous release binary: statusgen/fetch-baseline.sh fetches it; this test never skips)", skewBaseline.err, skewBaseline.out)
	}
	return skewBaseline.path
}

func buildSkewBaseline() (bin string, out []byte, err error) {
	sha, err := pinnedBaselineCommit()
	if err != nil {
		return "", nil, err
	}
	got, err := exec.Command("git", "rev-parse", "--verify", "--quiet", sha+"^{commit}").Output()
	if err != nil || strings.TrimSpace(string(got)) != sha {
		return "", nil, fmt.Errorf("commit %s is not in this checkout's git history (%v)", sha, err)
	}
	dir, err := os.MkdirTemp(sharedBuildTmp, "statusgen-skew-baseline-")
	if err != nil {
		return "", nil, err
	}
	skewBaseline.dir = dir
	src := filepath.Join(dir, "src")
	if err := extractGitTree(sha, skewBaselineDirs, src); err != nil {
		return "", nil, err
	}
	defer func() { _ = os.RemoveAll(src) }()
	bin = filepath.Join(dir, "statusgen-baseline")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", bin, ".")
	cmd.Dir = filepath.Join(src, "statusgen")
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err = goquiet.Cmd(cmd).CombinedOutput()
	if err != nil {
		return "", out, fmt.Errorf("go build of the baseline at %s: %w", sha, err)
	}
	return bin, out, nil
}

// extractGitTree writes the paths of commit sha into dest with `git archive`,
// regular files and directories only.
func extractGitTree(sha string, paths []string, dest string) error {
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return fmt.Errorf("git rev-parse --show-toplevel: %w", err)
	}
	cmd := exec.Command("git", append([]string{"archive", "--format=tar", sha, "--"}, paths...)...)
	cmd.Dir = strings.TrimSpace(string(top))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	readErr := untarInto(pipe, dest)
	_, _ = io.Copy(io.Discard, pipe)
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("git archive %s: %v: %s", sha, err, strings.TrimSpace(stderr.String()))
	}
	return readErr
}

func untarInto(r io.Reader, dest string) error {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := path.Clean(h.Name)
		if name == "." || path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("archive entry %q leaves the tree", h.Name)
		}
		p := filepath.Join(dest, filepath.FromSlash(name))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
			if err != nil {
				return err
			}
			_, cerr := io.Copy(f, tr)
			if err := f.Close(); cerr == nil {
				cerr = err
			}
			if cerr != nil {
				return cerr
			}
		case tar.TypeXGlobalHeader:
		default:
			return fmt.Errorf("archive entry %q is neither a file nor a directory", h.Name)
		}
	}
}

// proxyRequires is a go.mod's requirements not replaced by a directory, as
// sorted "<path> <version>" lines, parsed with Go's own parser.
func proxyRequires(t *testing.T, gomod string) []string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "go.mod")
	if err := os.WriteFile(p, []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := goModEditJSON(p, os.Environ())
	if err != nil {
		t.Fatalf("go mod edit -json: %v", err)
	}
	var m struct {
		Require []struct{ Path, Version string }
		Replace []struct {
			Old, New struct{ Path, Version string }
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range m.Require {
		dirReplaced := false
		for _, rp := range m.Replace {
			if rp.Old.Path == r.Path && rp.New.Version == "" {
				dirReplaced = true
			}
		}
		if !dirReplaced {
			out = append(out, r.Path+" "+r.Version)
		}
	}
	sort.Strings(out)
	return out
}

// TestSkewBaselineModSet: testdata/skewbaseline, the module root that puts the
// baseline's modules in the verify lane's module cache, holds exactly the
// baseline's go.sum, and requires exactly what the baseline's go.mod requires
// from the proxy. A baseline re-pin that leaves it stale fails here, not in an
// offline lane's build.
// regression: #9158
func TestSkewBaselineModSet(t *testing.T) {
	sha, err := pinnedBaselineCommit()
	if err != nil {
		t.Fatal(err)
	}
	show := func(p string) string {
		out, err := exec.Command("git", "show", sha+":"+p).Output()
		if err != nil {
			t.Fatalf("could-not-check: git show %s:%s: %v (the baseline commit must be in this checkout's history)", sha[:12], p, err)
		}
		return string(out)
	}
	wantSum := show("statusgen/go.sum")
	gotSum, err := os.ReadFile(filepath.Join(skewBaselineModDir, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotSum) != wantSum {
		t.Errorf("%s/go.sum differs from statusgen/go.sum at %s", skewBaselineModDir, sha[:12])
	}
	want := proxyRequires(t, show("statusgen/go.mod"))
	raw, err := os.ReadFile(filepath.Join(skewBaselineModDir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	got := proxyRequires(t, string(raw))
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s/go.mod requires %q, the baseline at %s requires %q", skewBaselineModDir, got, sha[:12], want)
	}
	if len(want) == 0 {
		t.Error("the baseline's go.mod requires nothing from the proxy; the check compared nothing")
	}
}

package poll

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/verifyctl/credit"
)

const sibling = "at: subject, path: /src/a}\n"

// reads makes the check also read repository b.
func reads(at string) []string {
	return []string{sibling, sibling + "  - {repo: " + repoB + ", at: '" + at + "', path: /src/b}\n"}
}

// at returns the sibling commit of the runs on main and at the base.
func (w *world) siblings() (main, base string) {
	for _, r := range w.runs() {
		if r.Spec.Purpose.AtBase() {
			base = r.Spec.Sources[1].Commit
		} else {
			main = r.Spec.Sources[1].Commit
		}
	}
	return main, base
}

func TestSiblingAtMain(t *testing.T) {
	// The base is committed at epoch, the delivery at +10 and today's main at +20.
	t.Run("each run gets the sibling of its own time", func(t *testing.T) {
		w := delivered(t, reads("main")...)
		old := w.commit(repoB, epoch-5, map[string]string{"x": "1"})
		w.commit(repoB, epoch+5, map[string]string{"x": "2"})
		now := w.commit(repoB, epoch+19, map[string]string{"x": "3"})
		w.commit(repoB, epoch+21, map[string]string{"x": "4"})
		w.look()
		if m, b := w.siblings(); m != now || b != old {
			t.Errorf("main got %s, base got %s, want %s and %s", m, b, now, old)
		}
		// The sibling moves on: same subject, same inputs, nothing new.
		w.commit(repoB, epoch+30, map[string]string{"x": "5"})
		w.look()
		w.end(credit.Pass)
		w.commit(repoB, epoch+40, map[string]string{"x": "6"})
		w.look()
		if n := len(w.runs()); n != 2 {
			t.Errorf("%d runs", n)
		}
		w.state(credit.Verified)
	})
	t.Run("a tie counts", func(t *testing.T) {
		w := delivered(t, reads("main")...)
		old := w.commit(repoB, epoch, map[string]string{"x": "1"})
		now := w.commit(repoB, epoch+20, map[string]string{"x": "2"})
		w.look()
		if m, b := w.siblings(); m != now || b != old {
			t.Errorf("main got %s, base got %s, want %s and %s", m, b, now, old)
		}
	})
	t.Run("a side branch never counts", func(t *testing.T) {
		w := delivered(t, reads("main")...)
		old := w.commit(repoB, epoch-5, map[string]string{"x": "1"})
		w.git(repoB, epoch, "checkout", "-q", "-b", "side")
		w.commit(repoB, epoch+19, map[string]string{"y": "1"})
		w.git(repoB, epoch, "checkout", "-q", "main")
		w.git(repoB, epoch+30, "merge", "-q", "--no-ff", "-m", "m", "side")
		w.look()
		if m, b := w.siblings(); m != old || b != old {
			t.Errorf("main got %s, base got %s, want %s", m, b, old)
		}
	})
	t.Run("only newer commits", func(t *testing.T) {
		w := delivered(t, reads("main")...)
		w.commit(repoB, epoch+15, map[string]string{"x": "1"})
		w.inputMissing(1, credit.NotVerified, "its main has no commit as old as the subject") // today's main has a sibling, the base has none
	})
	t.Run("unreachable", func(t *testing.T) {
		w := delivered(t, reads("main")...)
		w.commit(repoA, epoch+20, map[string]string{"docs/streams/s/checks/02/1.yaml": checkYAML(repoA, "s/02#1"), "docs/streams/s/checks/02/delivery.yaml": deliveryYAML(w.base, w.head), strings.ReplaceAll(mdFile, "01", "02"): md("1|`x`|exit 0")})
		r, err := w.poll()
		if err == nil || !strings.Contains(err.Error(), "could not look: source "+repoB) || len(r[0].Refused) != 2 {
			t.Fatalf("%v %v", err, r[0].Refused)
		}
		if n := len(w.runs()); n != 2 {
			t.Fatalf("%d runs, want the two of the check that does not read the sibling", n)
		}
		w.commit(repoB, epoch-1, map[string]string{"x": "1"})
		w.look()
		if n := len(w.runs()); n != 4 {
			t.Errorf("%d runs once the sibling is back", n)
		}
	})
}

// inputMissing wants a source that does not exist to be reported as INPUT, in the brief's
// reason too, and never as a failure to look or as a run. Like an INPUT record, it gives no
// credit and takes none away.
func (w *world) inputMissing(runs int, state credit.State, why string) {
	w.Helper()
	r := w.look()[0]
	if len(w.runs()) != runs || len(r.Refused) != 1 {
		w.Errorf("%d runs, refused %v", len(w.runs()), r.Refused)
	}
	want := "INPUT: source " + repoB
	brief := r.Briefs["s/01"]
	if !strings.Contains(brief.Reason, want) || !strings.Contains(brief.Reason, why) || brief.State != state || !strings.Contains(r.Checks[0].Reason, want) {
		w.Errorf("the brief says %+v", brief)
	}
}

func TestSiblingAtPin(t *testing.T) {
	w := newWorld(t)
	b1 := w.commit(repoB, epoch-5, map[string]string{"x": "1"})
	w.git(repoB, epoch, "tag", "-a", "-m", "v", "v1")
	b2 := w.commit(repoB, epoch-4, map[string]string{"x": "2"})
	w.base = w.commit(repoA, epoch, map[string]string{"src/a.go": "1", ".pins": "# b v0\nb v1\nb-tool v9 abc\n"})
	w.head = w.commit(repoA, epoch+10, map[string]string{"src/a.go": "2", ".pins": repoB + " " + b2 + "\n"})
	w.commit(repoA, epoch+20, map[string]string{oneFile: checkYAML(repoA, "s/01#1", reads("pin:.pins")...), dFile: deliveryYAML(w.base, w.head), mdFile: md("1|`x`|exit 0")})
	w.look()
	if m, b := w.siblings(); m != b2 || b != b1 {
		t.Errorf("main got %s, base got %s, want %s and %s", m, b, b2, b1)
	}
	w.end(credit.Pass)
	// The pin file is an input, so changing it is a change to the check's subject.
	w.commit(repoA, epoch+30, map[string]string{".pins": "b v1\n"})
	w.look()
	if n := len(w.runs()); n != 3 {
		t.Errorf("%d runs after the pin moved", n)
	}
	w.end(credit.Pass)
	for i, pins := range []string{"", "other v1\n", "b v7\nb v1\n", "b v7\n"} {
		w.commit(repoA, epoch+40+int64(i), map[string]string{".pins": pins})
		w.inputMissing(3, credit.Verified, "")
	}
	w.git(repoA, epoch+50, "rm", "-q", ".pins")
	w.commit(repoA, epoch+50, nil)
	w.inputMissing(3, credit.Verified, "the subject has no .pins")
	if n := len(w.runs()); n != 3 {
		t.Errorf("%d runs with a pin nobody can resolve", n)
	}
}

// The pin file belongs to the subject, so whoever changes it could name any commit that the
// forge serves under the sibling's name.
func TestPinMustBeTheSiblingsOwnCommit(t *testing.T) {
	w := delivered(t, reads("pin:.pins")...)
	w.commit(repoB, epoch-5, map[string]string{"x": "1"})
	pin := func(date int64, ref string) *Report {
		w.commit(repoA, date, map[string]string{".pins": "b " + ref + "\n", "src/a.go": ref})
		return w.look()[0]
	}
	fork := w.fork(repoB, map[string]string{"x": "from a fork"})
	if why := pin(epoch+30, fork).Refused["s/01#1 postmerge"]; !strings.Contains(why, fork+" is neither on its main nor the commit of a tag") {
		t.Errorf("refused %q", why)
	}
	w.says()
	// A release may be cut beside main.
	w.git(repoB, epoch+5, "tag", "-a", "-m", "v", "v1.0.1", fork)
	if r := pin(epoch+40, fork); r.Refused["s/01#1 postmerge"] != "" {
		t.Errorf("refused %v", r.Refused)
	}
	if m, _ := w.siblings(); m != fork {
		t.Errorf("the sibling is at %q, want %s", m, fork)
	}
}

func TestTheMirrorHoldsMainInPacksOnly(t *testing.T) {
	w := delivered(t)
	side := w.fork(repoA, map[string]string{"big": "1"})
	w.git(repoA, epoch, "tag", "v1", side)
	w.look()
	mirror := filepath.Join(w.mirror, repoA+".git")
	if err := exec.Command("git", "-C", mirror, "cat-file", "-e", side).Run(); err == nil {
		t.Error("the mirror holds what only a tag has")
	}
	// Loose objects would be whole ones: a few deltas of a big one could fill the disk.
	dirs, err := os.ReadDir(filepath.Join(mirror, "objects"))
	if err != nil || len(dirs) != 2 {
		t.Errorf("beside info and pack: %v %v", dirs, err)
	}
}

// noise does not compress.
func noise(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return string(b)
}

func TestTooBigARepositoryIsRefusedAndLeftAlone(t *testing.T) {
	w := delivered(t)
	f := &Forge{Dir: w.mirror, BaseURL: w.root, Limit: 1 << 20}
	if _, err := f.look(context.Background(), repoA); err != nil {
		t.Fatal(err)
	}
	w.commit(repoA, epoch+30, map[string]string{"big": noise(2 << 20)})
	if _, err := f.look(context.Background(), repoA); !errors.Is(err, errTooBig) {
		t.Fatalf("%v", err)
	}
	if n := size(w.mirror); n > f.Limit {
		t.Errorf("%d bytes are still there", n)
	}
	w.commit(repoB, epoch, map[string]string{"x": "1"})
	if _, err := f.look(context.Background(), repoB); err != nil {
		t.Errorf("another repository: %v", err)
	}
	// It would fit now, but is not asked for until the hour is over.
	f.Limit = 10 << 20
	if _, err := f.look(context.Background(), repoA); !errors.Is(err, errTooBig) {
		t.Errorf("fetched again at once: %v", err)
	}
	f.tooBig[repoA] = time.Now()
	if _, err := f.look(context.Background(), repoA); err != nil {
		t.Errorf("after the hour: %v", err)
	}
}

// The download is stopped while it runs, not measured when it is over.
func TestTooBigADownloadIsCutOff(t *testing.T) {
	const big = 8 << 20
	w := delivered(t)
	w.commit(repoA, epoch+30, map[string]string{"big": noise(big)})
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Fatal(err)
	}
	backend := &cgi.Handler{Path: filepath.Join(strings.TrimSpace(string(out)), "git-http-backend"),
		Env: []string{"GIT_PROJECT_ROOT=" + w.root, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1", "HOME=/nonexistent"}}
	var sent atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		backend.ServeHTTP(&slow{rw, &sent}, r)
	}))
	defer srv.Close()
	f := &Forge{Dir: w.mirror, BaseURL: srv.URL, Limit: 1 << 20}
	if _, err := f.look(context.Background(), repoA); !errors.Is(err, errTooBig) {
		t.Fatalf("%v", err)
	}
	srv.CloseClientConnections()
	if n := sent.Load(); n > big/2 {
		t.Errorf("%d bytes were sent before the limit of %d stopped it", n, f.Limit)
	}
}

// slow sends about 3 MB a second.
type slow struct {
	http.ResponseWriter
	sent *atomic.Int64
}

func (s *slow) Write(p []byte) (int, error) {
	time.Sleep(time.Duration(len(p)) * time.Second / (3 << 20))
	n, err := s.ResponseWriter.Write(p)
	s.sent.Add(int64(n))
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
	return n, err
}

// What git started ends with it. Otherwise it would go on writing into a mirror that is
// being removed.
func TestNothingOutlivesAStoppedGit(t *testing.T) {
	bin := t.TempDir()
	marker := filepath.Join(bin, "marker")
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\n(sleep 1; : > "+marker+") &\nwait\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := (&Forge{}).git(ctx, repoA, bin, nil, "fetch"); err == nil {
		t.Error("no error")
	}
	time.Sleep(1500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Error("a child of git went on")
	}
}

func TestMemoryIsBounded(t *testing.T) {
	big := strings.Repeat("# a comment\n", 200_000)
	look := func() error {
		w := delivered(t)
		w.commit(repoA, epoch+30, map[string]string{"docs/streams/s/checks/01/9.yaml": big})
		_, err := (&Forge{Dir: w.mirror, BaseURL: w.root}).look(context.Background(), repoA)
		return err
	}
	if err := look(); err != nil {
		t.Fatal(err)
	}
	output, alloc := maxOutput, gitAlloc
	defer func() { maxOutput, gitAlloc = output, alloc }()
	maxOutput = 1 << 20
	if err := look(); err == nil || !strings.Contains(err.Error(), "git cat-file printed more than") {
		t.Errorf("a huge answer from git: %v", err)
	}
	maxOutput, gitAlloc = output, "2m"
	if err := look(); err == nil || !strings.Contains(err.Error(), "allocat") {
		t.Errorf("a huge object inside git: %v", err)
	}
}

func TestMalformedObjectsAreRefused(t *testing.T) {
	w := delivered(t)
	tree := w.git(repoA, epoch, "rev-parse", "HEAD^{tree}")
	file := filepath.Join(t.TempDir(), "commit")
	if err := os.WriteFile(file, []byte("tree "+tree+"\nauthor nobody\ncommitter nobody\n\nc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := w.git(repoA, epoch, "hash-object", "-t", "commit", "-w", "--literally", file)
	w.git(repoA, epoch, "update-ref", "refs/heads/main", bad)
	if _, err := w.poll(); err == nil || !strings.Contains(err.Error(), "fsck error") {
		t.Errorf("%v", err)
	}
}

func TestOnlyTheForgesOwnProtocol(t *testing.T) {
	w := delivered(t)
	const forge = "http://forge.test/"
	f := &Forge{Dir: w.mirror, BaseURL: forge}
	dir := filepath.Join(w.mirror, repoA+".git")
	if out, err := exec.Command("git", "init", "-q", "--bare", dir).CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
	w.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if out, err := exec.Command("git", "-C", dir, "config", "url."+w.root+"/.insteadOf", forge).CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
	if _, err := f.look(context.Background(), repoA); err == nil || !strings.Contains(err.Error(), "transport 'file' not allowed") {
		t.Errorf("%v", err)
	}
}

func TestMirrorIsMadeAnewBeforeItHoldsTooManyPacks(t *testing.T) {
	w := delivered(t)
	w.look()
	packs := filepath.Join(w.mirror, repoA+".git", "objects", "pack")
	for i := range maxPacks {
		if err := os.WriteFile(filepath.Join(packs, fmt.Sprintf("pack-%040d.pack", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	unfinished := filepath.Join(packs, "tmp_pack_x")
	if err := os.WriteFile(unfinished, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	w.look()
	if left, _ := filepath.Glob(filepath.Join(packs, "*.pack")); len(left) != 1 {
		t.Errorf("%d packs", len(left))
	}
	if err := os.WriteFile(unfinished, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	w.look()
	if _, err := os.Stat(unfinished); err == nil {
		t.Error("the pack of a killed git is still there")
	}
}

func TestGlob(t *testing.T) {
	for _, c := range []struct {
		glob, path string
		want       bool
	}{
		{"a/**", "a/b/c.go", true}, {"a/**", "ab/c.go", false}, {"**/x.go", "x.go", true}, {"**/x.go", "a/b/x.go", true},
		{"a/*.go", "a/b.go", true}, {"a/*.go", "a/b/c.go", false}, {"a?c", "abc", true}, {"a?c", "a/c", false},
		{"a.go", "aXgo", false}, {"a.go", "b/a.go", false}, {"a/**/z", "a/z", true}, {"a/**/z", "a/b/c/z", true},
	} {
		if got := glob(c.glob).MatchString(c.path); got != c.want {
			t.Errorf("%s matches %s: %v", c.glob, c.path, got)
		}
	}
}

// The credential goes to its own repository's address and nowhere else we can see.
func TestCredentialIsSentAndNotShown(t *testing.T) {
	const token = "very-secret-value"
	seen := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, pass, _ := r.BasicAuth()
		seen[pass] = true
		http.Error(rw, "no", http.StatusForbidden)
	}))
	defer srv.Close()
	f := &Forge{Dir: t.TempDir(), BaseURL: srv.URL, Token: func(_ context.Context, repo string) (string, error) { return token, nil }}
	_, err := f.look(context.Background(), repoA)
	if err == nil || strings.Contains(err.Error(), token) || !seen[token] {
		t.Errorf("sent %v, error %v", seen, err)
	}
	_ = filepath.WalkDir(f.Dir, func(p string, d os.DirEntry, _ error) error {
		if raw, err := os.ReadFile(p); err == nil && (strings.Contains(string(raw), token) || strings.Contains(string(raw), "Authorization")) {
			t.Errorf("%s holds the credential", p)
		}
		return nil
	})
}

func TestUnresolvableSourceForms(t *testing.T) {
	w := delivered(t, reads("latest")...)
	w.commit(repoB, epoch-5, map[string]string{"x": "1"})
	if _, err := w.poll(); err == nil || len(w.runs()) != 0 {
		t.Errorf("%v", err)
	}
}

func TestSiblingForAMissingBaseCommit(t *testing.T) {
	w := delivered(t, reads("main")...)
	w.commit(repoB, epoch, map[string]string{"x": "1"})
	w.commit(repoA, epoch+20, map[string]string{dFile: deliveryYAML(strings.Repeat("d", 40), w.head)})
	r := w.look()[0]
	if why := r.Refused["s/01#1 postmerge-base"]; len(w.runs()) != 1 || !strings.HasPrefix(why, "INPUT: ") {
		t.Errorf("%d runs, refused %v", len(w.runs()), r.Refused)
	}
	w.state(credit.NotVerified)
}

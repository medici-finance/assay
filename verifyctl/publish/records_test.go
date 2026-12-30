package publish

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/record"
	"github.com/medici-finance/assay/verifyctl/token"
)

var (
	ctx = context.Background()
	key = func() *rsa.PrivateKey { k, _ := rsa.GenerateKey(rand.Reader, 2048); return k }()
)

// The test binary is also the process that dies: see TestKilledAtEveryStep.
func TestMain(m *testing.M) {
	if dir := os.Getenv("PUBLISH_CHILD"); dir != "" {
		pub, err := record.LoadKey(filepath.Join(dir, "key.pem"))
		if err != nil {
			panic(err)
		}
		r := records(dir, &pub.PublicKey)
		r.step = func(s string) {
			if s == os.Getenv("PUBLISH_DIE") {
				_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
				select {}
			}
		}
		_ = os.WriteFile(filepath.Join(dir, "pid"), fmt.Append(nil, os.Getpid()), 0o600)
		if _, err := r.Sync(ctx); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func records(dir string, keys ...*rsa.PublicKey) *Records {
	b, err := NewBudget(filepath.Join(dir, "state", "writes.json"), 50, time.Now)
	if err != nil {
		panic(err)
	}
	return &Records{Out: record.Dir(filepath.Join(dir, "out")), State: filepath.Join(dir, "state"), Remote: filepath.Join(dir, "remote.git"),
		Repo: "o/records", Branch: "main", Keys: keys, Budget: b, Author: "verifyctl <verifyctl@localhost>", Now: time.Now}
}

// bed is a record directory and a real remote with one commit.
type bed struct {
	*testing.T
	dir string
	r   *Records
	n   int
}

func newBed(t *testing.T) *bed {
	t.Helper()
	b := &bed{T: t, dir: t.TempDir()}
	for _, d := range []string{"out", "state"} {
		if err := os.Mkdir(filepath.Join(b.dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	b.git(b.dir, "init", "-q", "--bare", "-b", "main", "remote.git")
	b.other("start", func(d string) { _ = os.WriteFile(filepath.Join(d, "README"), []byte("records\n"), 0o644) })
	b.r = records(b.dir, &key.PublicKey)
	return b
}

func (b *bed) git(dir string, args ...string) string {
	b.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@invalid", "-c", "commit.gpgsign=false", "-c", "init.defaultBranch=main"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		b.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// other is somebody else who commits to the remote.
func (b *bed) other(msg string, change func(dir string)) {
	b.Helper()
	d := b.TempDir()
	b.git(d, "init", "-q")
	remote := filepath.Join(b.dir, "remote.git")
	if b.git(remote, "for-each-ref") != "" {
		b.git(d, "pull", "-q", remote, "main")
	}
	change(d)
	b.git(d, "add", "-A")
	b.git(d, "commit", "-q", "-m", msg)
	b.git(d, "push", "-q", remote, "HEAD:main")
}

func seal(t *testing.T, k *rsa.PrivateKey, res record.Result) ([]byte, string) {
	t.Helper()
	s, err := record.NewSigner(k)
	if err != nil {
		t.Fatal(err)
	}
	data, digest, err := s.Seal(record.New(res, []record.Subject{{Name: "git:o/r", Digest: map[string]string{"gitCommit": res.SubjectCommit}}}))
	if err != nil {
		t.Fatal(err)
	}
	return data, digest
}

func (b *bed) add(n int) (digests []string) {
	b.Helper()
	for range n {
		b.n++
		data, d := seal(b.T, key, record.Result{CheckID: fmt.Sprintf("s/01#%d", b.n), Purpose: credit.Postmerge, Outcome: credit.Pass, SubjectCommit: strings.Repeat("a", 40)})
		if err := b.r.Out.Put(ctx, d, data); err != nil {
			b.Fatal(err)
		}
		digests = append(digests, d)
	}
	return digests
}

// holds checks that the remote has exactly the records of the directory, that a reader
// accepts them, and that its history only ever added each file, once.
func (b *bed) holds(n int) {
	b.Helper()
	d := b.TempDir()
	b.git(d, "clone", "-q", filepath.Join(b.dir, "remote.git"), "c")
	st, err := record.Dir(filepath.Join(d, "c")).Load(&key.PublicKey)
	if err != nil || len(st) != n {
		b.Fatalf("the remote holds %d records, want %d: %v", len(st), n, err)
	}
	local, _ := b.r.Out.Digests()
	for _, l := range local {
		want, _ := b.r.Out.Read(l)
		if got, err := os.ReadFile(filepath.Join(d, "c", record.RepoPath(l))); err != nil || string(got) != string(want) {
			b.Errorf("%s: %v", l, err)
		}
	}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(b.git(filepath.Join(d, "c"), "log", "-m", "--no-renames", "--name-status", "--format=", "--", "records"), "\n") {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "A\t") || seen[line] {
			b.Errorf("history has %q", line)
		}
		seen[line] = true
	}
}

func (b *bed) sync() map[string]bool {
	b.Helper()
	have, err := b.r.Sync(ctx)
	if err != nil {
		b.Fatal(err)
	}
	return have
}

func (b *bed) hook(name, script string) {
	b.Helper()
	if err := os.WriteFile(filepath.Join(b.dir, "remote.git", "hooks", name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		b.Fatal(err)
	}
}

func (b *bed) unhook(name string) { _ = os.Remove(filepath.Join(b.dir, "remote.git", "hooks", name)) }

func (b *bed) commits() string {
	return b.git(filepath.Join(b.dir, "remote.git"), "rev-list", "--count", "main")
}

func TestSyncPushesWhatIsMissingOnce(t *testing.T) {
	b := newBed(t)
	if have := b.sync(); len(have) != 0 || b.commits() != "1" {
		t.Fatalf("nothing to publish, yet %d records and %s commits", len(have), b.commits())
	}
	b.add(3)
	if have := b.sync(); len(have) != 3 {
		t.Fatalf("published %d", len(have))
	}
	b.sync()
	b.r = records(b.dir, &key.PublicKey) // restarted
	b.sync()
	if b.commits() != "2" {
		t.Errorf("%s commits for one batch", b.commits())
	}
	b.add(2)
	b.sync()
	b.holds(5)
}

func TestRemoteRefuses(t *testing.T) {
	b := newBed(t)
	b.add(2)
	b.hook("pre-receive", "echo not allowed >&2; exit 1")
	have, err := b.r.Sync(ctx)
	if err == nil || errors.Is(err, ErrStore) || !strings.Contains(err.Error(), "push 2 records") || len(have) != 0 {
		t.Fatalf("refusal: %d %v", len(have), err)
	}
	var s budgetState
	if _ = readJSON(b.r.Budget.file, &s); len(s.Writes["o/records"]) != 1 {
		t.Errorf("a refused push was sent %d times", len(s.Writes["o/records"]))
	}
	b.add(1)
	b.unhook("pre-receive")
	b.sync()
	b.holds(3)
}

func TestRemoteIsDownForAWhile(t *testing.T) {
	b := newBed(t)
	b.add(1)
	b.sync()
	remote := filepath.Join(b.dir, "remote.git")
	if err := os.Rename(remote, remote+".down"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		b.add(1)
		if _, err := b.r.Sync(ctx); err == nil || errors.Is(err, ErrStore) {
			t.Fatalf("an unreachable remote is %v", err)
		}
	}
	_ = os.Rename(remote+".down", remote)
	b.sync()
	b.holds(4)
}

func TestRemoteMovedOn(t *testing.T) {
	b := newBed(t)
	b.add(1)
	b.sync()
	b.other("between two syncs", func(d string) { _ = os.WriteFile(filepath.Join(d, "NOTE"), nil, 0o644) })
	b.add(1)
	b.sync()

	// Somebody else gets in just before our push.
	b.r.step = func(s string) {
		if b.r.step = nil; s == "fetched" {
			b.other("before the push", func(d string) { _ = os.WriteFile(filepath.Join(d, "NOTE2"), nil, 0o644) })
		}
	}
	b.add(1)
	b.sync()

	// Somebody else gets in while our push is under way, with the same record.
	d := b.add(2)[0]
	data, _ := b.r.Out.Read(d)
	rival := filepath.Join(b.TempDir(), "rival")
	b.git(b.dir, "clone", "-q", "remote.git", rival)
	file := filepath.Join(rival, record.RepoPath(d))
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	_ = os.WriteFile(file, data, 0o644)
	b.git(rival, "add", "-A")
	b.git(rival, "commit", "-q", "-m", "rival")
	b.hook("pre-receive", fmt.Sprintf(`test -e raced && exit 0
touch raced
unset GIT_QUARANTINE_PATH GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_DIR
git -C '%s' push -q '%s' HEAD:main`, rival, filepath.Join(b.dir, "remote.git")))
	b.sync()
	if _, err := os.Stat(filepath.Join(b.dir, "remote.git", "raced")); err != nil {
		t.Fatal("there was no race")
	}
	b.holds(5)
	if msg := b.git(filepath.Join(b.dir, "remote.git"), "log", "--format=%s", "main"); !strings.Contains(msg, "rival") || !strings.Contains(msg, "between") || !strings.Contains(msg, "before the push") {
		t.Errorf("another's commit was overwritten:\n%s", msg)
	}
}

// child runs one Sync in its own process and reports whether that was killed.
func (b *bed) child(die string) (killed bool) {
	b.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "PUBLISH_CHILD="+b.dir, "PUBLISH_DIE="+die)
	err := cmd.Run()
	e, ok := errors.AsType[*exec.ExitError](err)
	return ok && e.Sys().(syscall.WaitStatus).Signal() == syscall.SIGKILL
}

func TestKilledAtEveryStep(t *testing.T) {
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	for _, step := range []string{"fetched", "audited", "committed", "counted", "pushed", "push landed, no answer", "push refused, no answer"} {
		t.Run(step, func(t *testing.T) {
			b := newBed(t)
			_ = os.WriteFile(filepath.Join(b.dir, "key.pem"), pemKey, 0o600)
			b.add(1)
			b.sync()
			b.add(2)
			kill := fmt.Sprintf("kill -9 $(cat '%s')\n", filepath.Join(b.dir, "pid"))
			switch step {
			case "push landed, no answer":
				b.hook("post-receive", kill)
			case "push refused, no answer":
				b.hook("pre-receive", kill+"exit 1")
			}
			if !b.child(step) {
				t.Fatal("the process was not killed")
			}
			b.unhook("post-receive")
			b.unhook("pre-receive")
			// Whatever a killed git leaves behind must not stop the next process.
			for _, lock := range []string{"packed-refs.lock", "refs/verify/remote.lock", "refs/verify/next.lock"} {
				_ = os.WriteFile(filepath.Join(b.r.clone(), lock), nil, 0o644)
			}
			b.add(1)
			b.r = records(b.dir, &key.PublicKey)
			b.sync()
			b.holds(4)
		})
	}
}

func TestChangedOrMissingRecordIsNoticed(t *testing.T) {
	stranger, _ := rsa.GenerateKey(rand.Reader, 2048)
	forged, forgedDigest := seal(t, stranger, record.Result{CheckID: "forged", Outcome: credit.Pass})
	write := func(dir, path string, data []byte) {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o755)
		_ = os.WriteFile(filepath.Join(dir, path), data, 0o644)
	}
	for name, damage := range map[string]func(b *bed, digest string){
		"removed": func(b *bed, d string) {
			b.other(name(d), func(dir string) { _ = os.Remove(filepath.Join(dir, record.RepoPath(d))) })
		},
		"changed": func(b *bed, d string) {
			b.other(name(d), func(dir string) { write(dir, record.RepoPath(d), []byte("{}")) })
		},
		"executable": func(b *bed, d string) {
			b.other(name(d), func(dir string) { _ = os.Chmod(filepath.Join(dir, record.RepoPath(d)), 0o755) })
		},
		"forged one added": func(b *bed, _ string) {
			b.other("x", func(dir string) { write(dir, record.RepoPath(forgedDigest), forged) })
		},
		"link added": func(b *bed, _ string) {
			b.other("x", func(dir string) {
				_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, record.RepoPath(forgedDigest))), 0o755)
				_ = os.Symlink("../../README", filepath.Join(dir, record.RepoPath(forgedDigest)))
			})
		},
		"other file added": func(b *bed, _ string) {
			b.other("x", func(dir string) { write(dir, "records/aa/note.txt", []byte("hi")) })
		},
		"record in the wrong place": func(b *bed, d string) {
			data, _ := b.r.Out.Read(d)
			b.other("x", func(dir string) { write(dir, "records/zz/"+strings.TrimPrefix(d, "sha256:")+".json", data) })
		},
		"history rolled back": func(b *bed, _ string) {
			b.git(filepath.Join(b.dir, "remote.git"), "update-ref", "refs/heads/main", "main~1")
		},
		"history replaced": func(b *bed, _ string) {
			remote := filepath.Join(b.dir, "remote.git")
			b.git(remote, "update-ref", "refs/heads/main", b.git(remote, "commit-tree", "-m", "squashed", "main^{tree}"))
		},
	} {
		for _, restart := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, restart %v", name, restart), func(t *testing.T) {
				b := newBed(t)
				b.add(1)
				b.sync()
				digest := b.add(1)[0]
				b.sync()
				remote := filepath.Join(b.dir, "remote.git")
				good := b.git(remote, "rev-parse", "main")
				damage(b, digest)
				bad := b.git(remote, "rev-parse", "main")
				if restart {
					b.r = records(b.dir, &key.PublicKey)
				}
				b.add(1)
				for range 2 { // and it stays noticed
					if have, err := b.r.Sync(ctx); !errors.Is(err, ErrStore) || have != nil {
						t.Fatalf("not noticed: %v", err)
					}
				}
				if b.git(remote, "rev-parse", "main") != bad {
					t.Error("pushed to a damaged store")
				}
				b.git(remote, "update-ref", "refs/heads/main", good)
				b.sync()
				b.holds(3)
			})
		}
	}
}

// A commit that was seen counts, even when we had nothing to push on top of it.
func TestRolledBackCommitOfAnother(t *testing.T) {
	b := newBed(t)
	b.other("x", func(d string) { _ = os.WriteFile(filepath.Join(d, "NOTE"), nil, 0o644) })
	b.sync()
	b.git(filepath.Join(b.dir, "remote.git"), "update-ref", "refs/heads/main", "main~1")
	if _, err := b.r.Sync(ctx); !errors.Is(err, ErrStore) {
		t.Errorf("not noticed: %v", err)
	}
}

func name(d string) string { return "touch " + d }

func TestLocalDamage(t *testing.T) {
	b := newBed(t)
	d := b.add(3)
	file := filepath.Join(b.dir, "out", strings.TrimPrefix(d[1], "sha256:")+".json")
	_ = os.Remove(file)
	_ = os.WriteFile(file, []byte("{}"), 0o644)
	have, err := b.r.Sync(ctx)
	if !errors.Is(err, ErrStore) || !strings.Contains(err.Error(), d[1]) || len(have) != 2 || have[d[1]] {
		t.Fatalf("one bad local record: %d published, %v", len(have), err)
	}
	_ = os.Remove(file)
	b.holds(2)

	// A new volume: the directory fills up again from the repository.
	for _, sub := range []string{"out", "state"} {
		_ = os.RemoveAll(filepath.Join(b.dir, sub))
		_ = os.Mkdir(filepath.Join(b.dir, sub), 0o755)
	}
	b.r = records(b.dir, &key.PublicKey)
	b.sync()
	if local, _ := b.r.Out.Digests(); len(local) != 2 {
		t.Errorf("%d records came back", len(local))
	}
	// One lost file comes back too, although the commit was audited before.
	_ = os.Remove(filepath.Join(b.dir, "out", strings.TrimPrefix(d[0], "sha256:")+".json"))
	b.sync()
	if _, err := b.r.Out.Read(d[0]); err != nil {
		t.Error(err)
	}
}

func TestOldKeysStayValid(t *testing.T) {
	b := newBed(t)
	b.add(1)
	b.sync()
	next, _ := rsa.GenerateKey(rand.Reader, 2048)
	data, d := seal(t, next, record.Result{CheckID: "new key", Outcome: credit.Pass})
	_ = b.r.Out.Put(ctx, d, data)
	_ = os.Remove(b.r.auditedFile())
	b.r = records(b.dir, &next.PublicKey)
	if _, err := b.r.Sync(ctx); !errors.Is(err, ErrStore) {
		t.Errorf("a record of an unknown key: %v", err)
	}
	b.r = records(b.dir, &next.PublicKey, &key.PublicKey)
	if have := b.sync(); len(have) != 2 {
		t.Errorf("published %d", len(have))
	}
}

func TestMissingBranchAndDamagedStateAreRefused(t *testing.T) {
	b := newBed(t)
	b.add(1)
	b.r.Branch = "absent"
	if _, err := b.r.Sync(ctx); err == nil || !strings.Contains(err.Error(), "absent") {
		t.Errorf("missing branch: %v", err)
	}
	b.r.Branch = "main"
	_ = os.WriteFile(b.r.auditedFile(), []byte("--help\n"), 0o644)
	if _, err := b.r.Sync(ctx); err == nil || !strings.Contains(err.Error(), "audited") {
		t.Errorf("damaged state: %v", err)
	}
}

func TestPushOverHTTPSWithAToken(t *testing.T) {
	b, h := newBed(t), newHub(t)
	_ = os.Mkdir(filepath.Join(b.dir, "o"), 0o755)
	_ = os.Symlink("../remote.git", filepath.Join(b.dir, "o", "records.git"))
	web, ca, err := h.GitHTTPS(b.dir, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer web.Close()
	tokens := &Tokens{App: &token.App{Client: h.c.API, ID: h.AppID, Installation: h.Installation, Key: key}, Want: token.WriteRecords, Now: h.c.Now}
	b.r.Remote, b.r.config = web.URL+"/o/records.git", []string{"http.sslCAInfo", ca}
	b.add(2)
	if _, err := b.r.Sync(ctx); err == nil {
		t.Fatal("the server lets anybody in, so this test shows nothing")
	}
	var used token.Token
	b.r.Token = func(ctx context.Context) (token.Token, error) {
		var err error
		used, err = tokens.Get(ctx, "o/records")
		return used, err
	}
	b.sync()
	b.holds(2)
	_ = filepath.WalkDir(b.dir, func(p string, d os.DirEntry, err error) error {
		if raw, _ := os.ReadFile(p); used.Value == "" || strings.Contains(string(raw), used.Value) {
			t.Errorf("the token was written to %s", p)
		}
		return err
	})
}

func TestLongQueueGoesOutInParts(t *testing.T) {
	defer func(n int) { batch = n }(batch)
	batch = 2
	b := newBed(t)
	b.add(5)
	for _, want := range []int{2, 4, 5} {
		if have := b.sync(); len(have) != want {
			t.Fatalf("%d published, want %d", len(have), want)
		}
	}
	for _, sub := range []string{"out", "state"} {
		_ = os.RemoveAll(filepath.Join(b.dir, sub))
		_ = os.Mkdir(filepath.Join(b.dir, sub), 0o755)
	}
	b.r = records(b.dir, &key.PublicKey)
	b.sync()
	if local, _ := b.r.Out.Digests(); len(local) != 5 {
		t.Errorf("%d records came back", len(local))
	}
	b.holds(5)
}

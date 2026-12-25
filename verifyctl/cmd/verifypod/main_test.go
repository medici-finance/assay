package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/verifyctl/staged"
	"github.com/medici-finance/assay/verifyctl/token"
	"github.com/medici-finance/assay/verifyctl/token/githubtest"
)

// Run by git, the test binary is the credential helper.
func TestMain(m *testing.M) {
	if dir := os.Getenv("CREDENTIAL_DIR"); dir != "" {
		credentialDir = dir
		main()
		return
	}
	os.Exit(m.Run())
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@invalid", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestSourceSeedAndDigest(t *testing.T) {
	forge := t.TempDir()
	repo := filepath.Join(forge, "o", "r.git")
	_ = os.MkdirAll(repo, 0o755)
	run(t, repo, "init", "-q")
	run(t, repo, "config", "uploadpack.allowAnySHA1InWant", "true")
	_ = os.WriteFile(filepath.Join(repo, "tool.sh"), []byte("#!/bin/sh\n"), 0o755)
	_ = os.Symlink("tool.sh", filepath.Join(repo, "link"))
	run(t, repo, "add", ".")
	run(t, repo, "commit", "-qm", "one")
	first := run(t, repo, "rev-parse", "HEAD")
	_ = os.WriteFile(filepath.Join(repo, "later"), nil, 0o644)
	run(t, repo, "add", ".")
	run(t, repo, "commit", "-qm", "two")

	vol, ws := t.TempDir(), t.TempDir()
	url := "file://" + forge
	if err := source(vol, url, []string{"o/r@" + first + "=r"}); err != nil {
		t.Fatal(err)
	}
	digest, err := cache(vol, []string{"r/absent"})
	if err != nil {
		t.Fatal(err)
	}
	if err := seed(vol, ws, digest); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(ws, "r", "tool.sh")); err != nil || info.Mode()&0o100 == 0 {
		t.Errorf("tool.sh lost its execute bit: %v", err)
	}
	if l, _ := os.Readlink(filepath.Join(ws, "r", "link")); l != "tool.sh" {
		t.Errorf("link is %q", l)
	}
	if _, err := os.Stat(filepath.Join(ws, "r", "later")); err == nil {
		t.Error("the workspace is not at the named commit")
	}
	if got := run(t, filepath.Join(ws, "r"), "status", "--porcelain"); got != "" {
		t.Errorf("workspace is dirty: %s", got)
	}

	for name, change := range map[string]func(string){
		"content": func(f string) { _ = os.WriteFile(f, []byte("#!/bin/sh\nexit 0\n"), 0o755) },
		"mode":    func(f string) { _ = os.WriteFile(f, []byte("#!/bin/sh\n"), 0o755); _ = os.Chmod(f, 0o644) },
		"path":    func(f string) { _ = os.Chmod(f, 0o755); _ = os.Rename(f, f+"x") },
	} {
		change(filepath.Join(vol, "src", "r", "tool.sh"))
		if err := seed(vol, t.TempDir(), digest); err == nil {
			t.Errorf("a changed %s was seeded", name)
		}
	}

	gone := "o/r@" + strings.Repeat("d", 40) + "=r"
	if err := source(vol, url, []string{gone}); !errors.Is(err, errInput) {
		t.Errorf("a missing commit is %v, want a missing input", err)
	}
	if err := source(vol, "https://127.0.0.1:1", []string{gone}); err == nil || errors.Is(err, errInput) {
		t.Errorf("an unreachable forge is %v, want infrastructure", err)
	}
}

func TestCacheStartsEmpty(t *testing.T) {
	vol := t.TempDir()
	left := filepath.Join(vol, staged.Mod, "cache", "download", "planted")
	if err := errors.Join(os.MkdirAll(filepath.Dir(left), 0o755), os.WriteFile(left, nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	if _, err := cache(vol, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(left); err == nil {
		t.Error("the module cache kept a file that was there before")
	}
}

func TestSeedNeedsADigest(t *testing.T) {
	if err := seed(t.TempDir(), t.TempDir(), ""); err == nil {
		t.Error("seeded with no digest to check against")
	}
}

func TestProbeStopsOnAnOpenNetwork(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if _, err := probe([]string{addr}, 0); err == nil {
		t.Error("an open target passed the probe")
	}
	time.AfterFunc(300*time.Millisecond, func() { _ = l.Close() })
	if rep, err := probe([]string{addr}, 10*time.Second); err != nil || rep[0] != addr+" refused" {
		t.Errorf("the probe did not wait for the policy: %v %v", rep, err)
	}
	if _, err := probe(nil, 0); err == nil {
		t.Error("no target counts as a closed network")
	}
}

// A network that is dead at first and open afterwards must not pass.
func TestProbeOutlastsANetworkThatIsNotUpYet(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	time.AfterFunc(500*time.Millisecond, func() {
		if l, err = net.Listen("tcp", addr); err != nil {
			t.Error(err)
		}
	})
	if _, err := probe([]string{addr}, 2*time.Second); err == nil {
		t.Error("passed before the network was up")
	}
	_ = l.Close()
}

func TestAnswer(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if rep, err := answer([]string{addr}, 0); err != nil || rep[0] != addr+" open" {
		t.Errorf("%v %v", rep, err)
	}
	_ = l.Close()
	if _, err := answer([]string{addr}, 0); err == nil {
		t.Error("a target that is down answered")
	}
	if _, err := answer(nil, 0); err == nil {
		t.Error("no target counts as an answer")
	}
}

func TestCredentialAnswersOnlyItsOwnRepository(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "r"), []byte("tok\n"), 0o600)
	src := []string{"o/r@c=r"}
	ask := func(base, op, proto, host, path string) error {
		return credentialFor(dir, base, src, op, "protocol="+proto+"\nhost="+host+"\npath="+path+"\n\n")
	}
	if err := ask("https://forge.test", "get", "https", "forge.test", "o/r.git"); err != nil {
		t.Errorf("own repository refused: %v", err)
	}
	for name, err := range map[string]error{
		"other host":  ask("https://forge.test", "get", "https", "evil.test", "o/r.git"),
		"other repo":  ask("https://forge.test", "get", "https", "forge.test", "o/other.git"),
		"plain http":  ask("https://forge.test", "get", "http", "forge.test", "o/r.git"),
		"store":       ask("https://forge.test", "store", "https", "forge.test", "o/r.git"),
		"plain forge": ask("http://forge.test", "get", "https", "forge.test", "o/r.git"),
	} {
		if err == nil {
			t.Errorf("%s got the token", name)
		}
	}
}

func TestFixture(t *testing.T) {
	forge := t.TempDir()
	repo := filepath.Join(forge, "o", "r.git")
	_ = os.MkdirAll(filepath.Join(repo, "d"), 0o755)
	run(t, repo, "init", "-q")
	run(t, repo, "config", "uploadpack.allowAnySHA1InWant", "true")
	run(t, repo, "commit", "-qm", "base", "--allow-empty")
	base := run(t, repo, "rev-parse", "HEAD")
	_ = os.WriteFile(filepath.Join(repo, "d", "f"), []byte("one\n\n"), 0o644)
	run(t, repo, "add", ".")
	run(t, repo, "commit", "-qm", "head")
	head := run(t, repo, "rev-parse", "HEAD")
	url, vol := "file://"+forge, t.TempDir()
	sources := []string{"o/r@" + base + "=r"}
	if err := source(vol, url, sources); err != nil {
		t.Fatal(err)
	}
	if err := fixture(vol, url, sources, []string{"o/r@" + head + "=x:d/f"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(vol, "fixtures", "x")); string(got) != "one\n\n" {
		t.Errorf("fixture is %q", got)
	}
	if err := exec.Command("git", "-C", filepath.Join(vol, "src", "r"), "cat-file", "-e", head).Run(); err == nil {
		t.Error("the check's clone learned the delivery commit from the fixture")
	}
	if e, _ := os.ReadDir(vol); len(e) != 2 {
		t.Errorf("left in the volume: %v", e)
	}
	for _, file := range []string{"d/gone", "d"} {
		if err := fixture(vol, url, sources, []string{"o/r@" + head + "=x:" + file}); !errors.Is(err, errInput) {
			t.Errorf("%s is %v, want a missing input", file, err)
		}
	}
	if err := fixture(vol, url, []string{"o/other@" + base + "=r"}, []string{"o/r@" + head + "=x:d/f"}); err == nil {
		t.Error("read a fixture from a repository that is not a source")
	}
	if err := fixture(vol, url, sources, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(vol, "fixtures")); err == nil {
		t.Error("a retry kept the last try's fixtures")
	}
}

// The whole path of a source token: minted for one repository, used by git over HTTPS,
// ended after the fetch, and left nowhere that a later container can see.
func TestPrivateSourcesWithTheirOwnTokens(t *testing.T) {
	root, ctx := t.TempDir(), context.Background()
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	hub := githubtest.New(&key.PublicKey, time.Now)
	defer hub.Close()
	api, err := token.NewClient(hub.URL, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	app := &token.App{Client: api, ID: hub.AppID, Installation: hub.Installation, Key: key}
	creds, vol := t.TempDir(), t.TempDir()
	var sources, values []string
	for _, name := range []string{"one", "two"} {
		repo := filepath.Join(root, "o", name+".git")
		_ = os.MkdirAll(repo, 0o755)
		run(t, repo, "init", "-q")
		run(t, repo, "config", "uploadpack.allowAnySHA1InWant", "true")
		_ = os.WriteFile(filepath.Join(repo, "file"), []byte(name), 0o644)
		run(t, repo, "add", "file")
		run(t, repo, "commit", "-q", "-m", name)
		hub.Repos[name] = nil
		tok, err := app.Mint(ctx, "o/"+name, token.ReadSource)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(creds, name), []byte(tok.Value), 0o600)
		values = append(values, tok.Value)
		sources = append(sources, "o/"+name+"@"+run(t, repo, "rev-parse", "HEAD")+"="+name)
	}
	web, ca, err := hub.GitHTTPS(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer web.Close()
	helper, gitConfig = "CREDENTIAL_DIR="+creds+" "+os.Args[0], []string{"-c", "http.sslCAInfo=" + ca}
	defer func() { helper, gitConfig = staged.Helper, nil }()

	if err := source(vol, web.URL, sources); err != nil {
		t.Fatal(err)
	}
	second, _, _ := strings.Cut(sources[1], "=")
	if err := fixture(vol, web.URL, sources, []string{second + "=x:file"}); err != nil {
		t.Fatal(err)
	}
	digest, err := cache(vol, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws := t.TempDir()
	if err := seed(vol, ws, digest); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{vol, ws} {
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			raw, _ := os.ReadFile(p)
			for _, v := range values {
				if strings.Contains(string(raw), v) {
					t.Errorf("a token was left in %s", p)
				}
			}
			return err
		})
	}
	revoke(creds, hub.URL, sources)
	for v, tok := range hub.Tokens {
		if !tok.Revoked {
			t.Errorf("%s for %s still works", v, tok.Repo)
		}
	}
	if err := source(t.TempDir(), web.URL, sources); err == nil {
		t.Error("fetched with ended tokens")
	}
}

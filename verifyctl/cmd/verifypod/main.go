// Command verifypod is the in-pod helper of a verify run. It is baked into the runner
// image and runs in three containers: source and cache (staging Job) and seed
// (witness Job). probe runs outside a verify run, to show what a policy does.
// It never runs anything from the sources, and the check itself does
// not run under it: the kubelet starts the check's argv directly.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/verifyctl/staged"
	"github.com/medici-finance/assay/verifyctl/token"
)

// Tests replace these to fetch over HTTPS without the runner image.
var (
	helper        = staged.Helper
	credentialDir = staged.CredentialDir
	gitConfig     []string
)

// errInput marks a declared input that does not exist.
var errInput = errors.New("declared input not found")

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: verifypod source|cache|seed|probe|credential")
		os.Exit(2)
	}
	fl := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	baseURL := fl.String("base-url", "https://github.com", "forge the sources are fetched from")
	revokeAt := fl.String("revoke-at", "", "GitHub API where the source tokens are ended once they are used")
	digest := fl.String("digest", "", "digest the staged volume must have")
	wait := fl.Duration("probe-wait", 30*time.Second, "how long the network policy may take to apply")
	want := fl.String("want", "", "for probe: closed, every target must be unreachable; or open, every target must answer")
	var sources, modules, probes, fixtures list
	fl.Var(&sources, "source", "<owner/repo>@<commit>=<name>, repeatable")
	fl.Var(&fixtures, "fixture", "<owner/repo>@<commit>=<name>:<path> of one file, repeatable")
	fl.Var(&modules, "module", "<name>/<dir> of a Go module, repeatable")
	fl.Var(&probes, "probe", "host:port that must be unreachable, repeatable")
	_ = fl.Parse(os.Args[2:])

	var msg staged.Message
	var err error
	switch os.Args[1] {
	case "source":
		if err = source(staged.Volume, *baseURL, sources); err == nil {
			err = fixture(staged.Volume, *baseURL, sources, fixtures)
		}
		if *revokeAt != "" {
			revoke(credentialDir, *revokeAt, sources)
		}
	case "cache":
		msg.Digest, err = cache(staged.Volume, modules)
	case "seed":
		if msg.Egress, err = probe(probes, *wait); err == nil {
			err = seed(staged.Volume, staged.Workspace, *digest)
		}
	case "probe":
		switch *want {
		case "closed":
			msg.Egress, err = probe(probes, *wait)
		case "open":
			msg.Egress, err = answer(probes, *wait)
		default:
			err = errors.New("-want must be closed or open")
		}
	case "credential":
		in, err := io.ReadAll(os.Stdin)
		if err != nil || credentialFor(credentialDir, *baseURL, sources, fl.Arg(0), string(in)) != nil {
			os.Exit(1)
		}
		return
	default:
		err = fmt.Errorf("unknown mode %q", os.Args[1])
	}
	if err != nil {
		msg.Error = err.Error()
		if len(msg.Error) > 1500 {
			msg.Error = msg.Error[len(msg.Error)-1500:]
		}
		fmt.Fprintln(os.Stderr, "verifypod:", err)
	}
	raw, _ := json.Marshal(msg)
	if werr := os.WriteFile(staged.MessageFile, raw, 0o644); werr != nil && err == nil {
		err = werr
	}
	switch {
	case errors.Is(err, errInput):
		os.Exit(staged.ExitInput)
	case err != nil:
		os.Exit(1)
	}
}

// missing is what git prints when the repository or commit does not exist.
var missing = regexp.MustCompile(`(?i)not our ref|couldn't find remote ref|repository .*not found|unadvertised object`)

// source fetches exactly the named commits, with their history, into <vol>/src/<name>.
func source(vol, baseURL string, sources []string) error {
	if len(sources) == 0 {
		return errors.New("no source")
	}
	// A failed container start could leave part of a tree behind; begin from nothing.
	if err := os.RemoveAll(filepath.Join(vol, staged.Src)); err != nil {
		return err
	}
	for _, s := range sources {
		repo, commit, name, err := parseSource(s)
		if err != nil {
			return err
		}
		dir := filepath.Join(vol, staged.Src, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		remote := strings.TrimSuffix(baseURL, "/") + "/" + repo + ".git"
		if err := fetch(dir, baseURL, repo, commit, name); err != nil {
			return err
		}
		for _, args := range [][]string{
			{"-c", "advice.detachedHead=false", "checkout", "-q", "--detach", commit},
			{"update-ref", "refs/remotes/origin/main", commit},
			{"remote", "add", "origin", remote},
		} {
			if out, err := git(dir, args...); err != nil {
				return fmt.Errorf("%s: git %s: %w: %s", repo, args[0], err, out)
			}
		}
		if got, err := git(dir, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(got) != commit {
			return fmt.Errorf("%s: checked out %s, not %s", repo, strings.TrimSpace(got), commit)
		}
		fmt.Printf("source %s %s\n", repo, commit)
	}
	return nil
}

// fetch makes dir a repository that holds exactly one commit and its history. name is
// the source whose token it may use. extra arguments go to git fetch.
//
// A forge also serves the commits of forks, so a fetch by commit does not show whose it is.
// The poller settles that before it names a commit in a run; here only the content counts.
func fetch(dir, baseURL, repo, commit, name string, extra ...string) error {
	cred := fmt.Sprintf("!%s credential --base-url=%s --source=%s@%s=%s", helper, baseURL, repo, commit, name)
	args := []string{"-c", "http.followRedirects=false", "-c", "credential.useHttpPath=true", "-c", "credential.helper=", "-c", "credential.helper=" + cred,
		"fetch", "-q", "--no-tags", "--no-recurse-submodules"}
	args = append(append(args, extra...), strings.TrimSuffix(baseURL, "/")+"/"+repo+".git", commit)
	if out, err := git(dir, "init", "-q"); err != nil {
		return fmt.Errorf("%s: git init: %w: %s", repo, err, out)
	}
	if out, err := git(dir, args...); err != nil {
		if missing.MatchString(out) {
			return fmt.Errorf("%w: %s at %s", errInput, repo, commit)
		}
		return fmt.Errorf("%s: git fetch: %w: %s", repo, err, out)
	}
	return nil
}

// fixture writes each named file into <vol>/fixtures. The commit is fetched into a
// repository of its own, so the check's clone does not learn about it. Its repository
// must be one of the sources, whose token it uses.
func fixture(vol, baseURL string, sources, fixtures []string) error {
	if err := os.RemoveAll(filepath.Join(vol, staged.Fixtures)); err != nil || len(fixtures) == 0 {
		return err
	}
	scratch := filepath.Join(vol, "fixture-source")
	defer func() { _ = os.RemoveAll(scratch) }()
	if err := os.MkdirAll(filepath.Join(vol, staged.Fixtures), 0o755); err != nil {
		return err
	}
	for i, f := range fixtures {
		from, file, ok := strings.Cut(f, ":")
		repo, commit, name, err := parseSource(from)
		if err != nil || !ok || file == "" {
			return fmt.Errorf("malformed fixture %q", f)
		}
		at := slices.IndexFunc(sources, func(s string) bool { return strings.HasPrefix(s, repo+"@") })
		if at < 0 {
			return fmt.Errorf("fixture %s: %s is not a source of this check", name, repo)
		}
		_, _, owner, err := parseSource(sources[at])
		if err != nil {
			return err
		}
		dir := filepath.Join(scratch, fmt.Sprint(i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := fetch(dir, baseURL, repo, commit, owner, "--depth=1"); err != nil {
			return err
		}
		if kind, err := git(dir, "cat-file", "-t", commit+":"+file); err != nil || strings.TrimSpace(kind) != "blob" {
			return fmt.Errorf("%w: %s has no file %s at %s", errInput, repo, file, commit)
		}
		data, err := git(dir, "cat-file", "blob", commit+":"+file)
		if err != nil {
			return fmt.Errorf("fixture %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(vol, staged.Fixtures, name), []byte(data), 0o644); err != nil {
			return err
		}
		fmt.Printf("fixture %s %s:%s\n", name, commit, file)
	}
	return nil
}

func parseSource(s string) (repo, commit, name string, err error) {
	repo, rest, ok1 := strings.Cut(s, "@")
	commit, name, ok2 := strings.Cut(rest, "=")
	if !ok1 || !ok2 || repo == "" || commit == "" || name == "" || filepath.Base(name) != name {
		return "", "", "", fmt.Errorf("malformed source %q", s)
	}
	return repo, commit, name, nil
}

// git runs with no system, global or inherited configuration.
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", slices.Concat([]string{"-c", "core.hooksPath=/dev/null"}, gitConfig, args)...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0"}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// credentialFor is git's credential helper. It answers only a read for the one forge
// and repository it was started for, and reads the token file only then.
func credentialFor(dir, baseURL string, sources []string, op, request string) error {
	if op != "get" || len(sources) != 1 {
		return errors.New("refused")
	}
	repo, _, name, err := parseSource(sources[0])
	if err != nil {
		return err
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return err
	}
	ask := map[string]string{}
	for _, line := range strings.Split(request, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			ask[k] = v
		}
	}
	if ask["protocol"] != "https" || base.Scheme != "https" || ask["host"] != base.Host || strings.TrimSuffix(ask["path"], ".git") != repo {
		return errors.New("refused")
	}
	token, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	fmt.Printf("username=x-access-token\npassword=%s\n", strings.TrimSpace(string(token)))
	return nil
}

// revoke ends the source tokens as soon as nothing needs them. It is not worth failing
// the run over: GitHub ends them within the hour anyway.
func revoke(dir, api string, sources []string) {
	one := func(source string) error {
		_, _, name, err := parseSource(source)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		c, err := token.NewClient(api, time.Now)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return c.Revoke(ctx, token.Token{Value: strings.TrimSpace(string(raw))})
	}
	for _, s := range sources {
		if err := one(s); err != nil {
			fmt.Fprintf(os.Stderr, "verifypod: the token for %s was not ended early: %v\n", s, err)
		}
	}
}

// cache downloads the declared modules' dependencies and digests the volume. A module
// directory that is absent at this commit is skipped: the check may be what adds it.
func cache(vol string, modules []string) (string, error) {
	mod := filepath.Join(vol, staged.Mod)
	// Like the sources: whatever is already there was not downloaded by this container.
	if err := errors.Join(os.RemoveAll(mod), os.MkdirAll(mod, 0o755)); err != nil {
		return "", err
	}
	for _, m := range modules {
		dir := filepath.Join(vol, staged.Src, m)
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); errors.Is(err, fs.ErrNotExist) {
			fmt.Printf("cache skip %s: no go.mod\n", m)
			continue
		}
		cmd := exec.Command("go", "mod", "download")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOMODCACHE="+mod, "GOFLAGS=-modcacherw", "GOWORK=off", "GOTOOLCHAIN=local", "GOVCS=*:off")
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("go mod download in %s: %w: %s", m, err, out)
		}
		fmt.Printf("cache %s\n", m)
	}
	return staged.Digest(vol)
}

// closedRounds is how often in a row every target must be unreachable. A Pod's network
// can be dead for a moment before it is set up, which looks the same as a policy.
const closedRounds = 3

func reach(target string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", target)
	if err == nil {
		_ = conn.Close()
	}
	return err == nil
}

// probe waits until no target can be reached, then reports each one. If one is still
// open at the end the run stops here, before the check starts.
func probe(targets []string, wait time.Duration) ([]string, error) {
	if len(targets) == 0 {
		return nil, errors.New("no egress probe target")
	}
	deadline := time.Now().Add(wait)
	for closed := 0; ; {
		var report, open []string
		for _, t := range targets {
			if reach(t) {
				open = append(open, t)
				report = append(report, t+" open")
				continue
			}
			report = append(report, t+" refused")
		}
		fmt.Println("egress", report)
		if closed++; len(open) > 0 {
			closed = 0
		}
		if closed == closedRounds {
			return report, nil
		}
		if len(open) > 0 && time.Now().After(deadline) {
			return report, fmt.Errorf("the witness network is open: %s", strings.Join(open, " "))
		}
		time.Sleep(time.Second)
	}
}

// answer waits until every target has answered. It is the other half of a probe: a
// target that is down is as unreachable as one that a policy closes.
func answer(targets []string, wait time.Duration) ([]string, error) {
	if len(targets) == 0 {
		return nil, errors.New("no probe target")
	}
	var report []string
	deadline := time.Now().Add(wait)
	for _, t := range targets {
		for !reach(t) {
			if time.Now().After(deadline) {
				return report, fmt.Errorf("%s does not answer", t)
			}
			time.Sleep(time.Second)
		}
		report = append(report, t+" open")
	}
	fmt.Println("egress", report)
	return report, nil
}

// seed checks the staged volume against the digest the staging Job reported and copies
// the sources into the writable workspace.
func seed(vol, workspace, want string) error {
	got, err := staged.Digest(vol)
	if err != nil {
		return err
	}
	if want == "" || got != want {
		return fmt.Errorf("the staged volume's digest is %s, not %s", got, want)
	}
	entries, err := os.ReadDir(filepath.Join(vol, staged.Src))
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.CopyFS(filepath.Join(workspace, e.Name()), os.DirFS(filepath.Join(vol, staged.Src, e.Name()))); err != nil {
			return err
		}
	}
	return nil
}

package runner

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// publicModules are the hosts whose module paths may be told to the public proxy and the public
// checksum database. A path at github.com may be too, unless its owner is one of ours.
var publicModules = [...]string{"golang.org/x/", "google.golang.org/", "gopkg.in/", "go.uber.org/", "go.opentelemetry.io/",
	"go.etcd.io/", "go.yaml.in/", "honnef.co/", "gotest.tools/", "sigs.k8s.io/", "k8s.io/", "cloud.google.com/", "modernc.org/", "rsc.io/",
	"lukechampine.com/", "filippo.io/", "dario.cat/", "mvdan.cc/", "cel.dev/", "gomodules.xyz/", "gitlab.com/gitlab-org/api/"}

var onGithub = regexp.MustCompile(`^github\.com/[A-Za-z0-9_.-]+/`)

// private says why a module path may not leave this machine; "" when it may. A path that nobody
// vouches for is private.
func private(module string, owners, patterns []string) string {
	low := strings.ToLower(module)
	for _, o := range owners {
		o = strings.ToLower(o)
		// gopkg.in/x.v1 is github.com/go-x/x.
		if parts := strings.Split(low, "/"); len(parts) > 1 && (parts[1] == o || parts[0] == "gopkg.in" && "go-"+strings.Split(parts[1], ".v")[0] == o) {
			return "it belongs to " + o
		}
	}
	for _, p := range patterns {
		p = strings.TrimSuffix(p, "/")
		parts, n := strings.Split(module, "/"), strings.Count(p, "/")+1
		if ok, err := path.Match(p, strings.Join(parts[:min(n, len(parts))], "/")); ok || err != nil {
			return "GOPRIVATE, GONOPROXY or GONOSUMDB has " + p
		}
	}
	if onGithub.MatchString(module) || slices.ContainsFunc(publicModules[:], func(h string) bool { return strings.HasPrefix(module, h) }) {
		return ""
	}
	return "its host is not known to be public"
}

type goMod struct {
	Require []struct{ Path, Version string }
	Replace []struct {
		Old, New struct{ Path, Version string }
	}
}

func readGoMod(ctx context.Context, file string, env []string) (m goMod, err error) {
	cmd := exec.CommandContext(ctx, "go", "mod", "edit", "-json", file) // reads the file, asks nobody
	cmd.Env = env
	out, err := cmd.Output()
	if err == nil {
		err = json.Unmarshal(out, &m)
	}
	if err != nil {
		return m, fmt.Errorf("its go.mod does not read: %w", err)
	}
	return m, nil
}

type module struct{ path, version string }

// requested lists every module that `go mod download` in dir could ask for: what go.mod and,
// through its folder replacements, the go.mod files there require, what it puts in their place, and
// what go.sum names. top is the folder that holds all of the commit's go.mod files. sums are the
// lines of go.sum by module and version.
func requested(ctx context.Context, top, dir string, env []string) (out []module, sums map[string]string, err error) {
	main, err := readGoMod(ctx, filepath.Join(dir, "go.mod"), env)
	if err != nil {
		return nil, nil, err
	}
	folder := map[string]string{} // by path, or path and version
	for _, r := range main.Replace {
		if r.New.Version != "" {
			out = append(out, module{r.New.Path, r.New.Version})
			continue
		}
		folder[strings.TrimSuffix(r.Old.Path+"@"+r.Old.Version, "@")] = filepath.Join(dir, filepath.FromSlash(r.New.Path))
	}
	seen := map[string]bool{}
	for todo := []goMod{main}; len(todo) > 0; todo = todo[1:] {
		for _, r := range todo[0].Require {
			at := cmp.Or(folder[r.Path+"@"+r.Version], folder[r.Path])
			switch {
			case at == "":
				out = append(out, module{r.Path, r.Version})
			case !seen[at]:
				seen[at] = true
				if rel, err := filepath.Rel(top, at); err != nil || !filepath.IsLocal(rel) {
					return nil, nil, errors.New("it replaces a module by a folder outside the repository")
				}
				next, err := readGoMod(ctx, filepath.Join(at, "go.mod"), env)
				if err != nil {
					return nil, nil, fmt.Errorf("the folder that replaces %s: %w", r.Path, err)
				}
				todo = append(todo, next)
			}
		}
	}
	if sums, err = readGoSum(dir); err != nil && (len(out) > 0 || !errors.Is(err, os.ErrNotExist)) {
		return nil, nil, err
	}
	for k := range sums {
		name, version, _ := strings.Cut(k, " ")
		out = append(out, module{name, strings.TrimSuffix(version, "/go.mod")})
	}
	return out, sums, nil
}

// readGoSum gives the hashes by "module version" and "module version/go.mod".
func readGoSum(dir string) (map[string]string, error) {
	b, err := os.ReadFile(filepath.Join(dir, "go.sum"))
	if err != nil {
		return nil, fmt.Errorf("it has no go.sum, so nothing says what may be downloaded: %w", err)
	}
	sums := map[string]string{}
	for line := range strings.Lines(string(b)) {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) != 3 || sums[f[0]+" "+f[1]] != "" && sums[f[0]+" "+f[1]] != f[2] {
			return nil, errors.New("its go.sum does not read, or says two things of " + f[0])
		}
		sums[f[0]+" "+f[1]] = f[2]
	}
	return sums, nil
}

// bound lays out in dir, for go to download from, what the given module cache has of the files that
// sums name. Go holds those against the sums. Of a file that no sum names it would believe anything.
func bound(given, dir string, sums map[string]string) error {
	escaped := func(s string) string { // the cache's own spelling, safe where letter case is not kept
		var b strings.Builder
		for _, r := range s {
			if unicode.IsUpper(r) {
				b.WriteByte('!')
			}
			b.WriteRune(unicode.ToLower(r))
		}
		return b.String()
	}
	for k := range sums {
		name, version, _ := strings.Cut(k, " ")
		version, mod := strings.CutSuffix(version, "/go.mod")
		file := filepath.FromSlash(escaped(name) + "/@v/" + escaped(version))
		if !filepath.IsLocal(file) {
			return fmt.Errorf("go.sum names %.80q, which is no module", name)
		}
		kinds := []string{".zip"}
		if mod {
			kinds = []string{".mod", ".info"}
		}
		for _, kind := range kinds {
			from, to := filepath.Join(given, file+kind), filepath.Join(dir, file+kind)
			if _, err := os.Stat(from); err != nil {
				continue // then it cannot be had here
			}
			if err := errors.Join(os.MkdirAll(filepath.Dir(to), 0o755), os.Symlink(from, to)); err != nil {
				return err
			}
		}
	}
	return nil
}

// privatePatterns are what the operator marked as private, in the environment or with go env -w.
func privatePatterns(ctx context.Context, host []string) ([]string, error) {
	keys := []string{"GOPRIVATE", "GONOPROXY", "GONOSUMDB"}
	cmd := exec.CommandContext(ctx, "go", append([]string{"env"}, keys...)...)
	cmd.Env = append(slices.Clone(host), "GOTOOLCHAIN=local", "GOWORK=off")
	out, err := cmd.Output()
	for _, kv := range host { // GONOPROXY hides a GOPRIVATE beside it, and either is a word of the operator
		if k, v, _ := strings.Cut(kv, "="); slices.Contains(keys, k) {
			out = append(append(out, '\n'), v...)
		}
	}
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == ',' || r == '\n' || r == '\r' || r == ' ' }), err
}

// fetcher downloads modules on the host, before any check runs.
type fetcher struct {
	scratch, cache string
	given          string // a cache to take them from first; it is only believed where go.sum says the same
	host, owners   []string
	web            http.RoundTripper
	done           map[string][]string // by commit: what could not be had
	broken         error
	public         *string // once asked: why the public repository is not proven to be public
}

// fetch downloads what the go.mod and go.sum files of the commit name. Only those files are laid
// out, so no code of the commit runs. Asking tells the proxy and the checksum database a name, so a
// module that needs one private path asks for nothing at all. It returns the modules that could not
// be had: a check that then stops on resolution has not answered.
func (f *fetcher) fetch(ctx context.Context, s source) ([]string, error) {
	if gaps, ok := f.done[s.commit]; ok || f.broken != nil {
		return gaps, f.broken
	}
	list, err := git(ctx, s.repo, "ls-tree", "-r", "-z", "--name-only", s.commit)
	if err != nil {
		return nil, err
	}
	var mods []string
	dir := filepath.Join(f.scratch, "modules-"+s.commit)
	defer func() { _ = os.RemoveAll(dir) }()
	for _, name := range strings.Split(list, "\x00") {
		base := path.Base(name)
		if base != "go.mod" && base != "go.sum" || strings.Contains("/"+name, "/testdata/") || strings.Contains("/"+name, "/vendor/") {
			continue
		}
		b, err := gitBytes(ctx, s.repo, "cat-file", "blob", s.commit+":"+name)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		at := filepath.Join(dir, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, b, 0o644)); err != nil {
			return nil, err
		}
		if base == "go.mod" {
			mods = append(mods, path.Dir(name))
		}
	}
	// Of the host only what reaches the network at all: no other proxy, no exception from the
	// checksum database, no direct fetch, no login.
	env := []string{"GOWORK=off", "GOFLAGS=-mod=readonly", "GOTOOLCHAIN=local", "GOENV=off", "GOTELEMETRY=off", "GOPROXY=https://proxy.golang.org",
		"GOSUMDB=sum.golang.org", "GOVCS=*:off", "GOMODCACHE=" + f.cache, "GOPATH=" + filepath.Join(f.scratch, "gopath"), "GOCACHE=" + filepath.Join(f.scratch, "modules-cache"), "HOME=" + f.scratch}
	for _, kv := range f.host {
		switch k, _, _ := strings.Cut(kv, "="); k {
		case "PATH", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy", "SSL_CERT_FILE", "SSL_CERT_DIR", "SystemRoot":
			env = append(env, kv)
		}
	}
	if err := quiet(f.scratch); err != nil {
		return nil, err
	}
	var gaps []string
	for _, m := range mods {
		at, lacks := filepath.Join(dir, filepath.FromSlash(m)), ""
		if f.given != "" {
			sums, err := readGoSum(at)
			has, err2 := os.MkdirTemp(f.scratch, "given-")
			if err == nil {
				err = bound(filepath.Join(f.given, "cache", "download"), has, sums)
			}
			if err = errors.Join(err2, err); err != nil && !errors.Is(err, os.ErrNotExist) {
				gaps = append(gaps, m+": "+err.Error())
				continue
			}
			from := (&url.URL{Scheme: "file", Path: filepath.ToSlash(has)}).String()
			out, err := goDownload(ctx, at, append(slices.Clone(env), "GOPROXY="+from, "GOSUMDB=off"))
			if err == nil {
				continue
			}
			if strings.Contains(string(out), "SECURITY ERROR") || strings.Contains(string(out), "checksum mismatch") {
				f.broken = fmt.Errorf("the module cache %s holds something else than go.sum of %s says: %s", f.given, m, lastLine(out))
				return nil, f.broken
			}
			lacks = "; the given module cache has nothing that go.sum binds for " + lastLine(out)
		} else if _, err := goDownload(ctx, at, append(slices.Clone(env), "GOPROXY=off", "GOSUMDB=off")); err == nil {
			continue // nothing to ask for
		}
		if err := f.mayAsk(ctx, dir, at, env); err != nil {
			gaps = append(gaps, m+": nothing was asked for: "+strings.ReplaceAll(err.Error(), "\n", " ")+lacks)
		} else if out, err := goDownload(ctx, at, env); err != nil {
			gaps = append(gaps, m+": "+lastLine(out)+lacks)
		}
	}
	f.done[s.commit] = gaps
	return gaps, ctx.Err()
}

// quiet switches Go's telemetry off for the home directory. Each go command would leave a process
// behind that still writes there when the folder is to be removed.
func quiet(home string) error {
	dir := filepath.Join(home, ".config", "go", "telemetry")
	return errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, "mode"), []byte("off"), 0o644))
}

func goDownload(ctx context.Context, dir string, env []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", "mod", "download")
	cmd.Dir, cmd.Env = dir, env
	return cmd.CombinedOutput()
}

// mayAsk is nil when every module of dir may be asked for.
func (f *fetcher) mayAsk(ctx context.Context, top, dir string, env []string) error {
	all, sums, err := requested(ctx, top, dir, env)
	if err != nil {
		return err
	}
	if len(f.owners) == 0 {
		return errors.New("this runner does not know whose repository it is, so it cannot tell private modules")
	}
	patterns, err := privatePatterns(ctx, f.host)
	if err != nil {
		return fmt.Errorf("what the operator keeps private is not known: %w", err)
	}
	assays := false
	for _, m := range all {
		owners := f.owners
		if m.path == assay || strings.HasPrefix(m.path, assay+"/") {
			assays, owners = true, nil
			for _, k := range []string{m.path + " " + m.version, m.path + " " + m.version + "/go.mod"} {
				if h, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sums[k], "h1:")); err != nil || len(h) != sha256.Size {
					return fmt.Errorf("go.sum does not bind %s", k)
				}
			}
		}
		if why := private(m.path, owners, patterns); why != "" {
			return fmt.Errorf("%s may be private: %s", m.path, why)
		}
	}
	if !assays {
		return nil
	}
	if f.public == nil {
		why := ""
		if err := assayIsPublic(ctx, f.web); err != nil {
			why = err.Error()
		}
		f.public = &why
	}
	if *f.public != "" {
		return errors.New(assay + " is not proven to be public: " + *f.public)
	}
	return nil
}

// This tool's own repository is public and others use its modules, so its owner's name alone does
// not make them private. That it still is the same public repository is asked each time.
const (
	assay        = "github.com/medici-finance/assay"
	assayID      = 1321833604
	assayOwnerID = 298844171
)

// assayIsPublic asks without a login, a proxy or a redirect, any of which could answer for another.
func assayIsPublic(ctx context.Context, web http.RoundTripper) error {
	if web == nil {
		web = &http.Transport{}
	}
	client := http.Client{Transport: web, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	name := strings.TrimPrefix(assay, "github.com/")
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+name, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	var got struct {
		ID         int64
		FullName   string `json:"full_name"`
		Private    *bool
		Visibility string
		Owner      struct{ ID int64 }
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("github.com answers %s", res.Status)
	}
	body, err := readCapped(res.Body, 64<<10)
	if err != nil {
		return fmt.Errorf("the answer of github.com: %w", err)
	}
	if err := json.Unmarshal(body, &got); err != nil {
		return fmt.Errorf("the answer of github.com does not read: %w", err)
	}
	if got.ID != assayID || got.Owner.ID != assayOwnerID || got.FullName != name || got.Private == nil || *got.Private || got.Visibility != "public" {
		return errors.New("github.com describes another repository, or a private one")
	}
	return nil
}

// readCapped refuses what is longer than most: cut off, it would pass for the whole answer.
func readCapped(from io.Reader, most int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(from, most+1))
	if err == nil && int64(len(b)) > most {
		err = fmt.Errorf("it is longer than %d bytes", most)
	}
	return b, err
}

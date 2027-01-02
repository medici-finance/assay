package cellscratch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// This file reads Git configuration from outside the repositories that are judged: the one
// Git uses for this process, and the one the desk had. A rule there can send a server's
// address somewhere else, and then a row that shows only the address as typed, or a
// remote's name, proves nothing.

// gitSettings is what a desk's environment told Git about configuration outside its
// repositories. Only names of files are kept: a value given in the environment can be a
// credential.
type gitSettings struct {
	Home     string `json:"home,omitempty"`
	XDG      string `json:"xdg,omitempty"`
	Global   string `json:"global,omitempty"`
	System   string `json:"system,omitempty"`
	NoSystem string `json:"no_system,omitempty"`
	// Redirects: a rule sent server addresses elsewhere when the desk started, or that could
	// not be told.
	Redirects bool `json:"redirects,omitempty"`
}

// fields pairs each variable gitSettings keeps with its place.
func (g *gitSettings) fields() map[string]*string {
	return map[string]*string{
		"HOME": &g.Home, "XDG_CONFIG_HOME": &g.XDG,
		"GIT_CONFIG_GLOBAL": &g.Global, "GIT_CONFIG_SYSTEM": &g.System, "GIT_CONFIG_NOSYSTEM": &g.NoSystem,
	}
}

// gitSettingsOf reads the settings in env, the environment of a desk that is starting; nil
// for an environment nobody gave.
func gitSettingsOf(env []string) *gitSettings {
	if env == nil {
		return nil
	}
	g := &gitSettings{}
	keep := g.fields()
	for _, entry := range env {
		if key, value, _ := strings.Cut(entry, "="); keep[key] != nil {
			*keep[key] = value
		}
	}
	for _, name := range []*string{&g.Global, &g.System} {
		if *name == "" {
			continue
		}
		// A relative name means another file in every directory.
		g.Redirects = g.Redirects || !filepath.IsAbs(*name)
		if _, err := os.Stat(*name); errors.Is(err, os.ErrNotExist) {
			*name = "" // so a recorded file that is missing later was there
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitConfigLimit)
	defer cancel()
	g.Redirects = g.Redirects || redirects(ctx, configEnv(env))
	return g
}

// env is the environment to read the same files in again. What was not set, or named no
// file, is read as Git's default: that reads more than the desk's Git did, never less.
func (g *gitSettings) env() []string {
	env := slices.DeleteFunc(configEnv(os.Environ()), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		return strings.HasPrefix(key, "GIT_") || g.fields()[key] != nil
	})
	for key, value := range g.fields() {
		if *value != "" {
			env = append(env, key+"="+*value)
		}
	}
	slices.Sort(env)
	return env
}

const (
	gitConfigLimit = 10 * time.Second
	gitConfigFiles = 100 // conditional files read for one configuration
)

// configEnv is env with everything that decides which configuration Git reads, and no other
// Git setting: nothing in it selects a repository or a program.
func configEnv(env []string) []string {
	var out []string
	for _, entry := range env {
		if key := strings.ToUpper(entry); !strings.HasPrefix(key, "GIT_") || strings.HasPrefix(key, "GIT_SSL_") || strings.HasPrefix(key, "GIT_CONFIG_") {
			out = append(out, entry)
		}
	}
	return out
}

// outsideGit is Git in the environment env and in no repository.
func outsideGit(ctx context.Context, env []string, args ...string) *exec.Cmd {
	root := filepath.VolumeName(os.TempDir()) + string(filepath.Separator)
	cmd := sourceGitCmd(ctx, root, args...)
	cmd.Dir = root
	// sourceGitCmd leaves the user's configuration out
	cmd.Env = append(slices.Clone(env), "GIT_CEILING_DIRECTORIES="+root, "LC_ALL=C")
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

// errWarned: Git reported success and wrote on standard error too. What it warns of can have
// changed its answer or left a part out, so the answer clears nothing.
var errWarned = errors.New("it wrote a warning or a notice, not shown here, so its answer does not count")

// quietly runs cmd and returns its output; an error if it wrote on standard error.
func quietly(cmd *exec.Cmd) ([]byte, error) {
	var out, words proofBuffer
	cmd.Stdout, cmd.Stderr = &out, &words
	err := cmd.Run()
	if err == nil && words.Len() > 0 {
		err = errWarned
	}
	return out.Bytes(), err
}

// userGitCmd is Git under the configuration it uses for this process, and no repository's.
func userGitCmd(ctx context.Context, args ...string) *exec.Cmd {
	return outsideGit(ctx, configEnv(os.Environ()), args...)
}

// uncounted tells in a kept row why a push or fetch that the clone noted cleared nothing.
const uncounted = "; notes without a server's address did not count: your Git configuration, or the desk's, sends addresses to no server, is not known, or could not be read without a message"

// redirected reports that the configuration of this process, or the one r's desk had, sends
// server addresses to something that is no server, or that either could not be read. What a
// desk had is unknown for one that started before this was recorded.
func (s *Store) redirected(ctx context.Context, r Record) bool {
	if s.redirects == nil {
		s.redirects = map[string]bool{}
	}
	ask := func(env []string) bool {
		key := strings.Join(env, "\x00")
		yes, known := s.redirects[key]
		if !known {
			yes = redirects(ctx, env)
			if ctx.Err() != nil {
				return true
			}
			s.redirects[key] = yes
		}
		return yes
	}
	p, err := s.readProcesses(r.ID)
	if err != nil || p == nil || p.Git == nil || p.Git.Redirects {
		return true
	}
	for _, name := range []string{p.Git.Global, p.Git.System} {
		if _, err := os.Stat(name); name != "" && err != nil {
			return true
		}
	}
	return ask(configEnv(os.Environ())) || ask(p.Git.env())
}

// redirects reads the configuration Git uses in env and every file it includes, those under
// a condition too: whether one held when the desk fetched or pushed is not known.
func redirects(ctx context.Context, env []string) bool {
	yes, err := readRedirects(ctx, env, "", map[string]bool{})
	return yes || err != nil
}

func readRedirects(ctx context.Context, env []string, file string, seen map[string]bool) (bool, error) {
	args := []string{"config", "--null", "--show-origin", "--list", "--includes"}
	if file != "" {
		args = append(args, "--file", file)
	}
	out, err := quietly(outsideGit(ctx, env, args...))
	if err != nil {
		return false, err
	}
	rows := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i+1 < len(rows); i += 2 {
		key, value, _ := strings.Cut(rows[i+1], "\n")
		if redirectRule(key, value) {
			return true, nil
		}
		if !strings.HasPrefix(key, "includeif.") || !strings.HasSuffix(key, ".path") {
			continue
		}
		next, err := includedFile(env, rows[i], value)
		if err != nil {
			return false, err
		}
		if seen[next] {
			continue
		}
		if seen[next] = true; len(seen) > gitConfigFiles {
			return false, errors.New("too many included files")
		}
		if _, err := os.Stat(next); errors.Is(err, os.ErrNotExist) {
			continue // Git passes over it too
		}
		if yes, err := readRedirects(ctx, env, next, seen); yes || err != nil {
			return yes, err
		}
	}
	return false, nil
}

// redirectRule: a rule that rewrites addresses, or a remote that the configuration adds an
// address or a helper to, when that leads to no server.
func redirectRule(key, value string) bool {
	if base, ok := strings.CutPrefix(key, "url."); ok {
		return !onServer(strings.TrimSuffix(strings.TrimSuffix(base, ".insteadof"), ".pushinsteadof"))
	}
	if !strings.HasPrefix(key, "remote.") {
		return false
	}
	return (strings.HasSuffix(key, ".url") || strings.HasSuffix(key, ".pushurl")) && !onServer(value) || strings.HasSuffix(key, ".vcs")
}

// includedFile is the file an include names, as Git finds it: from the home directory, or
// from the directory of the file that names it.
func includedFile(env []string, origin, name string) (string, error) {
	if rest, ok := strings.CutPrefix(name, "~/"); ok {
		for _, entry := range env {
			if home, ok := strings.CutPrefix(entry, "HOME="); ok && filepath.IsAbs(home) {
				return filepath.Join(home, rest), nil
			}
		}
		return "", fmt.Errorf("included file %q: no home directory", name)
	}
	if filepath.IsAbs(name) {
		return name, nil
	}
	from, ok := strings.CutPrefix(origin, "file:")
	if !ok || !filepath.IsAbs(from) || name == "" || strings.ContainsAny(name[:1], "~%:") {
		return "", fmt.Errorf("included file %q cannot be found", name)
	}
	return filepath.Join(filepath.Dir(from), name), nil
}

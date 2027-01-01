package cellscratch

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// This file holds the two places where the judgement of a dead desk's repositories looks
// at the user's own Git configuration, and the only one that uses the network. The
// periodic sweep never does: AskServers is for a command a person runs.

// ServerAskLimit bounds one question to one server.
var ServerAskLimit = 30 * time.Second

// serverAsker answers what a server has now. Every address is asked once per sweep,
// however many repositories name it.
type serverAsker struct {
	list    func(ctx context.Context, address string) ([]byte, error)
	answers map[string]serverAnswer
	asked   []AskedServer
}

type serverAnswer struct {
	has map[string]bool
	err error
}

// AskedServer is one row of the report: an address, without userinfo, and the outcome.
type AskedServer struct {
	Address string `json:"address"`
	Refs    int    `json:"refs"`
	Error   string `json:"error,omitempty"`
}

// AskServers lets this handle's sweeps ask the servers of repositories that no local
// record clears which branches, tags and pull or merge request heads they have. It only
// reads. What a server names now is saved, with its ancestors; nothing else changes: every
// other rule and check still applies.
func (s *Store) AskServers() {
	s.servers = &serverAsker{list: listServer, answers: map[string]serverAnswer{}}
}

// savedRef are the refs whose objects count as saved.
var savedRef = regexp.MustCompile(`^refs/(?:heads/.+|tags/.+|pull/\d+/head|merge-requests/\d+/head)$`)

func (a *serverAsker) has(ctx context.Context, address string) (map[string]bool, error) {
	if !onServer(address) { // the configuration was filtered already; this is the boundary
		return nil, errors.New("its address is not a server's")
	}
	if got, ok := a.answers[address]; ok {
		return got.has, got.err
	}
	ctx, cancel := context.WithTimeout(ctx, ServerAskLimit)
	defer cancel()
	out, err := a.list(ctx, address)
	if ctx.Err() != nil {
		err = fmt.Errorf("no answer within %s", ServerAskLimit)
	}
	got := serverAnswer{err: err}
	row := AskedServer{Address: shownAddress(address)}
	if err == nil {
		got.has = map[string]bool{}
		for line := range strings.Lines(string(out)) {
			sha, ref, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
			if ok && objectName.MatchString(sha) && savedRef.MatchString(ref) {
				got.has[sha] = true
				row.Refs++
			}
		}
	} else {
		row.Error = err.Error()
	}
	if got.err == nil && row.Refs == 0 {
		got.err = errors.New("it answered without naming a branch, tag or request head, as a web page or an empty repository does")
		row.Error = got.err.Error()
	}
	a.answers[address] = got
	a.asked = append(a.asked, row)
	return got.has, got.err
}

// shownAddress is address without any userinfo, query or fragment, for a report.
func shownAddress(address string) string {
	if u, err := url.Parse(address); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host + u.EscapedPath()
	}
	if _, rest, ok := strings.Cut(address, "@"); ok {
		return rest
	}
	return address
}

// listServer runs `git ls-remote` on address outside any repository, so nothing a desk
// wrote into its clone's configuration (a helper, an ssh command) runs or answers. The
// user's own configuration stays in force, for access; only the protocols that reach a
// server are allowed, so a rewrite to a local path or a remote helper fails. Nothing can
// prompt. A password in the address is not passed on, and Git's own words are never
// repeated: they can hold an address.
func listServer(ctx context.Context, address string) ([]byte, error) {
	target := address
	if u, err := url.Parse(address); err == nil && u.Host != "" && u.User != nil {
		if strings.HasPrefix(strings.ToLower(u.Scheme), "http") {
			u.User = nil
		} else {
			u.User = url.User(u.User.Username())
		}
		target = u.String()
	}
	cmd := userGitCmd(ctx, "-c", "credential.interactive=false", "-c", "core.askPass=", "ls-remote", "--quiet", "--", target)
	cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL=https:http:ssh:git", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=",
		"SSH_ASKPASS_REQUIRE=never", "GCM_INTERACTIVE=never", "GIT_SSH_COMMAND="+userSSH(ctx)+" -o BatchMode=yes -o ConnectTimeout=10", "GIT_OPTIONAL_LOCKS=0")
	var out, words proofBuffer
	cmd.Stdout, cmd.Stderr = &out, &words
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("git ls-remote failed (exit %d): unreachable, or no access without a prompt", exit.ExitCode())
		}
		return nil, errors.New("git ls-remote could not be run")
	}
	return out.Bytes(), nil
}

// userSSH is the ssh command of the user's own Git configuration, or plain ssh. Options
// follow it, as Git's own do, so that it cannot prompt.
func userSSH(ctx context.Context) string {
	out, err := userGitCmd(ctx, "config", "--get", "core.sshCommand").Output()
	if command := strings.TrimSpace(string(out)); err == nil && command != "" {
		return command
	}
	return "ssh"
}

// userGitCmd is Git under the user's own configuration and no repository's.
func userGitCmd(ctx context.Context, args ...string) *exec.Cmd {
	root := filepath.VolumeName(os.TempDir()) + string(filepath.Separator)
	cmd := sourceGitCmd(ctx, root, args...)
	cmd.Dir = root
	cmd.Env = nil // sourceGitCmd leaves the user's configuration out
	for _, entry := range os.Environ() {
		if key := strings.ToUpper(entry); !strings.HasPrefix(key, "GIT_") || strings.HasPrefix(key, "GIT_SSL_") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CEILING_DIRECTORIES="+root, "LC_ALL=C")
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

// rewritten reports that the user's own Git configuration sends server addresses to
// something that is no server, or that this could not be read.
func (s *Store) rewritten(ctx context.Context) bool {
	if s.rewrites == nil {
		out, err := userGitCmd(ctx, "config", "--null", "--list", "--includes").Output()
		if ctx.Err() != nil {
			return true
		}
		yes := err != nil || slices.ContainsFunc(strings.Split(string(out), "\x00"), func(row string) bool {
			key, _, _ := strings.Cut(row, "\n")
			base, ok := strings.CutPrefix(key, "url.")
			base = strings.TrimSuffix(strings.TrimSuffix(base, ".insteadof"), ".pushinsteadof")
			return ok && !onServer(base)
		})
		s.rewrites = &yes
	}
	return *s.rewrites
}

package cellscratch

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// This file is the only place where the judgement of a dead desk's repositories uses the
// network. The periodic sweep never does: AskServers is for a command a person runs.

// ServerAskLimit bounds one question to one server.
var ServerAskLimit = 30 * time.Second

// serverAsker answers what a server has now. Every address is asked once per sweep,
// however many repositories name it.
type serverAsker struct {
	list    func(ctx context.Context, address string) ([]byte, error)
	tell    func(address string) // called before the first contact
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
// other rule and check still applies. tell is given each address right before it is first
// contacted, so a person can still stop.
func (s *Store) AskServers(tell func(address string)) {
	s.servers = &serverAsker{list: listServer, tell: tell, answers: map[string]serverAnswer{}}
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
	var out []byte
	at, err := ledTo(ctx, address)
	if err == nil {
		shown := shownAddress(address)
		if to := shownAddress(at); to != shown {
			shown += ", which your Git configuration sends to " + to
		}
		a.tell(shown)
		out, err = a.list(ctx, address)
	}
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
	if user, rest, ok := strings.Cut(address, "@"); ok && !strings.Contains(user, "/") { // user@host:path, and no path
		return rest
	}
	return address
}

// ledTo is where Git goes for address under the user's own configuration. An answer from
// this machine says nothing about the server that was named, so one that leads here, or to
// no server, is an error.
func ledTo(ctx context.Context, address string) (string, error) {
	out, err := userGitCmd(ctx, "ls-remote", "--get-url", "--", withoutPassword(address)).Output()
	at := strings.TrimSuffix(string(out), "\n")
	if err != nil {
		return "", errors.New("where your Git configuration sends its address could not be told")
	}
	if !onServer(at) {
		return "", errors.New("your Git configuration sends its address to this machine, or to no server")
	}
	return at, nil
}

// withoutPassword is address as it is given to Git.
func withoutPassword(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.User == nil {
		return address
	}
	if strings.HasPrefix(strings.ToLower(u.Scheme), "http") {
		u.User = nil
	} else {
		u.User = url.User(u.User.Username())
	}
	return u.String()
}

// listServer runs `git ls-remote` on address outside any repository, so nothing a desk
// wrote into its clone's configuration (a helper, an ssh command) runs or answers. The
// user's own configuration stays in force, for access; only the protocols that reach a
// server are allowed, so a rewrite to a local path or a remote helper fails. Nothing can
// prompt. A password in the address is not passed on, and Git's own words are never
// repeated: they can hold an address.
func listServer(ctx context.Context, address string) ([]byte, error) {
	cmd := userGitCmd(ctx, "-c", "credential.interactive=false", "-c", "core.askPass=", "ls-remote", "--quiet", "--", withoutPassword(address))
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

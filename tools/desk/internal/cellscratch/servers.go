package cellscratch

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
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
	tell    func(address string) error // called before the first contact, which an error prevents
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
// contacted, so a person can still stop; if it fails, that address is not contacted.
func (s *Store) AskServers(tell func(address string) error) {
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
		shown, to := shownAddress(address), shownAddress(at)
		line := `"` + shown + `"`
		if to != shown {
			line += `, which your Git configuration sends to "` + to + `"`
		}
		if a.tell(line) != nil {
			err = errors.New("its address could not be shown on standard error, so it was not contacted; run this with standard error visible")
		} else {
			out, err = a.list(ctx, address)
		}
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

// malformed reports an "@" after the first slash behind the host. It belongs to a password
// with a slash in it, which Git and everything here take for a part of the path.
func malformed(address string) bool {
	if _, rest, ok := strings.Cut(address, "://"); ok {
		address = rest
	}
	_, path, _ := strings.Cut(address, "/")
	return strings.Contains(path, "@")
}

// shownAddress is address without any userinfo, query or fragment, for a report or a
// terminal: what is not printable is escaped, and of a malformed one only the scheme is left.
func shownAddress(address string) string {
	return escaped(bareAddress(address))
}

// escaped is text with everything that is not printable escaped: control characters, those
// from U+0080 to U+009F included, and marks that turn the direction of the text.
func escaped(text string) string {
	quoted := strconv.Quote(text)
	return quoted[1 : len(quoted)-1]
}

func bareAddress(address string) string {
	if malformed(address) {
		if scheme, _, ok := strings.Cut(address, "://"); ok {
			return scheme + ": malformed address"
		}
		return "malformed address"
	}
	if u, err := url.Parse(address); err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host + u.EscapedPath()
	}
	if _, rest, ok := strings.Cut(address, "@"); ok { // user@host:path
		return rest
	}
	return address
}

// ledTo is where Git goes for address under the user's own configuration. An answer from
// this machine says nothing about the server that was named, so one that leads here, or to
// no server, is an error.
func ledTo(ctx context.Context, address string) (string, error) {
	if malformed(address) {
		return "", errors.New("its address is malformed: an @ stands behind the first slash")
	}
	out, err := quietly(userGitCmd(ctx, "ls-remote", "--get-url", "--", withoutPassword(address)))
	at := strings.TrimSuffix(string(out), "\n")
	if errors.Is(err, errWarned) {
		return "", fmt.Errorf("where your Git configuration sends its address could not be told: %w", err)
	}
	if err != nil {
		return "", errors.New("where your Git configuration sends its address could not be told")
	}
	if !onServer(at) {
		return "", errors.New("your Git configuration sends its address to this machine, or to no server")
	}
	if malformed(at) {
		return "", errors.New("your Git configuration sends its address to a malformed one")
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
// repeated: they can hold an address. They are not dropped either: an answer that comes with
// any, a greeting of the server included, is an error.
func listServer(ctx context.Context, address string) ([]byte, error) {
	cmd := userGitCmd(ctx, "-c", "credential.interactive=false", "-c", "core.askPass=", "ls-remote", "--quiet", "--", withoutPassword(address))
	cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL=https:http:ssh:git", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=",
		"SSH_ASKPASS_REQUIRE=never", "GCM_INTERACTIVE=never", "GIT_SSH_COMMAND="+userSSH(ctx)+" -o BatchMode=yes -o ConnectTimeout=10", "GIT_OPTIONAL_LOCKS=0")
	out, err := quietly(cmd)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return out, nil
	case errors.Is(err, errWarned):
		return nil, fmt.Errorf("git ls-remote: %w", err)
	case errors.As(err, &exit):
		return nil, fmt.Errorf("git ls-remote failed (exit %d): unreachable, or no access without a prompt", exit.ExitCode())
	}
	return nil, errors.New("git ls-remote could not be run")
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

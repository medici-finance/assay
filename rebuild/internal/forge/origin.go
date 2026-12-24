package forge

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/git"
)

var (
	errNoCustodyHost = errors.New("cannot parse custody instance hostname")
	slugSegment      = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// RemoteSlug is the owner/name that a remote URL ends in.
func RemoteSlug(raw string) (string, error) {
	s, shown := strings.TrimSpace(raw), RedactUserinfo(raw)
	if s == "" {
		return "", errors.New("empty remote URL")
	}
	path := s
	if _, rest, ok := strings.Cut(s, "://"); ok {
		_, path, _ = strings.Cut(rest, "/")
	} else if _, rest, ok := strings.Cut(s, ":"); ok {
		path = rest
	}
	segs := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == ':' })
	if len(segs) < 2 {
		return "", fmt.Errorf("cannot parse owner/repo from remote %q: expected a trailing <owner>/<repo> "+
			"(git@host:owner/repo, ssh://host/owner/repo, https://host/owner/repo, or host:owner/repo)", shown)
	}
	owner, repo := segs[len(segs)-2], strings.TrimSuffix(segs[len(segs)-1], ".git")
	if !slugSegment.MatchString(owner) || !slugSegment.MatchString(repo) {
		pair := fmt.Sprintf("%q/%q", owner, repo)
		if shown != raw {
			pair = "(not shown: the remote carries userinfo)"
		}
		return "", fmt.Errorf("cannot parse owner/repo from remote %q: the trailing pair %s is not a clean "+
			"<owner>/<repo> (a host, userinfo, or rewrite prefix leaked into it)", shown, pair)
	}
	return owner + "/" + repo, nil
}

// SlugURL is a remote's URL to read a repository's name from: only a worktree URL of the same repository may differ.
func SlugURL(r *git.Repo, name string, claim bool) (string, error) {
	local, pinned, err := r.PinnedRemoteURLs(name, claim)
	if err != nil {
		return "", err
	}
	refuse := func(why string) (string, error) {
		return "", fmt.Errorf("remote %s: %w: worktree-scope remote.%s.url %s", name, git.ErrScopeUnmerged, name, why)
	}
	if pinned == "" {
		return local[0], nil
	}
	if len(local) != 1 {
		return refuse("pins a multi-valued repository-local list")
	}
	want, err1 := RemoteSlug(local[0])
	got, err2 := RemoteSlug(pinned)
	if err1 != nil || err2 != nil || got != want || !samePlace(local[0], pinned) {
		return refuse("does not name the repository-local origin's repository")
	}
	return local[0], nil
}

// OriginSlug names the repository of the checkout at dir.
func OriginSlug(dir string) (string, error) {
	r, err := git.Open(dir)
	if err != nil {
		return "", err
	}
	raw, err := SlugURL(r, "origin", false)
	if err != nil {
		return "", err
	}
	return RemoteSlug(raw)
}

func samePlace(local, pinned string) bool {
	ls, lh, lp, ok1 := placeOf(local)
	ps, ph, pp, ok2 := placeOf(pinned)
	if !ok1 || !ok2 || lp != pp || pp == "" || ps != ls && (ps == "http" || ps == "git") {
		return false
	}
	// An ssh host may be an alias from ssh_config, unless it is a known forge's own name.
	return lh == ph || SSHTransport(local) && lh != "" && ph != "" && !KnownHost(lh)
}

func placeOf(raw string) (scheme, host, path string, ok bool) {
	s := strings.Trim(raw, " \t\r\n")
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || !plainRemote(s) {
			return "", "", "", false
		}
		scheme, host, path = u.Scheme, u.Hostname(), u.Path
	} else if authority, rest, scp := strings.Cut(s, ":"); scp && !strings.Contains(authority, "/") {
		m := scpAuthority.FindStringSubmatch(authority)
		if m == nil || !plainSSHPath(rest) {
			return "", "", "", false
		}
		host, path = m[1], rest
	} else {
		path = s
	}
	host, err := NormalizeHost(host)
	return strings.ToLower(scheme), host, strings.TrimSuffix(strings.Trim(path, "/"), ".git"), err == nil
}

// SSHTransport reports whether git would reach a URL over ssh.
func SSHTransport(u string) bool {
	s := strings.TrimSpace(u)
	if scheme, _, ok := strings.Cut(s, "://"); ok {
		switch strings.ToLower(scheme) {
		case "ssh", "git+ssh", "ssh+git":
			return true
		}
		return false
	}
	host, _, ok := strings.Cut(s, ":")
	drive := len(host) == 1 && strings.ContainsAny(strings.ToLower(host), "abcdefghijklmnopqrstuvwxyz")
	return ok && host != "" && !strings.Contains(host, "/") && !drive
}

// RedactUserinfo hides whatever stands before an at sign, or a sign that looks like one, in a remote URL or in text around it.
func RedactUserinfo(raw string) string { return redactUserinfo(raw, nil) }

// RedactURL also keeps the ssh account "git" readable.
func RedactURL(raw string) string {
	return redactUserinfo(raw, func(user string) bool { return user == "git" })
}

func RedactArgs(args []string) string {
	shown := make([]string, len(args))
	for i, a := range args {
		shown[i] = RedactUserinfo(a)
	}
	return strings.Join(shown, " ")
}

const openers = "'\"`(<["

var (
	atSign = regexp.MustCompile("[@\uff20\ufe6b]")
	scheme = regexp.MustCompile(`[A-Za-z0-9+.-]*$`)
)

func redactUserinfo(raw string, keep func(string) bool) string {
	hidden := make([]bool, len(raw))
	for _, at := range atSign.FindAllStringIndex(raw, -1) {
		start := userinfoStart(raw[:at[0]])
		if keep != nil && keep(raw[start:at[0]]) {
			continue
		}
		for i := start; i < at[0]; i++ {
			hidden[i] = true
		}
	}
	var b strings.Builder
	for i := range len(raw) {
		if !hidden[i] {
			b.WriteByte(raw[i])
		} else if i == 0 || !hidden[i-1] {
			b.WriteString("<redacted>")
		}
	}
	return b.String()
}

func userinfoStart(head string) int {
	start := strings.LastIndexAny(head, " \t\n\v\f\r") + 1
	start = len(head) - len(strings.TrimLeft(head[start:], openers))
	word := head[start:]
	k := strings.Index(word, "://")
	if k < 0 {
		return start
	}
	j := scheme.FindStringIndex(word[:k])[0]
	if j == k || j > 0 && !strings.Contains(openers+"=", word[j-1:j]) {
		return start
	}
	return start + k + 3
}

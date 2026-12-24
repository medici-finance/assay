package preflight

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// push is a push from dir to a URL, and that URL as messages show it.
type push struct{ dir, url, shown string }

// otherCredential says what else git could present for the URL, or "" when nothing.
func (p *push) otherCredential(tokenPath string) (why string, err error) {
	lower := strings.ToLower(p.url)
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
		return "the push URL " + p.shown + " is not an http(s) URL, so git never consults a credential " +
			"helper for it and a push cannot authenticate as the minted App token", nil
	}
	u, err := url.Parse(p.url)
	if err != nil {
		return "", fmt.Errorf("the push URL %s cannot be parsed, so the credential git presents for it cannot be judged", p.shown)
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("the push URL %s has an empty host, so which credential git presents for it cannot be judged", p.shown)
	}
	if ok, reason, err := p.normalizes(p.url); err != nil || !ok {
		if err != nil {
			reason = kit.OneLine(err.Error())
		}
		return "", fmt.Errorf("git cannot normalize the push URL %s (%s), so which credential entries apply "+
			"to it cannot be judged", p.shown, reason)
	}
	if _, has := u.User.Password(); u.User != nil && has {
		return "the push URL " + p.shown + " embeds a credential, which git presents ahead of every credential helper", nil
	}
	headers, err := p.config("http", "extraheader")
	if err != nil {
		return "", err
	}
	for _, h := range headers {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(h)), "authorization") {
			return "an http.extraHeader Authorization header applies to " + p.shown + "; git sends it ahead " +
				"of any credential helper", nil
		}
	}
	entry, err := netrcAnswers(u.Hostname())
	if err != nil {
		return "", err
	}
	if entry != "" {
		return entry + " for " + p.shown + "; a libcurl netrc reader git might link can answer the " +
			"server's authentication challenge from it before any credential helper runs, and this scan does " +
			"not track where a word sits or how an old reader splits a long line, so it cannot rule that out " +
			"(if the word is only in a comment, a macro or a value, edit it out of the netrc file; shorten an " +
			"over-long line)", nil
	}
	chain, err := p.config("credential", "helper")
	if err != nil {
		return "", err
	}
	if len(chain) == 0 {
		return "no credential helper applies to " + p.shown, nil
	}
	for i, h := range chain {
		if !readsToken(h, tokenPath) {
			return fmt.Sprintf("git consults %d credential helper(s) for %s in order, and helper %d of them "+
				"is not the App token helper for %s: git runs %s", len(chain), p.shown, i+1, tokenPath, invocation(h)), nil
		}
	}
	return "", nil
}

// TokenHelper is the git credential helper that presents the token in a file.
func TokenHelper(username, tokenPath string) string {
	return "!f(){ echo username=" + username + "; echo \"password=$(cat '" + tokenPath + "')\"; }; f"
}

var tokenHelper = regexp.MustCompile(`^!f\(\)\{ echo username=([^ \t;'"$` + "`" + `\\\n]*); echo "password=\$\(cat '([^'\n]*)'\)"; \}; f$`)

// ParseTokenHelper splits what TokenHelper builds.
func ParseTokenHelper(h string) (username, tokenPath string, ok bool) {
	m := tokenHelper.FindStringSubmatch(h)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

var plainName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func readsToken(helper, tokenPath string) bool {
	name, path, ok := ParseTokenHelper(helper)
	want := strings.TrimSpace(tokenPath)
	if !ok || !plainName.MatchString(name) || !filepath.IsAbs(path) {
		return false
	}
	if filepath.Clean(path) == filepath.Clean(want) {
		return true
	}
	a, errA := filepath.EvalSymlinks(path)
	b, errB := filepath.EvalSymlinks(want)
	return errA == nil && errB == nil && a == b
}

func invocation(h string) string {
	if shell, ok := strings.CutPrefix(h, "!"); ok {
		return "the shell command `" + kit.OneLine(shell) + "`"
	}
	switch {
	case strings.TrimLeft(h, " \t\n\r") != h:
		return "`git credential-" + kit.OneLine(h) + "` (the configured value starts with whitespace, which git " +
			"keeps, so it runs `git credential-` with that value rather than the command after the blank)"
	case filepath.IsAbs(h):
		return "`" + kit.OneLine(h) + "`"
	}
	return "`git credential-" + kit.OneLine(h) + "`"
}

// config reads the values of <section>[.<url>].<variable> that apply to the URL; an empty value resets the list.
func (p *push) config(section, variable string) (vals []string, err error) {
	pattern := `^` + section + `\.(.*\.)?` + variable + `$`
	out, err := gitOut(p.dir, "config", "-z", "--get-regexp", pattern)
	if exitOf(err) == 1 {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("git config --get-regexp %s could not be read: %s", pattern, gitSaid(err))
	}
	for rec := range strings.SplitSeq(strings.TrimRight(out, "\x00"), "\x00") {
		key, val, ok := strings.Cut(rec, "\n")
		if !ok {
			return nil, fmt.Errorf("%s is set with no value, so what git does with it cannot be judged", key)
		}
		if key != section+"."+variable {
			sub := strings.TrimSuffix(strings.TrimPrefix(key, section+"."), "."+variable)
			applies, err := p.applies(section, sub)
			if err != nil {
				return nil, err
			}
			if !applies {
				continue
			}
		}
		if vals = append(vals, val); val == "" {
			vals = nil
		}
	}
	return vals, nil
}

// applies asks git itself whether a config subsection matches the URL.
func (p *push) applies(section, sub string) (bool, error) {
	if !strings.Contains(sub, "://") {
		return p.partial(section, sub)
	}
	scheme, rest, _ := strings.Cut(sub, "://")
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	normal, _, err := p.normalizes(scheme + "://" + strings.ReplaceAll(rest[:end], "*", "x") + rest[end:])
	if err != nil {
		return false, fmt.Errorf("git could not judge whether %s.%s is a URL it can match: %v", section, sub, err)
	}
	if !normal {
		if section == "credential" {
			return p.partial(section, sub)
		}
		return false, nil
	}
	esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(sub)
	name, err := scratch("deskkit-urlmatch-*.cfg", "["+section+" \""+esc+"\"]\n\tprobe = match\n")
	if err != nil {
		return false, fmt.Errorf("cannot %s a scratch config to match %s.%s: %v", err.(*scratchError).did, section, sub, err)
	}
	defer os.Remove(name)
	out, err := gitOut(p.dir, "config", "--file", name, "--get-urlmatch", section+".probe", p.url)
	if exitOf(err) == 1 {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("git could not match %s.%s against the push URL: %s", section, sub, gitSaid(err))
	}
	return strings.TrimSpace(out) == "match", nil
}

type scratchError struct {
	did string
	error
}

func scratch(pattern, content string) (name string, err error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", &scratchError{"create", err}
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", &scratchError{"write", err}
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", &scratchError{"close", err}
	}
	return f.Name(), nil
}

// normalizes reports whether git takes a text for a URL, and git's reason when it does not.
func (p *push) normalizes(rawURL string) (ok bool, reason string, err error) {
	name, err := scratch("deskkit-urlnorm-*.cfg", "")
	if err != nil {
		return false, "", fmt.Errorf("cannot %s a scratch config: %v", err.(*scratchError).did, err)
	}
	defer os.Remove(name)
	_, err = gitOut(p.dir, "config", "--file", name, "--get-urlmatch", "credential.probe", rawURL)
	switch code := exitOf(err); {
	case err == nil || code == 1:
		return true, "", nil
	case code == 128:
		return false, gitSaid(err), nil
	}
	return false, "", fmt.Errorf("git config --get-urlmatch could not run: %s", gitSaid(err))
}

// partial matches as git's credential code matches a pattern that is no whole URL: by scheme and host.
func (p *push) partial(section, pattern string) (bool, error) {
	u, _ := url.Parse(p.url)
	scheme, rest, found := strings.Cut(pattern, "://")
	if !found {
		scheme, rest = "", pattern
	}
	host := rest
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if _, after, found := strings.Cut(host, "@"); found {
		host = after
	}
	if strings.ContainsAny(scheme+unescape(host)+unescape(pattern), "\n\x00") {
		return false, fmt.Errorf("%s.%s cannot be parsed as a partial URL (git skips it with a warning), so "+
			"whether it applies cannot be judged", section, kit.OneLine(pattern))
	}
	return (scheme == "" || strings.EqualFold(scheme, u.Scheme)) && (host == "" || strings.EqualFold(unescape(host), u.Host)), nil
}

var escaped = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

func unescape(s string) string {
	return escaped.ReplaceAllStringFunc(s, func(e string) string {
		v, _ := strconv.ParseUint(e[1:], 16, 8)
		return string([]byte{byte(v)})
	})
}

func exitOf(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return 0
}

func gitSaid(err error) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		return kit.OneLine(string(ee.Stderr))
	}
	return kit.OneLine(err.Error())
}

// netrcFiles are the files libcurl may read: $NETRC, and the one in the home directory, which Windows spells in more ways.
func netrcFiles(goos string) (files []string) {
	homes, names := []string{os.Getenv("HOME")}, []string{".netrc"}
	if goos == "windows" {
		homes, names = append(homes, os.Getenv("USERPROFILE")), append(names, "_netrc")
	}
	homes = slices.DeleteFunc(homes, func(h string) bool { return strings.TrimSpace(h) == "" })
	if len(homes) == 0 {
		u, err := user.Current()
		if err != nil || strings.TrimSpace(u.HomeDir) == "" {
			return nil
		}
		homes, names = []string{u.HomeDir}, names[:1]
	}
	if v := strings.TrimSpace(os.Getenv("NETRC")); v != "" {
		files = append(files, v)
	}
	for _, home := range homes {
		for _, name := range names {
			files = append(files, filepath.Join(home, name))
		}
	}
	return files
}

// netrcAnswers looks through the netrc files for a word that could make one answer for the host.
func netrcAnswers(host string) (string, error) {
	files := netrcFiles(runtime.GOOS)
	if files == nil {
		return "", fmt.Errorf("no home directory is known, so whether a netrc file answers for %s cannot be judged", host)
	}
	for _, f := range files {
		body, err := os.ReadFile(f)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return "", fmt.Errorf("the netrc file %s exists but cannot be read (%v), so whether it answers for %s "+
				"cannot be judged", f, kit.OneLine(err.Error()), host)
		}
		if entry := netrcWord(string(body), host); entry != "" {
			return entry + " in " + f, nil
		}
		if strings.Contains(string(body), "\x00") {
			return "", fmt.Errorf("the netrc file %s holds a NUL byte, which makes curl splice lines together in ways a byte scan "+
				"cannot read, so whether it answers for %s cannot be judged", f, host)
		}
	}
	return "", nil
}

// Between them the libcurl versions read a netrc file in all these ways.
func netrcWord(body, host string) string {
	const oldPiece = 4095
	delimited := func(b string, p int) bool { return p == 0 || !wordByte(b[p-1]) }
	for _, way := range []struct {
		body, how string
		starts    func(string, int) bool
	}{
		{body, "", delimited},
		{strings.ReplaceAll(body, `\`, ""), " once backslash escapes in quoted tokens are decoded", delimited},
		{body, " right after the byte a pre-8.21 libcurl drops after a closing quote",
			func(b string, p int) bool { return p >= 2 && b[p-2] == '"' }},
	} {
		if occurs(way.body, host, way.starts) {
			return fmt.Sprintf("the push host %q as a netrc word (case-insensitively%s)", host, way.how)
		}
		if occurs(way.body, "default", way.starts) {
			return fmt.Sprintf("the keyword `default` as a netrc word (case-insensitively%s)", way.how)
		}
	}
	line := 0
	for text := range strings.Lines(body) {
		if line++; len(text) > oldPiece {
			return fmt.Sprintf("netrc line %d of %d bytes, longer than the %d bytes libcurl 7.61.0 through "+
				"7.85.0 read at once (they read it in pieces, and a piece boundary can start or end a token "+
				"inside a word)", line, len(text), oldPiece)
		}
	}
	return ""
}

func occurs(body, word string, starts func(string, int) bool) bool {
	fold := func(c byte) byte {
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		return c
	}
next:
	for p := 0; p+len(word) <= len(body); p++ {
		for i := range len(word) {
			if fold(body[p+i]) != fold(word[i]) {
				continue next
			}
		}
		if end := p + len(word); (end == len(body) || !wordByte(body[end])) && starts(body, p) {
			return true
		}
	}
	return false
}

func wordByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '.' || c == '-' || c == '_'
}

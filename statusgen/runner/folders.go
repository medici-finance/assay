package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"os/user"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
)

// folders are the directories of this machine that one check asked for by name.
type folders struct {
	named []string // name=kind:place, for the record; see shown
	env   []string
	at    []string // where they are, links resolved
	hide  []string // what may not be printed: the operator's root, as typed and as it is
}

const (
	mostFolders = 8 // in one map
	leastHidden = 8 // bytes; a shorter root cannot be masked without masking other text
)

var aliasRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,15}$`)

// folders reads what the operator's call says of the folders that c names. Each has to lie in the one
// root that the call names as well. The reasons go into the record, so they repeat no path.
func (s *session) folders(ctx context.Context, c fact.Check) (out folders, why string) {
	place, _ := fact.ParseEnv(c.Env)
	var root string
	var homes, secret []string
	for _, entry := range place.Inputs {
		name, kind, ok := needs.Folder(entry)
		if !ok {
			continue
		}
		if root == "" {
			if root, homes, why = s.inputRoot(ctx, &out); why != "" {
				return out, name + ", and " + why
			}
			secret = s.unsaid(homes)
		}
		var given []string
		for _, kv := range s.Host {
			if k, v, _ := strings.Cut(kv, "="); k == name {
				given = append(given, v)
			}
		}
		if len(given) != 1 {
			return out, name + ", which is not set once here: give it in the environment of the call"
		}
		value, record := given[0], ""
		if kind == "dir" {
			value, why = folderIn(root, value, homes)
			out.at = append(out.at, value)
			record = shown(root, value, secret)
		} else {
			value, record, why = foldersIn(root, value, homes, secret, &out)
		}
		if why != "" {
			return out, name + ", and " + why
		}
		out.named, out.env = append(out.named, name+"="+kind+":"+record), append(out.env, name+"="+value)
	}
	return out, ""
}

// unsaid are the names that may not stand in a record: of whoever runs this, and of the repositories
// that it may not name.
func (s *session) unsaid(homes []string) (out []string) {
	out = slices.Concat(hostValues(s.Host, "USER"), hostValues(s.Host, "LOGNAME"))
	for _, h := range homes {
		out = append(out, filepath.Base(h))
	}
	for name, n := range s.Beside {
		if n.Seal {
			out = append(out, path.Base(name))
		}
	}
	return slices.DeleteFunc(out, func(n string) bool { return strings.Trim(n, "./") == "" })
}

// shown is where a folder is, for the record: below the root for inputs, and nothing of what is above
// it. at has its links resolved and lies in root.
func shown(root, at string, secret []string) string {
	parts := strings.Split(filepath.ToSlash(strings.TrimPrefix(at, root)), "/")
	for i, p := range parts {
		parts[i] = plain(p, secret)
	}
	return "<input-root>" + strings.Join(parts, "/")
}

func plain(word string, secret []string) string {
	if slices.ContainsFunc(secret, func(n string) bool { return strings.Contains(strings.ToLower(word), strings.ToLower(n)) }) {
		return "<hidden>"
	}
	return word
}

// inputRoot is the directory that the call opens to checks, and the homes that may not be in there.
// When the home of whoever runs this is not known, no folder is given.
func (s *session) inputRoot(ctx context.Context, out *folders) (root string, homes []string, why string) {
	if s.Inputs == "" {
		return "", nil, "the call names no folder that inputs may come from: name it with --input-root"
	}
	typed, err := filepath.Abs(s.Inputs)
	if err == nil {
		root, err = filepath.EvalSymlinks(typed)
	}
	if st, err2 := os.Stat(root); err != nil || err2 != nil || !st.IsDir() {
		return "", nil, "the root for inputs is no directory"
	}
	for _, p := range []string{typed, root} {
		if len(p) < leastHidden || p != strings.Trim(string(plainJSON(p)), `"`) {
			return "", nil, "the root for inputs has a name that cannot be masked in what a check prints; take a longer one, without quotes, backslashes and control characters"
		}
	}
	look := s.UserHome
	if look == nil {
		look = userHome
	}
	home, err := look(ctx)
	if err != nil {
		return "", nil, "it is not known where your home is, so no root is safe: " + err.Error()
	}
	for _, h := range append(hostValues(s.Host, "HOME"), home) {
		if h == "" {
			continue
		}
		forms := []string{filepath.Clean(h)}
		if real, err := filepath.EvalSymlinks(h); err == nil {
			forms = append(forms, real)
		}
		for _, f := range forms {
			if homes = append(homes, f); runtime.GOOS == "darwin" { // the same directories have a second name there
				homes = append(homes, filepath.Join("/System/Volumes/Data", f))
			}
		}
	}
	// The longer one first, as one may be part of the other.
	out.hide = slices.Compact(slices.SortedFunc(slices.Values([]string{typed, root}), func(a, b string) int { return len(b) - len(a) }))
	return root, homes, ""
}

func hostValues(host []string, name string) (out []string) {
	for _, kv := range host {
		if k, v, _ := strings.Cut(kv, "="); k == name {
			out = append(out, v)
		}
	}
	return out
}

// holdsHome: dir is one of the homes or above it, by its name or under another. What cannot be read
// may be one.
func holdsHome(dir string, homes []string) bool {
	it, err := os.Stat(dir)
	if err != nil {
		return true
	}
	for _, up := range homes {
		for {
			if at, err := os.Stat(up); up == dir || err == nil && os.SameFile(it, at) {
				return true
			}
			if filepath.Dir(up) == up {
				break
			}
			up = filepath.Dir(up)
		}
	}
	return false
}

// folderIn resolves one folder and says why it may not be given.
func folderIn(root, value string, homes []string) (at, why string) {
	if !filepath.IsAbs(value) || strings.ContainsAny(value, "\x00\r\n") || slices.Contains(strings.Split(filepath.ToSlash(value), "/"), "..") {
		return "", "its value is no plain path from the top: give one without .."
	}
	at, err := filepath.EvalSymlinks(value)
	if err != nil {
		return "", "there is no such folder"
	}
	if st, err := os.Stat(at); err != nil || !st.IsDir() || strings.ContainsAny(at, "\x00\r\n") {
		return "", "it is no directory"
	}
	if at != root && !strings.HasPrefix(at, root+string(filepath.Separator)) {
		return "", "it is not inside the root for inputs: move it there, or name another root with --input-root"
	}
	// A link inside would let the check read elsewhere, and what it changed there would go unseen.
	if err := filepath.WalkDir(at, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink == 0 {
			return err
		}
		to, err := filepath.EvalSymlinks(p)
		if err == nil && to != at && !strings.HasPrefix(to, at+string(filepath.Separator)) {
			return fs.ErrInvalid
		}
		return err
	}); err != nil {
		return "", "it holds a link that leads out of it or nowhere, or cannot be read: give a folder without such links"
	}
	for p := at; ; p = filepath.Dir(p) {
		if holdsHome(p, homes) {
			return "", "it or the root for inputs is a home directory, or holds one"
		}
		if p == root {
			return at, ""
		}
	}
}

// foldersIn reads a map: one JSON object of short names to folders. The check gets it with the links
// resolved.
func foldersIn(root, value string, homes, secret []string, out *folders) (given, record, why string) {
	const shape = "it is not one JSON object of up to 8 short lower-case names, each with a folder"
	dec, got := json.NewDecoder(strings.NewReader(value)), map[string]string{}
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return "", "", shape
	}
	for dec.More() {
		k, err := dec.Token()
		key, _ := k.(string)
		v, err2 := dec.Token()
		folder, ok := v.(string)
		if _, twice := got[key]; err != nil || err2 != nil || !ok || twice || !aliasRe.MatchString(key) || len(got) == mostFolders {
			return "", "", shape
		}
		at, why := folderIn(root, folder, homes)
		if why != "" {
			return "", "", why
		}
		got[key], out.at = at, append(out.at, at)
	}
	if _, err := dec.Token(); err != nil {
		return "", "", shape
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return "", "", shape
	}
	var places []string
	for _, key := range slices.Sorted(maps.Keys(got)) {
		places = append(places, plain(key, secret)+":"+shown(root, got[key], secret))
	}
	return string(plainJSON(got)), "{" + strings.Join(places, ",") + "}", ""
}

// plainJSON leaves <, > and & as they are.
func plainJSON(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // of a string, or a map of them
	return bytes.TrimSpace(b.Bytes())
}

// userHome asks the machine's own list of users, by number. Go's lookup is not enough on Linux: where
// it does not find the user it falls back to HOME, which anybody can set.
func userHome(ctx context.Context) (string, error) {
	uid := strconv.Itoa(os.Getuid())
	if runtime.GOOS == "darwin" {
		u, err := user.LookupId(uid)
		if err != nil {
			return "", err
		}
		return u.HomeDir, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for _, tool := range []string{"/usr/bin/getent", "/bin/getent"} {
		if !exists(tool) {
			continue
		}
		cmd := exec.CommandContext(ctx, tool, "passwd", uid)
		cmd.Env = []string{"LC_ALL=C"}
		line, err := cmd.Output()
		if err != nil {
			return "", errors.New("the list of users could not be asked")
		}
		f := strings.Split(strings.TrimSuffix(string(line), "\n"), ":")
		if len(f) != 7 || f[2] != uid || !filepath.IsAbs(f[5]) || strings.Count(string(line), "\n") > 1 {
			return "", errors.New("the list of users has no home for this one")
		}
		return f[5], nil
	}
	return "", errors.New("this system has no list of users that can be asked")
}

// changed says that a folder given to a check is not what it was. These belong to somebody, so unlike
// the runner's own ones nothing is ever removed there.
func (t *traces) changed() (bool, error) {
	now := traces{kept: t.kept}
	err := now.look()
	return !maps.Equal(t.seen, now.seen), err
}

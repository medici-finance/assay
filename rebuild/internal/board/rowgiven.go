package board

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What a row's Env cell lets through to it in an admitted run: test variables of a service, and directories a person
// put under one input root. The values never reach the witness; its text shows a placeholder where one stood.

const (
	inputRootMark = "<input-root>"
	leastHidden   = 4
	mapLimit      = 8
	passwdWait    = 5 * time.Second
	passwdLimit   = 64 << 10
)

var (
	testVarRe    = regexp.MustCompile(`^ASSAY_TEST_[A-Z0-9_]*$`)
	inputAliasRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,15}$`)
)

// hiddenText is a value and what stands in for it.
type hiddenText struct{ label, value, mark string }

func hideAs(label, value string) hiddenText {
	return hiddenText{label, value, "[redacted " + label + "]"}
}

type rowGiven struct {
	env, origins []string
	hidden       []hiddenText
}

// redactor replaces the longest values first, so that one inside another does not leave a piece behind.
func (g *rowGiven) redactor() *strings.Replacer {
	if len(g.hidden) == 0 {
		return nil
	}
	slices.SortStableFunc(g.hidden, func(a, b hiddenText) int { return len(b.value) - len(a.value) })
	var pairs []string
	for _, h := range g.hidden {
		pairs = append(pairs, h.value, h.mark)
	}
	return strings.NewReplacer(pairs...)
}

func (g *rowGiven) note() string {
	if len(g.origins) == 0 {
		return ""
	}
	return "origin: " + strings.Join(g.origins, ", ")
}

func settingsOf(env []string, name string) (found []string) {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, name+"="); ok {
			found = append(found, v)
		}
	}
	return found
}

func declaresPaths(r VerifyRow) bool {
	e := readRowEnv(r.EnvCell)
	return e.declares && e.known && e.kind == "host" && e.env != "host:" && len(e.names) > 0
}

// given collects what the row declares, from the run's own server first and else from the environment, or says why not.
func (a *admittedRun) given(r VerifyRow, server []string, secrets []hiddenText) (g rowGiven, why string) {
	e := readRowEnv(r.EnvCell)
	if !e.declares || !e.known {
		e.names = nil
	}
	if e.kind == "service" {
		why = g.addServices(e.names, a.inherited, server)
	}
	if g.hidden = append(g.hidden, secrets...); why == "" {
		why = g.unfitToHide()
	}
	if why != "" {
		return g, "could-not-check: " + why
	}
	unset := func(kind string, names []string) string {
		return "the row's " + kind + " tag declares " + strings.Join(names, ", ") + ", but this run has no value for it"
	}
	if len(g.env) < len(g.origins) {
		return g, unset("service", g.origins[len(g.env):])
	}
	if declaresPaths(r) {
		if missing, why := g.addPaths(e.names, a.inherited, a.inputRoot); why != "" {
			return g, why
		} else if len(missing) > 0 {
			return g, unset("host", missing)
		}
	}
	return g, ""
}

// addServices leaves the names without a value at the end of origins, past those with one.
func (g *rowGiven) addServices(names, inherited, server []string) (why string) {
	var seen, unset []string
	for _, name := range names {
		if !testVarRe.MatchString(name) || strings.HasPrefix(name, "ASSAY_TEST_DOCKER_") {
			continue
		}
		if in(name, seen...) {
			return "the row's service tag declares " + name + " twice, so its origin record cannot be built"
		}
		seen = append(seen, name)
		origin, found := "generated", settingsOf(server, name)
		if len(found) == 0 {
			origin, found = "inherited", settingsOf(inherited, name)
		}
		switch {
		case len(found) > 1:
			return "the " + origin + " environment carries " + name + " more than once, so the origin record cannot say which value the row received"
		case len(found) == 0 || found[0] == "":
			unset = append(unset, name)
		default:
			g.env = append(g.env, name+"="+found[0])
			g.origins = append(g.origins, name+"="+origin)
			g.hidden = append(g.hidden, hideAs(name, found[0]))
		}
	}
	g.origins = append(g.origins, unset...)
	return ""
}

func (g *rowGiven) unfitToHide() string {
	g.redactor()
	for _, h := range g.hidden {
		if len(h.value) < leastHidden {
			return fmt.Sprintf("the value of %s is shorter than %d bytes, so the row's redaction set cannot be built", h.label, leastHidden)
		}
		if strings.Contains(h.mark, h.value) {
			return "the value of " + h.label + " appears in its own redaction placeholder, so the row's redaction set cannot be built"
		}
	}
	return ""
}

func (g *rowGiven) addPaths(entries, inherited []string, root *inputRoot) (unset []string, why string) {
	refuse := func(name, why string) ([]string, string) {
		return nil, "the row's host tag declares " + name + ", which this run refuses: " + why
	}
	type input struct{ name, kind, value string }
	var inputs []input
	for _, entry := range entries {
		name, kind, _ := strings.Cut(entry, "=")
		name, kind = strings.TrimSpace(name), strings.TrimSpace(kind)
		found := settingsOf(inherited, name)
		switch bad := badInputName(name); {
		case bad != "":
			return refuse(name, bad)
		case !in(kind, "dir", "map"):
			return refuse(name, "it is declared without the kind `dir` or `map`")
		case slices.ContainsFunc(inputs, func(i input) bool { return i.name == name }):
			return refuse(name, "it is declared twice")
		case len(found) > 1:
			return refuse(name, "the inherited environment carries it more than once")
		case len(found) == 0:
			unset = append(unset, name)
			found = []string{""}
		}
		inputs = append(inputs, input{name, kind, found[0]})
	}
	switch {
	case len(unset) > 0 || len(inputs) == 0:
		return unset, ""
	case root == nil:
		return refuse(inputs[0].name, "the run names no --input-root")
	case root.refusal != "":
		_, why = refuse(inputs[0].name, root.refusal)
		if root.unchecked {
			why = "could-not-check: " + why
		}
		return nil, why
	}
	for _, i := range inputs {
		read := root.dir
		if i.kind == "map" {
			read = root.dirMap
		}
		value, origin, why := read(i.value)
		if why != "" {
			return refuse(i.name, why)
		}
		g.env = append(g.env, i.name+"="+value)
		g.origins = append(g.origins, i.name+"="+i.kind+":"+origin)
	}
	for _, form := range slices.Compact([]string{root.given, root.real}) {
		if len(form) < leastHidden {
			return nil, fmt.Sprintf("could-not-check: the input root is shorter than %d bytes, so the row's redaction set cannot be built", leastHidden)
		}
		g.hidden = append(g.hidden, hiddenText{value: form, mark: inputRootMark})
	}
	return nil, ""
}

// inputRoot is the directory every path input must lie in. It may not hold anyone's home.
type inputRoot struct {
	given, real string
	homes       []string
	refusal     string
	unchecked   bool // the refusal is that the check could not be made
}

func openInputRoot(flag string) *inputRoot {
	refuse := func(why string) *inputRoot { return &inputRoot{refusal: why} }
	given, err := filepath.Abs(flag)
	if err != nil {
		return refuse("the input root cannot be made absolute")
	}
	real, err := filepath.EvalSymlinks(given)
	if err != nil {
		return refuse("the input root does not exist")
	}
	if !isDir(real) {
		return refuse("the input root is not a directory")
	}
	forms := []string{given, real}
	if slices.ContainsFunc(forms, func(f string) bool { return filepath.Dir(f) == f }) {
		return refuse("the input root is the filesystem root")
	}
	if slices.ContainsFunc(forms, func(f string) bool { return plainJSON(f) != `"`+f+`"` }) {
		return refuse("the input root holds a character the map encoder does not write as itself (a quote, a backslash, a control character, U+2028, U+2029 or invalid UTF-8)")
	}
	root := &inputRoot{given: given, real: real}
	if home := os.Getenv("HOME"); home != "" {
		root.homes = homeForms(home)
	}
	account, err := accountHome()
	if err != nil {
		return &inputRoot{unchecked: true, refusal: "the account's user-database home could not be determined, so the input root cannot be checked against it: " + err.Error()}
	}
	root.homes = append(root.homes, homeForms(account)...)
	for _, f := range forms {
		for _, h := range root.homes {
			if _, holds := withinDir(f, h); holds {
				return refuse("the input root is or contains a home directory")
			}
		}
	}
	switch same, err := root.aboveHome(real); {
	case err != nil:
		return refuse("the input root could not be read to compare it with a home directory")
	case same:
		return refuse("the input root is the same directory as a home directory or one of its ancestors")
	}
	return root
}

// aboveHome is whether a directory is one a home lies in, by whatever name.
func (r *inputRoot) aboveHome(dir string) (bool, error) {
	at, err := os.Stat(dir)
	if err != nil {
		return false, err
	}
	for _, h := range r.homes {
		for a := h; ; a = filepath.Dir(a) {
			if fi, err := os.Stat(a); err == nil && os.SameFile(at, fi) {
				return true, nil
			}
			if filepath.Dir(a) == a {
				break
			}
		}
	}
	return false, nil
}

func (r *inputRoot) dir(value string) (real, origin, why string) {
	switch {
	case value == "":
		return "", "", "its value is empty"
	case strings.ContainsAny(value, "\x00\n\r"):
		return "", "", "its value holds a NUL, newline or carriage return"
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", "", "its value cannot be made absolute"
	}
	if real, err = filepath.EvalSymlinks(abs); err != nil {
		return "", "", "its value does not resolve to an existing path"
	}
	if strings.ContainsAny(real, "\x00\n\r|") {
		return "", "", "its value resolves to a path holding a NUL, newline, carriage return or a | character (which would split a witness table cell)"
	}
	if !isDir(real) {
		return "", "", "its value is not a directory"
	}
	rel, ok := withinDir(r.real, real)
	if !ok {
		return "", "", "its value is not inside the input root"
	}
	for a := real; ; a = filepath.Dir(a) {
		if same, err := r.aboveHome(a); err != nil {
			return "", "", "its value, or a directory between it and the input root, could not be read to compare it with a home directory"
		} else if same {
			return "", "", "its value, or a directory between it and the input root, is the same directory as a home directory or one of its ancestors"
		}
		if a == r.real || filepath.Dir(a) == a {
			break
		}
	}
	if rel == "." {
		return real, inputRootMark, ""
	}
	return real, inputRootMark + "/" + rel, ""
}

// dirMap reads one JSON object of aliases to directories, and writes it anew with the paths resolved.
func (r *inputRoot) dirMap(value string) (out, origin, why string) {
	const notObject = "its value is not one JSON object"
	dec := json.NewDecoder(strings.NewReader(value))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return "", "", notObject
	}
	dirs := map[string]string{}
	for dec.More() {
		tok, err := dec.Token()
		key, ok := tok.(string)
		if err != nil || !ok {
			return "", "", notObject
		}
		if _, dup := dirs[key]; dup {
			return "", "", "its map names one key twice"
		}
		tok, err = dec.Token()
		if dirs[key], ok = tok.(string); err != nil || !ok {
			return "", "", "its map holds a value that is not a string"
		}
		if len(dirs) > mapLimit {
			return "", "", fmt.Sprintf("its map holds more than %d entries", mapLimit)
		}
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return "", "", notObject
	}
	if _, err := dec.Token(); err != io.EOF {
		return "", "", notObject
	}
	var origins []string
	for _, alias := range slices.Sorted(maps.Keys(dirs)) {
		if !inputAliasRe.MatchString(alias) {
			return "", "", "its map holds a key that is not a lower-case alias (`[a-z][a-z0-9-]{0,15}`)"
		}
		real, origin, bad := r.dir(dirs[alias])
		if bad != "" {
			return "", "", "an entry of its map refuses: " + bad
		}
		dirs[alias] = real
		origins = append(origins, alias+":"+origin)
	}
	return plainJSON(dirs), "{" + strings.Join(origins, ",") + "}", ""
}

// plainJSON encodes without the escapes meant for web pages.
func plainJSON(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return ""
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// homeForms are the paths a home may be reached by. macOS shows its data volume under a second name.
func homeForms(home string) (forms []string) {
	abs, err := filepath.Abs(home)
	if err != nil {
		return []string{filepath.Clean(home)}
	}
	forms = []string{abs}
	if real, err := filepath.EvalSymlinks(abs); err == nil && real != abs {
		forms = append(forms, real)
	}
	if runtime.GOOS != "darwin" {
		return forms
	}
	const volume = "/System/Volumes/Data"
	for _, f := range slices.Clone(forms) {
		if rest, ok := strings.CutPrefix(f, volume+"/"); ok {
			forms = append(forms, "/"+rest)
		} else {
			forms = append(forms, filepath.Join(volume, f))
		}
	}
	return forms
}

// accountHome asks the system's user database, which HOME cannot change.
func accountHome() (string, error) {
	uid := strconv.Itoa(os.Getuid())
	switch runtime.GOOS {
	case "linux":
		for _, getent := range []string{"/usr/bin/getent", "/bin/getent"} {
			if !exists(getent) {
				continue
			}
			line, err := askPasswd(getent, uid)
			if err != nil {
				return "", fmt.Errorf("getent passwd %s failed: %v", uid, err)
			}
			return passwdHome(line, uid)
		}
		return "", errors.New("no getent at /usr/bin/getent or /bin/getent")
	case "darwin":
		if builtOSUserGo {
			return "", errors.New("this build carries the osusergo tag, whose user lookup reads /etc/passwd alone and not the system's directory services")
		}
		u, err := user.LookupId(uid)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(u.HomeDir) {
			return "", errors.New("the user database gives no absolute home")
		}
		return u.HomeDir, nil
	}
	return "", errors.New("there is no accepted user-database lookup on " + runtime.GOOS)
}

// cappedBuffer keeps the first limit bytes and remembers that there were more.
type cappedBuffer struct {
	bytes.Buffer
	limit int
	over  bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if room := c.limit - c.Len(); len(p) > room {
		c.over = true
		c.Buffer.Write(p[:max(room, 0)])
		return len(p), nil
	}
	return c.Buffer.Write(p)
}

func askPasswd(getent, uid string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), passwdWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, getent, "passwd", uid)
	cmd.Env = []string{"LC_ALL=C"}
	cmd.WaitDelay = time.Second
	out := &cappedBuffer{limit: passwdLimit}
	cmd.Stdout = out
	err := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return "", fmt.Errorf("getent did not finish within %s", passwdWait)
	case out.over:
		return "", fmt.Errorf("getent printed more than %d bytes", passwdLimit)
	case err != nil:
		return "", err
	}
	return out.String(), nil
}

func passwdHome(out, uid string) (string, error) {
	line := strings.TrimSuffix(out, "\n")
	if line == "" || strings.ContainsAny(line, "\n\r") {
		return "", errors.New("getent did not print exactly one line")
	}
	f := strings.Split(line, ":")
	switch {
	case len(f) != 7:
		return "", errors.New("getent printed a line that is not seven passwd fields")
	case f[2] != uid:
		return "", errors.New("getent printed another uid's line")
	case !filepath.IsAbs(f[5]):
		return "", errors.New("getent printed no absolute home")
	}
	return f[5], nil
}

// realPath resolves the part of a path that exists and keeps the rest as written.
func realPath(path string) string {
	if !filepath.IsAbs(path) {
		if wd, err := os.Getwd(); err == nil {
			path = wd + string(filepath.Separator) + path
		}
	}
	volume := filepath.VolumeName(path)
	at := volume + string(filepath.Separator)
	if real, err := filepath.EvalSymlinks(at); err == nil {
		at = real
	}
	parts := strings.Split(filepath.ToSlash(path[len(volume):]), "/")
	for i, part := range parts {
		if in(part, "", ".") {
			continue
		}
		real, err := filepath.EvalSymlinks(filepath.Join(at, part))
		if err != nil {
			return filepath.Join(append([]string{at}, parts[i:]...)...)
		}
		at = real
	}
	return at
}

// inside is where a path lies in a directory, links followed.
func withinDir(dir, path string) (rel string, ok bool) {
	rel, err := filepath.Rel(realPath(dir), realPath(path))
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

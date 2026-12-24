package brief

import (
	"bytes"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func git(dir string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// objects reads many git objects with one process.
func objects(dir string, ids []string) (map[string]string, error) {
	out, err := git(dir, []byte(strings.Join(ids, "\n")+"\n"), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, id := range ids {
		head, rest, _ := bytes.Cut(out, []byte("\n"))
		f := strings.Fields(string(head))
		n := -1
		if len(f) == 3 && f[0] == id {
			n, _ = strconv.Atoi(f[2])
		}
		if n < 0 || n+1 > len(rest) {
			return nil, fmt.Errorf("git object %s could not be read", id)
		}
		m[id], out = string(rest[:n]), rest[n+1:]
	}
	return m, nil
}

func resolve(dir, commit string) (string, error) {
	out, err := git(dir, nil, "rev-parse", "--verify", "--end-of-options", commit+"^{commit}")
	return strings.TrimSpace(string(out)), err
}

// ParseCommit is Parse for a commit in the repository at dir. It also records which merged change delivered each
// brief, which only the history can show.
func ParseCommit(dir, commit string) ([]Brief, error) {
	commit, err := resolve(dir, commit)
	if err != nil {
		return nil, err
	}
	list, err := git(dir, nil, "ls-tree", "-r", "-z", "--full-tree", commit, "docs/streams/")
	if err != nil {
		return nil, err
	}
	dirs, blobs := map[string]bool{}, map[string]string{}
	var ids []string
	for _, line := range strings.Split(string(list), "\x00") {
		meta, p, _ := strings.Cut(line, "\t")
		f := strings.Fields(meta)
		if len(f) != 3 {
			continue
		}
		if d, _, inDir := strings.Cut(strings.TrimPrefix(p, "docs/streams/"), "/"); inDir {
			dirs[d] = true
		}
		if strings.HasPrefix(f[0], "100") && wanted(p) { // a regular file, not a link
			blobs[p] = f[2]
			ids = append(ids, f[2])
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("commit %s has no docs/streams", commit)
	}
	text, err := objects(dir, ids)
	if err != nil {
		return nil, err
	}
	t := tree{}
	for p, id := range blobs {
		t[p] = text[id]
	}
	all, err := parseTree(t, dirs)
	if err != nil {
		return nil, err
	}
	landed, err := Delivered(dir, commit)
	if err != nil {
		return nil, err
	}
	for i := range all {
		for _, d := range landed[all[i].ID] {
			if !slices.Contains(all[i].partial, d.PR) {
				all[i].Landed = d
				break
			}
		}
	}
	return all, nil
}

// Delivery is a merged pull request and its commit on main.
type Delivery struct {
	PR  int
	SHA string
}

var (
	mergeSubject  = regexp.MustCompile(`^Merge pull request #(\d+) from `)
	squashSubject = regexp.MustCompile(`\(#(\d+)\)\s*$`)
	trailer       = regexp.MustCompile(`^[ \t]*(Brief|Authors):[ \t]*(\S.*?)[ \t]*$`)
)

// deliveryWindow is how many first-parent commits of main are searched, as in the old tools.
const deliveryWindow = 400

// Delivered maps a brief to the merged pull requests whose `Brief:` trailer names it, newest first. A pull request with
// an `Authors:` trailer wrote the brief and delivers nothing. A merge commit without either trailer is read from
// its branch's commits.
func Delivered(dir, commit string) (map[string][]Delivery, error) {
	list := func(args ...string) (rows [][]string, err error) {
		out, err := git(dir, nil, append([]string{"rev-list", "--parents"}, args...)...)
		for _, l := range strings.Split(string(out), "\n") {
			if f := strings.Fields(l); len(f) > 0 {
				rows = append(rows, f)
			}
		}
		return rows, err
	}
	window, err := list("--first-parent", "-n", strconv.Itoa(deliveryWindow), commit)
	if err != nil {
		return nil, err
	}
	span := []string{commit}
	if last := window[len(window)-1]; len(last) > 1 {
		span = append(span, "^"+last[1])
	}
	every, err := list(span...)
	if err != nil {
		return nil, err
	}
	parents := map[string][]string{}
	var ids []string
	for _, f := range every {
		parents[f[0]] = f[1:]
		ids = append(ids, f[0])
	}
	msgs, err := objects(dir, ids)
	if err != nil {
		return nil, err
	}
	message := func(id string) string { _, m, _ := strings.Cut(msgs[id], "\n\n"); return m }
	used := map[string]bool{} // on main, or already counted for an earlier merge
	for _, f := range window {
		used[f[0]] = true
	}
	branch := map[string]string{} // merge commit -> its branch's messages
	for i := len(window) - 1; i >= 0; i-- {
		if len(window[i]) < 3 {
			continue
		}
		var b strings.Builder
		for stack := []string{window[i][2]}; len(stack) > 0; {
			id := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if _, known := msgs[id]; !known || used[id] {
				continue
			}
			used[id] = true
			b.WriteString(message(id) + "\n")
			stack = append(stack, parents[id]...)
		}
		branch[window[i][0]] = b.String()
	}
	out := map[string][]Delivery{}
	for _, f := range window { // newest first
		subject, body, _ := strings.Cut(strings.TrimLeft(message(f[0]), "\n"), "\n\n")
		subject = strings.Join(strings.Fields(subject), " ")
		m := mergeSubject.FindStringSubmatch(subject)
		merge := m != nil
		if !merge {
			if m = squashSubject.FindStringSubmatch(subject); m == nil {
				continue // not a pull request
			}
		}
		found := trailers(body)
		if merge && len(found) == 0 {
			found = trailers(branch[f[0]])
		}
		for _, t := range found {
			if t[0] == "Brief" {
				pr, _ := strconv.Atoi(m[1])
				id := briefKey(t[1])
				out[id] = append(out[id], Delivery{pr, f[0]})
			}
		}
	}
	return out, nil
}

// trailers finds `Brief:` and `Authors:` lines outside code fences.
func trailers(body string) (out [][2]string) {
	fence := ""
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		run := t[:len(t)-len(strings.TrimLeft(t, "`"))]
		if run == "" {
			run = t[:len(t)-len(strings.TrimLeft(t, "~"))]
		}
		switch {
		case fence != "":
			if strings.HasPrefix(run, fence) && run == t {
				fence = ""
			}
		case len(run) >= 3 && (run[0] == '~' || !strings.Contains(t[len(run):], "`")):
			fence = run
		default:
			if m := trailer.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
				out = append(out, [2]string{m[1], m[2]})
			}
		}
	}
	return out
}

// briefKey reduces "<cell>:<repo>:<stream>:<NN>" and trailing punctuation to "<stream>/<NN>".
func briefKey(v string) string {
	v = strings.ToLower(strings.TrimRight(strings.TrimSpace(v), ".,;:"))
	if p := strings.Split(v, ":"); len(p) > 1 {
		return p[len(p)-2] + "/" + p[len(p)-1]
	}
	return v
}

// Named lists the briefs, as lower-case "<stream>/<NN>", that a pull request's text says it builds.
func Named(body string) (keys []string) {
	for _, t := range trailers(body) {
		if t[0] == "Brief" {
			keys = append(keys, briefKey(t[1]))
		}
	}
	return keys
}

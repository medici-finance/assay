package needs

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// A check may keep its command in a script of the repository, in a folder verify.d.
var (
	scriptRe = regexp.MustCompile(`[\w./-]*\bverify\.d/[\w./-]*\w`)
	wordRe   = regexp.MustCompile(`[\w./-]*\w`)
	fileRe   = regexp.MustCompile(`^[\w.][\w.-]*(?:/[\w.-]+)+$`)
)

// RunsScript reports a command that names a file of verify.d.
func RunsScript(run string) bool {
	return strings.Contains(run, "verify.d/") && scriptRe.MatchString(run)
}

// Scripts are the files of verify.d that run names, and those that these name in turn, by the path
// they are asked for under. read gives nil for a file that is not there. Files elsewhere are the
// work itself.
func Scripts(run string, read func([]string) ([][]byte, error)) (map[string][]byte, error) {
	seen, out := map[string]bool{}, map[string][]byte{}
	for next := scriptRe.FindAllString(run, -1); len(next) > 0; {
		var ask []string
		for _, p := range next {
			if p = path.Clean(p); !strings.HasPrefix(p, "../") && !path.IsAbs(p) && !seen[p] {
				seen[p] = true
				ask = append(ask, p)
			}
		}
		if next = nil; len(ask) == 0 {
			break
		}
		got, err := read(ask)
		if err != nil {
			return nil, err
		}
		for i, b := range got {
			if b == nil {
				continue
			}
			out[ask[i]] = b
			next = append(next, scriptRe.FindAllString(string(b), -1)...)
			for _, w := range wordRe.FindAllString(string(b), -1) {
				if p := path.Join(path.Dir(ask[i]), w); strings.Contains(p, "verify.d/") {
					next = append(next, p)
				}
			}
		}
	}
	return out, nil
}

// Listed reads a list of scripts: a path from the top of the repository on each line, or a comment.
func Listed(list string) (out []string) {
	for line := range strings.Lines(list) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, path.Clean(line))
		}
	}
	return out
}

var (
	quotedRe = regexp.MustCompile(`'[^'\r\n]*'`)
	plainRe  = regexp.MustCompile(`^[\w./:=@%+, -]*$`)
)

// Call is the script that run calls, directly or by a plain sh or bash, when run is that call with
// its arguments and nothing else. Whatever a shell would read as more than words is refused, also
// where it would do no harm, so that the caller need not trust this reader to know every shell.
func Call(run string) (file string, ok bool) {
	cmds := commands(run)
	if len(cmds) == 0 || !plainRe.MatchString(quotedRe.ReplaceAllString(run, "q")) {
		return "", false
	}
	w := cmds[0]
	if by := w[0].text; by == "sh" || by == "bash" {
		w = w[1:]
	} else if !strings.Contains(by, "/") {
		return "", false // the shell would look for it among the programs of the machine
	}
	if len(w) == 0 || w[0].text == "" || strings.HasPrefix(w[0].text, "-") || slices.Contains(strings.Split(w[0].text, "/"), "..") { // on the way up the shell follows links
		return "", false
	}
	return path.Clean(w[0].text), true
}

// Starts is the file that run starts, directly or by a plain sh or bash, when run is one simple
// command and names the file by a relative path. Then exit 127 can only mean that this file, or what
// it starts, is missing.
func Starts(run string) (file string, ok bool) {
	plain := strings.NewReplacer("2>&1", "", ">&2", "", "&>", "").Replace(strings.TrimSpace(run))
	w := strings.Fields(plain)
	if len(w) > 1 && (w[0] == "sh" || w[0] == "bash") {
		w = w[1:]
	}
	if len(w) == 0 || strings.ContainsAny(plain, ";|&()`\r\n") || !fileRe.MatchString(w[0]) || slices.Contains(strings.Split(w[0], "/"), "..") {
		return "", false
	}
	return path.Clean(w[0]), true
}

package brief

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

var trailer = regexp.MustCompile(`^[ \t]*(Brief|Authors):[ \t]*(\S.*?)[ \t]*$`)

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

package deskkit

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// curlTriesAgain is on every curl that an image file runs: a download whose connection is refused,
// cut or silent for a minute is tried again, up to five times. One reset connection ended the
// publishing of a release. What was downloaded is checked against its checksum afterwards.
const curlTriesAgain = "--retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024 --speed-time 60"

// curlCommand matches a curl that is run, up to the end of its command: not the package of that
// name, which no option or address follows.
var curlCommand = regexp.MustCompile(`\bcurl"?,?\s+(?:-|"|'|\$|https?:)[^;|&)]*`)

// curlsOf returns the curl commands of an image file, continuation lines joined and comments left out.
func curlsOf(text string) []string {
	var b strings.Builder
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "#") {
			continue
		}
		if cont, ok := strings.CutSuffix(l, `\`); ok {
			b.WriteString(cont + " ")
			continue
		}
		b.WriteString(l + "\n")
	}
	var out []string
	for _, l := range strings.Split(b.String(), "\n") {
		out = append(out, curlCommand.FindAllString(l, -1)...)
	}
	return out
}

func curlsThatTryOnce(text string) (once []string) {
	for _, c := range curlsOf(text) {
		if !strings.Contains(strings.Join(strings.Fields(c), " "), curlTriesAgain+" ") {
			once = append(once, c)
		}
	}
	return once
}

// Every image file of the repository is read, also one that is added later. Each download in them is
// then weakened in turn, so that none is left out of the check.
func TestImageDownloadsTryAgain(t *testing.T) {
	root := repoRootFromHere(t)
	downloads := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == ".git" || n == "node_modules" || n == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.Contains(strings.ToLower(d.Name()), "dockerfile") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		text := string(raw)
		rel, _ := filepath.Rel(root, p)
		for _, c := range curlsThatTryOnce(text) {
			t.Errorf("%s: this download does not carry %s:\n%s", rel, curlTriesAgain, c)
		}
		parts := strings.Split(text, curlTriesAgain)
		if len(parts)-1 != len(curlsOf(text)) {
			t.Errorf("%s: %d downloads, %d with the flags", rel, len(curlsOf(text)), len(parts)-1)
		}
		for i := 1; i < len(parts); i++ {
			downloads++
			for _, flag := range strings.SplitAfter(curlTriesAgain, " --") {
				flag = strings.TrimSuffix(flag, " --")
				less := strings.Join(parts[:i], curlTriesAgain) + strings.Replace(curlTriesAgain, flag, "", 1) + strings.Join(parts[i:], curlTriesAgain)
				if got := curlsThatTryOnce(less); len(got) != 1 {
					t.Errorf("%s: download %d without %q: %d found, want 1", rel, i, flag, len(got))
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if downloads < 11 {
		t.Errorf("%d downloads found, want at least 11", downloads)
	}
	for _, run := range []string{
		`RUN curl -fsSL https://example.com/a -o /tmp/a`,
		`RUN set -eux; \` + "\n" + `  curl \` + "\n" + `  -o /tmp/a "$url"`,
		`RUN apt-get install -y curl git && curl "$url" -o /tmp/a`,
		`RUN ["curl", "-o", "/tmp/a", "https://example.com/a"]`,
		`RUN curl ` + curlTriesAgain + ` "$a" -o /tmp/a && curl -o /tmp/b "$b"`,
	} {
		if got := curlsThatTryOnce(run + "\n"); len(got) != 1 {
			t.Errorf("%d found in %q, want 1", len(got), run)
		}
	}
	if got := curlsOf("RUN apt-get install -y curl \\\n  git libcurl3-gnutls\n# curl -o x\n"); len(got) != 0 {
		t.Errorf("no download, but found %q", got)
	}
}

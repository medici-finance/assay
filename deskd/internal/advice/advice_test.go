package advice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const response = `{"context":"why","options":[{"option_id":"a","title":"A","tradeoff":"a","reply":"yes"},{"option_id":"b","title":"B","tradeoff":"b","reply":"no"}]}`

func TestCLI(t *testing.T) {
	if New("assay", "./other") != nil || New("", "codex") != nil {
		t.Fatal("unscoped advice")
	}
	for _, harness := range []string{"codex", "claude"} {
		t.Run(harness, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			t.Setenv("DESKD_OAUTH_SECRET", "mock")
			t.Setenv("GH_TOKEN", "mock")
			path := filepath.Join(dir, harness)
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			script := `#!/bin/sh
set -eu
test -z "${GH_TOKEN:-}${DESKD_OAUTH_SECRET:-}"
test "$KUBECONFIG" = /dev/null
test "$PWD" != "$HOME"
case "$*" in
 *"trusted title"*) exit 1 ;;
 *"--sandbox read-only"*"--disable shell_tool"*"--disable apps"*) test -s reply.json ;;
 *"--tools  --strict-mcp-config"*) ;;
 *) exit 1 ;;
esac
grep -q 'trusted title'
echo '` + response + `'
`
			if err := os.WriteFile(path, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			c := New("assay", harness).(*cli)
			if c.Name("other") != "" {
				t.Fatal("wrong cell")
			}
			in := Input{Title: "untrusted title", Choices: []Choice{{ID: "a"}, {ID: "b"}}}
			out, err := c.Suggest(context.Background(), "assay", in)
			if err != nil || len(out.Options) != 2 {
				t.Fatal(err)
			}
			c.running <- struct{}{}
			if _, err := c.Suggest(context.Background(), "assay", in); !errors.Is(err, ErrBusy) {
				t.Fatal("concurrent call")
			}
			<-c.running
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if _, err := c.Suggest(ctx, "assay", in); !errors.Is(err, context.Canceled) {
				t.Fatal("cancellation")
			}
		})
	}
}
func TestUntrustedOutput(t *testing.T) {
	for _, bad := range []string{"bad", response, strings.ReplaceAll(response, `"b"`, `"a"`), strings.ReplaceAll(response, `"b"`, `"unknown"`)} {
		choices := []Choice{{ID: "a"}, {ID: "b"}}
		if bad == response {
			choices = nil
		}
		if _, err := parse([]byte(bad), choices); err == nil {
			t.Fatal("invalid options accepted")
		}
	}
}

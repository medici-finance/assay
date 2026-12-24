package change

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// RunPrePush runs the checkout's pre-push hook, as git would, before a push of one commit to a branch that git itself
// does not make. A hook that is missing or not executable passes.
func RunPrePush(dir, path, url, src, id, dst string, out io.Writer) error {
	hook := hookProgram(strings.TrimSpace(path))
	if hook == "" {
		return nil
	}
	top, err := kit.Toplevel(dir)
	if err != nil {
		return fmt.Errorf("cannot resolve the worktree root to run the pre-push hook in: %w", err)
	}
	cmd := exec.Command(hook, "origin", url)
	cmd.Dir = top
	cmd.Stdin = strings.NewReader(fmt.Sprintf("%s %s %s %s\n", src, id, dst, strings.Repeat("0", len(id))))
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	err = cmd.Run()
	_, _ = out.Write(said.Bytes())
	if err != nil {
		return fmt.Errorf("the pre-push hook (%s) refused the push: %w", hook, err)
	}
	return nil
}

func hookProgram(path string) string {
	if path == "" {
		return ""
	}
	windows := runtime.GOOS == "windows"
	names := []string{path}
	if windows {
		names = []string{path + ".cmd", path + ".exe", path}
	}
	for _, p := range names {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && (windows || fi.Mode().Perm()&0o111 != 0) {
			return filepath.Clean(p)
		}
	}
	return ""
}

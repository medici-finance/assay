package deskkit

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// SystemPath is independent of the invoking session. Only the desk installation
// and system directories may provide helpers to a credential-bearing child.
const SystemPath = "/usr/bin:/bin"
const DeskPath = DefaultDeskToolsBin + ":" + SystemPath

// checkedFile requires an absolute path with no symbolic component. Check
// ancestors first so a missing optional file below a link is never mistaken
// for an absent configuration. Ownership also covers the initial user namespace.
func checkedFile(path string, executable bool, owner HotfixOwnerCheck) (os.FileInfo, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || owner == nil {
		return nil, fmt.Errorf("expected a canonical absolute installation path")
	}
	var dirs []string
	for d := filepath.Dir(path); ; d = filepath.Dir(d) {
		dirs = append(dirs, d)
		if d == filepath.Dir(d) {
			break
		}
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		fi, err := os.Lstat(dirs[i])
		if err != nil {
			return nil, err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("untrusted installation directory: %s is a link, and must be a real folder", dirs[i])
		}
		if !fi.IsDir() {
			return nil, fmt.Errorf("untrusted installation directory: %s is not a folder", dirs[i])
		}
		if err := owner(dirs[i]); err != nil {
			return nil, fmt.Errorf("untrusted installation directory: %w", err)
		}
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("invalid installed file: %s is a link, and must be the file itself", path)
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid installed file: %s is not a regular file", path)
	}
	if fi.Mode().Perm()&0022 != 0 {
		return nil, fmt.Errorf("invalid installed file: %s is group- or world-writable (%04o)", path, fi.Mode().Perm())
	}
	if err := owner(path); err != nil {
		return nil, err
	}
	if executable {
		if err := calloutExecutable(path); err != nil {
			return nil, err
		}
	}
	return fi, nil
}

// InstalledTool never searches PATH.
func InstalledTool(name string) (string, error) {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return "", fmt.Errorf("invalid tool name")
	}
	p, err := TrustedExecutable(filepath.Join(DefaultDeskToolsBin, name))
	if err != nil {
		return "", fmt.Errorf("%s starts only from %s, whatever PATH holds: %w", name, DefaultDeskToolsBin, err)
	}
	return p, nil
}

// TrustedExecutable also covers legacy operator-installed scripts.
func TrustedExecutable(path string) (string, error) {
	if _, err := checkedFile(path, true, HotfixRootOwned()); err != nil {
		return "", err
	}
	return path, nil
}

func SystemGit() (string, error) {
	return TrustedExecutable("/usr/bin/git")
}

// DeskChildEnv preserves desk settings while fixing executable lookup and
// dropping interpreter and loader overrides.
func DeskChildEnv(parent []string) []string {
	if parent == nil {
		parent = os.Environ()
	}
	out := []string{"PATH=" + DeskPath}
	for _, pair := range parent {
		k, _, _ := strings.Cut(pair, "=")
		switch k {
		case "PATH", "ENV", "BASH_ENV", "SHELLOPTS", "BASHOPTS", "CDPATH", "PYTHONPATH", "PYTHONHOME", "PERL5OPT", "RUBYOPT", "NODE_OPTIONS", "GIT_EXEC_PATH", "DEVELOPER_DIR":
			continue
		}
		if !strings.HasPrefix(k, "DYLD_") && !strings.HasPrefix(k, "LD_") && !strings.HasPrefix(k, "BASH_FUNC_") {
			out = append(out, pair)
		}
	}
	return out
}

// Read through a no-follow handle and require the same file that passed custody.
func readInstalled(path string, owner HotfixOwnerCheck) ([]byte, error) {
	info, err := checkedFile(path, false, owner)
	if err != nil {
		return nil, err
	}
	f, err := openRosterBeaconFile(path, false)
	if err != nil {
		return nil, fmt.Errorf("open checked file: %w", err)
	}
	defer func() { _ = f.Close() }()
	now, err := f.Stat()
	if err != nil || !os.SameFile(info, now) {
		return nil, fmt.Errorf("installed file changed while opening %s", path)
	}
	return io.ReadAll(f)
}

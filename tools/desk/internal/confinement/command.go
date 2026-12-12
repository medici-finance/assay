// Package confinement constructs a mandatory OS boundary for desk subprocesses.
// Only the selected executable and the declared directory roots are exposed in
// addition to the system runtime. The caller supplies a clean environment.
package confinement

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	darwinSandbox = "/usr/bin/sandbox-exec"
	linuxSandbox  = "/usr/bin/bwrap"
)

type Scope struct {
	Worktree string
	Scratch  string // optional private temporary space, including for offline verifiers
	// A cell can use its own home and reach its configured provider.
	// Verifiers leave CellHome empty and run offline.
	CellHome  string
	CellTemp  string
	CellGit   []string // writable data for a registered linked worktree
	CellCache []string // managed cache data directories only
	ReadOnly  []string
}

func (s Scope) Command(argv []string) ([]string, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("missing confined command")
	}
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return nil, err
	}
	bin, err = filepath.EvalSymlinks(bin)
	if err != nil || !filepath.IsAbs(bin) {
		return nil, fmt.Errorf("cannot resolve confined executable")
	}
	roots := []string{s.Worktree}
	if s.Scratch != "" {
		roots = append(roots, s.Scratch)
	}
	if s.CellHome != "" {
		if s.CellHome != s.Worktree {
			roots = append(roots, s.CellHome)
		}
		if s.CellTemp != "" {
			roots = append(roots, s.CellTemp)
		}
		roots = append(roots, s.CellGit...)
		roots = append(roots, s.CellCache...)
	}
	for i, p := range roots {
		clean, err := filepath.EvalSymlinks(p)
		if err != nil || !filepath.IsAbs(p) || filepath.Dir(clean) == clean || filepath.Clean(p) != clean {
			return nil, fmt.Errorf("invalid confined directory %q (use a physical absolute path)", p)
		}
		if st, err := os.Stat(clean); err != nil || !st.IsDir() {
			return nil, fmt.Errorf("missing confined directory %q", p)
		}
		roots[i] = clean
	}
	for _, p := range s.ReadOnly {
		clean, err := filepath.EvalSymlinks(p)
		if err != nil || !filepath.IsAbs(p) || clean != p || filepath.Dir(p) == p {
			return nil, fmt.Errorf("invalid tool directory %q", p)
		}
	}
	payload := append([]string{bin}, argv[1:]...)
	switch runtime.GOOS {
	case "darwin":
		return s.darwin(payload, roots)
	case "linux":
		return s.linux(payload, roots)
	default:
		return nil, fmt.Errorf("no process isolation available on %s", runtime.GOOS)
	}
}

func (s Scope) darwin(payload, roots []string) ([]string, error) {
	if _, err := exec.LookPath(darwinSandbox); err != nil {
		return nil, err
	}
	// Parameters keep filesystem names out of the policy grammar.
	args := []string{darwinSandbox, "-D", "PROGRAM=" + payload[0]}
	var profile strings.Builder
	profile.WriteString(`(version 1)
(deny default)
(import "system.sb")
(allow process-fork process-exec sysctl-read)
(allow signal (target self))
(allow file-read* file-map-executable
 (literal (param "PROGRAM")) (literal "/private/var/select/sh")
 (subpath "/bin") (subpath "/usr/bin") (subpath "/usr/libexec")
 (subpath "/usr/local/go") (subpath "/Library/Developer/CommandLineTools"))
`)
	// realpath and Git stat each ancestor of their absolute paths. Permit
	// metadata on those exact names only, without directory listings.
	seen := map[string]bool{}
	for _, root := range append(roots, s.ReadOnly...) {
		for p := filepath.Dir(root); !seen[p]; p = filepath.Dir(p) {
			key := fmt.Sprintf("PARENT%d", len(seen))
			seen[p] = true
			args = append(args, "-D", key+"="+p)
			fmt.Fprintf(&profile, `(allow file-read-metadata (literal (param "%s")))`, key)
		}
	}
	for i, p := range roots {
		key := fmt.Sprintf("ROOT%d", i)
		args = append(args, "-D", key+"="+p)
		fmt.Fprintf(&profile, `(allow file-read* file-write* file-map-executable (subpath (param "%s")))`, key)
	}
	for i, p := range s.ReadOnly {
		key := fmt.Sprintf("TOOLS%d", i)
		args = append(args, "-D", key+"="+p)
		fmt.Fprintf(&profile, `(allow file-read* file-map-executable (subpath (param "%s")))`, key)
	}
	if s.CellHome != "" {
		profile.WriteString(`(system-network) (allow network-outbound (remote ip "*:*"))`)
	} else {
		profile.WriteString(`(deny network*)`)
	}
	return append(append(args, "-p", profile.String()), payload...), nil
}

func (s Scope) linux(payload, roots []string) ([]string, error) {
	if _, err := exec.LookPath(linuxSandbox); err != nil {
		return nil, err
	}
	args := []string{linuxSandbox, "--die-with-parent", "--new-session", "--unshare-all", "--cap-drop", "ALL", "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp"}
	ro := []string{"/bin", "/usr/bin", "/usr/lib", "/usr/lib64", "/lib", "/lib64", "/usr/share", "/usr/local/go", "/etc/ld.so.cache"}
	if s.CellHome != "" {
		args = append(args, "--share-net")
		ro = append(ro, "/etc/ssl/certs", "/etc/resolv.conf", "/etc/hosts", "/etc/nsswitch.conf")
	}
	for _, p := range ro {
		if _, err := os.Stat(p); err == nil {
			args = append(args, "--ro-bind", p, p)
		}
	}
	// Mount the shared Git directory read-only before its selected
	// writable subdirectories (objects, refs and the linked tree's index).
	for _, p := range s.ReadOnly {
		args = append(args, "--ro-bind", p, p)
	}
	for _, p := range roots {
		args = append(args, "--bind", p, p)
	}
	bin := payload[0]
	args = append(args, "--ro-bind", bin, bin, "--chdir", s.Worktree, "--")
	return append(args, payload...), nil
}

// OfflineEnv is a complete environment. Callers must not append os.Environ().
func OfflineEnv(dir string) []string {
	path := "/usr/local/go/bin:/usr/bin:/bin"
	if runtime.GOOS == "darwin" {
		// Use the direct Git driver. The /usr/bin/git xcrun shim needs a host cache.
		path = "/Library/Developer/CommandLineTools/usr/bin:" + path
	}
	return []string{"PATH=" + path, "HOME=" + dir, "TMPDIR=" + dir, "KUBECONFIG=/dev/null", "GOPROXY=off", "GOTOOLCHAIN=local"}
}

package kit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Where an installation keeps its released programs and the hotfixes laid over them.
const (
	DefaultHotfixOverlay = "/opt/desk-tools/hotfix"
	DefaultDeskToolsBin  = "/opt/desk-tools/bin"
	EnvHotfixOverlay     = "DESK_TOOLS_HOTFIX"
	EnvDeskToolsBin      = "DESK_TOOLS_BIN"
	envHotfixFallback    = "DESK_HOTFIX_FALLBACK"

	DeskPath = DefaultDeskToolsBin + ":" + SystemPath
)

// Why a hotfix is not used.
const (
	HotfixNotRootOwned    = "hotfix overlay not root-owned"
	HotfixTampered        = "hotfix tampered"
	HotfixOutlived        = "hotfix outlived its pin"
	HotfixExpired         = "hotfix expired"
	HotfixCeiling         = "hotfix exceeds the ruled ceiling"
	HotfixWrongRule       = "hotfix source rule not the ruled one"
	HotfixUnstamped       = "unstamped binary in hotfix overlay"
	HotfixNoPin           = "hotfix could-not-check: no pin resolves"
	HotfixOwnerUnverified = "hotfix could-not-check: file owners unverifiable"
)

func HotfixOverlayDir() string {
	return or(strings.TrimSpace(os.Getenv(EnvHotfixOverlay)), DefaultHotfixOverlay)
}

// HotfixEntry is what the manifest records about one hotfixed program.
type HotfixEntry struct {
	Tool        string `json:"tool"`
	SHA256      string `json:"sha256"`
	SourceSHA   string `json:"source_sha"`
	BasePin     string `json:"base_pin"`
	BuiltAt     string `json:"built_at"`
	Expires     string `json:"expires"`
	SourceRule  string `json:"source_rule"`
	Ack         string `json:"ack"`
	InstalledBy string `json:"installed_by"`
	GoVersion   string `json:"go_version"`
	GoSumSHA256 string `json:"go_sum_sha256"`
}

func (e HotfixEntry) Tag() string { return HotfixTag(e.BasePin, e.SourceSHA) }

type HotfixManifest struct {
	Schema  string        `json:"schema"`
	Entries []HotfixEntry `json:"entries"`
}

const HotfixManifestSchema = "hotfix-manifest-v1"

func HotfixManifestPath(overlay string) string { return filepath.Join(overlay, "manifest.json") }

func ReadHotfixManifest(overlay string) (m HotfixManifest, err error) {
	b, err := os.ReadFile(HotfixManifestPath(overlay))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("manifest unreadable: %w", OldNames(err, "type kit.", "type deskkit."))
	}
	if m.Schema != HotfixManifestSchema {
		return m, fmt.Errorf("manifest schema %q, want %q", m.Schema, HotfixManifestSchema)
	}
	return m, nil
}

func (m HotfixManifest) Entry(tool string) (HotfixEntry, bool) {
	i := slices.IndexFunc(m.Entries, func(e HotfixEntry) bool { return e.Tool == tool })
	if i < 0 {
		return HotfixEntry{}, false
	}
	return m.Entries[i], true
}

// HotfixOwnerReason tells a wrong owner from an owner that cannot be read.
func HotfixOwnerReason(err error) string {
	if errors.Is(err, ErrOwnerUnverified) {
		return HotfixOwnerUnverified
	}
	return HotfixNotRootOwned
}

func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// SameReleaseTag compares two tags without their component prefix.
func SameReleaseTag(a, b string) bool {
	version := func(t string) string { return t[strings.LastIndexByte(t, '/')+1:] }
	a, b = version(strings.TrimSpace(a)), version(strings.TrimSpace(b))
	return a != "" && a == b
}

// WithinDir follows links on both sides where it can.
func WithinDir(path, dir string) bool {
	if path == "" || dir == "" {
		return false
	}
	resolve := func(p string) string {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return real
		}
		return filepath.Clean(p)
	}
	rel, err := filepath.Rel(resolve(dir), resolve(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// ChildEnv is the environment for a program that must find only installed tools and load nothing extra.
func ChildEnv(parent []string) []string {
	out := []string{"PATH=" + DeskPath}
	for _, pair := range parent {
		k, _, _ := strings.Cut(pair, "=")
		if in(k, "PATH", "ENV", "BASH_ENV", "SHELLOPTS", "BASHOPTS", "CDPATH", "PYTHONPATH", "PYTHONHOME", "PERL5OPT", "RUBYOPT",
			"NODE_OPTIONS", "GIT_EXEC_PATH", "DEVELOPER_DIR") ||
			strings.HasPrefix(k, "DYLD_") || strings.HasPrefix(k, "LD_") || strings.HasPrefix(k, "BASH_FUNC_") {
			continue
		}
		out = append(out, pair)
	}
	return out
}

// ReadTrusted reads an installed file that only root can change.
func ReadTrusted(path string) ([]byte, error) {
	checked, err := TrustedFile(path)
	if err != nil {
		return nil, err
	}
	f, err := OpenRegular(path, false)
	if err != nil {
		return nil, fmt.Errorf("open checked file: %w", err)
	}
	defer f.Close()
	if now, err := f.Stat(); err != nil || !os.SameFile(checked, now) {
		return nil, fmt.Errorf("installed file changed while opening %s", path)
	}
	return io.ReadAll(f)
}

// ParseReleaseTagOutput finds the release tag in what `<tool> --version` prints.
func ParseReleaseTagOutput(out string) string {
	for _, f := range strings.Fields(out) {
		if tag, ok := strings.CutPrefix(f, "releaseTag="); ok {
			return tag
		}
	}
	return ""
}

// Before main, a hotfix build, or any program started from the hotfix directory, checks that it may still run.
func init() {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	} else if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	s := selfCheck{exe: exe, tool: strings.TrimSuffix(filepath.Base(exe), ".exe"), overlay: HotfixOverlayDir()}
	if !IsHotfix(ReleaseTag) && !WithinDir(exe, s.overlay) && !WithinDir(exe, DefaultHotfixOverlay) {
		return
	}
	s.cwd, _ = os.Getwd()
	reason := s.refusal()
	if reason == "" {
		return
	}
	pinned, note := s.fallback()
	if pinned != "" {
		fmt.Fprintf(os.Stderr, "desk-tools NOTICE: hotfix %s refused (%s); running pinned %s\n", ReleaseTagOrDev(), reason, pinned)
		env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
			k, _, _ := strings.Cut(kv, "=")
			return in(k, envHotfixFallback, EnvHotfixOverlay, EnvDeskToolsBin)
		})
		err := syscall.Exec(pinned, append([]string{pinned}, os.Args[1:]...), ChildEnv(env))
		fmt.Fprintf(os.Stderr, "desk-tools: could not exec pinned %s: %v\n", pinned, err)
	} else {
		fmt.Fprintf(os.Stderr, "desk-tools: refusing to run: %s%s\n", reason, note)
	}
	os.Exit(ExitUnverifiable)
}

type selfCheck struct{ exe, tool, overlay, cwd string }

func (s selfCheck) refusal() string {
	base, hot := HotfixBase(ReleaseTag)
	if !hot || strings.TrimSpace(HotfixExpires) == "" {
		return HotfixUnstamped + ": " + s.exe + " carries tag " + ReleaseTagOrDev() + " and no hotfix expiry"
	}
	if reason := s.integrity(); reason != "" {
		return reason
	}
	expires, err := time.Parse(time.RFC3339, HotfixExpires)
	if err != nil {
		return HotfixUnstamped + ": expiry " + HotfixExpires + " is not RFC 3339"
	}
	if !time.Now().Before(expires) {
		return HotfixExpired + " " + expires.UTC().Format(time.RFC3339)
	}
	if built, err := time.Parse(time.RFC3339, BuiltAt); err != nil || expires.Sub(built) > HotfixMaxTTL {
		return HotfixCeiling + " (built " + BuiltAt + ", expires " + HotfixExpires + ")"
	}
	pin := s.pin()
	if pin == "" {
		pin, _ = pinnedVersion(s.tool)
	}
	if pin == "" {
		return HotfixNoPin + " (no .assay-versions above " + s.cwd + ", no pinned " + s.tool + " under " + DefaultDeskToolsBin + ")"
	}
	if !SameReleaseTag(base, pin) {
		return HotfixOutlived + " (built over " + base + ", the pin is " + pin + ")"
	}
	return ""
}

func (s selfCheck) pin() string {
	root := NearestPinRoot(s.cwd)
	if root == "" {
		return ""
	}
	tag, _, _ := DeskToolsReleasePin(root, runtime.GOOS+"-"+runtime.GOARCH)
	return tag
}

// stagingName is a hotfix being installed, asked for its version before it gets a manifest entry.
var stagingName = regexp.MustCompile(`^\.[A-Za-z0-9_-]+\.staging-[0-9]+$`)

func (s selfCheck) integrity() string {
	bin := filepath.Join(s.overlay, "bin")
	paths := []string{s.overlay, bin, s.exe}
	staging := filepath.Dir(s.exe) == bin && stagingName.MatchString(filepath.Base(s.exe))
	if !staging {
		paths = append(paths, HotfixManifestPath(s.overlay))
	}
	for _, p := range paths {
		if err := OwnedBy(p, 0); err != nil {
			return HotfixOwnerReason(err) + ": " + err.Error()
		}
	}
	if staging {
		return ""
	}
	tampered := func(format string, a ...any) string { return HotfixTampered + ": " + fmt.Sprintf(format, a...) }
	m, err := ReadHotfixManifest(s.overlay)
	if err != nil {
		return tampered("%v", err)
	}
	e, ok := m.Entry(s.tool)
	if !ok {
		return tampered("%s has no manifest entry", s.exe)
	}
	sum, err := FileSHA256(s.exe)
	switch {
	case err != nil:
		return tampered("sha256 of %s unreadable: %v", s.exe, err)
	case sum != e.SHA256:
		return tampered("sha256 of %s is %s, manifest says %s", s.exe, sum, e.SHA256)
	case e.Tag() != ReleaseTag:
		return tampered("%s is stamped %s, manifest says %s", s.exe, ReleaseTag, e.Tag())
	case e.SourceRule != HotfixSourceRule:
		return HotfixWrongRule + ": manifest source_rule " + e.SourceRule + ", the ruled rule is " + HotfixSourceRule
	}
	return ""
}

// fallback is the released program to run instead, when the caller asked for exactly that one and it checks out.
func (s selfCheck) fallback() (path, note string) {
	asked := os.Getenv(envHotfixFallback)
	if asked == "" {
		return "", ""
	}
	path = filepath.Join(DefaultDeskToolsBin, s.tool)
	if asked != path || WithinDir(path, s.overlay) || path == s.exe {
		return "", " (unexpected fallback path)"
	}
	want, _ := HotfixBase(ReleaseTag)
	if NearestPinRoot(s.cwd) != "" {
		want = s.pin()
	}
	if version, err := pinnedVersion(s.tool); err != nil || !SameReleaseTag(version, want) {
		return "", " (pinned fallback could not be verified)"
	}
	return path, ""
}

var errPinnedTool = errors.New("cannot verify installed release")

// pinnedVersion asks an installed program for its release once root owns it and the install manifest names its digest once.
func pinnedVersion(tool string) (string, error) {
	path := filepath.Join(DefaultDeskToolsBin, tool)
	if tool == "" || filepath.Base(tool) != tool || in(tool, ".", "..") || TrustedExecutable(path) != nil {
		return "", errPinnedTool
	}
	manifest, err := ReadTrusted(filepath.Join(DefaultDeskToolsBin, "MANIFEST.sha256"))
	if err != nil {
		return "", err
	}
	sum, err := FileSHA256(path)
	if err != nil {
		return "", err
	}
	named, matched := 0, 0
	for line := range strings.SplitSeq(string(manifest), "\n") {
		if hash, name, _ := strings.Cut(line, "  "); name == tool {
			named++
			if hash == sum {
				matched++
			}
		}
	}
	if named != 1 || matched != 1 {
		return "", errPinnedTool
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	cmd.Env = []string{"PATH=" + DeskPath}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	tag := ParseReleaseTagOutput(string(out))
	if !releaseTag.MatchString(tag) {
		return "", errPinnedTool
	}
	return tag, nil
}

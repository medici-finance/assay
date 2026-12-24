package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/board"
	"github.com/medici-finance/assay/rebuild/internal/ownfile"
)

const (
	defaultOverlay  = "/opt/desk-tools/hotfix"
	defaultBin      = "/opt/desk-tools/bin"
	fallbackEnv     = "DESK_HOTFIX_FALLBACK"
	hotfixSource    = "merged-main"
	hotfixManifest  = "hotfix-manifest-v1"
	hotfixMaxTTL    = 7 * 24 * time.Hour
	exitUnverified  = 6
	unstampedReason = "unstamped binary in hotfix overlay"
	tamperedReason  = "hotfix tampered"
)

var (
	pinTagRe      = regexp.MustCompile(`^([a-z][a-z0-9-]*/)?v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	stagingNameRe = regexp.MustCompile(`^\.[A-Za-z0-9_-]+\.staging-[0-9]+$`)
)

// hotfix is a program about to run, seen as a possible hotfix build.
type hotfix struct{ tag, expires, builtAt, exe, overlay, cwd string }

// checkHotfix lets a hotfix build, or any program started from the hotfix directory, run only while it may.
func checkHotfix() {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	} else if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	h := hotfix{tag: statusgenVersion, expires: statusgenHotfixExpires, builtAt: statusgenBuiltAt, exe: exe,
		overlay: envOr("DESK_TOOLS_HOTFIX", defaultOverlay)}
	if _, hot := board.HotfixBase(h.tag); !hot && !h.overlaid(exe) {
		return
	}
	h.cwd, _ = os.Getwd()
	reason := h.refusal(time.Now())
	if reason == "" {
		return
	}
	if pinned := os.Getenv(fallbackEnv); pinned != "" {
		bin := envOr("DESK_TOOLS_BIN", defaultBin)
		if within(pinned, bin) && !h.overlaid(pinned) {
			fmt.Fprintf(os.Stderr, "statusgen NOTICE: hotfix %s refused (%s); running pinned %s\n", orDev(h.tag), reason, pinned)
			env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, fallbackEnv+"=") })
			runPinned(pinned, os.Args[1:], env)
			os.Exit(exitUnverified)
		}
		reason += " (and " + fallbackEnv + " " + pinned + " is not under the pinned dir " + bin + ")"
	}
	fmt.Fprintf(os.Stderr, "statusgen: refusing to run: %s\n", reason)
	os.Exit(exitUnverified)
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func orDev(tag string) string {
	if tag == "" {
		return "dev"
	}
	return tag
}

// within follows links on both sides where it can.
func within(path, dir string) bool {
	if path == "" || dir == "" {
		return false
	}
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	rel, err := filepath.Rel(real(dir), real(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (h hotfix) overlaid(path string) bool {
	return within(path, h.overlay) || within(path, defaultOverlay)
}

func (h hotfix) refusal(now time.Time) string {
	base, hot := board.HotfixBase(h.tag)
	if !hot || strings.TrimSpace(h.expires) == "" {
		return unstampedReason + ": " + h.exe + " carries tag " + orDev(h.tag) + " and no hotfix expiry"
	}
	if reason := h.integrity(); reason != "" {
		return reason
	}
	expires, err := time.Parse(time.RFC3339, h.expires)
	if err != nil {
		return unstampedReason + ": expiry " + h.expires + " is not RFC 3339"
	}
	if !now.Before(expires) {
		return "hotfix expired " + expires.UTC().Format(time.RFC3339)
	}
	if built, err := time.Parse(time.RFC3339, h.builtAt); err != nil || expires.Sub(built) > hotfixMaxTTL {
		return "hotfix exceeds the ruled ceiling (built " + h.builtAt + ", expires " + h.expires + ")"
	}
	pin := pinAbove(h.cwd, runtime.GOOS+"-"+runtime.GOARCH)
	if pin == "" {
		return "hotfix could-not-check: no pin resolves (no statusgen pin line in a .assay-versions above " + h.cwd + ")"
	}
	if base != pin[strings.LastIndexByte(pin, '/')+1:] {
		return "hotfix outlived its pin (built over " + base + ", the statusgen pin is " + pin + ")"
	}
	return ""
}

// pinAbove is the statusgen tag of the nearest .assay-versions at or above dir.
func pinAbove(dir, platform string) string {
	dir, err := filepath.Abs(dir)
	if dir == "" || err != nil {
		return ""
	}
	at := filepath.Join(dir, ".assay-versions")
	for {
		if _, err := os.Stat(at); err == nil {
			break
		}
		if filepath.Dir(dir) == dir {
			return ""
		}
		dir = filepath.Dir(dir)
		at = filepath.Join(dir, ".assay-versions")
	}
	raw, err := os.ReadFile(at)
	if err != nil {
		return ""
	}
	names := []string{"statusgen", "statusgen-" + platform}
	if strings.HasPrefix(platform, "windows-") {
		names = slices.Insert(names, 1, "statusgen-"+platform+".exe")
	}
	for _, name := range names {
		for line := range strings.SplitSeq(string(raw), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), name+" ") {
				continue
			}
			if f := strings.Fields(line); len(f) >= 3 && pinTagRe.MatchString(f[1]) {
				return f[1]
			}
			return ""
		}
	}
	return ""
}

func (h hotfix) integrity() string {
	bin, manifest := filepath.Join(h.overlay, "bin"), filepath.Join(h.overlay, "manifest.json")
	paths := []string{h.overlay, bin, h.exe, manifest}
	// A hotfix being installed is asked for its version before the manifest names it.
	staging := filepath.Dir(h.exe) == bin && stagingNameRe.MatchString(filepath.Base(h.exe))
	if staging {
		paths = paths[:3]
	}
	for _, p := range paths {
		if err := ownfile.OwnedBy(p, 0); errors.Is(err, ownfile.ErrUnverified) {
			return "hotfix could-not-check: file owners unverifiable: " + err.Error()
		} else if err != nil {
			return "hotfix overlay not root-owned: " + err.Error()
		}
	}
	if staging {
		return ""
	}
	tampered := func(format string, a ...any) string { return tamperedReason + ": " + fmt.Sprintf(format, a...) }
	raw, err := os.ReadFile(manifest)
	if err != nil {
		return tampered("%v", err)
	}
	type entry struct {
		Tool       string `json:"tool"`
		SHA256     string `json:"sha256"`
		SourceSHA  string `json:"source_sha"`
		BasePin    string `json:"base_pin"`
		SourceRule string `json:"source_rule"`
	}
	var m struct {
		Schema  string  `json:"schema"`
		Entries []entry `json:"entries"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return tampered("manifest unreadable: %v", err)
	}
	if m.Schema != hotfixManifest {
		return tampered("manifest schema %q, want %q", m.Schema, hotfixManifest)
	}
	i := slices.IndexFunc(m.Entries, func(e entry) bool { return e.Tool == "statusgen" })
	if i < 0 {
		return tampered("%s has no manifest entry", h.exe)
	}
	e := m.Entries[i]
	program, err := os.ReadFile(h.exe)
	if err != nil {
		return tampered("sha256 of %s unreadable: %v", h.exe, err)
	}
	digest := sha256.Sum256(program)
	want := e.BasePin + "+hotfix-"
	if len(e.SourceSHA) >= 12 {
		want += e.SourceSHA[:12]
	}
	switch got := hex.EncodeToString(digest[:]); {
	case got != e.SHA256:
		return tampered("sha256 of %s is %s, manifest says %s", h.exe, got, e.SHA256)
	case want != h.tag:
		return tampered("%s is stamped %s, manifest says %s", h.exe, orDev(h.tag), want)
	case e.SourceRule != hotfixSource:
		return "hotfix source rule not the ruled one: manifest source_rule " + e.SourceRule + ", the ruled rule is " + hotfixSource
	}
	return ""
}

package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Why a role window died before its child started.
//
// The window that ran `cellctl desk` closes with the refusal it printed, so `cellctl up` could
// only say that no lease was taken, or that it was released again. A launch that ends before its
// role child starts therefore leaves its own last error line in the role's cadence directory, and
// up's table shows it. It is what the launch passed to its exit, never a capture of the screen.

// launchDeath is the record of one launch that ended before its role child started.
type launchDeath struct {
	Role string    `json:"role"`
	At   time.Time `json:"at"`
	Line string    `json:"line"`
}

const (
	// launchDeathText bounds the one line in bytes; launchDeathFile is the largest record read.
	launchDeathText = 600
	launchDeathFile = 4 << 10
)

func launchDeathPath(dir string) string { return filepath.Join(dir, "launch-error.json") }

// oneErrorLine is what may leave the window: the first line of s with every credential shape,
// control sequence and character that is not graphic (C1 and bidi among them, which Scrub keeps)
// taken out, cut to launchDeathText. Those characters go before the redaction, so that none can
// split a token it looks for, and the redaction before the cut, so half a token never stays behind.
func oneErrorLine(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r == '\n' || strconv.IsGraphic(r):
			return r
		}
		return -1
	}, deskkit.StripControl(strings.ToValidUTF8(s, "")))
	s = firstOutLine(deskkit.Scrub(s))
	if len(s) <= launchDeathText {
		return s
	}
	cut := launchDeathText
	for !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + " [cut]"
}

// graphicText is s with every character that is not graphic written as its Go escape, as
// deskkit.DisplayPath does for a path: a refusal that names something read from disk cannot move
// the cursor, reorder its line or start another.
func graphicText(s string) string {
	var b strings.Builder
	for len(s) > 0 {
		r, n := utf8.DecodeRuneInString(s)
		if (r == utf8.RuneError && n == 1) || !strconv.IsGraphic(r) {
			q := strconv.QuoteToGraphic(s[:n])
			b.WriteString(q[1 : len(q)-1])
		} else {
			b.WriteString(s[:n])
		}
		s = s[n:]
	}
	return b.String()
}

// noteLaunchDeath records, when the launch is unwinding to a non-zero exit and no role child ever
// started, what that exit said. It is deferred twice: for the whole launch, and again once the role
// lease is taken, so that it runs before the lease is let go and `up` never sees the lease free
// without the record. The first one to run counts. The exit goes on unchanged, and a record that
// cannot be written costs `up` the reason and nothing else.
func (c *Cell) noteLaunchDeath(role string) {
	r := recover()
	if r == nil {
		return
	}
	if ec, ok := r.(exitCode); ok && ec.code != 0 && ec.why != "" && !c.roleChildStarted && !c.launchDeathNoted {
		c.launchDeathNoted = true
		_ = writeLaunchDeath(c.cadenceDir(role), launchDeath{Role: role, At: time.Now().UTC(), Line: oneErrorLine(ec.why)})
		launchDeathWritten()
	}
	panic(r)
}

// launchDeathWritten is the test seam right after the record is written. Production code never
// sets it.
var launchDeathWritten = func() {}

func writeLaunchDeath(dir string, d launchDeath) error {
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".launch-error-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), launchDeathPath(dir))
}

// clearLaunchDeath removes the record of an earlier launch before role's window is opened.
func (c *Cell) clearLaunchDeath(role string) { _ = os.Remove(launchDeathPath(c.cadenceDir(role))) }

// launchDied is the error line of the launch of role that died at or after since, or "" when there
// is none, or none that can be read. The file is not trusted: the line is bounded and redacted
// again.
func (c *Cell) launchDied(role string, since time.Time) string {
	path := launchDeathPath(c.cadenceDir(role))
	if st, err := os.Lstat(path); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, launchDeathFile+1))
	if err != nil || len(b) > launchDeathFile {
		return ""
	}
	var d launchDeath
	if json.Unmarshal(b, &d) != nil || d.Role != role || d.At.Before(since) {
		return ""
	}
	return oneErrorLine(d.Line)
}

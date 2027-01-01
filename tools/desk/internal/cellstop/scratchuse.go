package cellstop

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// EnvScratchID names the managed scratch task a process was started for. cellctl sets it
// on every role child; the value is a random id used once, so a live process that carries
// it descends from that task's desk.
const EnvScratchID = "ASSAY_SCRATCH_ID"

// ScratchUse is what the process table says about managed scratch tasks. It is read-only
// evidence: nothing listed here is ever a reason to signal a process.
type ScratchUse struct {
	// Users are the live processes tied to a task, by its id: it is in their environment
	// (the id itself, or a path such as TMPDIR), their working or root directory, program,
	// an open or mapped file, or a path among their arguments. Whose processes they are does
	// not matter; what can be read of them counts.
	Users map[string][]ScratchUser
	// Hidden counts this user's processes that show neither environment nor files.
	Hidden int
	// Unread counts the processes of other users that show neither.
	Unread int
	// Others are the processes that show no tie to any task, with where they work and
	// what they have open, for a caller that knows where a desk worked.
	Others []ScratchPlace
	// Strays are the hidden processes nothing else explains (hiddenStrays).
	Strays []ScratchUser
}

// ScratchUser is one process. Start is its kernel start identity, "" when unreadable.
type ScratchUser struct {
	PID     int
	Program string
	Start   string
}

// ScratchPlace is a process and the paths it works in or has open.
type ScratchPlace struct {
	ScratchUser
	Paths []string
}

// StartedBefore reports that start identity a is earlier than b, both of this boot. An
// identity that is empty or of another form is before nothing.
func StartedBefore(a, b string) bool {
	as, au, okA := splitStart(a)
	bs, bu, okB := splitStart(b)
	return okA && okB && strings.Contains(a, ".") == strings.Contains(b, ".") && (as < bs || as == bs && au < bu)
}

func splitStart(start string) (whole, part int64, ok bool) {
	head, tail, dotted := strings.Cut(start, ".")
	whole, err := strconv.ParseInt(head, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	if dotted {
		if part, err = strconv.ParseInt(tail, 10, 64); err != nil {
			return 0, 0, false
		}
	}
	return whole, part, true
}

// WallStart reads a macOS start identity ("seconds.microseconds" since the epoch, set by
// the kernel when the process began) as a time. A Linux identity is ticks since boot and
// is not one.
func WallStart(start string) (time.Time, error) {
	s, u, ok := splitStart(start)
	if !ok || !strings.Contains(start, ".") {
		return time.Time{}, fmt.Errorf("start identity %q is not a wall-clock time", start)
	}
	return time.Unix(s, u*1000), nil
}

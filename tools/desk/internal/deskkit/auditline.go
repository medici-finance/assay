package deskkit

import (
	"bytes"
	"encoding/binary"
	"math/bits"
	"strconv"
	"time"
	"unicode/utf8"
)

// auditline.go — reading a ledger line without decoding it.
//
// Nearly every question asked of the ledger is about a few rows out of hundreds of thousands: one
// change, one tool, the last hour. But each of them is refused if ANY line of the ledger is
// malformed, so no line can be skipped unseen. What can be skipped is building the Entry.
// LedgerLine.parse walks a line once, in place: it establishes that encoding/json would accept the
// line as an Entry, and points at the fields a question may select on. Only the rows selected are
// then decoded, by encoding/json as before (SelectEntries).
//
// parse accepts less than encoding/json, and never more. It knows the lines Log writes: one object,
// no white space between tokens, the known fields by their exact names, each at most once, strings,
// a whole number or null for pr, null for headSHA. For anything else it returns false, which is no
// verdict: encoding/json then decodes the line and decides.

// LedgerLine is what a question may select rows by. The slices are only valid during the call they
// are handed to. A field that is absent is nil.
type LedgerLine struct {
	TS, Tool, Verb, Repo, HeadSHA, SessionTag []byte
	PR                                        int
	HasPR                                     bool
}

// OnPR selects the rows about one change or issue, whichever tool wrote them.
func OnPR(repo string, pr int) func(*LedgerLine) bool {
	return func(l *LedgerLine) bool { return l.HasPR && l.PR == pr && string(l.Repo) == repo }
}

// OfTool selects the rows one tool's budget and breaker are counted from.
func OfTool(tool string) func(*LedgerLine) bool {
	want := CanonicalToolKeyOr(tool)
	return func(l *LedgerLine) bool { return CanonicalToolKeyOr(string(l.Tool)) == want }
}

// Before reports that the line is older than t. One whose ts cannot be read is not: whoever reads
// it has to refuse it or pass over it, as it always did.
func (l *LedgerLine) Before(t time.Time) bool {
	ts, err := time.Parse(time.RFC3339, string(l.TS))
	return err == nil && ts.Before(t)
}

// from fills l from a decoded entry, for a line parse did not take.
func (l *LedgerLine) from(e *Entry) {
	*l = LedgerLine{TS: []byte(e.TS), Tool: []byte(e.Tool), Verb: []byte(e.Verb), Repo: []byte(e.Repo),
		SessionTag: []byte(e.SessionTag)}
	if e.HeadSHA != nil {
		l.HeadSHA = []byte(*e.HeadSHA)
	}
	if e.PR != nil {
		l.PR, l.HasPR = *e.PR, true
	}
}

// parse reads line into l. false means only that encoding/json has to decide.
func (l *LedgerLine) parse(line []byte) bool {
	*l = LedgerLine{}
	if len(line) < 2 || line[0] != '{' || line[len(line)-1] != '}' {
		return false
	}
	var seen uint32
	rest := line[1:]
	for {
		if len(rest) == 0 || rest[0] != '"' {
			return false
		}
		end := bytes.IndexByte(rest[1:], '"') + 1
		if end == 0 || end+1 >= len(rest) || rest[end+1] != ':' {
			return false
		}
		key := rest[1:end]
		rest = rest[end+2:]

		var bit uint32
		var field *[]byte // where the value goes, when rows are selected by it
		switch string(key) {
		case "ts":
			bit, field = 1<<0, &l.TS
		case "tool":
			bit, field = 1<<1, &l.Tool
		case "verb":
			bit, field = 1<<2, &l.Verb
		case "argsDigest":
			bit = 1 << 3
		case "bodyDigest":
			bit = 1 << 4
		case "repo":
			bit, field = 1<<5, &l.Repo
		case "pr":
			bit = 1 << 6
		case "headSHA":
			bit, field = 1<<7, &l.HeadSHA
		case "result":
			bit = 1 << 8
		case "detail":
			bit = 1 << 9
		case "sourceSHA":
			bit = 1 << 10
		case "builtAt":
			bit = 1 << 11
		case "sessionTag":
			bit, field = 1<<12, &l.SessionTag
		case "title":
			bit = 1 << 13
		default:
			return false
		}
		if seen&bit != 0 {
			return false
		}
		seen |= bit

		switch {
		case string(key) == "pr" || string(key) == "headSHA" && len(rest) > 0 && rest[0] == 'n':
			n := bytes.IndexAny(rest, ",}")
			if n < 0 {
				return false
			}
			if value := rest[:n]; string(value) != "null" {
				if l.PR, l.HasPR = plainNumber(value); !l.HasPR {
					return false
				}
			}
			rest = rest[n:]
		default:
			n, escaped, ok := jsonString(rest)
			if !ok || escaped && field != nil {
				return false
			}
			if field != nil {
				*field = rest[1 : n-1]
			}
			rest = rest[n:]
		}

		if len(rest) == 0 {
			return false
		}
		if rest[0] == '}' {
			return len(rest) == 1
		}
		if rest[0] != ',' {
			return false
		}
		rest = rest[1:]
	}
}

// plainNumber reads a whole number as encoding/json writes one, short enough to fit an int.
func plainNumber(b []byte) (int, bool) {
	if len(b) == 0 || len(b) > 9 || b[0] == '0' && len(b) > 1 {
		return 0, false
	}
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(string(b))
	return n, err == nil
}

// jsonString measures the JSON string b begins with, quotes included. ok is false when it is not
// one, and for what encoding/json would repair rather than refuse: bytes that are not UTF-8 and
// surrogate escapes.
func jsonString(b []byte) (n int, escaped, ok bool) {
	const (
		ones = 0x0101010101010101
		high = 0x8080808080808080
	)
	if len(b) == 0 || b[0] != '"' {
		return 0, false, false
	}
	i := 1
	for {
		// Eight bytes at a time up to the next one that is a quote, a backslash, a control
		// character or not ASCII. In each test the lowest marked byte is a true one.
		for i+8 <= len(b) {
			w := binary.LittleEndian.Uint64(b[i:])
			quote, slash := w^(ones*'"'), w^(ones*'\\')
			marked := ((quote-ones)&^quote | (slash-ones)&^slash | (w-ones*0x20)&^w | w) & high
			if marked != 0 {
				i += bits.TrailingZeros64(marked) / 8
				break
			}
			i += 8
		}
		if i >= len(b) {
			return 0, false, false
		}
		switch c := b[i]; {
		case c == '"':
			return i + 1, escaped, true
		case c == '\\':
			size := escapeSize(b[i:])
			if size == 0 {
				return 0, false, false
			}
			i, escaped = i+size, true
		case c < 0x20:
			return 0, false, false
		case c < utf8.RuneSelf:
			i++ // one of the last seven bytes
		default:
			char, size := utf8.DecodeRune(b[i:])
			if char == utf8.RuneError && size <= 1 {
				return 0, false, false
			}
			i += size
		}
	}
}

// escapeSize is the length of the escape b begins with, or 0 if it is not a plain one.
func escapeSize(b []byte) int {
	if len(b) < 2 {
		return 0
	}
	switch b[1] {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		return 2
	case 'u':
		if len(b) < 6 {
			return 0
		}
		v, err := strconv.ParseUint(string(b[2:6]), 16, 16)
		if err != nil || v >= 0xd800 && v < 0xe000 {
			return 0
		}
		return 6
	}
	return 0
}

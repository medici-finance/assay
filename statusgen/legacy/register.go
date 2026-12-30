package legacy

import (
	"regexp"
	"strings"
)

// Entry is one entry of a register kept as a single page.
type Entry struct {
	ID, Date, Title, Status, Ack string
	Affects                      []string
}

var entryRe = regexp.MustCompile(`^#{2,3} (([A-Z])-[A-Za-z0-9-]+) — (\d{4}-\d{2}-\d{2}) — (.+)$`)

// Register reads FINDINGS.md (prefix F) or INTAKE.md (prefix I) where no per-entry directory exists.
func Register(text, prefix string) (out []Entry) {
	var cur *Entry
	for l := range strings.SplitSeq(text, "\n") {
		if m := entryRe.FindStringSubmatch(l); m != nil && m[2] == prefix {
			status := "new"
			if prefix == "F" {
				status = "open"
			}
			out = append(out, Entry{ID: m[1], Date: m[3], Title: m[4], Status: status})
			cur = &out[len(out)-1]
			continue
		}
		key, val, ok := strings.Cut(l, ":")
		if cur == nil || !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch key {
		case "Affects":
			for _, a := range strings.Split(val, ",") {
				if a = strings.TrimSpace(a); a != "" {
					cur.Affects = append(cur.Affects, a)
				}
			}
		case "Ack":
			cur.Ack = val
		case "Resolved":
			if w, _, _ := strings.Cut(val, " "); w == "yes" || w == "true" {
				cur.Status = "resolved"
			}
		}
		if prefix == "I" && strings.EqualFold(strings.TrimSpace(key), "disposition") && val != "" {
			cur.Status = val
		}
	}
	return out
}

package board

import (
	"fmt"
	"strings"
	"time"
)

// text reads a scalar from decoded frontmatter; a YAML date reads back as the day it was written as.
func text(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case time.Time:
		return x.Format(time.DateOnly)
	}
	return fmt.Sprint(v)
}

func texts(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, len(x))
		for i := range x {
			out[i] = text(x[i])
		}
		return out
	}
	return nil
}

func day(s string) (time.Time, bool) {
	t, err := time.Parse(time.DateOnly, s)
	return t, err == nil
}

// daysBetween counts whole days, never negative.
func daysBetween(from, to time.Time) int { return max(0, int(to.Sub(from).Hours()/24)) }

// age is the short form the tables print.
func age(d time.Duration) string {
	switch {
	case d < time.Hour:
		return "<1h"
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

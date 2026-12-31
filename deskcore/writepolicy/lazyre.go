package writepolicy

import "regexp"

// lazyRe is a pattern compiled on first use. The clearing's patterns are declared with
// it because the hook starts before every tool call and most calls never reach them.
// The slot holds the compiled pattern and is its own lock: this package imports no sync
// (deskcore/archtest).
type lazyRe struct {
	src  string
	slot chan *regexp.Regexp
}

func forgeRe(s string) *lazyRe {
	l := &lazyRe{src: s, slot: make(chan *regexp.Regexp, 1)}
	l.slot <- nil
	return l
}

func (l *lazyRe) std() *regexp.Regexp {
	re := <-l.slot
	if re == nil {
		re = regexp.MustCompile(l.src)
	}
	l.slot <- re
	return re
}

func (l *lazyRe) MatchString(s string) bool            { return l.std().MatchString(s) }
func (l *lazyRe) FindStringSubmatch(s string) []string { return l.std().FindStringSubmatch(s) }
func (l *lazyRe) FindStringSubmatchIndex(s string) []int {
	return l.std().FindStringSubmatchIndex(s)
}
func (l *lazyRe) FindAllStringSubmatch(s string, n int) [][]string {
	return l.std().FindAllStringSubmatch(s, n)
}
func (l *lazyRe) FindAllStringSubmatchIndex(s string, n int) [][]int {
	return l.std().FindAllStringSubmatchIndex(s, n)
}

package writepolicy

import (
	"regexp"
	"sync"
)

// lazyRe is a pattern compiled on first use. The clearing's patterns are declared with
// it because the hook starts before every tool call and most calls never reach them.
type lazyRe struct {
	src  string
	once sync.Once
	re   *regexp.Regexp
}

func forgeRe(s string) *lazyRe { return &lazyRe{src: s} }

func (l *lazyRe) std() *regexp.Regexp {
	l.once.Do(func() { l.re = regexp.MustCompile(l.src) })
	return l.re
}

func (l *lazyRe) MatchString(s string) bool              { return l.std().MatchString(s) }
func (l *lazyRe) FindString(s string) string             { return l.std().FindString(s) }
func (l *lazyRe) FindStringSubmatch(s string) []string   { return l.std().FindStringSubmatch(s) }
func (l *lazyRe) FindStringSubmatchIndex(s string) []int { return l.std().FindStringSubmatchIndex(s) }
func (l *lazyRe) FindAllStringSubmatch(s string, n int) [][]string {
	return l.std().FindAllStringSubmatch(s, n)
}
func (l *lazyRe) FindAllStringSubmatchIndex(s string, n int) [][]int {
	return l.std().FindAllStringSubmatchIndex(s, n)
}

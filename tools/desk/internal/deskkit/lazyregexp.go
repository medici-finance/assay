package deskkit

import (
	"os"
	"regexp"
	"strings"
	"sync"
)

// lazyRegexp declares a package-level pattern that is compiled on first use, not at process
// start. This package declares about 300 patterns and every desk command links it. Compiled at
// start they cost about ten milliseconds of every run of every command, including the ones that
// match none of them, and writeguard runs before every agent tool call.
//
// The only observable difference from regexp.MustCompile is WHEN a malformed pattern panics. In
// a test binary the pattern is still compiled at once, so a malformed one still fails this
// package's tests at start; it cannot wait for its first match in production. (The standard
// library's internal/lazyregexp makes the same choice.)
//
// Use it for package-level variables. Inside a function, regexp.MustCompile is already lazy.
func lazyRegexp(expr string) *lazyPattern {
	p := &lazyPattern{expr: expr}
	if compileAtStart {
		p.std()
	}
	return p
}

// compileAtStart is set in a test binary. Package initialisation orders it before every
// variable that calls lazyRegexp.
var compileAtStart = len(os.Args) > 0 && strings.HasSuffix(strings.TrimSuffix(os.Args[0], ".exe"), ".test")

// lazyPattern is a pattern compiled on first use. It is safe for concurrent use.
type lazyPattern struct {
	expr string
	once sync.Once
	re   *regexp.Regexp
}

func (p *lazyPattern) std() *regexp.Regexp {
	p.once.Do(func() { p.re = regexp.MustCompile(p.expr) })
	return p.re
}

// matcher is a pattern compiled at once (*regexp.Regexp) or on first use (*lazyPattern).
type matcher interface {
	String() string
	MatchString(s string) bool
	FindString(s string) string
	FindStringIndex(s string) []int
	FindStringSubmatch(s string) []string
	FindStringSubmatchIndex(s string) []int
	FindAllString(s string, n int) []string
	FindAllStringIndex(s string, n int) [][]int
	FindAllStringSubmatch(s string, n int) [][]string
	FindAllStringSubmatchIndex(s string, n int) [][]int
	ReplaceAllString(src, repl string) string
	ReplaceAllStringFunc(src string, repl func(string) string) string
	Split(s string, n int) []string
}

// The methods below are the standard library's, on the compiled pattern.

func (p *lazyPattern) String() string                       { return p.std().String() }
func (p *lazyPattern) MatchString(s string) bool            { return p.std().MatchString(s) }
func (p *lazyPattern) FindString(s string) string           { return p.std().FindString(s) }
func (p *lazyPattern) FindStringIndex(s string) []int       { return p.std().FindStringIndex(s) }
func (p *lazyPattern) FindStringSubmatch(s string) []string { return p.std().FindStringSubmatch(s) }
func (p *lazyPattern) FindStringSubmatchIndex(s string) []int {
	return p.std().FindStringSubmatchIndex(s)
}
func (p *lazyPattern) FindAllString(s string, n int) []string { return p.std().FindAllString(s, n) }
func (p *lazyPattern) FindAllStringIndex(s string, n int) [][]int {
	return p.std().FindAllStringIndex(s, n)
}
func (p *lazyPattern) FindAllStringSubmatch(s string, n int) [][]string {
	return p.std().FindAllStringSubmatch(s, n)
}
func (p *lazyPattern) FindAllStringSubmatchIndex(s string, n int) [][]int {
	return p.std().FindAllStringSubmatchIndex(s, n)
}
func (p *lazyPattern) ReplaceAllString(src, repl string) string {
	return p.std().ReplaceAllString(src, repl)
}
func (p *lazyPattern) ReplaceAllStringFunc(src string, repl func(string) string) string {
	return p.std().ReplaceAllStringFunc(src, repl)
}
func (p *lazyPattern) Split(s string, n int) []string { return p.std().Split(s, n) }

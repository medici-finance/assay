// Package author plans what an author asks for: a new brief, and the checks to make before a
// change is proposed. It returns the files to write and never writes one.
package author

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/tree"
)

// OpenPR is an open pull request as far as brief numbers need it.
type OpenPR struct {
	Number int
	Fork   bool // its branch is in another repository
	Files  []string
	More   int // files the read did not return
}

const maxNum = 9999

// numKey splits a brief number: 07 and 7 are one number, 12a is another one than 12.
func numKey(s string) (n int, letter string, ok bool) {
	d := strings.TrimRight(s, "abcdefghijklmnopqrstuvwxyz")
	n, err := strconv.Atoi(d)
	return n, s[len(d):], err == nil && n >= 0 && n <= maxNum && len(s)-len(d) <= 1 && d[0] != '+'
}

// fileNum is the number in the name brief-NN[-slug].md, or "".
func fileNum(name string) string {
	s, ok := strings.CutPrefix(name, "brief-")
	s, md := strings.CutSuffix(s, ".md")
	num, _, _ := strings.Cut(s, "-")
	if !ok || !md {
		return ""
	}
	return num
}

// numbers says who holds each number of one stream.
type numbers map[string][]string

func (n numbers) hold(num, who string) bool {
	v, letter, ok := numKey(num)
	if k := strconv.Itoa(v) + letter; ok && !slices.Contains(n[k], who) {
		n[k] = append(n[k], who)
	}
	return ok
}

func (n numbers) top() (top int) {
	for k := range n {
		v, _, _ := numKey(k)
		top = max(top, v)
	}
	return top
}

// local collects the numbers this tree uses: files, and rows whose file is missing.
func local(s *tree.Stream) numbers {
	n := numbers{}
	for _, b := range s.Briefs {
		if !b.Placeholder {
			n.hold(b.ID.Num(), cmp.Or(b.Path, "the README table"))
		}
	}
	return n
}

// allot answers with the number asked for if nobody holds it, or with the next free one.
func allot(s *tree.Stream, want string, open []OpenPR, p *tree.Plan) (string, error) {
	here, there := local(s), numbers{}
	var cut, past []string
	forks := 0
	for _, pr := range open {
		who := "#" + strconv.Itoa(pr.Number)
		if pr.Fork {
			forks++
			continue
		}
		for _, f := range pr.Files {
			if num := fileNum(path.Base(f)); path.Dir(f) == s.Path && num != "" && !there.hold(num, who) {
				past = append(past, num+" in "+who)
			}
		}
		if pr.More > 0 {
			cut = append(cut, fmt.Sprintf("%s (%d files not listed)", who, pr.More))
		}
	}
	if forks > 0 {
		p.Warn("%d open pull requests from forks were not counted: lint finds a number that two briefs share.", forks)
	}
	if past != nil {
		p.Warn("these are no numbers this tool gives out and were ignored: %s.", strings.Join(past, ", "))
	}
	if cut != nil {
		p.Warn("could-not-check: not every file of %s was read, so a number held only there may be missed.", strings.Join(cut, ", "))
	}
	if want = strings.TrimSpace(want); want != "" {
		n, letter, ok := numKey(want)
		if !ok {
			return "", fmt.Errorf("%q is not a brief number: use 07 or 12a, up to %d", want, maxNum)
		}
		if len(want)-len(letter) == 1 {
			want = "0" + want
		}
		k := strconv.Itoa(n) + letter
		if who := append(here[k], there[k]...); who != nil {
			return "", fmt.Errorf("number %s is taken by %s: pick a free one, or leave the number out", want, strings.Join(who, ", "))
		}
		return want, nil
	}
	top := here.top()
	if t := there.top(); t > top {
		p.Warn("numbered past %d, which only open pull requests hold.", t)
		top = t
	}
	if top >= maxNum {
		return "", fmt.Errorf("number %d is taken and no higher one is given out: pick a free lower number", top)
	}
	return fmt.Sprintf("%02d", top+1), nil
}

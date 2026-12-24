package board

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// localPull is a change between two commits of this repository. Only its own objects are read, so a missing one is
// an error and never a fetch.
type localPull struct {
	repo       *git.Repo
	base, head string
	markers    map[string]bool
}

func (l *localPull) marked(marker string) bool {
	has, known := l.markers[marker]
	if !known {
		has = l.repo.Has(l.head, marker)
		l.markers[marker] = has
	}
	return has
}

// PreviewStamps is `statusgen preview-stamps`: which stamps the branch adds that `--corroborate` will ask about. It
// looks up no approval and gives none.
func PreviewStamps(args []string, stdout, stderr io.Writer) int {
	flags := verbFlags("preview-stamps", stderr)
	root := flags.String("root", ".", "checkout root")
	base := flags.String("base-ref", remoteMain, "exact local ref for the intended PR base")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, format+"\n", a...)
		return 2
	}
	if flags.NArg() != 0 {
		return fail("usage: statusgen preview-stamps [--root DIR] [--base-ref refs/remotes/origin/main]")
	}
	top, err := kit.Toplevel(*root)
	if err != nil {
		return fail("preview-stamps: could not resolve checkout root: %v", err)
	}
	repo, err := git.Open(top)
	if err != nil {
		return fail("preview-stamps: could not open local object database: %v", err)
	}
	if !strings.HasPrefix(*base, "refs/") || plumbing.ReferenceName(*base).Validate() != nil {
		return fail("preview-stamps: invalid fully qualified base ref %q", *base)
	}
	baseID, err := repo.LocalRef(*base)
	if err != nil {
		return fail("preview-stamps: could not read exact local ref %q", *base)
	}
	head, err := repo.Head()
	if err != nil {
		return fail("preview-stamps: could not resolve local HEAD: %v", err)
	}
	from, err := repo.MergeBase(baseID, head)
	if err != nil {
		return fail("preview-stamps: could not resolve the local merge base: %v", err)
	}
	diff, err := repo.Diff(from, head, 3)
	if err != nil {
		return fail("preview-stamps: could not read the local diff: %v", err)
	}
	files, number := splitDiff(diff)
	p := &pullRequest{v: NewView(top, LoadConfig(false), Options{}), files: files, local: &localPull{repo, from, head, map[string]bool{}}}
	stamps, _ := p.claims()
	p.markOld(stamps)
	fmt.Fprintf(stdout, "Base %s (merge base %s) to committed HEAD %s. Commit staged, unstaged and new files to include them.\n", *base, from, head)
	claims := 0
	for _, s := range stamps {
		if s.old {
			continue
		}
		claims++
		if len(s.lines) == 0 {
			fmt.Fprintf(stdout, "%s (decided-by): human:%s needs corroboration\n", s.file, s.name)
		}
		for _, at := range s.lines {
			fmt.Fprintf(stdout, "%s:%d: human:%s needs corroboration\n", s.file, number[s.file][at], s.name)
		}
	}
	fmt.Fprintf(stdout, "%d claim(s) for online corroboration. PR approvals and other CI gates are checked separately.\n", claims)
	if claims != 0 {
		return 1
	}
	return 0
}

var hunkSizeRe = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// splitDiff cuts a unified diff into its files. number is, for each file, the new line that each line of its patch is.
func splitDiff(diff string) (files []pullFile, number map[string][]int) {
	number = map[string][]int{}
	var body []string
	var at []int
	var name string
	end := func() {
		if name != "" {
			files, number[name] = append(files, pullFile{Name: name, Patch: strings.Join(body, "\n")}), at
		}
		name, body, at = "", nil, nil
	}
	size := func(s string) int {
		if s == "" {
			return 1
		}
		n, _ := strconv.Atoi(s)
		return n
	}
	was, is, next := 0, 0, 0 // lines the hunk still has on either side
	for line := range strings.SplitSeq(diff, "\n") {
		here := next
		if m := hunkSizeRe.FindStringSubmatch(line); m != nil {
			next, _ = strconv.Atoi(m[2])
			was, is = size(m[1]), size(m[3])
		} else if was <= 0 && is <= 0 {
			if to, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "+++ "); ok {
				end()
				name = strings.TrimPrefix(to, "b/")
				continue
			}
			if strings.HasPrefix(line, "diff --git ") {
				end()
			}
		} else {
			switch line[:min(1, len(line))] {
			case "+":
				next, is = next+1, is-1
			case "-":
				was--
			case " ":
				next, was, is = next+1, was-1, is-1
			}
		}
		body, at = append(body, line), append(at, here)
	}
	end()
	return files, number
}

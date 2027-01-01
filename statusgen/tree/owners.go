package tree

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"io"
	"strings"
)

// LineOwner names the commit that last put exactly this line into a brief file, a stream README or the
// shared log of outcomes.
// nil means that no commit did: the line is not committed, or a merge wrote it. The first call reads
// the patches of every such file at once; a tree nobody asks pays nothing.
func (t *Tree) LineOwner(path, line string) (*Commit, error) {
	own, err := t.owners()
	if err != nil {
		return nil, err
	}
	if all := own.wrote[path][line]; len(all) > 0 {
		return all[0], nil
	}
	return nil, nil
}

// lineHistory names, by file and line, the commits that wrote the line and those that took it out, the
// newest first. A file goes by the name it has today; now has that for its older ones.
type lineHistory struct {
	wrote, gone map[string]map[string][]*Commit
	now         map[string]string
}

func (t *Tree) lineOwners(ctx context.Context, rev string) (*lineHistory, error) {
	var h *lineHistory
	err := gitRead(ctx, t.Root, nil, func(p io.Reader) (err error) {
		h, err = t.Git.lines(p)
		return err
	}, "log", "-p", "-U0", "-M", "--relative", "--no-color", "--no-ext-diff", "--no-textconv", "--format=%x01%H",
		cmp.Or(rev, "HEAD"), "--", streamsDir+"/*/brief-*.md", streamsDir+"/*/README.md", archiveDir+"/*/brief-*.md", archiveDir+"/*/README.md", outcomeLog)
	if err != nil {
		t.failed.note("who wrote each line", err)
		return nil, err
	}
	return h, nil
}

func (g *Git) lines(p io.Reader) (*lineHistory, error) {
	own, gone := map[string]map[string][]*Commit{}, map[string]map[string][]*Commit{}
	now := map[string]string{} // older name → what the file is called today
	name := func(b []byte) string {
		s := string(b)
		return cmp.Or(now[s], s)
	}
	var c *Commit
	var cur, out map[string][]*Commit
	var from string
	left, taken := 0, 0 // lines still to come in this hunk, so content never reads as a header
	of := func(m map[string]map[string][]*Commit, f string) map[string][]*Commit {
		if m[f] == nil {
			m[f] = map[string][]*Commit{}
		}
		return m[f]
	}
	sc := bufio.NewScanner(bufio.NewReaderSize(p, 1<<20))
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	for sc.Scan() {
		b := sc.Bytes()
		switch {
		case taken > 0 && len(b) > 0 && b[0] == '-':
			taken--
			if l := string(b[1:]); out != nil && c != nil {
				out[l] = append(out[l], c)
			}
		case left > 0 && len(b) > 0 && b[0] == '+':
			left--
			if l := string(b[1:]); cur != nil && c != nil {
				cur[l] = append(cur[l], c)
			}
		case left > 0 || taken > 0: // "\ No newline"
		case bytes.HasPrefix(b, []byte("@@ ")):
			taken, left = hunkSize(string(b), " -"), hunkSize(string(b), " +")
		case len(b) > 0 && b[0] == 1:
			c = g.ByHash[string(b[1:])]
		case bytes.HasPrefix(b, []byte("rename from ")):
			from = string(b[len("rename from "):])
		case bytes.HasPrefix(b, []byte("rename to ")):
			now[from] = name(b[len("rename to "):])
		case bytes.HasPrefix(b, []byte("+++ b/")):
			cur = of(own, name(bytes.TrimSuffix(b[len("+++ b/"):], []byte("\t"))))
		case bytes.HasPrefix(b, []byte("diff --git ")):
			cur, out = nil, nil
		case bytes.HasPrefix(b, []byte("--- a/")):
			out = of(gone, name(bytes.TrimSuffix(b[len("--- a/"):], []byte("\t"))))
		case bytes.HasPrefix(b, []byte("+++ /dev/null")):
			cur = nil
		}
	}
	return &lineHistory{own, gone, now}, sc.Err()
}

// hunkSize reads one line count of "@@ -a,b +c,d @@", the one behind side.
func hunkSize(h, side string) int {
	_, h, _ = strings.Cut(h, side)
	h, _, _ = strings.Cut(h, " ")
	if _, n, ok := strings.Cut(h, ","); ok {
		return atoi(n)
	}
	return 1
}

package tree

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"strings"
)

// LineOwner names the commit that last put exactly this line into a brief file or a stream README.
// nil means that no commit did: the line is not committed, or a merge wrote it. The first call reads
// the patches of every such file at once; a tree nobody asks pays nothing.
func (t *Tree) LineOwner(path, line string) (*Commit, error) {
	own, err := t.owners()
	if err != nil {
		return nil, err
	}
	return own[path][line], nil
}

func (g *Git) lineOwners(ctx context.Context, root, rev string) (map[string]map[string]*Commit, error) {
	cmd := GitCmd(ctx, root, "log", "-p", "-U0", "-M", "--relative", "--no-color", "--no-ext-diff", "--no-textconv", "--format=%x01%H",
		cmp.Or(rev, "HEAD"), "--", streamsDir+"/*/brief-*.md", streamsDir+"/*/README.md", archiveDir+"/*/brief-*.md", archiveDir+"/*/README.md")
	p, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	own := map[string]map[string]*Commit{}
	now := map[string]string{} // older name → what the file is called today
	name := func(b []byte) string {
		s := string(b)
		return cmp.Or(now[s], s)
	}
	var c *Commit
	var cur map[string]*Commit
	var from string
	left := 0 // added lines still to come in this hunk, so content never reads as a header
	sc := bufio.NewScanner(bufio.NewReaderSize(p, 1<<20))
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	for sc.Scan() {
		b := sc.Bytes()
		switch {
		case left > 0 && len(b) > 0 && b[0] == '+':
			left--
			if l := string(b[1:]); cur != nil && cur[l] == nil {
				cur[l] = c
			}
		case left > 0: // "-" lines of the hunk, and "\ No newline"
		case bytes.HasPrefix(b, []byte("@@ ")):
			left = hunkAdds(string(b))
		case len(b) > 0 && b[0] == 1:
			c, cur = g.ByHash[string(b[1:])], nil
		case bytes.HasPrefix(b, []byte("rename from ")):
			from = string(b[len("rename from "):])
		case bytes.HasPrefix(b, []byte("rename to ")):
			now[from] = name(b[len("rename to "):])
		case bytes.HasPrefix(b, []byte("+++ b/")):
			f := name(bytes.TrimSuffix(b[len("+++ b/"):], []byte("\t")))
			if cur = own[f]; cur == nil {
				cur = map[string]*Commit{}
				own[f] = cur
			}
		case bytes.HasPrefix(b, []byte("+++ /dev/null")):
			cur = nil
		}
	}
	if err := cmp.Or(sc.Err(), cmd.Wait()); err != nil {
		return nil, err
	}
	return own, nil
}

// hunkAdds reads the added-line count of "@@ -a,b +c,d @@".
func hunkAdds(h string) int {
	_, h, _ = strings.Cut(h, " +")
	h, _, _ = strings.Cut(h, " ")
	if _, n, ok := strings.Cut(h, ","); ok {
		return atoi(n)
	}
	return 1
}

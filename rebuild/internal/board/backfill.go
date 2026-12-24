package board

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

const backfilled = "backfill"

// Backfill rebuilds the status history from before it was recorded: every commit of every stream README is replayed,
// and the changes the log does not have are put in front of it.
func Backfill(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("backfill", stderr)
	root := fs.String("root", ".", "repository root whose docs/streams/*/README.md history to replay")
	dryRun := fs.Bool("dry-run", false, "compute and report the reconstructed rows without writing the log")
	if fs.Parse(args) != nil {
		return 2
	}
	v := NewView(*root, nil, Options{})
	defer v.git.close()
	unread := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "could-not-check: "+format+"\n", a...)
		return 2
	}
	if v.hasNoGitDir() {
		return unread("%s has no .git — backfill replays git history and has none to read", *root)
	}
	known, err := v.statusMoves()
	if err != nil {
		return unread("reading existing history: %v", err)
	}
	moves, skipped, streams, err := v.replayBoards()
	if err != nil {
		return unread("%v", err)
	}
	type change struct{ brief, to, sha string }
	seen := map[change]bool{}
	for _, e := range known {
		seen[change{e.Brief, e.To, e.SHA}] = true
	}
	var fresh []historyEvent
	for _, e := range moves {
		if k := (change{e.Brief, e.To, e.SHA}); !seen[k] {
			seen[k] = true
			fresh = append(fresh, e)
		}
	}
	slices.SortStableFunc(fresh, func(a, b historyEvent) int {
		return cmp.Or(strings.Compare(a.TS, b.TS), strings.Compare(a.Brief, b.Brief), strings.Compare(a.To, b.To))
	})
	fmt.Fprintf(stdout, "backfill: %d stream README(s) replayed, %d reconstructed transition(s), %d new after idempotent filter", streams, len(moves), len(fresh))
	if skipped > 0 {
		fmt.Fprintf(stdout, ", %d snapshot(s) skipped (unparseable table at that commit)", skipped)
	}
	fmt.Fprintln(stdout)
	if len(fresh) == 0 {
		fmt.Fprintln(stdout, "backfill: nothing new — log unchanged (idempotent no-op)")
		return 0
	}
	fmt.Fprintf(stdout, "backfill: recovered date range %s .. %s\n", fresh[0].TS, fresh[len(fresh)-1].TS)
	if *dryRun {
		fmt.Fprintf(stdout, "backfill: --dry-run — %d row(s) NOT written\n", len(fresh))
		return 0
	}
	at := v.path(historyFile)
	if err := prependMoves(at, fresh); err != nil {
		fmt.Fprintf(stderr, "backfill: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "backfill: prepended %d reconstructed transition(s) to %s\n", len(fresh), at)
	return 0
}

func prependMoves(at string, fresh []historyEvent) error {
	was, err := os.ReadFile(at)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading %s: %v", at, err)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for _, e := range fresh {
		if err := enc.Encode(e); err != nil {
			return fmt.Errorf("encoding row: %v", err)
		}
	}
	buf.Write(was)
	for line := range bytes.SplitSeq(buf.Bytes(), []byte("\n")) {
		if err := refuseHumanAct(line); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(at, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("writing %s: %v", at, err)
	}
	return nil
}

type pathCommit struct {
	sha  string
	when time.Time
}

// commitsOf are the commits that changed a path, oldest first.
func (v *View) commitsOf(rel string, options ...string) (out []pathCommit, err error) {
	log, err := v.git.run(append(append([]string{"log", "--reverse", "--format=%H %ct"}, options...), "--", rel)...)
	if err != nil {
		return nil, fmt.Errorf("git log for %s: %w", rel, err)
	}
	for line := range strings.SplitSeq(log, "\n") {
		sha, at, _ := strings.Cut(line, " ")
		if unix, err := strconv.ParseInt(at, 10, 64); err == nil {
			out = append(out, pathCommit{sha, time.Unix(unix, 0).UTC()})
		}
	}
	return out, nil
}

// boardThen is a stream's table as one commit had it; not ok when it had none that can be read.
func boardThen(raw []byte, dir string) (stream string, rows []Brief, ok bool) {
	stream, rows, ok = boardRows(string(raw))
	return cmp.Or(strings.TrimSpace(stream), dir), rows, ok && len(rows) > 0
}

func (v *View) replayBoards() (moves []historyEvent, skipped, streams int, err error) {
	dir := v.path("docs/streams")
	entries, err := v.readDir(dir)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("reading %s: %w", dir, err)
	}
	last := map[string]string{}
	for _, e := range entries {
		rel := "docs/streams/" + e.Name() + "/README.md"
		if !e.IsDir() || briefdoc.ReservedRegisterNames[e.Name()] || !exists(v.path(rel)) {
			continue
		}
		commits, err := v.commitsOf(rel)
		if err != nil {
			return nil, 0, 0, err
		}
		if len(commits) > 0 {
			streams++
		}
		for _, c := range commits {
			raw, err := v.git.show(c.sha, rel)
			if err != nil {
				continue
			}
			name, rows, ok := boardThen(raw, e.Name())
			if !ok {
				skipped++
				continue
			}
			for _, b := range rows {
				id := name + "/" + b.Num
				if from, had := last[id]; !had || from != b.Status {
					moves = append(moves, historyEvent{TS: c.when.Format(time.RFC3339), Brief: id, From: from, To: b.Status, SHA: c.sha, Source: backfilled})
				}
			}
			for _, b := range rows {
				last[name+"/"+b.Num] = b.Status
			}
		}
	}
	return moves, skipped, streams, nil
}

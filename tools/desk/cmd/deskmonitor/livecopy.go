package main

// livecopy.go — `deskmonitor inbound --live-copy PATH`, the opt-in read of open issues from the
// local live copy server (forgeserve) instead of the forge.
//
// Without the flag nothing here runs. With it, only the repositories the file names are read from
// the server; every other repository keeps its direct read. For a named repository the server is
// the ONLY source: any failure is a FAILED read — MONITOR-DEGRADED, baseline retained — and never
// a direct read, because a server outage that sent every desk back to the forge would cost more
// calls than having no server. A failed read of the copy never stops the cycle as a tripped limit
// does: the limit is the server's, and the remaining repositories are read under this caller's own.

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/livecopy"
)

const liveCopyFlag = "--live-copy"

// liveCopyRun is one invocation's live copy reader and where it reports the copy's age. The zero
// value reads nothing from a copy.
type liveCopyRun struct {
	reader *livecopy.Reader
	notes  io.Writer
}

// liveCopy is the running cycle's reader; a cycle installs it before its first read.
var liveCopy liveCopyRun

// splitLiveCopy pulls `--live-copy PATH` out of args and loads the file it names. A named file that
// cannot be used is a precondition failure, never a quiet return to direct reads.
func splitLiveCopy(args []string, notes io.Writer) (liveCopyRun, []string, error) {
	path, rest := "", []string(nil)
	for i := 0; i < len(args); i++ {
		if args[i] != liveCopyFlag {
			rest = append(rest, args[i])
			if args[i] == tokenFileFlag && i+1 < len(args) {
				i++
				rest = append(rest, args[i])
			}
			continue
		}
		if i+1 >= len(args) || args[i+1] == "" {
			return liveCopyRun{}, nil, precondition("--live-copy needs a value (an absolute path)")
		}
		if path != "" {
			return liveCopyRun{}, nil, precondition("--live-copy given twice")
		}
		i++
		path = args[i]
	}
	if path == "" {
		return liveCopyRun{}, rest, nil
	}
	reader, err := livecopy.Load(path)
	if err != nil {
		return liveCopyRun{}, nil, precondition("--live-copy: %v", err)
	}
	return liveCopyRun{reader: reader, notes: notes}, rest, nil
}

// keys renders the copy's open issues as fetchIssueKeys renders a direct read, and says on stderr
// how old the answer is. stdout is the contract scanloop reads, so it carries nothing extra.
func (l liveCopyRun) keys(repo string) ([]string, error) {
	got, err := l.reader.OpenIssues(context.Background(), repo)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(got.Issues))
	for _, is := range got.Issues {
		keys = append(keys, issueKey(repo, is.Number, is.UpdatedAt))
	}
	_, _ = fmt.Fprintf(l.notes, "deskmonitor inbound: %s read from the live copy: complete, observed %s ago, last checked for deleted or moved issues %s ago\n",
		repo, time.Since(got.ObservedAt).Round(time.Second), time.Since(got.InventoryAt).Round(time.Second))
	return keys, nil
}

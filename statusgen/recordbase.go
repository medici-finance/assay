package main

import (
	"os"
	"path/filepath"
)

// Which brief files are historical records: the one construction of the notice
// report's record index, shared by every lint run and the --diff-base parent.

// recordBaseUnresolved is the --record-base value for a --diff-base whose
// merge-base did not resolve. It is not an object id, so the lookup fails.
const recordBaseUnresolved = "unresolved"

// lintRecordBase is --record-base; "" means the merge-base with origin/main.
var lintRecordBase string

// recordIndexFor builds the standing of every brief file. A record is historical
// only when its row was closed at the base AND the file continues one the base
// had under the same stream and number: an added brief that reuses a closed
// row's number is not that record. A lookup that fails makes nothing historical.
func recordIndexFor(root string, streams []*Stream, rev string) *recordIndex {
	var closed map[string]bool
	var ok bool
	base := rev
	if rev == "" {
		closed, ok = closedAtBase(root, streams)
		if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
			base = mergeBaseExact(root, remoteMainRef)
		}
	} else {
		closed, ok = closedAtCommit(root, streams, rev)
	}
	var changed map[string]string
	if ok && base != "" {
		var err error
		if changed, err = productionChangedBriefs(root, base); err != nil {
			ok = false
		}
	}
	idx := buildRecordIndex(streams, closed, ok)
	for head, was := range changed {
		if continuesRecord(head, was) {
			continue
		}
		key := recordKeyOfPath(head)
		if info, found := idx.byKey[key]; found {
			info.Pre = false
			idx.byKey[key] = info
		}
	}
	return idx
}

// continuesRecord reports whether the head brief path is the same record as the
// base path the changed-brief listing paired it with ("" when added). A slug
// rename keeps stream and number; anything else is a different record.
func continuesRecord(head, was string) bool {
	if was == "" {
		return false
	}
	headID, _, headOK := expectedBriefID(head)
	wasID, _, wasOK := expectedBriefID(was)
	return head == was || (headOK && wasOK && headID == wasID)
}

// recordKeyOfPath is a brief path's key in recordIndex.byKey.
func recordKeyOfPath(p string) string {
	p = filepath.FromSlash(p)
	return filepath.Base(filepath.Dir(p)) + "/" + filepath.Base(p)
}

// productionHistoricalBriefs names the records the head lint summarised as
// historical against baseSHA. With --all it summarised none.
func productionHistoricalBriefs(root, baseSHA string) (map[string]bool, error) {
	if lintDetailAll {
		return nil, nil
	}
	streams, _, err := loadStreams(root)
	if err != nil {
		return nil, err
	}
	historical := map[string]bool{}
	for key, info := range recordIndexFor(root, streams, baseSHA).byKey {
		if isClosedStatus(info.Status) && info.Pre {
			historical[key] = true
		}
	}
	return historical, nil
}

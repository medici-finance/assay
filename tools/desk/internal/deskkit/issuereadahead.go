package deskkit

import "maps"

// The read-ahead of a caller that goes through many issues of one repository in order. It gives only
// whole answers. An issue that is missing from an answer is one that the caller still has to read by
// that issue's own read, whose answer or error is then about that issue alone. Each function also says
// whether to go on: false when the forge answered nothing, so asking for more ahead is no use. An error
// is the refusal of a limit that single reads would meet as well. The caller then reads nothing more, not
// even by single reads: those are many times the requests that were just refused. The forge can say so
// with HTTP 403 or 429, or in an answer with HTTP 200 (forgeLimit).

const (
	issueReadAheadMisses  = 15 // shared queries without an answer, among others with one
	issueReadAheadSilence = 7  // and before the first answer: 50, 25 and 12 issues at a time
)

// ReadAheadIssueTrust is IssueTrustEvents of at most ItemBatchSize issues.
func ReadAheadIssueTrust(f Forge, repo ForgeRepo, numbers []int) (map[int]*TrustPayload, bool, error) {
	return readAheadItems(f, repo, ItemIssueTrust, numbers, anyLimit, func(_ int, r ItemRead) *TrustPayload { return r.Trust })
}

// ReadAheadIssueLabels is IssueLabelHistory of at most BatchSize(ItemLabelMarks) issues, without Via. The forge
// gives a shared query the name that a label has today. An issue with a label that was changed since
// one of its events is therefore missing here, and so is one with more events than one page holds. So is
// one whose timeline may be too long for IssueLabelHistory, which then says that it is incomplete, or
// whose answer does not say how long it is, and one whose events do not prove themselves against
// carried, the labels that the issue has (labelscut.go). NoteLabelsAlone counts each of these.
//
// An allowance for queries that is used up is no error here: IssueLabelHistory has another one.
func ReadAheadIssueLabels(f Forge, repo ForgeRepo, numbers []int, carried map[int][]string) (map[int]*LabelHistory, bool, error) {
	wait := func(err error) bool { _, wait := forgeLimit(err); return wait }
	told := 0
	out, goOn, err := readAheadItems(f, repo, ItemLabelMarks, numbers, wait, func(n int, r ItemRead) *LabelHistory {
		told++
		h, why := r.proved(carried[n])
		if h != nil && (r.timeline == nil || *r.timeline > labelTimelineCertain || *r.timeline < len(h.Events)) {
			h, why = nil, labelsLong
		}
		if why != "" {
			NoteLabelsAlone(why, 1)
		}
		return h
	})
	NoteLabelsAlone(LabelsNotAnswered, len(numbers)-told)
	return out, goOn, err
}

// labelTimelineCertain is a timeline that labelTimeline reads to its end for certain. It is half of what
// that walk can hold, because the two interfaces of the forge do not count quite the same entries.
const labelTimelineCertain = forgeMaxFilePages * forgeFilePerPage / 2

// anyLimit is for a kind whose single reads use the allowance of the shared ones.
func anyLimit(err error) bool { hit, _ := forgeLimit(err); return hit }

func readAheadItems[T any](f Forge, repo ForgeRepo, kind ItemKind, numbers []int, stops func(error) bool, field func(int, ItemRead) *T) (map[int]*T, bool, error) {
	out, answered := map[int]*T{}, false
	var wait error
	if len(numbers) < 2 || !CanBatchItems(f) {
		return out, true, nil
	}
	for n, read := range ReadItems(f, repo, kind, numbers) {
		if read.Err != nil {
			if stops(read.Err) {
				wait = read.Err
			}
			continue
		}
		answered = answered || kind != ItemLabelMarks || read.marks != nil || read.untold != ""
		if v := field(n, read); v != nil {
			out[n] = v
		}
	}
	return out, answered && wait == nil, wait
}

// ReadAheadIssueComments is IssueContentEvents of at most IssueCommentBatchSize issues. A query that
// gets no whole answer is halved, so an issue that is too much for the forge costs only itself.
func ReadAheadIssueComments(f issueCommentGetter, repo ForgeRepo, numbers []int) (map[int]*TrustPayload, bool, error) {
	out := map[int]*TrustPayload{}
	if len(numbers) < 2 || !CanBatchIssueComments(f) {
		return out, true, nil
	}
	misses := 0
	for queue := [][]int{numbers}; len(queue) > 0; {
		group := queue[0]
		queue = queue[1:]
		if len(group) < 2 {
			continue
		}
		got, err := ReadIssueCommentEvents(f, repo, group)
		if err == nil {
			maps.Copy(out, got)
			continue
		}
		if anyLimit(err) {
			return out, false, err
		}
		misses++
		if misses >= issueReadAheadMisses || len(out) == 0 && misses >= issueReadAheadSilence {
			return out, false, nil
		}
		queue = append(queue, group[:len(group)/2], group[len(group)/2:])
	}
	return out, len(out) > 0, nil
}

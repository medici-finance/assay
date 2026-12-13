package main

// readset_platform.go — the platform decision for the read-set recorder
// (build-less-brittle/15). The recorder observes a row's file reads with
// ptrace and a seccomp filter, which only Linux offers; on every other OS a
// row's Runner cell carries a could-not-check token and no read-set file is
// written, so the witness keeps today's conservative scope.

import (
	"regexp"
	"strings"

	"github.com/medici-finance/assay/statusgen/evaluation"
)

// readSetRecorderShipped is THE switch for read-set judgement (review S20).
// It is true: this build ships the recorder, so every caller observes a
// witness's read set, its introduction and the go floor, and the library
// judges a `(reads sha256:…)` token. It is on because the judge now holds
// each release path the review drove without it: autoflip runs the same
// landing-identity binding as the reconcile fold, a go row whose read set
// declares no compile step is could-not-check and the floor is taken at the
// item's revision too, and a listing records each child's kind (a listing
// written before kinds were is could-not-check). Turned false, no caller
// observes a read set and every token is could-not-check
// (evaluation.ReasonNoRecorder), so a row with one comes out exactly as the
// same row without it. It is on with the known limit brief 15 Task step 2
// states accepted: the tracer reads clone3's clone_args and path arguments
// from tracee memory while sibling threads run, so an adversarial
// multi-threaded row can race those reads.
const readSetRecorderShipped = true

// honourReadSets is what coverageOptionsFor reads. It is
// readSetRecorderShipped; only tests assign it (recordedReadSets,
// unrecordedReadSets), to drive either state through the real callers.
var honourReadSets = readSetRecorderShipped

// readSetOffLinuxToken is the Runner-cell token a row gets on goos, an OS the
// recorder does not run on. readset_other.go calls it with runtime.GOOS.
func readSetOffLinuxToken(goos string) string {
	return evaluation.ReadSetCellToken("", "recorder is Linux-only ("+goos+")")
}

const reasonBriefOutsideTree = "the brief is outside the checkout being verified"

// Keep the host-only external-brief reason out of the protected container
// close check. Both grammars accept only the writer's exact token shapes.
var containerReadsPattern = `\(reads (?:sha256:[0-9a-f]{64}|could-not-check: (?:` +
	regexp.QuoteMeta(evaluation.ReasonNoRecorder) + `|recorder is Linux-only \([a-z0-9]+\)))\)`
var writerReadsPattern = `(?:` + containerReadsPattern + `|` + regexp.QuoteMeta(evaluation.ReadSetCellToken("", reasonBriefOutsideTree)) + `)`
var containerReadsAtRe = regexp.MustCompile(`^` + containerReadsPattern)
var writerReadsAtRe = regexp.MustCompile(`^` + writerReadsPattern)
var writerReadsSpanRe = regexp.MustCompile(` ` + writerReadsPattern)

// stripLeadingReadSetToken removes a Runner cell's read-set token only where
// and as verifyrun writes it (runnerCellWithReads): one space and a token of
// the caller's grammar, as the cell's FIRST parenthetical, right after
// `<runner> @ <tree>` and ahead of the on-behalf-of and source parentheticals.
// Any other token-shaped text (another position, a free-text reason, a
// token naming a tree or principal) stays in the cell, so a check comparing
// the stripped cell and the tree and principal readers, which read the whole
// cell, see the same identity, tree and principal (review S21).
func stripLeadingReadSetToken(cell string, allowed *regexp.Regexp) string {
	first := strings.IndexByte(cell, '(')
	if first < 1 || cell[first-1] != ' ' {
		return cell
	}
	if m := allowed.FindString(cell[first:]); m != "" {
		return cell[:first-1] + cell[first+len(m):]
	}
	return cell
}

// stripWriterReadSetTokens removes every writer-shaped token (one space and
// a token of writerReadsPattern) from a whole Evidence row's text. A token-shaped
// span with any other content stays in the text.
func stripWriterReadSetTokens(text string) string {
	return writerReadsSpanRe.ReplaceAllString(text, "")
}

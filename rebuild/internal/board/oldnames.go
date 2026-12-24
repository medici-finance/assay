package board

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/strict"
)

// The types whose name a JSON error can show, each with the name it had when all of this was one command; "main." is a
// type that had none. Some types here are called what they are for no other reason than such an error.
var knownTypes = strings.NewReplacer(
	"board.HeadsEnvelope", "forgeread.HeadsEnvelope",
	"board.IssuesEnvelope", "forgeread.IssuesEnvelope",
	"board.forgeIssue", "forgeread.Issue",
	"board.account", "main.issueCommentUser",
	"board.auditLine", "main.gtAuditEntry",
	"board.changedFile", "main.prFile",
	"board.closingPull", "main.ghCommitPR",
	"board.defectFinding", "main.gtDefectFinding",
	"board.deltaEntry", "main.scanDeltaEntry",
	"board.forgeChange", "main.",
	"board.gateClass", "main.gtGateClass",
	"board.gitlabListed", "main.",
	"board.historyEvent", "main.HistoryEntry",
	"board.listedPull", "main.ghPull",
	"board.openIssue", "main.ghIssueListEntry",
	"board.outcome", "main.",
	"board.prVerdict", "main.gtPRVerdict",
	"board.pullEvent", "main.",
	"board.pullFile", "main.ghPRFile",
	"board.pullSide", "main.",
	"board.pullTalk", "main.ghPRData",
	"board.timingRecord", "main.doraTimingRecord",
	"board.", "main.",
)

func oldNames(err error) error { return renamed(err, knownTypes) }

func renamed(err error, names *strings.Replacer) error {
	var bad *json.UnmarshalTypeError
	if errors.As(err, &bad) && bad.Struct != "" {
		full := names.Replace("board." + bad.Struct)
		bad.Struct = full[strings.LastIndexByte(full, '.')+1:]
	}
	return strict.Named(err, names)
}

// oldAnswer names the envelope of a deskread answer as well, and the entries in it.
func oldAnswer[E any](err error, envelope, entry string) error {
	names := []string{"board." + reflect.TypeFor[deskAnswer[E]]().Name(), "board." + envelope}
	if own := reflect.TypeFor[E]().Name(); own != "" {
		names = append(names, "board."+own, "board."+entry)
	}
	return oldNames(renamed(err, strings.NewReplacer(names...)))
}

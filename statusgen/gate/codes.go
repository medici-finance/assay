package gate

// Codes says what each reason of the gate protects, for the reader of the authoring guide. Lint
// shows a reason as gate-<code>. An advisory one stops no change.
var Codes = []struct {
	Names, Doc string
	Advisory   bool
}{
	{"no-delivery no-work only-noted", "A brief counts as delivered only when merged work delivered it.", false},
	{"delivery-mismatch not-landed delivery-unproven delivery-unknown delivery-unread delivery-undecided delivery-elsewhere delivery-unplaced", "A delivery on record is the merge it names, by the author it names, and that merge names the brief.", false},
	{"no-witness check-not-run check-stale check-waits run-contradicts run-unplaced no-checks", "A verified brief has a run on record that passed every check as it reads now.", false},
	{"integration-check node-unread", "Where the paths of a work pattern join, a check of the whole flow passed, and not only one of each part.", false},
	{"own-work actor-forged actor-unknown actor-unlisted actor-unnamed runner-unconfirmed runner-unread no-principal principal-unlisted signed-unread signed-refused", "Whoever did the work does not verify it, for themselves or through an app; the forge says who ran the checks.", false},
	{"files-untouched", "A delivery changes a file that the brief names under `files`, or a person signs the brief off.", false},
	{"page-changed", "A change of a field on the page of a delivered brief was reviewed, or a person signed the brief off after it.", false},
	{"own-brief", "Whoever wrote a brief is not the only one who verifies it.", false},
	{"own-brief-alone", "A brief that only its author verified is named, with the reason why a person accepted that.", true},
	{"own-brief-unread", "The history shows who wrote a verified brief and who ran its checks.", true},
	{"weak-tier tier-unknown", "Risky work is verified by a model that the owner listed as strong.", false},
	{"wrong-code not-fail-first proves-nothing no-difference order-spent order-unplaced", "A run tested the delivered code, a check that must first fail did, and an order for a run is used once.", false},
	{"needs-review needs-second changes-requested review-stale review-unproven own-approval", "Risky work has an independent review of the commit that merged.", false},
	{"needs-design needs-ruling needs-human design-edited", "A person decides on guarded work before it starts, and what they approved stays as it was.", false},
	{"bad-ruling ruling-elsewhere wrong-issue wrong-repo no-decision no-such-comment comment-edited comment-internal comment-unclear approval-mixed ruling-unbound", "A decision is a person's own unedited words about this revision of this brief, in this repository.", false},
	{"approval-elsewhere approval-refused approval-too-early closed-by-merge close-unexplained", "An approval covers this delivery, comes after it, and was not taken back.", false},
	{"card-edited card-incomplete card-outdated card-remarked card-unread card-app-unknown", "Closing a sign-off card counts only for what the card showed.", false},
	{"on-hold hold-dropped holds-unruled sent-back answer-missing answer-edited answer-conditional answer-too-early answer-elsewhere answer-ambiguous", "A hold ends when a person rules on it by name, in an answer that says yes without conditions.", false},
	{"not-human not-mapped human-unpinned author-unknown not-owner owner-unknown", "Whoever approves is a person whom the roster names with their forge id; a run that lacks its proof only the owner accepts.", false},
	{"relabel drop flag-lost risk-unanswered risk-label", "The risk of a brief, and with it the need for a person, cannot be edited away.", false},
	{"check-edited change-unproven author-added changed-since", "A check of delivered work changes only with its reason on record and the approval of somebody else, and one that the work added, changed or dropped counts once somebody else has read that.", false},
	{"history-rewritten result-erased basis-not-on-base bad-event future-event event-unlanded unreadable", "Records are only added to, by the tool that writes them.", false},
	{"ambiguous identity-changed no-brief no-successor", "One id means one brief, for good.", false},
	{"bad-status blocked-after-done open-archive not-records generated", "A state is one that the brief may move to, and a file of the board job is written by nobody else.", false},
	{"retired-open", "A placeholder leaves the board only with its issue, and where a person decides only a person ends that.", false},
	{"no-base no-history base-unread change-unread history-unread forge-unread no-repository", "What was not read never counts as a pass.", false},
	{"checks-mended", "Checks that nobody could read before a change are shown, so that none of them gets lost.", true},
	{"conversion", "The change that converts the board is the owner's alone to merge.", false},
	{"security-review", "Work on who may do what has had a reader from outside.", true},
	{"risk-source", "An issue that a brief links as a source may ask for a person too.", true},
	{"design-text", "A design record says what was decided.", true},
}

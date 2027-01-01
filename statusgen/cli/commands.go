package cli

import (
	"cmp"
	"strings"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/report"
	"github.com/medici-finance/assay/statusgen/rules"
)

const window = "since until json"

// commands is every command. The first row is what runs when nothing is named.
//
// It is a function because help reads it and is itself in it.
func commands() []Command {
	table := []Command{
		{Name: "board", Write: true, Doc: "write STATUS.md; --check compares instead", Run: regenerate,
			Takes: "check dry-run span role-claims consumer-receipts allow-empty-root budget"},
		{Name: "record", Write: true, Flag: "write-and-record", Doc: "the same as board, and add to the logs that the repository keeps", Run: regenerate,
			Takes: "record span role-claims consumer-receipts allow-empty-root budget"},
		{Name: "record-only", Write: true, Flag: "record", Run: regenerate, Takes: "span role-claims consumer-receipts allow-empty-root budget"},
		{Name: "lint", Flag: "lint", Doc: "apply every rule, and judge the change against its base; name rules to run only those", Run: lint, Args: -1,
			Takes: "check base diff-base landing pr json all budget allow-empty-root consumer-receipts"},
		{Name: "conform", Doc: "apply only the rules about the shape of the files", Run: conform, Takes: "json all"},
		{Name: "rules", Doc: "list the rules", Run: listRules},
		{Name: "enforcement-status", Doc: "the rules as the table that the authoring guide shows", Run: enforcementStatus},

		{Name: "queue", Here: true, Flag: "next-up", Doc: "the work to hand out next, as JSON", Run: nextUp, Takes: "json span role-claims consumer-receipts decisions"},
		{Name: "waiting", Here: true, Flag: "gate-scores", Doc: "delivered briefs and whose turn each is, as JSON", Run: over(gateScores), Takes: "json"},
		{Name: "eligibility", Here: true, Flag: "eligibility", Doc: "whether each brief may start, and what holds it", Run: over(eligibility), Takes: "json consumer-receipts"},
		{Name: "decisions", Here: true, Doc: "everything decided about each brief, one JSON object a line", Run: decisions, Takes: "span"},
		{Name: "drive", Flag: "drive-snapshot", Doc: "one drive's section; --check <page> compares the copy in a page", Run: over(driveSnapshot), Takes: "check", Args: 1},
		{Name: "launch", Here: true, Flag: "launch", Doc: "everything a brief waits for, at any distance", Run: over(launch), Takes: "launch-target"},
		{Name: "watchdog", Flag: "watchdog", Doc: "whether STATUS.md is still being written; prints the issue to file", Run: watchdog},

		{Name: "brief", Doc: "one brief as JSON; --check-verified asks the gate too", Run: showBrief, Args: -1, Takes: "json check-verified check-attribution"},
		{Name: "verifyclosure", Doc: "whether a brief is verified and may be", Run: verifyClosure, Takes: "brief"},
		{Name: "evidenceverdict", Doc: "whether a run's outcome may land next to its brief", Run: evidenceVerdict, Takes: "brief-path verdict after before"},
		{Name: "decision-gate", Flag: "decision-gate", Doc: "whether a change goes around a person, a verifier or a check", Run: changeGate, Takes: "pr decision-gate-base base inputs"},
		{Name: "gate-inputs", Doc: "whether all that a clean decision-gate --inputs <file> was judged on, besides the commits, is still the same", Run: gateInputs, Takes: "inputs"},
		{Name: "corroborate", Flag: "corroborate", Doc: "whether the approvals a change records are on the forge", Run: corroborate, Takes: "pr base ruling-record ruling-brief"},
		{Name: "consumers", Flag: "consumers", Doc: "whether a change did what its briefs say about who reads the changed value", Run: consumers, Takes: "brief delivery base json"},
		{Name: "human-name", Doc: "what a person is called in records", Run: humanName, Takes: "login"},

		{Name: "move", Write: true, Doc: "move <stream>/<NN> <status>: todo, in-progress, implemented, blocked or withdrawn", Run: move, Args: 2, Takes: "why superseded-by pr dry-run"},
		{Name: "check-change", Write: true, Doc: "record why the checks of a delivered brief changed, and print the comment with which a person approves it", Run: checkChange, Args: 1,
			Takes: "reason base for json dry-run"},
		{Name: "verifyrun", Write: true, Doc: "run a brief's checks and record the outcome; --check reads the record instead", Run: run, Args: 1,
			Takes: "brief rows sandbox container-image-digest image fail-first delivering-commit ci grant beside timeout module-cache build-cache input-root runner actor for check dry-run order ordered out answers take-over service-hook swept"},
		{Name: "rowread", Doc: "who commented on an issue and when, for a check: rowread comments --issue owner/name#N", Run: rowRead, Args: 1, Takes: "issue body-contains"},
		{Name: "verifyflip", Write: true, Doc: "move one brief to verified on its latest run", Run: verifyFlip, Takes: "brief sha runner dry-run plan-outcome offline"},
		{Name: "close-verify", Write: true, Flag: "close-verify", Doc: "finish a verified brief a person has approved", Run: closeVerify, Takes: "brief ref dry-run actor offline"},
		{Name: "verify-gate-close", Write: true, Doc: "the same, for a brief named in any form", Run: closeVerify, Takes: "ref dry-run actor offline"},
		{Name: "flip", Write: true, Flag: "auto-flip-model", Doc: "move every brief that has earned its next state", Run: autoFlip, Takes: "check dry-run actor offline"},
		{Name: "reconcile", Write: true, Doc: "record the deliveries history proves; --apply writes them", Run: reconcile, Takes: "apply signed backfill token-file json offline dry-run actor"},
		{Name: "regen", Write: true, Doc: "write the brief table of every stream README", Run: regen, Takes: "readmes offline dry-run"},
		{Name: "migrate", Write: true, Doc: "change how the repository stores its facts: records-v1 or gitlab-anchors", Run: migrate, Args: 1, Takes: "answers checks compared delivered earlier earlier-from own-work holds words neighbour dry-run"},

		{Name: "newbrief", Write: true, Doc: "write a new brief, its row and the edges back", Run: newBrief, Takes: "stream number title effort depends interactive regulatory customer irreversible " +
			"sensitive-data gate verify-command shell offline dry-run schema reader-caps requires-milestone"},
		{Name: "shardcheck", Doc: "whether the parts of a split keep out of each other's files", Run: shardCheck, Takes: "brief shard"},
		{Name: "mergecheck", Doc: "what only the merge of this branch would break", Run: mergeCheck, Takes: "base head probe fetch"},
		{Name: "preview-stamps", Doc: "the claims a change adds that somebody must corroborate", Run: previewStamps, Takes: "base base-ref"},
		{Name: "withdrawal-audit", Doc: "open pull requests that still work on a withdrawn brief", Run: withdrawalAudit, Takes: "prs"},
		{Name: "init", Write: true, Doc: "give a repository its first board", Run: initialize, Args: 1, Takes: "dry-run"},

		{Name: "decision-issues", Flag: "decision-issues", Doc: "the questions to open for a person, as JSON", Run: issues(cards.Decision, "decision-markers"), Takes: "decision-markers"},
		{Name: "verify-issues", Flag: "verify-issues", Doc: "the sign-off cards to open for a person, as JSON", Run: issues(cards.Acceptance, "existing-markers"), Takes: "existing-markers"},
		{Name: "signoff-digest", Flag: "signoff-digest", Doc: "briefs that wait for a person's signature", Run: signoffDigest, Takes: window},
		{Name: "scan-issues", Write: true, Flag: "scan-issues", Doc: "show the open issues on the board", Run: scanIssues(false), Takes: "judgments scan-target dry-run"},
		{Name: "transcribe-scan", Write: true, Flag: "transcribe-scan", Doc: "the same with nobody watching, while its sign-off stands", Run: scanIssues(true), Takes: "dry-run"},
		{Name: "transcribe-verdict", Write: true, Flag: "transcribe-verdict", Doc: "record what the verifier signed", Run: transcribe, Takes: "pubkey dry-run"},

		{Name: "milestone-report", Doc: "one milestone: what it needs and how its work moved, as JSON", Run: milestoneReport, Takes: "milestone tz as-of"},
		{Name: "intake-handoffs", Flag: "intake-handoffs", Doc: "what the judgment about each idea comes to, as JSON lines", Run: intakeHandoffs, Takes: window},
		{Name: "export", Doc: "the whole repository as one JSON document", Run: export},
		{Name: "version", Flag: "version", Doc: "the version; --json adds the schemas it reads", Run: version, Takes: "json"},
		{Name: "help", Doc: "this text", Run: func(c *Call) int { c.Command = nil; c.help(commands()); return Yes }},
	}
	for _, r := range report.Table {
		run := answers(r.Name)
		if r.Name == "intake-exits" {
			run = intakeExits
		}
		table = append(table, Command{Name: r.Name, Flag: r.Name, Doc: r.Doc, Write: r.Name == "roadmap", Run: run, Takes: window + " " + reportFlags[r.Name]})
	}
	table = append(table, Command{Name: "trend", Flag: "trend", Run: answers("verif-backlog"), Takes: window + " " + reportFlags["verif-backlog"]})
	for _, r := range replaced {
		if r.in != "" {
			continue
		}
		for name := range strings.FieldsSeq(r.names) {
			table = append(table, Command{Name: name, Gone: gone(r.instead).String()})
		}
	}
	return table
}

// reportFlags are the flags a report reads beyond its window.
var reportFlags = map[string]string{
	"dora-json": "dora-limit", "dora-timing": "dora-limit", "verif-backlog": "weekly daily", "cynefin": "weekly daily",
	"alarms": "standing-age-days flood-threshold", "roadmap": "cadence dry-run", "leadtime": "by-size",
}

func version(c *Call) int {
	if !c.JSON {
		c.say("%s", c.Version)
		return Yes
	}
	since := map[string]string{}
	for _, s := range rules.Schemas {
		since[s.Name] = cmp.Or(s.Since, c.Version)
	}
	reads := c.reads()
	return c.json(struct {
		Version string                   `json:"version"`
		Schemas []string                 `json:"briefSchemas"`
		Since   map[string]string        `json:"briefSchemaFirstRelease"`
		Reads   readercaps.Advertisement `json:"readerCapabilities"`
	}{c.Version, reads.Operations[0].Schemas, since, reads})
}

// conform is lint for the shape of the files alone.
func conform(c *Call) int {
	c.Args = []string{"unreadable", "brief-schema", "brief-identity", "placeholder-schema", "stream-schema", "check-schema", "register-schema"}
	code, briefs := c.lint()
	if !c.JSON {
		c.say("conform: %d brief files read", briefs)
	}
	return code
}

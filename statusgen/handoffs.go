package main

// handoffs.go — the producer `handoffs:` declaration (graph-execution/45).
//
// A producer brief may declare which named consumer can start from its landed
// delivery before it is verified:
//
//	handoffs:
//	  - consumer: desk-containers/29
//	    needs: the receipt verb and the pickup recheck
//	    contract: 4
//
// The key is admitted under brief-v2 and every schema that inherits its rules
// (brief-v3, brief-v4). Under brief-v1 it is a parse PROBLEM: a brief-v1 reader
// tolerates unknown keys, and an author would believe a handoff is in force
// that no brief-v1 reader evaluates. A reader that predates the key ignores it,
// so a consumer can only wait longer under an older reader, never start early.
//
// The tree-dependent rules run in the lint (checkBriefFilesMode): the contract
// row must exist in this brief's own Verify table, and the consumer must list
// this brief in its own depends:.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/statusgen/workref"
)

// BriefHandoff is one parsed `handoffs:` entry.
type BriefHandoff struct {
	// Consumer is the consumer brief normalized to "<stream>/<NN>";
	// Spelling is the entry as written.
	Consumer string
	Spelling string
	Needs    string
	// Contract is the producer Verify row id, read the way a `#` cell is.
	Contract string
}

// parseHandoffs reads the `handoffs:` key of a parsed brief.
func parseHandoffs(data map[string]any, bf *BriefFile, addBad func(string, ...any)) {
	v, ok := data["handoffs"]
	if !ok {
		return
	}
	if !isBriefV2Family(bf.Schema) {
		addBad("handoffs: needs schema brief-v2 or later — a %s reader tolerates the unknown key, so the handoff would be in force for no reader", bf.Schema)
		return
	}
	if v == nil {
		return
	}
	items, ok := v.([]any)
	if !ok {
		addBad("handoffs: must be a list of {consumer, needs, contract} mappings")
		return
	}
	seen := map[string]bool{}
	for i, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			addBad("handoffs: entry %d must be a mapping with consumer, needs and contract", i+1)
			continue
		}
		bad := false
		for k := range m {
			if k != "consumer" && k != "needs" && k != "contract" {
				addBad("handoffs: entry %d has unknown key %q (only consumer, needs and contract are defined)", i+1, k)
				bad = true
			}
		}
		consumer, _ := m["consumer"].(string)
		consumer = strings.TrimSpace(consumer)
		needs, _ := m["needs"].(string)
		needs = strings.TrimSpace(needs)
		contract := handoffContract(m["contract"])
		switch {
		case consumer == "":
			addBad("handoffs: entry %d needs consumer: a brief id", i+1)
			bad = true
		case needs == "" || strings.ContainsAny(needs, "\r\n"):
			addBad("handoffs: entry %d needs needs: one non-empty line naming what the consumer builds on", i+1)
			bad = true
		case contract == "":
			addBad("handoffs: entry %d needs contract: the id of this brief's Verify row that proves the handoff", i+1)
			bad = true
		}
		if bad {
			continue
		}
		key, err := handoffConsumerKey(consumer, bf.Schema)
		if err != nil {
			addBad("handoffs: entry %d: consumer %q %v", i+1, consumer, err)
			continue
		}
		if seen[key] {
			addBad("handoffs: consumer %s is named twice — one handoff per consumer", key)
			continue
		}
		seen[key] = true
		bf.Handoffs = append(bf.Handoffs, BriefHandoff{Consumer: key, Spelling: consumer, Needs: needs, Contract: contract})
	}
}

// handoffContract reads a contract row id written as an integer or a string.
func handoffContract(v any) string {
	switch c := v.(type) {
	case int:
		return strconv.Itoa(c)
	case int64:
		return strconv.FormatInt(c, 10)
	case string:
		return briefdoc.NormalizeRowID(c)
	}
	return ""
}

// handoffConsumerKey normalizes a consumer id to "<stream>/<NN>": the in-repo
// form under every schema, and under brief-v4 any typed brief reference the
// shared resolver reads (the same rule its depends: entries follow).
func handoffConsumerKey(raw, schema string) (string, error) {
	if refInRepoBriefRe.MatchString(raw) {
		return raw, nil
	}
	if schema == briefSchemaV4 {
		ref, err := workref.Parse(raw, workref.Typed)
		if err != nil {
			return "", fmt.Errorf("is not a brief reference: %v", err)
		}
		if ref.Kind != workref.Brief {
			return "", fmt.Errorf("names a milestone; a handoff names one consumer brief")
		}
		return briefV4KeyFor(ref), nil
	}
	return "", fmt.Errorf("is not an in-repo brief id (<stream>/<NN>)")
}

// evaluationHandoffs maps the parsed entries onto the evaluator's.
func evaluationHandoffs(hs []BriefHandoff) []evaluation.Handoff {
	var out []evaluation.Handoff
	for _, h := range hs {
		out = append(out, evaluation.Handoff{Consumer: h.Consumer, Needs: h.Needs, Contract: h.Contract})
	}
	return out
}

// handoffContractRowProblem reports a contract row that is not in the brief's
// own Verify table.
func handoffContractRowProblem(path string, bf *BriefFile) []string {
	if len(bf.Handoffs) == 0 {
		return nil
	}
	rows, _ := numberedVerifyRows(bf.Verify)
	ids := map[string]bool{}
	for _, r := range rows {
		ids[r.ID] = true
	}
	var out []string
	for _, h := range bf.Handoffs {
		if !ids[h.Contract] {
			out = append(out, fmt.Sprintf("%s: handoffs: consumer %s names contract row %q, which is not a row of this brief's Verify table", path, h.Consumer, h.Contract))
		}
	}
	return out
}

// handoffPending is a handoff awaiting the whole-tree depends: check.
type handoffPending struct {
	path     string
	producer string
	consumer string
}

// handoffDependsProblems reports each handoff whose consumer does not list the
// producer in its own depends:. dependsOf is the typed edge index built over
// the whole scan; a consumer absent from it is reported too.
func handoffDependsProblems(pending []handoffPending, dependsOf map[string][]string) []string {
	var out []string
	for _, p := range pending {
		deps, known := dependsOf[p.consumer]
		if !known {
			out = append(out, fmt.Sprintf("%s: handoffs: consumer %s is not a typed brief in this tree", p.path, p.consumer))
			continue
		}
		found := false
		for _, d := range deps {
			if d == p.producer {
				found = true
				break
			}
		}
		if !found {
			out = append(out, fmt.Sprintf("%s: handoffs: consumer %s does not list %s in its depends: — a handoff satisfies only that one depends: edge", p.path, p.consumer, p.producer))
		}
	}
	return out
}

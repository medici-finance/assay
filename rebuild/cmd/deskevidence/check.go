package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

// check runs, without a token or a forge, every check that a landing makes on the bytes of an outcome record.
func check(args []string) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return kit.Refused("refused: usage: deskevidence check <record-file>")
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return kit.Unverifiable("cannot read the outcome record "+args[0], err)
	}
	r, err := outcome.Submit(raw, false)
	if err != nil {
		return err
	}
	if r.FailedOrHeld() && r.Schema != outcome.ReceiptSchema {
		if err := r.CheckBlocker(); err != nil {
			return err
		}
		if err := outcome.CheckRun(r.Fields); err != nil {
			return err
		}
	} else if err := r.Check(); err != nil {
		return err
	}
	if r.SHA != "" {
		if err := checkCommit(r.SHA); err != nil {
			return err
		}
	}
	fmt.Printf("deskevidence check: %s: the record-only gates passed. This is not a landing verdict.\n", args[0])
	if r.SHA == "" {
		fmt.Println("owed: sha is absent; the landing refuses a record without its full commit SHA (the Evidence commit, or under --outcome-only the " +
			"admitted observation commit)")
	}
	fmt.Println("not checked (the landing still does): admission and verifier_tier against it, prs and blocker_ref on the forge, receipt inputs, the " +
		"Evidence commit and board closure, the --flip-verified and --outcome-only rules, redaction, size and outbound scans")
	return nil
}

func checkCommit(sha string) error {
	if _, err := hex.DecodeString(sha); err != nil || sha == "" {
		return kit.Refused("refused: outcome record has an invalid Evidence revision or run")
	}
	if len(sha) != 40 {
		return kit.Refused("refused: outcome record must name the full Evidence commit SHA")
	}
	return nil
}

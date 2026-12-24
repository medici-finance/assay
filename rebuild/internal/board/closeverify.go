package board

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// CloseVerify records a person's sign-off: the brief's row goes to done, once everything a sign-off rests on is there.
func (v *View) CloseVerify(id string) int {
	readme, text, err := v.signedOff(id, v.heldBack)
	if err == nil {
		err = v.gateClosing(v.rel(readme), text)
	}
	if err == nil {
		err = os.WriteFile(readme, text, 0o644)
	}
	if err != nil {
		return failed(1, err)
	}
	fmt.Printf("marked %s done (Reviewed: %s)\n", id, signer)
	return 0
}

// heldBack refuses a brief whose Evidence shows a hold; at implemented, later attested runs may have answered it.
func (v *View) heldBack(id, status string, bf *BriefFile) error {
	if status == "implemented" && !v.heldUnanswered(bf, bf.Evidence) {
		return nil
	}
	return v.heldRow(id, status, bf.Evidence)
}

// signedOff is the stream's table with the brief signed off, or why it may not be. held judges what its Evidence shows.
func (v *View) signedOff(ref string, held func(id, status string, bf *BriefFile) error) (readme string, text []byte, err error) {
	id, err := v.localRef(ref)
	if err == nil {
		err = v.open(false)
	}
	if err != nil {
		return "", nil, err
	}
	bad := func(format string, a ...any) (string, []byte, error) { return "", nil, fmt.Errorf(format, a...) }
	name, num, ok := strings.Cut(id, "/")
	if !ok || name == "" || num == "" {
		return bad("brief id %q is not a <stream>/<NN>, <alias>:<stream>/<NN> or <cell>:<repo>:<stream>:<NN> id", id)
	}
	s := byName(v.streams, name)
	if s == nil {
		return bad("unknown stream %q", name)
	}
	var bf *BriefFile
	for _, p := range v.briefPaths(s) {
		if f, err := v.brief(p); bf == nil && err == nil && f != nil {
			if n, _ := briefNum(p); n != num {
				continue
			}
			bf = f
		}
	}
	if bf == nil {
		return bad("no brief-v1 file found for %s", id)
	}
	if bf.Gate != "human" {
		return bad("refusing: brief %s gate is %q, not human — not a human sign-off gate", id, bf.Gate)
	}
	row := s.row(num)
	if row == nil {
		return bad("no README row for %s", id)
	}
	readme = filepath.Join(s.Dir, "README.md")
	raw, err := os.ReadFile(readme)
	if err != nil {
		return "", nil, err
	}
	stamp, verified := v.now.Format(time.DateOnly)+" "+signer, ""
	switch row.Status {
	case "verified":
		if err := held(id, row.Status, bf); err != nil {
			return "", nil, err
		}
		if err := failStands(id, row.Status, bf.Evidence); err != nil {
			return "", nil, err
		}
		if err := v.floorRefusal(id, bf, row.Verified); err != nil {
			return "", nil, err
		}
	case "implemented":
		if !strictPass(bf.Evidence) {
			return bad("refusing: brief %s status is %q (not verified) and Evidence has no **VERIFY: PASS** marker — a human-gated brief needs a recorded model verify pass before the human sign-off can advance it", id, row.Status)
		}
		if err := held(id, row.Status, bf); err != nil {
			return "", nil, err
		}
		if _, _, _, err := runSpan(bf.Evidence, true); err != nil {
			return bad("refusing: brief %s status is %q and its latest recorded verify run cannot stamp the Verified cell: %v — the stamp is taken from the latest strict **VERIFY: PASS** run only; re-run the Verify table to a recorded **VERIFY: PASS** before the human sign-off", id, row.Status, err)
		}
		date, runner := v.verifier(bf.Evidence)
		if date == "" || runner == "" {
			return bad("refusing: brief %s has **VERIFY: PASS** but no verifier date/runner found in Evidence table — the latest PASS run needs Date/Runner rows that agree on one date and one runner to stamp the Verified cell", id)
		}
		verified = date + " " + runner
		if err := v.floorRefusal(id, bf, verified); err != nil {
			return "", nil, err
		}
	default:
		return bad("refusing: brief %s status is %q, not verified (or implemented with a recorded **VERIFY: PASS**) — nothing to sign off", id, row.Status)
	}
	out, err := closeRow(string(raw), num, stamp, verified)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", readme, err)
	}
	return readme, []byte(out), nil
}

// closeRow marks a row done under a reviewer's stamp, which joins what the Reviewed cell already says.
func closeRow(raw, num, stamp, verified string) (string, error) {
	return editBoardRow(raw, num, func(set func(column, to string), get func(string) string) {
		set("status", "done")
		if verified != "" {
			set("verified", verified)
		}
		switch was := get("reviewed"); {
		case unmark(was) == "":
			set("reviewed", stamp)
		case datedRe.MatchString(was):
			set("reviewed", was+"; accepted "+stamp)
		default:
			set("reviewed", stamp+"; prior "+was)
		}
	})
}

// failStands refuses evidence whose last word is a failure.
func failStands(id, status, evidence string) error {
	if briefdoc.LastVerdict(evidence, false) == briefdoc.VerdictFail || failAfterPass(evidence) {
		return refusing("brief %s status is %q but its Evidence records a VERIFY: FAIL that no later strict **VERIFY: PASS** marker answers — a failed run is not a flip signal; re-run the Verify table to a recorded **VERIFY: PASS** before the human sign-off", id, status)
	}
	return nil
}

// heldRow refuses evidence in which a row still says it was held.
func (v *View) heldRow(id, status, evidence string) error {
	held := v.refusals(evidence, false)
	switch {
	case len(held) == 0:
		return nil
	case strictPass(evidence):
		return fmt.Errorf("refusing: brief %s carries **VERIFY: PASS** but Evidence also reads %q on a row not marked deferred — a PASS marker is not a flip signal while a non-deferred row still says HELD/could-not-check", id, held[0].text)
	}
	return fmt.Errorf("refusing: brief %s status is %q, which claims a pass, but Evidence reads %q on a row not marked deferred and carries no strict **VERIFY: PASS** marker — a %q row is not a flip signal while a non-deferred row still says HELD/could-not-check", id, status, held[0].text, status)
}

func (v *View) floorRefusal(id string, bf *BriefFile, verified string) error {
	const remedy = "a human done close needs a floor-tier re-verify stamp first (two-stamp model, methodology/19): " +
		"re-run the Verify table at a floor-tier runner (a strong-tier model or a confirmed human), append its " +
		"Evidence rows, re-stamp the Verified cell \"YYYY-MM-DD <runner>\" with that pass leading the cell, then " +
		"close the card again"
	if why := v.belowFloor(verified); why != "" {
		return fmt.Errorf("refusing: brief %s is gate: human but its Verified cell %q names runner %q, which does not clear the verifier floor (%s) — %s", id, verified, runnerRe.FindStringSubmatch(verified)[1], why, remedy)
	}
	if why := v.evidenceBelowFloor(bf.Evidence); why != "" {
		return fmt.Errorf("refusing: brief %s is gate: human but its ## Evidence records rows run only below the verifier floor with no floor-tier re-run curing them (%s) — the Verified cell %q does not speak for those rows — %s", id, why, verified, remedy)
	}
	return nil
}

// gateClosing refuses a sign-off that would take a gated brief further than a recorded human ruling allows.
func (v *View) gateClosing(rel string, text []byte) error {
	faults := judgeGates(v.gatesOnDisk("", nil), v.gatesOnDisk(rel, text))
	if len(faults) == 0 {
		return nil
	}
	vs := slices.DeleteFunc(v.gateJudge(v.reviewedRepo(), "").judge(faults), func(g gateVerdict) bool { return !g.refused })
	if len(vs) == 0 {
		return nil
	}
	var lines []string
	for _, g := range vs {
		lines = append(lines, g.String())
	}
	return errors.New("refusing: decision-gate hold — " + strings.Join(lines, "; "))
}

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/itemref"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// dispositionRead is the answer of `deskdisposition read --json`.
type dispositionRead struct {
	State  string `json:"State"`
	Reason string `json:"Reason"`
	Record struct {
		Verdict    string `json:"Verdict"`
		Evidence   string `json:"Evidence"`
		RecordedBy string `json:"RecordedBy"`
		RecordedAt string `json:"RecordedAt"`
	} `json:"Record"`
	DispatchEligible bool `json:"dispatchEligible"`
}

const dispositionTool = "deskdisposition"

func readDisposition(repo string, n int) (d dispositionRead, err error) {
	args := []string{"read", "-R", repo, "--pr", strconv.Itoa(n), "--json"}
	cmd := exec.Command(dispositionTool, args...)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		err = fmt.Errorf("%s %s: %w (%s)", dispositionTool, forge.RedactArgs(args), err,
			forge.RedactUserinfo(kit.StripControl(strings.TrimSpace(errs.String()))))
		return d, kit.Unverifiablef(err, "could-not-check: cannot read the disposition record for %s#%d via `%s read` — "+
			"an unreadable record is not an absent one, so the close is refused. "+
			"(deskdisposition must be installed alongside deskclose.)", repo, n, dispositionTool)
	}
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &d); err != nil {
		return dispositionRead{}, kit.Unverifiablef(err, "could-not-check: the disposition record for %s#%d did not parse", repo, n)
	}
	return d, nil
}

// settled reads the record that a change must carry before it is closed, and compares it with the target the caller declares.
func settled(repo string, n int, target string) (dispositionRead, error) {
	d, err := readDisposition(repo, n)
	if err != nil {
		return d, err
	}
	item := fmt.Sprintf("%s#%d", repo, n)
	switch d.State {
	case change.Recorded:
	case change.CouldNotCheck:
		return d, kit.Unverifiablef(nil, "could-not-check: the disposition record for %s is unreadable (%s) — refusing", item, kit.StripControl(d.Reason))
	case change.Clean:
		return d, kit.Refusedf("refused: %s carries no disposition record. deskclose executes a finding a worker has "+
			"already recorded; it does not make one. Record it first with "+
			"`%s set -R %s --pr %d --verdict SUPERSEDED --evidence <ref>`.", item, dispositionTool, repo, n)
	default:
		return d, kit.Unverifiablef(nil, "could-not-check: the disposition record for %s reported an unknown state %q", item, kit.StripControl(d.State))
	}
	v := change.Verdict(strings.ToUpper(strings.TrimSpace(d.Record.Verdict)))
	switch {
	case v == change.NeedsRebase:
		return d, kit.Refusedf("refused: %s is recorded %s — the record states this is LIVE WORK that is mechanically "+
			"blocked, not work that is finished with. Closing it discards a finding a worker just made.", item, v)
	case !v.Settled():
		return d, kit.Refusedf("refused: %s carries disposition %s, which is not a terminal verdict", item, field(d.Record.Verdict))
	case strings.TrimSpace(d.Record.Evidence) == "":
		return d, kit.Refusedf("refused: %s is recorded %s with no Evidence — a terminal verdict with no link to what "+
			"settled it is the unfalsifiable claim the record exists to replace", item, v)
	case target != "" && !sameItem(d.Record.Evidence, target):
		return d, kit.Refusedf("refused: %s is recorded %s with Evidence %s, but the close declares target %s. "+
			"The record and the caller disagree about what settled this item; deskclose does not "+
			"pick a winner between them.", item, v, echo(repo, d.Record.Evidence), echo(repo, target))
	}
	return d, nil
}

// line repeats the record in a comment, or is empty when there is none.
func (d dispositionRead) line(repo string) string {
	if d.Record.Verdict == "" {
		return ""
	}
	return fmt.Sprintf("- Disposition record: %s — evidence %s (recorded %s by %s)\n", field(d.Record.Verdict),
		echo(repo, d.Record.Evidence), field(d.Record.RecordedAt), field(d.Record.RecordedBy))
}

var plainField = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,99}(\[bot\])?$`)

// field repeats a value of the record only when it is one plain word.
func field(s string) string {
	if s = strings.TrimSpace(s); plainField.MatchString(s) {
		return s
	}
	return "(unreadable)"
}

// sameItem compares two references. One without a repository agrees with any.
func sameItem(a, b string) bool {
	x, errX := itemref.Parse(a)
	y, errY := itemref.Parse(b)
	return errX == nil && errY == nil && x.Number == y.Number &&
		(x.Repo == "" || y.Repo == "" || strings.EqualFold(x.Repo, y.Repo))
}

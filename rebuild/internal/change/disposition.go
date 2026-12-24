package change

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Verdict says what became of a change that is still open.
type Verdict string

const (
	Superseded        Verdict = "SUPERSEDED"
	ResolvedElsewhere Verdict = "RESOLVED-ELSEWHERE"
	NeedsRebase       Verdict = "NEEDS-REBASE"

	dispositionLabel = "disposition:"
	DispositionOpen  = "<!-- desk-disposition v1 -->"

	Clean         = "checked-clean"
	Recorded      = "checked-failed"
	CouldNotCheck = "could-not-check"
)

var verdicts = []Verdict{Superseded, ResolvedElsewhere, NeedsRebase}

// Settled reports a verdict after which nobody works on the change again.
func (v Verdict) Settled() bool { return v == Superseded || v == ResolvedElsewhere }

func (v Verdict) Label() string { return dispositionLabel + strings.ToLower(string(v)) }

func ParseVerdict(s string) (Verdict, error) {
	v := Verdict(strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s)), "DISPOSITION:"))
	if !slices.Contains(verdicts, v) {
		return "", kit.Refusedf("unknown disposition verdict %q — the vocabulary is closed: SUPERSEDED | RESOLVED-ELSEWHERE | NEEDS-REBASE",
			kit.StripControl(s))
	}
	return v, nil
}

// Disposition is the record of a verdict. Its JSON names are its field names.
type Disposition struct {
	Verdict                          Verdict
	Evidence, RecordedBy, RecordedAt string
}

func (d Disposition) Validate() error {
	if _, err := ParseVerdict(string(d.Verdict)); err != nil {
		return err
	}
	if d.Verdict.Settled() && strings.TrimSpace(d.Evidence) == "" {
		return kit.Refusedf("a %s disposition requires --evidence: a terminal verdict with no "+
			"link to what settled it is the unfalsifiable prose comment this record exists to replace", d.Verdict)
	}
	if strings.TrimSpace(d.RecordedAt) == "" {
		return kit.Refused("disposition requires a recorded date (YYYY-MM-DD)")
	}
	return nil
}

// Marker is the comment that carries the record.
func (d Disposition) Marker() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nDisposition: %s\n", DispositionOpen, d.Verdict)
	for _, f := range [][2]string{{"Evidence", d.Evidence}, {"Recorded-By", d.RecordedBy}} {
		if v := strings.TrimSpace(f[1]); v != "" {
			fmt.Fprintf(&b, "%s: %s\n", f[0], v)
		}
	}
	fmt.Fprintf(&b, "Recorded-At: %s\n\n", strings.TrimSpace(d.RecordedAt))
	if d.Verdict.Settled() {
		b.WriteString("This PR is not eligible for orphan re-dispatch. Closing it is a human-authorized " +
			"event — it is queued for `deskclose`, not closed by this record.\n")
	} else {
		b.WriteString("This PR is still live work: the orphan sweep may re-dispatch it.\n")
	}
	return b.String()
}

var dispositionField = regexp.MustCompile(`(?i)^\s*(Disposition|Evidence|Recorded-By|Recorded-At)\s*:\s*(.*)$`)

func parseMarker(body string) (d Disposition, ok bool) {
	fenced, inside := false, false
	for _, ln := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(ln), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if strings.Contains(ln, DispositionOpen) {
			inside = true
			continue
		}
		if !inside || strings.TrimSpace(ln) == "" {
			continue
		}
		m := dispositionField.FindStringSubmatch(ln)
		if m == nil {
			break
		}
		switch v := strings.TrimSpace(m[2]); strings.ToLower(m[1]) {
		case "disposition":
			var err error
			if d.Verdict, err = ParseVerdict(v); err != nil {
				return Disposition{}, false
			}
		case "evidence":
			d.Evidence = v
		case "recorded-by":
			d.RecordedBy = v
		case "recorded-at":
			d.RecordedAt = v
		}
	}
	return d, d.Verdict != ""
}

// DispositionRead is what a change's labels and comments say. Its JSON names are its field names.
type DispositionRead struct {
	State  string
	Record Disposition
	Reason string
}

func (r DispositionRead) DispatchEligible() bool {
	return r.State == Clean || r.State == Recorded && !r.Record.Verdict.Settled()
}

func labelVerdicts(labels []string) (out []Verdict) {
	for _, l := range labels {
		if l = norm(l); strings.HasPrefix(l, dispositionLabel) {
			if v, err := ParseVerdict(l); err == nil {
				out = append(out, v)
			}
		}
	}
	slices.Sort(out)
	return out
}

// ReadDispositionLabels reads the labels alone.
func ReadDispositionLabels(labels []string, readErr error) DispositionRead {
	if readErr != nil {
		return DispositionRead{State: CouldNotCheck, Reason: "disposition index read failed: " + kit.StripControl(readErr.Error())}
	}
	vs := labelVerdicts(labels)
	if len(vs) == 0 {
		return DispositionRead{State: Clean}
	}
	pick := vs[0]
	for _, v := range vs {
		if v.Settled() {
			pick = v
		}
	}
	return DispositionRead{Recorded, Disposition{Verdict: pick}, "index read (labels only) — the evidence link lives in the " +
		DispositionOpen + " comment; fetch it with `deskdisposition read`"}
}

// ReadDisposition reads the labels and the last record among the comments, and prefers the stricter where they differ.
func ReadDisposition(labels, bodies []string, readErr error) DispositionRead {
	if readErr != nil {
		return DispositionRead{State: CouldNotCheck, Reason: "disposition read failed: " + kit.StripControl(readErr.Error())}
	}
	vs := labelVerdicts(labels)
	var rec Disposition
	for _, body := range bodies {
		if d, ok := parseMarker(body); ok {
			rec = d
		}
	}
	r := DispositionRead{State: Recorded, Record: rec}
	switch {
	case rec.Verdict == "" && len(vs) == 0:
		r.State = Clean
	case rec.Verdict == "":
		r.Record.Verdict = vs[0]
		r.Reason = fmt.Sprintf("label %s present with no %s record — verdict honoured, but there is no "+
			"evidence link for deskclose to act on; re-record with `deskdisposition set`", vs[0].Label(), DispositionOpen)
	case len(vs) == 0:
		r.Reason = fmt.Sprintf("record present but label %s is missing — sweeps that filter on labels "+
			"alone will not see this PR; re-run `deskdisposition set` to restore the index", rec.Verdict.Label())
	case !slices.Contains(vs, rec.Verdict):
		var ls []string
		for _, v := range vs {
			ls = append(ls, v.Label())
			if v.Settled() && !r.Record.Verdict.Settled() {
				r.Record.Verdict = v
			}
		}
		r.Reason = fmt.Sprintf("label/record disagreement: labels %s vs record %s — resolved to %s "+
			"(the more restrictive answer)", strings.Join(ls, ","), rec.Verdict, r.Record.Verdict)
	}
	return r
}

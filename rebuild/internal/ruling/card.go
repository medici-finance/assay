package ruling

import (
	"encoding/json"
	"io"
	"regexp"
	"strings"
)

var (
	codeFence  = regexp.MustCompile("^(`{3,}|~{3,})")
	inlineCode = regexp.MustCompile("`+[^`\\n]*`+")
	verifyMark = regexp.MustCompile(`<!-- verify-gate: [^>]*? -->`)
	localBrief = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[0-9]+[a-z]?$`)
)

// card is the typed decision card in an issue's text.
type card struct {
	present, broken bool
	block           string
	Schema          string
	Purpose         string
	Brief           string
	Version         int64
}

const cardPrefix = "<!-- assay-card: "

func readCard(body string) (c card) {
	var lines []string
	count, fenced := 0, false
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		} else if !fenced {
			count += strings.Count(line, cardPrefix)
			if strings.HasPrefix(line, cardPrefix) {
				lines = append(lines, line)
			}
		}
	}
	if count == 0 {
		return c
	}
	c.present, c.broken = true, true
	if count != 1 || len(lines) != 1 || !strings.HasSuffix(lines[0], " -->") {
		return c
	}
	c.block = lines[0]
	c.broken = !decodeCard(c.block, &c, false) || c.Schema != "gate-card/v1" || c.Purpose != "decision" || c.Brief == "" || c.Version < 1
	return c
}

func decodeCard(line string, into any, strict bool) bool {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSuffix(strings.TrimPrefix(line, cardPrefix), " -->")))
	if strict {
		dec.DisallowUnknownFields()
	}
	return dec.Decode(into) == nil && dec.Decode(new(any)) == io.EOF
}

// refusedCard reports a card that the board's own, stricter reader would not take.
func refusedCard(body string, c card) bool {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	prose := withoutCode(body)
	var lines []string
	for line := range strings.SplitSeq(prose, "\n") {
		if strings.HasPrefix(line, cardPrefix) {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return c.present
	}
	if len(lines) > 1 || strings.Count(prose, cardPrefix) != 1 || c.broken || lines[0] != c.block {
		return true
	}
	var full struct {
		Schema, Purpose, Brief, Local, Repository, ID string
		Version                                       int
		SourceRevision                                string `json:"source_revision"`
		SourceURL                                     string `json:"source_url"`
		VerifyRevision                                string `json:"verification_revision"`
		VerifyURL                                     string `json:"verification_url"`
		DecisionURL                                   string `json:"decision_url"`
		AcceptanceURL                                 string `json:"acceptance_url"`
		Unavailable                                   string `json:"could_not_check"`
	}
	if !decodeCard(c.block, &full, true) || full.Schema != "gate-card/v1" || full.Purpose != "decision" ||
		verifyMark.MatchString(body) || !localBrief.MatchString(full.Local) || full.Version < 1 {
		return true
	}
	parts := strings.Split(full.Brief, ":")
	return full.Brief != full.Local && (len(parts) != 4 || parts[0] == "" || parts[1] == "" || parts[2]+"/"+parts[3] != full.Local)
}

func withoutCode(body string) string {
	lines := strings.Split(body, "\n")
	fence := ""
	for i, line := range lines {
		start := strings.TrimLeft(line, " \t")
		if fence != "" {
			if rest, ok := strings.CutPrefix(start, fence); ok && strings.Trim(rest, fence[:1]+" \t") == "" {
				fence = ""
			}
			lines[i] = ""
		} else if fence = codeFence.FindString(start); fence != "" {
			lines[i] = ""
		} else {
			lines[i] = inlineCode.ReplaceAllString(line, "")
		}
	}
	return strings.Join(lines, "\n")
}

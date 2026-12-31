package deskkit

// decisioncard.go — what the reply composer and the inbox check before they offer a reply:
// that both ruling gates would accept the typed card, and that the brief is still at the
// version the printed line names. Neither check is part of a gate; each can only withhold.

import (
	"encoding/json"
	"io"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/statusgen/workref"
)

var (
	decisionFenceRe      = regexp.MustCompile("^(`{3,}|~{3,})")
	decisionInlineCodeRe = regexp.MustCompile("`+[^`\\n]*`+")
	decisionVerifyMarkRe = regexp.MustCompile(`<!-- verify-gate: [^>]*? -->`)
)

// decisionCardRefused reports whether statusgen's gate would refuse, or not see, the card this
// module's gate read as card. It mirrors statusgen's readGateCardBlock for a decision card; the
// shared fixtures in testdata/decisioncard hold the two to one answer.
func decisionCardRefused(body string, card workref.CardObservation) bool {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	prose := decisionStripCode(body)
	var lines []string
	for _, line := range strings.Split(prose, "\n") {
		if strings.HasPrefix(line, rulingCardPrefix) {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return card.Present
	}
	if len(lines) > 1 || strings.Count(prose, rulingCardPrefix) != 1 || lines[0] != card.Block {
		return true
	}
	var c struct {
		Schema         string `json:"schema"`
		Purpose        string `json:"purpose"`
		Brief          string `json:"brief"`
		Local          string `json:"local"`
		Repository     string `json:"repository"`
		ID             string `json:"id"`
		Version        int    `json:"version"`
		SourceRevision string `json:"source_revision"`
		SourceURL      string `json:"source_url"`
		VerifyRevision string `json:"verification_revision"`
		VerifyURL      string `json:"verification_url"`
		DecisionURL    string `json:"decision_url"`
		AcceptanceURL  string `json:"acceptance_url"`
		Unavailable    string `json:"could_not_check"`
	}
	dec := json.NewDecoder(strings.NewReader(strings.TrimSuffix(strings.TrimPrefix(lines[0], rulingCardPrefix), " -->")))
	dec.DisallowUnknownFields()
	if dec.Decode(&c) != nil || dec.Decode(new(any)) != io.EOF {
		return true
	}
	if c.Schema != "gate-card/v1" || c.Purpose != "decision" || decisionVerifyMarkRe.MatchString(body) ||
		!evaluation.RefInRepoBriefRe.MatchString(c.Local) || c.Version < 1 {
		return true
	}
	if c.Brief == c.Local {
		return false
	}
	parts := strings.Split(c.Brief, ":")
	return len(parts) != 4 || parts[0] == "" || parts[1] == "" || parts[2]+"/"+parts[3] != c.Local
}

// decisionStripCode blanks fenced blocks and inline code the way statusgen's stripCode does.
func decisionStripCode(body string) string {
	lines := strings.Split(body, "\n")
	fence := ""
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		switch {
		case fence != "":
			if rest, ok := strings.CutPrefix(trimmed, fence); ok && strings.Trim(rest, fence[:1]+" \t") == "" {
				fence = ""
			}
			lines[i] = ""
		case decisionFenceRe.MatchString(trimmed):
			fence, lines[i] = decisionFenceRe.FindString(trimmed), ""
		default:
			lines[i] = decisionInlineCodeRe.ReplaceAllString(line, "")
		}
	}
	return strings.Join(lines, "\n")
}

var (
	decisionBriefVersionRe = regexp.MustCompile(`^version:[ \t]+([1-9][0-9]*)(?:[ \t]+#.*)?[ \t]*$`)
	decisionBriefNameRe    = regexp.MustCompile(`^brief:[ \t]+["']?([A-Za-z0-9._:/-]+)["']?(?:[ \t]+#.*)?[ \t]*$`)
	decisionBriefFileRe    = regexp.MustCompile(`(?:^|/)([A-Za-z0-9][A-Za-z0-9._-]*)/([0-9]+[a-z]?)$`)
)

// decisionBriefVersion is the explicit version: in the frontmatter of briefFile, or "" when the
// text is not that of brief, or declares no single plain positive integer. assay-inbox.sh's
// $briefVersion is the same rule.
func decisionBriefVersion(briefFile, brief string) string {
	lines := strings.Split(strings.ReplaceAll(briefFile, "\r", ""), "\n")
	if lines[0] != "---" {
		return ""
	}
	var versions, names []string
	closed := false
	for _, line := range lines[1:] {
		if line == "---" {
			closed = true
			break
		}
		if strings.HasPrefix(line, "version:") {
			versions = append(versions, line)
		}
		if strings.HasPrefix(line, "brief:") {
			names = append(names, line)
		}
	}
	if !closed || len(versions) != 1 || len(names) != 1 {
		return ""
	}
	version, name := decisionBriefVersionRe.FindStringSubmatch(versions[0]), decisionBriefNameRe.FindStringSubmatch(names[0])
	if version == nil || name == nil {
		return ""
	}
	a, b := "/"+decisionRefPath(name[1]), "/"+decisionRefPath(brief)
	if !strings.HasSuffix(a, b) && !strings.HasSuffix(b, a) {
		return ""
	}
	return version[1]
}

// ReadDecisionBrief reads, at the default branch of the issue's own repository, the file of the
// brief whose reply the issue prints. It finds the file by the one link in the stream README.
// It returns "" when the issue prints no usable reply (nothing to confirm) and when the file
// cannot be read or is not the only candidate; DecisionReplyShape then offers no reply.
func ReadDecisionBrief(f Forge, repo ForgeRepo, body string) string {
	readme, num, ok := decisionBriefReadme(body)
	if !ok {
		return ""
	}
	ref, err := f.RepoDefaultBranch(repo)
	if err != nil {
		return ""
	}
	read := func(p string) string {
		fc, err := f.ReadFile(repo, ReadFileInput{File: p, Ref: ref})
		if err != nil || fc == nil || !fc.Exists {
			return ""
		}
		return string(fc.Content)
	}
	file := decisionBriefFile(readme, num, read(readme))
	if file == "" {
		return ""
	}
	return read(file)
}

// decisionBriefReadme names the stream README that links the brief whose reply body prints, and
// the number of that brief. It says false when body prints no usable reply.
func decisionBriefReadme(body string) (readme, num string, ok bool) {
	brief := decisionGateBrief(body)
	if _, ok := decisionPrintedVersion(body, brief); !ok {
		return "", "", false
	}
	id := decisionBriefFileRe.FindStringSubmatch(decisionRefPath(brief))
	if id == nil {
		return "", "", false
	}
	return "docs/streams/" + id[1] + "/README.md", id[2], true
}

// decisionBriefFile is the file of brief num by the one link in text, its stream README, or "".
func decisionBriefFile(readme, num, text string) string {
	link := regexp.MustCompile(`\]\((?:\./)?(brief-` + num + `-[A-Za-z0-9._-]+\.md)`)
	file := ""
	for _, m := range link.FindAllStringSubmatch(text, -1) {
		if file != "" && file != m[1] {
			return ""
		}
		file = m[1]
	}
	if file == "" {
		return ""
	}
	return strings.TrimSuffix(readme, "README.md") + file
}

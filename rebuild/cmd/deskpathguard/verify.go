package main

import (
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// What a diff does to a brief's Verify section.
type impact int

const (
	impactUnclear impact = iota
	impactNone
	impactChanged
)

// verifyImpact reads one file's hunks. The section comes from the headings a hunk shows, and from its @@ line.
func verifyImpact(diff, file, previous string) impact {
	inFile, matched, inHunk, edited, ambiguous := false, false, false, false, false
	section := ""
	for line := range strings.SplitSeq(diff, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			inFile, inHunk = false, false
		}
		if strings.HasPrefix(line, "@@") {
			inHunk, section = true, ""
			if i := strings.LastIndex(line, "@@"); i > 1 {
				section, _ = heading(line[i+2:])
			}
			continue
		}
		if !inHunk {
			if namesFile(line, file, previous) {
				inFile, matched = true, true
			} else if inFile && (strings.HasPrefix(line, "Binary files ") || line == "GIT binary patch") {
				ambiguous = true
			}
			continue
		}
		if !inFile || line == "" || strings.IndexByte("+- ", line[0]) < 0 {
			continue
		}
		before := section
		title, isHeading := heading(line[1:])
		if isHeading {
			section = title
		}
		if line[0] == ' ' {
			continue
		}
		edited = true
		if briefdoc.IsVerify("## "+section) || briefdoc.IsVerify("## "+before) {
			return impactChanged
		}
		ambiguous = ambiguous || section == "" || isHeading
	}
	renamed := previous != "" && previous != file
	if !matched || ambiguous || !edited && !renamed {
		return impactUnclear
	}
	return impactNone
}

func namesFile(line, file, previous string) bool {
	if pair, ok := strings.CutPrefix(line, "diff --git "); ok {
		for _, sep := range []string{" b/", ` "b/`} {
			if i := strings.Index(pair, sep); i >= 0 && (isPath(pair[:i], "a/", previous) || isPath(pair[i+1:], "b/", file)) {
				return true
			}
		}
		return false
	}
	for _, h := range []struct{ line, side, file string }{
		{"rename from ", "", previous}, {"rename to ", "", file}, {"--- ", "a/", previous}, {"+++ ", "b/", file},
	} {
		if value, ok := strings.CutPrefix(line, h.line); ok {
			return isPath(value, h.side, h.file)
		}
	}
	return false
}

func isPath(value, side, file string) bool {
	value, _, _ = strings.Cut(value, "\t")
	if strings.HasPrefix(value, `"`) {
		var err error
		if value, err = strconv.Unquote(value); err != nil {
			return false
		}
	}
	return file != "" && strings.TrimPrefix(value, side) == file
}

func heading(s string) (string, bool) {
	s = strings.TrimSpace(s)
	title := strings.TrimLeft(s, "#")
	if level := len(s) - len(title); level == 0 || level > 6 {
		return "", false
	}
	title = strings.TrimSpace(title)
	return title, title != ""
}

// pendingBrief is a brief whose diff was unclear, by its place in the list of touched paths.
type pendingBrief struct {
	at             int
	path, previous string
}

type revisions struct{ base, head string }

// comparison settles unclear briefs by reading both versions of the file.
type comparison struct {
	forge  forge.Forge
	repo   forge.Repo
	number int
	before revisions
}

func (c comparison) revisions() revisions {
	ch, err := c.forge.GetPullRequest(c.repo, c.number)
	if err != nil || !kit.IsFullSHA(ch.BaseSHA) || !kit.IsFullSHA(ch.HeadSHA) {
		return revisions{}
	}
	return revisions{ch.BaseSHA, ch.HeadSHA}
}

func (c comparison) settle(entries []touched, briefs []pendingBrief) (outcomes []string) {
	after := c.revisions()
	stale := ""
	if c.before == (revisions{}) || after == (revisions{}) {
		stale = "could-not-compare (change revisions unavailable)"
	} else if after != c.before {
		stale = "could-not-compare (base or head moved)"
	}
	for _, b := range briefs {
		from := b.previous
		if from == "" {
			from = b.path
		}
		outcome := stale
		if outcome == "" {
			if base, ok := c.verifySection(from, c.before.base); !ok {
				outcome = "could-not-compare (base Verify table unreadable)"
			} else if head, ok := c.verifySection(b.path, c.before.head); !ok {
				outcome = "could-not-compare (head Verify table unreadable)"
			} else if base != head {
				outcome = "changed"
			} else {
				outcome = "unchanged"
				entries[b.at].verify = false
				if from != b.path && isBrief(from) {
					entries[b.at+1].verify = false
				}
			}
		}
		outcomes = append(outcomes, "verify-comparison: "+b.path+" "+outcome)
	}
	return outcomes
}

func (c comparison) verifySection(file, ref string) (string, bool) {
	f, err := c.forge.ReadFile(c.repo, forge.ReadFileInput{File: file, Ref: ref})
	if err != nil || !f.Exists || f.Kind != forge.FileRegular {
		return "", false
	}
	text := strings.TrimSpace(briefdoc.Section(string(f.Content), "Verify", true))
	_, err = parseTable(text)
	return text, err == nil
}

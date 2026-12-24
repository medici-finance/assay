package ruling

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

type SignOffState int

const (
	SignOffUnread SignOffState = iota
	SignOffMissing
	SignOffGranted
)

// SignOff is what a register of rulings says about one of them: the artifact by which a human accepted it.
type SignOff struct {
	State  SignOffState
	URL    string
	Detail string
}

// CommentLink matches a GitHub comment permalink: owner, name, "issues" or "pull", number, comment id.
var CommentLink = regexp.MustCompile(
	`^https://github\.com/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)/(issues|pull)/(\d+)#issuecomment-(\d+)$`)

var (
	signOffKey = regexp.MustCompile(`(?i)^\s*\*\*Sign-?off:?\*\*\s*(.*)$`)
	boldKey    = regexp.MustCompile(`^\s*\*\*[^*]+\*\*`)
	linkInText = regexp.MustCompile(`https://[^\s)\]>,"']+`)
)

// IsHeading reports the heading of ruling id's own section.
func IsHeading(line, id string) bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(strings.TrimLeft(line, "#")), id)
	return ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t')
}

// IsSignOffLine reports the line that starts a sign-off.
func IsSignOffLine(line string) bool { return signOffKey.MatchString(line) }

// ReadSignOff finds the sign-off of ruling id in a register's text.
func ReadSignOff(text, id string) SignOff {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var blocks []string
	inside := false
	for i := 0; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "#") {
			inside = IsHeading(lines[i], id)
			continue
		}
		m := signOffKey.FindStringSubmatch(lines[i])
		if !inside || m == nil {
			continue
		}
		block := strings.TrimSpace(m[1])
		for ; i+1 < len(lines); i++ {
			next := lines[i+1]
			if strings.TrimSpace(next) == "" || strings.HasPrefix(next, "#") || boldKey.MatchString(next) {
				break
			}
			block += " " + strings.TrimSpace(next)
		}
		blocks = append(blocks, strings.TrimSpace(block))
	}
	switch len(blocks) {
	case 0:
		return SignOff{Detail: "the register has no `## " + id + "` section carrying a `**Sign-off:**` line, " +
			"so it is not in the shape this reader understands. That is a fact about the FILE, " +
			"not about whether a human ruled — nothing may be authorized on it and nothing may be " +
			"reported as unsigned because of it"}
	case 1:
	default:
		return SignOff{Detail: fmt.Sprintf("the `## %s` section carries %d separate "+
			"`**Sign-off:**` lines. Which one authorizes is not decidable from the file, and "+
			"taking the first would silently pick one of several candidate authorizations", id, len(blocks))}
	}
	block := blocks[0]
	links := linkInText.FindAllString(block, -1)
	switch {
	case len(links) == 1:
		return SignOff{State: SignOffGranted, URL: links[0]}
	case len(links) > 1:
		return SignOff{Detail: fmt.Sprintf("the `%s` sign-off block names %d URLs, so which artifact authorizes is not decidable from the file",
			id, len(links))}
	case promisesLink(block):
		return SignOff{Detail: "the `" + id + "` sign-off block reads " + quoteShort(block) +
			" — it ends promising an artifact and none follows. That is a block this reader " +
			"could not finish, not a human who declined to sign"}
	}
	return SignOff{State: SignOffMissing, Detail: "`" + id + "` carries a sign-off line with no artifact URL, so the ruling is " +
		"UNSIGNED and grants nothing. This is the gate working, not an input to fix"}
}

func promisesLink(block string) bool {
	for _, end := range []string{":", "—", "–", "-", "…"} {
		if strings.HasSuffix(block, end) {
			return true
		}
	}
	return strings.Contains(block, "https:") || strings.Contains(block, "http:")
}

func quoteShort(s string) string {
	s = kit.StripControl(s)
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return `"` + s + `"`
}

// ReadSignOffFile is ReadSignOff for the register in a file.
func ReadSignOffFile(path, id string) SignOff {
	raw, err := os.ReadFile(path)
	if err != nil {
		return SignOff{Detail: "the rulings register at " + kit.StripControl(path) + " could not be read (" +
			kit.StripControl(err.Error()) + "). Nothing is established either way: an unreadable " +
			"register is not an unsigned one"}
	}
	return ReadSignOff(string(raw), id)
}

// SignedOff gives the link that authorizes tool under ruling id, from the register in a file.
func SignedOff(path, id, tool string) (string, error) {
	so := ReadSignOffFile(path, id)
	switch so.State {
	case SignOffGranted:
		return so.URL, nil
	case SignOffMissing:
		return "", kit.Refused("refused: " + so.Detail + " (" + kit.StripControl(path) + ") — the authority " + tool +
			" runs on is UNSIGNED, so it holds none. " + tool + " is inert until a human records " +
			"an acceptance artifact on that line. This is not a bug to route around: it is the gate working.")
	}
	return "", kit.Unverifiable("could-not-check: "+so.Detail+" — "+tool+" cannot establish that "+id+
		" granted anything, so it does nothing (pass --rulings <path> if your checkout root differs)", nil)
}

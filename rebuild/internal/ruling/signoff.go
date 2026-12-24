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
	SignOffUnsigned
	SignOffGranted
)

func (s SignOffState) String() string { return [...]string{"could-not-read", "unsigned", "granted"}[s] }

// SignOff is what the rulings register says of one ruling. A granted one is still only a claim: whoever acts on it
// reads the artifact's author.
type SignOff struct {
	State  SignOffState
	URL    string
	Detail string
	Block  string
}

var (
	signOffLine = regexp.MustCompile(`(?i)^\s*\*\*Sign-?off:?\*\*\s*(.*)$`)
	boldKey     = regexp.MustCompile(`^\s*\*\*[^*]+\*\*`)
	signOffURL  = regexp.MustCompile(`https://[^\s)\]>,"']+`)
	unfinished  = regexp.MustCompile(`(:|—|–|-|…)$|https?:`)
)

func ReadSignOff(path, id string) SignOff {
	raw, err := os.ReadFile(path)
	if err != nil {
		return SignOff{Detail: "the rulings register at " + kit.StripControl(path) + " could not be read (" +
			kit.StripControl(err.Error()) + "). Nothing is established either way: an unreadable register is not an unsigned one"}
	}
	return SignOffIn(string(raw), id)
}

// SignOffIn reads the one sign-off block under the ruling's heading. Anything but exactly one block with at most one
// URL is unread.
func SignOffIn(text, id string) SignOff {
	id = strings.TrimSpace(id)
	if id == "" {
		return SignOff{Detail: "no ruling id was named, so there is nothing to look up"}
	}
	blocks := signOffBlocks(strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), id)
	switch len(blocks) {
	case 0:
		return SignOff{Detail: "the register has no `## " + id + "` section carrying a `**Sign-off:**` line, " +
			"so it is not in the shape this reader understands. That is a fact about the FILE, " +
			"not about whether a human ruled — nothing may be authorized on it and nothing may be " +
			"reported as unsigned because of it"}
	case 1:
	default:
		return SignOff{Detail: fmt.Sprintf("the `## %s` section carries %d separate `**Sign-off:**` lines. Which one authorizes "+
			"is not decidable from the file, and taking the first would silently pick one of several candidate authorizations",
			id, len(blocks))}
	}
	out := SignOff{Block: blocks[0]}
	urls := signOffURL.FindAllString(out.Block, -1)
	switch {
	case len(urls) == 1:
		out.State, out.URL = SignOffGranted, urls[0]
	case len(urls) > 1:
		out.Detail = fmt.Sprintf("the `%s` sign-off block names %d URLs, so which artifact authorizes is not decidable from the file",
			id, len(urls))
	case unfinished.MatchString(out.Block):
		out.Detail = "the `" + id + "` sign-off block reads " + shortQuote(out.Block) +
			" — it ends promising an artifact and none follows. That is a block this reader " +
			"could not finish, not a human who declined to sign"
	default:
		out.State = SignOffUnsigned
		out.Detail = "`" + id + "` carries a sign-off line with no artifact URL, so the ruling is " +
			"UNSIGNED and grants nothing. This is the gate working, not an input to fix"
	}
	return out
}

// signOffBlocks joins each sign-off line under a heading of id with the lines that continue it.
func signOffBlocks(lines []string, id string) (blocks []string) {
	inSection, open := false, false
	for _, line := range lines {
		if strings.HasPrefix(line, "#") {
			rest, ok := strings.CutPrefix(strings.TrimSpace(strings.TrimLeft(line, "#")), id)
			inSection, open = ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t'), false
			continue
		}
		if !inSection {
			continue
		}
		if open && strings.TrimSpace(line) != "" && !boldKey.MatchString(line) {
			blocks[len(blocks)-1] = strings.TrimSpace(blocks[len(blocks)-1] + " " + strings.TrimSpace(line))
			continue
		}
		m := signOffLine.FindStringSubmatch(line)
		if open = m != nil; open {
			blocks = append(blocks, strings.TrimSpace(m[1]))
		}
	}
	return blocks
}

func shortQuote(s string) string {
	const most = 120
	if s = kit.StripControl(strings.TrimSpace(s)); len(s) > most {
		s = s[:most] + "…"
	}
	return `"` + s + `"`
}

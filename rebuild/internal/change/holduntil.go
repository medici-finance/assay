package change

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

var (
	listMarks = regexp.MustCompile(`^(?:[ \t]*(?:[>+*-]|#+|[0-9]+[.)]|\[[ xX]?\]))*[ \t]*`)
	holdLine  = regexp.MustCompile(`(?i)^(?:hold[-_]until\b[ \t]*(:?)|hold[ \t]+until[ \t]*(:))(.*)$`)
	holdRef   = regexp.MustCompile(`^([\w.-]+(?:/[\w.-]+)+)?#([0-9]+)$`)
)

// readHolds lists the pull requests that a description waits for, or gives a line that cannot be read as one.
func readHolds(body, repo string) (numbers []int, unreadable string) {
	for raw := range strings.SplitSeq(body, "\n") {
		m := holdLine.FindStringSubmatch(listMarks.ReplaceAllString(forge.PlainLine(raw), ""))
		if m == nil {
			continue
		}
		ref := holdRef.FindStringSubmatch(strings.TrimSpace(m[3]))
		if m[1]+m[2] == "" || ref == nil || ref[1] != "" && !strings.EqualFold(ref[1], repo) {
			return nil, strings.TrimSpace(raw)
		}
		n, err := strconv.Atoi(ref[2])
		if err != nil || n <= 0 {
			return nil, strings.TrimSpace(raw)
		}
		numbers = append(numbers, n)
	}
	return numbers, ""
}

type pullReader interface {
	GetPullRequest(repo forge.Repo, number int) (*forge.PullRequest, error)
}

// CheckHolds refuses while a pull request that the description says to wait for is not merged.
func CheckHolds(body string, repo forge.Repo, f pullReader) error {
	numbers, unreadable := readHolds(body, repo.Slug())
	if unreadable != "" {
		return kit.Refusedf("condition hold-until: the description line %.80q declares a hold that cannot be read. Write it as "+
			"`Hold-until: #<number>`, naming a pull request of %s, or remove the line.", unreadable, repo.Slug())
	}
	for _, n := range numbers {
		held := fmt.Sprintf("condition hold-until: the description holds this change until #%d merges, and #%[1]d ", n)
		pr, err := f.GetPullRequest(repo, n)
		if err != nil || pr == nil {
			return kit.Unverifiable(held+"could not be read as a pull request of "+repo.Slug()+". An unread change never lifts a hold.", err)
		}
		if !pr.Merged && pr.MergedAt == "" {
			return kit.Unverifiable(held+"is "+strings.ToLower(pr.State)+", not merged. "+
				"The hold clears when the forge reports it merged; removing the line from the description "+
				"is the only manual lift.", nil)
		}
	}
	return nil
}

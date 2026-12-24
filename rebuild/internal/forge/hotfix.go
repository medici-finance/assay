package forge

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	hotfixNotOnMain  = "hotfix source not on main"
	hotfixIneligible = "hotfix-ineligible"
)

// HotfixForge asks the public forge, without a credential, whether a commit may be shipped as a hotfix.
type HotfixForge struct {
	BaseURL, Repo string
	HTTP          *http.Client
}

func DefaultHotfixForge() HotfixForge {
	return HotfixForge{"https://api.github.com", "medici-finance/assay", &http.Client{Timeout: 30 * time.Second}}
}

type hotfixCompare struct {
	Status     string
	BaseCommit struct{ SHA string } `json:"base_commit"`
}

// compare fails under the reason given. Code 1 is an answer, 6 the lack of one.
func (f HotfixForge) compare(reason, base, head string) (c hotfixCompare, err error) {
	fail := func(code int, format string, a ...any) (hotfixCompare, error) {
		return hotfixCompare{}, kit.HotfixFail(code, reason, format, a...)
	}
	req, err := http.NewRequest(http.MethodGet, strings.TrimRight(f.BaseURL, "/")+"/repos/"+f.Repo+"/compare/"+
		url.PathEscape(base)+"..."+url.PathEscape(head), nil)
	if err != nil {
		return fail(6, "could-not-check: %v", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "assay-desk-tools-hotfix")
	resp, err := f.HTTP.Do(req)
	if err != nil {
		return fail(6, "could-not-check: forge unreachable: %v", err)
	}
	defer resp.Body.Close()
	body, err := ReadBody(resp.Body, "GET hotfix check")
	if err != nil {
		return fail(6, "could-not-check: forge read: %v", err)
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusUnprocessableEntity:
		return fail(1, "the forge does not know %s...%s (HTTP %d)", base, head, resp.StatusCode)
	default:
		return fail(6, "could-not-check: forge answered HTTP %d for %s...%s", resp.StatusCode, base, head)
	}
	if err := json.Unmarshal(body, &c); err != nil || c.Status == "" {
		return fail(6, "could-not-check: ambiguous compare answer for %s...%s", base, head)
	}
	return c, nil
}

// CheckSourceOnMain holds a hotfix's source to the ruled rule: a commit already merged to main.
func (f HotfixForge) CheckSourceOnMain(sha string) error {
	if !kit.IsFullSHA(sha) {
		return kit.HotfixFail(1, hotfixNotOnMain, "source %q is not a 40-hex commit", sha)
	}
	c, err := f.compare(hotfixNotOnMain, "main", sha)
	if err != nil {
		return err
	}
	switch c.Status {
	case "behind", "identical":
		return nil
	case "ahead", "diverged":
		return kit.HotfixFail(1, hotfixNotOnMain, "source rule %s: the forge reports main...%s as %s", kit.HotfixSourceRule, sha, c.Status)
	}
	return kit.HotfixFail(6, hotfixNotOnMain, "could-not-check: forge status %q for main...%s", c.Status, sha)
}

// CheckEligible refuses a source that is not ahead of the pin, or that changes a file only a release may change since
// it. changed lists the files from the pin's commit to sha.
func (f HotfixForge) CheckEligible(pin, sha string, changed func(pinSHA string) ([]string, error)) error {
	fail := func(code int, format string, a ...any) error {
		return kit.HotfixFail(code, hotfixIneligible, format, a...)
	}
	c, err := f.compare(hotfixIneligible, pin, sha)
	if err != nil {
		return err
	}
	pinSHA := c.BaseCommit.SHA
	switch {
	case c.Status == "behind" || c.Status == "identical":
		return fail(1, "source %s is not ahead of its pin %s (forge: %s)", sha, pin, c.Status)
	case c.Status != "ahead" && c.Status != "diverged":
		return fail(6, "could-not-check: forge status %q for %s...%s", c.Status, pin, sha)
	case !kit.IsFullSHA(pinSHA):
		return fail(6, "could-not-check: the forge names no commit for the pin %s (base_commit %q)", pin, pinSHA)
	case changed == nil:
		return fail(6, "could-not-check: no changed-file lister for %s..%s", pin, sha)
	}
	files, err := changed(pinSHA)
	var why *kit.HotfixError
	if errors.As(err, &why) {
		why.Reason = hotfixIneligible
		return why
	} else if err != nil {
		return fail(6, "could-not-check: changed files %s (%s)..%s: %v", pin, pinSHA[:12], sha, err)
	}
	for _, p := range files {
		if rule := kit.HotfixIneligibleMatch(p); rule != "" {
			return fail(1, "%s touches %s (HotfixIneligiblePaths entry %s)", sha, p, rule)
		}
	}
	return nil
}

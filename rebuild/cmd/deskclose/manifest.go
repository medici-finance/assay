package main

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

type row struct {
	issue               int
	mode, target, mined string
	line                int
}

// manifest is a batch of closes under one human comment, which quotes the digest of the rows.
type manifest struct {
	path, authorizedBy, declared string
	rows                         []row
}

func (m *manifest) digest() string {
	var b strings.Builder
	for _, r := range m.rows {
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\n", r.issue, r.mode, r.target, r.mined)
	}
	return kit.Sha256Hex([]byte(b.String()))
}

var rowModes = []string{duplicate, superseded, reviewRequest}

func (m *manifest) refuse(line int, text, why string) error {
	if strings.TrimSpace(text) != "" {
		why += fmt.Sprintf(" (%q)", kit.StripControl(text))
	}
	return kit.Refusedf("refused: %s:%d: %s — the manifest grammar is closed, and a "+
		"line this reader does not understand is never silently dropped: a dropped line is a row the "+
		"human approved and the tool did something else with", m.path, line, why)
}

func parseManifest(path string) (*manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, kit.Unverifiable("could-not-check: cannot read the manifest at "+path, err)
	}
	m := &manifest{path: path}
	inRows, inRow := false, false
	for i, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		text, n := strings.TrimSpace(line), i+1
		if text == "" || text[0] == '#' {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			if !inRows {
				return nil, m.refuse(n, text, "indented content outside the rows: block")
			}
			if rest, starts := strings.CutPrefix(text, "- "); starts {
				m.rows = append(m.rows, row{line: n})
				text, inRow = strings.TrimSpace(rest), true
			}
			if !inRow {
				return nil, m.refuse(n, text, "a row field before any `- ` row start")
			}
			if err := m.rowField(n, text); err != nil {
				return nil, err
			}
			continue
		}
		inRows, inRow = false, false
		key, value, ok := keyValue(text)
		switch {
		case ok && key == "authorized-by":
			m.authorizedBy = value
		case ok && key == "manifest-sha256":
			m.declared = strings.TrimPrefix(strings.ToLower(value), "sha256:")
		case ok && key == "rows" && value != "":
			return nil, m.refuse(n, text, "rows: must introduce a block list, not an inline value")
		case ok && key == "rows":
			inRows = true
		default:
			return nil, m.refuse(n, text, "unknown top-level key — accepted: authorized-by, manifest-sha256, rows")
		}
	}
	return m, m.check()
}

func keyValue(text string) (key, value string, ok bool) {
	key, value, ok = strings.Cut(text, ":")
	value = strings.TrimSpace(value)
	if n := len(value); n >= 2 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
		value = value[1 : n-1]
	}
	return strings.ToLower(strings.TrimSpace(key)), value, ok
}

func (m *manifest) rowField(n int, text string) (err error) {
	r := &m.rows[len(m.rows)-1]
	key, value, ok := keyValue(text)
	switch {
	case ok && key == "issue":
		if r.issue, err = strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(value), "#")); err != nil || r.issue <= 0 {
			return kit.Refused("refused: row issue must be a positive item number, got " + kit.StripControl(value))
		}
	case ok && key == "mode":
		r.mode = strings.ToLower(value)
	case ok && key == "target":
		r.target = value
	case ok && key == "mined":
		r.mined = value
	default:
		return m.refuse(n, text, "unknown row key — accepted: issue, mode, target, mined")
	}
	return nil
}

func (m *manifest) check() error {
	if strings.TrimSpace(m.authorizedBy) == "" {
		return kit.Refused("refused: the manifest carries no `authorized-by:` comment URL. " +
			"A batch close with no authorizing human artifact is the thing this tool exists to prevent; " +
			"there is no flag that supplies one.")
	}
	if len(m.rows) == 0 {
		return kit.Refused("refused: the manifest lists no rows")
	}
	for _, r := range m.rows {
		switch {
		case r.issue == 0:
			return m.refuse(r.line, "", "row has no `issue:`")
		case !slices.Contains(rowModes, r.mode):
			return m.refuse(r.line, "mode: "+r.mode, "unknown mode — a manifest row is one of: "+strings.Join(rowModes, " | "))
		case r.mode != reviewRequest && strings.TrimSpace(r.target) == "":
			return m.refuse(r.line, "", "the "+r.mode+" lane requires a `target:`")
		case r.mode == duplicate && strings.TrimSpace(r.mined) == "":
			return m.refuse(r.line, "", "a duplicate row requires `mined:`")
		}
	}
	return nil
}

// authorized reads the human's comment and holds it to exactly these rows.
func (m *manifest) authorized() (forge.Comment, error) {
	c, err := readPermalink(m.authorizedBy)
	if err == nil {
		err = requireHuman(c, "the manifest authorization")
	}
	if err != nil {
		return c, err
	}
	digest := m.digest()
	if m.declared != "" && !strings.EqualFold(m.declared, digest) {
		return c, kit.Refusedf("refused: manifest declares sha256 %s but its rows hash to %s — the file changed after it "+
			"declared its digest", kit.StripControl(m.declared), digest)
	}
	if !strings.Contains(strings.ToLower(c.Body), digest) {
		return c, kit.Refusedf("refused: the authorizing comment does not carry this manifest's digest (sha256 %s), so it "+
			"authorizes some other row set — or none. Authorization binds to exact content: a row "+
			"added after the human looked must invalidate it. Ask for a comment containing:\n"+
			"    deskclose-manifest approved sha256:%s", digest, digest)
	}
	return c, nil
}

func runManifest(args []string) error {
	c := newCall(manifestVerb)
	file := c.String("file", "", "path to the manifest")
	from := c.Int("resume-from", 0, "skip rows before this issue number (resume a stopped run)")
	maxWait := c.Duration("max-wait", 90*time.Minute, "total time to spend waiting on rate limits before exiting with a resume point")
	items, err := c.split(args)
	if err != nil {
		return err
	}
	if len(items) > 0 {
		return kit.Refused("refused: manifest takes no positional arguments (rows come from --file)")
	}
	if err := requireRepo(c.repo); err != nil {
		return err
	}
	if strings.TrimSpace(*file) == "" {
		return kit.Refused("refused: manifest requires --file <manifest.yaml>")
	}
	m, err := parseManifest(*file)
	if err != nil {
		return err
	}
	g, err := authorize(c.rulings)
	if err != nil {
		return err
	}
	by, err := m.authorized()
	if err != nil {
		return err
	}
	fmt.Printf("authorized\t%s\tby=%s\tdigest=%s\trows=%d\n", kit.StripControl(by.URL), kit.StripControl(by.Author.Login), m.digest(), len(m.rows))
	return m.run(c, g, *from, *maxWait)
}

func (m *manifest) run(c *call, g grant, from int, maxWait time.Duration) error {
	started := from <= 0
	var waited time.Duration
	for i, r := range m.rows {
		item := shown(c.repo, r.issue, "")
		if started = started || r.issue == from; !started {
			fmt.Printf("skip-before-resume\t%s\t(row %d)\n", item, i+1)
			continue
		}
		for {
			err := request{act: &act{lane: r.mode, repo: c.repo, number: r.issue, dry: c.dry}, target: r.target, mined: r.mined, grant: g}.close()
			if err == nil {
				break
			}
			wait := kit.RetryAfterOf(err)
			if wait <= 0 {
				wait = time.Minute
			}
			state, why := "", ""
			switch {
			case !kit.IsRateLimited(err):
				state, why = "stopped", kit.StripControl(err.Error())
			case waited+wait > maxWait:
				state, why = "paused", fmt.Sprintf("waited %s of %s", waited, maxWait)
			}
			if state != "" {
				fmt.Printf("%s\trow %d of %d\t%s\t%s\n", state, i+1, len(m.rows), item, why)
				fmt.Printf("resume with: deskclose manifest -R %s --file %s --resume-from %d\n", c.repo, m.path, r.issue)
				return err
			}
			fmt.Printf("rate-limited\t%s\twaiting %s then retrying THIS row (not skipping it)\n", item, wait)
			time.Sleep(wait)
			waited += wait
		}
	}
	if !started {
		return kit.Refusedf("refused: --resume-from %d names no row in %s — refusing rather than running the whole batch "+
			"from the top", from, m.path)
	}
	fmt.Printf("done\t%d rows\n", len(m.rows))
	return nil
}

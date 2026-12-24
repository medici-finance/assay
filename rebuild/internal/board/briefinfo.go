package board

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// briefInfo is what `statusgen brief` says about one brief: its frontmatter and its row on the board.
type briefInfo struct {
	Key         string            `json:"key"`
	File        string            `json:"file"`
	Schema      string            `json:"schema"`
	Title       string            `json:"title"`
	Wave        int               `json:"wave"`
	Effort      string            `json:"effort"`
	Gate        string            `json:"gate"`
	Risk        map[string]string `json:"risk"`
	ExecTier    string            `json:"exec_tier"`
	ExecTierWhy string            `json:"exec_tier_why"`
	Depends     []string          `json:"depends"`
	Unblocks    []string          `json:"unblocks"`
	Issues      []int             `json:"issues"`
	Row         *briefInfoRow     `json:"row"`
}

type briefInfoRow struct {
	Status   string `json:"status"`
	Verified string `json:"verified"`
	Reviewed string `json:"reviewed"`
	Wave     int    `json:"wave"`
	Effort   string `json:"effort"`
}

// BriefInfo is `statusgen brief`. Its flags may stand anywhere among the keys, so it reads the line itself.
func BriefInfo(args []string, stdout, stderr io.Writer) int {
	say := func(format string, a ...any) { fmt.Fprintf(stderr, "brief: "+format+"\n", a...) }
	root, text, verified, attributed, forge := ".", false, false, false, false
	var keys []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		value, isRoot := strings.CutPrefix(strings.TrimPrefix(arg, "-"), "-root=")
		if !isRoot {
			value, isRoot = strings.CutPrefix(arg, "-root=")
		}
		switch {
		case isRoot:
			root = value
		case in(arg, "--root", "-root"):
			if i++; i >= len(args) {
				say("--root needs a value")
				return 2
			}
			root = args[i]
		case arg == "--acceptance-forge":
			forge = true
		case arg == "--check-attribution":
			attributed = true
		case arg == "--check-verified":
			verified = true
		case in(arg, "--json", "-json"):
			text = false
		case in(arg, "--text", "-text"):
			text = true
		case in(arg, "-h", "--help"):
			fmt.Fprintln(stderr, "usage: statusgen brief [--root DIR] [--json|--text] [--check-verified [--check-attribution]] <stream>/<NN> [<stream>/<NN> ...]")
			return 2
		case strings.HasPrefix(arg, "-"):
			say("unknown flag %q", arg)
			return 2
		default:
			keys = append(keys, arg)
		}
	}
	if attributed && !verified {
		say("--check-attribution requires --check-verified")
		return 2
	}
	if len(keys) == 0 {
		say("need at least one <stream>/<NN> key")
		return 2
	}
	v := NewView(root, LoadConfig(false), Options{Approvals: forge})
	defer v.git.close()
	var infos []*briefInfo
	code := 0
	for _, key := range keys {
		info, err := v.briefInfo(key)
		if err != nil {
			code = 2
			say("%v", err)
			continue
		}
		worst := 0
		if verified {
			if err = v.verifiedInfo(info); err != nil {
				worst = 1
			}
		}
		if err == nil && attributed {
			worst, err = v.attributedInfo(info)
		}
		if err != nil {
			code = max(code, worst)
			say("%s: %v", key, err)
			continue
		}
		infos = append(infos, info)
		say("resolved %s -> %s", key, info.File)
	}
	if code != 0 {
		return code
	}
	if text {
		for i, info := range infos {
			if i > 0 {
				fmt.Fprintln(stdout)
			}
			info.print(stdout)
		}
		return 0
	}
	var answer any = infos
	if len(infos) == 1 {
		answer = infos[0]
	}
	raw, err := json.MarshalIndent(answer, "", "  ")
	if err != nil {
		say("rendering JSON: %v", err)
		return 2
	}
	fmt.Fprintln(stdout, string(raw))
	return 0
}

var briefKeyNumRe = regexp.MustCompile(`^[0-9]+[a-z]?$`)

func (v *View) briefInfo(key string) (*briefInfo, error) {
	stream, num, _ := strings.Cut(key, "/")
	if stream == "" || !briefKeyNumRe.MatchString(num) {
		return nil, fmt.Errorf("invalid key %q: want <stream>/<NN>", key)
	}
	dir := filepath.Join("docs", "streams", stream)
	entries, err := v.readDir(v.path(dir))
	var names []string
	for _, e := range entries {
		if n, ok := briefNum(e.Name()); ok && n == num && !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	if err != nil || len(names) == 0 {
		return nil, fmt.Errorf("no brief file for %s", key)
	}
	if len(names) > 1 {
		return nil, fmt.Errorf("multiple brief files for %s: %s", key, strings.Join(names, ", "))
	}
	file := filepath.Join(dir, names[0])
	info := &briefInfo{Key: key, File: filepath.ToSlash(file), Schema: "legacy", Risk: map[string]string{}, Depends: []string{}, Unblocks: []string{}, Issues: []int{}}
	bf, err := v.brief(v.path(file))
	if err != nil {
		return nil, fmt.Errorf("%s: %v", key, err)
	}
	if bf != nil {
		info.Schema, info.Title, info.Wave, info.Effort, info.Gate = bf.Schema, bf.Title, bf.Wave, bf.Effort, bf.Gate
		info.ExecTier, info.ExecTierWhy = bf.ExecTier, bf.ExecTierWhy
		info.Depends, info.Unblocks = append(info.Depends, bf.Depends...), append(info.Unblocks, bf.Unblocks...)
		info.Issues = append(info.Issues, bf.Issues...)
		maps.Copy(info.Risk, bf.Risk)
	}
	raw, err := v.read(v.path(filepath.Join(dir, "README.md")))
	if os.IsNotExist(err) {
		return info, nil
	}
	var body string
	var rows []Brief
	if err == nil {
		_, body, err = briefdoc.Split(string(raw))
	}
	if err == nil {
		rows, err = parseBriefTable(body)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: reading board row: %v", key, err)
	}
	if i := slices.IndexFunc(rows, func(b Brief) bool { return b.Num == num }); i >= 0 {
		b := rows[i]
		info.Row = &briefInfoRow{b.Status, b.Verified, b.Reviewed, b.Wave, b.Effort}
	}
	return info, nil
}

func (info *briefInfo) print(w io.Writer) {
	var risks, issues []string
	for _, k := range slices.Sorted(maps.Keys(info.Risk)) {
		risks = append(risks, k+"="+info.Risk[k])
	}
	for _, n := range info.Issues {
		issues = append(issues, fmt.Sprint(n))
	}
	lines := []any{"key", info.Key, "file", info.File, "schema", info.Schema, "title", info.Title, "wave", info.Wave, "effort", info.Effort,
		"gate", info.Gate, "risk", strings.Join(risks, " "), "exec_tier", info.ExecTier, "exec_tier_why", info.ExecTierWhy,
		"depends", strings.Join(info.Depends, " "), "unblocks", strings.Join(info.Unblocks, " "), "issues", strings.Join(issues, " ")}
	if r := info.Row; r == nil {
		lines = append(lines, "row", "null")
	} else {
		lines = append(lines, "row.status", r.Status, "row.verified", r.Verified, "row.reviewed", r.Reviewed, "row.wave", r.Wave, "row.effort", r.Effort)
	}
	for i := 0; i < len(lines); i += 2 {
		fmt.Fprintf(w, "%s: %v\n", lines[i], lines[i+1])
	}
}

// verifiedInfo is whether the brief's verified row stands on what its file records.
func (v *View) verifiedInfo(info *briefInfo) error {
	if info.Row == nil {
		return fmt.Errorf("verified outcome requires a board row")
	}
	a := &artifacts{path: v.path(info.File)}
	raw, err := v.read(a.path)
	if err != nil {
		return fmt.Errorf("cannot read execution witnesses: %w", err)
	}
	a.verify, a.evidence = sectionsOf(string(raw))
	a.risky = (&BriefFile{Risk: info.Risk}).anyRisk()
	_, err = v.closed(info.Key, info.Row.Status, info.Row.Verified, a)
	return err
}

// attributedInfo is whether the brief's Evidence was committed by the verifier's own account. code 2 is could-not-check.
func (v *View) attributedInfo(info *briefInfo) (code int, err error) {
	if known := Schemas(); !in(info.Schema, known...) {
		return 2, fmt.Errorf("cannot check attribution for schema %q: supported schemas are %s", info.Schema, strings.Join(known, ", "))
	}
	who, why := v.cfg.actors()
	if why != "" {
		return 2, fmt.Errorf("cannot check attribution: %s", why)
	}
	raw, err := v.read(v.path(info.File))
	if err != nil {
		return 2, fmt.Errorf("cannot read attribution source: %w", err)
	}
	start, end, ok := evidenceLines(string(raw))
	if !ok {
		return 2, fmt.Errorf("cannot locate Evidence attribution range")
	}
	row := &actorRow{id: info.Key, rel: info.File, start: start, end: end}
	row.lines, row.err = v.blame(row.rel, start, end)
	row.settle(v, who, v.git.line("rev-parse", "--is-shallow-repository") == "true")
	switch {
	case row.err != nil:
		return 2, fmt.Errorf("cannot check attribution: %w", row.err)
	case row.hidden:
		return 2, fmt.Errorf("cannot check attribution: blame bottomed out at the shallow/grafted boundary commit, so the backing commit is unreachable (behind the `.git/shallow` graft) rather than absent — authorship cannot be established (could-not-check, not unbacked)")
	case row.kind != actorAccepted:
		return 1, fmt.Errorf("Evidence attribution rejected: %s", row.why)
	}
	return 0, nil
}

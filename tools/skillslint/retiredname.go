package main

// retired-name gate (desk-tools/53): the review loop was renamed from
// pr-review-desk to review-desk. The old name stays a permanent ALIAS wherever a
// loop name is read, so it legitimately survives in the registry, the closed role
// sets, the normalizers, the alias-asserting tests, the redirect stub, the
// container image (kept by decision) and every historical record. Anywhere else
// it is a missed rename: a skill, a doc or a help text still telling a reader to
// use the retired name.
//
// The gate walks every file git knows about (tracked, plus untracked files that
// are not ignored, so a new file is checked before it is committed) and fails on
// a line naming the retired spelling outside the allowlist below. Every allowlist
// entry carries a one-line reason, and an entry that no longer covers any match is
// itself a failure, so the list cannot rot into a blanket exemption. There are two
// exceptions, which may go unused without being reported: the entry for the pending
// changelog fragments (retiredNameFragmentGlob), as each release aggregation removes
// every fragment, and the one for the generated board (retiredNameBoard), as each
// merge renders it anew. Either is one exact pattern held in one constant, which the
// allowlist row also uses, so it cannot reach any other entry: not changelog/README.md,
// a subdirectory or a non-.md file, all of which survive a release, nor another STATUS.md.

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// retiredNameTokens are the spellings the gate looks for: the hyphenated loop
// name and the underscored form used in environment keys (DESK_MODEL_*).
var retiredNameTokens = []string{"pr-review-desk", "pr_review_desk"}

// retiredNameAllow is one allowlist entry. Pattern is a repo-relative path, a
// directory prefix ending in "/", or a glob: path.Match syntax, where a "/**/"
// segment matches any number of directories (and the part after it must be a
// single path element).
type retiredNameAllow struct {
	Pattern string
	Reason  string
}

// retiredNameFragmentGlob covers the pending changelog fragments. The release
// workflow (tools/changelog/aggregate.py) aggregates the top-level changelog/*.md
// files other than README.md into CHANGELOG.md and then removes them; README.md,
// subdirectories and non-.md files stay. Only the allowlist entry with exactly
// this pattern, and retiredNameBoard, are not reported stale when they cover no
// match. Every other entry is, including any other pattern under changelog/.
const retiredNameFragmentGlob = "changelog/*.md"

// retiredNameBoard is the generated board. It is rendered anew on every merge and
// quotes the records, so whether it names the retired loop changes without a
// change to this list.
const retiredNameBoard = "STATUS.md"

// retiredNameTransient reports whether an unused entry with this pattern is
// expected rather than stale.
func retiredNameTransient(pattern string) bool {
	return pattern == retiredNameFragmentGlob || pattern == retiredNameBoard
}

// retiredNameAllowlist is the real allowlist. Keep each reason to one line.
var retiredNameAllowlist = []retiredNameAllow{
	// --- the gate itself
	{"tools/skillslint/retiredname.go", "the gate names the token it looks for"},
	{"tools/skillslint/retiredname_test.go", "the gate's own tests"},
	{"tools/skillslint/main.go", "the gate's summary line names the retired spelling"},
	{"tools/skillslint/stopcheck_test.go", "proves the skill stop check honours a held STOP.pr-review-desk"},

	// --- registry, normalizers and closed role sets that accept the alias
	{"tools/desk/internal/deskkit/loopnames.go", "the loop-name registry: review-desk's permanent alias"},
	{"tools/desk/internal/deskkit/addressto.go", "folds to:pr-review-desk onto the reviewer addressee"},
	{"tools/desk/internal/deskkit/roletoken.go", "documents the alias minting the reviewer token"},
	{"tools/desk/internal/tick/grammar.go", "tick grammar accepts the retired role"},
	{"tools/desk/internal/comms/laneacl.go", "self-message check folds the alias"},
	{"tools/desk/internal/cellcontainer/config.go", "refuses role secrets naming both spellings"},
	{"tools/desk/internal/weight/weight.go", "weight baseline maps the renamed skill path to its old path"},
	{"tools/desk/cmd/cellctl/cell.go", "cellctl's retired role-name map"},
	{"tools/desk/cmd/cellctl/up.go", "comment on the normalized role reaching up"},
	{"tools/desk/cmd/cellctl/up_converge.go", "normalizes the retired role argument"},
	{"tools/desk/cmd/commsloop/roleprofile.go", "the alias selects the same comms profile"},
	{"tools/desk/cmd/deskwt/cli.go", "help text: the retired role still resolves"},
	{"tools/desk/cmd/deskwt/roleinit.go", "adopts a session's worktree under the old prefix"},
	{"tools/desk/cmd/issueboard/board.go", "inbox folding of the alias"},
	{"tools/desk/cmd/issueboard/main.go", "--loop accepts the alias"},
	{"tools/desk/cmd/scanloop/exitrecord.go", "intake-exit closed role set keeps the alias"},
	{"tools/desk/cmd/scanloop/landverb.go", "clip width sized to the longest role name"},
	{"deskcore/issueflow/handoff.go", "handoff closed role set keeps the alias"},
	{"statusgen/tree/registers.go", "intake-exit closed role set keeps the alias"},
	{"perfdata/context.go", "performance-event role enum keeps the alias"},
	{"perfrec/context.go", "performance-record role set keeps the alias"},
	{"perfrec/V3.md", "documents the alias in the role set"},
	{"schemas/perf-v4.json", "schema role enum keeps the alias so old records validate"},
	{"schemas/performance-event-v1.json", "schema role enum keeps the alias so old records validate"},
	{"spec/intake-exit-v1.md", "spec role set documents the alias"},
	{"spec/performance-event-v1.md", "spec role set documents the alias"},
	{"spec/registers-v1.md", "spec role set documents the alias"},
	{"tools/skillslint/conformance.go", "history note: a skill since renamed"},
	{"tools/skillslint/README.md", "history note: a skill since renamed"},

	// --- tests and fixtures that feed the retired name as an input
	{"tools/desk/**/*_test.go", "tests feed the retired name to prove it still folds or still parses"},
	{"tools/desk/internal/deskkit/testdata/", "recorded fixtures captured under the old name"},
	{"deskcore/issueflow/handoff_test.go", "asserts the alias stays in the role set"},
	{"statusgen/report/exits_test.go", "an entry triaged under the old role name still exports"},
	{"statusgen/cli/triaged_test.go", "asserts that lint still takes the old role name"},
	{"tools/skillslint/conformance_test.go", "asserts both names are valid skill names"},
	{"comms/contract/testdata/legacy/", "legacy envelopes written under the old role name"},
	{"tools/cellctl/testdata/cellctl-shell-oracle.sh", "shell oracle mirrors cellctl's alias folding"},
	{"tools/cellctl/tests/review-desk-alias.test.sh", "asserts cellctl folds the alias"},

	// --- the redirect stub, the skill's stop check, and harness bindings
	{"plugins/assay/skills/pr-review-desk/", "the deprecated redirect stub"},
	{".cursor/skills/pr-review-desk/", "generated Cursor mirror of the stub"},
	{"plugins/assay/skills/review-desk/SKILL.md", "stop check also tests STOP.pr-review-desk"},
	{".cursor/skills/review-desk/SKILL.md", "generated Cursor mirror of the skill's stop check"},
	{"plugins/assay/skills/README.md", "lists the stub"},
	{"plugins/assay/codex/packaging.md", "packaging roster lists the stub directory"},
	{"plugins/assay/cursor/packaging.md", "packaging roster lists the stub directory"},
	{"plugins/assay/references/claude-code.md", "binding row for the stub"},
	{"plugins/assay/references/codex.md", "binding row for the stub"},
	{"plugins/assay/references/cursor.md", "binding row for the stub"},
	{"plugins/assay/references/desk-shell.md", "documents the alias"},
	{".cursor/references/", "generated Cursor mirror of the references"},
	{".cursor/assay-managed.json", "generated Cursor manifest lists the stub"},
	{"plugins/assay/scripts/", "monitor and tick scripts accept the retired loop name, and their tests prove it"},
	{"components/KEYS.md", "component key table lists the stub"},
	{"tools/desk/README.md", "documents the alias and a legacy file path"},
	{"docs/cellctl.md", "documents the retired DESK_MODEL key still honoured"},
	{"docs/skill-naming.md", "the naming record of the rename itself"},
	{"docs/codex-smoke-protocol.md", "Step 3 lists the alias stub skill, which still ships"},

	// --- the container image keeps its name until a separate decision
	{"containers/pr-review-desk/", "image directory keeps its name"},
	{"containers/README.md", "names the image directory and image loop"},
	{"containers/compose.yaml", "compose service and image name"},
	{"containers/desk-run.sh", "launcher argument names the image"},
	{"containers/desk-run.test.sh", "launcher tests name the image"},
	{"containers/k8s/", "kube manifests and compatibility contract name the image"},
	{"docs/docker.md", "names the image and compose services"},
	{"docs/release-images.md", "published image names"},
	{"docs/kubernetes-compatibility-preparation.md", "kube compatibility contract names the image role"},
	{"tools/desk/internal/kubecompat/profile.go", "kube compatibility role set names the image"},
	{"tools/pairedversions/", "paired-version candidate roles name the image"},
	{"tools/release/", "release image contract names the image"},

	// --- historical records, never rewritten
	{"docs/streams/", "historical briefs, findings and verify outcomes"},
	{"docs/quality/", "historical quality records"},
	{"docs/codex-smoke-runs/", "dated smoke-run records"},
	{"statusgen/testdata/flipcorpus/", "Evidence copied as landed from docs/streams; never reworded"},
	{"spec/workflow-patterns/implementation-v1.yaml", "versioned pattern; instances pin its digest, so even a comment edit breaks them"},
	{"workflow/contract/testdata/instances/root/spec/workflow-patterns/", "byte copy of the digest-pinned pattern"},
	{"workflow/contract/testdata/patterns/", "pattern fixtures kept byte-aligned with the digest-pinned pattern"},
	{"CHANGELOG.md", "release history"},
	{retiredNameFragmentGlob, "pending changelog fragments describe the rename; may go unused, each release removes them"},
	{"plugins/assay/PARITY.md", "parity history"},
	{"plugins/assay/RELEASE-NOTES.md", "release history"},
	{"plugins/assay/SOURCES.yaml", "provenance notes"},
	{retiredNameBoard, "generated board, quotes the historical records; may go unused, as each merge renders it anew"},
}

// retiredNameMatch reports whether rel (slash-separated) matches pattern.
func retiredNameMatch(pattern, rel string) bool {
	if strings.HasSuffix(pattern, "/") {
		return strings.HasPrefix(rel, pattern)
	}
	if i := strings.Index(pattern, "/**/"); i >= 0 {
		prefix, tail := pattern[:i+1], pattern[i+4:]
		if !strings.HasPrefix(rel, prefix) {
			return false
		}
		ok, _ := path.Match(tail, path.Base(rel))
		return ok
	}
	if strings.ContainsAny(pattern, "*?[") {
		ok, _ := path.Match(pattern, rel)
		return ok
	}
	return pattern == rel
}

// retiredNameFiles lists the repo-relative files to scan: from git when root is a
// work tree, otherwise a filesystem walk that skips .git.
func retiredNameFiles(root string) ([]string, error) {
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		cmd := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("git ls-files under %s: %w", root, err)
		}
		var files []string
		for _, f := range strings.Split(string(out), "\x00") {
			if f != "" {
				files = append(files, f)
			}
		}
		return files, nil
	}
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return rerr
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files, err
}

// RetiredNameIssues scans root for the retired review-loop name outside allow.
// It returns the number of files scanned and one Issue per offending line
// (Path "file:line") plus one per stale allowlist entry. An unused
// retiredNameFragmentGlob or retiredNameBoard entry is not stale. A missing or
// empty root is an error: a scan that read nothing proved nothing.
func RetiredNameIssues(root string, allow []retiredNameAllow) (checked int, issues []Issue, err error) {
	info, serr := os.Stat(root)
	if serr != nil || !info.IsDir() {
		return 0, nil, fmt.Errorf("no directory at %s — nothing to scan, which is never a pass", root)
	}
	files, err := retiredNameFiles(root)
	if err != nil {
		return 0, nil, err
	}
	if len(files) == 0 {
		return 0, nil, fmt.Errorf("no files under %s — nothing to scan, which is never a pass", root)
	}
	sort.Strings(files)
	used := make([]bool, len(allow))
	for _, rel := range files {
		raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil {
			if os.IsNotExist(rerr) {
				continue // deleted in the work tree but still in the index
			}
			issues = append(issues, Issue{Path: rel, Msg: fmt.Sprintf("cannot read: %v", rerr)})
			continue
		}
		checked++
		if bytes.IndexByte(raw, 0) >= 0 {
			continue // binary
		}
		hit := false
		for _, t := range retiredNameTokens {
			if bytes.Contains(raw, []byte(t)) {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		allowed := false
		for i, a := range allow {
			if retiredNameMatch(a.Pattern, rel) {
				used[i] = true
				allowed = true
			}
		}
		if allowed {
			continue
		}
		for n, line := range strings.Split(string(raw), "\n") {
			for _, t := range retiredNameTokens {
				if strings.Contains(line, t) {
					issues = append(issues, Issue{
						Path: fmt.Sprintf("%s:%d", rel, n+1),
						Msg:  fmt.Sprintf("names the retired review loop %q; use review-desk, or add an allowlist entry with a reason in tools/skillslint/retiredname.go if this is an alias site or a record", t),
					})
					break
				}
			}
		}
	}
	for i, a := range allow {
		if !used[i] && !retiredNameTransient(a.Pattern) {
			issues = append(issues, Issue{
				Path: "tools/skillslint/retiredname.go",
				Msg:  fmt.Sprintf("stale allowlist entry %q (%s): no file it covers names the retired review loop; remove it", a.Pattern, a.Reason),
			})
		}
	}
	return checked, issues, nil
}

package board

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/git"
)

// `delivery-bind --dry-run` shows how a commit on main would be bound to the brief it delivered: from the brief as it was
// committed, the pull request as reviewed and merged, and the files both the brief and the commit name. It writes nothing.

const committedFileLimit = 16 << 20

type deliveryBinding struct {
	Preview    bool     `json:"preview"`
	Repository string   `json:"repository"`
	Brief      string   `json:"brief"`
	Version    int      `json:"version"`
	PR         int      `json:"pr"`
	Delivery   string   `json:"delivery"`
	Parent     string   `json:"first_parent"`
	ReviewHead string   `json:"review_head"`
	Verify     string   `json:"verify_sha256"`
	Files      []string `json:"matching_paths"`
	parents    []string
	file       *BriefFile
	v          *View
}

func DeliveryBind(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("delivery-bind", stderr)
	root := fs.String("root", ".", "repository root")
	brief := fs.String("brief", "", "brief as <stream>/<NN>")
	pr := fs.Int("pr", 0, "merged GitHub pull request number")
	delivery := fs.String("delivery", "", "full SHA of the observed main integration commit")
	dryRun := fs.Bool("dry-run", false, "plan one prospective binding without writing a ref or granting credit")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	b := &deliveryBinding{Preview: true, Brief: *brief, PR: *pr, Delivery: *delivery, v: NewView(*root, nil, Options{})}
	defer b.v.git.close()
	err := errors.New("requires --dry-run and accepts only named flags")
	if *dryRun && fs.NArg() == 0 {
		err = b.plan(stderr)
	}
	if err == nil {
		err = json.NewEncoder(stdout).Encode(b)
	}
	if err != nil {
		fmt.Fprintf(stderr, "delivery-bind: could-not-check: %v\n", err)
		return 2
	}
	return 0
}

func (b *deliveryBinding) plan(stderr io.Writer) error {
	if err := b.readCommit(); err != nil {
		return err
	}
	if b.v.cfg = LoadConfig(inCI()); len(b.v.cfg.Problems) != 0 {
		return errors.New("the effective roster could not be read")
	}
	token := strings.TrimSpace(os.Getenv("GH_TOKEN"))
	if token == "" {
		return errors.New("a GitHub read credential in GH_TOKEN is required")
	}
	fmt.Fprintf(stderr, "delivery-bind: checking %s PR #%d\n", b.Repository, b.PR)
	return b.readPull(b.v.newCloser(token))
}

// committed reads a plain file of the delivery.
func (b *deliveryBinding) committed(name string) (string, bool) {
	entry, err := b.v.history("ls-tree", "-z", b.Delivery, "--", name)
	mode, _, _ := strings.Cut(entry, " ")
	if err != nil || !in(mode, "100644", "100755") {
		return "", false
	}
	size, err := b.v.history("cat-file", "-s", b.Delivery+":"+name)
	if n, bad := strconv.Atoi(strings.TrimSpace(size)); err != nil || bad != nil || n > committedFileLimit {
		return "", false
	}
	text, err := b.v.history("cat-file", "blob", b.Delivery+":"+name)
	return text, err == nil
}

// readCommit finds the brief in the delivery, which must be both the checkout and the main branch as last fetched.
func (b *deliveryBinding) readCommit() error {
	v := b.v
	stream, num, ok := briefKey(b.Brief)
	if !ok || b.Brief != stream+"/"+num || !objectIDRe.MatchString(b.Delivery) || b.PR < 1 {
		return errors.New("requires a canonical --brief, positive --pr and full --delivery commit SHA")
	}
	real, err := filepath.Abs(v.root)
	if err == nil {
		real, err = filepath.EvalSymlinks(real)
	}
	top, plain := git.PlainRepository(real)
	if kind, bad := v.history("cat-file", "-t", b.Delivery); err != nil || alteredGit() != "" || !plain || bad != nil || strings.TrimSpace(kind) != "commit" {
		return errors.New("cannot open the delivery in the canonical Git reader")
	}
	if top != real {
		return errors.New("--root must name the repository root")
	}
	for _, rev := range []string{"HEAD", "refs/remotes/origin/main"} {
		if at, err := v.history("rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}"); err != nil || strings.TrimSpace(at) != b.Delivery {
			return errors.New("the delivery must equal checkout HEAD and the observed origin/main tip")
		}
	}
	if b.Repository, err = v.recordRepo(); err != nil || !siblingRepoRe.MatchString(b.Repository) {
		return errors.New("cannot identify the checkout's GitHub owner and repository")
	}
	parents, err := v.history("rev-parse", b.Delivery+"^@") // a full object id, checked above
	if b.parents = strings.Fields(parents); err != nil || len(b.parents) < 1 || len(b.parents) > 2 {
		return errors.New("expected one integration parent or two merge parents")
	}
	b.Parent = b.parents[0]
	names, err := v.history("ls-tree", "-r", "--name-only", "-z", b.Delivery)
	if err != nil {
		return errors.New("cannot enumerate the delivery tree")
	}
	rel := ""
	for name := range strings.SplitSeq(names, "\x00") {
		if n, named := briefNum(name); !named || n != num || path.Dir(name) != "docs/streams/"+stream {
			continue
		}
		if rel != "" {
			return errors.New("the brief must resolve to one regular file in the committed delivery")
		}
		rel = name
	}
	if rel == "" {
		return errors.New("the brief is absent from the committed delivery")
	}
	raw, ok := b.committed(rel)
	if !ok {
		return errors.New("cannot read the delivered brief as a regular blob within the size limit")
	}
	b.file, err = parseBrief(rel, raw, v.pinnedVersion)
	if err != nil || b.file == nil || canonicalKey(b.file.Brief) != b.Brief || b.file.Version < 1 || strings.TrimSpace(b.file.Verify) == "" {
		return errors.New("the delivered brief must have a matching ID, a version and a Verify table")
	}
	b.Version, b.Verify = b.file.Version, fmt.Sprintf("%x", sha256.Sum256([]byte(b.file.Verify)))
	return nil
}

// claimed refuses a brief whose delivery: list does not say that this pull request delivers all of it.
func (b *deliveryBinding) claimed() error {
	if len(b.file.Delivery) == 0 {
		return nil
	}
	raw, ok := b.committed(registryFile)
	if !ok {
		return errors.New("cannot resolve committed delivery claims without the repository registry")
	}
	read := parseAliases([]byte(raw), registryFile, nil)
	if read.err != nil {
		return errors.New("cannot read the committed repository registry")
	}
	covers := ""
	for _, c := range b.file.Delivery {
		n, here, why := claimedPull(c.In, b.Repository, read.reg, nil)
		if why != "" {
			return errors.New("a committed delivery claim could not be resolved")
		}
		if here && n == b.PR {
			covers = c.Covers
		}
	}
	if covers != "full" {
		return errors.New("declared deliveries require an explicit full claim for this PR")
	}
	return nil
}

func (b *deliveryBinding) readPull(c *closer) error {
	if len(c.accepts) == 0 || c.notes {
		return errors.New("a GitHub reviewer App must be configured")
	}
	if err := b.claimed(); err != nil {
		return err
	}
	c.repo, c.key = b.Repository, b.Brief
	p, got, records := c.candidate(closing{brief: b.Brief}, b.PR)
	switch b.ReviewHead = got.sha; {
	case records || p.shape != nil:
		return errors.New("the PR has no proven delivery diff")
	case got.state != closeDone || p.mergedAt.IsZero():
		return errors.New("the PR needs known merge time and reviewer approval at its merged head")
	case p.base != "main" || p.trunk != "main" || p.merge != b.Delivery || !objectIDRe.MatchString(got.sha) || p.tip != got.sha,
		len(b.parents) == 2 && b.parents[1] != got.sha:
		return errors.New("the landed main commit and reviewed head do not match the integration event")
	case len(b.parents) == 1 && p.commits != 1:
		return errors.New("one-parent delivery requires exactly one confirmed PR commit to establish the first parent")
	}
	if verdict, _ := c.delivers(p, b.Brief); verdict != credits {
		return errors.New("the PR body and diff do not attribute this delivery to the brief")
	}
	if why := c.bodyChanged(b.PR, p.mergedAt); why != "" {
		return errors.New("cannot establish the PR body at merge: " + why)
	}
	landed, err := b.v.history("diff", "--name-only", "--no-renames", "-z", "--end-of-options", b.Parent, b.Delivery, "--")
	if err != nil {
		return errors.New("cannot read the first-parent delivery diff")
	}
	c.splitDeclared(b.file)
	changed := strings.Split(landed, "\x00")
	for _, f := range slices.Concat(p.files, p.was) {
		if c.declared && slices.Contains(changed, f) && c.touches(&deliveredPull{files: []string{f}}) {
			addOnce(&b.Files, f)
		}
	}
	if len(b.Files) == 0 {
		return errors.New("the PR and landed diff do not share a declared delivery path")
	}
	slices.Sort(b.Files)
	return nil
}

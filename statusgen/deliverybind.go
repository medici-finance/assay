package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/medici-finance/assay/gitcore"
)

// prospectiveDelivery is the exact main integration event under inspection.
// The current tip anchors the plan; this path does not reconstruct history.
type prospectiveDelivery struct {
	root, repo, brief, delivery, parent string
	parents                             []string
	pr                                  int
	file                                *BriefFile
	objects                             *gitcore.Repo
}

// Bound the two metadata reads before their blobs are opened.
const deliveryMetadataLimit = 16 << 20

type deliveryBindingPlan struct {
	Preview      bool     `json:"preview"`
	Repository   string   `json:"repository"`
	Brief        string   `json:"brief"`
	Version      int      `json:"version"`
	PR           int      `json:"pr"`
	Delivery     string   `json:"delivery"`
	Parent       string   `json:"first_parent"`
	ReviewHead   string   `json:"review_head"`
	VerifyDigest string   `json:"verify_sha256"`
	Files        []string `json:"matching_paths"`
}

func runDeliveryBind(args []string, out, stderr io.Writer) int {
	fail := func(err error) int {
		_, _ = fmt.Fprintf(stderr, "delivery-bind: could-not-check: %v\n", err)
		return 2
	}
	flags := flag.NewFlagSet("delivery-bind", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root")
	brief := flags.String("brief", "", "brief as <stream>/<NN>")
	pr := flags.Int("pr", 0, "merged GitHub pull request number")
	delivery := flags.String("delivery", "", "full SHA of the observed main integration commit")
	dryRun := flags.Bool("dry-run", false, "plan one prospective binding without writing a ref or granting credit")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !*dryRun || flags.NArg() != 0 {
		return fail(fmt.Errorf("requires --dry-run and accepts only named flags"))
	}
	preview, err := readProspectiveDelivery(*root, *brief, *delivery, *pr)
	if err != nil {
		return fail(err)
	}
	scanSetToolClass(scanClassForMode(false))
	config := scanEffectiveConfig()
	if len(config.Problems) != 0 {
		return fail(fmt.Errorf("the effective roster could not be read"))
	}
	token := strings.TrimSpace(os.Getenv("GH_TOKEN"))
	if token == "" {
		return fail(fmt.Errorf("a GitHub read credential in GH_TOKEN is required"))
	}
	if _, err := fmt.Fprintf(stderr, "delivery-bind: checking %s PR #%d\n", preview.repo, preview.pr); err != nil {
		return fail(err)
	}
	plan, err := planDeliveryBinding(preview, ghModelFlipSource{githubToken: token}, modelReviewer())
	if err != nil {
		return fail(err)
	}
	if err := json.NewEncoder(out).Encode(plan); err != nil {
		return fail(err)
	}
	return 0
}

func readProspectiveDelivery(root, brief, delivery string, pr int) (prospectiveDelivery, error) {
	var input prospectiveDelivery
	stream, num, ok := briefStreamNum(brief)
	if !ok || brief != stream+"/"+num || !consumerCommit.MatchString(delivery) || pr < 1 {
		return input, fmt.Errorf("requires a canonical --brief, positive --pr and full --delivery commit SHA")
	}
	read := gitCoreForCommits(root, delivery)
	if read.err != nil || read.native != "" {
		return input, fmt.Errorf("cannot open the delivery in the canonical Git reader")
	}
	if read.prefix != "" {
		return input, fmt.Errorf("--root must name the repository root")
	}
	repo := coverageRepo{root: root}
	if shallow, ok := repo.IsShallow(); !ok || shallow {
		return input, fmt.Errorf("complete local Git history is required")
	}
	head, headOK := repo.ResolveCommit("HEAD")
	main, mainOK := repo.ResolveCommit("refs/remotes/origin/main")
	if !headOK || !mainOK || head != delivery || main != delivery {
		return input, fmt.Errorf("the delivery must equal checkout HEAD and the observed origin/main tip")
	}
	ownerRepo, err := attestationTrackingRepo(root)
	if err != nil || !validSiblingRepo(ownerRepo) {
		return input, fmt.Errorf("cannot identify the checkout's GitHub owner and repository")
	}
	parents, err := read.repo.ParentHashes(delivery)
	if err != nil || len(parents) < 1 || len(parents) > 2 || !consumerCommit.MatchString(parents[0]) {
		return input, fmt.Errorf("expected one integration parent or two merge parents")
	}
	entries, err := read.repo.TreeEntries(delivery, true, false)
	if err != nil {
		return input, fmt.Errorf("cannot enumerate the delivery tree")
	}
	var rel string
	for _, entry := range entries {
		id, _, briefPath := expectedBriefID(entry.Path)
		if !briefPath || id != brief || path.Dir(entry.Path) != "docs/streams/"+stream {
			continue
		}
		if rel != "" {
			return input, fmt.Errorf("the brief must resolve to one regular file in the committed delivery")
		}
		rel = entry.Path
	}
	if rel == "" {
		return input, fmt.Errorf("the brief is absent from the committed delivery")
	}
	raw, oversized, err := read.repo.FileAtBounded(delivery, rel, deliveryMetadataLimit)
	if err != nil || oversized {
		return input, fmt.Errorf("cannot read the delivered brief as a regular blob within the size limit")
	}
	file, ok, err := parseBriefFileBytes(rel, []byte(raw))
	if err != nil || !ok || canonicalBriefKey(file.Brief) != brief || file.Version < 1 || strings.TrimSpace(file.Verify) == "" {
		return input, fmt.Errorf("the delivered brief must have a matching ID, a version and a Verify table")
	}
	return prospectiveDelivery{
		root: root, repo: ownerRepo, brief: brief, delivery: delivery,
		parent: parents[0], parents: parents, pr: pr, file: file, objects: read.repo,
	}, nil
}

func planDeliveryBinding(input prospectiveDelivery, source modelFlipSource, reviewer reviewerIdentity) (deliveryBindingPlan, error) {
	var plan deliveryBindingPlan
	if !reviewer.configured() || reviewer.Forge != forgeGitHub {
		return plan, fmt.Errorf("a GitHub reviewer App must be configured")
	}
	if err := checkProspectiveDeliveryClaims(input); err != nil {
		return plan, err
	}
	g := candidateGate(modelFlipResult{Brief: input.brief}, input.pr, input.repo, source, reviewer)
	if g.evidence || g.shapeErr != nil {
		return plan, fmt.Errorf("the PR has no proven delivery diff")
	}
	if g.cand.Outcome != flipDone || g.mergedAt.IsZero() {
		return plan, fmt.Errorf("the PR needs known merge time and reviewer approval at its merged head")
	}
	if g.shape.BaseRef != "main" || g.shape.DefaultBranch != "main" || g.shape.MergeCommit != input.delivery ||
		!consumerCommit.MatchString(g.cand.SHA) || g.shape.HeadCommit != g.cand.SHA ||
		(len(input.parents) == 2 && input.parents[1] != g.cand.SHA) {
		return plan, fmt.Errorf("the landed main commit and reviewed head do not match the integration event")
	}
	// The final commit of a multi-commit rebase also has one parent. Its PR
	// merge SHA alone cannot establish the main tip before integration.
	if len(input.parents) == 1 && g.shape.CommitCount != 1 {
		return plan, fmt.Errorf("one-parent delivery requires exactly one confirmed PR commit to establish the first parent")
	}
	if verdict, _ := attributeCandidate(g.shape, input.brief); verdict != candidateCredit {
		return plan, fmt.Errorf("the PR body and diff do not attribute this delivery to the brief")
	}
	if why := trailerBodyProblem(input.pr, g.mergedAt, input.repo, source); why != "" {
		return plan, fmt.Errorf("cannot establish the PR body at merge: %s", why)
	}
	landed, ok := (coverageRepo{root: input.root}).DiffNames(input.parent, input.delivery)
	if !ok {
		return plan, fmt.Errorf("cannot read the first-parent delivery diff")
	}
	declared := briefFilesOf(input.file).forRepo(input.repo)
	paths := matchingDeliveryPaths(declared, g.shape, landed)
	if len(paths) == 0 {
		return plan, fmt.Errorf("the PR and landed diff do not share a declared delivery path")
	}
	return deliveryBindingPlan{
		Preview: true, Repository: input.repo, Brief: input.brief, Version: input.file.Version,
		PR: input.pr, Delivery: input.delivery, Parent: input.parent, ReviewHead: g.cand.SHA,
		VerifyDigest: verifyTableSHA256(input.file.Verify), Files: paths,
	}, nil
}

func checkProspectiveDeliveryClaims(input prospectiveDelivery) error {
	if len(input.file.Delivery) == 0 {
		return nil
	}
	const rel = "docs/streams/graph-repos.yaml"
	raw, oversized, err := input.objects.FileAtBounded(input.delivery, rel, deliveryMetadataLimit)
	if err != nil || oversized {
		return fmt.Errorf("cannot resolve committed delivery claims without the repository registry")
	}
	reg, err := parseGraphRepos([]byte(raw), rel)
	if err != nil {
		return fmt.Errorf("cannot read the committed repository registry")
	}
	cover := ""
	for _, claim := range input.file.Delivery {
		pr, here, why := resolveDeliveryRef(claim.In, input.repo, reg, "")
		if why != "" {
			return fmt.Errorf("a committed delivery claim could not be resolved")
		}
		if here && pr == input.pr {
			cover = claim.Covers
		}
	}
	if cover != "full" {
		return fmt.Errorf("declared deliveries require an explicit full claim for this PR")
	}
	return nil
}

func matchingDeliveryPaths(declared briefFiles, shape prShape, landed []string) []string {
	if !declared.declared {
		return nil
	}
	changed := map[string]bool{}
	for _, file := range landed {
		changed[file] = true
	}
	var matches []string
	for _, file := range slices.Concat(shape.Files, shape.RenamedFrom) {
		if changed[file] && declared.overlaps(prShape{Files: []string{file}}) {
			matches = append(matches, file)
		}
	}
	slices.Sort(matches)
	return slices.Compact(matches)
}

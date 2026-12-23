package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/statusgen/evaluation"
)

var consumerCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// noMarkerReason is deriveConsumerDelivery's answer when the committed Evidence
// names no delivery at all. It is the only answer that falls through to the
// history search; a malformed or unauthenticated marker is still a refusal.
const noMarkerReason = "the committed Evidence has no Verification-Table marker naming the delivery"

// deliveryConsumerExit evaluates the declared routes at a bounded historical
// delivery, including claims inherited from a separate authoring change. Ordinary
// branch mode retains its entry-inheritance protection for Evidence-only edits.
func deliveryConsumerExit(root, base, brief, delivery string) int {
	return consumerExit(runDeliveryConsumers(root, base, brief, delivery, nil))
}

// runDeliveryConsumers distinguishes an evaluated discrepancy from a refusal
// before any shell or CLI rendering. It never infers a result from log text.
func runDeliveryConsumers(root, base, brief, delivery string, probe *consumerRouteProbe) evaluation.BaseObservation {
	if probe != nil {
		probe.detected = false
		probe.samples = [3][]consumerVerdict{}
	}
	fail := func(err any) evaluation.BaseObservation {
		fmt.Fprintf(os.Stderr, "statusgen: --consumers --delivery: COULD-NOT-CHECK: %v\n", err)
		return evaluation.BaseUnavailable
	}
	if brief == "" || !consumerCommit.MatchString(delivery) || !consumerCommit.MatchString(base) {
		return fail("requires a named --brief and full immutable commit SHAs for --delivery and --base")
	}
	git := func(args ...string) (string, error) {
		out, err := historyGit(root, args...).Output()
		return strings.TrimSpace(string(out)), err
	}
	prefix, err := provenanceRootPrefix(root)
	if err != nil || prefix != "" {
		return fail("--root must name the repository root")
	}
	repo := coverageRepo{root: root}
	shallow, ok := repo.IsShallow()
	if !ok || shallow {
		return fail("complete local Git history is required (no fetch is attempted)")
	}
	out, err, supported := commitReadOutput(gitCoreForCommits(root, delivery), delivery)
	actual := strings.TrimSpace(string(out))
	if !supported {
		actual, err = git("rev-parse", "--verify", delivery+"^{commit}")
	}
	if err != nil || actual != delivery {
		return fail("delivery is not a commit in local history")
	}
	read := gitCoreForCommits(root, delivery)
	parent := ""
	if read.err != nil {
		err = read.err
	} else if read.native != "" {
		parent, err = git("rev-parse", "--verify", delivery+"^1")
	} else {
		parents, parentErr := read.repo.ParentHashes(delivery)
		err = parentErr
		if len(parents) != 0 {
			parent = parents[0]
		}
	}
	if err != nil || parent != base {
		return fail("base must be the delivery's first parent; wider or empty history ranges are refused")
	}
	if _, err := git("merge-base", "--is-ancestor", delivery, "HEAD"); err != nil {
		refused := fail("delivery must be an ancestor of the checkout's HEAD")
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			if head, resolved := repo.ResolveCommit("HEAD"); resolved && head == base {
				return evaluation.BaseParentRefusal
			}
		}
		return refused
	}
	pathBytes, err := historyGit(root, "diff", "--name-only", "--no-renames", "-z", base, delivery, "--").Output()
	if err != nil || len(pathBytes) == 0 {
		return fail("delivery diff is absent or empty")
	}
	changed := map[string]bool{}
	for _, p := range splitNUL(pathBytes) {
		changed[p] = true
	}
	snapshot, err := os.MkdirTemp("", "consumers-delivery-*")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(snapshot)
	// Only unchanged, fully contained non-board links may resolve. The bounded
	// archive reader writes regular files and never extracts archive links.
	entries, ok := repo.TreeModes(delivery)
	if !ok || len(entries) == 0 {
		return fail("cannot enumerate delivered tree entries")
	}
	tree, err := newConsumerSnapshot(entries, changed)
	if err != nil {
		return fail(err)
	}
	archive := historyGit(root, "archive", "--format=tar", delivery+"^{tree}")
	if err := tree.materialize(archive, snapshot); err != nil {
		return fail(err)
	}
	streams, _, err := loadStreams(snapshot)
	if err != nil {
		return fail(err)
	}
	briefs := selectConsumerBriefs(snapshot, streams, changed, brief)
	if len(briefs) != 1 {
		return fail("brief must resolve uniquely in the delivered snapshot")
	}
	bf := briefs[0]
	if bf.ConsumersProse == "" && len(bf.Consumers) == 0 {
		return fail("delivered brief declares no consumer routes")
	}
	verdicts := corroborateBriefWithSnapshot(snapshot, streams, changed, nil, bf, tree)
	// Both explicit and Evidence-derived pins reach this one historical path.
	// A bounded snapshot authenticates the inputs, not the caller's assertion
	// that this commit implements the producer. Keep that separate from routing.
	if probe != nil {
		confirmed := false
		for _, v := range verdicts {
			if v.State == stateDisproved {
				return evaluation.BaseMismatch
			}
			confirmed = confirmed || v.State == stateCorroborated
		}
		if !confirmed {
			return evaluation.BaseUnavailable
		}
		probe.detected = probe.check(bf, verdicts, func(copy *BriefFile) []consumerVerdict {
			return corroborateBriefWithSnapshot(snapshot, streams, changed, nil, copy, tree)
		})
		return evaluation.BaseMatch
	}
	fmt.Fprintln(os.Stderr, "PRODUCER-DELIVERY: COULD-NOT-CHECK — producer identity and implementation completeness are not evaluated; a follow-up route to another brief proves target existence and reference-back only, and a self-route corroborates only where this delivery's diff touches its site. Independently establish the actual producer delivery. Routing counts on stdout and the exit status concern declared consumer routes only.")
	return emitConsumers(base+".."+delivery+" (immutable delivered snapshot)", 1, verdicts, nil, true)
}

// consumerRouteProbe exercises one exact declaration in an isolated fixture.
// It cannot override the real result or grant credit. No CLI input selects it.
type consumerRouteProbe struct {
	route    string
	detected bool
	samples  [3][]consumerVerdict
}

func (p *consumerRouteProbe) check(bf *BriefFile, original []consumerVerdict, judge func(*BriefFile) []consumerVerdict) bool {
	i := slices.Index(bf.Consumers, p.route)
	if i < 0 || p.route == "" {
		return false
	}
	run := func(remove bool) []consumerVerdict {
		fixture := *bf
		fixture.Consumers = slices.Clone(bf.Consumers)
		if remove {
			fixture.Consumers = slices.Delete(fixture.Consumers, i, i+1)
		}
		return judge(&fixture)
	}
	clean := run(false)
	fault := run(true)
	restored := run(false)
	if !slices.Equal(clean, original) || !isolatedRouteLoss(p.route, clean, fault, restored) {
		return false
	}
	p.samples = [3][]consumerVerdict{clean, fault, restored}
	return true
}

// The ordinary checker cannot report an omitted route. Compare its actual
// verdict inventories, including unchanged entry identities and reasons.
func isolatedRouteLoss(route string, clean, fault, restored []consumerVerdict) bool {
	if !slices.Equal(clean, restored) || len(clean) != len(fault)+1 {
		return false
	}
	removed := -1
	for i, v := range clean {
		if v.Entry != route {
			continue
		}
		if removed >= 0 || v.State != stateCorroborated {
			return false
		}
		removed = i
	}
	return removed >= 0 && slices.Equal(clean[:removed], fault[:removed]) && slices.Equal(clean[removed+1:], fault[removed:])
}

// consumerRangeWhy uses the shared shell tokenizer and simple-command reader;
// quoted examples or flags on a neighbouring command cannot satisfy this check.
func consumerRangeWhy(cmd string, toks []shellTok, expect string) string {
	boundedRoots := map[string]bool{}
	for _, part := range splitSimpleCommands(toks) {
		words := cmdWords(part.toks)
		if len(words) == 0 || words[0] == "echo" || words[0] == "printf" {
			continue
		}
		// Only a parsed Git checkout, preceding this consumer invocation and
		// addressing the same --root, can describe an existing snapshot recipe.
		if filepath.Base(words[0]) == "git" {
			rootAt := "."
			checkout, detached := false, false
			for i, w := range words {
				if w == "-C" && i+1 < len(words) {
					rootAt = words[i+1]
				}
				if w == "checkout" {
					checkout = true
				}
				if w == "--detach" && i+1 < len(words) && words[i+1] != "" {
					detached = true
				}
			}
			if checkout && detached {
				boundedRoots[rootAt] = true
			}
		}
		flags := map[string]string{}
		consumes := false
		for i, w := range words {
			if w == "--consumers" {
				consumes = true
			}
			for _, flag := range []string{"--base", "--delivery", "--brief", "--root"} {
				if strings.HasPrefix(w, flag+"=") {
					flags[flag] = strings.TrimPrefix(w, flag+"=")
				}
				if w == flag && i+1 < len(words) && !strings.HasPrefix(words[i+1], "--") {
					flags[flag] = words[i+1]
				}
			}
		}
		if !consumes {
			continue
		}
		if flags["--base"] == "" {
			return "consumer command has no explicit --base (the default becomes HEAD on merged main)"
		}
		if flags["--delivery"] != "" && flags["--brief"] == "" {
			return "delivery command has no named --brief"
		}
		branchOnly := strings.Contains(strings.ToLower(expect), "pre-merge")
		rootAt := flags["--root"]
		if rootAt == "" {
			rootAt = "."
		}
		if flags["--delivery"] == "" && !branchOnly && !boundedRoots[rootAt] {
			return "consumer command has no immutable delivery snapshot (a fixed base alone still reads the latest tree and inherited claims)"
		}
	}
	return ""
}

// deriveConsumerDelivery names the immutable delivery commit of a merged brief
// when the caller supplied neither --base nor --delivery. The only source is the
// brief's COMMITTED Evidence: a literal `Verification-Table:` marker whose
// coordinates deliveryCoordinates (the protected-table closure's own reader)
// authenticates against the first-parent chain of HEAD. The CLI, the
// environment and the working tree never contribute a coordinate, and the
// pinned base is computed here as the delivery's first parent, never taken from
// the marker. An empty delivery comes back with the reason; there is no
// partial answer and no fallback range.
func deriveConsumerDelivery(root, rel string) (delivery, base, why string) {
	rel = filepath.ToSlash(rel)
	if rel == "" || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
		return "", "", "the brief is not inside the repository root"
	}
	blob, err := historyGit(root, "show", "--end-of-options", "HEAD:"+rel).Output()
	if err != nil {
		return "", "", "the brief is not committed at HEAD, so no committed Evidence can name its delivery"
	}
	_, evidence := briefSectionsOf(string(blob))
	markers := protectedMarkers(normalizeProtectedEvidence(evidence))
	if len(markers) == 0 {
		return "", "", noMarkerReason
	}
	type triple struct{ delivery, base, original string }
	var chosen *triple
	var parents []string
	checked := make(map[triple]bool)
	for _, m := range markers {
		if !m.literal {
			return "", "", "Verification-Table must be literal live text, without code spans"
		}
		fields := strings.Fields(m.text)
		if len(fields) != 4 || !strings.HasPrefix(fields[1], "delivery=") || !strings.HasPrefix(fields[2], "base=") || !strings.HasPrefix(fields[3], "original=") {
			return "", "", "expected Verification-Table: delivery=<full-sha> base=<full-sha> original=<full-sha>"
		}
		t := triple{strings.TrimPrefix(fields[1], "delivery="), strings.TrimPrefix(fields[2], "base="), strings.TrimPrefix(fields[3], "original=")}
		if !consumerCommit.MatchString(t.delivery) || !consumerCommit.MatchString(t.base) || !consumerCommit.MatchString(t.original) {
			return "", "", "the Verification-Table marker needs full 40-hex commit ids"
		}
		if chosen != nil && chosen.delivery != t.delivery {
			return "", "", "the committed Evidence names more than one delivery; this instrument does not choose between them"
		}
		// A later verifier may name an earlier original for the same delivery.
		// Authenticate each distinct set of coordinates against its Git history.
		if checked[t] {
			continue
		}
		var cwhy string
		parents, cwhy = deliveryCoordinates(root, t.delivery, t.base, t.original)
		if cwhy != "" {
			return "", "", cwhy
		}
		checked[t] = true
		chosen = &t
	}
	// A commit made only in this checkout is not a landed delivery. The named
	// delivery must be reachable from the fetched mainline ref; with no such ref
	// there is nothing to land against, so the answer is could-not-check.
	if err := historyGit(root, "merge-base", "--is-ancestor", chosen.delivery, remoteMainRef).Run(); err != nil {
		return "", "", "the delivery is not reachable from the fetched mainline ref " + remoteMainRef + " (absent, or a local commit that has not landed)"
	}
	// A merge delivery records the divergence baseline as its marker base; the
	// consumer range is always the delivery against its first parent.
	if len(parents) == 0 || !consumerCommit.MatchString(parents[0]) {
		return "", "", "the delivery's first parent is not a full immutable commit id"
	}
	return chosen.delivery, parents[0], ""
}

// runDerivedConsumers is the --consumers --brief path with no --base and no
// --delivery, reached only where the branch diff carries no evidence about the
// named brief (merged main, or no diff at all). It pins the run to the brief's
// delivery and its first parent, or reports COULD-NOT-CHECK. The delivery comes
// from the committed Verification-Table marker when there is one, and otherwise
// from the checked-out history (deriveHistoryDelivery).
func runDerivedConsumers(root string, streams []*Stream, briefFilter string) (code int, why string) {
	briefs := selectConsumerBriefs(root, streams, map[string]bool{}, briefFilter)
	if len(briefs) != 1 {
		return 2, "the brief must resolve to exactly one file"
	}
	rel, err := filepath.Rel(root, briefs[0].Path)
	if err != nil {
		return 2, "the brief path is outside the repository root"
	}
	delivery, base, why := deriveConsumerDelivery(root, rel)
	if why == noMarkerReason {
		var source, hwhy string
		delivery, base, source, hwhy = deriveHistoryDelivery(root, briefs[0].Brief)
		if hwhy != "" {
			return 2, why + ", and " + hwhy
		}
		fmt.Fprintf(os.Stderr, "statusgen: --consumers: no Verification-Table marker; delivery derived from history: %s (%s), pinned to its first parent %s\n", delivery, source, base)
		why = ""
	}
	if why != "" {
		return 2, why
	}
	return deliveryConsumerExit(root, base, briefFilter, delivery), ""
}

// deriveHistoryDelivery names a merged brief's delivery from local history when
// its Evidence records none: the one first-parent commit of HEAD that names
// `Brief: <stream>/<NN>`, either in its own message (a squash or direct commit)
// or in a commit it merged (a merge commit, whose own message is title-only on
// GitHub). Only fence-aware trailers count. Zero or several such commits is
// COULD-NOT-CHECK, never a pick. The answer must also have landed on the fetched
// mainline ref, and its pin is its first parent. No forge is asked, nothing is
// fetched, and a shallow history is refused because it cannot prove uniqueness.
func deriveHistoryDelivery(root, brief string) (delivery, base, source, why string) {
	want := canonicalBriefKey(brief)
	if _, _, ok := briefStreamNum(want); !ok {
		return "", "", "", "the brief id " + want + " is not a <stream>/<NN> key the history can be searched for"
	}
	repo := coverageRepo{root: root}
	if shallow, ok := repo.IsShallow(); !ok || shallow {
		return "", "", "", "the history cannot be searched: complete local Git history is required (no fetch is attempted)"
	}
	// The walk and the message scan read through the library, never a new native
	// launch. A repository profile the library does not qualify is refused, not
	// read natively: the marker or explicit --delivery/--base remain the remedy.
	// The review kit supplies commit identity through command config. Those
	// two settings cannot change an existing commit, its parents or message.
	read := gitCoreForConfig(root, configCountNative() && !gitcore.CommitIdentityConfigOnly())
	if read.err != nil {
		return "", "", "", "the history of HEAD cannot be opened"
	}
	if read.native != "" {
		return "", "", "", "the history cannot be searched through the library read path (" + read.native + "); record the Verification-Table marker or pass --delivery and --base"
	}
	head, err := read.repo.Resolve("HEAD")
	if err != nil {
		return "", "", "", "the first-parent history of HEAD cannot be read"
	}
	// One validated walk yields every commit reachable from HEAD with its parents
	// and message; a missing object anywhere in it is an error, never a smaller set.
	reachable, err := read.repo.ReachableCommits(head.String())
	if err != nil {
		return "", "", "", "the commits reachable from HEAD cannot be read"
	}
	commits := make(map[string]gitcore.RangeCommit, len(reachable))
	named := map[string]bool{}
	for _, c := range reachable {
		if c.NativeMessageReason != "" {
			return "", "", "", "the commit message of " + c.ID + " cannot be read through the library read path (" + c.NativeMessageReason + "); record the Verification-Table marker or pass --delivery and --base"
		}
		commits[c.ID] = c
		_, briefs, _ := parseLinkTrailers(c.Message)
		for _, b := range briefs {
			if b == want {
				named[c.ID] = true
			}
		}
	}
	var chain []string // HEAD's first-parent chain, newest first
	onChain := map[string]int{}
	for c := head.String(); ; {
		rec, ok := commits[c]
		if _, seen := onChain[c]; seen || !ok {
			return "", "", "", "the first-parent history of HEAD cannot be read"
		}
		onChain[c] = len(chain)
		chain = append(chain, c)
		if len(rec.Parents) == 0 {
			break
		}
		c = rec.Parents[0]
	}
	// Each naming commit belongs to the oldest first-parent commit that contains
	// it: itself when it is on the chain, else the merge that brought it in.
	// Containment is monotone along the chain, so a binary search finds it.
	introducers := map[int]bool{}
	for c := range named {
		if i, ok := onChain[c]; ok {
			introducers[i] = true
			continue
		}
		lo, hi := 0, len(chain)-1 // chain[lo] contains c; find the largest such index
		for lo < hi {
			mid := (lo + hi + 1) / 2
			in, err := historyAncestor(repo, c, chain[mid])
			if err != nil {
				return "", "", "", "ancestry in the history of HEAD cannot be read"
			}
			if in {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		introducers[lo] = true
	}
	var found []int
	for i := range introducers {
		found = append(found, i)
	}
	sort.Ints(found)
	switch {
	case len(found) == 0:
		return "", "", "", fmt.Sprintf("no first-parent commit of HEAD names `Brief: %s` in its own message or in a commit it merged (searched %d first-parent commits)", want, len(chain))
	case len(found) > 1:
		var shorts []string
		for _, i := range found {
			shorts = append(shorts, chain[i][:12])
		}
		return "", "", "", fmt.Sprintf("the delivery is ambiguous: %d first-parent commits of HEAD name `Brief: %s` (%s); this instrument does not choose between them", len(found), want, strings.Join(shorts, ", "))
	}
	delivery = chain[found[0]]
	parents := commits[delivery].Parents
	if len(parents) < 1 || len(parents) > 2 || !consumerCommit.MatchString(parents[0]) {
		return "", "", "", "the history-derived delivery " + delivery + " is not a single- or two-parent commit"
	}
	if landed, err := historyAncestor(repo, delivery, remoteMainRef); err != nil || !landed {
		return "", "", "", "the history-derived delivery " + delivery + " is not reachable from the fetched mainline ref " + remoteMainRef + " (absent, or a local commit that has not landed)"
	}
	source = "its own message names Brief: " + want
	if !named[delivery] {
		source = "a commit it merged names Brief: " + want
	}
	return delivery, parents[0], source, ""
}

// historyAncestor reports whether a is an ancestor of (or equal to) b through
// the coverage adapter's native merge-base reads: a is an ancestor of b exactly
// when a is their only best common ancestor. Unrelated histories are "no"; any
// other failure is an error, never an answer.
func historyAncestor(repo coverageRepo, a, b string) (bool, error) {
	if bases, ok := repo.MergeBaseAll(a, b); ok {
		return len(bases) == 1 && bases[0] == a, nil
	}
	if repo.MergeBase(a, b) == evaluation.HistoryUnrelated {
		return false, nil
	}
	return false, errors.New("ancestry cannot be read")
}

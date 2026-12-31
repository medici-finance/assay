package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type changeOptions struct {
	consumer    string
	ack         string
	remindAfter time.Duration
}

func newChangesCommand(out, stderr io.Writer, now time.Time, pre func(io.Writer) int, observer *deskkit.RequestObserver) *cobra.Command {
	var opts changeOptions
	cmd := &cobra.Command{
		Use:   "changes [owner/repo ...]",
		Short: "report changes to human actions since this consumer's last delivery",
		Long:  "Print JSON with events and a receipt. After successful delivery, pass that receipt to --ack with the same consumer and repository set. An empty events array needs no acknowledgement. Withdrawn events cancel a previous request.\n\nAn issue or repository whose action state could not be checked is listed under could_not_check with its owner and the act that clears it, and is also reported on stderr. It yields no event and keeps its earlier delivery state, so it is never offered as ready and never withdrawn on a guess; the events that did verify are still delivered. Exit 6 means no repository could be read at all.",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			deskkit.PerfCommand(perfVerbs, "changes")
			if cmd.Flags().Changed("ack") && opts.ack == "" {
				_, _ = fmt.Fprintln(stderr, "deskinbox: --ack needs a delivery receipt")
				return codeErr(deskkit.ExitRefused)
			}
			if strings.TrimSpace(opts.consumer) == "" || opts.remindAfter < 0 {
				_, _ = fmt.Fprintln(stderr, "deskinbox: provide a nonempty --consumer and a nonnegative --remind-after")
				return codeErr(deskkit.ExitRefused)
			}
			if code := begin(stderr, pre); code != deskkit.ExitOK {
				return codeErr(code)
			}
			if err := runChanges(out, stderr, args, now, opts, *observer); err != nil {
				_, _ = fmt.Fprintln(stderr, "deskinbox changes:", diagText(err))
				return codeErr(deskkit.ExitCodeOf(err))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.consumer, "consumer", "default", "stable delivery destination or reader name")
	cmd.Flags().StringVar(&opts.ack, "ack", "", "accept this receipt after successful delivery")
	cmd.Flags().DurationVar(&opts.remindAfter, "remind-after", 0, "repeat an outstanding action after this much time since its last delivery (0 disables)")
	return cmd
}

func runChanges(out, stderr io.Writer, args []string, now time.Time, opts changeOptions, observer deskkit.RequestObserver) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	repos, err := resolveRepos(args, cwd)
	if err != nil {
		return err
	}
	if len(repos) == 0 {
		return deskkit.Refused("no repositories resolved")
	}
	if err := validateRepos(repos); err != nil {
		return err
	}
	// Use the same canonical scope for the state file and for each read. An
	// invocation over a subset must never withdraw rows in the larger scope.
	repos = slices.Clone(repos)
	slices.Sort(repos)
	repos = slices.Compact(repos)
	root, err := deskkit.StateDir()
	if err != nil {
		return err
	}
	scope := digest(opts.consumer + "\x00" + strings.Join(repos, "\x00"))
	return withChangesState(filepath.Join(root, "inbox-changes", scope), func(path string, state *changeState) error {
		if opts.ack != "" {
			return acknowledgeChanges(path, state, opts.ack, now)
		}
		snap, err := actionableSnapshot(repos, state.offered(), observer)
		if err != nil {
			return err
		}
		for _, u := range snap.unchecked {
			_, _ = fmt.Fprintf(stderr, "deskinbox changes: could-not-check %s (%s): %s\n", cleanText(u.ID), cleanText(u.Owner), cleanText(u.Act))
		}
		return deliverChanges(out, path, state, snap, now, opts.remindAfter)
	})
}

func digest(value string) string {
	h := sha256.Sum256([]byte(value))
	return hex.EncodeToString(h[:])
}

// The payload includes the current issue title for context. Event identity uses
// the required act and its proof; cosmetic title edits cannot re-page a consumer.
type changeAction struct {
	rank      int
	createdAt string
	Title     string `json:"title,omitempty"`
	Owner     string `json:"owner"`
	Act       string `json:"act"`
	Verify    string `json:"verify,omitempty"`
	Evidence  string `json:"evidence,omitempty"`
	URL       string `json:"url,omitempty"`
}

// readChangeAction is nil: an issue is judged by issueReads.action. A test puts its own verdicts here.
var readChangeAction func(repo string, number int, observers ...deskkit.RequestObserver) (inboxAction, error)

// uncheckedItem names one issue (owner/repo#N) or one whole repository
// (owner/repo) whose action state this run could not verify, with the owner
// and the act that clears it.
type uncheckedItem struct {
	ID    string `json:"id"`
	Owner string `json:"owner"`
	Act   string `json:"act"`
}

// changeSnapshot is one observation of the scope. Live holds the verified
// human-ready acts. Unchecked holds what could not be verified; those IDs (or
// every ID under an unchecked repository) are held: no event, no withdrawal.
type changeSnapshot struct {
	live      map[string]changeAction
	unchecked []uncheckedItem
}

// held reports whether the delivery state of id must be left as it was,
// because this observation could not check the issue or its repository.
func (s changeSnapshot) held(id string) bool {
	for _, u := range s.unchecked {
		if u.ID == id || strings.HasPrefix(id, u.ID+"#") {
			return true
		}
	}
	return false
}

// actionableSnapshot fails per item: one issue or repository that cannot be
// verified is reported as could-not-check and never suppresses the verified
// remainder. Only a scope in which no repository could be read is an error.
// offered names the acts that a consumer was told of: when the listing does not
// show one, the issue itself is asked before the act is withdrawn.
func actionableSnapshot(repos, offered []string, observer deskkit.RequestObserver) (changeSnapshot, error) {
	matches := func(names []string) bool { return hasEscalationLabel(names) || hasVerifyGateLabel(names) }
	rows, failures := fetchQueueMatching(repos, append(slices.Clone(labels), deskkit.VerifyGateLabel), matches, observer)
	if len(failures) > 0 && len(failures) >= len(repos) {
		f := failures[0]
		return changeSnapshot{}, deskkit.Unverifiable("incomplete discovery for "+f.Repo, f.Err)
	}
	snap := changeSnapshot{live: make(map[string]changeAction)}
	for _, f := range failures {
		snap.unchecked = append(snap.unchecked, uncheckedItem{ID: f.Repo, Owner: "reader",
			Act: "Retry the read; listing the open issues failed: " + runeTrunc(cleanText(fmt.Sprint(f.Err)), 200)})
	}
	numbers := map[string][]int{}
	for _, row := range rows {
		numbers[row.Repo] = append(numbers[row.Repo], row.Number)
	}
	for _, id := range offered {
		if repo, n, ok := splitID(id); ok && slices.Contains(repos, repo) && !snap.held(id) {
			numbers[repo] = append(numbers[repo], n)
		}
	}
	reads := readAhead(numbers, observer)
	if more := relisted(offered, rows, reads, matches); len(more) > 0 {
		rows = append(rows, more...)
		sortQueue(rows)
	}
	all := make([]judged, len(rows))
	for i, row := range rows {
		all[i].row = row
		if readChangeAction != nil {
			all[i].inboxAction, all[i].err = readChangeAction(row.Repo, row.Number, observer)
		} else {
			all[i].inboxAction, all[i].err = reads[row.Repo].action(row.Number)
		}
	}
	confirmHeads(all, reads)
	for _, j := range all {
		row, a, err := j.row, j.inboxAction, j.err
		id := row.Repo + "#" + strconv.Itoa(row.Number)
		if err != nil {
			snap.unchecked = append(snap.unchecked, uncheckedItem{ID: id, Owner: "reader",
				Act: "Retry the read; the issue observation failed: " + runeTrunc(cleanText(err.Error()), 200)})
			continue
		}
		switch a.State {
		case "ready":
			if a.Owner == "human" {
				snap.live[id] = changeAction{
					rank: row.Rank, createdAt: row.CreatedAt,
					Title: a.Title, Owner: a.Owner, Act: a.Act, Verify: a.Verify, Evidence: a.Evidence, URL: a.URL,
				}
			}
		case "prepare", "stale", "closed", "screened":
			// Withdraw a previously announced act once it leaves the human.
		default:
			snap.unchecked = append(snap.unchecked, uncheckedItem{ID: id, Owner: a.Owner, Act: a.Act})
		}
	}
	slices.SortFunc(snap.unchecked, func(x, y uncheckedItem) int { return strings.Compare(x.ID, y.ID) })
	return snap, nil
}

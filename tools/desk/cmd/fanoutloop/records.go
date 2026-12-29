package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
)

const originMain = "refs/remotes/origin/main"

// askFn asks statusgen; tests replace it.
var askFn = briefstore.AskBoard

type asker = func() (*briefstore.Board, error)

// pass is what the board of one repository says in one pass. The queue, the rework and the
// reconciliation with pull requests all read it, and it is worked out once.
type pass struct{ next, rework func() ([]BoardRow, error) }

func newPass(root, targetSHA string) *pass {
	ask := sync.OnceValues(func() (*briefstore.Board, error) { return decided(root) })
	return &pass{
		next:   sync.OnceValues(func() ([]BoardRow, error) { return readNextUp(root, targetSHA, ask) }),
		rework: sync.OnceValues(func() ([]BoardRow, error) { return readAwaitingRework(root, ask) }),
	}
}

// decided asks statusgen about a repository that keeps records. The answer is nil for one that has
// none, whose rendered board is read instead. Main as it was last fetched is asked first, as for the
// rendered board.
func decided(root string) (*briefstore.Board, error) {
	rev := originMain
	some, err := briefstore.AnyConvertedAt(root, rev)
	if err != nil {
		if rev, some = "", briefstore.AnyConverted(root); some {
			fmt.Fprintf(os.Stderr, "fanoutloop: NOTE: could not read %s under %s — asking about the working tree, which may be stale\n", originMain, root)
		}
	}
	if !some {
		return nil, nil
	}
	return askFn(root, rev)
}

// nextUpOf puts what was decided about the briefs of the queue in its order.
func nextUpOf(root string, b *briefstore.Board) ([]BoardRow, error) {
	if b.Unqueued != "" {
		return nil, errors.New(b.Unqueued)
	}
	next := make([]briefstore.Decision, 0, len(b.Queue))
	for _, id := range b.Queue {
		i := slices.IndexFunc(b.Decisions, func(d briefstore.Decision) bool { return d.ID == id })
		if i < 0 {
			return nil, fmt.Errorf("statusgen queues %s and says nothing else about it", id)
		}
		next = append(next, b.Decisions[i])
	}
	return boardRows(root, next), nil
}

func reworkOf(root string, ds []briefstore.Decision) []BoardRow {
	return boardRows(root, slices.DeleteFunc(slices.Clone(ds), func(d briefstore.Decision) bool { return d.Bucket != briefstore.Rework }))
}

func boardRows(root string, ds []briefstore.Decision) []BoardRow {
	if len(ds) == 0 {
		return nil
	}
	rows := make([]BoardRow, len(ds))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(ds)) {
		wg.Go(func() { // each row reads the page of its brief
			for i := int(next.Add(1)) - 1; i < len(ds); i = int(next.Add(1)) - 1 {
				d := ds[i]
				stream, num, _ := strings.Cut(d.ID, "/")
				br := BoardRow{Stream: stream, Num: num, Title: d.Title, Status: d.Status}
				if d.Bucket != "" {
					br.NextAct = d.NextAct
				}
				br.BriefPath, br.Effort, br.ExecTier, br.Gate, br.Risk, br.Implementer, br.OutOfRepo, br.WriteScopes = resolveBrief(root, stream, num)
				rows[i] = br
			}
		})
	}
	wg.Wait()
	return rows
}

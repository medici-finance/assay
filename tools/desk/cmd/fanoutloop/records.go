package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
)

const originMain = "refs/remotes/origin/main"

// decisionsFn and queueFn ask statusgen; tests replace them.
var decisionsFn, queueFn = briefstore.Decisions, briefstore.Queue

// decided asks statusgen for the queue of a repository that keeps records. ok is false for a
// repository that has none, whose rendered board is read instead. Main as it was last fetched
// is asked first, as for the rendered board.
func decided(root string) (ds []briefstore.Decision, rev string, ok bool, err error) {
	rev = originMain
	some, err := briefstore.AnyConvertedAt(root, rev)
	if err != nil {
		if rev, some = "", briefstore.AnyConverted(root); some {
			fmt.Fprintf(os.Stderr, "fanoutloop: NOTE: could not read %s under %s — asking about the working tree, which may be stale\n", originMain, root)
		}
	}
	if !some {
		return nil, "", false, nil
	}
	ds, err = decisionsFn(root, rev)
	return ds, rev, true, err
}

// nextUpOf puts what was decided about the briefs of the queue in its order.
func nextUpOf(root, rev string, ds []briefstore.Decision) ([]BoardRow, error) {
	queue, err := queueFn(root, rev)
	if err != nil {
		return nil, err
	}
	next := make([]briefstore.Decision, 0, len(queue))
	for _, id := range queue {
		i := slices.IndexFunc(ds, func(d briefstore.Decision) bool { return d.ID == id })
		if i < 0 {
			return nil, fmt.Errorf("statusgen queues %s and says nothing else about it", id)
		}
		next = append(next, ds[i])
	}
	return boardRows(root, next), nil
}

func reworkOf(root string, ds []briefstore.Decision) []BoardRow {
	return boardRows(root, slices.DeleteFunc(slices.Clone(ds), func(d briefstore.Decision) bool { return d.Bucket != briefstore.Rework }))
}

func boardRows(root string, ds []briefstore.Decision) []BoardRow {
	var rows []BoardRow
	for _, d := range ds {
		stream, num, _ := strings.Cut(d.ID, "/")
		br := BoardRow{Stream: stream, Num: num, Title: d.Title, Status: d.Status}
		if d.Bucket != "" {
			br.NextAct = d.NextAct
		}
		br.BriefPath, br.Effort, br.ExecTier, br.Gate, br.Risk, br.Implementer, br.OutOfRepo, br.WriteScopes = resolveBrief(root, stream, num)
		rows = append(rows, br)
	}
	return rows
}

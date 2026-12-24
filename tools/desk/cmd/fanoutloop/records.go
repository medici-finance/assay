package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
)

const originMain = "refs/remotes/origin/main"

// decisionsFn asks statusgen; tests replace it.
var decisionsFn = briefstore.Decisions

// decided asks statusgen for the queue of a repository that keeps records. ok is false for a
// repository that has none, whose rendered board is read instead. Main as it was last fetched
// is asked first, as for the rendered board.
func decided(root string) (ds []briefstore.Decision, ok bool, err error) {
	rev := originMain
	some, err := briefstore.AnyConvertedAt(root, rev)
	if err != nil {
		if rev, some = "", briefstore.AnyConverted(root); some {
			fmt.Fprintf(os.Stderr, "fanoutloop: NOTE: could not read %s under %s — asking about the working tree, which may be stale\n", originMain, root)
		}
	}
	if !some {
		return nil, false, nil
	}
	ds, err = decisionsFn(root, rev)
	return ds, true, err
}

func nextUpOf(root string, ds []briefstore.Decision) []BoardRow {
	ds = slices.DeleteFunc(slices.Clone(ds), func(d briefstore.Decision) bool { return d.NextUp == 0 })
	slices.SortStableFunc(ds, func(a, b briefstore.Decision) int { return cmp.Compare(a.NextUp, b.NextUp) })
	return boardRows(root, ds)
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

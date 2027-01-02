package main

import (
	"sync"

	"github.com/medici-finance/assay/gitcore"
)

// readDirty lists what differs from HEAD in a checkout, "" when nothing does. The gate only reads
// the checkout, so the quick answer does, which leaves out what is in an ignored folder.
var readDirty = (*gitcore.Repo).QuickDirtyPorcelain

// firstLooks keeps, for one run of changes, what the first look at each checkout found: that look
// only decides whether a card is worth judging, and many cards name one checkout. HEAD is read
// again for every card, and a checkout that moved to another commit is looked at again. The look
// that confirms an answer (inspectGate) is never taken from here: it is what finds a checkout that
// changed while the run was busy, and then the first look is forgotten. A look that failed is not
// kept. Outside such a run nothing is kept.
var firstLooks struct {
	sync.Mutex
	found map[[2]string]string // by root and commit; nil outside a run
}

// shareFirstLooks starts a run with nothing kept. The function it returns ends the run.
func shareFirstLooks() func() {
	set := func(found map[[2]string]string) {
		firstLooks.Lock()
		defer firstLooks.Unlock()
		firstLooks.found = found
	}
	set(map[[2]string]string{})
	return func() { set(nil) }
}

// forgetLook has the next card look at the checkout again.
func forgetLook(root, head string) {
	firstLooks.Lock()
	defer firstLooks.Unlock()
	delete(firstLooks.found, [2]string{root, head})
}

func firstLook(root, head string) func(*gitcore.Repo) (string, error) {
	return func(repo *gitcore.Repo) (string, error) {
		firstLooks.Lock()
		defer firstLooks.Unlock()
		if dirty, ok := firstLooks.found[[2]string{root, head}]; ok {
			return dirty, nil
		}
		dirty, err := readDirty(repo)
		if err == nil && firstLooks.found != nil {
			firstLooks.found[[2]string{root, head}] = dirty
		}
		return dirty, err
	}
}

//go:build unix

package cellscratch

import "github.com/medici-finance/assay/loopadmin/procstate"

func groupEmpty(id int) (bool, error) { return procstate.GroupEmpty(id) }

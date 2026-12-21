package main

// markerPin is the one ruled exception to the generic CommandMarker rule that
// the prior accepted Command cell must equal the delivered one. It owns every
// coordinate of that exception; the generic marker path only asks admits.
// It grants no approval: the link still needs its own human v2 approval
// naming the row as CommandMarker, read at use time like any other link.
type markerPin struct {
	repo, brief, delivery string
	link                  int
	row, executable       string
	// SHA-256 of the prior accepted and the delivered Command cells.
	sourceCell, deliveredCell string
}

// markerDrill is desk-containers/27 row 9 (ruling:
// https://github.com/medici-finance/assay/issues/9389#issuecomment-7876091806).
// The original cell described MinIO; the delivery already carried the
// approved RustFS drill. Only link 2 may cross that exact difference.
var markerDrill = markerPin{
	repo:          "medici-finance/assay",
	brief:         "docs/streams/desk-containers/brief-27-cnpg-kubernetes-postgres.md",
	delivery:      "5cd822baba9f3eb707c60c23a0b45a98d477f412",
	link:          2,
	row:           "9",
	executable:    "containers/postgres/kind-drill.sh",
	sourceCell:    "3ea7815fbb9f203e30974413ee947d1eba193691f353469eba2a7268c657565d",
	deliveredCell: "d4a984cb6df33422667a9ba24edf7512e482fe21e2f7f9ec265c69594ac6714b",
}

// admits checks the pinned delivery, row, executable and both cells. The
// caller still binds the link, repository and brief (see bound).
func (p markerPin) admits(delivery string, source, old, next verifyRow) bool {
	return delivery == p.delivery && old.ID == p.row && next.Command == p.executable &&
		acceptanceSHA([]byte(source.CommandCell)) == p.sourceCell &&
		acceptanceSHA([]byte(old.CommandCell)) == p.deliveredCell
}

// bound checks the approval's repository and brief path.
func (p markerPin) bound(repo, rel string) bool {
	return repo == p.repo && rel == p.brief
}

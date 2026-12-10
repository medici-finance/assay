package main

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/consumerreceipt"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

// regression: graph-execution/45 — `statusgen receipt` exits 0 only when the receipt
// reached its reader: an outcome whose write failed is could-not-check (exit 2).
func TestPrintReceiptOutcomeWriteFailure(t *testing.T) {
	o := consumerreceipt.Outcome{Receipt: &consumerreceipt.Receipt{}}
	for _, jsonOut := range []bool{false, true} {
		if got := printReceiptOutcome(failingWriter{}, o, jsonOut); got != 2 {
			t.Errorf("json=%v: a receipt whose write failed exited %d, want 2", jsonOut, got)
		}
	}
}

// regression: graph-execution/45 — --consumer-receipts --forge arms the deriver for
// every evaluator reader; --drive-snapshot, offline by contract, refuses the flag.
func TestArmConsumerReceipts(t *testing.T) {
	for _, c := range []struct {
		name                           string
		receipts, forge, driveSnapshot bool
		armed, refused                 bool
	}{
		{"flag off", false, true, false, false, false},
		{"offline", true, false, false, false, false},
		{"with forge", true, true, false, true, false},
		{"drive snapshot", true, true, true, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			prev := receiptDeriverForRun
			receiptDeriverForRun = nil
			t.Cleanup(func() { receiptDeriverForRun = prev })
			err := armConsumerReceipts(c.receipts, c.forge, c.driveSnapshot)
			if (err != nil) != c.refused {
				t.Fatalf("err = %v, want refused=%v", err, c.refused)
			}
			if (receiptDeriverForRun != nil) != c.armed {
				t.Errorf("deriver armed = %v, want %v", receiptDeriverForRun != nil, c.armed)
			}
		})
	}
}

// regression: graph-execution/45 — main arms --consumer-receipts before any single-root
// sub-command exits: --flow once exited ahead of the arming and derived nothing.
func TestConsumerReceiptsArmedBeforeExits(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var body *ast.BlockStmt
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == "main" && fn.Recv == nil {
			body = fn.Body
		}
	}
	if body == nil {
		t.Fatal("main.go has no func main")
	}
	var rootAt, armAt token.Pos
	type exit struct {
		name string
		pos  token.Pos
	}
	var exits []exit
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if id, ok := x.Lhs[0].(*ast.Ident); ok && id.Name == "root" && rootAt == 0 {
				rootAt = x.Pos()
			}
		case *ast.CallExpr:
			fn, ok := x.Fun.(*ast.Ident)
			if !ok {
				return true
			}
			switch {
			case fn.Name == "armConsumerReceipts" && armAt == 0:
				armAt = x.Pos()
			case fn.Name == "exitProcess" && len(x.Args) == 1:
				if inner, ok := x.Args[0].(*ast.CallExpr); ok {
					if id, ok := inner.Fun.(*ast.Ident); ok && strings.HasPrefix(id.Name, "run") {
						exits = append(exits, exit{id.Name, x.Pos()})
					}
				}
			}
		}
		return true
	})
	if rootAt == 0 || armAt == 0 {
		t.Fatalf("main.go: root assignment at %v, armConsumerReceipts call at %v; want both", rootAt, armAt)
	}
	checked := 0
	for _, e := range exits {
		if e.pos < rootAt {
			continue
		}
		checked++
		if e.pos < armAt {
			t.Errorf("%s exits at %s, before --consumer-receipts is armed at %s", e.name, fset.Position(e.pos), fset.Position(armAt))
		}
	}
	if checked == 0 {
		t.Fatal("no single-root sub-command exit found after the root assignment")
	}
}

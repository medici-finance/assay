package server_test

import (
	"context"
	"os"
	"testing"

	"github.com/medici-finance/assay/comms/backend/file"
	"github.com/medici-finance/assay/comms/contract"
)

// TestSendReportsFailedHold: HoldErr says whether the hold was stored. It is
// nil with the message in the held mailbox, and non-nil with no held record
// when the store fails.
//
// regression: #10207
func TestSendReportsFailedHold(t *testing.T) {
	for _, broken := range []bool{false, true} {
		h := newHost(t)
		if broken {
			// A regular file where the held directory belongs: every held
			// write fails, on any platform and as any user.
			if err := os.WriteFile(file.HeldDir(h.root), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		res, err := h.server(t).Send(context.Background(), local, h.envelope(t, "hold", `{"note":"HOLD"}`, h.priv), legacyAt)
		if err != nil || res.Stage != contract.StageHeld {
			t.Fatalf("broken=%v: the filter's hold must stand: %+v (%v)", broken, res, err)
		}
		if (res.HoldErr != nil) != broken {
			t.Fatalf("broken=%v: HoldErr = %v", broken, res.HoldErr)
		}
		if broken {
			// Clear the obstruction so the mailbox itself can be read.
			if err := os.Remove(file.HeldDir(h.root)); err != nil {
				t.Fatal(err)
			}
		}
		held, err := file.ListHeld(h.root)
		if err != nil || (len(held) == 0) != broken {
			t.Fatalf("broken=%v: held mailbox = %+v (%v)", broken, held, err)
		}
		if acc, err := file.ListAccepted(h.root); err != nil || len(acc) != 0 {
			t.Fatalf("broken=%v: a held send reached the accepted queue: %+v (%v)", broken, acc, err)
		}
	}
}

package worker

import (
	"fmt"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// Text of a command or a model leaves the worker by two doors, and both redact: a result through sealed, and what goes to the model, into
// an error or into evidence through one of the cuts below. These are the only ones, because what was cut first can no longer be recognized.

// sealed takes the secrets out of every text of a result that this worker wrote itself. The rest came from the controller and has to go
// back as it was.
func sealed(r api.Result) api.Result {
	r.Detail, r.Look, r.Notes = redact.String(r.Detail), redact.String(r.Look), redact.String(r.Notes)
	r.Rows = append([]api.RowResult(nil), r.Rows...)
	for i := range r.Rows {
		r.Rows[i].Output = redact.String(r.Rows[i].Output)
	}
	return r
}

// tail is the end of a text, for a message.
func tail[T string | []byte](text T, n int) string {
	s := redact.String(string(text))
	if len(s) > n {
		return "…" + strings.ToValidUTF8(s[len(s)-n:], "")
	}
	return s
}

// lastBytes is the end of an output, for evidence.
func lastBytes(b []byte, n int) string {
	b = redact.Bytes(b)
	return strings.ToValidUTF8(string(b[max(0, len(b)-n):]), "")
}

// middleOut is the start and the end of an output, for the model.
func middleOut(b []byte, n int) string {
	text := strings.ToValidUTF8(redact.String(string(b)), "�")
	if len(text) <= n {
		return text
	}
	head, end := n/3, len(text)-2*n/3
	return strings.ToValidUTF8(text[:head]+fmt.Sprintf("\n[… %d bytes left out …]\n", end-head)+text[end:], "")
}

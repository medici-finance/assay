package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// logName is the JSONL record deskkube keeps in the config home. It is a convenience record,
// never evidence: the uid it records can also write it, so every line says so.
const logName = "deskkube.log"

// auditLine is one JSONL record. Two are written per call: phase "start" before kubectl runs
// and phase "end" with its exit code.
type auditLine struct {
	TS            string   `json:"ts"`
	Phase         string   `json:"phase"`
	Authoritative bool     `json:"authoritative"`
	UID           int      `json:"uid"`
	DeskLoop      string   `json:"desk_loop"`
	DeskSession   string   `json:"desk_session"`
	Role          string   `json:"role,omitempty"`
	Argv          []string `json:"argv"`
	KubectlArgv   []string `json:"kubectl_argv,omitempty"` // the argv kubectl ran with
	Namespace     string   `json:"namespace"`
	VerbClass     string   `json:"verb_class"`
	Exit          *int     `json:"exit,omitempty"`
	TokenExpiry   string   `json:"token_expiry"`
}

// writeAudit appends one line. A failure is returned: a call deskkube cannot record is not run.
func writeAudit(l auditLine) error {
	l.TS = now().UTC().Format(time.RFC3339Nano)
	l.UID = os.Getuid()
	l.DeskLoop = os.Getenv("DESK_LOOP")
	l.DeskSession = deskkit.ResolveSessionName("")
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	p := deskkit.ConfigHomeWritePath(logName)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) // #nosec G304 -- fixed name in the config home
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

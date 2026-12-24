package comms

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// RaisedBy is the desk that raises the issues of this package.
const RaisedBy = "worker-desk"

// Filer raises issues in one repository through deskfile.
type Filer string

// Hold writes e to the held mailbox and raises an issue. Only a failure to hold it is an error: a held message whose
// issue could not be filed is not lost, and that is said on stderr.
func (q Queue) Hold(e Envelope, reason string, now time.Time, filer Filer) error {
	if err := write(q.held(), e.ID, HeldItem{e, reason, now}); err != nil {
		return fmt.Errorf("commsqueue: quarantine of %s FAILED at the held-mailbox write (message may be lost): %w", e.ID, err)
	}
	if err := filer.Message(e, reason); err != nil {
		fmt.Fprintf(os.Stderr, "commsqueue: message %s is held, but its quarantine issue failed to file: %s\n",
			oneLine(e.ID), oneLine(err.Error()))
	}
	return nil
}

func (f Filer) Message(e Envelope, reason string) error {
	return f.File(fmt.Sprintf("comms quarantine: message %s (%s -> %s, verb %s)", e.ID, e.From.Cell, e.To.Cell, e.Verb),
		"A cell-gateway message was quarantined (held, never dropped).",
		"id: "+e.ID, "from: "+e.From.Cell+"/"+e.From.Role, "to: "+e.To.Cell+"/"+e.To.Role, "verb: "+e.Verb, "reason: "+reason)
}

func (f Filer) File(title, summary string, facts ...string) error {
	role, ok := cred.RoleForLoop(RaisedBy)
	if !ok {
		return fmt.Errorf("deskfile new not run: loop %q has no roster role to raise as", RaisedBy)
	}
	body := summary + "\n\n### Evidence\n\n```text\n"
	for _, fact := range facts {
		body += "- " + strings.ReplaceAll(oneLine(fact), "```", "` ` `") + "\n"
	}
	bf, err := os.CreateTemp("", "comms-filing-*.md")
	if err != nil {
		return fmt.Errorf("deskfile new not run: cannot create a body file: %w", err)
	}
	defer os.Remove(bf.Name())
	_, err = bf.WriteString(body + "```\n")
	closed := bf.Close()
	if err != nil {
		return fmt.Errorf("deskfile new not run: cannot write the body file: %w", err)
	} else if closed != nil {
		return fmt.Errorf("deskfile new not run: cannot close the body file: %w", closed)
	}
	cmd := exec.Command("deskfile", "new", "-R", string(f), "--title", title,
		"--body-file", bf.Name(), "--label", "help wanted", "--raised-by", role)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("deskfile new failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(kit.StripControl(s)), " ") }

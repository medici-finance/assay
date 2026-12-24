// deskcomms sends desk-to-desk messages through the local cell gateway, and reads and acknowledges those for this desk.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const usage = `deskcomms — client preflight onto the local cell gateway.

USAGE:
  deskcomms send --to <role> [--to-cell <cell>] --verb <verb> [--class routine|sensitive] [--ref <id>]...
                 < payload            # preflight, sign, and submit one message (payload on stdin)
  deskcomms poll [--json]             # --json includes complete hand-off payloads
  deskcomms ack <id>                  # acknowledge one notice (moves, never deletes)
  deskcomms --version

The sender's cell and desk-role come from the session context (DESK_CELL /
DESK_ROLE), never from an argument — you address who a message is FOR (--to /
--to-cell), never who it is FROM. The gateway's loopback socket is DESK_COMMS_GATEWAY;
the signing key is DESK_COMMS_KEY (mode 0600, never committed).

send preflight order: reserved-verb -> identity -> parse -> lane-ACL -> bodycheck ->
ratelimit -> mint -> submit. Each failed check refuses with a distinct exit code; the
audit line records which layer refused. Cross-cell reach is the-desk <-> the-desk and
its verb set ships empty, so every cross-cell message is refused until a recorded ruling.

Exit: 0 ok · 3 disabled · 4 rate-limited · 5 refused · 6 unverifiable.`

func main() {
	kit.Main(kit.Command{Name: "deskcomms", Usage: usage, Report: kit.PrintError, Run: kit.Named("deskcomms", run)})
}

// session is this desk, as its boot configured it, and the audit line of this run.
type session struct {
	cell, role string
	gateway    string
	bucket     string // the lane a write is counted against
	detail     string // the audit detail, when it is not the error
}

func run(args []string) error {
	verbs := map[string]func(*session, []string) error{"send": (*session).send, "poll": (*session).poll, "ack": (*session).ack}
	verb, ok := verbs[args[0]]
	s := &session{cell: env("DESK_CELL"), role: env("DESK_ROLE"), gateway: env("DESK_COMMS_GATEWAY")}
	if !ok {
		fmt.Fprintf(os.Stderr, "deskcomms: unknown subcommand %q\n\n%s\n", args[0], usage)
		s.detail = "unknown subcommand"
		s.log("unknown", kit.ResultRefused)
		return kit.Exit(kit.ExitRefused)
	}
	var err error
	if args[0] != "send" && s.anonymous() { // send names its other mistakes first
		err = kit.Refused("refused: this session has no established identity — set DESK_CELL and DESK_ROLE in the " +
			"session context (they are minted at boot, never passed per call). " +
			"An unsigned, unattributed message is not sendable.")
	} else {
		err = verb(s, args[1:])
	}
	result := kit.ResultForError(err)
	if err != nil && s.detail == "" {
		s.detail = err.Error()
	} else if err == nil && args[0] != "send" {
		result = kit.ResultDryRun
	}
	if err != nil {
		s.detail = kit.StripControl(s.detail)
	}
	s.log(args[0], result)
	return err
}

func env(key string) string { return strings.TrimSpace(os.Getenv(key)) }

func (s *session) anonymous() bool { return s.cell == "" || s.role == "" }

func (s *session) log(verb, result string) {
	_ = kit.Log(kit.Entry{Tool: "deskcomms", Verb: verb, ArgsDigest: kit.ArgsDigest(os.Args[1:]), Repo: s.bucket,
		Result: result, Detail: s.detail})
}

func (s *session) flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func (s *session) parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		s.detail = "bad arguments"
		return kit.Refused(fs.Name() + ": " + err.Error())
	}
	return nil
}

// failed words a gateway error: it could not be reached, or it said no.
func (s *session) failed(verb string, err error) error {
	if errors.Is(err, errUnreachable) {
		s.detail = "gateway-unreachable"
		return kit.Unverifiable("could-not-"+verb+": "+err.Error()+" (no local fallback — fail closed)", err)
	}
	s.detail = "gateway-refused"
	return kit.Refused("refused: " + err.Error())
}

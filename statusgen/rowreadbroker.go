package main

// rowreadbroker.go — how an admitted Verify row reads forge state with the
// run's own read role, not one of its own.
//
// An admitted row carries no HOME, DESK_LOOP, GH_* or ASSAY_* variable of the
// invoking process (admittedRowEnv), so it holds no forge credential of its
// own. The run answers the row instead: for a row whose Env cell declares
// `host:forge-read` (admittedRowForgeLane, rowforgelane.go) the run listens on
// a unix socket in that row's own scratch and names it to the row in
// rowreadSocketVar. A `statusgen rowread` that finds the variable forwards its
// arguments over the socket, and the run executes the same verb
// (runRowreadWith: the same closed set of read kinds, the same target
// validation, the same fail-closed answer) in its own process, reading with
// the run's read-only credential and nothing else (runCredentialComments).
// The row receives only the verb's exit code, stdout and stderr. The socket
// accepts nothing but rowread arguments: it is the read-only lane, never a
// general credential.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

// rowreadSocketVar names the run's row-read socket in an admitted row's
// environment.
const rowreadSocketVar = "STATUSGEN_ROWREAD_SOCKET"

// rowreadBrokerLimit bounds one request's bytes and rowreadBrokerWait one
// exchange, so a row cannot hold the run's listener open.
const (
	rowreadBrokerLimit = 64 << 10
	rowreadBrokerWait  = 3 * time.Minute
)

type rowreadRequest struct {
	Args []string `json:"args"`
}

type rowreadReply struct {
	Code   int    `json:"code"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
}

// rowreadSocketPath is where a row's socket goes: in a directory of its own
// under scratch, or, when that path is longer than a unix socket address
// allows, in a short directory of its own under /tmp. The caller removes dir.
func rowreadSocketPath(scratch string) (sock, dir string, err error) {
	dir, err = os.MkdirTemp(scratch, "rr-")
	if err == nil && len(filepath.Join(dir, "r.sock")) < 100 {
		return filepath.Join(dir, "r.sock"), dir, nil
	}
	if err == nil {
		if err := os.RemoveAll(dir); err != nil {
			return "", "", err
		}
	}
	if dir, err = os.MkdirTemp("/tmp", "vrr-"); err != nil {
		return "", "", err
	}
	return filepath.Join(dir, "r.sock"), dir, nil
}

// serveRowread answers row-read requests at sock through reader until the
// returned stop is called.
func serveRowread(sock string, reader issueCommentsReader) (func(), error) {
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(sock, 0o600); err != nil {
		ln.Close()
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				continue
			}
			go rowreadAnswer(conn, reader)
		}
	}()
	return func() { ln.Close(); <-done }, nil
}

// rowreadAnswer runs one forwarded request through the verb and replies.
func rowreadAnswer(conn net.Conn, reader issueCommentsReader) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(rowreadBrokerWait))
	var req rowreadRequest
	var reply rowreadReply
	if err := json.NewDecoder(io.LimitReader(conn, rowreadBrokerLimit)).Decode(&req); err != nil {
		reply = rowreadReply{Code: rowreadExitUsage, Stderr: "statusgen rowread: the run refused an unreadable request\n"}
	} else {
		var out, errb bytes.Buffer
		reply.Code = runRowreadWith(req.Args, reader, &out, &errb)
		reply.Stdout, reply.Stderr = out.String(), errb.String()
	}
	json.NewEncoder(conn).Encode(reply)
}

// rowreadForward sends a row's rowread arguments to the run's socket and
// relays the answer. A run that cannot be reached is a could-not-check, never
// an empty answer.
func rowreadForward(sock string, args []string, stdout, stderr io.Writer) int {
	conn, err := net.DialTimeout("unix", sock, 10*time.Second)
	if err != nil {
		fmt.Fprintf(stderr, "statusgen rowread: could-not-check: the run's row-read socket is unreachable: %v\n", err)
		return rowreadExitCouldNot
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(rowreadBrokerWait))
	if args == nil {
		args = []string{}
	}
	if err := json.NewEncoder(conn).Encode(rowreadRequest{Args: args}); err != nil {
		fmt.Fprintf(stderr, "statusgen rowread: could-not-check: sending to the run: %v\n", err)
		return rowreadExitCouldNot
	}
	var reply rowreadReply
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		fmt.Fprintf(stderr, "statusgen rowread: could-not-check: no answer from the run: %v\n", err)
		return rowreadExitCouldNot
	}
	io.WriteString(stdout, reply.Stdout)
	io.WriteString(stderr, reply.Stderr)
	return reply.Code
}

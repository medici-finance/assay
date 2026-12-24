package board

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// `statusgen rowread` reads issue comments for a Verify row and prints who wrote and when, never the text. A row of an
// admitted run holds no credential: it asks the run through a socket, and the run reads for it.

const (
	rowReadSocket  = "STATUSGEN_ROWREAD_SOCKET"
	rowReadWait    = 3 * time.Minute
	rowReadLimit   = 64 << 10
	commentPages   = 30
	envForgeRead   = "host:forge-read"
	rowReadUsage   = "usage: statusgen rowread comments --issue owner/name#N [--issue ...] [--body-contains TEXT]"
	rowReadUnread  = "statusgen rowread: could-not-check: "
	rowReadRefuses = "statusgen rowread: refusing "
)

var rowReadTargetRe = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._][A-Za-z0-9._-]*)#([0-9]+)$`)

type issueName struct {
	repo   string
	number int
}

type issueNames []issueName

func (l *issueNames) String() string { return fmt.Sprint(len(*l)) }

func (l *issueNames) Set(s string) error {
	m := rowReadTargetRe.FindStringSubmatch(s)
	if m == nil {
		return fmt.Errorf("want owner/name#N, got %q", s)
	}
	n, err := strconv.Atoi(m[2])
	if err != nil || n <= 0 {
		return fmt.Errorf("want a positive issue number, got %q", s)
	}
	*l = append(*l, issueName{m[1], n})
	return nil
}

type commentReader func(repo string, number int) ([]issueComment, error)

// RowRead answers from the forge, or inside a row of an admitted run through that run.
func RowRead(args []string, stdout, stderr io.Writer) int {
	if sock := os.Getenv(rowReadSocket); sock != "" {
		return askRun(sock, args, stdout, stderr)
	}
	if insideRow() {
		fmt.Fprintln(stderr, rowReadUnread+"this admitted Verify row does not declare `"+envForgeRead+"` in its Env cell, so the run handed it no forge-read lane")
		return verbUnread
	}
	return rowRead(args, issueComments, stdout, stderr)
}

func rowRead(args []string, read commentReader, stdout, stderr io.Writer) int {
	bad := func(format string, a ...any) int {
		fmt.Fprintf(stderr, format+"\n", a...)
		return verbRefused
	}
	if len(args) == 0 {
		return bad(rowReadUsage)
	}
	if args[0] != "comments" {
		return bad(rowReadRefuses+"%q: not an allowed read kind (allowed: comments). This lane reads; it never writes, and nothing ran", args[0])
	}
	fs := verbFlags("rowread comments", stderr)
	var issues issueNames
	fs.Var(&issues, "issue", "an issue to read, owner/name#N (repeatable)")
	contains := fs.String("body-contains", "", "print only comments whose body contains this text")
	switch {
	case fs.Parse(args[1:]) != nil:
		return bad(rowReadUsage)
	case fs.NArg() != 0:
		return bad(rowReadRefuses+"unexpected argument %q\n%s", fs.Arg(0), rowReadUsage)
	case len(issues) == 0:
		return bad("statusgen rowread: name at least one --issue\n%s", rowReadUsage)
	}
	// Nothing is printed until every issue was read: a row that tests for any output must not take a part for the whole.
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	for _, i := range issues {
		comments, err := read(i.repo, i.number)
		if err != nil {
			fmt.Fprintf(stderr, "statusgen rowread: %s#%d: could-not-check: %v\n", i.repo, i.number, err)
			return verbUnread
		}
		for _, c := range comments {
			if strings.Contains(c.Body, *contains) {
				enc.Encode(struct {
					Repo   string `json:"repo"`
					Number int    `json:"number"`
					Author string `json:"authorLogin"`
					At     string `json:"createdAt"`
				}{i.repo, i.number, c.User.Login, c.CreatedAt})
			}
		}
	}
	if _, err := stdout.Write(out.Bytes()); err != nil {
		fmt.Fprintln(stderr, "statusgen rowread: writing output:", err)
		return verbUnread
	}
	return 0
}

type rowReadRequest struct {
	Args []string `json:"args"`
}

type rowReadReply struct {
	Code   int    `json:"code"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
}

func askRun(sock string, args []string, stdout, stderr io.Writer) int {
	unread := func(what string, err error) int {
		fmt.Fprintf(stderr, rowReadUnread+"%s: %v\n", what, err)
		return verbUnread
	}
	conn, err := net.DialTimeout("unix", sock, 10*time.Second)
	if err != nil {
		return unread("the run's row-read socket is unreachable", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(rowReadWait))
	if err := json.NewEncoder(conn).Encode(rowReadRequest{append([]string{}, args...)}); err != nil {
		return unread("sending to the run", err)
	}
	var reply rowReadReply
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		return unread("no answer from the run", err)
	}
	io.WriteString(stdout, reply.Stdout)
	io.WriteString(stderr, reply.Stderr)
	return reply.Code
}

// serveRowRead answers a row's questions on a socket of its own until stop is called, which removes it.
func serveRowRead(scratch string, read commentReader) (sock string, stop func() error, err error) {
	dir, err := os.MkdirTemp(scratch, "rr-")
	if err == nil && len(filepath.Join(dir, "r.sock")) >= 100 { // more than a socket address holds
		if err := os.RemoveAll(dir); err != nil {
			return "", nil, err
		}
		dir = ""
	}
	if err != nil || dir == "" {
		if dir, err = os.MkdirTemp("/tmp", "vrr-"); err != nil {
			return "", nil, err
		}
	}
	sock = filepath.Join(dir, "r.sock")
	listener, err := net.Listen("unix", sock)
	if err == nil {
		if err = os.Chmod(sock, 0o600); err != nil {
			listener.Close()
		}
	}
	if err != nil {
		return "", nil, errors.Join(err, os.RemoveAll(dir))
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if errors.Is(err, net.ErrClosed) {
				return
			}
			if err == nil {
				go answerRow(conn, read)
			}
		}
	}()
	return sock, func() error {
		listener.Close()
		<-done
		return os.RemoveAll(dir)
	}, nil
}

func answerRow(conn net.Conn, read commentReader) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(rowReadWait))
	var ask rowReadRequest
	reply := rowReadReply{Code: verbRefused, Stderr: "statusgen rowread: the run refused an unreadable request\n"}
	if json.NewDecoder(io.LimitReader(conn, rowReadLimit)).Decode(&ask) == nil {
		var out, errs bytes.Buffer
		reply.Code = rowRead(ask.Args, read, &out, &errs)
		reply.Stdout, reply.Stderr = out.String(), errs.String()
	}
	json.NewEncoder(conn).Encode(reply)
}

// runComments reads the comments of one repository with the run's own credential, and counts what it did.
type runComments struct {
	repo, token     string
	reads, couldNot atomic.Int64
}

func (r *runComments) read(repo string, number int) ([]issueComment, error) {
	all, err := r.pages(repo, number)
	if err != nil {
		r.couldNot.Add(1)
		return nil, err
	}
	r.reads.Add(1)
	return all, nil
}

func (r *runComments) pages(repo string, number int) (all []issueComment, err error) {
	if r.repo == "" || !strings.EqualFold(repo, r.repo) {
		return nil, fmt.Errorf("%s is outside the run credential's one repository", repo)
	}
	forge := &restClient{token: r.token}
	for page := 1; page <= commentPages; page++ {
		body, status, err := forge.get(fmt.Sprintf("/repos/%s/issues/%d/comments?per_page=100&page=%d", repo, number, page))
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, errors.New(httpReason(status, body))
		}
		var some []issueComment
		if err := json.Unmarshal(body, &some); err != nil {
			return nil, fmt.Errorf("unreadable comment page: %v", oldNames(err))
		}
		if all = append(all, some...); len(some) < 100 {
			return all, nil
		}
	}
	return nil, fmt.Errorf("more than %d pages of comments", commentPages)
}

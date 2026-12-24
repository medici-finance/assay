package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/comms"
	"github.com/medici-finance/assay/rebuild/internal/decide"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

var errUnreachable = errors.New("deskcomms: local cell gateway is unreachable")

const wait = 5 * time.Second

// ask sends one request to the gateway. A submission may wait for the gateway's own reader.
func (s *session) ask(req comms.Request) (r comms.Response, err error) {
	unreachable := func(what string, err error) (comms.Response, error) {
		return r, fmt.Errorf("%w: %s%v", errUnreachable, what, err)
	}
	if s.gateway == "" {
		return r, fmt.Errorf("%w: no gateway address configured", errUnreachable)
	}
	conn, err := comms.Dial(s.gateway, wait)
	if err != nil {
		return unreachable("", err)
	}
	defer conn.Close()
	budget := wait
	if req.Op == "submit" {
		budget += decide.Timeout
	}
	_ = conn.SetDeadline(time.Now().Add(budget))
	line, err := json.Marshal(req)
	if err != nil {
		return unreachable("encoding request: ", err)
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return unreachable("writing request: ", err)
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), comms.MaxEnvelopeBytes)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return unreachable("reading response: ", err)
		}
		return r, fmt.Errorf("%w: gateway closed the connection with no response", errUnreachable)
	}
	if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
		return unreachable("undecodable response: ", kit.OldNames(err, "struct field Response.", "struct field gwResponse.",
			"comms.Response", "main.gwResponse", "comms.Receipt", "main.Receipt", "comms.Notice", "main.Notice",
			"comms.SenderID", "contract.SenderID"))
	}
	if r.Error != "" {
		return r, fmt.Errorf("gateway refused: %s", r.Error)
	}
	return r, nil
}

func (s *session) poll(args []string) error {
	fs := s.flags("poll")
	full := fs.Bool("json", false, "return complete notices, including payloads, as JSON")
	if err := s.parse(fs, args); err != nil {
		return err
	}
	r, err := s.ask(comms.Request{Op: "poll", Cell: s.cell, Role: s.role})
	if err != nil {
		return s.failed("poll", err)
	}
	if *full {
		if err := json.NewEncoder(os.Stdout).Encode(append([]comms.Notice{}, r.Notices...)); err != nil {
			return err
		}
	} else {
		for _, n := range r.Notices {
			fmt.Printf("%s\t%s/%s\t%s\t%s\n", n.ID, n.From.Cell, n.From.Role, n.Verb, n.Class)
		}
	}
	s.detail = fmt.Sprintf("polled %s/%s: %d notice(s)", s.cell, s.role, len(r.Notices))
	return nil
}

func (s *session) ack(args []string) error {
	fs := s.flags("ack")
	if err := s.parse(fs, args); err != nil {
		return err
	}
	id := strings.TrimSpace(fs.Arg(0))
	if fs.NArg() != 1 || id == "" {
		s.detail = "bad arguments"
		return kit.Refused("ack: exactly one <id> argument is required")
	}
	if _, err := s.ask(comms.Request{Op: "ack", Cell: s.cell, Role: s.role, ID: id}); err != nil {
		return s.failed("ack", err)
	}
	s.detail = fmt.Sprintf("acked %s in %s/%s", id, s.cell, s.role)
	fmt.Println(s.detail)
	return nil
}

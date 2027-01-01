package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/medici-finance/assay/comms/contract"
	"github.com/medici-finance/assay/comms/server"

	"github.com/medici-finance/assay/tools/desk/internal/comms"
	"github.com/medici-finance/assay/tools/desk/internal/commstransport"
)

// socket.go — the within-cell loopback transport: a Unix-domain socket server
// matching cmd/deskcomms/gateway.go's client wire shape FIELD-FOR-FIELD (the
// two are bound only by JSON tags, never by importing one `package main` from
// another). Within-cell sends traverse the SAME PreCheck pipeline cross-cell
// ones do (a2a.go) — ONE enforcement point.
//
// PEER AUTH ON THIS TRANSPORT. A Unix-domain socket is already a local-process
// trust boundary (filesystem permissions on the socket path gate who may
// dial it) — there is no second, per-connection credential to check the way
// mTLS supplies one for the network path, so PreCheckInput.PeerAuthenticated
// is always true here. The endpoint itself IS this transport's access control:
// on Unix a 0600 socket inside an owner-only directory owned by the gateway's
// operating user; on Windows a named pipe whose owner and only DACL entry are
// that user (commstransport). Clients check the same ownership before writing.

// gwRequest / gwResponse / socketReceipt / socketNotice mirror
// cmd/deskcomms/gateway.go's gwRequest / gwResponse / Receipt / Notice.
type gwRequest struct {
	Op      string          `json:"op"`
	Cell    string          `json:"cell,omitempty"`
	Role    string          `json:"role,omitempty"`
	ID      string          `json:"id,omitempty"`
	Message json.RawMessage `json:"message,omitempty"`
}

type gwResponse struct {
	Receipt *socketReceipt `json:"receipt,omitempty"`
	Notices []socketNotice `json:"notices,omitempty"`
	Error   string         `json:"error,omitempty"`
}

type socketReceipt struct {
	ID       string `json:"id"`
	Accepted bool   `json:"accepted"`
	Detail   string `json:"detail,omitempty"`
}

type socketNotice struct {
	ID      string          `json:"id"`
	From    comms.SenderID  `json:"from"`
	Verb    string          `json:"verb"`
	Class   string          `json:"class"`
	Payload json.RawMessage `json:"payload,omitempty"`
	Sent    time.Time       `json:"sent"`
}

// SocketServer serves the within-cell loopback protocol over a Unix-domain
// socket, dispatching accepted "submit"s through the same PreCheck pipeline
// a2a.go's cross-cell path uses.
type SocketServer struct {
	LocalOnly bool
	Root      string
	// Cell is this gateway's own cell, stamped on every refusal journal line
	// (refusal.go) so the cell's sweep scopes a refusal even when the
	// presented from/to are empty or forged.
	Cell    string
	Deps    PreCheckDeps
	Emitter InboxEmitter
	Filer   IssueFiler
	// Gate is the outbound prose gate consulted on every accepted send, after
	// the deterministic pre-checks pass (prosegate.go). It is required for a
	// real gateway; RunOutbound fails closed (holds, never delivers) if it is
	// nil, so a wiring bug can never flow a send ungated.
	Gate *ProseGate
	// Service is the gateway's one comms service, shared with the A2A
	// listener (service.go). nil builds one from Deps and Gate per request,
	// with the gate's own queue root and filer as the quarantine port; with
	// no Gate either, every local send is held (holdAll), never delivered.
	Service *server.Server
	Now     func() time.Time
}

// caller is what this listener's transport vouches for: the owner-only socket
// is this cell's local endpoint.
func (s SocketServer) caller() server.Caller {
	return server.Caller{Ingress: server.IngressLocal, Cell: s.Cell, Authenticated: true}
}

func (s SocketServer) service() (*server.Server, error) {
	if s.Service != nil {
		return s.Service, nil
	}
	if s.Gate == nil {
		return newService(s.Root, s.Cell, s.Deps, holdAll, queueQuarantine{root: s.Root, filer: s.Filer})
	}
	return newService(s.Root, s.Cell, s.Deps, proseFilter{gate: s.Gate}, queueQuarantine{root: s.Gate.Root, filer: s.Gate.Filer})
}

func (s SocketServer) clock() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

// ListenAndServe serves until the listener fails; see ListenAndServeContext.
func (s SocketServer) ListenAndServe(path string) error {
	return s.ListenAndServeContext(context.Background(), path)
}

// ListenAndServeContext binds the protected host-local endpoint and serves
// until ctx ends, then closes the listener, which removes the socket so the
// next start can bind. It never unlinks a live gateway's socket. A standalone
// gateway first reclaims a socket left by a crashed run, but only after a dial
// is refused (commstransport.RemoveStale). A local-only gateway leaves any
// existing endpoint to cellctl's operator recovery.
func (s SocketServer) ListenAndServeContext(ctx context.Context, path string) error {
	if !s.LocalOnly {
		if err := commstransport.RemoveStale(path); err != nil {
			return fmt.Errorf("commsgw: cannot reclaim socket %s: %w", path, err)
		}
	}
	ln, err := commstransport.Listen(path)
	if err != nil {
		return fmt.Errorf("commsgw: cannot bind socket %s: %w", path, err)
	}
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	defer ln.Close()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go s.handle(conn)
	}
}

func (s SocketServer) handle(conn net.Conn) {
	defer conn.Close()
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), comms.MaxEnvelopeBytes+4096)
	if !sc.Scan() {
		return
	}
	var req gwRequest
	resp := gwResponse{}
	if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
		// A carrier that does not even decode is still a refused inbound:
		// journalled (digest only) so a flood of garbage on the socket is
		// visible to the sweep like any other refusal.
		carrierErr := fmt.Errorf("commsgw: undecodable request: %w", err)
		jerr := journalRefusal(s.Root, s.Cell, sc.Bytes(), fmt.Errorf("%w: %w", errCarrierMalformed, carrierErr), s.clock())
		resp.Error = refusalDetail(carrierErr, jerr)
		writeLine(conn, resp)
		return
	}
	switch req.Op {
	case "submit":
		resp = s.handleSubmit(req)
	case "poll":
		resp = s.handlePoll(req)
	case "ack":
		resp = s.handleAck(req)
	default:
		resp.Error = fmt.Sprintf("commsgw: unknown op %q", req.Op)
	}
	writeLine(conn, resp)
}

func (s SocketServer) handleSubmit(req gwRequest) gwResponse {
	now := s.clock()
	if s.LocalOnly {
		env, err := comms.ParseEnvelope(req.Message)
		if err == nil && (env.From.Cell != s.Cell || env.To.Cell != s.Cell) {
			err = fmt.Errorf("%w: local-only gateway accepts its own cell only", ErrCrossCellPair)
			jerr := journalRefusal(s.Root, s.Cell, req.Message, err, now)
			return gwResponse{Receipt: &socketReceipt{Accepted: false, Detail: refusalDetail(err, jerr)}}
		}
	}
	// The send flows through the ONE service path both listeners share
	// (service.go): the deterministic admission first, then this ingress's
	// filter, the outbound prose gate. A deterministic refusal is terminal (the
	// gate is never consulted); a non-clean gate verdict holds the message.
	svc, err := s.service()
	if err != nil {
		jerr := journalRefusal(s.Root, s.Cell, []byte(req.Message), err, now)
		return gwResponse{Receipt: &socketReceipt{Accepted: false, Detail: refusalDetail(err, jerr)}}
	}
	res, err := svc.Send(context.Background(), s.caller(), []byte(req.Message), now)
	if errors.Is(err, server.ErrAcceptedWrite) {
		return gwResponse{Receipt: &socketReceipt{ID: res.Env.ID, Accepted: false, Detail: err.Error()}}
	}
	if err != nil {
		// ONE journal line per refusal (refusal.go, #1165) — the refusal
		// stands regardless; a journal write failure rides on the detail.
		jerr := journalRefusal(s.Root, s.Cell, []byte(req.Message), err, now)
		return gwResponse{Receipt: &socketReceipt{Accepted: false, Detail: refusalDetail(err, jerr)}}
	}
	if res.Stage == contract.StageHeld && res.HoldErr != nil {
		// The held mailbox did not take the message, so no issue was filed
		// either. Tell the sender, and the operator on the gateway's log.
		err := holdFailure(res.Env.ID, res.HoldErr)
		fmt.Fprintln(os.Stderr, err)
		return gwResponse{Receipt: &socketReceipt{ID: res.Env.ID, Accepted: false, Detail: err.Error()}}
	}
	if res.Stage == contract.StageHeld {
		// Held by the prose gate — held mailbox + a filed issue carrying the
		// digest. Never a silent drop: the sender is told it is held, not sent.
		return gwResponse{Receipt: &socketReceipt{ID: res.Env.ID, Accepted: false,
			Detail: fmt.Sprintf("commsgw: outbound prose gate: %s — held for human review, not sent", res.Verdict)}}
	}
	_ = EmitCrossCellInboxItem(s.Root, res.Env, now, s.Emitter, s.Filer) // no-op for within-cell (IsCrossCell false)
	return gwResponse{Receipt: &socketReceipt{ID: res.Env.ID, Accepted: true}}
}

// handlePoll and handleAck go through the service, which binds the caller to
// this gateway's own cell in every mode: another cell's mailbox is refused
// (C2(a) on medici-finance/assay#6567; before it, only local-only mode refused).
// errLocalOnlyMailbox keeps local-only mode's own refusal text; the service
// refuses the same request in every mode with ErrMailboxForeignCell.
const errLocalOnlyMailbox = "commsgw: local-only gateway refuses another cell's mailbox"

func (s SocketServer) handlePoll(req gwRequest) gwResponse {
	if s.LocalOnly && req.Cell != s.Cell {
		return gwResponse{Error: errLocalOnlyMailbox}
	}
	svc, err := s.service()
	if err != nil {
		return gwResponse{Error: err.Error()}
	}
	notices, err := svc.Poll(s.caller(), req.Cell, req.Role)
	if err != nil {
		return gwResponse{Error: err.Error()}
	}
	out := make([]socketNotice, 0, len(notices))
	for _, n := range notices {
		out = append(out, socketNotice{ID: n.ID, From: n.From, Verb: n.Verb, Class: n.Class, Payload: n.Payload, Sent: n.Sent})
	}
	return gwResponse{Notices: out}
}

func (s SocketServer) handleAck(req gwRequest) gwResponse {
	if s.LocalOnly && req.Cell != s.Cell {
		return gwResponse{Error: errLocalOnlyMailbox}
	}
	svc, err := s.service()
	if err != nil {
		return gwResponse{Error: err.Error()}
	}
	if err := svc.Ack(s.caller(), req.Cell, req.Role, req.ID); err != nil {
		return gwResponse{Error: err.Error()}
	}
	return gwResponse{}
}

func writeLine(conn net.Conn, resp gwResponse) {
	raw, err := json.Marshal(resp)
	if err != nil {
		raw = []byte(`{"error":"commsgw: response encoding failed"}`)
	}
	_, _ = conn.Write(append(raw, '\n'))
}

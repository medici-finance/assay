package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/comms"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/decide"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
)

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

// send checks a message in the order that usage gives, signs it and submits it. Its payload is stdin, as one JSON string.
func (s *session) send(args []string) error {
	fs := s.flags("send")
	rawTo := fs.String("to", "", "destination desk-role (within this cell unless --to-cell is given)")
	rawToCell := fs.String("to-cell", "", "destination cell (default: this session's own cell)")
	rawVerb := fs.String("verb", "", "message verb (a lane-ACL vocabulary member; with --to-cell only cross-cell verbs are accepted, "+
		"and focus-on is advisory — the receiving desk may decline it)")
	class := fs.String("class", "routine", "handling class: routine | sensitive")
	var refs list
	fs.Var(&refs, "ref", "cross-reference id (repeatable)")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "usage: deskcomms send --to <role> [--to-cell <cell>] --verb <verb> "+
			"[--class routine|sensitive] [--ref <id>]... < payload")
		fs.SetOutput(os.Stderr)
		fs.PrintDefaults()
		s.detail = "help"
		return kit.Refused("send: help requested")
	} else if err != nil {
		s.detail = "bad arguments"
		return kit.Refused("send: " + err.Error())
	}
	verb, to := strings.TrimSpace(*rawVerb), comms.Lane{Cell: strings.TrimSpace(*rawToCell), Role: strings.TrimSpace(*rawTo)}
	if verb == "" {
		return kit.Refused("send: --verb is required")
	}
	if move, bad := decide.Reserved(verb); bad {
		s.detail = "reserved-verb: " + verb
		return kit.Refusedf("refused: reserved-verb — %q names a human-gate action (%q). deskcomms carries "+
			"desk-to-desk messages, never a move only a human may make; this verb can never "+
			"be on a lane, so it is refused before it is sent.", verb, move)
	}
	if to.Role == "" {
		return kit.Refused("send: --to is required")
	}
	if to.Cell != "" && !slices.Contains(comms.CrossVerbs, verb) {
		s.detail = "cross-cell-verb: " + verb
		return kit.Refusedf("refused: cross-cell-verb — %q is not in the cross-cell allow-set {%s}. Cross-cell "+
			"messages carry only the ruled read-only/advisory verbs; any other verb is refused "+
			"before it is sent.", verb, strings.Join(comms.CrossVerbs, ", "))
	}
	if s.anonymous() {
		return kit.Refused("send: session identity is not established (see DESK_CELL / DESK_ROLE)")
	}
	if to.Cell == "" {
		to.Cell = s.cell
	}
	s.bucket = to.Cell + "/" + to.Role
	text, err := io.ReadAll(os.Stdin)
	if err != nil {
		return kit.Unverifiable("send: could not read payload from stdin", err)
	}
	payload, _ := json.Marshal(string(text))
	raw, err := json.Marshal(comms.Envelope{Schema: comms.Schema, ID: messageID(), Cell: s.cell,
		From: comms.SenderID{Cell: s.cell, Role: s.role, App: kit.RoleAppLoginOrEmpty(s.role)}, To: to,
		Verb: verb, Class: strings.TrimSpace(*class), Refs: refs, Payload: payload, Sent: time.Now().UTC()})
	if err != nil {
		return kit.Unverifiable("send: could not encode envelope", err)
	}
	e, err := comms.Parse(raw)
	if err != nil {
		s.detail = "parse: " + err.Error()
		return kit.Refused("refused: parse — " + err.Error())
	}
	if !comms.Allowed(e.From, e.Verb, e.To) {
		s.detail = "acl-out-of-lane"
		return kit.Refusedf("refused: acl — lane (%s/%s) --%s--> (%s/%s) is not permitted (deny-by-default; "+
			"cross-cell reach is the-desk <-> the-desk over the ruled cross-cell verbs only)",
			e.From.Cell, e.From.Role, e.Verb, e.To.Cell, e.To.Role)
	}
	if err := scan.Body(text); err != nil {
		s.detail = "bodycheck: " + err.Error()
		return kit.Refused("refused: bodycheck — " + err.Error())
	}
	if err := kit.AllowWrite("deskcomms", s.bucket, 0); err != nil {
		s.detail = "ratelimit: " + err.Error()
		return err
	}
	key, err := signingKey(env("DESK_COMMS_KEY"))
	if err != nil {
		return err
	}
	if e.Sig, err = comms.Mint(s.cell, s.role, e.ID, rand16().String(), time.Now(), key); err != nil {
		s.detail = "mint: " + err.Error()
		return kit.Unverifiable("could-not-mint: "+err.Error(), err)
	}
	if raw, err = json.Marshal(e); err != nil {
		return kit.Unverifiable("send: could not encode signed envelope", err)
	}
	r, err := s.ask(comms.Request{Op: "submit", Message: raw})
	if err == nil && r.Receipt == nil {
		err = fmt.Errorf("%w: gateway returned no receipt", errUnreachable)
	}
	if err != nil {
		return s.failed("submit", err)
	}
	if !r.Receipt.Accepted {
		s.detail = "gateway-refused"
		return kit.Refused("refused: gateway did not accept the message: " + r.Receipt.Detail)
	}
	s.detail = fmt.Sprintf("sent %s --%s--> %s/%s (id %s)", s.role, verb, to.Cell, *rawTo, r.Receipt.ID)
	fmt.Println(s.detail)
	return nil
}

func signingKey(path string) (ed25519.PrivateKey, error) {
	if path == "" {
		return nil, kit.Unverifiable("could-not-mint: no signing key configured — set DESK_COMMS_KEY to this desk-role's "+
			"custody-managed ed25519 key (mode 0600)", nil)
	}
	unreadable := func(err error) (ed25519.PrivateKey, error) {
		return nil, kit.Unverifiable("could-not-mint: signing key is not readable", err)
	}
	_, fi, err := cred.Lstat(path, false)
	if err != nil {
		return unreadable(err)
	}
	if err := cred.OwnerOnly(path, fi); err != nil {
		return nil, kit.Refused("refused: comms signing key custody: " + err.Error())
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return unreadable(err)
	}
	raw, err := hex.DecodeString(strings.TrimSpace(string(text)))
	switch {
	case err != nil:
		err = fmt.Errorf("key is not valid hex: %w", err)
	case len(raw) == ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(raw), nil
	case len(raw) == ed25519.PrivateKeySize:
		return raw, nil
	default:
		err = fmt.Errorf("key is %d bytes; want a %d-byte seed or %d-byte private key", len(raw), ed25519.SeedSize, ed25519.PrivateKeySize)
	}
	return nil, kit.Unverifiable("could-not-mint: signing key is malformed", err)
}

type id16 [16]byte

func rand16() (b id16) {
	rand.Read(b[:]) // never fails: it stops the program instead
	return b
}

func (b id16) String() string { return hex.EncodeToString(b[:]) }

// messageID is a random version 4 UUID.
func messageID() string {
	b := rand16()
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

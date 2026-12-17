// Package commsqueue is the durable on-disk queue SHARED between cmd/commsgw
// (the gateway, which writes it) and cmd/commsloop (the drain consumer, which
// reads and retires it). The two are SEPARATE binaries/processes, so they agree
// on disk, never over an in-process channel.
//
// The disk shape itself now lives in the public comms module's file backend
// (github.com/medici-finance/assay/comms/backend/file). This package keeps the
// historical names as aliases so its callers compile unchanged, and keeps the
// Assay-only quarantine filing (quarantine.go), which reaches the forge through
// deskfile and so must stay out of the public module.
package commsqueue

import (
	"github.com/medici-finance/assay/comms/backend/file"
)

// AcceptedItem is one message durably queued for commsloop to drain.
type AcceptedItem = file.AcceptedItem

// HeldItem is one quarantined message: held for a human, never dropped.
type HeldItem = file.HeldItem

// Notice is one message a role's mailbox holds, mirroring
// cmd/deskcomms/gateway.go's wire shape field-for-field.
type Notice = file.Notice

// The queue operations, unchanged, from the public file backend.
var (
	AcceptedDir      = file.AcceptedDir
	HeldDir          = file.HeldDir
	MailboxDir       = file.MailboxDir
	MailboxAckedDir  = file.MailboxAckedDir
	WriteAccepted    = file.WriteAccepted
	ListAccepted     = file.ListAccepted
	RemoveAccepted   = file.RemoveAccepted
	WriteHeld        = file.WriteHeld
	ListHeld         = file.ListHeld
	DeliverToMailbox = file.DeliverToMailbox
	PollMailbox      = file.PollMailbox
	IsAcked          = file.IsAcked
	AckMailbox       = file.AckMailbox
)

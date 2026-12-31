package api

import "time"

// ExitAlone is the exit code of a worker that no controller ever answered. The same attempt gets a new pod, and nothing is counted as lost.
const ExitAlone = 11

// What the length of a stop is made of. DESIGN.md, "How long a stop takes", adds these up for each case; stop_test.go fails when a sum
// reaches StopWithin.
const (
	StopWithin = 15 * time.Second

	// MaxLease is the longest that a worker may go on without an answer from a controller. It is the default too.
	MaxLease = 12 * time.Second
	// FirstContact is how long a worker looks for a controller before one has answered. A pod whose creator is gone may start late, so
	// this is counted on top of the time it took to start.
	FirstContact = 5 * time.Second
	// FirstTry is the limit of each request in that time.
	FirstTry = 2 * time.Second
	// Beat is the pause between two heartbeats.
	Beat = 500 * time.Millisecond
	// BeatLimit is when a worker takes a heartbeat for lost and asks again on a new connection.
	BeatLimit = 5 * time.Second
	// BeatHold is how long a controller holds back the answer to a heartbeat, so that a stop reaches the worker as it happens. In that
	// time it looks for one every BeatLook.
	BeatHold = 2500 * time.Millisecond
	BeatLook = 100 * time.Millisecond
	// KillTime is what a worker takes at most to kill what it has started.
	KillTime = time.Second

	// StopLook is how often a controller reads the stop when nobody tells it that it changed.
	StopLook = 500 * time.Millisecond
	// StopAgain is when somebody who presses the stop asks once more. The board has the same number.
	StopAgain = time.Second
	// Spread is what the cluster takes at most to send new connections elsewhere once a controller is not ready.
	Spread = time.Second
	// FrozenTx is when the database ends a transaction whose controller has gone silent.
	FrozenTx = 2 * time.Second
)

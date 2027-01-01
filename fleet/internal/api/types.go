// Package api holds the wire types shared by the controller, the workers and the command line.
package api

import "github.com/medici-finance/assay/statusgen/fact"

// Check is one frozen check of a brief, exactly as statusgen reads it: the command, the typed expectations, and what it needs.
type Check = fact.Check

// Feedback retains the complete wording for workers that predate OwnerRequest.
const (
	OwnerIntro = "The owner of the repository sent it back and says: "
	StillOpen  = "\n\nStill open from before:\n"
)

// Spec is everything a worker is told. It never contains a forge key or a model key. Login is there only when the owner chose to use a
// subscription, and never for a check; so is Codex, a login out of the owner's pool.
type Spec struct {
	Attempt    int64   `json:"attempt"`
	Job        int64   `json:"job"`
	Key        string  `json:"key"`
	Kind       string  `json:"kind"` // build, review, check
	Title      string  `json:"title"`
	Brief      string  `json:"brief"`
	Feedback   string  `json:"feedback,omitempty"` // why the last try was sent back
	Try        int     `json:"try"`                // 1 for the first; worker loss does not raise it
	RepoPath   string  `json:"repo_path"`          // path under the controller URL, e.g. /git/assay
	Origin     string  `json:"origin,omitempty"`   // the repository on its forge, for the checkout's remote; programs read the forge and name from it
	Subject    string  `json:"subject"`            // commit to check out
	SubjectRef string  `json:"subject_ref"`        // ref that serves Subject
	Base       string  `json:"base,omitempty"`     // review: diff Base..Subject
	Checks     []Check `json:"checks,omitempty"`   // check: the ones to run; build and review: all, for guidance
	Idle       string  `json:"idle,omitempty"`     // review: which checks passed without the change when an earlier commit was checked, in words
	Model      string  `json:"model,omitempty"`
	Checkpoint bool    `json:"checkpoint,omitempty"`  // Subject is a saved checkpoint on top of Base
	Earlier    string  `json:"earlier,omitempty"`     // build: the commit that Feedback is about, one commit on a main of that time
	EarlierRef string  `json:"earlier_ref,omitempty"` // ref that serves Earlier

	OwnerRequest string `json:"owner_request,omitempty"` // build: latest request from the owner event
	// review: what earlier reviews of this job and its owner sent back, oldest first. Except for the owner's words it all comes from workers, so it is
	// data and no instructions.
	Rejected   []Rejection `json:"rejected,omitempty"`
	SeenRef    string      `json:"seen_ref,omitempty"`    // with Rejected: ref that serves the commit of the last one, "" if it is not there any more
	Claim      string      `json:"claim,omitempty"`       // with Rejected: what the builder of Subject says about its work
	Carried    bool        `json:"-"`                     // the worker's own note: the change of Earlier is in the working tree
	ModelToken string      `json:"model_token,omitempty"` // good for /model/ only: what an outside agent may be given
	Login      string      `json:"login,omitempty"`       // build and review: the subscription's token for Claude Code
	BudgetUSD  float64     `json:"budget_usd,omitempty"`  // with Login: what is left of today's budget
	Codex      string      `json:"codex,omitempty"`       // build and review: the auth.json of a login for Codex, which this attempt alone has
	LeaseSecs  int         `json:"lease_seconds"`
	LimitSecs  int         `json:"limit_seconds"`
	Old        *Old        `json:"old,omitempty"` // check: how to run the same rows without the change, and with the scripts as they were
}

// Rejection is what one review, or the owner, said about a commit that was sent back.
type Rejection struct {
	Commit   string `json:"commit"`
	Findings string `json:"findings"`
	Owner    bool   `json:"owner,omitempty"` // these are the owner's words: they ask for something
}

// Old says what a change is measured against: the commit it stands on, and which of its files may decide what a check says.
type Old struct {
	Parent  string   `json:"parent"`
	Restore []string `json:"restore,omitempty"` // existing scripts and tests that the change edits or deletes
	Drop    []string `json:"drop,omitempty"`    // new ones that an existing script could pick up
	Ask     bool     `json:"ask,omitempty"`     // the owner approves this job: say of every check whether it passes without the change
}

// RowResult is one executed check row.
type RowResult struct {
	ID        string `json:"id"`
	Command   string `json:"command"`
	ExitCode  int    `json:"exit_code"`
	Pass      bool   `json:"pass"`
	Unknown   bool   `json:"unknown,omitempty"` // it did not run, or its result says nothing: no pass, and no failure of the work either
	Output    string `json:"output"`            // tail, at most 16 KiB
	OutputSHA string `json:"output_sha"`
}

// Result ends an attempt.
type Result struct {
	Outcome string      `json:"outcome"`           // ok or wrong. A worker that cannot tell exits without a result and is replaced.
	Detail  string      `json:"detail"`            // build that is ok: the builder's own words
	Head    string      `json:"head,omitempty"`    // build: new head commit
	Bundle  []byte      `json:"bundle,omitempty"`  // build: git bundle Base..Head (ref refs/heads/result)
	Subject string      `json:"subject,omitempty"` // review/check: commit actually examined
	Rows    []RowResult `json:"rows,omitempty"`
	Look    string      `json:"look,omitempty"`  // check: every row passed, but a person must look first, and why
	Idle    []string    `json:"idle,omitempty"`  // check: those that pass without the change too
	Notes   string      `json:"notes,omitempty"` // check: what no check notices or nobody could try, for whoever reviews the job next. review: what is no reason to reject, for the owner
}

// Usage is what one run of Claude Code on a subscription used, by its own account and at list prices, or one run of Codex, which knows no price.
type Usage struct {
	USD     float64 `json:"usd"`
	In      int64   `json:"input_tokens"`
	Out     int64   `json:"output_tokens"`
	Cached  int64   `json:"cached_tokens,omitempty"` // Codex: the part of In that was read from the cache
	Write   int64   `json:"write_tokens,omitempty"`  // Codex: the part of In that was written to it
	Problem string  `json:"problem,omitempty"`       // LoginRefused, PlanUsedUp or LoginOdd
	Until   int64   `json:"until,omitempty"`         // Codex, PlanUsedUp: when the limit ends, in Unix seconds; 0 is not known
	Why     string  `json:"why,omitempty"`           // Codex: what it said about it
}

// Problems with a login that the owner has to know.
const (
	LoginRefused = "login"
	PlanUsedUp   = "limit"
	LoginOdd     = "odd"  // Codex: OpenAI turned the login away, for a reason that says nothing about it
	LoginLost    = "lost" // Codex: it has renewed the login into something that the fleet cannot keep
)

// Left is the reply to POST /attempt/usage: what is left of today's budget.
type Left struct {
	USD  float64 `json:"usd"`
	Over bool    `json:"over,omitempty"` // Codex: nothing is left. Without a price for the model nobody can say, and it stays false
}

// Heartbeat is the reply to POST /attempt/heartbeat.
type Heartbeat struct {
	Stop bool `json:"stop"`
}

// LoginDir is where a worker keeps the login of Codex: in memory, never on a disk. Not under /tmp, where Codex would not put its helpers.
const LoginDir = "/login"

// ShowLimit is how much of what a worker says is kept for the board.
const ShowLimit = 32 << 10

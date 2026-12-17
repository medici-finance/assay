package main

// rowforgelane.go — the one decision about whether an admitted Verify row
// reads the forge, and the one credential such a read uses.
//
// Before this file, two deciders handed forge access to admitted rows. A row
// whose command passed --acceptance-forge got the run credential's path
// (runcredential.go). Every admitted row got the row-read socket, and the run
// answered it through deskread under the invoking process's DESK_LOOP role,
// which minted a second credential (rowreadbroker.go). admittedRowForgeLane is
// now the only place that decides either hand-off, and the run credential is
// the only credential behind both. Design: docs/row-forge-lane.md.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/medici-finance/assay/statusgen/briefdoc"
)

// rowEnvForgeRead is the Env cell a row writes to declare that it reads the
// forge: `host:forge-read`.
const rowEnvForgeRead = rowEnvHost + ":forge-read"

// rowForgeLaneCred names the credential class in the witness line. It is the
// class, never a value.
const rowForgeLaneCred = "verifier-run-read"

// rowForgeLane is what admittedRowForgeLane decides for one row.
type rowForgeLane struct {
	// broker: the row is handed the run's row-read socket.
	broker bool
	// credential: the row is handed the run credential's file path.
	credential bool
	// kind names the lane in the witness line; "" when the row gets nothing.
	kind string
	// declared records whether the row's own Env cell declared the read.
	declared bool
}

func (l rowForgeLane) open() bool { return l.broker || l.credential }

// admittedRowForgeLane is the only decider of forge access for a row of an
// admitted run. It is default-deny: a row gets the row-read socket only when
// its own Env cell is `host:forge-read`, and the run credential's path only
// when it declared that or is the run's own rule-51 companion. An unadmitted
// run gets nothing from here; it keeps the caller's environment as before.
//
// One transition clause stands, stated so it is not overclaimed: an
// undeclared row whose command passes --acceptance-forge is still handed the
// credential path, because the existing corpus wrote those rows before the
// declaration existed. Its witness line says declared=no. Removing the clause
// is the follow-up once those rows declare (docs/row-forge-lane.md).
func admittedRowForgeLane(admitted, declared, internal bool, command string) rowForgeLane {
	switch {
	case !admitted:
		return rowForgeLane{}
	case internal:
		return rowForgeLane{credential: true, kind: "rule-51"}
	case declared:
		return rowForgeLane{broker: true, credential: rowReadsForge(command), kind: "declared", declared: true}
	case rowReadsForge(command):
		return rowForgeLane{credential: true, kind: "acceptance-forge"}
	}
	return rowForgeLane{}
}

// rowEnvForgeReadOf reports whether an Env cell declares `host:forge-read`.
func rowEnvForgeReadOf(cell string) bool {
	base, _, _ := splitRowEnvNames(cell)
	env, _, known := resolveRowEnv(base)
	return known && env == rowEnvForgeRead
}

// rowForgeReadList is, index for index with rowDeclaredLists, whether each
// row's own Env cell declares `host:forge-read`.
func rowForgeReadList(section string) []bool {
	var out []bool
	for _, c := range briefdoc.CompileVerification(section) {
		out = append(out, rowEnvForgeReadOf(c.EnvCell))
	}
	return out
}

// runForgeLaneRow runs one admitted row through the lane its decision opened.
// The run credential is minted (once per run) and checked before the row
// starts. A row that would need it and cannot have it is could-not-run and is
// never scored. The row's witness note leads with the lane's record: the
// credential class, repository, grant, a digest of the value and the read
// counts. The value itself is never in it.
func runForgeLaneRow(lane rowForgeLane, plan shellPlan, run func(shellPlan) runResult) (res runResult) {
	refuse := func(why string) runResult {
		return runResult{exit: -1, couldNotRun: true,
			reason: "could-not-check: the row reads the forge, and " + why}
	}
	cred := plan.readCred
	if cred == nil {
		return refuse("this run holds no verifier run-scoped read-only credential")
	}
	path, secret, err := cred.ensure()
	if err != nil {
		return refuse("the verifier's run-scoped read-only credential is unavailable: " + err.Error())
	}
	grant, err := runCredentialGrant(path)
	if err != nil {
		return refuse(err.Error())
	}
	for _, g := range grant {
		if g == "actions" {
			return refuse("the run credential's grant names actions, and this lane never reads Actions")
		}
	}
	env := append([]string(nil), plan.rowEnv()...)
	if lane.credential {
		env = append(env, runCredentialEnv+"="+path)
	}
	var reader *runCredentialComments
	if lane.broker {
		reader = &runCredentialComments{repo: cred.repo}
		stop, sock, err := startRowreadBroker(plan.rowScratch, reader)
		if err != nil {
			return refuse("the run's row-read socket could not start: " + err.Error())
		}
		defer func() {
			if err := stop(); err != nil {
				res.forgeLane += " socket-cleanup=failed"
			}
		}()
		env = append(env, rowreadSocketVar+"="+sock)
	}
	plan.env = env
	res = run(plan)
	res.forgeLane = rowForgeLaneWitness(lane, cred.repo, grant, secret, reader)
	return res
}

// rowForgeLaneWitness is the lane's witness line. It names the credential by
// class and digest; it never carries the value.
func rowForgeLaneWitness(lane rowForgeLane, repo string, grant []string, secret string, reader *runCredentialComments) string {
	sum := sha256.Sum256([]byte(secret))
	declared := "no"
	if lane.declared {
		declared = "yes"
	}
	w := "forge-read: lane=" + lane.kind + " declared=" + declared +
		" cred=" + rowForgeLaneCred + " repo=" + repo +
		" grant=" + strings.Join(grant, ",") +
		" cred-digest=sha256:" + hex.EncodeToString(sum[:])[:12]
	if reader != nil {
		w += " reads=" + strconv.FormatInt(reader.reads.Load(), 10) +
			" could-not=" + strconv.FormatInt(reader.couldNot.Load(), 10)
	}
	return w
}

// runCredentialGrant is the sorted permission names of the run credential's
// recorded grant (its .perms sidecar), each already checked to be "read".
func runCredentialGrant(path string) ([]string, error) {
	perms, err := readRunCredentialPerms(path)
	if err != nil {
		return nil, err
	}
	var names []string
	for k := range perms {
		names = append(names, k)
	}
	sort.Strings(names)
	return names, nil
}

// startRowreadBroker serves one row's row-read socket in a directory of its
// own under scratch, answered by reader, until the returned stop is called.
// stop reports whether that directory could be removed.
func startRowreadBroker(scratch string, reader issueCommentsReader) (func() error, string, error) {
	sock, dir, err := rowreadSocketPath(scratch)
	if err != nil {
		return nil, "", err
	}
	stopServe, err := serveRowread(sock, reader)
	if err != nil {
		return nil, "", errors.Join(err, os.RemoveAll(dir))
	}
	return func() error { stopServe(); return os.RemoveAll(dir) }, sock, nil
}

// rowreadForgeBase is the REST base the brokered reader reads. Tests point it
// at a fake forge; nothing else sets it.
var rowreadForgeBase = githubAPIBase

// rowreadCommentPages bounds one issue's comment read.
const rowreadCommentPages = 30

// runCredentialComments reads issue comments for the row-read broker with the
// run credential and nothing else: the client comes from admittedForgeClient,
// the one source of a forge credential in an admitted context. There is no
// fallback. Outside an admitted run, or with no usable run credential, every
// read is a could-not-check. It reads only the credential's own repository.
type runCredentialComments struct {
	repo     string
	reads    atomic.Int64
	couldNot atomic.Int64
}

func (r *runCredentialComments) IssueComments(repo string, number int) ([]issueComment, error) {
	cs, err := r.read(repo, number)
	if err != nil {
		r.couldNot.Add(1)
		return nil, err
	}
	r.reads.Add(1)
	return cs, nil
}

func (r *runCredentialComments) read(repo string, number int) ([]issueComment, error) {
	if r.repo == "" || !strings.EqualFold(repo, r.repo) {
		return nil, fmt.Errorf("%s is outside the run credential's one repository", repo)
	}
	c := admittedForgeClient()
	if c == nil {
		return nil, errors.New("this process is not an admitted run, so it holds no run credential")
	}
	var all []issueComment
	for page := 1; page <= rowreadCommentPages; page++ {
		url := fmt.Sprintf("%s/repos/%s/issues/%d/comments?per_page=100&page=%d", rowreadForgeBase, repo, number, page)
		body, status, err := c.get(url)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, errors.New(httpReason(status, body))
		}
		var cs []issueComment
		if err := json.Unmarshal(body, &cs); err != nil {
			return nil, fmt.Errorf("unreadable comment page: %v", err)
		}
		all = append(all, cs...)
		if len(cs) < 100 {
			return all, nil
		}
	}
	return nil, fmt.Errorf("more than %d pages of comments", rowreadCommentPages)
}

// rowreadUndeclared is the answer `statusgen rowread` gives inside an admitted
// row the run handed no row-read socket: a could-not-check, and no reader of
// its own.
func rowreadUndeclared(stderr io.Writer) int {
	if _, err := fmt.Fprintln(stderr, "statusgen rowread: could-not-check: this admitted Verify row does not declare `"+
		rowEnvForgeRead+"` in its Env cell, so the run handed it no forge-read lane"); err != nil {
		// The reason never reached the row; the answer is could-not-check all the same.
		return rowreadExitCouldNot
	}
	return rowreadExitCouldNot
}

package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/handoff"
)

const (
	contextLong = `statusgen context — offline future-state resolver (statusgen/20)

discover  enumerate owners and consumers of the declaring brief's target and
          emit a context-handoff receipt
recheck   compare a prior receipt with a new snapshot: preserved, reconcile or hold
check     check a handoff's amendment obligations (and manifest, patches) against
          the snapshot
dispose   record a continue, adapt or stop decision on a product-binding
          mismatch, or an unbound or undiscovered gap, in a
          context-handoff-v3 receipt

Every verb reads only --snapshot DIR (dispose reads none) and the files it
names. A snapshot with no product section gives an architecture-only receipt:
product alignment is reported unchecked, never aligned. A snapshot with one
gives a context-handoff-v3 receipt that assesses each brief's declared
outcome-revision against the current approved product target; an unbound or
undiscovered binding is unknown, and a mismatch is a projection, never a veto.

Exit: 0 pass, 1 refuse/reconcile/invalid input, 2 usage, 3 hold (could-not-check).
See docs/context-handoff.md.`
	contextCheckLong = `check reads HANDOFF (a context-handoff record) and any further files: one
amendment-manifest-v1 record, recognised by its schema, and candidate patches,
keyed by their digest. It refuses an obligation that is unbound, does not apply
exactly to its base revision, rewrites populated Evidence or a dated source
account, rebinds an active claim without an acknowledged adjustment or
cancellation, patches a delivered brief, or contradicts an approved rival.`
	contextDisposeLong = `dispose reads RECEIPT (a context-handoff-v3 receipt) and writes it back to
stdout with one product disposition appended. --basis is the digest of the
receipt the decision was made on and --expected-revision the current approved
product target it was made against: a disposition prepared on another receipt,
or against a target that is no longer current (a stale rebinding), is refused.
--by must be the receipt's deciding role. A disposition changes no lifecycle,
impact disposition or next act; stop is a recorded decision, not a cancellation.
Exit: 0 recorded, 1 refused or invalid input, 2 usage.`
)

// contextRun is one verb's run. A verb returns an exitCode once it has said why itself.
type contextRun struct {
	verb     string
	out, err io.Writer
	json     bool
	snapshot string
}

type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit %d", int(e)) }

func (r *contextRun) fail(format string, a ...any) error {
	contextLine(r.err, "statusgen context %s: "+format, append([]any{r.verb}, a...)...)
	return exitCode(1)
}

// contextLine prints one line and keeps it one: input text cannot break it, reorder it or hide in it.
func contextLine(w io.Writer, format string, a ...any) {
	var b strings.Builder
	for s := fmt.Sprintf(format, a...); s != ""; {
		r, n := utf8.DecodeRuneInString(s)
		switch {
		case r == utf8.RuneError && n == 1:
			fmt.Fprintf(&b, "\\x%02x", s[0])
		case unicode.Is(unicode.Bidi_Control, r):
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			b.WriteString(oneLine(s[:n]))
		}
		s = s[n:]
	}
	fmt.Fprintln(w, b.String())
}

// Context is `statusgen context`: what a planned change touches, resolved offline from a snapshot.
func Context(args []string, stdout, stderr io.Writer) int {
	unknown := func(verb string) error {
		return fmt.Errorf("unknown verb %q (want one of: discover, recheck, check, dispose)", verb)
	}
	root := &cobra.Command{
		Use: "statusgen context", Short: "offline future-state resolver over an explicit snapshot", Long: contextLong,
		SilenceErrors: true, SilenceUsage: true, CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return unknown(args[0])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Fprint(stderr, cmd.UsageString())
			return exitCode(2)
		},
	}
	root.AddCommand(
		contextVerb(&cobra.Command{Use: "discover --snapshot DIR [--json]",
			Short: "enumerate owners and consumers and emit a context-handoff receipt", Args: cobra.NoArgs}, (*contextRun).discover),
		contextVerb(&cobra.Command{Use: "recheck --snapshot DIR RECEIPT [--json]",
			Short: "compare a prior receipt with a new snapshot", Args: cobra.ExactArgs(1)}, (*contextRun).recheck),
		contextVerb(&cobra.Command{Use: "check --snapshot DIR HANDOFF [MANIFEST] [PATCH...] [--json]",
			Short: "check a handoff's amendment obligations against the snapshot", Long: contextCheckLong, Args: cobra.MinimumNArgs(1)},
			(*contextRun).check),
		contextDispose(),
		// cobra's hidden completion commands would otherwise answer.
		&cobra.Command{Use: cobra.ShellCompRequestCmd, Aliases: []string{cobra.ShellCompNoDescRequestCmd}, Hidden: true, DisableFlagParsing: true,
			Args: func(cmd *cobra.Command, _ []string) error { return unknown(cmd.CalledAs()) }, Run: func(*cobra.Command, []string) {}})
	root.SetIn(strings.NewReader(""))
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs(append([]string{}, args...)) // never nil: cobra reads os.Args for nil
	err := root.Execute()
	var code exitCode
	switch {
	case err == nil:
		return 0
	case errors.As(err, &code):
		return int(code)
	}
	contextLine(stderr, "statusgen context: %v", err)
	fmt.Fprintln(stderr, "Run 'statusgen context --help' for usage.")
	return 2
}

func contextVerb(cmd *cobra.Command, run func(*contextRun, []string) error) *cobra.Command {
	var r contextRun
	cmd.Flags().StringVar(&r.snapshot, "snapshot", "", "snapshot root directory (snapshot.json plus sources/<id>/); required")
	cmd.Flags().BoolVar(&r.json, "json", false, "emit the result as JSON")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		r.verb, r.out, r.err = cmd.Name(), cmd.OutOrStdout(), cmd.ErrOrStderr()
		if r.snapshot == "" {
			contextLine(r.err, "statusgen context %s: --snapshot DIR is required", r.verb)
			return exitCode(2)
		}
		return run(&r, args)
	}
	return cmd
}

func (r *contextRun) load() (*handoff.Snapshot, error) {
	root, err := os.OpenRoot(r.snapshot)
	if err != nil {
		return nil, r.fail("snapshot: %v", err)
	}
	defer root.Close()
	s, err := handoff.Load(root.FS())
	if err != nil {
		return nil, r.fail("%v", err)
	}
	return s, nil
}

func (r *contextRun) read(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, r.fail("%v", err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, handoff.MaxInputBytes+1))
	if err != nil {
		return nil, r.fail("%s: %v", path, err)
	}
	if len(b) > handoff.MaxInputBytes {
		return nil, r.fail("%s: larger than %d bytes", path, handoff.MaxInputBytes)
	}
	return b, nil
}

func (r *contextRun) receipt(path string) (*handoff.Handoff, error) {
	b, err := r.read(path)
	if err != nil {
		return nil, err
	}
	h, err := handoff.Decode(b)
	if err != nil {
		return nil, r.fail("%s: %v", path, err)
	}
	return h, nil
}

func (r *contextRun) line(format string, a ...any) { contextLine(r.out, format, a...) }

func (r *contextRun) printJSON(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return r.fail("%v", err)
	}
	fmt.Fprintf(r.out, "%s\n", b)
	return nil
}

func (r *contextRun) findings(list []handoff.Finding) {
	for _, f := range list {
		r.line("%s: %s: %s", f.Class, f.Scope, f.Reason)
	}
}

func (r *contextRun) coverage(h *handoff.Handoff) {
	or := func(s *string) string {
		if s == nil {
			return "-"
		}
		return *s
	}
	cov := h.Discovery.Coverage
	r.line("coverage: %s", cov.State)
	for _, u := range cov.Unavailable {
		r.line("  could-not-check: %s: %s", u.Source, u.Reason)
	}
	pr := h.Product
	if pr == nil {
		r.line("scope: %s", handoff.ArchitectureOnly)
		return
	}
	r.line("scope: %s", handoff.ProductAssessed)
	for _, t := range pr.Targets {
		r.line("product target %s@%s: %s (%s)", t.Outcome, t.Revision, t.Approval, t.Reference)
	}
	for _, b := range pr.Bindings {
		r.line("product binding %s: %s outcome %s declared %s selected %s: %s",
			b.Subject, b.State, or(b.Outcome), or(b.Declared), or(b.Selected), b.Reason)
	}
	for _, a := range pr.Assessments {
		r.line("product %s %s %s: %s (%s) bound %s current %s: %s",
			a.Relation, a.Subject, or(a.Outcome), a.Result, a.Coverage, or(a.Bound), or(a.Current), a.Reason)
	}
	for _, d := range pr.Dispositions {
		r.line("product disposition %s %s: %s against %s by %s on %s: %s",
			d.Subject, d.Outcome, d.Decision, d.ExpectedRevision, d.DecidedBy, d.Basis, d.Rationale)
	}
}

func (r *contextRun) discover([]string) error {
	s, err := r.load()
	if err != nil {
		return err
	}
	h, err := handoff.Discover(s)
	if err != nil {
		return r.fail("%v", err)
	}
	if r.json {
		fmt.Fprintf(r.out, "%s\n", h.Canonical())
	} else {
		r.line("receipt %s declared by %s", h.Digest(), h.DeclaredBy)
		r.coverage(h)
		for _, im := range h.Impacts {
			rel := im.Relationship
			r.line("impact %s: %s (%s %s at %s): %s", im.Subject, im.Disposition, rel.Basis, rel.Edge, rel.Locator, im.Reason)
		}
		for _, w := range h.ActiveWork {
			r.line("active work %s: %s: %s", w.Subject, w.Claim, w.Treatment)
		}
		r.line("next act: %s", h.Readiness.NextAct)
		for _, p := range h.Readiness.Prerequisites {
			r.line("  prerequisite: %s", p)
		}
	}
	if h.Discovery.Coverage.State != "complete" {
		return exitCode(3)
	}
	return nil
}

func (r *contextRun) recheck(args []string) error {
	prior, err := r.receipt(args[0])
	if err != nil {
		return err
	}
	s, err := r.load()
	if err != nil {
		return err
	}
	merged, findings, err := handoff.Recheck(prior, s)
	if err != nil {
		return r.fail("%v", err)
	}
	outcome, exit := "current", error(nil)
	switch {
	case handoff.Has(findings, handoff.Reconcile):
		outcome, exit = "reconcile", exitCode(1)
	case handoff.Has(findings, handoff.Hold):
		outcome, exit = "hold", exitCode(3)
	}
	if r.json {
		if err := r.printJSON(struct {
			Outcome  string            `json:"outcome"`
			Prior    string            `json:"prior"`
			Receipt  *handoff.Handoff  `json:"receipt"`
			Findings []handoff.Finding `json:"findings"`
		}{outcome, prior.Digest(), merged, append([]handoff.Finding{}, findings...)}); err != nil {
			return err
		}
		return exit
	}
	r.line("recheck %s: %s", prior.Digest(), outcome)
	r.findings(findings)
	r.line("receipt %s", merged.Digest())
	r.coverage(merged)
	return exit
}

func (r *contextRun) check(args []string) error {
	h, err := r.receipt(args[0])
	if err != nil {
		return err
	}
	var manifest *handoff.Manifest
	patches := map[string][]byte{}
	for _, p := range args[1:] {
		b, err := r.read(p)
		if err != nil {
			return err
		}
		var probe struct {
			Schema string `json:"schema"`
		}
		if json.Unmarshal(b, &probe) != nil || probe.Schema != handoff.ManifestSchema {
			patches[handoff.PatchDigest(b)] = b
			continue
		}
		if manifest != nil {
			return r.fail("%s: a second manifest; check takes at most one", p)
		}
		if manifest, err = handoff.DecodeManifest(b); err != nil {
			return r.fail("%s: %v", p, err)
		}
	}
	s, err := r.load()
	if err != nil {
		return err
	}
	rep, err := handoff.Check(h, manifest, patches, s)
	if err != nil {
		return r.fail("%v", err)
	}
	if r.json {
		if err := r.printJSON(rep); err != nil {
			return err
		}
	} else {
		r.line("check %s: %s (current: %t)", rep.Receipt, rep.Outcome, rep.Current)
		r.findings(rep.Findings)
		for _, v := range rep.Verdicts {
			rule := ""
			if v.Rule != "" {
				rule = " [" + v.Rule + "]"
			}
			r.line("obligation %s on %s: %s%s: %s", v.Obligation, v.Subject, v.Outcome, rule, v.Reason)
		}
		r.coverage(h)
	}
	switch rep.Outcome {
	case "refuse":
		return exitCode(1)
	case "hold":
		return exitCode(3)
	}
	return nil
}

func contextDispose() *cobra.Command {
	cmd := &cobra.Command{
		Use: "dispose RECEIPT --subject ID --outcome REF --decision continue|adapt|stop --expected-revision REV --rationale TEXT " +
			"--by ROLE --basis DIGEST [--json]",
		Short: "record a continue, adapt or stop decision on a product-binding mismatch or an unbound or undiscovered gap",
		Long:  contextDisposeLong, Args: cobra.ExactArgs(1),
	}
	var d handoff.ProductDisposition
	required := []struct {
		name string
		to   *string
	}{{"subject", &d.Subject}, {"outcome", &d.Outcome}, {"decision", &d.Decision}, {"expected-revision", &d.ExpectedRevision},
		{"rationale", &d.Rationale}, {"by", &d.DecidedBy}, {"basis", &d.Basis}}
	for _, f := range required {
		cmd.Flags().StringVar(f.to, f.name, "", f.name+" of the disposition; required")
	}
	asJSON := cmd.Flags().Bool("json", false, "emit the updated receipt as canonical JSON (default: a summary)")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		r := &contextRun{verb: "dispose", out: cmd.OutOrStdout(), err: cmd.ErrOrStderr()}
		for _, f := range required {
			if *f.to == "" {
				contextLine(r.err, "statusgen context dispose: --%s is required", f.name)
				return exitCode(2)
			}
		}
		h, err := r.receipt(args[0])
		if err != nil {
			return err
		}
		out, err := handoff.Dispose(h, d)
		if err != nil {
			return r.fail("%v", err)
		}
		if *asJSON {
			fmt.Fprintf(r.out, "%s\n", out.Canonical())
			return nil
		}
		r.line("receipt %s (was %s)", out.Digest(), h.Digest())
		r.coverage(out)
		return nil
	}
	return cmd
}

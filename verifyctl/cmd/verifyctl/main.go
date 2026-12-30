// Command verifyctl runs the verify controller, submits runs to it, and reads its
// records back.
package main

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/medici-finance/assay/deskcore/verdict"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/check"
	"github.com/medici-finance/assay/verifyctl/controller"
	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/poll"
	"github.com/medici-finance/assay/verifyctl/publish"
	"github.com/medici-finance/assay/verifyctl/record"
	"github.com/medici-finance/assay/verifyctl/token"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: verifyctl controller|preflight|plan|submit|state|import [flags]")
		os.Exit(2)
	}
	modes := map[string]func([]string) error{"controller": runController, "preflight": runPreflight, "plan": plan, "submit": submit, "state": state, "import": importBrief}
	run, ok := modes[os.Args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "verifyctl: unknown mode %q\n", os.Args[1])
		os.Exit(2)
	}
	if err := run(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "verifyctl:", err)
		os.Exit(1)
	}
}

func scheme() *runtime.Scheme {
	s := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(s)
	_ = v1alpha1.AddToScheme(s)
	return s
}

func runController(args []string) error {
	var c controller.Config
	var probes string
	fl := flag.NewFlagSet("controller", flag.ExitOnError)
	fl.StringVar(&c.Namespace, "namespace", "", "namespace the runs and Jobs live in")
	fl.StringVar(&c.StageServiceAccount, "stage-service-account", "verify-stage", "identity of staging Pods")
	fl.StringVar(&c.WitnessServiceAccount, "witness-service-account", "verify-witness", "identity of witness Pods")
	fl.StringVar(&c.SourceBaseURL, "source-base-url", "https://github.com", "forge the sources are fetched from")
	fl.StringVar(&c.PullSecret, "pull-secret", "", "image pull Secret")
	fl.StringVar(&c.GoProxy, "goproxy", "https://proxy.golang.org", "module proxy for staging")
	fl.StringVar(&c.GoSumDB, "gosumdb", "sum.golang.org", "module checksum database for staging")
	fl.StringVar(&c.StorageClass, "storage-class", "", "storage class of the staging volume")
	fl.StringVar(&c.StorageSize, "storage-size", "10Gi", "size of the staging volume")
	fl.StringVar(&probes, "probe-targets", "", "comma-separated host:port list every witness Pod must fail to reach; name ones that are up")
	fl.IntVar(&c.MaxActive, "max-active", 2, "runs with a Job in flight at once")
	fl.DurationVar(&c.StageDeadline, "stage-deadline", 30*time.Minute, "deadline of a staging Job")
	fl.DurationVar(&c.Backoff, "backoff", 30*time.Second, "delay before the first infrastructure retry; doubles")
	fl.DurationVar(&c.InputRetry, "input-retry", 10*time.Minute, "how often a run held on a missing input tries again")
	var out outside
	out.register(fl)
	health := fl.String("health-address", ":8081", "address of /healthz and /readyz")
	records := fl.String("records", "", "directory records are written to")
	key := fl.String("signing-key", "", "mounted PEM file with the RSA signing key")
	work := pollFlags(fl)
	sources := fl.String("source-repos", "", "comma-separated owner/name list of repositories a check may read beside those of -poll-repos; a run that reads any other is held")
	elect := fl.Bool("leader-elect", true, "hold a lease so that only one controller acts")
	_ = fl.Parse(args)
	c.ProbeTargets = strings.FieldsFunc(probes, func(r rune) bool { return r == ',' })
	if c.Namespace == "" || *records == "" || *key == "" || len(c.ProbeTargets) == 0 {
		return fmt.Errorf("-namespace, -records, -signing-key and -probe-targets are required")
	}
	signer, err := record.LoadSigner(*key)
	if err != nil {
		return err
	}
	app, err := out.app()
	if err != nil {
		return err
	}
	if app != nil {
		c.Tokens, c.GitHubAPI = app, out.api
	}
	keys, err := out.recordKeys(signer.Public())
	if err != nil {
		return err
	}
	poller, err := work(c.SourceBaseURL, *records, keys...)
	if err != nil {
		return err
	}

	if c.Repos = commas(*sources); poller != nil {
		c.Repos = append(c.Repos, poller.Repos...)
	}

	ctrl.SetLogger(zap.New())
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return err
	}
	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme: scheme(), LeaderElection: *elect, LeaderElectionID: "verifyctl", LeaderElectionReleaseOnCancel: true,
		Metrics: metricsserver.Options{BindAddress: "0"}, HealthProbeBindAddress: *health,
		Cache: cache.Options{DefaultNamespaces: map[string]cache.Config{c.Namespace: {}}},
	})
	if err != nil {
		return err
	}
	// Reads go to the API server, not to the manager's cache; see Reconciler.Client.
	live, err := client.New(cfg, client.Options{Scheme: scheme()})
	if err != nil {
		return err
	}
	clientset, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return err
	}
	r := &controller.Reconciler{Client: live, Logs: controller.ClusterLogs{Interface: clientset}, Store: record.Dir(*records), Signer: signer, Config: c, Now: time.Now}
	if err := r.SetupWithManager(mgr); err != nil {
		return err
	}
	pub, err := out.publisher(app, *records, c.Namespace, signer, live)
	if err != nil {
		return err
	}
	if err := healthChecks(mgr, pub); err != nil {
		return err
	}
	if pub != nil {
		if err := mgr.Add(pub); err != nil {
			return err
		}
	}
	if poller != nil {
		poller.Client, poller.Namespace = live, c.Namespace
		poller.Records = compared(pub, poller.Records)
		if app != nil && poller.Forge.Token == nil {
			tokens := publish.Tokens{App: app, Want: token.ReadSource, Now: time.Now}
			poller.Forge.Token = func(ctx context.Context, repo string) (string, error) {
				tok, err := tokens.Get(ctx, repo)
				return tok.Value, err
			}
		}
		if err := mgr.Add(poller); err != nil {
			return err
		}
	}
	return mgr.Start(ctrl.SetupSignalHandler())
}

// healthChecks sets what the kubelet asks. /healthz says that the process answers, and nothing
// about publishing: a restart would not mend that. Without any check of its own the manager
// answers either path with 404.
func healthChecks(mgr manager.Manager, pub *publish.Publisher) error {
	err := errors.Join(mgr.AddHealthzCheck("up", healthz.Ping), mgr.AddReadyzCheck("up", healthz.Ping))
	if pub != nil {
		err = errors.Join(err, mgr.AddReadyzCheck("records", pub.Ready))
	}
	return err
}

// compared holds the records back until the publisher, if there is one, has completed them.
func compared(pub *publish.Publisher, load func() ([]record.Statement, error)) func() ([]record.Statement, error) {
	if pub == nil {
		return load
	}
	return func() ([]record.Statement, error) {
		if err := pub.Compared(); err != nil {
			return nil, err
		}
		return load()
	}
}

// pollFlags adds the flags that say where work is found. The returned function gives nil
// when no repository is named: then runs are only made by hand.
func pollFlags(fl *flag.FlagSet) func(baseURL, records string, keys ...*rsa.PublicKey) (*poll.Poller, error) {
	p := &poll.Poller{Images: map[string]string{}, Now: time.Now}
	repos := fl.String("poll-repos", "", "comma-separated owner/name list of repositories whose main is searched for work")
	images := fl.String("images", "", "comma-separated name=reference@sha256:... list, one for each runner image a check may name")
	mirror := fl.String("mirror", "", "directory for the repository mirrors; it may be lost at any time")
	limit := fl.Int64("mirror-limit", poll.MirrorLimit>>20, "MiB that all mirrors together may take; keep it well below the size of the volume")
	token := fl.String("source-token-file", "", "mounted file with a read-only source token; without it the App mints one for each repository")
	fl.IntVar(&p.MaxOpen, "max-open", 20, "unfinished runs at which no more are created")
	fl.DurationVar(&p.Every, "poll-every", time.Minute, "time between two polls")
	fl.DurationVar(&p.Sweep, "sweep", 24*time.Hour, "how long a check that did not pass on main, or gave no answer, waits for its next try")
	fl.DurationVar(&p.Repeat, "repeat", 0, "how old the PASS of a proven check may get before it runs again on a newer main, such as 24h; 0 never repeats it for its age")
	fl.DurationVar(&p.Pause, "infra-pause", time.Hour, "how long a run lost to the infrastructure counts as unfinished")
	return func(baseURL, records string, keys ...*rsa.PublicKey) (*poll.Poller, error) {
		comma := func(r rune) bool { return r == ',' }
		if p.Repos = strings.FieldsFunc(*repos, comma); len(p.Repos) == 0 {
			return nil, nil
		}
		for _, i := range strings.FieldsFunc(*images, comma) {
			name, ref, ok := strings.Cut(i, "=")
			if !ok || !strings.Contains(ref, "@sha256:") {
				return nil, fmt.Errorf("-images %q is not name=reference@sha256:<digest>", i)
			}
			p.Images[name] = ref
		}
		if *mirror == "" || len(p.Images) == 0 || p.MaxOpen < 1 || p.Every <= 0 || p.Sweep <= 0 || p.Repeat < 0 || *limit < 1 {
			return nil, fmt.Errorf("-poll-repos needs -mirror, -images, and -max-open, -poll-every, -sweep and -mirror-limit above 0, and -repeat not below it")
		}
		p.Forge = &poll.Forge{Dir: *mirror, BaseURL: baseURL, Limit: *limit << 20}
		if *token != "" {
			p.Forge.Token = func(context.Context, string) (string, error) {
				raw, err := os.ReadFile(*token) // read each time: a mounted token is renewed in place
				return strings.TrimSpace(string(raw)), err
			}
		}
		p.Records = func() ([]record.Statement, error) { return record.Dir(records).Load(keys...) }
		return p, nil
	}
}

// plan prints what the poller sees and would run, without a cluster. Runs that exist
// only in a cluster are not known here.
func plan(args []string) error {
	fl := flag.NewFlagSet("plan", flag.ExitOnError)
	baseURL := fl.String("source-base-url", "https://github.com", "forge the sources are fetched from")
	records := fl.String("records", "", "record directory")
	pubFile := fl.String("public-key", "", "PEM public key the records must verify against")
	work := pollFlags(fl)
	_ = fl.Parse(args)
	pub, err := publicKey(*pubFile)
	if err != nil {
		return err
	}
	p, err := work(*baseURL, *records, pub)
	if err != nil {
		return err
	}
	if p == nil {
		return fmt.Errorf("-poll-repos is required")
	}
	reports, err := p.Poll(context.Background())
	if reports != nil {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		err = errors.Join(err, enc.Encode(reports))
	}
	return err
}

func publicKey(file string) (*rsa.PublicKey, error) {
	pem, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return verdict.ParseRSAPublicKeyPEM(pem)
}

// newRun builds the object for one check. Commits are given in source order.
func newRun(file, image string, purpose credit.Purpose, delivery v1alpha1.Delivery, commits []string, attempt int32) (*v1alpha1.VerifyRun, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	c, err := check.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	digest, err := check.Digest(c)
	if err != nil {
		return nil, err
	}
	if len(commits) != len(c.Sources) {
		return nil, fmt.Errorf("the check has %d sources, got %d commits", len(c.Sources), len(commits))
	}
	run := &v1alpha1.VerifyRun{Spec: v1alpha1.VerifyRunSpec{Check: c, SpecDigest: digest, Image: image, Delivery: delivery, Purpose: purpose, Attempt: attempt}}
	for i, s := range c.Sources {
		run.Spec.Sources = append(run.Spec.Sources, v1alpha1.ResolvedSource{Repo: s.Repo, Commit: commits[i]})
	}
	if run.Name, err = check.Name(run.Spec); err != nil {
		return nil, err
	}
	return run, check.Validate(run.Name, run.Spec)
}

func submit(args []string) error {
	fl := flag.NewFlagSet("submit", flag.ExitOnError)
	ns := fl.String("namespace", "", "namespace the runs live in")
	file := fl.String("check", "", "check spec file")
	image := fl.String("image", "", "runner image, pinned by digest")
	purpose := fl.String("purpose", "", "why the run is made")
	base := fl.String("base", "", "delivery base commit")
	head := fl.String("head", "", "delivery head commit")
	commits := fl.String("commits", "", "comma-separated commit of every source, in order")
	attempt := fl.Int("attempt", 0, "tells deliberate reruns at the same inputs apart")
	_ = fl.Parse(args)
	run, err := newRun(*file, *image, credit.Purpose(*purpose), v1alpha1.Delivery{Base: *base, Head: *head}, strings.Split(*commits, ","), int32(*attempt))
	if err != nil {
		return err
	}
	run.Namespace = *ns
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return err
	}
	cl, err := client.New(cfg, client.Options{Scheme: scheme()})
	if err != nil {
		return err
	}
	switch err := cl.Create(context.Background(), run); {
	case apierrors.IsAlreadyExists(err):
		fmt.Println(run.Name, "already submitted")
	case err != nil:
		return err
	default:
		fmt.Println(run.Name, "submitted")
	}
	return nil
}

// state prints what the stored records say about one check. It has no history of main, so it
// cannot tell whether a PASS is at a commit of main, and calls no check verified; plan can.
func state(args []string) error {
	fl := flag.NewFlagSet("state", flag.ExitOnError)
	records := fl.String("records", "", "record directory")
	pubFile := fl.String("public-key", "", "PEM public key the records must verify against")
	file := fl.String("check", "", "accepted check spec file")
	base := fl.String("base", "", "delivery base commit")
	head := fl.String("head", "", "delivery head commit")
	_ = fl.Parse(args)
	raw, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	c, err := check.Parse(raw)
	if err != nil {
		return err
	}
	digest, err := check.Digest(c)
	if err != nil {
		return err
	}
	pub, err := publicKey(*pubFile)
	if err != nil {
		return err
	}
	statements, err := record.Dir(*records).Load(pub)
	if err != nil {
		return err
	}
	var recs []credit.Record
	for _, s := range statements {
		r, err := s.Credit()
		if err != nil {
			return err
		}
		recs = append(recs, r)
	}
	st, why := credit.Derive(credit.Check{ID: c.ID, SpecDigest: digest, DeliveryBase: *base, DeliveryHead: *head,
		Converted: c.ConvertedFrom != "", GuardReason: c.GuardReason, Amended: c.Amended != ""}, recs)
	if st != credit.NotVerified {
		why = "main's history was not read, so the commits of these runs may not be on main; verifyctl plan reads it. The records alone would give " + string(st) + ": " + why
		st = credit.NotVerified
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"check": c.ID, "state": st, "reason": why, "records": len(recs)})
}
